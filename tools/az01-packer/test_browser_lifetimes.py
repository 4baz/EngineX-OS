"""The browser screens never use something of Engine's after Engine let go of it (restarts when a drive was changed or pulled).

Each test plays the moment itself: what the screen keeps, what Engine does meanwhile, what the screen does then. The stand-ins throw
where the real Engine reads freed memory or dies."""
import importlib.util
import re
import shutil
import subprocess
import sys
import unittest
from pathlib import Path

HERE = Path(__file__).resolve().parent
sys.path.insert(0, str(HERE))
from legacy_names import LAB  # noqa: E402

spec = importlib.util.spec_from_file_location("build_packs_lifetimes", HERE.parent / "ui-mod/build_packs.py")
bp = importlib.util.module_from_spec(spec)
spec.loader.exec_module(bp)

QRC = Path(LAB) / "5.4.0/qrc"
VIEWS = bp.ROOT + "Views/"
# The lines of stock's files the patches go into, for a host without the firmware lab.
STOCK = {
    bp.ROOT + "Items/MessageBoxes/RekordBoxImportDialog.qml": """Item {
    Connections {
        function onRequestChanged(devicePath) {
            let wasRekordBoxDatabaseImportedBefore = false
        }
    }
}
""",
    **{VIEWS + "BrowseView/Components/" + name + ".qml": """BreadcrumbView {
    onSwipedLeft: index => {
        controller.removeList(index)
    }
}
""" for name in ("Craylist", "Historylist")},
}


def patched(rel):
    whole = (QRC / rel).is_file()
    text = (QRC / rel).read_text() if whole else STOCK[rel]
    for old, new in bp.edits(False).get(rel, []):
        if whole or old.strip() in STOCK[rel].replace("    ", "\t"):
            text = bp.patch(text, old, new, rel)
    return text


def block(text, marker):
    """The braces after marker, with them."""
    start = text.index("{", text.index(marker))
    depth = 0
    for at in range(start, len(text)):
        depth += {"{": 1, "}": -1}.get(text[at], 0)
        if depth == 0:
            return text[start:at + 1]
    raise ValueError(marker)


@unittest.skipUnless(shutil.which("node"), "Node is required to run the screens' JavaScript")
class BrowserLifetimesTest(unittest.TestCase):
    def node(self, script):
        r = subprocess.run(["node", "-e", script], capture_output=True, text=True)
        self.assertEqual(r.returncode, 0, r.stderr)

    def test_a_rekordbox_stick_is_answered_after_engine_took_it_in(self):
        """Engine asks "import?" while it takes the stick in, often before the stick's playlists are there. Two sticks at once: both."""
        text = patched(bp.ROOT + "Items/MessageBoxes/RekordBoxImportDialog.qml")
        body = block(text, "function onRequestChanged(devicePath)")
        self.node("""
const assert = require('node:assert/strict');
let inside = false, later = [], did = [];
const call = what => { if (inside) throw new Error(what + ' from inside the signal'); did.push(what) };
// Qt.callLater: a function that already waits is not queued again.
const Qt = {callLater: f => { if (later.indexOf(f) < 0) later.push(f) }};
const Prompt = {}, PlanckGUI = {views: {prompts: {post: () => { throw new Error('the import prompt') }}}};
const Planck = {librarianController: {allowDeviceForNfs: p => call('allow ' + p), devicesController: {triggerDeviceAutoSelection: () => call('select')}}};
function onRequestChanged(devicePath) BODY
for (const p of ['/media/RB 1', '/media/RB 2']) { inside = true; onRequestChanged(p); inside = false }
assert.deepEqual(did, []);
for (const f of later.splice(0)) f();
assert.deepEqual(did, ['allow /media/RB 1', 'select', 'allow /media/RB 2', 'select']);
""".replace("BODY", body))
        self.assertEqual((HERE.parent / "ui-mod/build_packs.py").read_text().count("triggerDeviceAutoSelection()"), 1, "one answer for every pack")

    def test_no_list_is_removed_when_its_drive_went(self):
        """"Yes" to "Remove Playlist?", and the drive goes while "Removed" still slides over the row: Engine dies on a list that is none."""
        for name in ("Craylist", "Historylist"):
            with self.subTest(list=name):
                body = block(patched(VIEWS + "BrowseView/Components/" + name + ".qml"), "onSwipedLeft: index =>")
                self.node("""
const assert = require('node:assert/strict');
const did = [];
const controller = {removeList: i => { if (!i || !i.valid) throw new Error('removeList without a list'); did.push(i.row) }};
const removed = index => BODY;
for (const index of [{valid: false, row: -1}, null, undefined, {valid: true, row: 3}]) removed(index);
assert.deepEqual(did, [3]);
""".replace("BODY", body))

    def test_the_search_menu_outlives_its_search_page(self):
        """The page goes with the drive or the browser, its menu of search fields stays open: a tap there finds no page."""
        new = "\n".join(new for _old, new in bp.edits(False)[VIEWS + "BrowseView/Components/Search.qml"])
        body = block(new, "dialog.searchConstraintChanged.connect(function ()")
        self.node("""
const assert = require('node:assert/strict');
const dialog = {searchConstraint: {song: true}};
let search = {scSyncingSearchFields: false}, searchConstraints = {}, saved = [];
const root = {scSaveSearchFields: f => saved.push(f)};
const changed = () => BODY;
changed();
assert.deepEqual(saved, [['song']]);
search = null;  // what the id is once the page is gone
changed();
assert.equal(saved.length, 1);
""".replace("BODY", body))


if __name__ == "__main__":
    unittest.main()
