# CamCoreEQ PiPlayer Integration (`v0.9.18`)

Production Go backend and deterministic frontend generator for running CamCoreEQ as a dedicated EQ service alongside [PiPlayer](https://github.com/gabrielzv1233/PiPlayer) and CamillaDSP.

## Repository Layout Rationale

The PiPlayer integration stays isolated under `piplayer/` so the dedicated fork preserves:
- Complete upstream Git history and tags (`v1.0.0-b207` .. `v1.0.7-b219`).
- Exact unmodified upstream `index.html` (blob `b2ae46931e17afd44c89cfe226fab3f13abc298e`), used as the pinned input to `prepare.py`.
- Upstream piCorePlayer shell/CGI scripts, `android/` build tree, and `tools/check-repo-modes.sh`.

There is **one** production backend (`piplayer/*.go`) and **one** authoritative frontend generation process (`piplayer/prepare.py`, writing deterministic LF output on Windows and Linux). Generated `web/index.html` is gitignored.

## Toolchain & Standardized Commands

- **Go**: `1.23+` (`go.mod` specifies `go 1.23`; Pi runs `go1.24.4`). No external Go module dependencies.
- **Python 3**: required for `prepare.py` (optional `python3-yaml` on Linux for semantic dirty-state YAML comparison).
- **Node.js**: required for JavaScript unit tests and optional syntax checking inside `prepare.py`.

Run from `piplayer/`:

```bash
# Generate frontend deterministically (LF) from repo-local ../index.html
python3 prepare.py

# Tests and static checks
go test -v ./...
go vet ./...
node integration/bands.test.js
node integration/filter-math.test.js
node integration/live.test.js

# Local isolated preview
./run-preview.sh          # Linux/macOS (or run-preview.bat on Windows)

# Cross-compile for Raspberry Pi ARM64
CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -trimpath -o bin/camcoreeq-linux-arm64 .
```

## Runtime Flags (Pi-Compatible Defaults)

| Flag | Default | Purpose |
| --- | --- | --- |
| `-listen` | `127.0.0.1:8080` | Loopback-only HTTP listen address |
| `-dsp` | `127.0.0.1:1234` | CamillaDSP WebSocket endpoint |
| `-control` | `http://127.0.0.1:8081/control/api/levels` | PiPlayer peak-levels telemetry endpoint |
| `-configs` | `/home/dsp/camilladsp/configs` | Allowed YAML profile directory |
| `-data` | `./data` (`./preview-data` in preview) | EQ preset & `active-preset.json` state |
| `-web` | `./web` | Generated frontend directory (`index.html`, `integration.css`) |
| `-enable-writes` | `false` | Read-only preflight by default; explicit opt-in for live DSP writes |
| `-preview` | `false` | Isolated in-memory simulated DSP |

## Configuration Ownership Boundaries

| Component | Owns | Must NOT Overwrite / Duplicate |
| --- | --- | --- |
| **CamCoreEQ** (`piplayer/`) | Contiguous stereo EQ filters (`Bass`, `Treble`, `EQ_<Hz>Hz`, `camcoreeq_<n>`), dedicated `preamp` stage gain, EQ-only presets JSON, `active-preset.json`, atomic YAML save with timestamped `.bak` | Devices/capture/playback routing, sample rate switching, mixers/processors, unmanaged protection filters (e.g. `Highpass`), AirPlay/Bluetooth/USB source mode, nginx auth files |
| **PiPlayer** (`panel/`, `integration/`) | Active audio source switching (`sourcectl`), transport controls (`mediactl`), Bluetooth pairing/devices, peak-level proxy endpoint (`/control/api/levels`), main panel UI, nginx/sudoers/systemd wiring, future ESP32/USB arbitration | EQ band editing, EQ preset storage, duplicating CamCoreEQ backend logic |
| **CamillaDSP / CamillaGUI** | Live DSP engine execution, `statefile.yml`, capture/playback device selection, sample rate, non-EQ stages (mixers, processors, protection HPF), full YAML schema validation | Concurrent uncoordinated writes during an active CamCoreEQ edit |

## Deploy & Rollback Scripts (`deploy/`)

- `deploy/install-readonly.sh` — initial read-only install on an ARM64 Pi (supports `CAMCOREEQ_DEST`, `CAMCOREEQ_SERVICE`, `CAMCOREEQ_USER`, `CAMCOREEQ_CONFIGS`, `CAMCOREEQ_LISTEN`).
- `deploy/upgrade.sh` — builds from repo-local `../index.html`, runs `go test ./...`, backs up existing binary and `web/`, atomically replaces files, restarts service, and verifies `/api/config`.
- `deploy/rollback.sh` — restores a timestamped `/opt/camcoreeq/backup-TIMESTAMP` directory and verifies `/api/config`.

---

## Historical Release Notes

# v0.9.18 update

Preamp row uses equal outer grid tracks and a centered Auto group. Numeric fields use the existing `ninp` styling and intrinsic content sizing. No DSP or preset behavior changes.

# v0.9.17 update

- Only the combined EQ response is drawn; the 0 dB baseline remains fixed, and the optional A/B ghost remains available.
- The authoritative active preset is one name in `active-preset.json`, migrated from the previous record when present. It changes when the DSP accepts an apply, or on rename/delete. The client mirrors the server name. No automatic Custom entry, no curve matching, no auto overwrite of the live DSP on page load. Selecting a preset explicitly loads its stored values; Default is immutable and deleting the active preset falls back to Default.
- Live applies latest edits continuously, including during scrubbing and graph dragging, respecting the server's 200 ms throttle. In Live mode the Reload button becomes an optional auto-save-to-DSP-disk toggle, off by default. This saves after release (or text blur), after the final apply succeeds. It does not overwrite named EQ preset files, including Default.
- This is a source kit; the old binaries are intentionally omitted. Go compiler is required for this update. On an existing Pi setup, run `bash deploy/upgrade.sh` as the normal dsp user. It validates and builds before asking for sudo, keeps a backup of the prior installed app, and restarts only the integration service. No DSP config or preset files are copied or removed. For new installs, prepare and build the binary before running the read-only install script. Older notes below are historical.
- JavaScript math and live scheduling tests are included. Go tests must be run on the target before installation because the current build environment lacks the Go compiler.

## v0.9.10 functional check

- Keep the approved v0.9.9 layout unchanged. The editor now holds write controls briefly after each DSP mutation to respect the server's 200 ms write throttle. A rejected HTTP 429 no longer incorrectly marks the active configuration stale; genuine conflicts and unknown outcomes still require reload.

# CamCoreEQ integration v0.9

Development snapshot, December 10, 2026. This is an integration kit for Gabriel's existing fork, not a new audio receiver. It preserves Shairport Sync, BlueALSA, CamillaDSP, the Go main control UI, hotspot, sourcectl, and CamillaGUI. No repository or Pi was modified while preparing it.

## v0.9 selected-band layout

The filter type, frequency, gain, Q, and enable/delete icons share one row at the 440px target viewport. Below 400px the fields use the previous two-row layout. Includes the v0.8.1 preparation-anchor correction; backend binaries are unchanged.

## v0.8 flat default and selection

- Fresh preview and built-in Default preset: eight enabled 0 dB peaking bands at 31, 80, 200, 500, 1250, 3150, 8000 and 16000 Hz (Q 1.4). Existing saved Default presets and actual live DSP configurations take precedence and are not automatically replaced. Select Default to stage the flat curve if no saved Default exists. The existing preamp is retained when constructing the built-in preset.
- New points start at 0 dB (including double-click/tap creation). The first available band is selected automatically; clicking blank graph space no longer clears selection. On deletion, selection stays at the same index when possible, otherwise moves to the preceding band; deleting an earlier unselected band preserves the selected band's identity. Adding a band preserves current selection unless it is the first band.
- No band title, legend chips or meter power buttons. Mobile meters are pinned to the left; clipping indicator is alongside the horizontal tracks, and above/aligned with the vertical tracks on desktop. Meter polling remains automatic while the page is visible.
- The existing protection HPF and all unowned configuration sections remain outside the editable EQ region. Backend source changes only affect the preview default; real writes still require explicit enablement.
- Run `go test ./...`, `node integration/bands.test.js` and `node integration/filter-math.test.js` for the unit tests. Layout fixture checked at 360, 390, 440 and 900px. Actual upstream frontend generation requires the reviewed Git blob; this environment could not resolve GitHub, so a complete browser integration run and Pi verification were not performed.

## v0.7 additional filter types

- Adds High-pass, Low-pass, Notch and Band-pass to the existing Peaking, Low shelf and High shelf. All-pass deliberately excluded. All four new filters use frequency and Q only, with Gain disabled and vertical dragging/keyboard gain changes ignored. New pass filters default to Q=0.707 when converting from gain-based types.
- Uses the actual Q-based second-order biquad formulas and parameter schema from CamillaDSP v4.1.3 (`src/filters/biquad.rs`, `src/config/mod.rs`). Pass filters use the standard second-order 12 dB/octave asymptotic slope; additional filter orders/slopes are not implemented. Notch centers are included explicitly in graph sampling; responses are clipped visually to the existing graph range. Gain is represented as zero in editor/preset state but omitted entirely from the DSP parameters for gainless filters.
- JSON/YAML internal exports preserve filter types; Equalizer APO text uses HPQ, LPQ, NO, and BP with no Gain token. AutoEQ/Oratory-style text exports retain existing unsupported-type warnings. No change to the separate, unmanaged Highpass protection stage or device routing. Any added high/low-pass filters affect both stereo channels, not independently routed door speakers or subwoofers.
- Positive A/B level-match compensation is bounded to 6 dB and available modeled headroom to avoid large boosts after broad attenuation. It is still an estimate, not a measured loudness match.
- Go tests cover new filter apply, bypass, save, readback and unrelated HPF/routing preservation against the mock engine. Node tests cover the filter formulas at three sample rates, notch sampling and APO type mappings (`node integration/filter-math.test.js`). Rebuilt Windows and Linux ARM64 binaries. The complete upstream frontend could not be generated in the container (GitHub network unavailable); exact revision-checked preparation on the user's PC and full Safari/real Pi tests remain required.

## v0.6 mobile refinements (historical)

- DSP persistence uses the save symbol in the header; preset saving remains in its own row. The profile name is centered and no longer shows the Preview prefix or separate persistence text. Save state remains available via the save icon styling and tooltip.
- Original EQ meter styling is retained on desktop and reproduced as horizontal tracks on mobile (−48 to 0 dBFS, solid signal colors, peak holds, blue L/R labels, power toggle). No simulated levels in the live UI. The current levels API does not supply clipped samples; the clip marker displays unavailable rather than inventing data.
- Selected-band controls use the power and trash symbols with green/red enable state, tighter spacing, and compact numeric fields.

## v0.5 mobile refinements (historical)

- Toolbar uses local Google Material Symbols for undo, redo, refresh and apply (check). Save DSP stays labeled to distinguish persistent configuration from saving an EQ-only preset.
- Mobile meters reuse the V8 control panel segmented track, gradient, -60 to 0 dBFS mapping and numerical readouts, with narrower dimensions to fit the EQ toolbar. Desktop vertical meters remain. Both use the same existing telemetry request; no fake levels in preview. Polling is 200 ms while visible, matching main control cadence.
- Clipping warning occupies space only when needed; panel has 6 px bottom margin; the long upstream build history is replaced by a compact version label.

## v0.4 compact mobile controls

- Target viewport: 440 × 956 CSS pixels. Header profile and persistence status sit beside Advanced EQ. The action row contains Undo, Redo, Live, Reload, Apply and the distinctly labeled Save DSP button. Save DSP persists accepted live settings to the active profile; the single save icon in the preset toolbar saves a reusable EQ preset. Neither operation has been merged or removed.
- Preset icons are 19 px in 33 px buttons; add, clear, bypass and ghost have borderless icon targets. Bypass uses pause and resume (play) icons and retains its accessible label. The A/B separator and excess margins are removed.
- At widths up to 700 px, the L/R meters move into the graph toolbar and become horizontal bars. Above 700 px they return to the left of the graph. No additional DSP calls or channel mute controls are introduced.
- The selected-band editor is a compact two-row layout on mobile; when no band is selected, only a 30 px prompt appears.
- Chromium layout fixture checks at 440, 390, 360 and 900 px had no horizontal overflow. At 440 px, the action row is 31 px tall and the graph host is 408 px wide in the fixture. The actual upstream frontend, iPhone Safari and live Pi still require testing. The backend binaries are unchanged.

## v0.3 preset and icon controls

The compact preset toolbar uses official Google Material Symbols Outlined SVG paths embedded at build time (no font or CDN). In v0.3 both save actions used a save symbol; v0.4 replaces the disk-save icon with the labeled Save DSP action. Preset selection loads immediately as a draft; enabling Live edits makes the existing debounced apply path run. The initial Default represents the active curve when no saved Default exists. Save preset explicitly persists it; a saved Default that differs from the active curve is not automatically loaded on startup (Current EQ is selected instead). Default and Current EQ have no stored file until explicitly saved as a named preset. No DSP profile is created or switched on page load. Rename/Delete are enabled for stored presets only.

- Bypass EQ bypasses only the managed EQ filters, retaining preamp and unrelated DSP stages.
- Copy A→B copies the active A/B curve and preamp settings over the other slot; the button reverses direction for B.
- Level Match adjusts B's preamp against A using an estimated response-based level difference, not a measured loudness match.
- Ghost shows the inactive slot as a dashed graph overlay; it does not change the audio.

The generated preset toolbar and actual preset adapter were tested in a Chromium fixture at 440 × 956: the dropdown and seven icons fit on one row, preset saves and immediate switching work against a simulated API, and startup does not auto-apply a saved curve. Full upstream frontend and iPhone Safari are still unverified.

Icons: Google Material Symbols, https://github.com/google/material-design-icons (Apache License 2.0; see `integration/MATERIAL-SYMBOLS-LICENSE.txt`).

## v0.2 mobile layout

EQ actions share the Undo/Redo toolbar. Removed the back link and explanatory copy; retained compact profile/persistence status and actionable errors. The updated header was checked in a Chromium layout fixture at a 440 × 956 CSS viewport, with all five controls on one row and no horizontal overflow. Full editor rendering and iPhone Safari testing remain unverified. Backend binaries are unchanged.

## Local preview (Windows)

Extract the ZIP to its own directory. Run `run-preview.bat`. It retrieves the reviewed source revision from your fork if necessary, prepares a static adapted version, then starts the included Windows Go binary on http://127.0.0.1:8080/. Git and Python 3 are needed to prepare the upstream source; Node is optional for an additional syntax check, not a runtime dependency. If you already have the exact source, run `run-preview.bat "C:\path\to\CamCoreEQ\index.html"`. Refresh the browser if it opens before the server starts. Ctrl+C stops the preview. Preview data and presets are isolated; no Pi access occurs. Mock meters report unavailable, not fake playback. On Linux, use `./run-preview.sh /path/to/index.html` with Go installed.

The full upstream file is not bundled: the development container could read the repository through its GitHub connection but could not clone it over the network, and upstream redistribution permission was not established. The one-time build script accepts only blob `b2ae46931e17afd44c89cfe226fab3f13abc298e` (reviewed from commit `3b0bd39a1806d7db56c3062733734ae02fc609d3`). It verifies the hash and exact edit locations, then writes `web/index.html`. It does not alter the original checkout. Never relax the hash check to force a different upstream version; review and update the patch first. The source patch was reviewed against the GitHub blob's line structure; the assembled HTML has not been executed in an actual browser in this environment. If Node is installed, preparation syntax-checks the assembled JS. The adapter itself has been syntax-checked.

## What is implemented

- Go HTTP service, no external Go dependencies, loopback-only. `/api/config`, `/api/apply`, `/api/save`, `/api/presets`, `/api/levels`. No generic command endpoint, browser DSP WebSocket, or remote source-control actions. An isolated preview engine uses the historical 12-band stereo configuration.
- The source preparation step keeps the upstream interactive graph, node dragging, band frequency/gain/Q/type/enabled state, A/B, level match, undo/redo and parametric import/export UI. These are retained code paths, not all browser-tested. The adapter makes edits a local draft; Apply sends scoped intent; Live edits is explicit opt-in, debounced; Save only persists an accepted current config. The app never applies on connect/reload. Stale profile/disk changes block mutations. EQ-only presets are separate JSON files.
- The managed region is one contiguous stereo region of `Bass`, `Treble`, `EQ_<frequency>Hz`, and `camcoreeq_<n>` filters. A dedicated, non-inverted/non-muted dB `preamp` stage must precede that region. Mixed/shared/unsupported layouts and routing-changing stages ahead of the EQ are read-only. This is intentionally conservative, not a universal CamillaDSP config editor. Existing names are retained for ordinary edits; disabled bands become bypassed stages; adding/removing/importing may change indices/names, so old fixed CamillaGUI shortcuts can become obsolete. Clear represents an empty curve as one disabled neutral band. Unknown profiles must be initialized/reviewed in Advanced DSP, not automatically migrated.
- Candidate config is rebuilt from fresh active JSON, validated via `ValidateConfigJson`, compared against normalized validation output, applied via `SetConfigJson`, then verified by readback. Actual CamillaDSP 4.1.3 `src/socketserver.rs` was inspected to confirm protocol and normalized response. No DSP restart. Re-read before write; retain unrelated config. If a write is acknowledged but readback fails, the UI blocks further writes and instructs reload; no unsafe automatic rollback. A concurrent direct CamillaGUI writer can still race between checks; do not edit simultaneously.
- Save reads engine YAML, validates it, checks actual active profile path and disk revision, rejects symlinks/paths outside the config directory, preserves Linux ownership and mode, creates a timestamped `.bak`, atomically replaces the existing file, and verifies readback/disk hash. It refuses a missing/untrusted profile. Save may normalize YAML formatting/comments because it writes engine-generated YAML. Optional Debian `python3-yaml` supports semantic disk comparison (Go itself has no YAML dependency); otherwise comparison is unknown if exact bytes do not match. Saving does not change statefile path. No unverified save target selected automatically.
- Old LMS/Topping diagnostics, raw passthrough, crossfeed, loudness, limiter insertion, channel mute, upstream Android settings, auto-start gain ramps and unsupported raw-biquad application are disabled or hidden rather than silently changing the car's pipeline. Raw imports can remain draft-only but cannot be applied; remove them or use Advanced DSP. EQ bypass disables the managed region only, not preamp/HPF or unmanaged stages. Original per-band choices are kept for toggling bypass within the session; after reload the graph reflects actual bypassed stages. The graph estimates PEQ headroom, not the complete signal path. A/B and undo are per-session. Presets persist; editor-state sync across devices is not yet implemented. No guarantee of clipping-free output; test at low listening volume.
- Post-DSP meter requests go through the existing control server on port 8081, not a second direct DSP polling loop. Preview shows unavailable levels. Meter contract still needs validation on the Pi. CSS changes aim to match the native dark main panel and allow responsive graph sizing; actual iPhone Safari layout remains to be tested.

## Pi preflight: read-only

SSH into the Pi as `dsp`. Before installation:

```bash
cd /home/dsp/CamCoreEQ
git remote -v
git rev-parse HEAD
git status --short
sudo ss -ltnp | grep -E ':(80|8080|8081|8082|1234)\b'
systemctl cat camilladsp camillagui camilla-control --no-pager
systemctl cat camcoreeq --no-pager
sudo cat /etc/nginx/sites-available/camilladsp
cat /home/dsp/camilladsp/statefile.yml
ls -la /home/dsp/camilladsp/configs/
```

Check port 8080, current active config and whether the existing experimental EQ process is running. Do not change or stop another service blindly. Do not paste credentials or private device identifiers.

## Prepare and install read-only

Copy the extracted integration folder to your Pi (e.g. `scp -r CamCoreEQ-integration dsp@camilladsp.local:~/`). These commands assume it is at `~/CamCoreEQ-integration` and the source clone is `~/CamCoreEQ`:

```bash
cd ~/CamCoreEQ-integration
# Read reviewed upstream file without changing the existing checkout.
git -C ~/CamCoreEQ show 3b0bd39a1806d7db56c3062733734ae02fc609d3:index.html > upstream-index.html
python3 prepare.py upstream-index.html
sudo ./deploy/install-readonly.sh
```

If the commit is not locally present, retrieve it with `git -C ~/CamCoreEQ fetch https://github.com/gabrielzv1233/CamCoreEQ.git 3b0bd39a1806d7db56c3062733734ae02fc609d3`, then repeat `git show`. If your Pi cannot access the Internet, prepare the HTML on your PC and copy the bundle. No dependency downloads at runtime. To build the binary yourself: `GOOS=linux GOARCH=arm64 CGO_ENABLED=0 go build -trimpath -o bin/camcoreeq-linux-arm64 .`. The installed binary is compiled for ARM64. The optional YAML comparison helper uses `/usr/bin/python3` and PyYAML (`python3-yaml` on Debian); no requirement to install anything else for the first read-only test. If missing, the disk match will be unknown except for exact matches.

`install-readonly.sh` checks the port and refuses to overwrite an existing installation. It starts only the new EQ service, not enabled at boot, and does not modify Nginx. Read the `api/config` response. A supported profile returns bands, sample rate, and a preflight lock message; an unsupported one returns the reason. If the API errors, use `journalctl -u camcoreeq-integration -n 100 --no-pager`. Do not enable writes until the actual layout matches expectations.

## Authenticated Nginx route

Backup the current site file; inspect its server block. Copy the contents of `deploy/nginx-location.conf` inside that server block (not globally) using your editor. Check the actual auth realm and file against the existing `/control/` location. An existing exact/regex location must be reconciled first. The longer prefix intercepts the placeholder with no main Go server change, strips `/control/eq/` before proxying, and leaves `/control/`, `/gui/index.html`, and `/` unchanged.

```bash
sudo cp -a /etc/nginx/sites-available/camilladsp /etc/nginx/sites-available/camilladsp.before-camcoreeq
sudo nano /etc/nginx/sites-available/camilladsp
sudo nginx -t && sudo systemctl reload nginx
```

Open `http://camilladsp.local/control/eq/` or `http://192.168.4.1/control/eq/`. Check the auth prompt, graph load, profile label, no automatic changes, and existing main and Advanced DSP links. Do not expose this HTTP service or the DSP WebSocket publicly. The legacy CamillaGUI and direct port 1234 are not newly protected by this integration.

## Enable writes after verification

Before enabling, back up the current YAML profiles and statefile to a separate private directory. Confirm AirPlay and Bluetooth both play and no other editor is automatically applying configs. Test at low car stereo volume. Enable only when the graph and actual filter layout match:

```bash
cd ~/CamCoreEQ-integration
sudo install -d /etc/systemd/system/camcoreeq-integration.service.d
sudo install -m 0644 deploy/enable-writes.conf /etc/systemd/system/camcoreeq-integration.service.d/enable-writes.conf
sudo systemctl daemon-reload
sudo systemctl restart camcoreeq-integration.service
sudo systemctl status camcoreeq-integration.service --no-pager
```

Reload the EQ page. Change one peaking band by -1 dB, Apply, compare the active config in Advanced DSP, check no audio interruption, verify HPF/routing unchanged, then Save only if desired. Check dirty/saved state and compare disk file. Test stale conflict with a second editor, A/B, reconnect, all-band bypass, preset load, persistence after a deliberate reboot, and both source modes. Once accepted, `sudo systemctl enable camcoreeq-integration.service`. Don't edit concurrently in both editors. Optional live edits are disabled until switched on in the browser; begin with manual Apply.

## Rollback

The following restores the Nginx file only if it is still appropriate (do not overwrite newer unrelated edits). This stops only the EQ service. It does not roll back live or saved DSP changes:

```bash
sudo systemctl disable --now camcoreeq-integration.service
sudo cp -a /etc/nginx/sites-available/camilladsp.before-camcoreeq /etc/nginx/sites-available/camilladsp
sudo nginx -t && sudo systemctl reload nginx
```

If a profile was saved, inspect its timestamped `.camcoreeq-*.bak` alongside the YAML. To restore actual audio settings use Advanced DSP to explicitly load/apply a verified known-good config and save as appropriate. Never automatically overwrite a newer profile. For lock-only rollback, remove the `enable-writes.conf` drop-in, daemon-reload and restart EQ only.

## Validation performed

`go test ./...` passes. Tests cover 24 named top-level/subtests (routing/HPF preservation, unsupported layouts, bounds/stale identity, read-only HTTP, presets/path validation, profile and disk conflicts, a fake WebSocket server implementing the documented protocol, apply/readback, save backup/file mode, and refusal if validation or profile checks fail). Mock HTTP and emulated DSP are not actual hardware. `node --check` passes for the three adapter snippets; the upstream source edit ranges and untouched JS syntax were inspected via GitHub. Python preparation script syntax validated. No actual browser rendering, installed Pi config, service/Nginx reload, live music or reboot test was available. There is no claim that this snapshot is production-ready. Inspect the actual graph in local preview before deploying.

References: https://www.camilladsp.com/docs/camilladsp/4.1.x/websocket/ ; https://github.com/HEnquist/camilladsp/blob/v4.1.3/src/socketserver.rs ; https://github.com/gabrielzv1233/CamCoreEQ .

### v0.9.12
Default is a fixed eight-band flat preset with 0 dB manual preamp. Existing files named Default (case insensitive) are hidden and protected, not deleted. The last successfully applied preset name is recorded server-side per active profile (one last selection), with browser fallback. On load the actual DSP settings remain authoritative: matching presets are selected, otherwise Custom is shown. Save to disk is still required for audio changes to survive DSP reboot.

## Live Raspberry Pi Validation (Batch 6)

Validated on Raspberry Pi 3 Model B Rev 1.2 (Debian 13 trixie, `arm64`, Go `1.24.4 linux/arm64`, CamillaDSP `4.1.3`) from `import/go-integration` (`789ba12`):

- `bash deploy/upgrade.sh` generated `web/index.html` (`197,862` bytes, SHA-256 `9a8d79ebefbd9f60e5e3c3e33b7311ea1af549f0ccf17a3d1124909774f70cfa`, bit-for-bit identical to Linux CI; `CamCoreEQ · v0.9.18`, `0` stray `margin:0 8px`), passed `go vet ./...` and `go test ./...` on ext4 (`ok camcoreeq-local 1.417s`, strict POSIX `0640` active), backed up the prior installation, restarted `camcoreeq-integration.service`, and passed `/api/config`.
- Automated live checks passed: `/api/levels` proxy to PiPlayer (`200`), `POST /api/levels` (`405`), missing `X-Camilla-EQ` (`403`), out-of-range band gain (`422`), stale revision conflict (`409`), 200 ms edit rate limiter (`429`), live apply (`dirty: true`), atomic save with timestamped `.camcoreeq-<UTC>.bak` preserving `0664` ownership and unmanaged `Highpass` stage, `Default` preset protection (`403`) + temporary preset CRUD, `rollback.sh` path-traversal rejection + full restore/redeploy, and post-reboot recovery (`dirty: false`, `state: Running`).
- Still manual: real-browser and iPhone Safari (~440 px) visual review of `#preampRow`, authenticated nginx `/control/eq/` pass-through, and audible listening tests. Note: validation ran while the reference Pi reported `throttled=0x50005` under-voltage.
