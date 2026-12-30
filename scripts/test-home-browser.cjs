// A beginner's first minutes: new project, one mistake, one fix, removal.
const {chromium}=require(process.env.DEVDOCTOR_PLAYWRIGHT_MODULE||'playwright-core');
const assert=require('node:assert/strict'),fs=require('node:fs'),path=require('node:path');
(async()=>{
 const [url,root]=process.argv.slice(2);
 const browser=await chromium.launch({headless:true,...(process.env.DEVDOCTOR_CHROMIUM_PATH?{executablePath:process.env.DEVDOCTOR_CHROMIUM_PATH}:{})});
 try{
  const page=await browser.newPage({viewport:{width:1366,height:768}}),errors=[];
  page.setDefaultTimeout(60000);
  page.on('pageerror',e=>errors.push(e.message));page.on('dialog',d=>d.accept());
  const state=async want=>{await page.locator('#verdict.'+want).waitFor();};
  const started=Date.now();let clicks=0;const click=async s=>{clicks++;await page.locator(s).click();};
  await page.goto(url);
  await click('#new');
  await page.locator('#accept').waitFor();
  await page.locator('input[name=language][value=python]').check();clicks++;
  assert.equal(await page.locator('input[name=model][value=components]').isVisible(),false);
  await click('#accept');
  await state('green');
  const seconds=(Date.now()-started)/1000;
  assert.match(await page.locator('#verdict').innerText(),/Prêt/);
  for(const name of ['AGENTS.md','CLAUDE.md','.agents/skills/devdoctor/SKILL.md','.git/hooks/pre-commit','src/domain/.gitkeep'])assert.ok(fs.existsSync(path.join(root,name)),name);
  fs.writeFileSync(path.join(root,'src/infrastructure/db.py'),'rate = 60\n');
  fs.writeFileSync(path.join(root,'src/domain/fee.py'),'from infrastructure.db import rate\n');
  await click('#again');await state('red');
  assert.match(await page.locator('.issues').innerText(),/src\/domain\/fee\.py:1/);
  assert.equal(await page.locator('#copy').isVisible(),true);
  if(process.env.DEVDOCTOR_HOME_SCREENSHOT)await page.screenshot({path:process.env.DEVDOCTOR_HOME_SCREENSHOT,fullPage:true});
  for(const width of [390,1366]){await page.setViewportSize({width,height:768});assert.equal(await page.evaluate(()=>document.documentElement.scrollWidth-innerWidth),0,'overflow '+width);}
  fs.writeFileSync(path.join(root,'src/domain/fee.py'),'rate = 60\n');
  await page.locator('#again').click();await state('green');
  await page.locator('summary').click();await page.locator('#advanced').click();
  await page.locator('#home-architecture').waitFor();await page.goto(url);
  await page.locator('#lang').click();await page.getByText('Your projects').waitFor();
  await page.locator('.projects button').first().click();await state('green');
  assert.match(await page.locator('#verdict').innerText(),/files checked/);
  await page.locator('summary').click();
  await page.getByText('Remove DevDoctor from this project').click();
  await page.locator('#existing').waitFor();
  assert.equal(await page.locator('.projects').count(),0);
  assert.deepEqual(errors,[]);
  console.log(`BROWSER PASS: new project ready in ${clicks} clicks and ${seconds.toFixed(1)} s, red on a forbidden import, green after the fix, full Studio, English, clean removal.`);
 }finally{await browser.close();}
})().catch(e=>{console.error(e);process.exitCode=1;});
