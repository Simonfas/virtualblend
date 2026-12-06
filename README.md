# VirtualBlend

**An open-source Windows audio mixer and experimental virtual camera.**

VirtualBlend combines your microphone, desktop audio and selected applications into a single virtual microphone using VB-CABLE. Share exactly the audio you want in voice chats, games or recording software without running OBS or changing the volume you hear in your headphones.

## Download

Open this repository's **Releases** tab and download `VirtualBlend.exe` from the latest release. No installer, Go runtime or browser runtime is required to run the executable. VB-CABLE must be installed separately; RNNoise is optional. Version 2.9.4 embeds the original precompiled Unity Capture filters, registered under the custom name VirtualBlend Camera. Install it once from the app; no separate UnityCapture download or build is required. Physical webcam input additionally requires FFmpeg.

The executable is unsigned. You can verify its integrity against the release's `SHA256.txt` using PowerShell:

```powershell
Get-FileHash .\VirtualBlend.exe -Algorithm SHA256
```

Compare the result with the published hash. A checksum verifies file integrity, not the identity of the publisher.

## Features

- Mix a physical microphone with desktop audio and selected applications.
- Three capture modes: full desktop, selected applications only, or all discovered audio applications with individual controls.
- Per-application gain (0–200%), inclusion and mute, without changing your normal playback volume.
- Microphone gain up to 1000% (+20 dB), with microphone peak protection.
- Optional local RNNoise AI noise reduction for the physical microphone only.
- Volume, stereo balance, mono, mute, delay and live audio meters.
- Record five seconds from the actual virtual microphone and play back the test recording.
- Automatically discover audio applications and remember preferences.
- Native English Windows interface, no OBS or browser required.
- Experimental virtual camera with animated test pattern, primary desktop capture window capture, optional FFmpeg webcam input, live preview and a configurable video filter stack.

## Layered camera scenes

- Use a physical webcam as a background and add up to six independent Window Capture overlays.
- Move and resize layers in the live preview, adjust precise percentage geometry and opacity, and reorder or hide layers.
- Each overlay has its own live filter stack, including alpha-aware color and chroma keying.
- Scene settings are saved; reconnect window targets after restarting the app. See [CAMERA.md](CAMERA.md).

## Requirements

- Windows x64. Windows 11 is recommended for application capture; process loopback requires Windows build 20348 or later. Older supported Windows 10 installations can use ordinary desktop capture.
- [VB-CABLE](https://vb-audio.com/Cable/) installed separately.
- Internet access for the optional one-time RNNoise installation.
- Source builds require Go 1.23.2+ only; the pinned camera DLLs are bundled. No C++ compiler or Windows SDK is required.

## Getting started

1. Install VB-CABLE from its official website and restart Windows if required.
2. Launch `VirtualBlend.exe` and choose your microphone and normal playback device.
3. Select `CABLE Input` as the mixer output and `CABLE Output` as the virtual microphone.
4. Optionally rename the recording endpoint to `Output` via Windows sound settings using **Rename Output**.
5. Choose a capture mode, configure the sources and click **Start**.
6. In Discord, a game or another receiving application, choose `CABLE Output` (or `Output`) as its microphone.

Keep your normal playback device separate from CABLE Input. Avoid returning a caller's audio to the same call, which creates echo.

### Application audio

Start playback in an application if it is missing from the list. The mixer scans for audio sessions every two seconds. In **Selected applications only**, enable the programs you want. In **Desktop (individual app controls)**, discovered programs are included by default. **Full desktop (unfiltered)** captures the selected playback endpoint without individual controls.

Change capture mode while stopped; individual app settings can be changed while mixing. Process-tree capture may include child processes and settings are shared by executable filename. Some system, protected or exclusive-mode audio may not be individually capturable.

### Microphone boost and RNNoise

Start at 100% gain and increase gradually. The microphone peak limiter reduces excessive peaks; the combined mix can still clip if several sources are too loud.

While stopped, click **Install RNNoise** to download the pinned MSYS2 Windows package and verify its SHA-256 before extraction. Enable **RNNoise AI (mono)**. Noise reduction runs locally at 48 kHz in 10 ms frames and affects the microphone only; stereo microphone audio becomes mono. The DLL is not bundled. If installation fails, see [the detailed manual](MANUAL.md).

### Test the virtual microphone

While mixing, click **Record 5 seconds** and speak or play audio. The test captures the actual VB-CABLE recording endpoint. After recording completes, stop the mixer and click **Play recording** to listen on your physical playback device. Stopping prevents feedback. The recording is stored in memory only.

### Virtual camera (experimental)

Select the **Virtual Camera** tab in the main window. The audio mixer and camera can run simultaneously; switching tabs does not stop either stream. Click **Install / repair camera** and approve Windows administrator permission. Select **VirtualBlend Camera** in your receiving application. See [CAMERA.md](CAMERA.md) for installation, removal, limitations and a test procedure.

See [CAMERA.md](CAMERA.md#advanced-camera-and-filters) for the new window capture and filter controls.

### Settings and privacy

Settings are saved locally in `%APPDATA%\VirtualBlend\settings-v2.json`. Existing OutputMixer settings and RNNoise installations may be reused. Audio is processed locally, with no telemetry or persistent recordings implemented in VirtualBlend. The optional RNNoise installer contacts the MSYS2 download server.

## Build from source

Download or clone this repository on Windows. Install Go 1.23.2 or newer. From the repository directory, run:

```bat
build.cmd
```

This validates and embeds the bundled x86/x64 Unity Capture DLLs and upstream license notices in the Go executable, runs tests, and produces `dist\VirtualBlend.exe`. GitHub Actions performs the same build automatically for a version tag. No native build, separate camera installer download or external network access is required for the camera component. The binary checksums are pinned in `camera_assets.go`. The original filter binaries are intentionally included in `camera_payload/`.

## Contributing

Issues and pull requests are welcome. Include Windows version/build, capture mode, audio devices and clear reproduction steps when reporting audio issues. Run `go test ./...` before submitting changes. Do not commit generated binaries, private settings or third-party driver packages other than the pinned camera payload and its license notices.

## License and dependencies

VirtualBlend's original code is provided under the [MIT License](LICENSE). The vendored Go zstd decoder and Go runtime retain their own BSD-style license and patent notices; see [third-party](third-party/) and [internal/zstd](internal/zstd/). VirtualBlend Camera uses the original MIT-licensed Unity Capture filter with its supported custom name registration option; upstream license notices are preserved and embedded by the build. The filter retains the original COM identifiers and shared-memory protocol. A separate Unity Capture installation must be removed before installing VirtualBlend Camera. VB-CABLE is a separately distributed third-party driver and is not included or relicensed here. [RNNoise](https://github.com/xiph/rnnoise) is an optional BSD-licensed dependency installed separately.

## Current test status

Version 2.9.4 (experimental camera): the Windows x64 executable cross-compiles successfully with both precompiled filter DLLs and license notices embedded. Go unit tests pass. The original filter DLLs are reused, not recompiled. Live Windows GUI, device routing, per-process audio capture, RNNoise inference, virtual camera registration and frame delivery, and optional package installation have not yet been validated on a Windows machine. See [MANUAL.md](MANUAL.md) for known limitations and setup details.

### 2.9.1: low-latency camera update

The physical webcam reader now runs independently of the compositor with a bounded latest-frame mailbox. Window overlays have separate capture/filter workers capped at 15 FPS to reduce contention. The status reports skipped webcam frames and local processing age. See [CAMERA.md](CAMERA.md) for limitations.

### 2.9.2: independent camera output

Enable Live Preview replaces Preview only. Separate output and preview workers consume the newest composed frame, with bounded freshness, automatic transport reconnect and connection diagnostics. See [CAMERA.md](CAMERA.md). The embedded camera DLLs are unchanged.

### 2.9.3: Settings

A new Settings tab controls camera diagnostic visibility. Detailed statistics are hidden by default; enable Show camera diagnostics to display FPS, frame age, sent frames, requests, skips and reconnects. The preference is saved; basic status remains visible.


### 2.9.4: Fill camera and preview

Physical webcam input is scaled to cover the selected output resolution and center-cropped instead of letterboxed. The local preview also uses centered Fill to cover its viewport, preserving aspect ratio. Its crop is display-only and does not change the selected output resolution or scene composition. Layer outline, drag and resize coordinates use the same Fill geometry; parts of the scene outside the preview viewport may be cropped from view (use the numeric transform controls to position them). Desktop and Window Capture source scaling, transparent layer padding and explicit filters are unchanged. Black pixels contained in a source or intentionally introduced by filters are not automatically removed.
