"""Issue #8: a Web Console Stems request acts only on the very track the server verified.

The server pins the track when the request is made (library UUID, track number, library folder, audio file) and carries the pin
in the request (stemsPin in pkg/webui/stems_manager.go). The deck keeps that identity with the universal id it finds
(scMgrMaps) and gives it to scReBegin, which resolves the slot again right before removeStemsFromDrive; the flow compares it once
more before startRenderTracks. A slot that now holds another library, or a drive that reuses the library UUID and track number
with another folder or file, is refused with "changed" and nothing is removed.

The generated QML functions of tools/ui-mod/build_packs.py run in Node against the Engine mocks of test_stems_manager_qml.py.
"""
import shutil
import unittest

from test_stems_manager_qml import SLOTS, run

# Slot 0 holds the internal library, slot 1 a USB stick (see SLOTS). `flip` swaps what Engine says after the deck verified the
# request: the first read of a deck's state (the occupancy check, between scMgrMaps and scReBegin) changes the slot's library.
PIN = r"""
const flipAt = {armed: false, done: false, change: null};
const realGet = Planck.getProperty;
Planck.getProperty = path => {
  if (flipAt.armed && !flipAt.done) { flipAt.done = true; flipAt.change(); }
  return realGet(path);
};
const flip = change => Object.assign(flipAt, {armed: true, done: false, change});
const usb = (id, action, extra) => Object.assign(slotReq(id, action, 'usb-uuid', 42, 1), extra || {});
const clean = () => { log.length = 0; sent.length = 0; scReFlow = null; scReFlowPin = null; scReRender = null; scReOpenAt = {}; scReStaleUid = '';
  timerArmed = false; renderTimerArmed = false; flipAt.armed = false; slotUuid[1] = 'usb-uuid'; };
scStemSlots = {1: {uuid: 'usb-uuid', base: U, at: 0}};
"""


@unittest.skipUnless(shutil.which("node"), "Node is required")
class ConsolePinTest(unittest.TestCase):
    def js(self, body):
        res = run(SLOTS + PIN + body)
        self.assertEqual(res.returncode, 0, res.stderr[-3000:])

    def test_a_usb_track_delete_and_recalculate_run_when_nothing_changed_and_only_then(self):
        self.js(r"""
// Delete: Engine's removal for the stick's own universal id, the pinned folder and file carried into the flow, then done.
clean();
scMgrStart(usb('d1', 'delete'));
assert.deepEqual(log, [['remove', String(U + 42)]]);
assert.equal(scReFlowPin.root, '/lib1'); assert.equal(scReFlowPin.uri, '/media/S1/Song42.flac'); assert.equal(scReFlowPin.uuid, 'usb-uuid');
scReRemoved([U + 42]);
assert.deepEqual(sent, [{id: 'd1', status: 'done', reason: ''}]);
// Recalculate: removal, render, and Engine naming the track confirm it.
clean();
scMgrStart(usb('r1', 'recalculate'));
scReRemoved([U + 42]);
assert.deepEqual(log, [['remove', String(U + 42)], ['render', String(U + 42)]]);
scReQueued('/lib1/42 usb-uuid');
assert.deepEqual(sent, [{id: 'r1', status: 'done', reason: 'render_started'}]);
// The same requests pinned to another audio file of that library and number: refused, nothing removed.
for (const action of ['delete', 'recalculate']) {
  clean();
  const req = usb('x', action); req.pin.places[0].file = '/media/S1/Other.flac';
  scMgrStart(req);
  assert.deepEqual(log, [], action);
  assert.deepEqual(sent, [{id: 'x', status: 'failed', reason: 'changed'}], action);
  assert.equal(scReFlow, null);
}
""")

    def test_a_slot_remapped_to_another_library_after_verification_is_refused_and_nothing_is_removed(self):
        self.js(r"""
for (const action of ['delete', 'recalculate']) {
  clean();
  flip(() => { slotUuid[1] = 'replacement-uuid'; });          // the slot now answers replacement-uuid/42
  scMgrStart(usb('m', action));
  assert.equal(flipAt.done, true, 'the slot changed between the check and the removal');
  assert.deepEqual(log, [], action + ': no removal call');
  assert.deepEqual(sent, [{id: 'm', status: 'failed', reason: 'changed'}], action);
  assert.equal(scReFlow, null); assert.equal(timerArmed, false);
  assert.equal(prompts.length, 0);                              // a console request never pops a prompt on the deck
}
""")

    def test_a_replacement_drive_with_the_copied_uuid_and_track_42_but_another_file_or_folder_is_refused(self):
        self.js(r"""
const variants = [
  ['another audio file', {file: '/media/S1/Music/Original.flac'}],
  ['another library folder', {root: '/media/OTHER/Engine Library'}],
  ['both', {root: '/media/USB/Engine Library', file: '/media/USB/Music/Song.flac'}],
];
for (const action of ['delete', 'recalculate']) {
  for (const [name, place] of variants) {
    // Engine names usb-uuid/42 in /lib1 with /media/S1/Song42.flac: the request was verified on another stick.
    clean();
    const req = usb('c', action); Object.assign(req.pin.places[0], place);
    scMgrStart(req);
    assert.deepEqual(log, [], action + ' / ' + name);
    assert.deepEqual(sent, [{id: 'c', status: 'failed', reason: 'changed'}], action + ' / ' + name);
  }
  // The same drive, but after verification another stick with a copy of that library takes the slot: same uuid and number,
  // another file.
  clean();
  const real = Planck.librarianController.collectionController.getTrackUrisFromUniversalIds;
  flip(() => { Planck.librarianController.collectionController.getTrackUrisFromUniversalIds = ids => real(ids).replace('/Song42.flac', '/Copy/Song42.flac'); });
  scMgrStart(usb('s', action));
  Planck.librarianController.collectionController.getTrackUrisFromUniversalIds = real;
  assert.deepEqual(log, [], action + ' / swapped stick');
  assert.deepEqual(sent, [{id: 's', status: 'failed', reason: 'changed'}], action + ' / swapped stick');
}
""")

    def test_a_pin_is_compared_in_one_unicode_spelling_and_any_listed_place_counts(self):
        self.js(r"""
// A macOS-written name arrives decomposed from the drive; Engine's is composed: the same file.
slotUuid[1] = 'usb-uuid';
const realUris = Planck.librarianController.collectionController.getTrackUrisFromUniversalIds;
Planck.librarianController.collectionController.getTrackUrisFromUniversalIds = ids => realUris(ids).replace('/Song42.flac', '/Caf%C3%A9.flac');
clean();
const req = usb('n', 'delete'); req.pin.places[0].file = '/media/S1/Café.flac';
scMgrStart(req);
assert.deepEqual(log, [['remove', String(U + 42)]]);
// The internal library listed under two mount paths: the second spelling is the one Engine uses.
Planck.librarianController.collectionController.getTrackUrisFromUniversalIds = realUris;
clean();
const two = usb('t', 'delete'); two.pin.places.unshift({root: '/media/az01-internal/x', file: '/media/az01-internal/x.flac'});
scMgrStart(two);
assert.deepEqual(log, [['remove', String(U + 42)]]);
""")

    def test_a_request_without_a_usable_pin_is_never_acted_on(self):
        self.js(r"""
const bad = [
  ['no pin', r => { delete r.pin; }],
  ['pin of another library', r => { r.pin.libraryUuid = 'other'; }],
  ['pin of another track', r => { r.pin.trackId = 43; }],
  ['no places', r => { r.pin.places = []; }],
  ['places not a list', r => { r.pin.places = {root: '/lib1', file: '/media/S1/Song42.flac'}; }],
  ['empty folder', r => { r.pin.places[0].root = ''; }],
];
for (const [name, edit] of bad) {
  clean();
  const req = usb('p', 'recalculate'); edit(req);
  scMgrStart(req);
  assert.deepEqual(log, [], name);
  assert.deepEqual(sent, [{id: 'p', status: 'failed', reason: 'identity'}], name);
}
// scReBegin itself refuses a console request handed to it without a pin.
clean();
scReBegin(String(U + 42), false, 'q', null, null);
assert.deepEqual(log, []);
assert.deepEqual(sent, [{id: 'q', status: 'failed', reason: 'identity'}]);
""")



@unittest.skipUnless(shutil.which("node"), "Node is required")
class ConsoleVerifyBeforeRenderTest(unittest.TestCase):
    """Issue #12: QML cannot read the drive's mount or the audio file's content, so before the render of a Console Recalculate (after
    Engine removed the Stems) the deck asks the server to verify the request again (POST /v1/enginex/stems/requests/verify), and
    renders only on a clear yes."""

    def js(self, body):
        res = run(SLOTS + PIN + body)
        self.assertEqual(res.returncode, 0, res.stderr[-3000:])

    def test_a_usb_recalculate_renders_only_after_the_server_verified_it(self):
        self.js(r"""
clean(); verifies.length = 0; verifyReply = {ok: true};
scMgrStart(usb('r1', 'recalculate'));
assert.deepEqual(verifies, [], 'nothing is asked before the removal');
scReRemoved([U + 42]);
assert.deepEqual(verifies, ['r1']);
assert.deepEqual(log, [['remove', String(U + 42)], ['render', String(U + 42)]]);
scReQueued('/lib1/42 usb-uuid');
assert.deepEqual(sent, [{id: 'r1', status: 'done', reason: 'render_started'}]);
// A Delete never renders and so asks nothing.
clean(); verifies.length = 0;
scMgrStart(usb('d1', 'delete')); scReRemoved([U + 42]);
assert.deepEqual(verifies, []);
assert.deepEqual(sent, [{id: 'd1', status: 'done', reason: ''}]);
""")

    def test_a_request_the_server_no_longer_verifies_is_not_rendered(self):
        self.js(r"""
for (const [name, reply] of [['changed', {ok: false, reason: 'changed'}], ['server error', 'error'], ['no ok field', {reason: ''}]]) {
  clean(); verifies.length = 0; verifyReply = reply;
  scMgrStart(usb('r2', 'recalculate'));
  scReRemoved([U + 42]);
  assert.deepEqual(verifies, ['r2'], name);
  assert.deepEqual(log, [['remove', String(U + 42)]], name + ': no render');
  assert.deepEqual(sent, [{id: 'r2', status: 'failed', reason: 'render_not_started'}], name);
  assert.equal(scReRender, null, name); assert.equal(renderTimerArmed, false, name);
}
verifyReply = {ok: true};
""")

    def test_a_verify_that_never_answers_ends_with_the_render_timer_and_a_late_yes_renders_nothing(self):
        self.js(r"""
clean(); verifies.length = 0; verifyReply = null; verifyHeld = null;
scMgrStart(usb('r3', 'recalculate'));
scReRemoved([U + 42]);
assert.equal(renderTimerArmed, true, 'the wait is bounded');
// While the server is asked, the deck takes no other request and Engine's names are not this flow's.
pollReply = usb('r4', 'delete'); scMgrPoll();
assert.equal(gets.length, 0);
scMgrStart(usb('r5', 'delete'));
assert.deepEqual(sent, [{id: 'r5', status: 'failed', reason: 'busy'}]);
scReQueued('/lib1/42 usb-uuid');
sent.length = 0;
scReRenderLate();
assert.deepEqual(log, [['remove', String(U + 42)]]);
assert.deepEqual(sent, [{id: 'r3', status: 'failed', reason: 'render_not_started'}]);
assert.equal(scReRender, null);
verifyHeld({ok: true});
assert.deepEqual(log, [['remove', String(U + 42)]], 'a yes after the end starts nothing');
assert.equal(sent.length, 1);
verifyReply = {ok: true};
""")

    def test_a_track_loaded_or_renamed_while_the_server_answered_is_not_rendered(self):
        self.js(r"""
clean(); verifies.length = 0; verifyReply = null; verifyHeld = null;
scMgrStart(usb('r6', 'recalculate')); scReRemoved([U + 42]);
decks[2] = {loaded: true, loading: false, uri: 'file:///media/S1/Song42.flac', id: ''};
verifyHeld({ok: true});
assert.deepEqual(log, [['remove', String(U + 42)]]);
assert.deepEqual(sent, [{id: 'r6', status: 'failed', reason: 'render_not_started'}]);
idle();
clean(); verifies.length = 0; verifyHeld = null;
scMgrStart(usb('r7', 'recalculate')); scReRemoved([U + 42]);
slotUuid[1] = 'replacement-uuid';
verifyHeld({ok: true});
assert.deepEqual(log, [['remove', String(U + 42)]]);
assert.deepEqual(sent, [{id: 'r7', status: 'failed', reason: 'render_not_started'}]);
verifyReply = {ok: true};
""")


if __name__ == "__main__":
    unittest.main()
