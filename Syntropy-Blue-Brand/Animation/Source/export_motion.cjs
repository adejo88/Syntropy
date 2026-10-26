const fs=require('node:fs/promises'),path=require('node:path'),{spawn}=require('node:child_process'),{once}=require('node:events');
const {chromium}=require('playwright'),sharp=require('sharp');
const root=path.resolve(__dirname,'..'),ffmpeg=process.env.SYNTROPY_FFMPEG;
if(!ffmpeg)throw Error('Set SYNTROPY_FFMPEG to ffmpeg executable');
sharp.concurrency(2);
function encoder(file,args){
 const p=spawn(ffmpeg,['-hide_banner','-loglevel','error','-y','-f','image2pipe','-vcodec','png','-framerate','60','-i','pipe:0','-an',...args,file]);
 let stderr='';p.stderr.on('data',d=>stderr+=d);
 const completion=new Promise((resolve,reject)=>{p.on('error',reject);p.on('close',code=>code===0?resolve():reject(Error(stderr)))});
 return {async push(buf){if(!p.stdin.write(buf))await once(p.stdin,'drain')},async finish(){p.stdin.end();await completion}};
}
async function compare(a,b){const A=await sharp(a).raw().toBuffer(),B=await sharp(b).raw().toBuffer();let max=0,sum=0,diff=0;for(let i=0;i<A.length;i++){const d=Math.abs(A[i]-B[i]);max=Math.max(max,d);sum+=d;if(d)diff++}return {max_channel_difference:max,mean_channel_difference:sum/A.length,differing_channels:diff,total_channels:A.length}}
(async()=>{
 const browser=await chromium.launch({headless:true,channel:'chrome'}),page=await browser.newPage({viewport:{width:1920,height:1080},deviceScaleFactor:1});
 const errors=[];page.on('pageerror',e=>errors.push(e.message));
 await page.goto('file://'+path.join(__dirname,'render.html'));
 const report={fps:60,duration_seconds:3.2,dimensions:[3840,2160],final_frame_checks:{}};
 for(const kind of ['logo','icon'])for(const variant of ['colour','dark','mono','white']){
  const key=kind+'-'+variant;await page.evaluate(k=>{select(k);seek(3200)},key);
  const animated=await page.screenshot({omitBackground:true});
  const file='Syntropy-'+(kind==='logo'?'Logo':'Icon')+'-'+variant+'.svg';
  const master=await fs.readFile(path.join(__dirname,'Masters',file),'utf8');
  await page.evaluate(s=>{document.body.innerHTML=s;if(s.includes('420 465'))document.querySelector('svg').classList.add('icon')},master);
  const reference=await page.screenshot({omitBackground:true});
  report.final_frame_checks[key]=await compare(animated,reference);
  if(report.final_frame_checks[key].max_channel_difference!==0)throw Error('Final artwork differs: '+key+' '+JSON.stringify(report.final_frame_checks[key]));
 }
 await page.goto('file://'+path.join(root,'Syntropy-Animation.html'));
 await page.evaluate(()=>motion.seek(700));
 await page.screenshot({path:path.join(root,'Validation','preview-desktop.png')});
 await page.setViewportSize({width:375,height:812});await page.evaluate(()=>motion.seek(3200));
 await page.screenshot({path:path.join(root,'Validation','preview-mobile.png')});
 report.mobile_no_overflow=await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth);
 await page.emulateMedia({reducedMotion:'reduce'});await page.reload();
 report.reduced_motion=await page.evaluate(()=>({state:motion.state,opacities:[...document.querySelectorAll('.motion')].map(n=>getComputedStyle(n).opacity),replayDisabled:document.getElementById('replay').disabled}));
 if(report.reduced_motion.state.playing||report.reduced_motion.opacities.some(x=>x!=='1'))throw Error('Reduced motion failed');
 await page.emulateMedia({reducedMotion:'no-preference'});await page.reload();await page.evaluate(()=>motion.seek(600));
 await page.locator('#pause').click();await page.waitForTimeout(80);await page.locator('#pause').click();
 report.pause_verified=!(await page.evaluate(()=>motion.state.playing));
 await page.locator('#variant').selectOption('white');await page.evaluate(()=>motion.seek(3200));
 report.white_variant=await page.locator('#stage').evaluate(n=>n.classList.contains('dark'));
 await page.setViewportSize({width:3840,height:2160});
 await page.goto('file://'+path.join(__dirname,'render.html'));
 const h264=['-c:v','libx264','-preset','slow','-crf','16','-pix_fmt','yuv420p','-color_primaries','bt709','-color_trc','bt709','-colorspace','bt709','-movflags','+faststart','-threads','2'];
 const alpha=['-c:v','libvpx-vp9','-lossless','1','-pix_fmt','yuva420p','-auto-alt-ref','0','-metadata:s:v:0','alpha_mode=1','-row-mt','1','-threads','2'];
 for(const variant of ['colour','white']){
  await page.evaluate(k=>select(k),'logo-'+variant);
  const mp4=encoder(path.join(root,'Video',`Syntropy-Reveal-${variant}-4K.mp4`),h264);
  const webm=variant==='colour'?encoder(path.join(root,'Video','Syntropy-Reveal-transparent-4K.webm'),alpha):null;
  for(let i=0;i<192;i++){
   await page.evaluate(t=>seek(t),i*1000/60);
   const png=await page.screenshot({omitBackground:true});
   const flat=await sharp(png).flatten({background:variant==='white'?'#082f49':'#FFFFFF'}).png().toBuffer();
   await mp4.push(flat);if(webm)await webm.push(png);
   if(i%48===0)console.log(variant+' '+i+'/192 frames');
  }
  await mp4.finish();if(webm)await webm.finish();
  await page.evaluate(()=>seek(3200));const poster=await page.screenshot({omitBackground:true});
  await sharp(poster).flatten({background:variant==='white'?'#082f49':'#FFFFFF'}).withIccProfile('srgb').png().toFile(path.join(root,'Poster',`Syntropy-${variant}-4K.png`));
 }
 // Export stage samples on white to assess pacing and final hold.
 await page.setViewportSize({width:960,height:540});await page.evaluate(()=>select('logo-colour'));
 const samples=[];
 for(const t of [0,250,500,750,1000,1400,3200]){
  await page.evaluate(t=>seek(t),t);const b=await page.screenshot({omitBackground:true});const img=await sharp(b).flatten({background:'#FFFFFF'}).resize(480,270).png().toBuffer();samples.push({input:img,left:(samples.length%2)*480,top:Math.floor(samples.length/2)*270});
 }
 await sharp({create:{width:960,height:1080,channels:3,background:'#FFFFFF'}}).composite(samples).png().toFile(path.join(root,'Validation','sequence.png'));
 report.browser_errors=errors;if(errors.length||!report.mobile_no_overflow||!report.pause_verified)throw Error('Preview QA failed');
 await fs.writeFile(path.join(root,'Validation','motion-checks.json'),JSON.stringify(report,null,2));
 await browser.close();
 await new Promise((resolve,reject)=>{const p=spawn(ffmpeg,['-hide_banner','-loglevel','error','-y','-i',path.join(root,'Video','Syntropy-Reveal-colour-4K.mp4'),'-vf','fps=30,scale=960:540:flags=lanczos','-c:v','libwebp_anim','-lossless','1','-loop','1','-an',path.join(root,'Syntropy-Preview.webp')]);p.on('error',reject);p.on('close',c=>c===0?resolve():reject(Error('WebP export failed')))});
 await new Promise((resolve,reject)=>{const p=spawn(ffmpeg,['-hide_banner','-loglevel','error','-y','-c:v','libvpx-vp9','-i',path.join(root,'Video','Syntropy-Reveal-transparent-4K.webm'),'-ss','2','-frames:v','1',path.join(root,'Validation','transparent-decoded.png')]);p.on('error',reject);p.on('close',c=>c===0?resolve():reject(Error('Alpha sample export failed')))});
 console.log('Motion exports and browser checks complete.');
})().catch(e=>{console.error(e);process.exit(1)});
