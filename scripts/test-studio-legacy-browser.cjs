const assert=require('node:assert/strict');
const {chromium}=require(process.env.DEVDOCTOR_PLAYWRIGHT_MODULE||'playwright-core');
(async()=>{
 const [url,commit,digest]=process.argv.slice(2);
 const browser=await chromium.launch({headless:true,...(process.env.DEVDOCTOR_CHROMIUM_PATH?{executablePath:process.env.DEVDOCTOR_CHROMIUM_PATH}:{})});
 try{
  const page=await browser.newPage({viewport:{width:1280,height:900}});
  const errors=[];page.on('pageerror',e=>errors.push(e.message));
  await page.goto(url);
  await page.locator('#legacy-digest').waitFor();
  assert.equal(await page.locator('#legacy-digest').inputValue(),'');
  assert.equal(await page.locator('#legacy-open').isDisabled(),true);
  await page.locator('#legacy-digest').fill('0'.repeat(64));
  await page.locator('#legacy-confirm').check();
  await page.locator('#legacy-open').click();
  await page.waitForFunction(()=>document.getElementById('legacy-feedback').textContent.includes('ne correspondent pas'));
  await page.locator('#legacy-digest').fill(digest);
  assert.equal(await page.locator('#legacy-confirm').isChecked(),false);
  await page.locator('#legacy-confirm').check();
  await page.locator('#legacy-open').click();
  await page.waitForFunction(()=>document.getElementById('legacy-feedback').textContent.includes('annulée'));
  await page.locator('#legacy-open').click();
  await page.locator('#home-panel').waitFor({state:'visible'});
  await page.waitForFunction(()=>!document.getElementById('review-run').disabled);
  assert.equal(await page.locator('#review-base').textContent(),commit);
  const command=await page.locator('#agent-command-text').inputValue();
  assert.match(command,/edusync-approbation\.json/);
  assert.ok(command.includes(digest));
  assert.deepEqual(errors,[]);
  console.log('Legacy RC1 graphical reopen: rejected wrong digest and canceled owner confirmation, then opened original manifest without rebaselining.');
 }finally{await browser.close();}
})().catch(e=>{console.error(e);process.exitCode=1});
