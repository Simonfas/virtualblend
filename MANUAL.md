# VirtualBlend manual

For the experimental v2.9.4 camera feature, see [CAMERA.md](CAMERA.md). The following v2.5 audio documentation remains applicable.

# Detailed manual — VirtualBlend 2.5

Original v2.5 technical documentation, retained for reference.

```text
VIRTUALBLEND 2.5 (Windows x64)
=================================================
Native Windows desktop application with an English interface. No OBS,
custom driver, or browser runtime. VB-CABLE remains required.

INSTALLATION
1. Install VB-CABLE if necessary from https://vb-audio.com/Cable/ and
   reboot Windows. The third-party driver is not redistributed here.
2. Extract this archive and run VirtualBlend.exe. Choose your microphone,
   normal playback device, CABLE Input and CABLE Output.
3. Optional: click Rename Output and rename the cable recording device
   to Output in Windows Sound settings. Refresh devices afterward.
4. Select a capture mode, press Start, and select CABLE Output (or Output)
   as the microphone in the receiving program.

MICROPHONE BOOST / RNNOISE AI
- Microphone Volume now goes from 0 to 1000% (1000% = +20 dB).
  Desktop and application gain remain 0–200%. Start at 100%, then increase
  gradually. A mic-only peak limiter reduces excessive peaks; the combined
  mix can still clip if several sources are too loud.
- While stopped, click Install RNNoise. The mixer downloads Xiph RNNoise
  0.2 (MSYS2 ucrt64 Windows x64 package), checks its pinned SHA-256, extracts
  only the DLL and license, and enables the checkbox if the library loads.
  No admin privileges, OBS, or extra driver are required. Internet access
  is required once for installation; filtering is offline thereafter.
- Toggle RNNoise AI (mono) on/off even while mixing. RNNoise processes only
  your physical microphone, before its gain and peak limiter, at 48 kHz
  in 10 ms frames. Other applications and desktop audio are unaffected.
  Stereo mic input is downmixed to mono while enabled. The filter can
  introduce additional latency and may attenuate some speech or sounds.
- Use Record 5 seconds to compare the actual VB-CABLE output with RNNoise
  enabled and disabled. Stop the mixer before playing the recording.
- RNNoise is not bundled because the binary download was unavailable in
  the build environment. The mixer works without it, but the AI checkbox
  is unavailable until installation succeeds. If the install fails, see
  https://packages.msys2.org/packages/mingw-w64-ucrt-x86_64-rnnoise
  for the package. The pinned package file and SHA-256 are:
  https://mirror.msys2.org/mingw/ucrt64/mingw-w64-ucrt-x86_64-rnnoise-0.2-2-any.pkg.tar.zst
  6892ed69c436e9d5f006df8b3fcf7efb2f57d556338db545eb8e2d6e55a820cf
  For manual installation, verify that hash and extract ucrt64/bin/
  librnnoise-0.dll and ucrt64/share/licenses/rnnoise/LICENSE into
  %APPDATA%\VirtualBlend\rnnoise, then reopen the mixer.
  Upstream: https://github.com/xiph/rnnoise (BSD-3-Clause).

APPLICATION AUDIO
- Selected applications only: start playback in each desired application,
  then select the executable in the application list and tick Include in
  output. Leave unwanted applications excluded. New apps default to excluded.
- Desktop (individual app controls): all discovered audio applications
  are included at 100% by default. Select any one to adjust its output
  volume (0–200%) or mute it. App gain affects the mixer output only,
  not your Windows playback volume. The Desktop channel is a master bus.
- Full desktop (unfiltered): original endpoint loopback including system
  sounds, without individual app controls.
- The application list polls physical playback endpoints every 2 seconds;
  Refresh applications requests an immediate scan. Apps with saved settings
  stay in the list even when closed. Start playback if an app is missing.
- Switch capture mode while stopped; app inclusion, mute, and gain can be
  adjusted while running. Preferences persist by executable filename.
- Process capture uses Windows WASAPI application loopback (documented
  minimum build 20348; Windows 11 recommended). It captures the selected
  process tree across playback devices, not just the chosen headset.
  The physical playback selector is used by unfiltered desktop capture
  and test playback. System sounds with no identifiable process, protected
  audio, exclusive-mode streams, and some unusual app process trees may
  not be individually capturable. There is no unfiltered fallback in the
  selected-app mode; unselected apps are not deliberately added to the mix.
  Apps sharing an executable name share settings; child processes can be
  included by Windows as part of the selected process tree.
- Avoid returning another caller's audio to that same call (echo).
  Keep CABLE Input separate from your normal Windows playback device.

TEST OUTPUT MICROPHONE
While mixing, click Record 5 seconds and speak or play audio. The meter
reads the actual VB-CABLE recording endpoint. After recording finishes,
press Stop, then Play recording to listen on your physical playback
endpoint. Stopping prevents recapture of the test. The recording is RAM
only; no uploads, telemetry or persistent recordings.

SETTINGS
%APPDATA%\VirtualBlend\settings-v2.json. If no new settings file exists,
VirtualBlend reads the previous OutputMixer settings automatically. It also
uses the previously installed RNNoise DLL if the new one is absent.
The old files are left untouched.

BUILD / TEST STATUS
Windows x64 EXE cross-compiled. Eleven unit tests passed, including
existing mixer and app selection tests, microphone gain, peak limiter,
RNNoise framing and resampling with a mock processor, settings persistence,
and extraction of a synthetic compressed package. Actual RNNoise inference,
package download/installation, Windows GUI, live audio session enumeration,
process loopback, and VB-CABLE routing have not been tested on Windows.
Unsigned executable. The bundled zstd decoder is from Go 1.23.2; its
license and patent notice are in source/internal/zstd/.
Source: source/; run go test ./... and build.cmd with Go installed.
Reference: https://learn.microsoft.com/en-us/samples/microsoft/windows-classic-samples/applicationloopbackaudio-sample/
```
