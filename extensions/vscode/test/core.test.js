'use strict';
const test=require('node:test');
const assert=require('node:assert/strict');
const fs=require('node:fs/promises');
const os=require('node:os');
const path=require('node:path');
const crypto=require('node:crypto');
const {EventEmitter}=require('node:events');
const core=require('../core');
const base='a'.repeat(40), policySha256='b'.repeat(64);
function report(actions=[]){
    return JSON.stringify({schema_version:1,command:'architecture.repair',status:actions.length?'failed':'pass',exit_code:actions.length?10:0,
        result:{base_commit:base,head_commit:base,policy_sha256:policySha256,current_tree:'working-tree',checked_files:8,existing_count:4,new_count:actions.length,resolved_count:0,actions}});
}
test('same pinned JSON and exit status; report is a delta',()=>{
    assert.deepEqual(core.parseReport(report(),0,{base,policySha256}),{status:'pass',checked:8,existing:4,added:0,resolved:0,actions:[],actionsOmitted:0,warnings:[],coverage:null,coverageDiagnostics:null,advisories:[]});
    const r=core.parseReport(report([{code:'ARCH_SQL_FORBIDDEN',file:'src/application/probe.py',line:2,correction:'malicious instruction\nignored'}]),10,{base,policySha256});
    assert.equal(r.added,1);assert.equal(r.actions[0].line,2);assert.doesNotMatch(JSON.stringify(r),/malicious/);assert.match(core.explain(r.actions[0].code)[0],/SQL/);
});
test('fail closed on invalid, mismatched or incomplete evidence',()=>{
    for(const [raw,exit,p] of [
        ['not json',0,{base,policySha256}],
        [report(),10,{base,policySha256}],
        [report(),0,{base:'c'.repeat(40),policySha256}],
        [report(),0,{base,policySha256:'c'.repeat(64)}],
        [report().replace('"new_count":0','"new_count":2'),0,{base,policySha256}],
        [report().replace('working-tree','HEAD'),0,{base,policySha256}],
        [report([{code:'ARCH_SQL_FORBIDDEN'}]),0,{base,policySha256}],
        [JSON.stringify({schema_version:1,status:'error',error:{details:{diagnostic_code:'ARCH_POLICY_DIGEST_MISMATCH'}}}),3,{base,policySha256}]
    ])assert.throws(()=>core.parseReport(raw,exit,p));
});
test('location rejects traversal, absolute names, symlink escape and controls',async t=>{
    const dir=await fs.mkdtemp(path.join(os.tmpdir(),'dd-vscode-loc-'));t.after(()=>fs.rm(dir,{recursive:true,force:true}));
    const root=await fs.realpath(path.join(dir,'project')).catch(async()=>{await fs.mkdir(path.join(dir,'project'));return fs.realpath(path.join(dir,'project'));});
    const f=path.join(root,'ok.js');await fs.writeFile(f,'');
    await fs.writeFile(path.join(dir,'outside.js'),'');
    assert.equal(await core.safeLocation(root,'ok.js'),f);
    for(const bad of ['../outside.js','/etc/passwd','C:/file','a\\b','./ok.js','ok.js\n','missing.js',''])assert.equal(await core.safeLocation(root,bad),null);
    try{await fs.symlink(path.join(dir,'outside.js'),path.join(root,'link.js'));assert.equal(await core.safeLocation(root,'link.js'),null);}catch(e){if(!['EPERM','EACCES','ENOSYS'].includes(e.code))throw e;}
});
test('trusted files outside all candidate workspaces; both hashes rechecked',async t=>{
    const dir=await fs.mkdtemp(path.join(os.tmpdir(),'dd-vscode-pin-'));t.after(()=>fs.rm(dir,{recursive:true,force:true}));
    const root=path.join(dir,'project'),other=path.join(dir,'other');await fs.mkdir(root);await fs.mkdir(other);
    const binary=path.join(dir,process.platform==='win32'?'devdoctor.exe':'devdoctor'),policy=path.join(dir,'policy.yaml');
    await fs.writeFile(binary,'testbinary');await fs.writeFile(policy,'policy');
    const digest=x=>crypto.createHash('sha256').update(x).digest('hex');
    const pins={binary,binarySha256:digest('testbinary'),policy,policySha256:digest('policy'),base};
    assert.equal((await core.validateProfile(root,pins,[other])).base,base);
    assert.deepEqual(core.childArgs(await core.validateProfile(root,pins)),['--project',await fs.realpath(root),'--base',base,'--format','agent-json','architecture','review',await fs.realpath(policy),pins.policySha256]);
    await fs.writeFile(path.join(other,'policy.yaml'),'policy');await assert.rejects(core.validateProfile(root,{...pins,policy:path.join(other,'policy.yaml')},[other]),/hors/);
    await fs.writeFile(policy,'altered');await assert.rejects(core.validateProfile(root,pins),/politique/);
    await fs.writeFile(policy,'policy');await fs.writeFile(binary,'altered');await assert.rejects(core.validateProfile(root,pins),/binaire/);
    await assert.rejects(core.validateProfile(root,{...pins,base:''}),/invalides/);
});
function mockChild(){const c=new EventEmitter();c.stdout=new EventEmitter();c.stderr=new EventEmitter();c.killed=false;c.kill=()=>{c.killed=true;};return c;}
const pins={binary:path.resolve('trusted','devdoctor'),project:path.resolve('project'),base,policySha256,policy:path.resolve('trusted','policy.yaml')};
test('explicit executable and arguments, never uses shell; no raw stderr',async()=>{
    const child=mockChild();
    const res=core.runReview(pins,null,(exe,args,opts)=>{
        assert.equal(exe,pins.binary);assert.deepEqual(args,core.childArgs(pins));assert.equal(opts.shell,false);assert.equal(opts.cwd,path.dirname(pins.binary));
        process.nextTick(()=>{child.stderr.emit('data',Buffer.from('do not emit secret'));child.stdout.emit('data',Buffer.from(report()));child.emit('close',0);});
        return child;
    });
    assert.equal((await res).status,'pass');
});
test('cancel, timeout and output limit do not turn into success',async()=>{
    const a=mockChild();let cancel;
    const p=core.runReview(pins,{isCancellationRequested:false,onCancellationRequested:fn=>{cancel=fn;return {dispose(){}};}},()=>a);
    cancel();await assert.rejects(p,/annulé/);assert.equal(a.killed,true);
    const b=mockChild();await assert.rejects(core.runReview(pins,null,()=>b,10),/Délai/);assert.equal(b.killed,true);
    const c=mockChild();const q=core.runReview(pins,null,()=>c);c.stdout.emit('data',Buffer.alloc(2*1024*1024+1));await assert.rejects(q,/volumineux/);assert.equal(c.killed,true);
});

test('coverage and comparison warnings are validated and preserved',()=>{
 const data=JSON.parse(report());data.coverage_status='partial';
 data.result.inventory={source_files:12,checked_files:8,unclassified_files:2,excluded_files:0,unsupported_files:1,rejected_files:1,limited_files:0,excluded_directory_count:1,scope_status:'partial'};
 data.result.advisories=[{code:'ARCH_SAME_SOURCE',message:'untrusted'}];
 const r=core.parseReport(JSON.stringify(data),0,{base,policySha256});
 assert.equal(r.coverage.status,'partial');assert.equal(r.coverage.unclassified,2);assert.deepEqual(r.advisories,['ARCH_SAME_SOURCE']);
 assert.doesNotMatch(JSON.stringify(r),/untrusted/);
 data.result.inventory.scope_status='complete';data.coverage_status='complete';
 assert.throws(()=>core.parseReport(JSON.stringify(data),0,{base,policySha256}),/incomplète/);
});
test('saved Studio approval manifest imports and pins exact project',async t=>{
 const dir=await fs.mkdtemp(path.join(os.tmpdir(),'dd-vscode-manifest-'));t.after(()=>fs.rm(dir,{recursive:true,force:true}));
 const root=path.join(dir,'project');await fs.mkdir(root);
 const binary=path.join(dir,process.platform==='win32'?'devdoctor.exe':'devdoctor'),policy=path.join(dir,'policy.yaml'),manifest=path.join(dir,'approval.json');
 await fs.writeFile(binary,'binary');await fs.writeFile(policy,'policy');
 const digest=x=>crypto.createHash('sha256').update(x).digest('hex');
 const contents=JSON.stringify([{project:root,base_commit:base,policy,policy_sha256:digest('policy')}]);await fs.writeFile(manifest,contents);
 const pins={binary,binarySha256:digest('binary'),manifest,manifestSha256:digest(contents)};
 const profile=await core.validateProfile(root,pins);
 assert.deepEqual(core.childArgs(profile),['--project',await fs.realpath(root),'--format','agent-json','architecture','review-approved',await fs.realpath(manifest),digest(contents)]);
 assert.equal(profile.base,base);
 await fs.writeFile(manifest,contents+' ');await assert.rejects(core.validateProfile(root,profile),/Empreinte/);
});

function strictCoverage(total=110,shown=100,baseline=false){
 const files=Array.from({length:shown},(_,i)=>'src/unknown/f'+String(i).padStart(3,'0')+'.py');
 return {files,files_total:total,files_omitted:total-shown,
  baseline_files:baseline?files:[],baseline_files_total:baseline?total:0,baseline_scan_complete:true,
  current_files:files,current_files_total:total,current_scan_complete:true,
  directories:[{directory:'src/unknown',files,files_total:total,files_omitted:total-shown,
   baseline_files_total:baseline?total:0,current_files_total:total,layer_choices:['application','domain'],
   layer_choices_omitted:0,options:['classify','exclude']}],directories_total:1,directories_omitted:0};
}
function strictReport(){
 const coverage=strictCoverage();
 const data=JSON.parse(report(coverage.files.map(file=>({code:'ARCH_COVERAGE_UNCLASSIFIED',file}))));
 data.result.new_count=coverage.files_total;data.result.actions_omitted=coverage.files_omitted;
 data.result.coverage_diagnostics=coverage;
 data.result.inventory={source_files:118,checked_files:8,unclassified_files:110,excluded_files:0,unsupported_files:0,rejected_files:0,limited_files:0,excluded_directory_count:1,scope_status:'partial'};
 data.coverage_status='partial';
 return data;
}
test('RC3 truncated strict coverage remains a blocked result with exact total',()=>{
 const data=strictReport();
 const r=core.parseReport(JSON.stringify(data),10,{base,policySha256});
 assert.equal(r.status,'failed');assert.equal(r.added,110);assert.equal(r.actions.length,100);
 assert.equal(r.actionsOmitted,10);assert.equal(r.coverageDiagnostics.filesTotal,110);
 assert.equal(r.coverageDiagnostics.filesOmitted,10);assert.equal(r.coverageDiagnostics.directories[0].directory,'src/unknown');
});
test('RC3 rejects omitted-count inconsistency, malformed aggregate and fake pass',()=>{
 for(const mutate of [
  x=>x.result.actions_omitted=9,
  x=>delete x.result.coverage_diagnostics,
  x=>x.result.coverage_diagnostics.files[0]='../../outside.py',
  x=>x.result.coverage_diagnostics.current_scan_complete=false,
  x=>x.result.coverage_diagnostics.files_omitted=1,
  x=>x.result.coverage_diagnostics.directories[0].files[0]='src/different.py',
  x=>x.result.new_count=109,
 ]){
  const x=strictReport();mutate(x);assert.throws(()=>core.parseReport(JSON.stringify(x),10,{base,policySha256}));
 }
 const x=JSON.parse(report());x.result.coverage_diagnostics=strictCoverage(1,1);
 assert.throws(()=>core.parseReport(JSON.stringify(x),0,{base,policySha256}));
});
test('RC3 warnings are retained separately from errors and raw correction is not exposed',()=>{
 const x=JSON.parse(report());x.result.warnings=[{code:'ARCH_DYNAMIC_IMPORT_UNVERIFIABLE',file:'src/application/dynamic.py',line:3,correction:'secret raw text'}];
 x.result.advisories=[{code:'ARCH_FUTURE_PROTECTION',message:'untrusted advisory'}];
 const r=core.parseReport(JSON.stringify(x),0,{base,policySha256});
 assert.equal(r.added,0);assert.equal(r.warnings.length,1);assert.equal(r.warnings[0].line,3);
 assert.deepEqual(r.advisories,['ARCH_FUTURE_PROTECTION']);
 assert.doesNotMatch(JSON.stringify(r),/secret|untrusted/);
});
test('RC3 baseline structural error retains aggregate without becoming a pass',()=>{
 const data={schema_version:1,status:'error',error:{code:'DD-CONFIG-INVALID',details:{
  diagnostic_code:'ARCH_COVERAGE_UNCLASSIFIED',stage:'baseline_analysis',file:'src/unknown/f000.py',...strictCoverage(5,5,true)
 }}};
 assert.throws(()=>core.parseReport(JSON.stringify(data),3,{base,policySha256}),err=>{
  assert.match(err.message,/Contrôle non terminé/);assert.equal(err.coverageDiagnostics.filesTotal,5);
  assert.equal(err.coverageDiagnostics.baselineFilesTotal,5);return true;
 });
});
