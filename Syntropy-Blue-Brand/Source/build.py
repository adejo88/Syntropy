"""Produce an independent exact-primary-blue identity. Former kits are read only."""
from pathlib import Path
import ast, hashlib, json, re, shutil, xml.etree.ElementTree as E
from reportlab.pdfgen import canvas
from reportlab.lib.colors import HexColor
from pypdf import PdfReader

ROOT=Path(__file__).resolve().parents[1]
KIT=ROOT.parent
BASE=KIT/'Final-Package' if (KIT/'Final-Package').exists() else ROOT/'Source'/'Reference'
MOTION_SOURCE=KIT/'Animation'/'Source' if (KIT/'Animation'/'Source').exists() else ROOT/'Source'/'Reference'/'Animation'
NS='http://www.w3.org/2000/svg'
E.register_namespace('',NS)
def tag(v):return '{'+NS+'}'+v
BLUE='#0069a8';NAVY='#082f49';WHITE='#ffffff';DARK='#070a0f'
for folder in ['SVG','PNG','Editable','Fonts','PDF','Applications','Web','Validation','Source/Reference','Animation/SVG','Animation/Source/Masters','Animation/Video','Animation/Poster','Animation/Validation']:
    (ROOT/folder).mkdir(parents=True,exist_ok=True)

# Snapshot every former deliverable before making the independent package.
if not (ROOT/'Validation'/'former-files.json').exists():
    preserved={}
    for p in KIT.rglob('*'):
        if p.is_file() and ROOT not in p.parents and p.suffix.lower() in ['.svg','.png','.zip','.html','.pdf','.otf','.woff2','.mp4','.webm','.webp','.md','.css']:
            preserved[str(p.relative_to(KIT))]=hashlib.sha256(p.read_bytes()).hexdigest()
    (ROOT/'Validation'/'former-files.json').write_text(json.dumps(preserved,indent=2))

def recolor(raw,variant):
    # The original folded tail is a separate clipped path, not a gradient stop.
    # Preserve its depth with navy while keeping the symbol body exactly blue.
    if variant in ['colour','dark']:
        raw=re.sub(r'fill="#[0]7554[Ff]"',f'fill="{NAVY}"',raw)
    if variant=='colour':
        mapping={'#07554f':BLUE,'#009b70':BLUE,'#00d77b':BLUE,'#00332e':NAVY}
    elif variant=='dark':
        mapping={'#07554f':BLUE,'#009b70':BLUE,'#00d77b':BLUE,'#00332e':'#fafafa'}
    elif variant=='mono':mapping={'#00332e':NAVY}
    else:mapping={}
    return re.sub(r'#[\da-fA-F]{6}',lambda m:mapping.get(m[0].lower(),m[0]),raw)

metrics=[]
for kind in ['Logo','Icon']:
    for variant in ['colour','dark','mono','white']:
        srcvariant='colour' if variant=='dark' else variant
        src=BASE/'SVG'/f'Syntropy-{kind}-{srcvariant}.svg'
        raw=src.read_text();updated=recolor(raw,variant)
        # Constant-color gradients become solid paints in the static master.
        if variant in ['colour','dark']:
            updated=re.sub(r'fill="url\(#(?:green|ribbon|accentGreen)\)"',f'fill="{BLUE}"',updated)
        original,converted=E.fromstring(raw),E.fromstring(updated)
        assert [n.attrib['d'] for n in original.iter() if 'd' in n.attrib]==[n.attrib['d'] for n in converted.iter() if 'd' in n.attrib]
        assert original.get('viewBox')==converted.get('viewBox')
        name=f'Syntropy-{kind}-{variant}.svg'
        (ROOT/'SVG'/name).write_text(updated)
        (ROOT/'Animation'/'Source'/'Masters'/name).write_text(updated)
        (ROOT/'Source'/'Reference'/f'Syntropy-{kind}-{srcvariant}.svg').write_text(raw)
        metrics.append({'file':name,'paths_identical':True,'viewBox_identical':True})
        if kind=='Logo':
            edit=(BASE/'Editable'/f'Syntropy-Logo-{srcvariant}-editable.svg').read_text()
            edit=recolor(edit,variant)
            if variant in ['colour','dark']:edit=re.sub(r'fill="url\(#(?:green|ribbon|accentGreen)\)"',f'fill="{BLUE}"',edit)
            (ROOT/'Editable'/f'Syntropy-Logo-{variant}-editable.svg').write_text(edit)
for p in (BASE/'Fonts').iterdir():
    if p.is_file():shutil.copy2(p,ROOT/'Fonts'/p.name)
notes=(BASE/'FONT-NOTES.md').read_text().split('## Existing-font comparison')[0]
(ROOT/'FONT-NOTES.md').write_text(notes+'\nThe exact wordmark and descriptor fonts are copied unchanged from the refined identity. Font files contain only identity characters; use a system sans serif for other copy. Install OTF files for desktop editing. Embedded WOFF2 is included in editable SVG/HTML for browsers. Preserve the final-y tspan, ss01 setting, metrics and letter positions.\n')
live=(ROOT/'Editable'/'Syntropy-Logo-colour-editable.svg').read_text().split('?>')[-1]
(ROOT/'Editable'/'Syntropy-Master.html').write_text('<!doctype html><html lang="en"><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>Syntropy blue editable master</title><style>body{margin:32px;color:#082f49;font:16px/1.6 system-ui;background:#f1f5f9}section{background:white;padding:24px}svg{width:100%;height:auto}</style><h1>Syntropy blue / editable master</h1><p>Actual live text using embedded identity fonts. Edit text nodes in the SVG; use the supplied OTF files for desktop applications.</p><section>'+live+'</section></html>')

def inline(file,x,y,w,h,prefix):
    svg=E.parse(file).getroot();svg.attrib.update(x=str(x),y=str(y),width=str(w),height=str(h))
    for n in svg.iter():
        if 'id' in n.attrib:n.set('id',prefix+n.get('id'))
        for k,v in list(n.attrib.items()):
            if 'url(#' in v:n.set(k,re.sub(r'url\(#([^)]*)\)',lambda m:'url(#'+prefix+m[1]+')',v))
    return E.tostring(svg,encoding='unicode')

sheet=['<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 1600 1200"><rect width="1600" height="1200" fill="#f1f5f9"/>']
def st(x,y,s,size=20,color=NAVY):sheet.append(f'<text x="{x}" y="{y}" font-family="DejaVu Sans, Arial, sans-serif" font-size="{size}" fill="{color}">{s}</text>')
st(48,64,'SYNTROPY / EXACT BLUE IDENTITY',30);st(48,105,'Primary #0069A8 · Navy #082F49 · Same refined geometry',20,'#475569')
for i,(variant,label,bg) in enumerate([('colour','PRIMARY / ON WHITE',WHITE),('dark','PRIMARY / ON DARK',DARK),('mono','NAVY MONOCHROME / ON WHITE',WHITE),('white','WHITE / ON NAVY',NAVY)]):
    y=145+i*220
    sheet.append(f'<rect x="48" y="{y}" width="1504" height="192" rx="8" fill="{bg}"/>')
    st(72,y+31,label,14,NAVY if bg==WHITE else '#fafafa')
    sheet.append(inline(ROOT/'SVG'/f'Syntropy-Logo-{variant}.svg',180,y+42,1000,134,f'logo{i}-'))
    sheet.append(inline(ROOT/'SVG'/f'Syntropy-Icon-{variant}.svg',1325,y+42,120,134,f'icon{i}-'))
for x,c,label in [(48,BLUE,'PRIMARY BLUE / #0069A8'),(438,NAVY,'DEEP NAVY / #082F49'),(828,WHITE,'WHITE / #FFFFFF'),(1218,DARK,'DARK / #070A0F')]:
    sheet.append(f'<rect x="{x}" y="1050" width="332" height="58" rx="4" fill="{c}" stroke="#cbd5e1"/>');st(x,1137,label,16)
st(48,1175,'Digital master: sRGB. No lighter chart blues or gradients in the logo.',16,'#475569')
sheet.append('</svg>')
(ROOT/'SVG'/'Syntropy-Brand-Sheet.svg').write_text(''.join(sheet))

guidelines='''# Syntropy - Exact Blue Brand Guidelines

Created 9 October 2026 as a separate complete kit. All former kits remain intact.

## Identity
Use the latest refined Syntropy wordmark, repaired final y, ribbon S and Wi-Fi arcs exactly as supplied. Full logo and icon path geometry, counters, descriptor spacing and proportions are unchanged. The only identity change is paint color.

## Authoritative palette
- Primary blue: #0069A8 / oklch(0.5 0.134 242.749). Sampled from the supplied SIGN IN screenshot.
- Deep navy: #082F49 / oklch(0.293 0.066 243.157). Wordmark and descriptor on white.
- White: #FFFFFF. Default light background and reversed identity.
- Near-white: #FAFAFA. Wordmark and descriptor on dark.
- Dark canvas: #070A0F. Default dark background.

The symbol body and detached final-letter accent use solid primary blue. The original clipped ribbon tail uses deep navy #082F49 to preserve the fold and depth. Do not introduce lighter chart colors or a gradient into this identity. Chart colors are for charts; success green and destructive red are semantic interface states, not logo colors. All hexadecimal values are authoritative 8-bit sRGB reproduction values.

## Variants
colour: primary blue symbol and accent, navy folded tail and navy lettering, on white.
dark: identical primary blue symbol, accent and navy folded tail with near-white lettering, on #070A0F.
mono: all artwork in navy, on white; preferred for small icons and one-color reproduction.
white: all artwork in white, on navy or a sufficiently dark solid background.
Transparent SVGs and PNGs do not include their intended background.

## Typography
The wordmark is preserved as refined vector outlines in production masters. Editable assets use the two unchanged custom identity fonts, supplied as OTF and WOFF2. These are limited-character fonts, not body-copy alphabets. Preserve the final-y alternate, descriptor positions, font sizes and baseline placement. Use a system sans serif for interface/body copy and DejaVu Sans for these supporting brand documents. Never substitute a similar font for the logo.

## Clear space and minimum sizes
Keep clear space at least equal to one Wi-Fi arc thickness around the artwork. Full logo: minimum 280 px digital or 60 mm print. Use the standalone icon below this size; icon minimum 32 px, with monochrome preferred at small sizes. Keep the supplied aspect ratios (logo 1390:465; icon 420:465). Use actual print proofs for small output.

## Background and application
Use the color identity on white and the dark identity on #070A0F. Use white on navy for signs or reversed applications. A portal primary action uses blue with white text, matching the supplied screenshot. Maintain clear voucher codes and plan/validity labels. Application examples are brand specimens; voucher values are labeled SAMPLE, and the portal is a nonfunctional visual preview.

## Digital colors
Use Web/brand-tokens.css for semantic light/dark interface roles. The brand logo blue stays #0069A8 in both themes. Light foreground uses navy for brand cohesion. Dark foreground stays near-white. Charts retain the supplied blue scale separately from identity paint. Navy against white measures 13.88:1; white against primary blue measures approximately 5.77:1. Logo text is exempt from WCAG text contrast, but UI/body text should meet the relevant threshold.

## Motion
Use the supplied 3.2-second reveal: ribbon, signal, wordmark, accent and descriptor; complete identity by 1.4 seconds, then a final hold. No scaling, retracing, rotation or color changes. The SVG/HTML preview honors reduced motion; provide the static artwork when deploying video for users requesting reduced motion. Use visible playback controls when needed.

## Production
SVG masters are portable vector outlines; Fonts and Editable retain typography editing. PNGs are transparent 8-bit RGBA with embedded sRGB profiles. PDFs contain vector artwork. Digital sRGB colors are authoritative; ask the printer for its output profile and a proof before specific CMYK production. Never stretch, change letter case, add shadows, recolor the symbol to chart blues, or reintroduce the removed y fragment.
'''
# Calculate the button contrast rather than relying on a rounded estimate.
def lum(c):
    v=[int(c[i:i+2],16)/255 for i in (1,3,5)];v=[x/12.92 if x<=.04045 else ((x+.055)/1.055)**2.4 for x in v]
    return sum(a*b for a,b in zip(v,[.2126,.7152,.0722]))
button_contrast=1.05/(lum(BLUE)+.05)
guidelines=guidelines.replace('approximately 5.77:1',f'{button_contrast:.2f}:1')
(ROOT/'Brand-Guidelines.md').write_text(guidelines)

# Use the existing path renderer without executing the previous package builder.
old=ast.parse((BASE/'Source'/'build_package.py').read_text())
for node in old.body:
    if isinstance(node,ast.FunctionDef) and node.name in ['pdf_path','bbox','draw_logo']:
        exec(compile(ast.Module(body=[node],type_ignores=[]),'<vector renderer>','exec'))
ET=E
def page_base(c,label,page,bg=WHITE):
    c.setFillColor(HexColor(bg));c.rect(0,0,1000,700,fill=1,stroke=0)
    c.setFillColor(HexColor(NAVY if bg==WHITE else WHITE));c.setFont('Helvetica',12);c.drawString(48,657,'SYNTROPY / EXACT BLUE IDENTITY');c.drawRightString(952,28,f'{label} / {page}')
def heading(c,s,y=604):c.setFont('Helvetica-Bold',28);c.setFillColor(HexColor(NAVY));c.drawString(48,y,s)
def line(c,s,y,size=15,color=NAVY):c.setFont('Helvetica',size);c.setFillColor(HexColor(color));c.drawString(48,y,s)
c=canvas.Canvas(str(ROOT/'PDF'/'Syntropy-Brand-Guidelines.pdf'),pagesize=(1000,700),pageCompression=1)
page_base(c,'Identity',1);heading(c,'A clear connection. Exact primary blue.')
draw_logo(c,ROOT/'SVG'/'Syntropy-Logo-colour.svg',70,225,860)
line(c,'Primary #0069A8. Navy #082F49. The latest refined artwork, preserved exactly.',140)
line(c,'Color study adopted as a separate complete brand kit / 9 October 2026',104,13,'#475569');c.showPage()
page_base(c,'Palette',2);heading(c,'One authoritative blue. A cohesive navy.')
for i,(color,label,ok) in enumerate([(BLUE,'Primary blue / #0069A8','oklch(0.5 0.134 242.749)'),(NAVY,'Deep navy / #082F49','oklch(0.293 0.066 243.157)'),(WHITE,'White / #FFFFFF','Light backgrounds'),(DARK,'Dark canvas / #070A0F','Dark backgrounds')]):
    x=48+(i%2)*476;y=370-(i//2)*196
    c.setFillColor(HexColor(color));c.setStrokeColor(HexColor('#cbd5e1'));c.rect(x,y,428,118,fill=1,stroke=1)
    c.setFillColor(HexColor(NAVY));c.setFont('Helvetica-Bold',16);c.drawString(x,y-27,label);c.setFont('Helvetica',13);c.drawString(x,y-50,ok)
line(c,'Blue body and accent #0069A8 / Dark folded tail and lettering #082F49.',66,14)
line(c,f'Contrast: navy on white 13.88:1 / white on blue {button_contrast:.2f}:1.',40,13);c.showPage()
page_base(c,'Variants',3);heading(c,'Use the variant that fits the background.')
for i,(variant,label,bg) in enumerate([('colour','Primary on white',WHITE),('dark','Primary on dark',DARK),('mono','Navy monochrome',WHITE),('white','White on navy',NAVY)]):
    x=48+(i%2)*476;y=332-(i//2)*240
    c.setFillColor(HexColor(bg));c.rect(x,y,428,190,fill=1,stroke=0)
    draw_logo(c,ROOT/'SVG'/f'Syntropy-Logo-{variant}.svg',x+24,y+40,380)
    c.setFillColor(HexColor(NAVY if bg==WHITE else WHITE));c.setFont('Helvetica',12);c.drawString(x+18,y+15,label)
c.showPage()
page_base(c,'Spacing and type',4);heading(c,'Keep the shape, spacing and typography.')
draw_logo(c,ROOT/'SVG'/'Syntropy-Logo-colour.svg',140,330,720)
for y,s in [(280,'Clear space: at least one Wi-Fi arc thickness on every side.'),(242,'Full logo minimum: 280 px digital / 60 mm print.'),(204,'Below that width, use the icon. Icon minimum: 32 px; prefer monochrome.'),(166,'Keep logo ratio 1390:465 and icon ratio 420:465. Never stretch or rotate.'),(128,'Use production outlines for delivery; custom OTF / WOFF2 for editable typography.'),(90,'Preserve final-y alternate and descriptor positions. Use system sans serif for other copy.')]:line(c,s,y,15)
c.showPage()
page_base(c,'Applications and handoff',5);heading(c,'A consistent identity in every application.')
for y,s in [(545,'Portal: primary blue action with white text; navy headings on white.'),(502,'Vouchers: clear code, plan and validity. Use navy monochrome for single-color print.'),(459,'Signage: primary on white or white on navy, with generous clear space.'),(416,'Profiles: use the standalone icon, centered on a plain brand background.'),(373,'Motion: one 3.2-second reveal; complete identity at 1.4 seconds, then hold.'),(330,'Respect reduced motion. Use a static fallback and visible playback controls.'),(266,'Files: outlined SVG, transparent PNG, editable SVG / HTML, OTF / WOFF2, and PDF.'),(223,'SVG is the portable vector master. PNG is full RGBA with an embedded sRGB profile.'),(180,'Digital sRGB is authoritative. Obtain a printer profile and proof for CMYK output.'),(137,'Avoid gradients, lighter chart blues, shadows, changed letter case and font substitution.'),(94,'Former packages are preserved. This kit is delivered under its own directory and ZIP.')]:line(c,s,y,15)
c.showPage();c.save()
c=canvas.Canvas(str(ROOT/'PDF'/'Syntropy-Vector-Handoff.pdf'),pagesize=(1000,440),pageCompression=1)
for variant,bg in [('colour',WHITE),('dark',DARK),('mono',WHITE),('white',NAVY)]:
    c.setFillColor(HexColor(bg));c.rect(0,0,1000,440,fill=1,stroke=0)
    draw_logo(c,ROOT/'SVG'/f'Syntropy-Logo-{variant}.svg',35,65,930)
    c.setFillColor(HexColor(NAVY if bg==WHITE else WHITE));c.setFont('Helvetica',13);c.drawString(35,405,'SYNTROPY / '+variant.upper()+' / VECTOR HANDOFF / sRGB')
    c.drawString(35,30,'Exact primary blue #0069A8 / Navy #082F49 / Refined geometry preserved');c.showPage()
c.save()
pdfchecks={}
for p in (ROOT/'PDF').glob('*.pdf'):
    reader=PdfReader(p)
    for page in reader.pages:
        objects=page.get('/Resources',{}).get('/XObject',{})
        if hasattr(objects,'get_object'):objects=objects.get_object()
        assert all(o.get_object().get('/Subtype')!='/Image' for o in objects.values())
    pdfchecks[p.name]={'pages':len(reader.pages),'vectorArtwork':True}
(ROOT/'Validation'/'geometry.json').write_text(json.dumps(metrics,indent=2))
(ROOT/'Validation'/'pdf.json').write_text(json.dumps(pdfchecks,indent=2))

# Copy and adapt only reproducible motion source, not the former encoded videos.
for name in ['build_motion.py','build_preview.cjs','export_motion.cjs','verify_media.py','timing.json']:
    text=(MOTION_SOURCE/name).read_text()
    if name=='build_preview.cjs':
        text=text.replace('#00332e',NAVY).replace('#07554f',BLUE).replace('#f5faf8','#f1f5f9').replace('Forest on white','Navy on white').replace('White on forest','White on navy').replace('forest background','navy background').replace('green accent','blue accent')
        text=text.replace('<option value="mono">Navy on white</option>','<option value="dark">Blue on dark</option><option value="mono">Navy on white</option>')
        text=text.replace("stage.classList.toggle('dark',variant.value==='white');","stage.classList.toggle('dark',variant.value==='white'||variant.value==='dark');stage.style.background=variant.value==='dark'?'#070a0f':variant.value==='white'?'#082f49':'#ffffff';")
    if name=='export_motion.cjs':text=text.replace('#00332E',NAVY).replace("['colour','mono','white']","['colour','dark','mono','white']")
    if name=='build_motion.py':text=text.replace("['colour','mono','white']","['colour','dark','mono','white']")
    (ROOT/'Animation'/'Source'/name).write_text(text)

# Application specimens carry no fabricated contact or service details.
logo=inline(ROOT/'SVG'/'Syntropy-Logo-colour.svg',56,38,488,164,'voucher-')
voucher=f'<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 1200 600"><rect width="1200" height="600" fill="white"/><rect x="0" y="0" width="1200" height="12" fill="{BLUE}"/>{logo}<text x="56" y="280" font-family="Arial" font-size="20" fill="{NAVY}">WIFI ACCESS VOUCHER / SAMPLE</text><rect x="56" y="316" width="1088" height="112" rx="8" fill="#f0f9ff"/><text x="88" y="388" font-family="Arial" font-weight="bold" font-size="54" letter-spacing="10" fill="{NAVY}">SYN-DEMO</text><text x="56" y="490" font-family="Arial" font-size="22" fill="{NAVY}">Plan: sample plan</text><text x="620" y="490" font-family="Arial" font-size="22" fill="{NAVY}">Validity: sample duration</text><text x="56" y="552" font-family="Arial" font-size="18" fill="#475569">Demonstration artwork. Replace sample values before use.</text></svg>'
(ROOT/'Applications'/'Syntropy-Voucher-Sample.svg').write_text(voucher)
for variant,bg,label in [('colour',WHITE,'Light'),('white',NAVY,'Navy')]:
    svg=f'<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 1080 1080"><rect width="1080" height="1080" fill="{bg}"/>'+inline(ROOT/'SVG'/f'Syntropy-Icon-{variant}.svg',280,255,520,576,'avatar-')+'</svg>'
    (ROOT/'Applications'/f'Syntropy-Avatar-{label}.svg').write_text(svg)
sign=f'<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 1920 640"><rect width="1920" height="640" fill="{NAVY}"/>'+inline(ROOT/'SVG'/'Syntropy-Logo-white.svg',260,92,1400,468,'sign-')+'</svg>'
(ROOT/'Applications'/'Syntropy-Signage-Navy.svg').write_text(sign)
(ROOT/'README.md').write_text('''# Syntropy - complete exact-blue brand kit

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
Run Source/build.py with Python/reportlab/pypdf, then Source/export.cjs with Node/sharp/playwright. Motion: run Animation/Source/build_motion.py (fontTools), Animation/Source/build_preview.cjs, then Animation/Source/export_motion.cjs with SYNTROPY_FFMPEG set to a full FFmpeg executable. Run Animation/Source/verify_media.py. Dependencies are not included.
''')
# Outline supporting sheet/application text for portable production assets.
from fontTools.ttLib import TTFont
from fontTools.pens.svgPathPen import SVGPathPen
from fontTools.pens.transformPen import TransformPen
import os
support=Path(os.environ.get('SYNTROPY_SUPPORT_FONT_DIR',str(Path.home()/'.cache/codex-runtimes/codex-primary-runtime/dependencies/native/libreoffice-headless/libreoffice/LibreOfficeDev.app/Contents/Resources/fonts/truetype')))
fonts={w:TTFont(support/n) for w,n in [('regular','DejaVuSans.ttf'),('bold','DejaVuSans-Bold.ttf')]}
for file in [ROOT/'SVG'/'Syntropy-Brand-Sheet.svg',*(ROOT/'Applications').glob('*.svg')]:
    tree=E.parse(file)
    for parent in tree.getroot().iter():
        for child in list(parent):
            if child.tag!=tag('text'):continue
            f=fonts['bold' if child.get('font-weight')=='bold' else 'regular'];gs=f.getGlyphSet();cmap=f.getBestCmap()
            scale=float(child.get('font-size'))/f['head'].unitsPerEm;x=float(child.get('x'));y=float(child.get('y'));commands=[]
            spacing=float(child.get('letter-spacing','0'))
            for char in child.text or '':
                name=cmap[ord(char)];pen=SVGPathPen(gs);gs[name].draw(TransformPen(pen,(scale,0,0,-scale,x,y)));commands.append(pen.getCommands());x+=f['hmtx'][name][0]*scale+spacing
            node=E.Element(tag('path'),{'d':' '.join(commands),'fill':child.get('fill',NAVY),'fill-rule':'nonzero','aria-label':child.text or ''})
            parent.insert(list(parent).index(child),node);parent.remove(child)
    tree.write(file,encoding='unicode',xml_declaration=True)

# Package the immutable inputs needed to rebuild without the former kit.
if BASE!=ROOT/'Source'/'Reference':
    for folder in ['SVG','Editable','Fonts','Source','Animation']:(ROOT/'Source'/'Reference'/folder).mkdir(exist_ok=True)
    for kind in ['Logo','Icon']:
        for variant in ['colour','mono','white']:
            name=f'Syntropy-{kind}-{variant}.svg';shutil.copy2(BASE/'SVG'/name,ROOT/'Source'/'Reference'/'SVG'/name)
    for p in (BASE/'Editable').glob('*.svg'):shutil.copy2(p,ROOT/'Source'/'Reference'/'Editable'/p.name)
    for p in (BASE/'Fonts').iterdir():
        if p.is_file():shutil.copy2(p,ROOT/'Source'/'Reference'/'Fonts'/p.name)
    shutil.copy2(BASE/'FONT-NOTES.md',ROOT/'Source'/'Reference'/'FONT-NOTES.md')
    renderer='\n\n'.join(ast.unparse(n) for n in old.body if isinstance(n,ast.FunctionDef) and n.name in ['pdf_path','bbox','draw_logo'])
    (ROOT/'Source'/'Reference'/'Source'/'build_package.py').write_text(renderer)
    for name in ['build_motion.py','build_preview.cjs','export_motion.cjs','verify_media.py','timing.json']:
        shutil.copy2(MOTION_SOURCE/name,ROOT/'Source'/'Reference'/'Animation'/name)
print('Static/Editable masters, PDF guidelines, vector handoff and applications built.')
