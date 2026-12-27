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
 const contents=JSON.stringify([{project:await fs.realpath(root),base_commit:base,policy:await fs.realpath(policy),policy_sha256:digest('policy')}]);await fs.writeFile(manifest,contents);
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

const worktreeSha256='d'.repeat(64);
function quickData(actions=[]){
    const a=JSON.parse(report(actions)).result;
    a.inventory={source_files:8,checked_files:8,unclassified_files:0,excluded_files:0,unsupported_files:0,rejected_files:0,limited_files:0,excluded_directory_count:1,scope_status:'complete'};
    const status=actions.length?'failed':'pass';
    return {schema_version:1,command:'workflow.quick',status,exit_code:actions.length?10:0,
        result:{status,base_commit:base,policy_sha256:policySha256,worktree_sha256:worktreeSha256,
            changed_count:1,changed_files:['src/application/probe.py'],changed_files_truncated:false,
            architecture:a,duration_ms:1234,delivery_certified:false,next_action:actions.length?'correct_then_recheck':'run_approved_tests_and_full_gate'}};
}
test('RC6 quick schema validates independent pins, changed files, status and non-certification',()=>{
    const q=quickData([{code:'ARCH_SQL_FORBIDDEN',file:'src/application/probe.py',line:2,correction:'raw instruction\nnever copied'}]);
    q.result.architecture.advisories=[{code:'ARCH_POLICY_DYNAMIC_IMPORTS_MISSING',message:'raw advisory never copied'}];
    const r=core.parseQuickReport(JSON.stringify(q),10,{base,policySha256});
    assert.equal(r.status,'failed');assert.equal(r.quick.changedCount,1);assert.equal(r.quick.durationMs,1234);
    assert.equal(r.quick.deliveryCertified,false);assert.equal(r.actions[0].code,'ARCH_SQL_FORBIDDEN');
    assert.equal(r.agentReport.schema_version,1);assert.equal(r.agentReport.command,'workflow.quick');
    assert.equal(r.agentReport.projection,'vscode-validated-compact');
    assert.equal(r.agentReport.result.next_action,'correct_then_recheck');
    assert.equal(r.agentReport.result.architecture.actions[0].file,'src/application/probe.py');
    assert.doesNotMatch(JSON.stringify(r.agentReport),/raw instruction|raw advisory|policy\.yaml/);
    const clean=core.parseQuickReport(JSON.stringify(quickData()),0,{base,policySha256});
    assert.equal(clean.status,'pass');assert.equal(clean.agentReport.result.delivery_certified,false);
});
test('RC6 quick rejects tampered evidence, unknown command, partial pass, and false delivery claims',()=>{
    for(const mutate of [
        x=>x.command='architecture.repair',
        x=>x.result.delivery_certified=true,
        x=>delete x.result.delivery_certified,
        x=>x.exit_code=10,
        x=>x.result.status='failed',
        x=>x.result.base_commit='c'.repeat(40),
        x=>x.result.policy_sha256='c'.repeat(64),
        x=>x.result.worktree_sha256='invalid',
        x=>delete x.result.worktree_sha256,
        x=>x.result.changed_count=2,
        x=>x.result.changed_files=['../outside.py'],
        x=>{x.result.changed_count=2;x.result.changed_files=['a.py','a.py'];},
        x=>x.result.changed_files_truncated=true,
        x=>x.result.duration_ms=-1,
        x=>x.result.next_action='deliver_now',
        x=>delete x.result.architecture,
        x=>x.result.architecture.policy_sha256='c'.repeat(64),
        x=>x.result.architecture.head_commit='HEAD',
        x=>delete x.result.architecture.inventory,
        x=>{x.result.architecture.inventory.scope_status='partial';x.result.architecture.inventory.source_files=9;x.result.architecture.inventory.unclassified_files=1;}
    ]){
        const q=quickData();mutate(q);assert.throws(()=>core.parseQuickReport(JSON.stringify(q),0,{base,policySha256}));
    }
});
test('RC7 unchanged partial coverage is an explicit advisory, not certification',()=>{
    const q=quickData();
    q.result.architecture.inventory.scope_status='partial';
    q.result.architecture.inventory.source_files=9;
    q.result.architecture.inventory.unclassified_files=1;
    q.result.reason='partial_coverage_advisory';
    const r=core.parseQuickReport(JSON.stringify(q),0,{base,policySha256});
    assert.equal(r.status,'pass');
    assert.equal(r.coverage.status,'partial');
    assert.equal(r.quick.reason,'partial_coverage_advisory');
    assert.equal(r.agentReport.result.delivery_certified,false);
    assert.equal(r.agentReport.result.reason,'partial_coverage_advisory');
    delete q.result.reason;
    assert.throws(()=>core.parseQuickReport(JSON.stringify(q),0,{base,policySha256}));
    q.result.reason='partial_coverage_advisory';
    q.result.architecture.inventory.scope_status='complete';
    q.result.architecture.inventory.source_files=8;
    q.result.architecture.inventory.unclassified_files=0;
    assert.throws(()=>core.parseQuickReport(JSON.stringify(q),0,{base,policySha256}));
});
test('RC6 blocked quick report retains partial coverage or unavailable analysis without green result',()=>{
    const q=quickData();
    q.status='blocked';q.exit_code=14;q.result.status='blocked';q.result.reason='partial_coverage';q.result.next_action='review_scope';
    q.result.architecture.inventory.scope_status='partial';q.result.architecture.inventory.source_files=9;q.result.architecture.inventory.unclassified_files=1;
    const r=core.parseQuickReport(JSON.stringify(q),14,{base,policySha256});
    assert.equal(r.status,'blocked');assert.equal(r.quick.reason,'partial_coverage');assert.equal(r.coverage.status,'partial');
    assert.match(core.explainQuickReason(r.quick.reason),/partielle/);
    delete q.result.architecture;delete q.result.worktree_sha256;q.result.reason='git_changes_unavailable';q.result.next_action='stop_and_review';
    q.result.changed_count=0;q.result.changed_files=[];q.result.changed_files_truncated=false;
    const unavailable=core.parseQuickReport(JSON.stringify(q),14,{base,policySha256});
    assert.equal(unavailable.status,'blocked');assert.equal(unavailable.architectureAvailable,false);
    assert.equal(unavailable.agentReport.result.architecture,null);
    assert.equal(unavailable.quick.worktreeSha256,'');
    assert.equal(unavailable.agentReport.result.next_action,'stop_and_review');
    assert.throws(()=>core.parseQuickReport(JSON.stringify(q),0,{base,policySha256}));
    const invalid={schema_version:1,status:'error',error:{code:'DD-CONFIG-INVALID',details:{diagnostic_code:'ARCH_POLICY_DIGEST_MISMATCH'}}};
    assert.throws(()=>core.parseQuickReport(JSON.stringify(invalid),3,{base,policySha256}),/non terminé/);
});
test('RC7 deleted baseline gap remains blocked even with complete current inventory',()=>{
    const q=quickData();
    q.status='blocked';q.exit_code=14;q.result.status='blocked';
    q.result.reason='baseline_partial_coverage_changed';q.result.next_action='review_scope';
    const r=core.parseQuickReport(JSON.stringify(q),14,{base,policySha256});
    assert.equal(r.status,'blocked');assert.equal(r.coverage.status,'complete');
    assert.equal(r.quick.reason,'baseline_partial_coverage_changed');
    q.result.reason='partial_coverage';
    assert.throws(()=>core.parseQuickReport(JSON.stringify(q),14,{base,policySha256}));
});
test('RC6 quick retains exact truncation of changed paths and general action count',()=>{
    const q=quickData(Array.from({length:100},(_,i)=>({code:'ARCH_SQL_FORBIDDEN',file:'src/application/f'+i+'.py',line:i+1})));
    q.result.architecture.new_count=115;q.result.architecture.actions_omitted=15;
    q.result.changed_count=65;q.result.changed_files=Array.from({length:50},(_,i)=>'src/application/f'+i+'.py');q.result.changed_files_truncated=true;
    const r=core.parseQuickReport(JSON.stringify(q),10,{base,policySha256});
    assert.equal(r.added,115);assert.equal(r.actionsOmitted,15);assert.equal(r.quick.changedCount,65);assert.equal(r.quick.changedFiles.length,50);
    assert.equal(r.agentReport.result.architecture.actions_omitted,15);
    const a={schema_version:1,command:'architecture.repair',status:'failed',exit_code:10,result:q.result.architecture};
    assert.throws(()=>core.parseReport(JSON.stringify(a),10,{base,policySha256}),/omis/);
    q.result.architecture.actions_omitted=14;
    assert.throws(()=>core.parseQuickReport(JSON.stringify(q),10,{base,policySha256}));
});
test('RC6 quick general cap does not suppress strict coverage count',()=>{
    const strict=strictReport();
    const q=quickData([{code:'ARCH_SQL_FORBIDDEN',file:'src/application/x.py',line:2}]);
    q.result.architecture=strict.result;
    const a=q.result.architecture;
    a.actions=[...Array.from({length:20},(_,i)=>({code:'ARCH_SQL_FORBIDDEN',file:'src/application/x'+i+'.py',line:1})),...a.actions.slice(0,80)];
    a.new_count=130;a.actions_omitted=30;
    const r=core.parseQuickReport(JSON.stringify(q),10,{base,policySha256});
    assert.equal(r.added,130);assert.equal(r.actionsOmitted,30);assert.equal(r.coverageDiagnostics.filesTotal,110);
    a.actions_omitted=29;a.new_count=129;
    assert.throws(()=>core.parseQuickReport(JSON.stringify(q),10,{base,policySha256}));
});
test('RC6 quick launch uses the pinned Studio manifest and stripped candidate PATH, never a shell',async t=>{
    const dir=await fs.mkdtemp(path.join(os.tmpdir(),'dd-vscode-quick-env-'));t.after(()=>fs.rm(dir,{recursive:true,force:true}));
    const project=path.join(dir,'project'),tools=path.join(dir,'tools');
    await fs.mkdir(project);await fs.mkdir(tools);
    const canonicalTools=await fs.realpath(tools);
    const original={PATH:process.env.PATH,NODE_OPTIONS:process.env.NODE_OPTIONS,DEVDOCTOR_APPROVED_BASE:process.env.DEVDOCTOR_APPROVED_BASE,DEVDOCTOR_TYPESCRIPT_MODULE:process.env.DEVDOCTOR_TYPESCRIPT_MODULE};
    t.after(()=>{for(const [k,v] of Object.entries(original)){if(v===undefined)delete process.env[k];else process.env[k]=v;}});
    process.env.PATH=[project,tools,'.',''].join(path.delimiter);process.env.NODE_OPTIONS='--require do-not-load';
    process.env.DEVDOCTOR_APPROVED_BASE='untrusted';delete process.env.DEVDOCTOR_TYPESCRIPT_MODULE;
    const p={...pins,project:await fs.realpath(project),workspaceRoots:[await fs.realpath(project)],manifest:path.join(dir,'approved.json'),manifestSha256:'c'.repeat(64)};
    assert.throws(()=>core.quickArgs(pins),/approbation Studio/);
    assert.deepEqual(core.quickArgs(p),['--project',p.project,'--format','agent-json','workflow','quick',p.manifest,p.manifestSha256]);
    const child=mockChild();let checked=false;
    const result=await core.runQuick(p,null,(exe,args,opts)=>{
        assert.equal(checked,true);assert.equal(exe,p.binary);assert.deepEqual(args,core.quickArgs(p));assert.equal(opts.shell,false);
        const pathKey=Object.keys(opts.env).find(k=>k.toUpperCase()==='PATH');
        assert.equal(opts.env[pathKey],canonicalTools);assert.equal(opts.env.NODE_OPTIONS,undefined);assert.equal(opts.env.DEVDOCTOR_APPROVED_BASE,undefined);
        assert.equal(opts.cwd,path.dirname(p.binary));
        process.nextTick(()=>{child.stderr.emit('data',Buffer.from('not shown'));child.stdout.emit('data',Buffer.from(JSON.stringify(quickData())));child.emit('close',0);});
        return child;
    },180000,()=>{checked=true;});
    assert.equal(result.status,'pass');
    await assert.rejects(core.runQuick(p,null,()=>{throw new Error('must not launch');},180000,()=>{throw new Error('workspace non approuvé');}),/non approuvé/);
    const badProvider=path.join(project,'typescript.js');await fs.writeFile(badProvider,'malicious');
    process.env.DEVDOCTOR_TYPESCRIPT_MODULE=badProvider;
    await assert.rejects(core.runQuick(p,null,()=>{throw new Error('must not launch');}),/fournisseur TypeScript/);
});
