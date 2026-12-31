// The V1.1 journeys of a beginner, in a real browser. Everything is temporary.
// DEVDOCTOR_CAPTURES=folder also saves the screenshots of the documentation.
const {chromium}=require(process.env.DEVDOCTOR_PLAYWRIGHT_MODULE||'playwright-core');
const assert=require('node:assert/strict'),fs=require('node:fs'),path=require('node:path'),{execFileSync}=require('node:child_process');
(async()=>{
 const [url,folder,answer]=process.argv.slice(2),shots=process.env.DEVDOCTOR_CAPTURES;
 const browser=await chromium.launch({headless:true,...(process.env.DEVDOCTOR_CHROMIUM_PATH?{executablePath:process.env.DEVDOCTOR_CHROMIUM_PATH}:{})});
 const origin=new URL(url).origin,outside=[],errors=[],calls=[];
 const watch=async page=>{
  page.setDefaultTimeout(60000);page.on('pageerror',e=>errors.push(e.message));page.on('dialog',d=>d.accept());
  page.on('request',r=>{if(!r.url().startsWith(origin))outside.push(r.url());else if(r.url().includes('/api/'))calls.push(r.url().split('/api/')[1]);});
 };
 try{
  const context=await browser.newContext({viewport:{width:1366,height:768}});
  await context.grantPermissions(['clipboard-read','clipboard-write'],{origin});
  const page=await context.newPage();await watch(page);
  const $=s=>page.locator(s),click=s=>$(s).click(),text=s=>$(s).innerText().then(t=>t.replace(/\u00a0/g,' ')),seen=s=>$(s).waitFor();
  const pick=dir=>fs.writeFileSync(answer,dir),state=s=>seen('#verdict.'+s);
  const shot=async(name,full=false)=>{if(!shots)return;await page.mouse.move(0,0);await page.waitForTimeout(200);await page.screenshot({path:path.join(shots,name+'.png'),fullPage:full});};
  const git=(root,...args)=>execFileSync('git',['-C',root,'-c','user.name=T','-c','user.email=t@example.invalid','-c','commit.gpgsign=false',...args],{encoding:'utf8',stdio:['ignore','pipe','pipe']});
  const write=(root,name,body)=>{const file=path.join(root,name);fs.mkdirSync(path.dirname(file),{recursive:true});fs.writeFileSync(file,body);};
  // The decision button is on screen without scrolling, nothing overflows, and
  // the fixed bar leaves the end of the page readable.
  const sizes=[[1280,720,1],[1366,768,1],[1366,640,1],[1920,1080,1],[390,780,2],[1536,864,1.25],[1093,614,1.25],[1280,720,1.5],[911,512,1.5]];
  const fits=async(label,button)=>{
   for(const [width,height] of sizes){
    await page.setViewportSize({width,height});
    const r=await page.evaluate(b=>{
     scrollTo(0,0);const box=b&&document.querySelector(b).getBoundingClientRect(),over=document.documentElement.scrollWidth-innerWidth;
     const high=innerHeight;scrollTo(0,1e6);
     const bar=document.querySelector('.actions'),last=bar&&bar.previousElementSibling.getBoundingClientRect().bottom,top=bar&&bar.getBoundingClientRect().top;scrollTo(0,0);
     return {over,visible:!b||box.top>=0&&box.bottom<=high+.5,hidden:bar?last-top:0};
    },button);
    assert.equal(r.over,0,`${label}: horizontal scroll at ${width}`);assert.ok(r.visible,`${label}: ${button} not visible at ${width}x${height}`);
    assert.ok(r.hidden<=1,`${label}: the bar hides ${r.hidden}px at ${width}x${height}`);
   }
   await page.setViewportSize({width:1366,height:768});
  };

  // 1. First start: two different paths, nothing else.
  const began=Date.now();await page.goto(url);await seen('#new');const first=Date.now()-began;
  assert.match(await text('#new'),/Créer un projet\s+Définissez votre architecture et vos règles avant de commencer à programmer\./);
  assert.match(await text('#existing'),/Protéger un projet existant\s+Analysez votre code et protégez votre architecture contre les nouvelles erreurs\./);
  assert.equal(await $('.projects').count(),0);await fits('home','#existing');await shot('01-accueil');

  // 2. New project beside other work: keyboard only for the first steps.
  write(folder,'autre/note.txt','personal\n');pick(folder);
  await $('#new').focus();await page.keyboard.press('Enter');await seen('#name');
  await click('#next');await seen('#destination'); // asks for the folder by itself
  await $('#name').fill('../evasion');await click('#next');await seen('#message:not([hidden])');
  await $('#name').fill('gestion-ecole');
  await $('input[name=kind][value=business]').check();await $('input[name=language][value=python]').check();
  await fits('project','#next');await shot('02-nouveau-projet');
  await $('#next').focus();await page.keyboard.press('Enter');await seen('.strata');
  assert.match(await text('.strata'),/domain[\s\S]*N’utilise jamais : application, infrastructure, api/);
  await fits('architecture','#next');await shot('03-nouveau-architecture');
  // Another language: same step, same choices.
  await $('input[name=model][value=mvc]').check();await click('#lang');await page.getByText('Which architecture?').waitFor();
  assert.ok(await $('input[name=model][value=mvc]').isChecked());await click('#lang');await page.getByText('Quelle architecture').waitFor();
  await $('input[name=model][value=clean]').check();
  await click('#next');await seen('#rule-cycles');assert.equal(await $('#rule-http').count(),0);
  assert.match(await text('main'),/Vérifié automatiquement[\s\S]*Seulement demandé à l’IA/);
  await fits('rules','#next');await shot('04-nouveau-regles');
  await $('#rule-reachable').check();await click('#next');await seen('#agent-codex');
  for(const a of ['claude','codex','cursor','copilot'])await $('#agent-'+a).check();
  await fits('automation','#next');await shot('05-nouveau-automatisation');
  await click('#next');await seen('#plan');assert.match(await text('#plan'),/AGENTS\.md créé/);
  await fits('summary','#accept');await shot('06-nouveau-resume');
  await click('#lang');await page.getByText('Review, then enable').waitFor();await click('#lang');await page.getByText('Vérifiez, puis activez').waitFor();
  const root=path.join(folder,'gestion-ecole');assert.equal(fs.existsSync(root),false,'created before the activation');
  const activation=Date.now();await click('#accept');await state('green');const activated=Date.now()-activation;
  assert.match(await text('#ready'),/Votre projet est protégé\. Ouvrez ce dossier dans votre assistant et travaillez normalement\./);
  await click('#brief');await seen('#brief.done');const brief=await page.evaluate(()=>navigator.clipboard.readText());assert.match(brief,/gestion-ecole[\s\S]*domain/);
  await shot('07-projet-pret');
  assert.match(fs.readFileSync(path.join(root,'.devdoctor/guard.json'),'utf8'),/deny_reachable/);
  assert.equal(fs.readFileSync(path.join(folder,'autre/note.txt'),'utf8'),'personal\n');

  // 3. The three lights, three reading levels, and the text for the assistant.
  write(root,'src/infrastructure/db.py','rate = 60\n');write(root,'src/domain/fee.py','def fee():\n    return 60\n');
  await click('#again');await page.getByText('Aucun nouveau problème dans les fichiers contrôlés.').waitFor();await fits('green','#again');await shot('08-tableau-vert');
  write(root,'src/domain/draft.py','def draft(:\n');
  await click('#again');await state('orange');assert.match(await text('#verdict'),/Certains éléments nécessitent votre attention\./);assert.match(await text('.issues'),/draft\.py:1[\s\S]*erreur d’écriture/);await shot('09-tableau-orange');
  fs.rmSync(path.join(root,'src/domain/draft.py'));write(root,'src/domain/fee.py','from infrastructure.db import rate\n');
  await click('#again');await state('red');assert.match(await text('#verdict'),/Des règles de votre projet ne sont pas respectées\./);
  assert.match(await text('.issues'),/Pourquoi \?[\s\S]*Comment corriger \?/);
  assert.equal(await $('.issues .tech').first().isVisible(),false);await click('.issues summary >> nth=0');
  assert.match(await text('.issues .tech >> nth=0'),/domain → infrastructure/);assert.equal(await $('.issues>li').count(),1);await shot('10-tableau-rouge');
  await fits('red','#copy');await click('#copy');await seen('#copy.done');
  assert.equal(await text('#message'),'Les instructions sont copiées. Collez-les dans votre assistant IA, puis relancez le contrôle après correction.');
  const prompt=await page.evaluate(()=>navigator.clipboard.readText());
  for(const part of ['gestion-ecole','src/domain/fee.py:1','infrastructure','.devdoctor/run'])assert.ok(prompt.includes(part),part);
  if(shots)fs.writeFileSync(path.join(shots,'instructions-correction.txt'),prompt);await shot('11-instructions-copiees');

  // 4. Another language keeps the project and its result: no check runs again.
  const before=calls.length,date=await text('#facts');
  await click('#lang');await page.getByText('Some rules of your project are not respected.').waitFor();await state('red');
  assert.match(await text('.issues'),/Why\?/);assert.ok(!calls.slice(before).includes('check'));await shot('12-interface-anglaise');
  await click('#lang');await page.getByText('Des règles de votre projet').waitFor();assert.equal(await text('#facts'),date);

  // 5. Protections: each button changes the real file and the shown state.
  const badge=id=>text(`#shield-${id} .badge`);
  assert.equal(await badge('claude'),'Activé');assert.equal(await badge('codex'),'À configurer');assert.match(await text('#shield-codex'),/\/hooks/);
  assert.equal(await badge('git'),'Activé');assert.equal(await badge('github'),'Non pris en charge');
  await click('#shield-cursor .off');await page.locator('#shield-cursor .on').waitFor();assert.equal(await badge('cursor'),'Disponible');assert.equal(fs.existsSync(path.join(root,'.cursor')),false);
  await state('red'); // the result stays on the page
  await click('#shield-cursor .on');await page.locator('#shield-cursor .off').waitFor();assert.equal(await badge('cursor'),'Installé');
  await click('#shield-git .off');await page.locator('#shield-git .on').waitFor();assert.equal(fs.existsSync(path.join(root,'.git/hooks/pre-commit')),false);
  await click('#shield-git .on');await page.locator('#shield-git .off').waitFor();
  fs.writeFileSync(path.join(root,'AGENTS.md'),'only mine\n');await click('#again');await page.locator('#shield-guides .on').waitFor();
  assert.equal(await badge('guides'),'À configurer');await click('#shield-guides .on');await page.locator('#shield-guides .on').waitFor({state:'detached'});
  assert.match(fs.readFileSync(path.join(root,'AGENTS.md'),'utf8'),/^only mine\n/);
  git(root,'remote','add','origin','https://github.com/volcano-tech-example/gestion-ecole.git');await click('#again');await page.locator('#shield-github .on').waitFor();
  await click('#shield-github .on');await page.locator('#shield-github .online').waitFor();assert.equal(await badge('github'),'À configurer');
  if(shots){await page.setViewportSize({width:1366,height:1250});await $('#shields').screenshot({path:path.join(shots,'13-mes-protections.png')});for(const [id,name] of [['git','14-protection-git'],['github','15-protection-github']])await $('#shield-'+id).screenshot({path:path.join(shots,name+'.png')});await page.setViewportSize({width:1366,height:768});}

  // 6. Fixed, checked in one click, then opened again: an earlier result says so.
  write(root,'src/domain/fee.py','def fee():\n    return 60\n');
  await click('#brand');await seen('.projects');assert.match(await text('.projects'),/gestion-ecole[\s\S]*Rouge, aujourd’hui à/);await shot('16-accueil-projets');await fits('projects','#new');
  await click('.projects .check');await state('green');assert.doesNotMatch(await text('#verdict'),/Dernier résultat/);
  await click('#all');await click('.projects .open');await seen('#verdict.old');assert.match(await text('#verdict'),/Dernier résultat : Vert[\s\S]*Le code a pu changer depuis/);
  await click('#more>summary');await click('#advanced');await seen('#home-architecture');assert.equal(await $('#project-choice option').first().innerText(),'gestion-ecole · 1');await shot('17-studio-complet');await click('#home-link');await seen('.projects');

  // 7. A folder with code is never treated as a new project.
  const shop=path.join(folder,'boutique');
  write(shop,'src/domain/price.py','from infrastructure.db import tax\n\ndef price():\n    return tax\n');write(shop,'src/application/order.py','from domain.price import price\n');write(shop,'src/infrastructure/db.py','tax = 16\n');write(shop,'AGENTS.md','# Mes consignes\n');
  git(shop,'init','-q');git(shop,'add','.');git(shop,'commit','-qm','start');const start=git(shop,'status','--porcelain');
  await click('#new');await click('#choose');await seen('#destination');await $('#name').fill('boutique');await click('#next');await seen('#switch');
  assert.equal(git(shop,'status','--porcelain'),start);
  await click('#switch');await seen('#customize');
  // 8. Existing project: recommendation on one screen, one decision.
  assert.match(await text('main'),/Python[\s\S]*Organisation recommandée[\s\S]*domain[\s\S]*N’utilise jamais/);await fits('recommended','#accept');await shot('18-projet-existant');
  await click('#lang');await page.getByText('Recommended organization').waitFor();await click('#lang');await page.getByText('Organisation recommandée').waitFor();
  await click('#customize');await $('input[name=level][value=strict]').check();await $('#commits').uncheck();
  await click('#lang');await page.getByText('Level of control').waitFor();assert.ok(await $('input[name=level][value=strict]').isChecked());assert.equal(await $('#commits').isChecked(),false);await click('#lang');await page.getByText('Niveau de contrôle').waitFor();
  await fits('custom','#accept');await shot('19-configuration-personnalisee');
  await $('input[name=level][value=standard]').check();await click('#back');await seen('#customize');assert.doesNotMatch(await text('main'),/Avant chaque commit Git/);
  await click('#accept');await state('green');
  assert.match(await text('#facts'),/Anciens tolérés\s+1/);assert.equal(await badge('git'),'Disponible');
  write(shop,'src/domain/other.py','from infrastructure.db import tax\n');await click('#again');await state('red');assert.equal(await $('.issues>li').count(),1);
  // 9. Rules changed by hand are seen and restored.
  const rules=path.join(shop,'.devdoctor/guard.json'),approved=fs.readFileSync(rules);fs.writeFileSync(rules,String(approved).replace('"standard"','"strict"'));
  await click('#again');await seen('#restore');await click('#restore');await page.locator('#restore').waitFor({state:'detached'});assert.deepEqual(fs.readFileSync(rules),approved);assert.match(await text('#message'),/version modifiée est gardée/);
  fs.rmSync(path.join(shop,'.devdoctor/guard.edited-1.json'));
  // 10. Removal gives the project back exactly.
  fs.rmSync(path.join(shop,'src/domain/other.py'));await click('#more>summary');await click('#remove');await seen('#new');
  assert.equal(git(shop,'status','--porcelain','-uall'),start,await text('#message').catch(()=>''));
  // 11. No recognized layer: DevDoctor asks instead of guessing.
  const flat=path.join(folder,'script');write(flat,'main.py','print(1)\n');write(flat,'tool.kt','fun main() {}\n');pick(flat);await click('#existing');await seen('#accept');
  assert.match(await text('main'),/Aucune couche reconnue[\s\S]*ne devine pas/);assert.match(await text('#accept'),/protection de base/);assert.match(await text('#missing'),/Kotlin/);
  await click('#accept');await state('orange');assert.match(await text('#facts'),/Kotlin/);

  await click('#quit');await page.getByText('DevDoctor est fermé').waitFor();
  assert.deepEqual(errors,[]);assert.deepEqual(outside,[],'the page asked another site');
  console.log(`BROWSER PASS: 11 journeys, ${sizes.length} screen sizes on 9 pages, French and English, keyboard, no outside request. Home shown in ${first} ms, new project ready in ${activated} ms.`);
 }finally{await browser.close();}
})().catch(e=>{console.error(e);process.exitCode=1;});
