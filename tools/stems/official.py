"""Cross-platform discovery and local extraction for user-supplied official Engine Stems.

EngineX OS never bundles, distributes, or hardcodes download URLs for proprietary
inMusic or zplane binaries or model weights. This module locates an official
Engine DJ Desktop / Engine OS ``stems-processor`` binary already installed on the
host machine, or extracts a user-supplied official package/installer/image (local
path or runtime-supplied HTTP(S) URL) into a machine-local directory outside the
repository (default ``~/.enginex-stems/official``).
"""
import gzip
import lzma
import os
import platform
import plistlib
import re
import shutil
import stat
import struct
import subprocess
import sys
import tarfile
import tempfile
import urllib.parse
import urllib.request
import zipfile

SQUASHFS_MAGIC = b'hsqs'
AZSI_MAGIC = b'AZSI'
AZ0X_MAGIC = b'AZ0x'
AZ01_MAGIC = b'AZ01'
ZSTD_MAGIC = b'\x28\xb5\x2f\xfd'
XZ_MAGIC = b'\xfd7zXZ\x00'
GZIP_MAGIC = b'\x1f\x8b'
ZIP_MAGIC = b'PK\x03\x04'
ELF_MAGIC = b'\x7fELF'
PE_MAGIC = b'MZ'
MACHO_MAGICS = (
    b'\xcf\xfa\xed\xfe',  # 64-bit LE
    b'\xfe\xed\xfa\xcf',  # 64-bit BE
    b'\xce\xfa\xed\xfe',  # 32-bit LE
    b'\xfe\xed\xfa\xce',  # 32-bit BE
    b'\xca\xfe\xba\xbe',  # Fat BE
    b'\xbe\xba\xfe\xca',  # Fat LE
)

# Sibling files copied alongside stems-processor when installing into dest_dir.
_SIDECAR_EXTS = ('.so', '.dylib', '.dll', '.onnx', '.ort', '.bin', '.dat', '.model', '.json', '.cfg')
_VERSION_RE = re.compile(r'^[0-9]+(?:\.[0-9]+)*$')


def clean_version(value, default=''):
    """Accept bounded dotted numeric version strings such as 1.0.0 or 1.6.0."""
    text = str(value or '').strip()
    if text and len(text) <= 32 and _VERSION_RE.match(text):
        return text
    return default


def exe_name(platform_sys=None):
    plat = (platform_sys or sys.platform).lower()
    return 'stems-processor.exe' if plat.startswith('win') else 'stems-processor'


def default_stems_home(home=None, env=None):
    env = os.environ if env is None else env
    explicit = env.get('ENGINEX_STEMS_HOME', '').strip()
    if explicit:
        return os.path.expanduser(explicit)
    base = home or os.path.expanduser('~')
    return os.path.join(base, '.enginex-stems')


def official_install_dir(stems_home=None, home=None, env=None):
    """Machine-local runtime directory for extracted official stems-processor."""
    return os.path.join(stems_home or default_stems_home(home=home, env=env), 'official')


def _normalize_machine(machine=None):
    m = (machine or platform.machine() or '').strip().lower()
    if m in ('amd64', 'x86_64', 'x64'):
        return 'x86_64'
    if m in ('arm64', 'aarch64'):
        return 'arm64'
    if m.startswith('arm'):
        return 'arm'
    if m in ('i386', 'i686', 'x86'):
        return 'x86'
    return m


def _read_elf_info(path):
    """Return dict(format='elf', arch=..., interp=...) for an ELF executable."""
    with open(path, 'rb') as f:
        hdr = f.read(64)
        if len(hdr) < 52 or hdr[:4] != ELF_MAGIC:
            return None
        ei_class = hdr[4]
        ei_data = hdr[5]
        endian = '<' if ei_data == 1 else '>'
        e_machine = struct.unpack_from(endian + 'H', hdr, 18)[0]
        arch_map = {183: 'arm64', 40: 'arm', 62: 'x86_64', 3: 'x86'}
        arch = arch_map.get(e_machine, f'elf-{e_machine}')
        interp = None
        if ei_class == 2 and len(hdr) >= 64:
            e_phoff = struct.unpack_from(endian + 'Q', hdr, 32)[0]
            e_phentsize, e_phnum = struct.unpack_from(endian + 'HH', hdr, 54)
            if e_phentsize >= 56 and 0 < e_phnum <= 64:
                f.seek(e_phoff)
                for _ in range(e_phnum):
                    ph = f.read(e_phentsize)
                    if len(ph) < 56:
                        break
                    p_type = struct.unpack_from(endian + 'I', ph, 0)[0]
                    if p_type == 3:  # PT_INTERP
                        p_offset, _, _, p_filesz = struct.unpack_from(endian + 'QQQQ', ph, 8)
                        if 0 < p_filesz <= 512:
                            f.seek(p_offset)
                            interp = f.read(p_filesz).split(b'\x00', 1)[0].decode('ascii', 'replace')
                        break
        elif ei_class == 1 and len(hdr) >= 52:
            e_phoff = struct.unpack_from(endian + 'I', hdr, 28)[0]
            e_phentsize, e_phnum = struct.unpack_from(endian + 'HH', hdr, 42)
            if e_phentsize >= 32 and 0 < e_phnum <= 64:
                f.seek(e_phoff)
                for _ in range(e_phnum):
                    ph = f.read(e_phentsize)
                    if len(ph) < 32:
                        break
                    p_type = struct.unpack_from(endian + 'I', ph, 0)[0]
                    if p_type == 3:
                        p_offset, _, _, p_filesz = struct.unpack_from(endian + 'IIII', ph, 4)
                        if 0 < p_filesz <= 512:
                            f.seek(p_offset)
                            interp = f.read(p_filesz).split(b'\x00', 1)[0].decode('ascii', 'replace')
                        break
        return {'format': 'elf', 'arch': arch, 'interp': interp}


def _read_macho_info(path):
    """Return dict(format='macho', arches={...}) for a Mach-O or universal binary."""
    with open(path, 'rb') as f:
        hdr = f.read(32)
        if len(hdr) < 8:
            return None
        magic = hdr[:4]
        cpu_map = {0x0100000c: 'arm64', 0x01000007: 'x86_64', 0x00000007: 'x86'}
        if magic in (b'\xcf\xfa\xed\xfe', b'\xce\xfa\xed\xfe'):
            cputype = struct.unpack_from('<I', hdr, 4)[0]
            return {'format': 'macho', 'arches': {cpu_map.get(cputype, f'macho-{cputype:#x}')}}
        if magic in (b'\xfe\xed\xfa\xcf', b'\xfe\xed\xfa\xce'):
            cputype = struct.unpack_from('>I', hdr, 4)[0]
            return {'format': 'macho', 'arches': {cpu_map.get(cputype, f'macho-{cputype:#x}')}}
        if magic in (b'\xca\xfe\xba\xbe', b'\xbe\xba\xfe\xca'):
            endian = '>' if magic == b'\xca\xfe\xba\xbe' else '<'
            nfat = struct.unpack_from(endian + 'I', hdr, 4)[0]
            if not 1 <= nfat <= 16:
                return None
            f.seek(8)
            arches = set()
            for _ in range(nfat):
                rec = f.read(20)
                if len(rec) < 20:
                    break
                cputype = struct.unpack_from(endian + 'I', rec, 0)[0]
                arches.add(cpu_map.get(cputype, f'macho-{cputype:#x}'))
            return {'format': 'macho', 'arches': arches}
    return None


def _read_pe_info(path):
    """Return dict(format='pe', arch=...) for a Windows PE binary."""
    with open(path, 'rb') as f:
        dos = f.read(64)
        if len(dos) < 64 or dos[:2] != PE_MAGIC:
            return None
        pe_off = struct.unpack_from('<I', dos, 60)[0]
        if pe_off > 4096:
            return None
        f.seek(pe_off)
        pe = f.read(6)
        if len(pe) < 6 or pe[:4] != b'PE\x00\x00':
            return None
        mach = struct.unpack_from('<H', pe, 4)[0]
        arch_map = {0x8664: 'x86_64', 0xaa64: 'arm64', 0x014c: 'x86'}
        return {'format': 'pe', 'arch': arch_map.get(mach, f'pe-{mach:#x}')}


def detect_binary_format(path):
    """Inspect ELF/Mach-O/PE header if present, else None (e.g. wrapper script)."""
    try:
        with open(path, 'rb') as f:
            head = f.read(4)
    except OSError:
        return None
    if head == ELF_MAGIC:
        return _read_elf_info(path)
    if head in MACHO_MAGICS:
        return _read_macho_info(path)
    if head[:2] == PE_MAGIC:
        return _read_pe_info(path)
    return None


def check_binary_compatible(path, platform_sys=None, machine=None):
    """Check whether path is compatible with the host OS/architecture.

    Wrapper scripts and non-binary stubs return (True, ''). Real ELF/Mach-O/PE
    binaries are checked strictly against the target OS and CPU architecture.
    """
    info = detect_binary_format(path)
    if info is None:
        return True, ''
    plat = (platform_sys or sys.platform).lower()
    host_arch = _normalize_machine(machine)
    fmt = info['format']
    if plat.startswith('linux'):
        if fmt != 'elf':
            return False, f'{path} is a {fmt.upper()} binary and cannot run on Linux; use an ARM64 Linux package or htdemucs'
        arch = info['arch']
        if arch == host_arch:
            return True, ''
        if host_arch == 'arm64' and arch == 'arm':
            return True, ''
        return False, (
            f'{path} is an ELF {arch} binary, which cannot run natively on {host_arch} Linux; '
            'use an ARM64 Linux host, macOS/Windows Engine DJ Desktop, or --backend demucs'
        )
    if plat == 'darwin':
        if fmt != 'macho':
            return False, f'{path} is a {fmt.upper()} binary and cannot run on macOS'
        arches = info['arches']
        if host_arch in arches or (host_arch == 'arm64' and 'x86_64' in arches):
            return True, ''
        return False, f'{path} is a macOS binary for {sorted(arches)}, incompatible with {host_arch}'
    if plat.startswith('win'):
        if fmt != 'pe':
            return False, f'{path} is a {fmt.upper()} binary and cannot run on Windows'
        arch = info['arch']
        if arch == host_arch or (host_arch == 'arm64' and arch in ('x86_64', 'x86')) or (host_arch == 'x86_64' and arch == 'x86'):
            return True, ''
        return False, f'{path} is a Windows {arch} binary, incompatible with {host_arch}'
    return True, ''


def launch_command(native_bin, args):
    """Build argv for invoking native_bin, handling Linux ELF interpreter paths."""
    cmd = [native_bin] + list(args)
    if sys.platform.startswith('linux'):
        info = _read_elf_info(native_bin)
        if info and info.get('interp') and not os.path.exists(info['interp']):
            fallback = os.path.join('/lib', os.path.basename(info['interp']))
            if os.path.isfile(fallback):
                return [fallback, native_bin] + list(args)
    return cmd


def candidate_paths(home=None, stems_home=None, platform_sys=None, env=None):
    """Ordered candidate paths for locally installed or extracted stems-processor."""
    env = os.environ if env is None else env
    plat = (platform_sys or sys.platform).lower()
    exe = exe_name(plat)
    user_home = home or os.path.expanduser('~')
    s_home = stems_home or default_stems_home(home=user_home, env=env)
    out = [
        os.path.join(s_home, 'official', exe),
        os.path.join(s_home, 'official', 'bin', exe),
        os.path.join(s_home, 'engine-native', 'bin', exe),
        os.path.join(s_home, 'engine-native', exe),
    ]
    walk_roots = []
    if plat == 'darwin':
        user_air = os.path.join(user_home, 'Library', 'Application Support', 'AIR Music Technology')
        sys_air = os.path.join('/Library', 'Application Support', 'AIR Music Technology')
        out.extend([
            os.path.join(user_air, 'EnginePrime', 'bin', exe),
            os.path.join(user_air, 'EnginePrime', exe),
            os.path.join(user_air, 'bin', exe),
            os.path.join(sys_air, 'EnginePrime', 'bin', exe),
            os.path.join(sys_air, 'EnginePrime', exe),
            os.path.join(sys_air, 'bin', exe),
            '/Applications/Engine DJ.app/Contents/MacOS/' + exe,
            '/Applications/Engine DJ.app/Contents/Resources/' + exe,
            '/Applications/Engine DJ.app/Contents/Resources/bin/' + exe,
        ])
        walk_roots.extend([os.path.join(user_air, 'EnginePrime'), os.path.join(sys_air, 'EnginePrime')])
    elif plat.startswith('win'):
        local = env.get('LOCALAPPDATA') or os.path.join(user_home, 'AppData', 'Local')
        roaming = env.get('APPDATA') or os.path.join(user_home, 'AppData', 'Roaming')
        prog = env.get('ProgramFiles') or r'C:\Program Files'
        prog86 = env.get('ProgramFiles(x86)') or r'C:\Program Files (x86)'
        out.extend([
            os.path.join(local, 'AIR Music Technology', 'EnginePrime', 'bin', exe),
            os.path.join(local, 'AIR Music Technology', 'EnginePrime', exe),
            os.path.join(local, 'AIR Music Technology', 'bin', exe),
            os.path.join(roaming, 'AIR Music Technology', 'EnginePrime', 'bin', exe),
            os.path.join(roaming, 'AIR Music Technology', 'bin', exe),
            os.path.join(prog, 'Engine DJ', exe),
            os.path.join(prog, 'Engine DJ', 'bin', exe),
            os.path.join(prog, 'AIR Music Technology', 'EnginePrime', 'bin', exe),
            os.path.join(prog86, 'Engine DJ', exe),
        ])
        walk_roots.append(os.path.join(local, 'AIR Music Technology', 'EnginePrime'))
    else:
        out.extend([
            '/opt/enginex-stems/engine-native/bin/' + exe,
            '/opt/enginex-stems/official/' + exe,
            '/var/lib/enginex-stems/engine-native/bin/' + exe,
            '/usr/local/lib/enginex-stems/official/' + exe,
            '/usr/local/lib/enginex-stems/bin/' + exe,
        ])
    for root in walk_roots:
        if os.path.isdir(root):
            for base, dirs, files in os.walk(root):
                rel = os.path.relpath(base, root)
                depth = 0 if rel == '.' else rel.count(os.sep) + 1
                if depth >= 2:
                    dirs[:] = []
                if exe in files:
                    out.append(os.path.join(base, exe))
    seen = set()
    unique = []
    for p in out:
        norm = os.path.normpath(p)
        if norm not in seen:
            seen.add(norm)
            unique.append(p)
    return unique


def _is_runnable(path, platform_sys=None):
    if not os.path.isfile(path):
        return False
    plat = (platform_sys or sys.platform).lower()
    if plat.startswith('win'):
        return True
    return os.access(path, os.X_OK)


def find_official_processor(explicit=None, home=None, stems_home=None, platform_sys=None, machine=None, env=None):
    """Find a compatible local official stems-processor binary (never downloads)."""
    env = os.environ if env is None else env
    plat = (platform_sys or sys.platform).lower()
    exe = exe_name(plat)
    values = []
    if explicit:
        values.append(explicit)
    for var in ('ENGINEX_ENGINE_STEMS_BIN', 'ENGINEX_STEMS_OFFICIAL_BIN', 'ENGINEX_NATIVE_STEMS_BIN'):
        val = env.get(var, '').strip()
        if val:
            values.append(val)
    candidates = []
    for value in values:
        value = os.path.expanduser(value)
        if os.path.isdir(value):
            candidates.extend((
                os.path.join(value, exe),
                os.path.join(value, 'bin', exe),
                os.path.join(value, 'official', exe),
            ))
        else:
            candidates.append(value)
    if not explicit:
        candidates.extend(candidate_paths(home=home, stems_home=stems_home, platform_sys=plat, env=env))
    for candidate in candidates:
        if not _is_runnable(candidate, plat):
            continue
        ok, _ = check_binary_compatible(candidate, platform_sys=plat, machine=machine)
        if ok:
            return os.path.abspath(candidate)
    return None


def _is_url(source):
    parsed = urllib.parse.urlparse(str(source or '').strip())
    return parsed.scheme.lower() in ('http', 'https') and bool(parsed.netloc)


MAX_DOWNLOAD_BYTES = 2 * 1024 * 1024 * 1024  # 2 GiB safety cap


class _HTTPOnlyRedirectHandler(urllib.request.HTTPRedirectHandler):
    def redirect_request(self, req, fp, code, msg, headers, newurl):
        scheme = urllib.parse.urlparse(newurl).scheme.lower()
        if scheme not in ('http', 'https'):
            raise ValueError(f'refusing redirect to unsupported URL scheme: {newurl!r}')
        return super().redirect_request(req, fp, code, msg, headers, newurl)


def _download_to(url, tmp_dir, opener=None):
    parsed = urllib.parse.urlparse(url)
    if parsed.scheme.lower() not in ('http', 'https') or not parsed.netloc:
        raise ValueError(f'unsupported download URL: {url!r}')
    name = os.path.basename(parsed.path.rstrip('/')) or 'official-stems-package'
    safe_name = re.sub(r'[^A-Za-z0-9._-]+', '_', name)[:128] or 'official-stems-package'
    dst = os.path.join(tmp_dir, safe_name)
    req = urllib.request.Request(url, headers={'User-Agent': 'EngineX-OS-Stems/1.0'})
    if opener is None:
        open_fn = urllib.request.build_opener(_HTTPOnlyRedirectHandler()).open
    else:
        open_fn = opener
    total = 0
    with open_fn(req, timeout=120) as resp, open(dst, 'wb') as out:
        final_url = getattr(resp, 'geturl', lambda: url)() or url
        final_parsed = urllib.parse.urlparse(final_url)
        if final_parsed.scheme and final_parsed.scheme.lower() not in ('http', 'https'):
            raise ValueError(f'refusing non-HTTP(S) download response URL: {final_url!r}')
        final_name = os.path.basename(final_parsed.path.rstrip('/'))
        while True:
            chunk = resp.read(1 << 20)
            if not chunk:
                break
            total += len(chunk)
            if total > MAX_DOWNLOAD_BYTES:
                raise ValueError('downloaded package exceeds 2 GiB safety limit')
            out.write(chunk)
    if final_name and '.' in final_name and '.' not in safe_name:
        renamed = os.path.join(tmp_dir, re.sub(r'[^A-Za-z0-9._-]+', '_', final_name)[:128])
        os.replace(dst, renamed)
        return renamed
    return dst


def _safe_join(root, member):
    root_abs = os.path.abspath(root)
    target = os.path.abspath(os.path.join(root_abs, member))
    if target != root_abs and not target.startswith(root_abs + os.sep):
        raise ValueError(f'refusing path traversal entry in archive: {member!r}')
    return target


def _extract_zip(archive_path, out_dir):
    with zipfile.ZipFile(archive_path, 'r') as zf:
        for info in zf.infolist():
            if stat.S_ISLNK(info.external_attr >> 16):
                continue
            target = _safe_join(out_dir, info.filename)
            if info.is_dir():
                os.makedirs(target, exist_ok=True)
                continue
            os.makedirs(os.path.dirname(target), exist_ok=True)
            with zf.open(info, 'r') as src, open(target, 'wb') as dst:
                shutil.copyfileobj(src, dst)
            mode = (info.external_attr >> 16) & 0o777
            if mode:
                try:
                    os.chmod(target, mode)
                except OSError:
                    pass


def _extract_tar_obj(tf, out_dir):
    for member in tf.getmembers():
        if member.issym() or member.islnk():
            target = _safe_join(out_dir, member.name)
            link_target = os.path.abspath(os.path.join(os.path.dirname(target), member.linkname))
            out_abs = os.path.abspath(out_dir)
            if link_target != out_abs and not link_target.startswith(out_abs + os.sep):
                continue
            os.makedirs(os.path.dirname(target), exist_ok=True)
            if os.path.lexists(target):
                os.unlink(target)
            os.symlink(member.linkname, target)
            continue
        target = _safe_join(out_dir, member.name)
        if member.isdir():
            os.makedirs(target, exist_ok=True)
            continue
        if not member.isfile():
            continue
        os.makedirs(os.path.dirname(target), exist_ok=True)
        src = tf.extractfile(member)
        if src is None:
            continue
        with src, open(target, 'wb') as dst:
            shutil.copyfileobj(src, dst)
        if member.mode:
            try:
                os.chmod(target, member.mode & 0o777)
            except OSError:
                pass


def _extract_tar(archive_path, out_dir):
    with tarfile.open(archive_path, 'r:*') as tf:
        _extract_tar_obj(tf, out_dir)


def _decompress_zstd(src_path, dst_path):
    try:
        from compression import zstd as std_zstd  # type: ignore
        with open(src_path, 'rb') as fin, open(dst_path, 'wb') as fout:
            fout.write(std_zstd.decompress(fin.read()))
        return
    except ImportError:
        pass
    try:
        import zstandard  # type: ignore
        dctx = zstandard.ZstdDecompressor()
        with open(src_path, 'rb') as fin, open(dst_path, 'wb') as fout:
            dctx.copy_stream(fin, fout)
        return
    except ImportError:
        pass
    zstd_bin = shutil.which('zstd')
    if zstd_bin:
        subprocess.run([zstd_bin, '-q', '-d', '-f', '-o', dst_path, src_path], check=True)
        return
    raise ValueError('extracting .zst/.tar.zst requires zstd (or Python zstandard module)')


def _extract_tar_zst(archive_path, out_dir, tmp_dir):
    tar_bin = shutil.which('tar')
    zstd_bin = shutil.which('zstd')
    try:
        raw_tar = os.path.join(tmp_dir, 'decompressed.tar')
        _decompress_zstd(archive_path, raw_tar)
        _extract_tar(raw_tar, out_dir)
        return
    except ValueError:
        if tar_bin:
            res = subprocess.run([tar_bin, '--zstd', '-xf', archive_path, '-C', out_dir],
                                 stdout=subprocess.PIPE, stderr=subprocess.PIPE)
            if res.returncode == 0:
                return
        if zstd_bin:
            raise
        raise ValueError('extracting .tar.zst requires zstd, tar --zstd, or Python zstandard')


def _find_squashfs_offset(path):
    with open(path, 'rb') as f:
        head = f.read(65536)
    if head.startswith(SQUASHFS_MAGIC):
        return 0
    if head.startswith(AZSI_MAGIC):
        idx = head.find(SQUASHFS_MAGIC)
        if idx >= 0:
            return idx
        raise ValueError('invalid AZSI signed image: SquashFS payload (hsqs) not found in header')
    return -1


def _extract_squashfs(archive_path, out_dir, tmp_dir):
    offset = _find_squashfs_offset(archive_path)
    if offset < 0:
        raise ValueError(f'not a SquashFS or AZSI signed SquashFS image: {archive_path}')
    unsquashfs = shutil.which('unsquashfs')
    if not unsquashfs:
        raise ValueError('extracting .sqsh/.sqsh.signed requires unsquashfs (squashfs-tools)')
    sqsh_out = os.path.join(out_dir, 'sqsh')
    if offset == 0:
        subprocess.run([unsquashfs, '-q', '-no-xattrs', '-d', sqsh_out, archive_path], check=True)
        return
    res = subprocess.run([unsquashfs, '-q', '-no-xattrs', '-o', str(offset), '-d', sqsh_out, archive_path],
                         stdout=subprocess.PIPE, stderr=subprocess.PIPE)
    if res.returncode == 0:
        return
    if os.path.exists(sqsh_out):
        shutil.rmtree(sqsh_out, ignore_errors=True)
    sliced = os.path.join(tmp_dir, 'payload.sqsh')
    with open(archive_path, 'rb') as src, open(sliced, 'wb') as dst:
        src.seek(offset)
        shutil.copyfileobj(src, dst, length=1 << 20)
    subprocess.run([unsquashfs, '-q', '-no-xattrs', '-d', sqsh_out, sliced], check=True)


def _extract_dmg(archive_path, out_dir, tmp_dir, depth=0):
    hdiutil = shutil.which('hdiutil')
    if not hdiutil:
        raise ValueError('extracting macOS .dmg requires macOS hdiutil')
    res = subprocess.run(
        [hdiutil, 'attach', '-nobrowse', '-readonly', '-plist', archive_path],
        stdout=subprocess.PIPE, stderr=subprocess.PIPE, check=True,
    )
    plist = plistlib.loads(res.stdout)
    mount_point = None
    for ent in plist.get('system-entities', []):
        if ent.get('mount-point'):
            mount_point = ent['mount-point']
            break
    if not mount_point:
        raise ValueError(f'failed to mount macOS DMG: {archive_path}')
    try:
        found = _find_processor_in_tree(mount_point, allow_nested=True, tmp_dir=tmp_dir, out_dir=out_dir, depth=depth)
        if not found:
            raise ValueError(
                'no stems-processor executable was bundled inside this macOS .dmg '
                '(Engine DJ Desktop downloads the Stems processor on demand when enabled in Stems settings; '
                'install Engine DJ Desktop and enable Stems, or supply the downloaded stems-processor .tar.zst/.zip archive)'
            )
        return found
    finally:
        subprocess.run([hdiutil, 'detach', '-quiet', mount_point],
                       stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)


def _extract_pkg(archive_path, out_dir):
    pkgutil = shutil.which('pkgutil')
    if pkgutil:
        pkg_out = os.path.join(out_dir, 'pkg')
        subprocess.run([pkgutil, '--expand-full', archive_path, pkg_out], check=True)
        return
    raise ValueError('extracting macOS .pkg requires macOS pkgutil')


def _extract_windows_installer(archive_path, out_dir):
    lower = archive_path.lower()
    if lower.endswith('.msi'):
        msiexec = shutil.which('msiexec')
        if msiexec and sys.platform.startswith('win'):
            target = os.path.join(out_dir, 'msi')
            os.makedirs(target, exist_ok=True)
            subprocess.run([msiexec, '/a', os.path.abspath(archive_path), '/qn', f'TARGETDIR={os.path.abspath(target)}'], check=True)
            return
        msiextract = shutil.which('msiextract')
        if msiextract:
            target = os.path.join(out_dir, 'msi')
            os.makedirs(target, exist_ok=True)
            subprocess.run([msiextract, '-C', target, archive_path], check=True)
            return
    sevenz = shutil.which('7z') or shutil.which('7zz')
    if sevenz:
        target = os.path.join(out_dir, 'win')
        os.makedirs(target, exist_ok=True)
        res = subprocess.run([sevenz, 'x', '-y', f'-o{target}', archive_path],
                             stdout=subprocess.PIPE, stderr=subprocess.PIPE)
        if res.returncode == 0:
            return
    inno = shutil.which('innoextract')
    if inno:
        target = os.path.join(out_dir, 'inno')
        os.makedirs(target, exist_ok=True)
        res = subprocess.run([inno, '-s', '-d', target, archive_path],
                             stdout=subprocess.PIPE, stderr=subprocess.PIPE)
        if res.returncode == 0:
            return
    raise ValueError(
        'could not unpack this Windows installer directly '
        '(install Engine DJ Desktop and enable Stems, or supply the downloaded stems-processor .tar.zst/.zip archive; '
        'installing 7z or innoextract also enables direct installer inspection)'
    )


def _locate_rootfs_in_img(img_path):
    """Parse an AZ01 or AZ0x Engine OS firmware image and return (offset, size)."""
    with open(img_path, 'rb') as f:
        hdr = f.read(0x450)
    if len(hdr) < 64:
        raise ValueError('truncated firmware image')
    magic = hdr[:4]
    if magic == AZ0X_MAGIC:
        wire_ver = struct.unpack_from('<I', hdr, 4)[0]
        if wire_ver != 1:
            raise ValueError(f'unsupported AZ0x wire version: {wire_ver}')
        str_base = struct.unpack_from('<I', hdr, 0x10)[0] or 0x38
        rec_start = struct.unpack_from('<I', hdr, 0x18)[0] or 0xc8
        rec_end = struct.unpack_from('<I', hdr, 0x1c)[0] or 0x348
        if not (0 < rec_start < rec_end <= len(hdr)) or (rec_end - rec_start) % 64 != 0:
            raise ValueError('invalid AZ0x record table bounds')
        for roff in range(rec_start, rec_end, 64):
            tag, _flags, offset, size, name_off, _mask = struct.unpack_from('<4sIQQII', hdr, roff)
            name = ''
            if name_off:
                spos = str_base + name_off
                end = hdr.find(b'\x00', spos)
                if end != -1:
                    name = hdr[spos:end].decode('ascii', 'replace')
            if tag == b'PART' and name == 'rootfs':
                return offset, size
        raise ValueError('AZ0x firmware image contains no rootfs partition')
    if magic == AZ01_MAGIC:
        file_size = os.path.getsize(img_path)
        with open(img_path, 'rb') as f:
            data = f.read(min(file_size, 4096))
            pos = struct.unpack_from('<I', data, 12)[0] if len(data) >= 16 else 0
            if pos <= 0 or pos >= file_size:
                pos = 160
            while pos + 80 <= file_size:
                f.seek(pos)
                rec = f.read(80)
                if len(rec) < 80 or rec[:4] not in (b'PART', b'PARR'):
                    break
                name_len = struct.unpack_from('<I', rec, 4)[0]
                if not 1 <= name_len <= 64:
                    break
                f.seek(pos + 8)
                name = f.read(name_len).rstrip(b'\x00').decode('ascii', 'replace')
                meta_off = pos + 8 + name_len
                f.seek(meta_off)
                meta = f.read(32)
                if len(meta) < 16:
                    break
                size = struct.unpack_from('<Q', meta, 0)[0]
                data_off = meta_off + 32
                if name == 'rootfs' and size > 0 and data_off + size <= file_size:
                    return data_off, size
                pos = data_off + size
        raise ValueError('AZ01 firmware image contains no readable rootfs partition')
    raise ValueError(f'unrecognized Engine OS firmware magic: {magic!r}')


def _extract_engine_img(img_path, out_dir, tmp_dir):
    """Extract stems-processor if present inside an AZ01/AZ0x Engine OS firmware .img."""
    offset, size = _locate_rootfs_in_img(img_path)
    rootfs_path = os.path.join(tmp_dir, 'rootfs.img')
    with open(img_path, 'rb') as src:
        src.seek(offset)
        magic = src.read(8)
        src.seek(offset)
        remaining = size

        def copy_bounded(dst_f, decompressor=None):
            nonlocal remaining
            while remaining > 0:
                chunk = src.read(min(remaining, 1 << 20))
                if not chunk:
                    break
                remaining -= len(chunk)
                if decompressor is not None:
                    dst_f.write(decompressor.decompress(chunk))
                else:
                    dst_f.write(chunk)

        with open(rootfs_path, 'wb') as dst:
            if magic.startswith(XZ_MAGIC):
                copy_bounded(dst, lzma.LZMADecompressor())
            elif magic.startswith(GZIP_MAGIC):
                gz_tmp = os.path.join(tmp_dir, 'rootfs.gz')
                with open(gz_tmp, 'wb') as gz_out:
                    copy_bounded(gz_out)
                with gzip.open(gz_tmp, 'rb') as gz_in:
                    shutil.copyfileobj(gz_in, dst, length=1 << 20)
            else:
                copy_bounded(dst)

    with open(rootfs_path, 'rb') as rf:
        head = rf.read(2048)
    if head.startswith(SQUASHFS_MAGIC):
        _extract_squashfs(rootfs_path, out_dir, tmp_dir)
        return
    if len(head) >= 1082 and head[1080:1082] == b'\x53\xef':
        debugfs = shutil.which('debugfs')
        if not debugfs:
            raise ValueError('inspecting ext2/ext4 Engine OS rootfs requires debugfs (e2fsprogs)')
        probe_dirs = ('/usr/Engine', '/usr/local/bin', '/usr/bin', '/opt', '/content', '/data/content')
        found_paths = []
        for d in probe_dirs:
            res = subprocess.run([debugfs, '-R', f'ls -p {d}', rootfs_path],
                                 stdout=subprocess.PIPE, stderr=subprocess.PIPE, text=True)
            for line in res.stdout.splitlines():
                parts = line.split('/')
                if len(parts) >= 6:
                    fname = parts[5]
                    if fname in ('stems-processor', 'stems-child-process.sqsh.signed', 'stems-processor.sqsh.signed', 'stems-processor.tar.zst'):
                        found_paths.append(d.rstrip('/') + '/' + fname)
        if not found_paths:
            raise ValueError(
                'this Engine OS firmware .img does not bundle stems-processor '
                '(official Engine OS 5.3+/5.4+ decks download the signed stems-processor.sqsh.signed package separately at runtime; '
                'supply that .sqsh.signed or .tar.zst package with --engine-stems-package instead)'
            )
        ext_out = os.path.join(out_dir, 'rootfs')
        os.makedirs(ext_out, exist_ok=True)
        for remote_p in found_paths:
            base = os.path.basename(remote_p)
            local_p = os.path.join(ext_out, base)
            subprocess.run([debugfs, '-R', f'dump "{remote_p}" "{local_p}"', rootfs_path],
                           stdout=subprocess.PIPE, stderr=subprocess.PIPE, check=True)
            if base == 'stems-processor':
                os.chmod(local_p, 0o755)
        return
    raise ValueError('unrecognized rootfs filesystem inside Engine OS firmware .img')


def _find_processor_in_tree(root_dir, allow_nested=True, tmp_dir=None, out_dir=None, depth=0):
    """Search root_dir for stems-processor(.exe), optionally unpacking one nested archive."""
    names = ('stems-processor.exe', 'stems-processor')
    nested_archives = []
    for base, _dirs, files in os.walk(root_dir):
        for target in names:
            if target in files:
                full = os.path.join(base, target)
                if os.path.isfile(full):
                    return full
        if allow_nested and depth < 2:
            for fname in files:
                lower = fname.lower()
                if lower.endswith(('.sqsh.signed', '.sqsh', '.tar.zst', '.tar.zstd', '.zip', '.pkg', '.tar.gz', '.tgz', '.tar.xz')):
                    if 'stem' in lower or lower.endswith('.pkg'):
                        nested_archives.append(os.path.join(base, fname))
    if allow_nested and depth < 2 and tmp_dir and out_dir:
        for idx, arc in enumerate(nested_archives):
            sub_out = os.path.join(out_dir, f'nested_{depth}_{idx}')
            os.makedirs(sub_out, exist_ok=True)
            try:
                found = _unpack_into(arc, sub_out, tmp_dir, depth=depth + 1)
                if found:
                    return found
            except ValueError:
                continue
    return None


def _unpack_into(source_path, out_dir, tmp_dir, depth=0):
    if os.path.isdir(source_path):
        found = _find_processor_in_tree(source_path, allow_nested=True, tmp_dir=tmp_dir, out_dir=out_dir, depth=depth)
        if not found:
            raise ValueError(f'no stems-processor binary found under directory: {source_path}')
        return found

    lower = source_path.lower()
    with open(source_path, 'rb') as f:
        magic = f.read(8)

    base_lower = os.path.basename(lower)
    if base_lower in ('stems-processor', 'stems-processor.exe'):
        return source_path
    if magic.startswith(ELF_MAGIC) or magic[:4] in MACHO_MAGICS:
        return source_path

    if magic.startswith(AZSI_MAGIC) or magic.startswith(SQUASHFS_MAGIC) or lower.endswith(('.sqsh.signed', '.sqsh')):
        _extract_squashfs(source_path, out_dir, tmp_dir)
    elif magic.startswith(ZSTD_MAGIC) or lower.endswith(('.tar.zst', '.tar.zstd', '.zst')):
        _extract_tar_zst(source_path, out_dir, tmp_dir)
    elif magic.startswith(ZIP_MAGIC) or lower.endswith('.zip'):
        _extract_zip(source_path, out_dir)
    elif lower.endswith('.dmg'):
        return _extract_dmg(source_path, out_dir, tmp_dir, depth=depth)
    elif lower.endswith('.pkg'):
        _extract_pkg(source_path, out_dir)
    elif lower.endswith(('.msi', '.exe')):
        _extract_windows_installer(source_path, out_dir)
    elif magic.startswith((AZ0X_MAGIC, AZ01_MAGIC)) or lower.endswith('.img'):
        _extract_engine_img(source_path, out_dir, tmp_dir)
    elif lower.endswith(('.tar', '.tar.gz', '.tgz', '.tar.xz', '.txz', '.tar.bz2')) or tarfile.is_tarfile(source_path):
        _extract_tar(source_path, out_dir)
    else:
        raise ValueError(f'unsupported official stems package format: {source_path}')

    found = _find_processor_in_tree(out_dir, allow_nested=True, tmp_dir=tmp_dir, out_dir=out_dir, depth=depth)
    if not found:
        raise ValueError(f'no stems-processor executable found inside: {source_path}')
    return found


def _should_copy_sibling(entry_name, entry_path):
    if not os.path.isfile(entry_path):
        return False
    lower = entry_name.lower()
    if '.so.' in lower:
        return True
    return any(lower.endswith(ext) for ext in _SIDECAR_EXTS)


def extract_official_processor(source, dest_dir=None, check_arch=True, platform_sys=None, machine=None, opener=None):
    """Extract a user-supplied official stems-processor package/URL into dest_dir.

    Copies stems-processor(.exe) and sibling runtime libraries/model files into
    dest_dir (default ~/.enginex-stems/official), validates host architecture
    when check_arch is True, and returns the installed executable path.
    """
    source_str = str(source or '').strip()
    if not source_str:
        raise ValueError('official stems source path or URL is required')
    plat = (platform_sys or sys.platform).lower()
    dest = os.path.abspath(os.path.expanduser(dest_dir or official_install_dir()))

    with tempfile.TemporaryDirectory(prefix='enginex-official-stems-') as tmp_dir:
        if _is_url(source_str):
            local_source = _download_to(source_str, tmp_dir, opener=opener)
        else:
            local_source = os.path.abspath(os.path.expanduser(source_str))
            if not os.path.exists(local_source):
                raise ValueError(f'official stems source not found: {source_str}')

        unpack_dir = os.path.join(tmp_dir, 'unpack')
        os.makedirs(unpack_dir, exist_ok=True)
        found = _unpack_into(local_source, unpack_dir, tmp_dir)

        if check_arch:
            ok, reason = check_binary_compatible(found, platform_sys=plat, machine=machine)
            if not ok:
                raise ValueError(reason)

        os.makedirs(dest, exist_ok=True)
        src_dir = os.path.dirname(os.path.abspath(found))
        target_name = exe_name(plat)
        if os.path.basename(found).lower().endswith('.exe'):
            target_name = 'stems-processor.exe'
        installed = os.path.join(dest, target_name)

        def _copy_file(src_f, dst_f, make_exec=False):
            if os.path.abspath(src_f) == os.path.abspath(dst_f):
                return
            tmp_f = dst_f + '.tmp'
            shutil.copy2(src_f, tmp_f)
            if not plat.startswith('win'):
                st = os.stat(tmp_f)
                if make_exec:
                    os.chmod(tmp_f, (st.st_mode & 0o777) | 0o755)
                else:
                    os.chmod(tmp_f, (st.st_mode & 0o777) | 0o644)
            os.replace(tmp_f, dst_f)

        _copy_file(found, installed, make_exec=True)

        try:
            entries = sorted(os.listdir(src_dir))
        except OSError:
            entries = []
        for name in entries:
            if name == os.path.basename(found):
                continue
            cand = os.path.join(src_dir, name)
            if _should_copy_sibling(name, cand):
                _copy_file(cand, os.path.join(dest, name), make_exec=False)

        return os.path.abspath(installed)


def _main(argv=None):
    import argparse
    p = argparse.ArgumentParser(description='Locate or extract a user-supplied official Engine stems-processor.')
    p.add_argument('--find', action='store_true', help='Print the discovered local official stems-processor path')
    p.add_argument('--explicit', default='', help='Explicit stems-processor binary or directory')
    p.add_argument('--extract', default='', help='Extract official stems-processor from a local file or runtime-supplied HTTP(S) URL')
    p.add_argument('--dest', default='', help='Destination directory for --extract (default ~/.enginex-stems/official)')
    p.add_argument('--no-arch-check', action='store_true', help='Skip host architecture verification during --extract')
    args = p.parse_args(argv)
    if args.extract:
        try:
            installed = extract_official_processor(
                args.extract,
                dest_dir=args.dest or None,
                check_arch=not args.no_arch_check,
            )
        except Exception as e:
            print(str(e), file=sys.stderr)
            return 1
        print(installed)
        return 0
    if args.find:
        found = find_official_processor(explicit=args.explicit or None)
        if not found:
            return 1
        print(found)
        return 0
    p.print_help(sys.stderr)
    return 2


if __name__ == '__main__':
    raise SystemExit(_main())
