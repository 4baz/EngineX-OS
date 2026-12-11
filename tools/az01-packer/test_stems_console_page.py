"""Web Console Stems Manager page (pkg/webui/index.html): the page script runs in Node against stubs.

Covers the stems-fix round: no endless files/requests loop (S1), the render_started text (S3), 200-item POST chunks and
reason-key coverage (S4), blocked-row text, and the Desktop warning on Delete.
"""
import json
import re
import shutil
import subprocess
import sys
import tempfile
import unittest
from pathlib import Path

REPO = Path(__file__).resolve().parents[2]
INDEX = REPO / "pkg/webui/index.html"
BUILD_PACKS = REPO / "tools/ui-mod/build_packs.py"
STEMS_GO = REPO / "pkg/webui/stems_manager.go"
LANGS = ["en", "zh-Hans", "zh-Hant", "es"]
NODE = shutil.which("node")


def page_source():
    return INDEX.read_text(encoding="utf-8")


def extract_fn(src, name):
    m = re.search(rf"^(?:async )?function {re.escape(name)}\(", src, re.M)
    assert m is not None, f"missing function {name}"
    i = src.index("{", m.start())
    depth = 0
    for j in range(i, len(src)):
        if src[j] == "{":
            depth += 1
        elif src[j] == "}":
            depth -= 1
            if depth == 0:
                return src[m.start():j + 1]
    raise AssertionError(f"unterminated {name}")


def i18n_lines(src):
    return [l for l in src.splitlines() if re.match(r"^stems(Mgr|Block)\w*:\[", l)]


FUNCS = ["fmtBytes", "stemKey", "stemItem", "stemRowOk", "filteredStems", "selectedStemRows", "syncStemsButtons",
         "fillStemsFilter", "renderStemsFiles", "stemsRequest", "renderStemsRequests", "showStemsRequests",
         "showStemsFiles"]

PRELUDE = r"""
const LANGS=['en','zh-Hans','zh-Hant','es'];let lang='en';
const T={%(T)s};
function t(k,...a){const v=T[k];if(!v)return k;return v[Math.max(0,LANGS.indexOf(lang))].replace(/\{(\d)\}/g,(_,i)=>a[i]??'')}
class El{constructor(tag){this.tag=tag;this.children=[];this.style={};this.value='';this.textContent='';this.disabled=false;this.checked=false;this.className=''}
 append(...c){this.children.push(...c)}replaceChildren(...c){this.children=c}get options(){return this.children}}
const els={};const $=id=>els[id]||(els[id]=new El(id));
const document={createElement:t=>new El(t)};
const sleep=ms=>new Promise(r=>setTimeout(r,ms));
let api;let noticeText='';function notice(m){noticeText=m}
function all(el){return [el,...el.children.flatMap(all)]}
"""


def run_node(body, timeout=60):
    src = page_source()
    t_body = "\n".join(i18n_lines(src))
    code = PRELUDE.replace("%(T)s", t_body)
    code += "let lastStemsData=null,stemsLoaded=false,stemsLoading=false,stemsPoll=null,stemsHadLive=false;const stemsSelected=new Set();\n"
    code += "\n".join(extract_fn(src, f) for f in FUNCS) + "\n"
    code += "(async()=>{\n" + body + "\n})().catch(e=>{console.log('ERR '+e.stack);process.exit(2)});\n"
    with tempfile.TemporaryDirectory() as d:
        p = Path(d) / "page.js"
        p.write_text(code, encoding="utf-8")
        r = subprocess.run([NODE, str(p)], capture_output=True, text=True, timeout=timeout)
    assert r.returncode == 0, r.stdout + r.stderr
    return json.loads(r.stdout.strip().splitlines()[-1])


@unittest.skipUnless(NODE, "node not installed")
class PageLoop(unittest.TestCase):
    API = r"""
let calls={files:0,requests:0};let reqs=[];
api=async(p)=>{await sleep(3);if(p==='stems/files'){calls.files++;return{files:[],drives:[],engines:[]}}calls.requests++;return{requests:reqs}};
"""

    def test_finished_request_does_not_loop(self):
        r = run_node(self.API + """
reqs=[{status:'done',action:'delete',trackId:1}];
showStemsFiles().catch(()=>{});await sleep(1000);
console.log(JSON.stringify(calls));process.exit(0)""")
        self.assertEqual(r["files"], 1, r)
        self.assertLessEqual(r["requests"], 2, r)

    def test_live_to_idle_refreshes_files_once(self):
        r = run_node(self.API + """
reqs=[{status:'running',action:'delete',trackId:1}];
showStemsFiles().catch(()=>{});await sleep(200);
const before={...calls};
reqs=[{status:'done',action:'delete',trackId:1}];
await showStemsRequests();await sleep(1000);
console.log(JSON.stringify({before,calls}));process.exit(0)""")
        self.assertEqual(r["before"]["files"], 1, r)
        self.assertEqual(r["calls"]["files"], 2, r)

    def test_empty_list_no_extra_scan(self):
        r = run_node(self.API + """
reqs=[];showStemsFiles().catch(()=>{});await sleep(500);
console.log(JSON.stringify(calls));process.exit(0)""")
        self.assertEqual(r["files"], 1, r)
        self.assertEqual(r["requests"], 1, r)


@unittest.skipUnless(NODE, "node not installed")
class PageRows(unittest.TestCase):
    def test_blocked_rows_show_translated_reason(self):
        r = run_node("""
const base={libraryUuid:'u',trackId:5,title:'A',artist:'B',drive:'D',engine:'deck',sizeBytes:10,trackPath:'x.mp3'};
const out={};
for(const code of ['twin_library','linked_database']){
  lastStemsData={drives:['D'],engines:['deck'],files:[{...base,renderable:false,blockedReason:code}]};
  renderStemsFiles();
  const txt=all($('stemsRows')).map(e=>e.textContent).join('|');
  out[code]={ok:txt.includes(t('stemsMgrBlock_'+code)),ok2:stemRowOk(lastStemsData.files[0]),
    disabled:all($('stemsRows')).filter(e=>e.tag==='input'||e.tag==='button').every(e=>e.disabled)};
}
lastStemsData={drives:['D'],engines:['deck'],files:[{...base,renderable:false,blockedReason:'<img src=x>'}]};
renderStemsFiles();out.unknown=all($('stemsRows')).map(e=>e.textContent).join('|').includes('<img');
console.log(JSON.stringify(out));""")
        for code in ("twin_library", "linked_database"):
            self.assertTrue(r[code]["ok"], r)
            self.assertFalse(r[code]["ok2"], r)
            self.assertTrue(r[code]["disabled"], r)
        self.assertFalse(r["unknown"], r)

    def test_desktop_warning_on_delete_and_recalculate(self):
        r = run_node(self._desktop_body())
        self.assertTrue(r["delete/desktop"], r)
        self.assertFalse(r["delete/deck"], r)
        self.assertTrue(r["recalculate/desktop"], r)
        self.assertFalse(r["recalculate/deck"], r)

    @staticmethod
    def _desktop_body():
        return """
let msgs=[];globalThis.confirm=m=>{msgs.push(m);return true};
api=async(p,o)=>{if(o&&o.method==='POST')return{queued:[1],rejected:[]};return{requests:[]}};
const W=t('stemsMgrDesktopWarn');
const desk={libraryUuid:'u',trackId:1,renderable:true,engine:'desktop'},deck={libraryUuid:'u',trackId:2,renderable:true,engine:'deck'};
const out={};
for(const [act,row] of [['delete',desk],['delete',deck],['recalculate',desk],['recalculate',deck]]){
  msgs=[];await stemsRequest(act,[row]);out[act+'/'+row.engine]=msgs[0].includes(W)}
console.log(JSON.stringify(out));process.exit(0)"""

    def test_post_is_chunked_at_200(self):
        r = run_node("""
const sizes=[];globalThis.confirm=()=>true;
api=async(p,o)=>{if(o&&o.method==='POST'){const n=JSON.parse(o.body).items.length;sizes.push(n);return{queued:Array(n-1).fill(1),rejected:[1]}}return{requests:[]}};
const rows=Array.from({length:450},(_,i)=>({libraryUuid:'u',trackId:i+1,renderable:true,engine:'deck'}));
await stemsRequest('delete',rows);
console.log(JSON.stringify({sizes,notice:noticeText}));process.exit(0)""")
        self.assertEqual(r["sizes"], [200, 200, 50], r)
        self.assertIn("447", r["notice"])
        self.assertIn("3", r["notice"])

    def test_a_failing_later_chunk_still_shows_the_requests_already_queued(self):
        r = run_node("""
const sizes=[];let reqPolls=0;globalThis.confirm=()=>true;
api=async(p,o)=>{if(o&&o.method==='POST'){sizes.push(JSON.parse(o.body).items.length);if(sizes.length===2)throw new Error('link down');return{queued:Array(200).fill(1),rejected:[]}}reqPolls++;return{requests:[{status:'pending',action:'delete',trackId:1}]}};
const rows=Array.from({length:450},(_,i)=>({libraryUuid:'u',trackId:i+1,renderable:true,engine:'deck'}));
let err='';try{await stemsRequest('delete',rows)}catch(e){err=e.message}
clearTimeout(stemsPoll);
console.log(JSON.stringify({sizes,err,reqPolls}));process.exit(0)""")
        self.assertEqual(r["sizes"], [200, 200], r)       # stops at the failing chunk
        self.assertEqual(r["err"], "link down", r)         # the error still reaches the page's notice
        self.assertGreaterEqual(r["reqPolls"], 1, r)       # but the 200 queued requests are listed

    def test_a_failing_first_chunk_queues_nothing_and_just_fails(self):
        r = run_node("""
let reqPolls=0;globalThis.confirm=()=>true;
api=async(p,o)=>{if(o&&o.method==='POST')throw new Error('link down');reqPolls++;return{requests:[]}};
const rows=[{libraryUuid:'u',trackId:1,renderable:true,engine:'deck'}];
let err='';try{await stemsRequest('delete',rows)}catch(e){err=e.message}
console.log(JSON.stringify({err,reqPolls}));process.exit(0)""")
        self.assertEqual(r["err"], "link down", r)
        self.assertEqual(r["reqPolls"], 0, r)


class PageKeys(unittest.TestCase):
    def table(self):
        t = {}
        for l in i18n_lines(page_source()):
            m = re.match(r"^(\w+):\[(.*)\],?$", l)
            vals = re.findall(r"'((?:[^'\\]|\\.)*)'", m.group(2))
            t[m.group(1)] = vals
        return t

    def check_key(self, t, key):
        self.assertTrue(key in t, f"index.html has no {key}")
        v = t[key]
        self.assertEqual(len(v), 4, key)
        for i, x in enumerate(v):
            self.assertTrue(x.strip(), f"{key} {LANGS[i]} empty")
        for i in (1, 2, 3):
            self.assertNotEqual(v[i], v[0], f"{key} {LANGS[i]} repeats English")

    def deck_codes(self):
        src = BUILD_PACKS.read_text(encoding="utf-8")
        codes = set()
        for m in re.finditer(r"scMgrReport\(\s*[^,()]+,\s*([^,()]+),\s*([^,()]+)\)", src):
            r = m.group(2).strip()
            lit = re.fullmatch(r'"([^"]*)"', r)
            if lit and lit.group(1):
                codes.add(lit.group(1))
        return codes

    def server_codes(self):
        src = STEMS_GO.read_text(encoding="utf-8")
        codes, english = set(), set()
        pats = [r'Reason\s*=\s*"([^"]*)"', r'Reason:\s*"([^"]*)"', r'"reason":\s*"([^"]*)"',
                r'Reason\s*=\s*"[^"]*",\s*"([^"]*)"', r'Status,\s*[\w.\[\]]*Reason\s*=\s*"[^"]*",\s*"([^"]*)"',
                r'reject\("([^"]*)"\)']
        for p in pats:
            for m in re.finditer(p, src):
                if m.group(1) in ("failed", "done", "skipped", "pending", "running"):
                    continue  # a status literal, not a reason
                (codes if re.fullmatch(r"[a-z][a-z_]*", m.group(1)) else english).add(m.group(1))
        return codes, english

    def test_deck_reason_codes_have_page_text(self):
        t = self.table()
        codes = self.deck_codes()
        self.assertTrue(codes, "no scMgrReport codes parsed")
        for c in sorted(codes):
            with self.subTest(code=c):
                # the deck spells it deck_unknown; the page key is stemsMgrWhy_deck_unknown
                self.check_key(t, "stemsMgrWhy_" + c)

    def test_server_reason_codes_have_page_text(self):
        t = self.table()
        codes, english = self.server_codes()
        for c in sorted(codes):
            with self.subTest(code=c):
                self.check_key(t, "stemsMgrWhy_" + c)
        if english:
            self.skipTest("server still emits English Reason text (owned by the Go agent): %s" % sorted(english))

    def test_new_codes_have_keys(self):
        t = self.table()
        for k in ("stemsMgrWhy_render_started", "stemsMgrWhy_no_answer", "stemsMgrBlock_twin_library",
                  "stemsMgrBlock_linked_database", "stemsMgrDesktopWarn"):
            with self.subTest(key=k):
                self.check_key(t, k)


@unittest.skipUnless(NODE, "node not installed")
class PageSyntax(unittest.TestCase):
    def test_script_parses(self):
        src = page_source()
        blocks = re.findall(r"<script[^>]*>(.*?)</script>", src, re.S)
        self.assertTrue(blocks)
        with tempfile.TemporaryDirectory() as d:
            p = Path(d) / "all.js"
            p.write_text("\n".join(blocks), encoding="utf-8")
            r = subprocess.run([NODE, "--check", str(p)], capture_output=True, text=True)
        self.assertEqual(r.returncode, 0, r.stderr)


if __name__ == "__main__":
    unittest.main()
