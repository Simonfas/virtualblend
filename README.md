# VirtualBlend

**An open-source Windows audio mixer for your microphone and application audio.**

VirtualBlend combines your microphone, desktop audio and selected applications into a single virtual microphone using VB-CABLE. Share exactly the audio you want in voice chats, games or recording software without running OBS or changing the volume you hear in your headphones.

## Download

Open this repository's **Releases** tab and download `VirtualBlend.exe` from the latest release. No installer, Go runtime or browser runtime is required to run the executable. VB-CABLE must be installed separately; RNNoise is optional.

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

## Requirements

- Windows x64. Windows 11 is recommended for application capture; process loopback requires Windows build 20348 or later. Older supported Windows 10 installations can use ordinary desktop capture.
- [VB-CABLE](https://vb-audio.com/Cable/) installed separately.
- Internet access for the optional one-time RNNoise installation.
- Go 1.23.2 or a compatible newer Go version only if building from source.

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

### Settings and privacy

Settings are saved locally in `%APPDATA%\VirtualBlend\settings-v2.json`. Existing OutputMixer settings and RNNoise installations may be reused. Audio is processed locally, with no telemetry or persistent recordings implemented in VirtualBlend. The optional RNNoise installer contacts the MSYS2 download server.

## Build from source

Download or clone this repository, then open a command prompt in its root directory. Install [Go](https://go.dev/dl/) if needed.

```bat
build.cmd
```

The script runs the unit tests and produces `dist\VirtualBlend.exe` (Windows x64).

Manual build in Command Prompt:

```bat
go test ./...
set GOOS=windows
set GOARCH=amd64
set CGO_ENABLED=0
go build -trimpath -ldflags="-s -w -H=windowsgui" -o VirtualBlend.exe .
```

No external Go modules, C compiler or Windows Driver Kit are required. The Windows audio implementation uses WASAPI and Win32 APIs. The source includes a vendored Go zstd decoder for the optional RNNoise installer.

## Contributing

Issues and pull requests are welcome. Include Windows version/build, capture mode, audio devices and clear reproduction steps when reporting audio issues. Run `go test ./...` before submitting changes. Do not commit generated binaries, private settings or third-party driver packages.

## License and dependencies

VirtualBlend's original code is provided under the [MIT License](LICENSE). The vendored Go zstd decoder and Go runtime retain their own BSD-style license and patent notices; see [third-party](third-party/) and [internal/zstd](internal/zstd/). VB-CABLE is a separately distributed third-party driver and is not included or relicensed here. [RNNoise](https://github.com/xiph/rnnoise) is an optional BSD-licensed dependency installed separately.

## Current test status

Version 2.5: the Windows x64 executable cross-compiles successfully and the unit tests pass. Live Windows GUI, device routing, per-process audio capture, RNNoise inference and the optional package installation have not yet been validated on a Windows machine. See [MANUAL.md](MANUAL.md) for known limitations and setup details.
