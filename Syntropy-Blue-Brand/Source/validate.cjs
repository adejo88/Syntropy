const fs=require('node:fs'),path=require('node:path'),sharp=require('sharp'),crypto=require('node:crypto'),{chromium}=require('playwright');
const root=path.resolve(__dirname,'..');
async function main(){
 const browser=await chromium.launch({channel:'chrome',headless:true}),page=await browser.newPage({viewport:{width:1200,height:675}}),report={finalFrameChecks:{}};
 await page.goto('file://'+path.join(root,'Animation','Source','render.html'));
 for(const kind of ['Logo','Icon'])for(const variant of ['colour','dark','mono','white']){
  const key=kind.toLowerCase()+'-'+variant;await page.evaluate(k=>{select(k);seek(3200)},key);const animated=await page.screenshot({omitBackground:true});
  const master=fs.readFileSync(path.join(root,'SVG',`Syntropy-${kind}-${variant}.svg`),'utf8');
  await page.evaluate(s=>{document.body.innerHTML=s;if(s.includes('420 465'))document.querySelector('svg').classList.add('icon')},master);const still=await page.screenshot({omitBackground:true});
  const a=await sharp(animated).raw().toBuffer(),b=await sharp(still).raw().toBuffer();if(!a.equals(b))throw Error('Settled frame mismatch '+key);
  report.finalFrameChecks[key]={pixelIdentical:true};
  await page.goto('file://'+path.join(root,'Animation','Source','render.html'));
 }
 await page.goto('file://'+path.join(root,'Animation','Syntropy-Animation.html'));await page.selectOption('#variant','dark');await page.evaluate(()=>motion.seek(3200));
 report.darkBackground=await page.locator('#stage').evaluate(n=>getComputedStyle(n).backgroundColor);if(report.darkBackground!=='rgb(7, 10, 15)')throw Error('Dark canvas mismatch');
 await page.emulateMedia({reducedMotion:'reduce'});await page.reload();report.reducedMotion=await page.evaluate(()=>!motion.state.playing&&document.getElementById('replay').disabled);if(!report.reducedMotion)throw Error('Reduced-motion check failed');
 await browser.close();
 const previous=JSON.parse(fs.readFileSync(path.join(root,'Validation','former-files.json')));for(const [name,hash] of Object.entries(previous)){
  const current=crypto.createHash('sha256').update(fs.readFileSync(path.join(root,'..',name))).digest('hex');if(current!==hash)throw Error('Former asset changed '+name);
 }
 report.preservedFormerFiles=Object.keys(previous).length;report.formerFilesUnchanged=true;
 fs.writeFileSync(path.join(root,'Validation','final-checks.json'),JSON.stringify(report,null,2));console.log(JSON.stringify(report,null,2));
}
main().catch(e=>{console.error(e);process.exitCode=1});
