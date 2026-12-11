# Color FX new-engine rollback

Switch **Profile → Playback → Color FX Engine** to **Classic**. The Web Console exposes the same switch as `colorFxEngine=classic`. Both paths write `color_fx_engine=classic` to `/data/enginex/ui/settings.conf`, and the hook applies it on its normal settings poll without a reflash or reboot.

If a new processor cannot be created or prepared, or the measured render rate is outside 22.05–96 kHz, that channel falls back automatically to its classic twin when one exists and to stock Color FX otherwise. A missing post-fader node also falls back to the main node or stock path.

The switch does not modify boot, recovery, kernel, firmware, library, or user media partitions. Stored new-only styles remain valid settings. Classic mode displays the classic list and plays a stored new-only style through stock behavior until the style is changed.
