# VirtualBlend Camera (experimental)

VirtualBlend 2.9.4 embeds the original, unmodified x86 and x64 [Unity Capture](https://github.com/schellingb/UnityCapture) DirectShow filters from the supplied upstream archive (revision `3ed54c325e0ad71afcf4f246c07e5e17b3d7f2d2`). The app registers the camera using the upstream custom-name option, **VirtualBlend Camera**. No separate installer download or compiler is required. This is a user-mode DirectShow filter, not a new kernel driver. Both filters and license notices are embedded in `VirtualBlend.exe`.

## Install once

1. Launch `VirtualBlend.exe` normally.
2. Select the **Virtual Camera** tab in the main window and click **Install / repair camera**.
3. Approve Windows administrator permission. The program extracts the embedded filters into `Program Files\VirtualBlend\Camera` and registers both architectures using the matching `regsvr32.exe` executables.
4. Restart receiving apps to refresh their camera list.
5. Choose **Animated test pattern**, **Primary desktop** or **Physical webcam**, or **Window Capture** and click **Start virtual camera**. Choose **VirtualBlend Camera** in your receiving app.

The original filters retain Unity Capture's COM identifiers and shared-memory protocol. A separate Unity Capture installation cannot safely coexist with this integration; the installer checks for conflicting registrations and refuses to replace them. If Unity Capture is already installed, remove it using its own uninstaller before continuing. Do not run Unity Capture publishers alongside VirtualBlend. The original filter's inactive/status image behavior is unchanged.

Physical webcam input still requires a prebuilt FFmpeg executable next to VirtualBlend or on PATH; use **Get FFmpeg** and **Refresh webcams**. Test pattern and desktop capture do not require FFmpeg. VB-CABLE remains required for audio output. No OBS, Unity, Python or compiler is required by release users.

## Main window

Use the **Audio Mixer** and **Virtual Camera** tabs to switch between controls without opening another window. Webcam discovery runs when the camera tab is first selected. Audio and video continue running when their controls are hidden. Closing the main window stops both streams.

## Test and remove

Start the animated test pattern at 720p/30 FPS. Open your receiving application's camera preview and choose **VirtualBlend Camera**; confirm that the pattern moves. Status reflects recent frame requests, not independent confirmation of the displayed image. Click Stop to end sending. Close receiving applications before repairs or removal. Click **Uninstall camera** and approve the Windows prompt. The installer refuses to unregister a separate Unity Capture installation. The original filter may show a status image rather than black when inactive.

The filter uses DirectShow; applications that reject DirectShow virtual cameras may not recognize it. Receiving applications negotiate their own frame rate and resolution; 15/30/60 FPS and 480p/720p/1080p are sender targets. Desktop mode captures the primary visible screen and may not capture protected content.

## Build and verification

Run `build.cmd` with Go installed. The original filter files in `camera_payload` are pinned by SHA-256, checked for architecture and embedded. No C++ compilation is necessary. Go unit tests and Windows cross-compilation pass, and the final executable contains both original DLL byte sequences. Actual Windows registration and frame delivery have not been tested here. The executable is unsigned.

Unity Capture is copyright (c) 2018 Bernhard Schelling, based on UnityCam copyright (c) 2016 MHD Yamen Saraiji. The filter is MIT-licensed. Full copyright and license notices are included in `camera_payload/UPSTREAM-NOTICES.txt` and embedded in the EXE. The source of the original filters is available at [the pinned upstream revision](https://github.com/schellingb/UnityCapture/tree/3ed54c325e0ad71afcf4f246c07e5e17b3d7f2d2). VirtualBlend does not claim authorship of the upstream filters.


## Advanced camera and filters

1. Select **Window Capture** under Video source, click **Refresh windows**, and choose the desired window. VirtualBlend itself is excluded. No desktop fallback is used if capture fails. Alternatively select the webcam, test pattern or desktop source.
2. Choose output resolution and FPS. Click **Start virtual camera** to publish video. Toggle **Enable Live Preview** to show or hide the local preview without stopping the output. Use **Stop virtual camera** to end capture and publishing. The checkbox is enabled by default on app startup.
3. Choose a filter and click **Add filter**. Select it in the stack and edit its labelled settings. Click **Apply filter settings (live)** to commit the changes. Use **Enabled** and Apply to bypass a filter, Move up/down to change order, Reset filter or Remove. Changes apply to the next frames without restarting the camera. The list is processed top to bottom. Up to 12 filters are supported.
4. Filters are saved to `%APPDATA%\VirtualBlend\video-filters.json` and reused on launch. LUT and image paths refer to local files; unavailable or invalid filters are disabled on launch. The output preview shows the same processed frame sent to the camera, downsampled and updated at approximately 10 FPS when enabled.

| Filter | Controls |
|---|---|
| Chroma Key | RGB key color, similarity and smoothness (chroma distance) |
| Color Key | RGB key color, similarity and smoothness (RGB distance) |
| Color Correction | Brightness, contrast, saturation, gamma |
| Crop / Pad | Signed left/top/right/bottom pixel values on the output canvas; positive crops, negative pads, then resamples to output size |
| Scaling / Aspect Ratio | Width/height percentages and X/Y offsets |
| Luma Key | Minimum and maximum luminance, smoothness |
| Render Delay | 0–1000 ms target, limited by 128 MiB total frame buffer budget and actual FPS |
| Scroll | Signed horizontal/vertical pixels per second at target FPS |
| Sharpen | Strength |
| Apply LUT | Local standard 3D `.cube` file (2–65 points per axis, default 0–1 domain, nearest-neighbor sampling), intensity |
| Image Mask / Blend | Local PNG/JPEG path, intensity, mode 0 (luminance mask) or 1 (alpha-aware overlay) |
| Flip | Horizontal or vertical mirror |

This is a CPU-based SDR pipeline. Keyed and masked pixels on the base source fade to black. On window overlays, they reveal the layers below using an alpha mask. The final virtual camera frame is opaque. HDR tone mapping and SDR-on-HDR composition are not implemented. Filters are not OBS plugins and may differ visually from OBS. Window capture uses Win32 PrintWindow on the capture thread: minimized windows are black, hardware-accelerated/protected windows may return black or fail, and a hung application may delay stopping capture. There is no dedicated game capture. The multi-source scene compositor uses CPU-based window capture. Resolution and FPS are targets; measured FPS is displayed during capture. Multiple filters, especially at 1080p/60, may reduce throughput. Start at 720p/30 FPS. No Windows runtime capture or UI test was performed during this build.

## Layered scenes

1. Choose **Physical webcam (FFmpeg)** as the base source and select the webcam. Start the virtual camera.
2. In the Window Capture dropdown, select a window and click **Add window** in Scene Layers. Add up to six overlays. You can refresh the list and add or reconnect windows while running. The base source is always at the back.
3. Click a layer in Scene Layers to edit its filters independently. Add or edit filters on the right, and use Apply to commit filter settings. Select the Base video source row to edit its existing filter stack instead. Each layer supports up to 12 filters.
4. Drag a visible overlay in the preview to move it; click an overlay to select it or use the layer list for overlapping windows. Drag the selected layer's yellow bottom-right corner to resize it. The outline is preview-only and never sent to the virtual camera. Use X/Y/Width/Height percentages and Apply transform for precise placement; dimensions are independent and can stretch the image. Opacity is 0–100%. Use Visible to hide a layer; Back/Front move the selected layer one step in the stack.
5. Scene layout, filter settings and window titles are saved in video-scene.json. For privacy, window handles are never persisted or automatically matched: after restarting VirtualBlend select each desired window and use **Reconnect**. A closed window is skipped, never replaced with the desktop. Minimized windows are transparent on overlays.

Overlays are captured at up to 960 pixels wide, retaining the output canvas aspect ratio before scaling to their layer rectangle; transparent padding shows the webcam beneath. The entire composition is sent as one opaque BGR24 frame. Each overlay has a 16 MiB render-delay buffer budget, in addition to the base source's 128 MiB budget. CPU load and supported FPS depend on the number of layers, capture compatibility and filters. PrintWindow may fail or block on some windows; Windows runtime testing remains outstanding.

## Low-latency video (introduced in 2.9.1)

Physical webcam input is drained continuously on a separate goroutine. A bounded single-frame mailbox replaces unprocessed frames instead of accumulating a queue. The compositor uses the newest complete frame at the selected output rate. FFmpeg DirectShow input buffering is limited to 16 MB. Under load, frames may be skipped rather than displayed increasingly late. The status shows skipped webcam frames per reporting interval and the processing age measured since the frame was read from FFmpeg; this is not sensor-to-display latency and excludes any intentional Render Delay filter.

Window overlays capture and apply their own filters on independent workers capped at 15 FPS (or the selected output FPS if lower), then publish the latest completed layer image. A blocked or stale overlay is hidden after one second instead of holding up the base webcam. A blocked Win32 PrintWindow call itself cannot be cancelled by Go; it may keep its capture thread and resources until it returns. The standalone Window Capture base source still uses synchronous PrintWindow. Frame rates and CPU usage are not guaranteed. If the camera remains slow, start at 720p/30 FPS and disable Render Delay and expensive filters temporarily. Intentional Render Delay is still frame-count based, so it can exceed its configured milliseconds if actual FPS falls. No real-time video tests were run on Windows in this build.

## Independent preview and output (2.9.2)

The Preview only button has been replaced by Enable Live Preview. Capture and filters publish to a single-frame mailbox; independent preview and output workers read the latest complete frame. The output worker runs at the selected FPS, may repeat the current frame for up to 500 ms after composition, and stops sending stale frames beyond that threshold. Preview painting does not open a second camera device. No frame queue is replayed after reconnecting. This is not a guarantee of end-to-end latency; upstream capture buffering and intentional Render Delay are separate.

The sender retries the original Unity Capture handshake, with a bounded mutex wait and automatic reset after a stalled handshake or idle receiver. When Settings > Show camera diagnostics is enabled, the status shows the exact handshake stage or Windows error, plus cumulative Sent (frames written and signaled, including repeats), Requests (observed request events, not verified display frames), Reconnects (transport resets), Skipped (composed frames overwritten before output reads them) and Output frame age (time since composition, not sensor-to-display latency). No consumer is opened by the preview. If a browser still shows the green Unity Capture diagnostic pattern, test Animated test pattern at 640 x 480 / 30 FPS with Enable Live Preview disabled. Enable Show camera diagnostics in Settings and check Sent and Requests and report the full connection status. Run VirtualBlend normally, not elevated, and restart the receiving browser after camera registration. Actual Windows camera delivery remains unverified.

## Settings (2.9.3)

The new Settings tab includes Show camera diagnostics, off by default for new and existing installations without this preference. Enable it to see detailed camera metrics in the camera tab and Settings. Your selection is saved. Basic status and connection errors remain visible when disabled. This setting does not affect camera processing, live preview, output or reconnect behavior.


### 2.9.4: Fill camera and preview

Physical webcam input is scaled to cover the selected output resolution and center-cropped instead of letterboxed. The local preview also uses centered Fill to cover its viewport, preserving aspect ratio. Its crop is display-only and does not change the selected output resolution or scene composition. Layer outline, drag and resize coordinates use the same Fill geometry; parts of the scene outside the preview viewport may be cropped from view (use the numeric transform controls to position them). Desktop and Window Capture source scaling, transparent layer padding and explicit filters are unchanged. Black pixels contained in a source or intentionally introduced by filters are not automatically removed.
