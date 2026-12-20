# PX effects in the native FX selector

This branch enables PX only on JC11 PRIME 4, Engine 5.3.0 armhf, BuildID `be537e908121e76164ddbbf9730d472ba0b8f9d4`, whose rootfs reports `hasDJFx=true`. JP07 reports `hasDJFx=false` and `hasNHFx=false`; PX is not installed there. JP07 keeps the dfdef97 global Color FX Style menu, master DSP and settings. JP08, 5.0.4 and sclive4 also retain the original master DSP. Both architectures compile the frozen dfdef97 master source through `pioneer_master.h`; AZ04 keeps its existing behavior. Only the selector-capable scope bypasses master Color FX, hides its legacy menu and removes old `pioneer_fx=` lines.

Update (5.3.0.5): `settings.conf` no longer drives the master Color FX on any board. `pioneer_fx=` is now the style of each channel's `FILTER` knob on the armhf all-in-ones: the hook wraps `SweepFxControl::setValue` (a jump over its prologue for direct callers, plus its vtable slot 4, because the Value observer and `setType` call it through a devirtualized guard that skips a prologue-only hook) and `ChannelSweepFx::process` (5.3.0, JC11 / JC16 / JP11 / NH08: `0xd8ba3c`, `0xec127c`; 5.3.0-sclive4, JP21 / JP20 / JC11S / JP11S / NH08S / NH10: `0xd9619c`, `0xecdbd4`), keeps stock inside its centre band (0.495–0.505) and with the style `Off`, and writes `/run/enginex-colorfx.ready`, which the UI pack and `pkg/webui` check before showing `Color FX Style`. On PRIME 4 the stored style is kept next to PX; the PX migration only drops it on a PX board without that marker.

Cost of the Color FX channel knobs: the audio thread is untouched by the slot patch (`hook_cfx_process` is the same code), browsing and inserting a disk cost nothing, and the control thread pays one extra indirect call per knob or type event. No lighter way was available: Engine has no per-channel Color FX style, QML can only change what the screen shows, and reading the knob from the audio thread needs a link from the audio node to its control that has not been found in the binary.

The selector retains the 26 stock entries and appends Spiral (PX), Pitch Echo (PX), Slip Roll (PX), Dub Echo (PX), and Space (PX). Flanger is the carrier because its process entry is already guarded by an exact build/prefix match, it has native Parameter/Mix controls, and its instances belong to individual FX units. Choosing the original Flanger or another original entry clears the route before native selection.

## Controls and identity

One controller per unit lives in EmbeddedMain. Several rendered DJFx widgets can refer to the same unit; they share that controller. The physical encoder adapter consumes the original decoded JogOutput magnitude, forwards Scripted Plus/Minus/Accept actions, and falls back to the original target when no ready controller exists. These are nonpersistent Planck properties created with createProperty, so the bridge works across QML contexts without relying on a shared JavaScript singleton.

A POST to the existing UI API writes an atomic transient command with a 750 ms expiry. A separate FX mutex queues ordinary overlapping requests for up to 250 ms without blocking saved settings; cancelled/timed-out unread requests are removed. The versioned heartbeat lives in `/run/enginex-fx-selector.ready` (tmpfs) and identifies JC11. Installation requires a successful readiness write; otherwise the original master/menu remain active. Old or other-product markers cannot trigger setting migration. Migration writes mode 0644 and syncs before the atomic rename, matching the settings writer. The C polling worker publishes the route and a matching acknowledgement before QML writes the carrier Type. QML then sends two distinct float Mix challenges, separated by 40 ms, and restores the displayed Mix. Their unit bits are disjoint; both must reach the same native owner in the same command generation. Consumed challenges never reach stock DSP. A normal Mix event completes activation. Missing, reordered, interrupted or ambiguous bindings retain stock output.

The event handler owns a ChannelDJFx. While processing that live event, the hook validates its vtable and looks for the uniquely named Flanger in that owner's bounded EffectCollection. The process hook subsequently compares the actual effect instance pointer and one of the two owner-embedded processor buffer-array addresses; it does not scan the heap, infer ownership from call order, or dereference cached owners on other render threads. The ChannelDJFx destructor invalidates routes and deferred native-Mix restoration before freeing its handlers. Native Type change/switch events also invalidate the binding.

Selector delay banks use explicit DIRTY/PREPARING/READY/LIVE ownership. The ordinary polling worker clears and pre-faults only DIRTY banks; the audio callback atomically acquires a READY bank and releases the old bank after its 256-frame crossfade. It never clears a delay buffer. A rapid selection retains the current mode until a spare is ready (up to one 80 ms poll); without a prepared bank while native override is active, it leaves the input sample-exact dry and does not invoke the original Flanger. Off/on events invalidate the audio epoch so a resumed instance starts with fresh delay/roll state. ENABLE alone preserves the epoch, avoiding an extra software reset during channel reassignment; native assignment/tail behavior still needs hardware verification. Smoothers flush tiny recursive values and Wet=0 bypasses only after the smoothed Wet drops below 1e-6.

The custom DSP owns Wet/Dry. After recording the physical Mix value, its stock carrier processor receives unity Mix, avoiding a second wet/dry blend. Returning to stock restores the recorded Mix on the original DSP thread, including when selecting the already active stock Flanger produces no Type event. DSP state is fixed storage per unit/instance, with nonblocking atomic ownership, two banks and a 256-frame wet crossfade. Settled Wet=0 preserves every input sample bit. The audio path allocates nothing, locks nothing and calls no libm functions.

Time/Rate independently controls PX timing; Parameter controls character and feedback. The native Flanger Rate event carries an unsigned index (0–10), which maps to `index / 10` across the existing PX timing range. On JC11, the original assignment uses the BEAT −/+ buttons (notes 9/10, `DecrementBeats`/`IncrementBeats`); the Time/Parameter encoder remains CC 2. No MIDI assignment is replaced. The Rate dispatcher is installed alongside the existing JC11-only selector hooks after checking its original instructions. Every event is forwarded unchanged to the native target, including stock effects and values outside the PX mapping. A bounded owner cache retains Rate events received before the binding handshake and is cleared on owner destruction; without an observed Rate event, PX starts at the middle timing position.

The original beat choices, verified through the native BEAT actions and parameter view, are `1/16, 1/8, 1/4, 1/2, 3/4, 1, 2, 4, 8, 16, 32`. The generic unit-level `Rate` translator declared in `FxAssignmentConfig.qml` is absent on JC11; using that declaration as a live control path would miss these events.

**PX Time/Rate uses relative positions, not beat synchronization.** The original beat labels on the screen/OLED remain unchanged and indicate the selected relative position for PX; they do not describe the PX delay in beats. For example, the existing echo delay spans 4800–43200 samples (50–450 ms at 96 kHz), while Slip Roll and Space retain their own existing timing ranges. Accurate BPM synchronization, matching displayed beat values to actual PX durations and revising the delay buffers, is a follow-up for 5.3.0.5.

A timeout can still race a command already being processed: expiry and removal prevent unread stale requests, but do not prove cancellation after the worker has begun applying a reused route. A complete two-phase commit is deferred. The native destructor hook waits for the selector gate (below) and drops the owner's routes and challenge words under it before it returns, so no audio block or later claim can still use that owner once it is freed (past the 10 ms deadline it clears them without the gate, in the fault state); whether Engine ever destroys a ChannelDJFx while its own audio thread renders it is outside this hook.

## Route state machine (#502)

Several FX units can expose one native ChannelDJFx owner (the shared carrier on SC LIVE 4 JP21 and the other shared-single boards): one Flanger instance, one pair of processor buffers, one stock Mix. Whether that stock Mix holds unity is a fact about the owner, so it must move with the owner, not stay with the route that set it. Every route flag changes only in `tools/ui-mod/fx_selector.h`; `engine_ui_hook.c` supplies the native operations (`struct sc_pfx_native`: carrier lookup, active-effect check, the original Mix target, buffer addresses, Rate and FilterCutoff caches) and forwards what the header decides.

Route words: `route` (generation and mode, written by the polling worker), the challenge words, `owner` (the owner proven by the latest completed challenge of this selection), `bound`/`effect`/`input_a`/`input_b` (the binding the audio callback matches), `native_owner`/`mix_handler` (the owner and Mix handler this route last drove), `native_override` (this route has put unity into that owner's stock Mix and holds the user's Mix in `mix`) and `restore_mix` (ask the owner's audio callback to give the stock Mix back).

Rules, checked after every step by `test_route_state_matrix`:

- R1, one owner, one route: at most one route names an owner in `owner` or `native_owner`. The unit whose handshake completed last owns it.
- R2, the override is the truth: `native_override` is 1 exactly while the stock Mix of `native_owner` holds unity because of this route. Unity is never left without a route that will give it back.
- R3, restoration only when leaving PX: `restore_mix` is set only for a route that left PX (stock, re-armed, unbound) while holding the override, and never stays set on a route bound to its PX selection.
- R4, one audible route: the audio callback renders PX only through the single bound route of its effect and buffers, and only while that route holds the override. Otherwise the stock effect plays at the user's Mix.

| Event (thread) | Required result |
| --- | --- |
| PX on a unit already bound to its proven carrier (worker) | Mode changes in place; every other word unchanged; no stock gap |
| PX or stock on an unbound unit, or stock on any unit (worker) | New generation, challenge armed for PX, `owner` and `bound` cleared; `native_owner`/`effect`/`mix_handler` kept; with the override held, `restore_mix` is set |
| Handshake completes on owner O (event) | If the unit last drove another owner, that owner's stock Mix is restored now. Its own pending restoration is cancelled. Every other route naming O is retired: unbound, identities cleared, and an override it held moves to this route with the user's Mix (the carrier stays at unity, nothing restores stock Mix underneath). An alias's own open handshake stays open. Then the carrier is looked up: none means the moved unity is given back now and the unit stays stock; else the unit binds |
| Normal Mix event on O (event) | The live route on O (bound, carrier active) records the value, takes the override and stock receives unity. Otherwise stock receives the value and every route naming O records it and drops override and restoration |
| Audio callback of the carrier (audio) | Pending restorations for this effect are applied first (the stock Mix gets the recorded Mix once), then the single bound route renders PX if it holds the override, else stock renders |
| Type change or switch on O (event) | Every override on O is restored at the event, then routes owned by O are unbound |
| Owner destroyed (event) | All words naming it are cleared without calling it; an open handshake of a unit stays open for the next owner |
| Off/on (event) | Reset epoch only |

### Gate between the audio callback and the control threads

The table above is per whole event, and every transition in it runs whole: one gate word (`sc_pfx_gate`: free, audio or control) serializes all selector state between the audio callback and the control threads. There is no queue.

**Which threads.** On a JP21 Engine in the sandbox (round 8 evidence), Engine delivers the DSP events on its real-time render threads (SCHED_RR 49):
- the Flanger's own Mix and FilterCutoff on AudioDuplex, the thread that renders that Flanger;
- Type change, Enable and Turn on/off on AudioDuplex and on AudioRenderer2-4, once per channel.

So the control side runs on real-time threads, and the gate wait below is the only wait on them.

- **Audio side.** The callback takes the gate with one CAS for its whole Flanger block (`sc_pfx_audio_begin` ... `sc_pfx_audio_end`). Under it, it gives back pending stock Mix restorations of its carrier, decides and renders, then lets the gate go with one store.
  - It never carries out control work, so its steps per block are bounded (the explorer asserts at most 256 atomic steps).
  - It never waits. If the gate is held, a control caller is waiting for it, or the fault state is set, the block is left dry, never stock at the unity Mix.
- **Control side.** A control operation takes a ticket (`sc_pfx_next`), waits for its turn (`sc_pfx_serving`) and the gate, then looks up and changes state under the gate on its own thread. The operations are a claim and a Mix (`sc_pfx_mix_dispatch`, forwarded to stock under the gate, then `sc_pfx_mix_forwarded`), a Type change (`sc_pfx_type_change`) and owner destruction (`sc_pfx_forget_owner`).
  - **Handoff.** While any ticket is outstanding the callback does not take the gate. A caller therefore waits for at most the block already in flight (one Flanger call) plus the control operations ahead of it, served in ticket order; repeated blocks cannot pass it.
  - **Waiting.** The wait spins briefly, then sleeps 20 µs at a time (a holder preempted on the same core still finishes). Nothing is queued, so nothing can overflow, be dropped or be left behind.
  - **Gate first.** Every lookup of the owner (carrier, buffers, Rate, FilterCutoff, active effect) and every route change happens under the gate, so an owner destroyed on another control thread was forgotten first: nothing binds it, looks it up or calls it later.
  - **Mix of an unnamed owner.** A Mix of an owner no route names is also forwarded under the gate, so a claim of that owner on another thread cannot land in between.
- **Deadline and fault state.** A caller still waiting after `SC_PFX_DEADLINE_NS` (10 ms) means the holder is stalled or dead. It enters the sticky fault state (`sc_pfx_fault`; `sc_pfx_timeouts` counts the late callers). PX is off until Engine restarts:
  - every gated Flanger block is dry, whatever the routes say;
  - claims are refused (consumed, the unit stays stock, `sc_pfx_refused`);
  - every other event acts as stock does: a Mix reaches stock unchanged and the owner's routes drop the override, a Type change gives the stock Mix back first, and a destroyed owner's route words are cleared without calling it;
  - the poll worker logs the fault once; the late caller itself never logs.

  No route is changed half-way, because the late caller never got the gate. The stalled holder, if it ever resumes, finishes its own block or operation with what it read.
- **Before the first PX selection.** Before PX is first selected in the process nothing can name an owner, so a Mix forwards to stock without the gate, announced in `sc_pfx_bypass`. The first selection (`sc_pfx_select`, poll worker) waits until no such forward is in flight before the handshake can start. Stock-only use therefore never meets the gate from the control side.
- **Lock-free writers.** The poll worker (`sc_pfx_arm`) is the one writer outside the gate. It writes the selection words, clears `owner`/`bound` (a re-armed route is never live, because its generation changed) and sets the `restore_mix` mailbox bit; it never writes `native_override` and never calls stock Mix. A mailbox bit left after the override went back is stale and harmless. The parameter setters (Rate, Parameter, FilterCutoff) store one parameter word into routes already naming the owner, without the gate; they never dereference the owner or call stock.
- **Trade-off.** Once PX has been used, a control operation on any owner briefly holds the gate (a few microseconds). A Flanger block that starts in that window plays dry.

`test_px_interleave` (in `test_pioneer_selector.c`) explores the protocol:
- **Threads:** an audio coroutine runs one or more `hook_flanger` blocks; one or two control coroutines run event programs. Every atomic operation (`__atomic_*`) and the block's render points are scheduling points; a control wait step is a free switch to the next thread.
- **Coverage:**
  - from the 8 matrix seeds, every schedule with at most one preemption for each of 22 control events and every ordered pair, every thread starting first;
  - a release window with only the gate and ticket words as scheduling points and up to six preemptions;
  - a control thread that keeps operating during the block (three 8-event programs);
  - a waiter against an audio thread running four blocks, with up to three preemptions at the gate words;
  - two control threads, among them a claim, a Mix, a Type change and an alias claim each against a destroy, two waiters on one owner and on two owners, and the first PX selection against a stock-path Mix;
  - a block stalled past the deadline while 66 events, a claim, a destroy, or two control callers wait.
- **Checks:**
  - PX only over the unity carrier, stock never at unity;
  - no stock Mix change on a PX-involved carrier in flight (outside the fault state);
  - no lookup in or call into a destroyed owner, and no route naming a destroyed owner, carrier or handler;
  - at most 256 atomic steps per audio block;
  - at most one block passes a waiting caller, and every wait stays within the deadline unless the block is stalled;
  - nothing held or waiting at the end;
  - then sequential callbacks plus the rules R1–R4 and the stock-Mix model (every event applied, including the last Mix value).
- **Result:**
  - Against the previous gate (`e6ea0a58d`) it fails:
    - the unbounded wait;
    - a waiter passed by more than one block;
    - the claim against a destroy, which binds and looks up the dead owner;
    - the first selection against a stock-path Mix, which breaks R2.
  - Against `16179bc94` and `2cdeb4179` it fails the earlier reviews' findings.
  - Against the current gate it passes.

  `test_route_interleavings` runs the named cases on the same coroutines, and `test_route_handoff_stress` runs one audio and two control threads under TSan.

Same-unit PX -> stock Flanger -> PX with no block in between therefore keeps the unity carrier and renders the new mode at once (before, the callback restored the stock Mix under the bound route); when a block runs in between, it gives the Mix back first (the unit was stock for that block) and the claim runs when the block ends. PX on unit A -> PX on unit B of the same owner moves the duty (before, the old alias's override was dropped without restoring and stock Flanger played at full wet until B's activation Mix). PX -> stock still restores the user's Mix on the next callback.

## Independently checked armhf details

All addresses below are virtual offsets relative to the Engine PIE base.

| Item | Verified detail |
| --- | --- |
| MIX dispatcher / target | `0xe6a0e8` / `0xe9437c`; float at event `+0x0c` |
| Parameter dispatcher / target | `0xe6a140` / `0xe942c4`; float at `+0x20`, effect name at `+8` |
| Rate dispatcher / target | `0xe6a114` / `0xe94320`; unsigned index at `+0x24`, effect name at `+8`; native target writes parameter slot 3; hooked only for the verified JC11 scope |
| Change / Switch targets | `0xe8f36c` / `0xe8f1f4` |
| Handler ABI | bound object `+0x0c`, member function `+0x10`, adjustment `+0x14` |
| Owner | ChannelDJFx vptr `0x2b21eec`, EffectCollection pointer at `+0x28` |
| EffectCollection | Effect-pointer vector at `[collection+4, collection+8)` |
| Effect name | pointer at `effect+0x28`, length at `+0x2c`; confirmed by the native lookup/memcmp flow |
| Flanger process | `0xf1ab24`, vtable slot at `0x2b2182c` |
| Process ABI correction | `(self, float *const *buffers, int channels, uint32_t frames)`, in place; the third argument is **not an output pointer** |
| Active processor | owner `+0x290` selects embedded Blend `+0x30` or Space `+0x160`; it is not a Flanger pointer |
| Processor render | `0xe6ab9c` / `0xe6acc4` call `[processor+0x18]` with buffer array `processor+0xf8` and channel count 2 |
| Destructor | `0xe99000`; displaced PC-relative loads are relocated explicitly; deleting destructor `0xe99ba8` calls it |

The earlier RE report mixed file offsets and virtual addresses in some Flanger-vtable references; the RW LOAD segment has a 0x1000 VA/file-offset difference. JP07 and JC11 use the same verified binary. No AZ04 offsets were inferred from these values.

## Reproducible validation

All compilation, testing and sandbox work for this task runs on the build host through remote-build, under `/root/build/enginex-f4-20261109`. The shared `<firmware-lab>` remains read only. No deck connection is used.

- `bash tools/ui-mod/test_fx_selector.sh`: existing DSP regressions and the new control/mapping matrix, each plain, ASan/UBSan and TSan. The new suite covers all five modes, time/parameter/wet values, finite bounded output, literal wet bypass, mode crossfades, ownership contention, challenge ordering, unbind/destruction and concurrent control/render activity.
- `bash tools/az01-packer/test_fx_selector_sandbox.sh`: private JC11 PRIME4 5.3.0 image, unshare mount/network/PID namespaces, real rootfs and native armhf Engine; no qemu. The UI uses the production Go UI handlers, production hook and generated packs. A private import directory supplies the original assignment modules to the UI engine for the real knob-component probe.
- The sandbox C driver is explicitly **offline**: there is no ALSA device. It captures real native handlers/owners and distinct collections, replays event ABI fixtures, and feeds real Flanger instance pointers through the installed production process hook. It proves instance binding and finite/parameter-sensitive output, not real audio-device queue timing, physical routing or latency. It is built separately and is never part of the production overlay.
- `bash tools/ui-mod/validate_fx_selector.sh` runs the required whole-repository checks: gofmt, go vet, go test -race, az01-packer Python discovery, rootfs overlay test, both DSP sanitizer matrices, native armhf legacy Flanger scope tests, JP07/JP08/5.0.4/sclive4 and AZ04 master-output golden hashes under both FP contraction policies, and two identical hook builds. Final results and hashes are recorded in the task report/commit message.

## PRIME 4 tester steps

1. Install the PM's matching test image (suite, UI pack and hook from this branch) and reboot. Use a JC11 PRIME 4; AZ04 PRIME 4 G2 is outside this feature.
2. Rotate through the full original list and all five `(PX)` entries. Confirm the selected name persists on the main FX panel; test touch selection and fast physical rotation/presses.
3. Assign FX1 only to channel 1 and FX2 only to channel 2. Choose different PX effects simultaneously and confirm each affects only its assigned channel.
4. Sweep Wet/Dry from zero to full, including a sudden 0.8→0 jump. Verify a smooth fade to sample-exact dry sound at settled zero. The consumed binding handshake should not cause a brief volume duck. Echo modes use dry/wet interpolation: at full Wet, their initial delay interval contains little output until the first echo arrives. Hold Parameter fixed and step BEAT −/+ through the full range: PX timing must change independently on the selected FX unit. Then hold Rate fixed and change Parameter: only character/feedback should change. Repeat for all five PX effects on both units. The retained native beat labels are relative PX positions, not beat-synchronized durations.
5. Switch quickly among the five PX modes and listen for clicks, clipping or dropouts. Select every stock effect, including stock Flanger, and verify native sound and the previous Wet/Dry position return.
6. Reassign units/channels, toggle FX off/on, reopen views and reboot. Report incorrect labels, cross-unit changes, missing controls or audio glitches with the selected modes/knob positions.

Rollback for review is the source/artifacts at `dfdef97`; nothing has been deployed to hardware. The remote build and sandbox directories are disposable and removed after artifact/report retrieval.
