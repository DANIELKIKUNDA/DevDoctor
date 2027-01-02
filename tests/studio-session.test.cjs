// Run with node --test tests/studio-session.test.cjs
const {test} = require('node:test');
const assert = require('node:assert/strict');
const vm = require('node:vm');
const fs = require('node:fs');
const source = fs.readFileSync(__dirname + '/../internal/studio/i18n.js', 'utf8');

function page(pathname) {
  const locale = {}, back = {href:'../../', addEventListener(_, cb){ this.click=cb; }};
  const alert = {setAttribute(){}, scrollIntoView(){}};
  const requests = [], timers = [];
  const location = {pathname,search:'',replace(url){ this.next=url; },assign(url){ this.next=url; }};
  const document = {
    body:{dataset:{}},documentElement:{}, addEventListener(){},
    getElementById:id=>id==='locale'?locale:back, createElement:()=>alert,
    querySelector:()=>({prepend(){}})
  };
  const context = {
    document, location, URLSearchParams, AbortSignal, window:{addEventListener(){}},
    setInterval(fn,ms){timers.push({fn,ms});},
    async fetch(url,options){
      requests.push({url,options});
      if(context.offline)throw Error('offline');
      return {ok:true,status:204};
    }
  };
  vm.runInNewContext(source,context);
  return {locale,back,alert,requests,timers,location,context};
}

test('embedded Studio keeps the session alive and returns to the project', async()=>{
  const p=page('/session/advanced/7/');
  assert.equal(p.timers[0].ms,60000);
  await p.timers[0].fn();
  assert.equal(p.requests[0].url,'../../api/ping');
  assert.equal(p.requests[0].options.method,'POST');
  assert.equal(p.back.hash,'project=7&lang=fr');
  p.context.offline=true;
  await p.back.click({preventDefault(){}});
  assert.equal(p.location.next,undefined);
  assert.equal(p.alert.hidden,false);
  p.context.offline=false;
  await p.back.click({preventDefault(){}});
  assert.equal(p.location.next,'../../');
});

test('save language even before inventory is ready, stay on failure',async()=>{
  const p=page('/session/advanced/0/');
  p.context.offline=true;
  p.locale.value='en';
  await p.locale.onchange();
  assert.equal(p.locale.value,'fr');
  assert.equal(p.location.next,undefined);
  p.context.offline=false;
  p.locale.value='en';
  await p.locale.onchange();
  assert.equal(p.requests[1].url,'language');
  assert.equal(p.requests[1].options.headers['X-DevDoctor-Language'],'en');
  assert.equal(p.location.next,'/session/advanced/0/?lang=en');
});

test('standalone Studio never contacts the dashboard',()=>{
  const p=page('/session/');
  assert.equal(p.timers.length,0);
  assert.equal(p.back.click,undefined);
});
