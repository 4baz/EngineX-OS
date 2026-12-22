import QtQuick 2.9
import Planck 1.0

// Real-Engine probe (#333, #506): every capture channel carries its own tone (SBX_TONES=1). Switches one mixer channel
// at a time to its line input and says when, so the output's tones name the capture pair Engine reads for it.
Item {
    id: probe
    property int step: 0
    property double readyAt: Date.now() + 2000
    function say(m) { console.warn("DVSSBX|TONES " + m + "|") }
    function opt(p) { try { const prop = Planck.getProperty(p); return prop ? prop.translator : null } catch (e) { return null } }
    function set(p, key, v) { const t = opt(p); if (t) t[key] = v; else say("missing " + p) }
    function select(ch) {
        for (let c = 1; c <= 4; c++) {
            set("/Engine/Mixer/Channel" + c + "/RequestLineIn", "value", c === ch ? 1 : 0)
            const v = opt("/Engine/Mixer/Channel" + c + "/Volume")
            if (v && v.value !== undefined) v.value = 1
        }
        say("select=" + ch)
    }
    function state() {
        let s = ""
        for (let c = 1; c <= 4; c++) {
            const l = opt("/Engine/Mixer/Channel" + c + "/Line")
            s += (l ? (l.state ? 1 : 0) : "?")
        }
        say("line=" + s)
    }
    readonly property var steps: [
        [4000, function() { select(0) }], [3000, function() { state() }],
        [4000, function() { select(1) }], [0, function() { state() }],
        [4000, function() { select(2) }], [0, function() { state() }],
        [4000, function() { select(3) }], [0, function() { state() }],
        [4000, function() { select(4) }], [0, function() { state() }],
        [5000, function() { say("select=end"); Planck.quit(QuitReasons.AnalyticsChange, true) }]
    ]
    Timer {
        interval: 100; running: true; repeat: true
        onTriggered: {
            if (Date.now() < probe.readyAt || probe.step >= probe.steps.length) return
            try { probe.steps[probe.step][1]() } catch (e) { say("ERROR step=" + probe.step + " " + e) }
            probe.readyAt = Date.now() + probe.steps[probe.step][0]
            probe.step++
        }
    }
}
