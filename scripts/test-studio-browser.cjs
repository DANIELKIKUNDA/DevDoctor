const {chromium}=require(process.env.DEVDOCTOR_PLAYWRIGHT_MODULE || 'playwright-core');
const {spawn}=require('child_process');
const fs=require('fs/promises');const os=require('os');const path=require('path');const crypto=require('crypto');const assert=require('assert/strict');
(async()=>{
 if(!process.argv[2])throw Error('Usage: node scripts/test-studio-browser.cjs BINARY [SCREENSHOT]');
 const root=await fs.mkdtemp(path.join(os.tmpdir(),'devdoctor-studio-test-'));
 for(const [name,src] of Object.entries({'src/domain/student.py':'class Student: pass\n','src/application/enroll.py':'def enroll(): pass\n','src/infra/read_model.py':'query = "SELECT id FROM students"\n','src/interfaces/ui.ts':'export const ui=1;\n'})){
  const f=path.join(root,name);await fs.mkdir(path.dirname(f),{recursive:true});await fs.writeFile(f,src);
 }
 const child=spawn(path.resolve(process.argv[2]),['--project',root,'studio'],{stdio:['ignore','pipe','pipe']});
 let browser;
 try{
  const url=await new Promise((resolve,reject)=>{let s='';const timer=setTimeout(()=>reject(Error('server timed out')),5000);child.stdout.on('data',b=>{s+=b;const m=s.match(/http:\/\/127\.0\.0\.1:\d+\/[a-f0-9]+\//);if(m){clearTimeout(timer);resolve(m[0]);}});child.on('error',reject);child.on('exit',c=>reject(Error('server exit '+c)));});
  browser=await chromium.launch({headless:true});
  const page=await browser.newPage({viewport:{width:1280,height:900},acceptDownloads:true});
  const errors=[];page.on('pageerror',e=>errors.push(e.message));
  await page.goto(url);await page.locator('#sources').waitFor();await page.waitForFunction(()=>document.getElementById('sources').textContent==='4');
  assert.equal(await page.locator('#selected').textContent(),'4');
  await page.locator('#preview').click();await page.locator('#result').waitFor({state:'visible'});
  assert.equal(await page.locator('#classified').textContent(),'4');
  assert.equal(await page.locator('#unclassified').textContent(),'0');
  assert.match(await page.locator('#yaml').textContent(),/deny_python_sql: true/);
  const [dl]=await Promise.all([page.waitForEvent('download'),page.locator('#download').click()]);
  const downloaded=await fs.readFile(await dl.path());
  assert.equal(crypto.createHash('sha256').update(downloaded).digest('hex'),await page.locator('#digest').textContent());
  await page.locator('input[value=cqrs]').check();
  await page.locator('#preview').click();await page.waitForFunction(()=>document.getElementById('feedback').className==='error');
  await page.getByLabel('src/infra/read_model.py',{exact:true}).check();
  await page.locator('#preview').click();await page.locator('#result').waitFor({state:'visible'});
  assert.match(await page.locator('#yaml').textContent(),/read_only_python_paths: \["src\/infra\/read_model.py"\]/);
  if(process.argv[3])await page.screenshot({path:process.argv[3],fullPage:true});
  await page.locator('#clear').click();assert.equal(await page.locator('#download').isDisabled(),true);
  assert.deepEqual(errors,[]);
  console.log('BROWSER PASS: detection, 4 mapped, preview, exact checksum download, CQRS refusal/selection, stale download invalidation; no JS errors.');
 }finally{if(browser)await browser.close();child.kill('SIGINT');await fs.rm(root,{recursive:true,force:true});}
})().catch(e=>{console.error(e);process.exitCode=1});
