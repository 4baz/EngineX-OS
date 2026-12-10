"""Tests of gen2_gate_tool.py, the helper of release-gate-gen2.sh (pure Python, no root, no rootfs)."""
import contextlib
import gzip
import hashlib
import io
import json
import os
import sys
import tarfile
import tempfile
import unittest
from pathlib import Path

HERE = Path(__file__).resolve().parent
sys.path.insert(0, str(HERE))
import gen2_gate_tool as tool

NEEDLE = 'Description=EngineX Stream Sync & Audio Analyzer Console\nAfter=local-fs.target\n'
TOP = 'SCLIVE4-9.9.9.9-EngineX-OS-Data-Bundle'


def elf(machine):
    return b'\x7fELF' + bytes(14) + machine.to_bytes(2, 'little') + bytes(8)


def make_image(path, machine=40, version='9.9.9.9', needle=True):
    files = {
        'bin/enginex-suite': elf(machine),
        'boot-activate.sh': ('#!/bin/sh\ncat <<EOF > /run/systemd/system/x.service\n[Unit]\n' + (NEEDLE if needle else '') + 'EOF\n').encode(),
        'version.txt': version.encode() + b'\n', 'model': b'SCLIVE4\n', 'release-tag': b'v' + version.encode() + b'\n',
    }
    files['SHA256SUMS'] = ''.join('%s  %s\n' % (hashlib.sha256(d).hexdigest(), n) for n, d in sorted(files.items())).encode()
    buf = io.BytesIO()
    with gzip.GzipFile(filename='', fileobj=buf, mode='wb', mtime=0) as gz, tarfile.open(fileobj=gz, mode='w') as tar:
        for d in (TOP, TOP + '/bin'):
            info = tarfile.TarInfo(d)
            info.type = tarfile.DIRTYPE
            tar.addfile(info)
        for n, d in sorted(files.items()):
            info = tarfile.TarInfo('%s/%s' % (TOP, n))
            info.size = len(d)
            tar.addfile(info, io.BytesIO(d))
    tool.write_image(path, buf.getvalue(), {'prefix': 'SCLIVE4', 'version': version})


def run(argv):
    out = io.StringIO()
    with contextlib.redirect_stdout(out):
        rc = tool.main(argv)
    return rc, out.getvalue()


class ImageTests(unittest.TestCase):
    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.img = os.path.join(self.tmp.name, 'a-Update.img')
        make_image(self.img)

    def tearDown(self):
        self.tmp.cleanup()

    def info(self, path):
        rc, out = run(['image', path])
        self.assertEqual(rc, 0)
        return json.loads(out)

    def test_good_image(self):
        j = self.info(self.img)
        self.assertTrue(j['payload_sha256_ok'])
        self.assertEqual((j['header']['prefix'], j['header']['version'], j['model'], j['version']), ('SCLIVE4', '9.9.9.9', 'SCLIVE4', '9.9.9.9'))
        self.assertEqual((j['manifest_mismatch'], j['unlisted'], j['elf_machines']), ([], [], {'bin/enginex-suite': 40}))

    def test_corrupt_is_caught_by_the_header_digest(self):
        bad = os.path.join(self.tmp.name, 'bad.img')
        self.assertEqual(run(['break-image', self.img, bad, 'corrupt'])[0], 0)
        self.assertFalse(self.info(bad)['payload_sha256_ok'])

    def test_requires_fixture_is_well_formed_but_hard_requires_a_stock_unit(self):
        bad = os.path.join(self.tmp.name, 'req.img')
        self.assertEqual(run(['break-image', self.img, bad, 'requires'])[0], 0)
        j = self.info(bad)
        # Every digest is right: only the unit text differs, so only the audit can notice it.
        self.assertTrue(j['payload_sha256_ok'])
        self.assertEqual((j['manifest_mismatch'], j['unlisted']), ([], []))
        _, payload = tool.read_image(bad)
        files, _ = tool.bundle_files(payload)
        self.assertIn(b'Requires=var.mount\n', files['boot-activate.sh'])

    def test_requires_fixture_refuses_a_bundle_without_the_unit_it_edits(self):
        plain = os.path.join(self.tmp.name, 'plain.img')
        make_image(plain, needle=False)
        with self.assertRaises(SystemExit):
            run(['break-image', plain, os.path.join(self.tmp.name, 'o.img'), 'requires'])


class UnitTests(unittest.TestCase):
    def test_env_and_exec_with_a_dropin_reset(self):
        with tempfile.TemporaryDirectory() as d:
            base, drop = Path(d, 'a.service'), Path(d, '99.conf')
            base.write_text('[Service]\nExecStart=/old --x\nEnvironment=A=1\n')
            drop.write_text('[Service]\nExecStart=\nExecStart=/new "q" \\\n  --y\nEnvironment="B=two words" C=3\nEnvironmentFile=-/nope\nExecStartPre=-/bin/true\n')
            rc, out = run(['unit-exec', str(base), str(drop), '--key', 'ExecStart'])
            self.assertEqual(out.split('\n')[0], '/new "q"    --y')
            rc, out = run(['unit-exec', str(base), str(drop), '--key', 'ExecStartPre'])
            self.assertEqual(out.strip(), '-/bin/true')
            out = io.StringIO()
            with contextlib.redirect_stdout(out):
                tool.cmd_unit_env(type('A', (), {'files': [str(base), str(drop)], 'root': d})())
            self.assertEqual(out.getvalue().split('\0')[:-1], ['A=1', 'B=two words', 'C=3'])


class AuditTests(unittest.TestCase):
    def tree(self, unit_lines):
        d = tempfile.TemporaryDirectory()
        self.addCleanup(d.cleanup)
        r = Path(d.name)
        for p in ('usr/lib/systemd/system', 'run/systemd/system', 'bin', 'data/enginex/bundle/bin', 'etc'):
            (r / p).mkdir(parents=True)
        (r / 'usr/lib/systemd/system/engine.service').write_text('[Service]\nExecStart=/bin/true\n')
        (r / 'bin/sh').write_text('#!/bin/sh\n')
        (r / 'bin/true').write_text('')
        (r / 'data/enginex/bundle/bin/stream-sync').write_text('#!/bin/sh\n')
        (r / 'run/systemd/system/enginex-stream-sync.service').write_text(
            '[Unit]\n%s\n[Service]\nExecStart=/data/enginex/bundle/bin/stream-sync --listen :8080\n' % unit_lines)
        return str(r)

    def test_soft_dependencies_on_stock_units_pass(self):
        rc, out = run(['audit', self.tree('After=engine.service local-fs.target\nWants=engine.service')])
        self.assertEqual((rc, [l for l in out.splitlines() if l.startswith('FAIL')]), (0, []), out)

    def test_hard_requires_on_a_stock_unit_fails(self):
        rc, out = run(['audit', self.tree('Requires=engine.service')])
        self.assertEqual(rc, 1)
        self.assertIn('is a vendor unit', out)

    def test_hard_requires_on_a_missing_unit_fails(self):
        rc, out = run(['audit', self.tree('Requires=var.mount')])
        self.assertEqual(rc, 1)
        self.assertTrue([l for l in out.splitlines() if l.startswith('FAIL')], out)

    def test_missing_exec_command_fails(self):
        root = self.tree('After=engine.service')
        os.remove(os.path.join(root, 'data/enginex/bundle/bin/stream-sync'))
        rc, out = run(['audit', root])
        self.assertEqual(rc, 1)
        self.assertIn('not found', out)

    def test_bundle_scripts_may_call_the_bundles_own_programs_but_not_missing_stock_tools(self):
        root = self.tree('After=engine.service')
        script = Path(root, 'data/enginex/bundle/boot-activate.sh')
        script.write_text('#!/bin/sh\n"$(dirname "$0")/bin/stream-sync" --x\nexec "$d"/bin/stream-sync.\n')
        rc, out = run(['audit', root])
        self.assertEqual((rc, [l for l in out.splitlines() if l.startswith('FAIL')]), (0, []), out)
        script.write_text('#!/bin/sh\n/usr/bin/no-such-stock-tool --x\n')
        rc, out = run(['audit', root])
        self.assertEqual(rc, 1)
        self.assertIn('no-such-stock-tool', out)

    def test_a_tool_the_stock_engine_script_names_without_shipping_it_is_not_a_failure(self):
        # AZ04 base: the stock UpdateFromUrl branch calls /usr/bin/planck-remote-screen, which the base lacks, and
        # the bundle's boot-activate.sh only carries a sed pattern for that line.
        root = self.tree('After=engine.service')
        engine = Path(root, 'usr/Engine/Scripts/engine')
        engine.parent.mkdir(parents=True)
        engine.write_text('#!/bin/sh\n/usr/bin/planck-remote-screen --update "$F"\n')
        script = Path(root, 'data/enginex/bundle/boot-activate.sh')
        script.write_text('#!/bin/sh\nsed -i -E "s|/usr/bin/planck-remote-screen|x|" /usr/Engine/Scripts/engine\n')
        rc, out = run(['audit', root])
        self.assertEqual((rc, [l for l in out.splitlines() if l.startswith('FAIL')]), (0, []), out)
        script.write_text('#!/bin/sh\n/usr/bin/no-such-stock-tool --x\n')
        self.assertEqual(run(['audit', root])[0], 1)

    def test_nothing_generated_is_a_failure(self):
        root = self.tree('After=engine.service')
        os.remove(os.path.join(root, 'run/systemd/system/enginex-stream-sync.service'))
        self.assertEqual(run(['audit', root])[0], 1)


if __name__ == '__main__':
    unittest.main()
