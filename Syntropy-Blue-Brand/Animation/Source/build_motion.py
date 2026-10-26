"""Build motion assets from the approved outlined masters; no tracing or scaling."""
import copy, json, re, xml.etree.ElementTree as E
from pathlib import Path
from fontTools.svgLib.path import parse_path
from fontTools.pens.boundsPen import BoundsPen
ROOT=Path(__file__).resolve().parents[1]
MASTER=ROOT/'Source'/'Masters'
NS='http://www.w3.org/2000/svg'
E.register_namespace('',NS)
def el(tag, attrs=None): return E.Element('{'+NS+'}'+tag,attrs or {})
phases={'ribbon':(0,550),'inner':(230,650),'outer':(390,810),'wordmark':(610,1120),'accent':(790,1210),'descriptor':(960,1400)}
assets={}
for kind in ['Logo','Icon']:
 for variant in ['colour','dark','mono','white']:
  original=E.parse(MASTER/f'Syntropy-{kind}-{variant}.svg').getroot()
  root=copy.deepcopy(original)
  root.set('role','img');root.set('aria-labelledby','motion-title motion-description')
  root.attrib.pop('aria-label',None)
  title=el('title',{'id':'motion-title'});title.text='Syntropy WiFi & Hotspot'
  desc=el('desc',{'id':'motion-description'});desc.text='Ribbon and Wi-Fi arcs reveal once, followed by the wordmark. Final artwork retains the approved proportions.'
  root.insert(0,title);root.insert(1,desc)
  defs=root.find('{*}defs')
  paths=root.findall('{*}path');icon=paths[0]
  pieces=re.findall(r'M[^M]+',icon.attrib['d'])
  assert len(pieces)==4
  # Preserve the original shared object-bounding-box gradient exactly when
  # contours are separated for timing. Original defaults are (0,0) -> (1,0).
  grad=defs.find("{*}linearGradient[@id='green']")
  if grad is not None:
   grad=copy.deepcopy(grad);grad.set('id','motionGreen');defs.append(grad)
   icon.set('fill','url(#motionGreen)')
   pen=BoundsPen(None);parse_path(icon.attrib['d'],pen)
   x0,y0,x1,y1=pen.bounds
   grad.attrib.update({'gradientUnits':'userSpaceOnUse','x1':repr(x0),'y1':repr(y0),'x2':repr(x1),'y2':repr(y0)})
  insert=list(root).index(icon);root.remove(icon)
  for i,name in [(0,'outer'),(1,'inner')]:
   node=copy.deepcopy(icon);node.set('d',pieces[i]);node.set('class','motion '+name);root.insert(insert,node);insert+=1
  group=el('g',{'class':'motion ribbon'})
  node=copy.deepcopy(icon);node.set('d',''.join(pieces[2:]));group.append(node)
  fold=root.find('{*}g')
  if fold is not None: root.remove(fold);group.append(fold)
  root.insert(insert,group)
  if kind=='Logo':
   word=paths[1];letters=re.findall(r'M[^M]+',word.attrib['d']);assert len(letters)==27
   pos=list(root).index(word);root.remove(word)
   for d,name in [(''.join(letters[:10]),'wordmark'),(''.join(letters[10:]),'descriptor')]:
    n=copy.deepcopy(word);n.set('d',d);n.set('class','motion '+name);root.insert(pos,n);pos+=1
   paths[2].set('class','motion accent')
  # At the settled frame, hand off to an untouched copy of the master.
  # This avoids compositing/edge differences introduced by animated layers.
  reveal=el('g',{'class':'reveal'})
  for n in list(root):
   if n.tag.split('}')[-1] not in ['defs','title','desc']:root.remove(n);reveal.append(n)
  root.append(reveal)
  settled=el('g',{'class':'settled'})
  for n in original:
   if n.tag.split('}')[-1] not in ['defs','title','desc','style']:settled.append(copy.deepcopy(n))
  root.append(settled)
  css=['.reveal{animation:reveal-handoff 3200ms steps(1,end) both}.settled{animation:settled-handoff 3200ms steps(1,end) both}@keyframes reveal-handoff{0%{visibility:visible}43.75%,100%{visibility:hidden}}@keyframes settled-handoff{0%{visibility:hidden}43.75%,100%{visibility:visible}}', '.motion{opacity:1;animation-duration:3200ms;animation-timing-function:cubic-bezier(.22,1,.36,1);animation-iteration-count:1;animation-fill-mode:both}']
  for name,(a,b) in phases.items():
   css.append(f'.{name}{{animation-name:syntropy-{name}}}@keyframes syntropy-{name}{{0%,{a/32:.6f}%{{opacity:0}}{b/32:.6f}%,100%{{opacity:1}}}}')
  css.append('@media(prefers-reduced-motion:reduce){.motion,.settled{animation:none!important;opacity:1!important}.reveal{animation:none!important;visibility:hidden!important}}')
  style=el('style');style.text='\n'.join(css);root.insert(2,style)
  # Namespace internal resources for multiple inline instances on the same page.
  prefix=f'syntropy-{kind.lower()}-{variant}-'
  for n in root.iter():
   if 'id' in n.attrib:n.set('id',prefix+n.attrib['id'])
   for k,v in list(n.attrib.items()):
    if 'url(#' in v:n.set(k,re.sub(r'url\(#([^)]*)\)',lambda m:'url(#'+prefix+m[1]+')',v))
  root.set('aria-labelledby',prefix+'motion-title '+prefix+'motion-description')
  svg=E.tostring(root,encoding='unicode')
  name=f'Syntropy-{kind}-{variant}-animated.svg'
  (ROOT/'SVG'/name).write_text(svg)
  assets[f'{kind.lower()}-{variant}']=svg
(ROOT/'Source'/'assets.json').write_text(json.dumps(assets))
(ROOT/'Source'/'timing.json').write_text(json.dumps({'duration_ms':3200,'resolved_at_ms':1400,'phases':phases,'easing':[.22,1,.36,1]},indent=2))
