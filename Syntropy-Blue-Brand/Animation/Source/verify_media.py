"""Verify encoded dimensions/duration, WebM alpha and the preview."""
import json,os,re,subprocess
from pathlib import Path
from PIL import Image
ROOT=Path(__file__).resolve().parents[1];exe=os.environ['SYNTROPY_FFMPEG'];report={}
for file in sorted((ROOT/'Video').iterdir()):
 args=[exe,'-hide_banner']
 if file.suffix=='.webm':args+=['-c:v','libvpx-vp9']
 args+=['-i',str(file),'-map','0:v:0','-f','null','-']
 p=subprocess.run(args,capture_output=True,text=True);log=p.stderr
 assert p.returncode==0,log
 assert '3840x2160' in log and '60 fps' in log and '00:00:03.20' in log,log
 assert re.search(r'frame=\s*192\b',log),log
 report[file.name]={'width':3840,'height':2160,'fps':60,'frames':192,'duration_seconds':3.2,'decode_ok':True,'alpha_declared':'alpha_mode' in log.lower()}
image=Image.open(ROOT/'Validation'/'transparent-decoded.png')
assert image.mode=='RGBA'
a=image.getchannel('A');assert a.getextrema()==(0,255)
report['transparent_alpha']={'mode':image.mode,'alpha_extrema':list(a.getextrema()),'corner_alpha':a.getpixel((0,0))}
preview=Image.open(ROOT/'Syntropy-Preview.webp');durations=[]
for i in range(preview.n_frames):preview.seek(i);preview.load();durations.append(preview.info.get('duration',0))
assert preview.size==(960,540) and abs(sum(durations)-3200)<=1
report['preview_webp']={'size':list(preview.size),'frames':preview.n_frames,'duration_ms':sum(durations),'loop':preview.info.get('loop')}
(ROOT/'Validation'/'media-checks.json').write_text(json.dumps(report,indent=2)+'\n')
print(json.dumps(report,indent=2))
