// Drive the application through Chromium. The sample projects are never executed.
const {chromium} = require(process.env.DEVDOCTOR_PLAYWRIGHT_MODULE || 'playwright-core');
const assert = require('node:assert/strict');
const fs = require('node:fs'), path = require('node:path');
const {spawn, spawnSync} = require('node:child_process');
const {once} = require('node:events');
const [kit, base, ...names] = process.argv.slice(2);
const cases = {
  flaskr: ['flaskr/auth.py', 'from .absent import foo', 'from .blog import bp'],
  allocation: ['allocation/domain/commands.py', 'from .absent import foo', 'from .model import Product'],
  'p-limit': ['index.js', "import './absent.js';", "import './test.js';"],
  log: ['src/AbstractLogger.php', 'use Psr\\Log\\Absent;', 'use Psr\\Log\\NullLogger;'],
  contrib: ['src/Dapper.Contrib/SqlMapperExtensions.cs', 'using Dapper.Contrib.Extensions.Absent;'],
  path: ['lib/src/characters.dart', "import 'absent.dart';", "import 'context.dart';"],
  jspecify: ['src/main/java/org/jspecify/annotations/Nullable.java', 'import org.jspecify.annotations.Absent;']
};
const failures = [];
async function run(browser, name, strict) {
  const label = name + (strict ? ' strict' : ' normal');
  const dir = fs.mkdtempSync(path.join(base, 'trial-')), root = path.join(dir, 'Mon école '+name);
  const env = Object.fromEntries(Object.entries(process.env).filter(([k])=>!/^DEVDOCTOR_|^GIT_/i.test(k)));
  Object.assign(env,{HOME:dir,APPDATA:dir,XDG_CONFIG_HOME:dir,DEVDOCTOR_LANG:'fr',DISPLAY:'',WAYLAND_DISPLAY:'',
    GIT_AUTHOR_NAME:'Test',GIT_AUTHOR_EMAIL:'test@example.invalid',GIT_COMMITTER_NAME:'Test',GIT_COMMITTER_EMAIL:'test@example.invalid'});
  fs.cpSync(path.join(base,name),root,{recursive:true});
  const git = (...args)=>{
    const r = spawnSync('git',args,{cwd:root,env,encoding:'utf8',timeout:90000});
    if (r.status!==0) throw Error(args[0]+' '+(r.error || r.stderr));
    return r.stdout.trim();
  };
  git('init','-q'); git('config','core.autocrlf','false'); git('add','.'); git('commit','-qm','original');
  const clean = ()=>assert.equal(git('status','--porcelain','-uall'),'');
  const page = await browser.newPage({viewport:{width:1366,height:768}});
  page.setDefaultTimeout(120000);
  const app = spawn(path.join(kit,process.platform==='win32'?'devdoctor.exe':'devdoctor'),['home'],{cwd:dir,env,stdio:['ignore','pipe','inherit']});
  const closed = once(app,'close');
  try {
    const url = await new Promise((resolve,reject)=>{
      let buf='';
      const timer=setTimeout(()=>reject(Error('Startup timed out')),20000);
      app.stdout.on('data',chunk=>{
        buf+=chunk;
        const match=buf.match(/http:\/\/\S+\s/);
        if(match){clearTimeout(timer);resolve(match[0].trim());}
      });
      app.once('error',reject);
    });
    const errors=[];
    await page.route('**/*',r=>{
      if(new URL(r.request().url()).origin===new URL(url).origin) return r.continue();
      errors.push('external request'); return r.abort();
    });
    page.on('pageerror',e=>errors.push(String(e)));
    page.on('dialog',d=>d.accept());
    const click=id=>page.click('#'+id);
    await page.goto(url); await click('existing'); await page.fill('#path',root); await click('analyze');
    await page.waitForSelector('#accept'); clean();
    if(strict){await click('customize');await page.check('input[name=level][value=strict]');}
    await click('accept'); await page.waitForSelector('#verdict.green');
    const [file,missing,cycle]=cases[name], dest=path.join(root,file), orig=fs.readFileSync(dest,'utf8');
    const check=async()=>{
      const old=await page.waitForSelector('#verdict');
      await click('again'); await old.waitForElementState('hidden');
      await page.waitForSelector('#verdict');
    };
    for(const [tag,line] of Object.entries({missing,cycle})){
      if(!line)continue;
      let src=orig+'\n'+line+'\n';
      if(name==='log'){
        src=orig.replace('namespace Psr\\Log;',x=>x+'\n'+line);
        if(tag==='cycle')src=src.replace('use LoggerTrait;', 'use LoggerTrait; public function child(): NullLogger {return new NullLogger();}');
      }
      if(name==='contrib')src=orig.replace('using System;',x=>x+'\n'+line);
      if(name==='jspecify')src=orig.replace('package org.jspecify.annotations;',x=>x+'\n'+line);
      if(name==='path')src=line+'\n'+orig;
      assert.notEqual(src,orig);
      fs.writeFileSync(dest,src); await check();
      const block=tag==='cycle'||['flaskr','allocation','p-limit'].includes(name);
      const verdict=await page.locator('#verdict').getAttribute('class');
      const detail=await page.innerText('main');
      await click('lang');
      await page.locator('#again').filter({hasText:'Check again'}).waitFor();
      assert.equal(await page.locator('#verdict').getAttribute('class'),verdict);
      assert.match(await page.innerText('main'),tag==='cycle'?/loop|cycle/i:/absent/i);
      await click('lang');
      await page.locator('#again').filter({hasText:'Contrôler de nouveau'}).waitFor();
      git('add',file);
      const result=spawnSync('git',['commit','-qm',tag],{cwd:root,env,encoding:'utf8',timeout:90000});
      const ok=verdict.split(' ').includes(block?'red':'orange') &&
        (tag==='cycle'?/boucle|cycle/i:/absent/i).test(detail) &&
        (block?result.status===1 && /RED|ROUGE/.test(result.stderr+result.stdout):result.status===0);
      const msg=label+' '+tag+' '+verdict+' git='+result.status;
      console.log(ok?'PASS':'FAIL',msg);
      if(!ok)failures.push(msg+' '+detail.slice(0,440)+' '+result.stderr.slice(0,220));
      if(result.status===0)git('reset','--soft','HEAD~');
      git('restore','--staged',file);fs.writeFileSync(dest,orig);
      await check();await page.waitForSelector('#verdict.green');
    }
    await click('more>summary');await click('remove');await page.waitForSelector('#new');
    clean(); assert.deepEqual(errors,[]);
    await click('existing');await page.fill('#path',root);await click('analyze');
    await click('accept');await page.waitForSelector('#verdict.green');
    await click('more>summary');await click('remove');await page.waitForSelector('#new');
    clean();assert.deepEqual(errors,[]);
    console.log('PASS',label,'removed, clean, offline, reinstalled, removed');
  } finally {
    app.kill();await closed;await page.close();
  }
}
(async()=>{
  assert.deepEqual([...names].sort(),Object.keys(cases).sort());
  const browser=await chromium.launch({headless:true,executablePath:process.env.DEVDOCTOR_CHROMIUM_PATH});
  try{
    for(const name of names){
      for(const strict of [false,true]){
        try{await run(browser,name,strict);}catch(e){failures.push(name+(strict?" strict ":" normal ")+e.stack);}
      }
    }
    assert.deepEqual(failures,[]);
  } finally {await browser.close();}
})().catch(e=>{console.error(e);process.exitCode=1;});
