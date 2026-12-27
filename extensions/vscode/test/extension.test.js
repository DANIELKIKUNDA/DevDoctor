'use strict';
const test=require('node:test');
const assert=require('node:assert/strict');
const fs=require('node:fs/promises');
const os=require('node:os');
const path=require('node:path');
const cp=require('node:child_process');
const Module=require('node:module');
const core=require('../core');

test('extension entry point: configure with consent, run, problems, invalidation and trust rejection',
    {skip:!process.env.DEVDOCTOR_TEST_BINARY},async t=>{
    const dir=await fs.mkdtemp(path.join(os.tmpdir(),'dd-vscode-host-'));t.after(()=>fs.rm(dir,{recursive:true,force:true}));
    const root=path.join(dir,'project'),policy=path.join(dir,'policy.yaml');
    for(const p of ['domain','application','infra'])await fs.mkdir(path.join(root,'src',p),{recursive:true});
    await fs.writeFile(path.join(root,'src/domain/model.py'),'class Student: pass\n');
    await fs.writeFile(path.join(root,'src/application/service.py'),'def enroll(): pass\n');
    await fs.writeFile(path.join(root,'src/infra/db.py'),'class Repo: pass\n');
    const git=(...args)=>cp.execFileSync('git',['-C',root,...args],{encoding:'utf8'}).trim();
    git('init','-q');git('add','.');git('-c','user.name=Test','-c','user.email=test@example.invalid','-c','commit.gpgsign=false','commit','-qm','baseline');
    const base=git('rev-parse','HEAD');
    await fs.writeFile(policy,'version: 1\nrequire_coverage: true\ncoverage_scope: ["src/**/*.py"]\ndynamic_imports: true\npython_roots: ["src"]\ngroups:\n  domain:\n    paths: ["src/domain/**"]\n  application:\n    paths: ["src/application/**"]\n  infrastructure:\n    paths: ["src/infra/**"]\nrules:\n  application:\n    deny: ["infrastructure"]\n    deny_imports: ["sqlalchemy"]\n    deny_python_sql: true\n');
    const binary=await fs.realpath(process.env.DEVDOCTOR_TEST_BINARY);
    const manifest=path.join(dir,'approved.json');
    await fs.writeFile(manifest,JSON.stringify([{project:await fs.realpath(root),base_commit:base,policy:await fs.realpath(policy),policy_sha256:await core.fileDigest(policy,1024*1024)}]));
    const uri=p=>({scheme:'file',fsPath:p,toString:()=>p});
    const folder={name:'projet-test',uri:uri(root)};
    const commands=new Map(),state=new Map(),problems=new Map(),output=[],warn=[],errors=[],events={};
    let infos=[],options=[],files=[],inputs=[],consent=false,progress=0,clipboard=[];
    const disposable={dispose(){}};
    const event=name=>fn=>{events[name]=fn;return disposable;};
    const vscodeMock={
        workspace:{isTrusted:true,workspaceFolders:[folder],textDocuments:[],getWorkspaceFolder:()=>folder,
            onDidChangeTextDocument:event('edit'),onDidCreateFiles:event('create'),onDidDeleteFiles:event('delete'),onDidRenameFiles:event('rename'),onDidChangeWorkspaceFolders:event('folders')},
        window:{
            createOutputChannel:()=>({appendLine:x=>output.push(x),clear:()=>{output.length=0;},show(){},dispose(){}}),
            showWarningMessage:async(msg,opts)=>{warn.push(msg);if(opts?.modal)return consent?'Enregistrer':undefined;},
            showErrorMessage:async msg=>errors.push(msg),showInformationMessage:async msg=>infos.push(msg),
            showOpenDialog:async()=>[uri(files.shift())],showInputBox:async()=>inputs.shift(),
            withProgress:async(opt,fn)=>{progress++;return fn(null,{isCancellationRequested:false,onCancellationRequested:()=>disposable});}
        },
        env:{clipboard:{writeText:async text=>clipboard.push(text)}},
        commands:{registerCommand:(name,fn)=>{commands.set(name,fn);return disposable;}},
        languages:{createDiagnosticCollection:()=>({clear:()=>problems.clear(),set:(u,v)=>problems.set(u.fsPath,v),dispose(){}})},
        Uri:{file:uri},Range:class {constructor(...args){this.args=args;}},Diagnostic:class {constructor(range,message,severity){Object.assign(this,{range,message,severity});}},
        DiagnosticSeverity:{Error:0,Warning:1},ProgressLocation:{Notification:15}
    };
    const original=Module._load;
    Module._load=function(name,...args){return name==='vscode'?vscodeMock:original.call(this,name,...args);};
    let extension;
    try{extension=require('../extension');}finally{Module._load=original;}
    extension.activate({subscriptions:[],globalState:{get:k=>state.get(k),update:async(k,v)=>{if(v===undefined)state.delete(k);else state.set(k,v);}}});
    assert.equal(commands.size,7);assert.equal(progress,0);
    function pins(){return Promise.all([core.fileDigest(binary,100*1024*1024),core.fileDigest(manifest,1024*1024)]);}
    files=[binary,manifest];inputs=[...await pins()];consent=false;
    await commands.get('devdoctor.configure')();assert.equal(state.size,0);
    files=[binary,manifest];inputs=[...await pins()];consent=true;
    await commands.get('devdoctor.configure')();assert.equal(state.size,1);assert.equal(progress,0);
    await commands.get('devdoctor.review')();assert.equal(progress,1);assert.equal(problems.size,0);assert.match(output.join('\n'),/Aucune nouvelle violation/);
    // Explicit quick control from the same owner approval: no script/test
    // execution, no automatic clipboard copy, no delivery certificate.
    await commands.get('devdoctor.quick')();assert.equal(progress,2);assert.equal(problems.size,0);
    assert.equal(clipboard.length,0);assert.match(output.join('\n'),/CONTRÔLE RAPIDE DES MODIFICATIONS/);
    assert.match(output.join('\n'),/aucune certification de livraison/);
    await commands.get('devdoctor.copyQuick')();assert.equal(clipboard.length,1);
    const cleanQuick=JSON.parse(clipboard[0]);assert.equal(cleanQuick.command,'workflow.quick');
    assert.equal(cleanQuick.result.delivery_certified,false);assert.equal(cleanQuick.status,'pass');
    await commands.get('devdoctor.gateInfo')();assert.equal(progress,2);assert.match(output.join('\n'),/gate MANIFESTE_LIVRAISON SHA256_APPROUVE/);
    events.edit({contentChanges:[{}],document:{uri:uri(path.join(root,'src/application/service.py'))}});
    await commands.get('devdoctor.copyQuick')();assert.equal(clipboard.length,1);assert.match(warn.at(-1),/contrôle rapide actuel/);
    vscodeMock.workspace.textDocuments=[{isDirty:true,uri:uri(path.join(root,'src/application/service.py'))}];
    await commands.get('devdoctor.quick')();assert.equal(progress,2);assert.match(warn.at(-1),/Enregistrez/);
    vscodeMock.workspace.textDocuments=[];
    const stateKey=[...state.keys()][0],stored=state.get(stateKey);
    const legacy={...stored};delete legacy.manifest;delete legacy.manifestSha256;state.set(stateKey,legacy);
    await commands.get('devdoctor.quick')();assert.equal(progress,2);assert.match(warn.at(-1),/approbation Studio/);
    state.set(stateKey,stored);

    const probe=path.join(root,'src/application/probe.py');await fs.writeFile(probe,'import sqlalchemy\nquery = "SELECT id FROM students"\n');
    await commands.get('devdoctor.quick')();assert.equal(progress,3);assert.equal(problems.size,1);
    await commands.get('devdoctor.copyQuick')();assert.equal(clipboard.length,2);
    const failedQuick=JSON.parse(clipboard[1]);assert.equal(failedQuick.status,'failed');assert.equal(failedQuick.result.architecture.new_count,2);
    assert.equal(failedQuick.result.changed_count,1);assert.deepEqual(failedQuick.result.changed_files,['src/application/probe.py']);
    assert.match(output.join('\n'),/Nouvelles violations détectées/);

    await commands.get('devdoctor.review')();assert.equal(progress,4);assert.equal(problems.size,1);
    const found=problems.get(await fs.realpath(probe));assert.equal(found.length,2);assert.deepEqual(new Set(found.map(x=>x.code)),new Set(['ARCH_SQL_FORBIDDEN','ARCH_IMPORT_FORBIDDEN']));
    assert.deepEqual(found.find(x=>x.code==='ARCH_SQL_FORBIDDEN').range.args,[1,0,1,1]);
    assert.match(output.join('\n'),/Nouveaux : 2/);
    events.edit({contentChanges:[{}],document:{uri:uri(probe)}});assert.equal(problems.size,0);assert.equal(progress,4);
    await fs.unlink(probe);
    const dynamic=path.join(root,'src/application/dynamic.py');
    await fs.writeFile(dynamic,'import importlib\nmodule_name = "some.module"\nimportlib.import_module(module_name)\n');
    await commands.get('devdoctor.review')();assert.equal(progress,5);
    const dynamicProblems=problems.get(await fs.realpath(dynamic));assert.equal(dynamicProblems.length,1);
    assert.equal(dynamicProblems[0].severity,vscodeMock.DiagnosticSeverity.Warning);
    assert.equal(dynamicProblems[0].code,'ARCH_DYNAMIC_IMPORT_UNVERIFIABLE');
    assert.match(output.join('\n'),/Avertissements non bloquants : 1/);
    assert.match(warn.at(-1),/limites et avertissements/);
    const unclassified=path.join(root,'src','unknown');await fs.mkdir(unclassified);
    for(let i=0;i<110;i++)await fs.writeFile(path.join(unclassified,'f'+String(i).padStart(3,'0')+'.py'),'name="unclassified"\n');
    await commands.get('devdoctor.review')();assert.equal(progress,6);
    assert.equal(problems.size,101);
    const strict=problems.get(await fs.realpath(path.join(unclassified,'f000.py')));assert.equal(strict[0].severity,vscodeMock.DiagnosticSeverity.Error);
    assert.match(output.join('\n'),/110 fichier\(s\) non classé/);
    assert.match(output.join('\n'),/10 action\(s\) non affichée/);
    assert.match(warn.at(-1),/Livraison à bloquer/);
    // Reload an explicitly approved structural-invalid reference and retain
    // the blocking aggregate rather than turning it into a green review.
    await fs.rm(unclassified,{recursive:true,force:true});
    await fs.mkdir(unclassified);
    for(let i=0;i<5;i++)await fs.writeFile(path.join(unclassified,'f'+i+'.py'),'name="bad"\n');
    git('add','.');git('-c','user.name=Test','-c','user.email=test@example.invalid','-c','commit.gpgsign=false','commit','-qm','strict baseline');
    await fs.writeFile(manifest,JSON.stringify([{project:await fs.realpath(root),base_commit:git('rev-parse','HEAD'),policy:await fs.realpath(policy),policy_sha256:await core.fileDigest(policy,1024*1024)}]));
    files=[binary,manifest];inputs=[...await pins()];consent=true;
    await commands.get('devdoctor.configure')();
    await commands.get('devdoctor.review')();assert.equal(progress,7);assert.equal(problems.size,5);
    assert.match(output.join('\n'),/CONTRÔLE NON TERMINÉ/);
    assert.match(output.join('\n'),/5 fichier\(s\) non classé/);
    assert.match(errors.at(-1),/contrôle bloqué/);
    vscodeMock.workspace.isTrusted=false;
    await commands.get('devdoctor.review')();assert.equal(progress,7);assert.match(errors.at(-1),/confiance/);
    await commands.get('devdoctor.quick')();assert.equal(progress,7);assert.match(errors.at(-1),/confiance/);
    await commands.get('devdoctor.copyQuick')();assert.equal(clipboard.length,2);assert.match(errors.at(-1),/confiance/);
    vscodeMock.workspace.isTrusted=true;
    await commands.get('devdoctor.forget')();assert.equal(state.size,0);assert.equal(progress,7);
});
