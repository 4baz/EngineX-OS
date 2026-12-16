import QtQuick
import QtQuick.VirtualKeyboard
import QtQuick.VirtualKeyboard.Components
import QtQuick.Layouts

KeyboardLayout {
    inputMode: InputEngine.InputMode.Latin
    keyWeight: 145
    KeyboardRow {
        Key {
            key: Qt.Key_Slash
            text: "/"
        }
        Key {
            key: Qt.Key_Apostrophe
            text: "'"
        }
        Key {
            key: 0x05E7
            text: "ק"
        }
        Key {
            key: 0x05E8
            text: "ר"
        }
        Key {
            key: 0x05D0
            text: "א"
        }
        Key {
            key: 0x05D8
            text: "ט"
        }
        Key {
            key: 0x05D5
            text: "ו"
        }
        Key {
            key: 0x05DF
            text: "ן"
        }
        Key {
            key: 0x05DD
            text: "ם"
        }
        Key {
            key: 0x05E4
            text: "פ"
        }
        BackspaceKey {
            weight: 200
        }
    }
    KeyboardRow {
        keyWeight: 145
        Key {
            key: 0x05E9
            text: "ש"
        }
        Key {
            key: 0x05D3
            text: "ד"
        }
        Key {
            key: 0x05D2
            text: "ג"
        }
        Key {
            key: 0x05DB
            text: "כ"
        }
        Key {
            key: 0x05E2
            text: "ע"
        }
        Key {
            key: 0x05D9
            text: "י"
        }
        Key {
            key: 0x05D7
            text: "ח"
        }
        Key {
            key: 0x05DC
            text: "ל"
        }
        Key {
            key: 0x05DA
            text: "ך"
        }
        Key {
            key: 0x05E3
            text: "ף"
        }
        EnterKey {
            weight: 240
        }
    }
    KeyboardRow {
        keyWeight: 145
        FillerKey {
            weight: 70
        }
        Key {
            key: 0x05D6
            text: "ז"
        }
        Key {
            key: 0x05E1
            text: "ס"
        }
        Key {
            key: 0x05D1
            text: "ב"
        }
        Key {
            key: 0x05D4
            text: "ה"
        }
        Key {
            key: 0x05E0
            text: "נ"
        }
        Key {
            key: 0x05DE
            text: "מ"
        }
        Key {
            key: 0x05E6
            text: "צ"
        }
        Key {
            key: 0x05EA
            text: "ת"
        }
        Key {
            key: 0x05E5
            text: "ץ"
        }
        Key {
            key: Qt.Key_Period
            text: "."
            alternativeKeys: ".!?:;"
        }
        FillerKey {
            weight: 70
        }
    }
    KeyboardRow {
        keyWeight: 154
        SymbolModeKey {
            weight: 217
        }
        ChangeLanguageKey {
            weight: 154
        }
        SpaceKey {
            weight: 864
        }
        Key {
            key: Qt.Key_Comma
            text: ","
            alternativeKeys: "\"'-"
        }
        HideKeyboardKey {
            weight: 204
        }
    }
}
