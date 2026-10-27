# Syntropy - complete exact-blue brand kit

Start with Syntropy-Brand-Kit.html for the visual overview; Brand-Guidelines.md and PDF/Syntropy-Brand-Guidelines.pdf define usage. This is a new independent kit. Former brand kits and comparisons remain untouched.

## Deliverables
- SVG/: full logo and icon in colour, dark, navy mono and white; brand sheet.
- PNG/: logos at 2000/4000/8000 px and icons at 1024/2048/4096 px; 3200 px brand sheet.
- Editable/: live-text SVGs and self-contained HTML master; Fonts/: unchanged OTF and WOFF2 identity fonts.
- PDF/: five-page brand guidelines and four-page vector handoff.
- Web/: light/dark CSS tokens, favicon, app/touch icons.
- Applications/: avatar, signage and sample voucher in SVG/PNG; visual portal specimen.
- Animation/: self-contained preview, animated SVGs, 4K MP4s, transparent WebM, poster PNGs and animated WebP preview.
- Source/: reproducible builders/reference inputs; Validation/: geometry, color, export, browser, PDF, media and preservation checks.

Primary blue is exactly #0069A8, sampled from the supplied button. The lettering and original clipped ribbon tail are #082F49 navy on white. The identity uses solid paints; the navy tail preserves the ribbon fold, while brighter chart blues are reserved for UI charts. Dark uses the same blue and navy tail with near-white text; mono is navy and reverse is white. PNGs are transparent except explicitly backgrounded brand sheets and application examples.

Use outlined SVG for portable delivery. Install the supplied OTF fonts for desktop editing. Fonts contain only the characters required by the identity; read FONT-NOTES.md. PDF and digital masters use sRGB; obtain a printer profile/proof for process-specific color conversion.

## Reproduction
Run Source/build.py with Python/reportlab/pypdf/fonttools, then Source/export.cjs with Node/sharp/playwright. Motion: run Animation/Source/build_motion.py (fontTools), Animation/Source/build_preview.cjs, then Animation/Source/export_motion.cjs with SYNTROPY_FFMPEG set to a full FFmpeg executable. Run Animation/Source/verify_media.py. Set SYNTROPY_SUPPORT_FONT_DIR to a directory containing DejaVuSans.ttf and DejaVuSans-Bold.ttf for supporting sheet typography. Immutable reference inputs are included under Source/Reference. Dependencies are not included.
