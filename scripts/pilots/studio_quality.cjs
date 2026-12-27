'use strict';
// Real UI proposal on disposable, pinned copy of a public or authorized repo.
// Never runs the proposed checks; no project writes.
const {chromium}=require(process.env.DEVDOCTOR_PLAYWRIGHT_MODULE||'playwright-core');
const {spawn,execFileSync}=require('node:child_process');
const fs=require('node:fs/promises'),path=require('node:path'),crypto=require('node:crypto'),assert=require('node:assert/strict');
const fixtures={
 edusync:{base:'cf47fa76636367d8d513d4fb29b21650b51e7ef5',ids:['backend-pytest','frontend-test','frontend-typescript']},
 scpt:{base:'e1a849dae23ff2b389db03e720dc48757d0d509c',ids:['lint','test','typecheck']}
};
(async()=>{
 const [name,dir,bin,out,shot]=process.argv.slice(2);
 if(!fixtures[name]||!dir||!bin||!out)throw Error('Usage: node scripts/pilots/studio_quality.cjs edusync|scpt PROJECT BINARY METRICS [SCREENSHOT]');
 const root=path.resolve(dir),binary=path.resolve(bin),metrics=path.resolve(out),snapshot=fixtures[name];
 const git=(...args)=>execFileSync('git',args,{cwd:root,encoding:'utf8'}).trim();
 if(git('rev-parse','HEAD')!==snapshot.base||git('status','--porcelain'))throw Error('Use the exact clean disposable checkout.');
 const outside=p=>{const rel=path.relative(root,path.resolve(p));return rel==='..'||rel.startsWith('..'+path.sep)||path.isAbsolute(rel);};
 assert(outside(binary)&&outside(metrics)&&(!shot||outside(shot)));
 const start=performance.now();
 const child=spawn(binary,['--project',root,'studio'],{stdio:['ignore','pipe','pipe']});
 let browser;
 try{
  const url=await new Promise((resolve,reject)=>{let s='';const timer=setTimeout(()=>reject(Error('server timed out')),10000);child.stdout.on('data',b=>{s+=b;const m=s.match(/http:\/\/127\.0\.0\.1:\d+\/[a-f0-9]+\//);if(m){clearTimeout(timer);resolve(m[0]);}});child.on('error',reject);child.on('exit',c=>reject(Error('server exit '+c)));});
  const startupMs=Math.round(performance.now()-start);
  browser=await chromium.launch({headless:true});
  const page=await browser.newPage({viewport:{width:1280,height:900},acceptDownloads:true});
  const errors=[];page.on('pageerror',e=>errors.push(e.message));
  await page.goto(url);await page.waitForFunction(()=>document.getElementById('sources').textContent!=='—');
  await page.locator('#tab-quality').click();
  const checks=await page.locator('#quality-checks input').evaluateAll(els=>els.map(x=>x.value).sort());
  assert.deepEqual(checks,snapshot.ids);
  for(const id of checks)await page.getByLabel(id,{exact:true}).check();
  const tick=performance.now();
  await page.locator('#quality-preview').click();await page.locator('#quality-result').waitFor({state:'visible'});
  const previewMs=Math.round(performance.now()-tick);
  const [dl]=await Promise.all([page.waitForEvent('download'),page.locator('#quality-download').click()]);
  const data=await fs.readFile(await dl.path());
  const digest=crypto.createHash('sha256').update(data).digest('hex');
  assert.equal(digest,await page.locator('#quality-digest').textContent());
  assert.match(data.toString(),/max_parallel: 1/);
  assert.deepEqual(errors,[]);
  if(shot)await page.screenshot({path:path.resolve(shot),fullPage:true});
  const tech=await page.locator('#technologies .tech').allTextContents();
  assert.equal(git('status','--porcelain'),'');
  const result={pilot:name,base:snapshot.base,technologies:tech,checks,selected_checks:checks.length,parallel:1,configuration_sha256:digest,configuration_bytes:data.length,startup_ms:startupMs,preview_ms:previewMs,project_code_executed:false,checks_executed:false,project_clean:true};
  await fs.writeFile(metrics,JSON.stringify(result,null,2)+'\n',{flag:'wx'});
  console.log(JSON.stringify(result));
 }finally{if(browser)await browser.close();child.kill('SIGINT');}
})().catch(e=>{console.error(e);process.exitCode=1});
