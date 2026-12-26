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
    await fs.writeFile(policy,'version: 1\nrequire_coverage: true\npython_roots: ["src"]\ngroups:\n  domain:\n    paths: ["src/domain/**"]\n  application:\n    paths: ["src/application/**"]\n  infrastructure:\n    paths: ["src/infra/**"]\nrules:\n  application:\n    deny: ["infrastructure"]\n    deny_imports: ["sqlalchemy"]\n    deny_python_sql: true\n');
    const binary=await fs.realpath(process.env.DEVDOCTOR_TEST_BINARY);
    const manifest=path.join(dir,'approved.json');
    await fs.writeFile(manifest,JSON.stringify([{project:await fs.realpath(root),base_commit:base,policy:await fs.realpath(policy),policy_sha256:await core.fileDigest(policy,1024*1024)}]));
    const uri=p=>({scheme:'file',fsPath:p,toString:()=>p});
    const folder={name:'projet-test',uri:uri(root)};
    const commands=new Map(),state=new Map(),problems=new Map(),output=[],warn=[],errors=[],events={};
    let infos=[],options=[],files=[],inputs=[],consent=false,progress=0;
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
        commands:{registerCommand:(name,fn)=>{commands.set(name,fn);return disposable;}},
        languages:{createDiagnosticCollection:()=>({clear:()=>problems.clear(),set:(u,v)=>problems.set(u.fsPath,v),dispose(){}})},
        Uri:{file:uri},Range:class {constructor(...args){this.args=args;}},Diagnostic:class {constructor(range,message,severity){Object.assign(this,{range,message,severity});}},
        DiagnosticSeverity:{Error:0},ProgressLocation:{Notification:15}
    };
    const original=Module._load;
    Module._load=function(name,...args){return name==='vscode'?vscodeMock:original.call(this,name,...args);};
    let extension;
    try{extension=require('../extension');}finally{Module._load=original;}
    extension.activate({subscriptions:[],globalState:{get:k=>state.get(k),update:async(k,v)=>{if(v===undefined)state.delete(k);else state.set(k,v);}}});
    assert.equal(commands.size,4);assert.equal(progress,0);
    function pins(){return Promise.all([core.fileDigest(binary,100*1024*1024),core.fileDigest(manifest,1024*1024)]);}
    files=[binary,manifest];inputs=[...await pins()];consent=false;
    await commands.get('devdoctor.configure')();assert.equal(state.size,0);
    files=[binary,manifest];inputs=[...await pins()];consent=true;
    await commands.get('devdoctor.configure')();assert.equal(state.size,1);assert.equal(progress,0);
    await commands.get('devdoctor.review')();assert.equal(progress,1);assert.equal(problems.size,0);assert.match(output.join('\n'),/Aucune nouvelle violation/);
    const probe=path.join(root,'src/application/probe.py');await fs.writeFile(probe,'import sqlalchemy\nquery = "SELECT id FROM students"\n');
    await commands.get('devdoctor.review')();assert.equal(progress,2);assert.equal(problems.size,1);
    const found=problems.get(await fs.realpath(probe));assert.equal(found.length,2);assert.deepEqual(new Set(found.map(x=>x.code)),new Set(['ARCH_SQL_FORBIDDEN','ARCH_IMPORT_FORBIDDEN']));
    assert.deepEqual(found.find(x=>x.code==='ARCH_SQL_FORBIDDEN').range.args,[1,0,1,1]);
    assert.match(output.join('\n'),/Nouveaux : 2/);
    events.edit({contentChanges:[{}],document:{uri:uri(probe)}});assert.equal(problems.size,0);assert.equal(progress,2);
    vscodeMock.workspace.isTrusted=false;
    await commands.get('devdoctor.review')();assert.equal(progress,2);assert.match(errors.at(-1),/confiance/);
    vscodeMock.workspace.isTrusted=true;
    await commands.get('devdoctor.forget')();assert.equal(state.size,0);assert.equal(progress,2);
});
