# Syntropy exact-blue motion identity

Same 3.2-second reveal as the former identity, with the new #0069A8 symbol body/accent and #082F49 folded tail/lettering. Shapes and opacity timing are retained exactly. The identity settles by 1.4 seconds and holds to 3.2 seconds.

- Syntropy-Animation.html: offline interactive preview with logo/icon, primary/dark/navy/white selection, replay, pause and timeline controls. Reduced motion shows the final static artwork.
- SVG/: eight transparent animated vectors, covering logo and icon in colour, dark, navy mono and white.
- Video/: 3840 x 2160, 60 fps, 3.2-second colour-on-white and white-on-navy MP4s; transparent VP9 WebM of the colour identity. Silent video. Video compression/chroma sampling may introduce small RGB differences; the SVG/static masters are authoritative.
- Poster/: 4K final-frame PNGs; Syntropy-Preview.webp: 960 x 540 animated preview.
- Source/: static masters, timing and reproducible builders; Validation/: geometry/final-frame, media and browser checks.

Use SVG for crisp exact-color web artwork. Video cannot independently honor reduced-motion preferences; deployments should provide the static logo/poster and playback controls when needed. The reveal plays once and never loops continuously.

Rebuild using Python with fonttools and Node with sharp/playwright; set SYNTROPY_FFMPEG to a full FFmpeg executable for video exports. Follow the root README instructions. No dependency binaries are bundled.
