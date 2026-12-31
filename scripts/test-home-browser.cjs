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
  await click('#choose');await page.locator('#destination').waitFor();
  await page.locator('input[name=language][value=python]').check();clicks++;
  await click('#next');await page.locator('.strata').waitFor();
  assert.equal(await page.locator('input[name=model][value=components]').isVisible(),false);
  await click('#skip');await page.locator('#plan').waitFor();
  assert.deepEqual(fs.readdirSync(root),[],'written before the activation');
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
  await page.locator('#more>summary').click();await page.locator('#advanced').click();
  await page.locator('#home-architecture').waitFor();await page.goto(url);
  await page.locator('#lang').click();await page.getByText('Your projects').waitFor();
  await page.locator('.projects .check').first().click();await state('green');
  assert.match(await page.locator('#verdict').innerText(),/No new problem in the checked files/);
  await page.locator('#more>summary').click();
  await page.getByText('Remove DevDoctor from this project').click();
  await page.locator('#existing').waitFor();
  assert.equal(await page.locator('.projects').count(),0);
  // Rules of a colleague: the page offers to approve them, never to replace them.
  const layer=n=>`  ${n}:\n    paths: ["src/${n}/**"]\n`;
  const rules=JSON.stringify({version:1,lang:'fr',model:'detected',level:'standard',accepted:[],policy:`version: 1\nrecursive_patterns: true\ngroups:\n${layer('domain')}${layer('infrastructure')}rules:\n  domain:\n    deny: ["infrastructure"]\n`});
  fs.mkdirSync(path.join(root,'.devdoctor'));fs.writeFileSync(path.join(root,'.devdoctor/guard.json'),rules);
  await page.locator('#existing').click();await page.locator('#adopt').waitFor();
  assert.equal(await page.locator('#accept').count(),0);
  if(process.env.DEVDOCTOR_ADOPT_SCREENSHOT)await page.screenshot({path:process.env.DEVDOCTOR_ADOPT_SCREENSHOT,fullPage:true});
  await page.locator('#adopt').click();await state('green');
  assert.equal(fs.readFileSync(path.join(root,'.devdoctor/guard.json'),'utf8'),rules);
  // A personal note added afterwards survives the removal, and the page says so.
  fs.appendFileSync(path.join(root,'AGENTS.md'),'\nmy note\n');
  await page.locator('#more>summary').click();await page.getByText('Remove DevDoctor from this project').click();
  await page.locator('#message').waitFor();assert.match(await page.locator('#message').innerText(),/AGENTS\.md/);
  assert.equal(fs.readFileSync(path.join(root,'AGENTS.md'),'utf8').trim(),'my note');
  assert.equal(fs.readFileSync(path.join(root,'.devdoctor/guard.json'),'utf8'),rules);
  fs.rmSync(path.join(root,'AGENTS.md'));fs.rmSync(path.join(root,'.devdoctor'),{recursive:true});
  assert.deepEqual(errors,[]);
  console.log(`BROWSER PASS: new project ready in ${clicks} clicks and ${seconds.toFixed(1)} s, red on a forbidden import, green after the fix, full Studio, English, clean removal, shared rules approved as they are.`);
 }finally{await browser.close();}
})().catch(e=>{console.error(e);process.exitCode=1;});
