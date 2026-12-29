'use strict';
// A fresh Git project, immutable caller and approved policy, no project execution.
const fs=require('node:fs'),path=require('node:path'),os=require('node:os');
const {spawnSync}=require('node:child_process'),assert=require('node:assert/strict');
const hash=b=>require('node:crypto').createHash('sha256').update(b).digest('hex');
const win=process.platform==='win32', home=path.resolve(__dirname,'..');
const bin=path.join(home,win?'devdoctor.exe':'devdoctor'),fr=process.argv[2]!=='en';
const temp=fs.mkdtempSync(path.join(fs.realpathSync.native(os.tmpdir()),'DD-'));
const root=path.join(temp,'test'),policy=path.join(temp,'policy.yaml');
const env={...process.env,GIT_CONFIG_GLOBAL:win?'NUL':'/dev/null',GIT_CONFIG_NOSYSTEM:'1',GIT_TERMINAL_PROMPT:'0'};
for(const key of Object.keys(env)) if(/^GIT_(DIR|WORK_TREE|INDEX_FILE|COMMON_DIR|OBJECT_DIRECTORY|ALTERNATE_OBJECT_DIRECTORIES|CONFIG_COUNT|CONFIG_PARAMETERS)$|^DEVDOCTOR_APPROVED_/.test(key))delete env[key];
const provider=path.join(home,'providers','typescript.js');
if(fs.existsSync(provider))env.DEVDOCTOR_TYPESCRIPT_MODULE=provider;
function run(exe,args,code=0) {
 const p=spawnSync(exe,args,{cwd:root,env,encoding:'utf8',windowsHide:true,timeout:90000});
 if(p.error)throw p.error;
 assert.equal(p.status,code,(p.stdout+p.stderr).slice(0,800));return p.stdout.trim();
}
const git=(...args)=>run('git',['-c','core.autocrlf=false','-c','core.hooksPath='+path.join(temp,'no-hooks'),'-c','user.name=Demo','-c','user.email=test@example.invalid','-c','commit.gpgsign=false',...args]);
try{
 fs.mkdirSync(path.join(root,'src'),{recursive:true});
 const caller=path.join(root,'src','read.ts'),fn=path.join(root,'src','helper.ts');
 const source='import {execute} from "./helper";\nexecute(db.payment);\n';
 const helper=body=>'export function execute(client:any){return client'+(body.startsWith('[')?'':'.')+body+';}\n';
 const rules='version: 1\nrequire_coverage: true\ntypescript_ast: true\ncoverage_scope: ["src/*.ts"]\ngroups:\n  read:\n    paths: ["src/*.ts"]\nrules:\n  read:\n    read_only_typescript_clients: ["db"]\n';
 fs.writeFileSync(policy,rules); fs.writeFileSync(caller,source);fs.writeFileSync(fn,helper('findMany()'));
 git('init','--template=','-q');git('add','.');git('commit','-qm','demo');
 const base=git('rev-parse','HEAD');
 for(const [body,expected] of [['findMany()'],['update({})','ARCH_TS_CQRS_WRITE'],['[method]()','ARCH_TS_UNVERIFIED'],['findMany()']]){
  fs.writeFileSync(fn,helper(body));
  const args=['--project',root,'--base',base,'architecture','review',policy,hash(rules)];
  const report=run(bin,['--lang',fr?'fr':'en',...args],expected?10:0);
  if(expected){assert.ok(report.includes(expected)&&report.includes('src/read.ts'),report);console.log(report);}
  const parsed=JSON.parse(run(bin,['--format','agent-json',...args],expected?10:0));
  assert.deepEqual(parsed.result.actions.map(a=>a.code),expected?[expected]:[]);
  assert.equal(fs.readFileSync(caller,'utf8'),source);
  console.log(body,expected||'OK');
 }
 assert.equal(git('status','--porcelain'),'');
 console.log(fr?'Contrôle entre fichiers réussi. Projet temporaire restauré.':'Cross-file check passed. Temporary project restored.');
}finally{fs.rmSync(temp,{recursive:true,force:true,maxRetries:4});}
