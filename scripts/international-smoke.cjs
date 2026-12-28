'use strict';
// Run only against a temporary local Git repository. No project module is loaded.
const fs=require('node:fs'), path=require('node:path'), os=require('node:os');
const {spawnSync}=require('node:child_process'), assert=require('node:assert/strict');
const sha=b=>require('node:crypto').createHash('sha256').update(b).digest('hex');
const win=process.platform==='win32', program=win?'devdoctor.exe':'devdoctor';
const home=path.resolve(__dirname,'..');
const bin=path.join(home,program);
const provider=path.join(home,'providers','typescript.js');
const lang=process.argv[2]||'en';
assert.ok(['fr','en'].includes(lang),'fr | en');
const fr=lang==='fr';
const outer=fs.mkdtempSync(path.join(fs.realpathSync.native(os.tmpdir()),'DevDoctor-'));
const root=path.join(outer,'Demo'), policy=path.join(outer,'policy.yaml');
const env={...process.env,DEVDOCTOR_LANG:lang,GIT_CONFIG_GLOBAL:win?'NUL':'/dev/null',GIT_CONFIG_NOSYSTEM:'1',GIT_TERMINAL_PROMPT:'0'};
if(fs.existsSync(provider))env.DEVDOCTOR_TYPESCRIPT_MODULE=provider;
for(const name of ['GIT_DIR','GIT_WORK_TREE','GIT_INDEX_FILE','GIT_OBJECT_DIRECTORY','GIT_COMMON_DIR','GIT_ALTERNATE_OBJECT_DIRECTORIES','GIT_CONFIG_COUNT','GIT_CONFIG_PARAMETERS','DEVDOCTOR_APPROVED_BASE','DEVDOCTOR_APPROVED_POLICY','DEVDOCTOR_APPROVED_POLICY_SHA256'])delete env[name];
function run(command,args,code=0){
 const p=spawnSync(command,args,{cwd:root,env,windowsHide:true,timeout:90000,encoding:'utf8'});
 if(p.error)throw p.error;
 assert.equal(p.status,code,(p.stderr+p.stdout).slice(0,640));
 return p.stdout.trim();
}
const git=(...args)=>run('git',['-c','core.autocrlf=false','-c','core.hooksPath='+path.join(outer,'no-hooks'),'-c','user.name=DevDoctor','-c','user.email=test@example.invalid','-c','commit.gpgsign=false',...args]);
try{
 fs.mkdirSync(path.join(root,'src'),{recursive:true});
 const source=path.join(root,'src','read.ts');
 const clean='export const balance = (due:number, paid:number) => due - paid;\n';
 fs.writeFileSync(source,clean);
 const rules=`version: 1
require_coverage: true
typescript_ast: true
coverage_scope: ["src/*.ts"]
groups:
  read:
    paths: ["src/*.ts"]
rules:
  read:
    read_only_typescript_clients: ["db"]
    deny_typescript_clock: true
    deny_typescript_random: true
    deny_typescript_environment: true
`;
 fs.writeFileSync(policy,rules);
 git('init','--template=','-q');git('add','.');git('commit','-qm','demo');
 const base=git('rev-parse','HEAD');
 const review=(extra=[],code=0,mode='review',digest=sha(rules))=>run(bin,[...extra,'--project',root,'--base',base,'architecture',mode,policy,digest],code);
 const json=['--format','agent-json'];
 const first=review();
 assert.ok(first.includes(fr?"Contrôle d'architecture":"Architecture review"));
 console.log(fr?'1. Référence saine vérifiée.':'1. Clean reference checked.');
 fs.writeFileSync(source,clean+'db.payment.update({});\nDate.now();\nMath.random();\nprocess.env.CURRENCY;\n');
 const expected=['ARCH_TS_CQRS_WRITE','ARCH_TS_CLOCK','ARCH_TS_RANDOM','ARCH_TS_ENV'].sort();
 const human=review([],10);
 console.log(human);
 for(const k of expected)assert.ok(human.includes(k),k);
 const other=review(['--lang',fr?'en':'fr'],10);
 assert.ok(other.includes(fr?'BLOCKED':'BLOQUÉE'));
 const a=JSON.parse(review([...json,'--lang=fr'],10));
 const b=JSON.parse(review([...json,'--lang=en'],10));
 assert.deepEqual(a,b);assert.equal(a.exit_code,10);
 assert.deepEqual(a.result.actions.map(x=>x.code).sort(),expected);
 assert.equal(JSON.parse(review(json,10,'delta')).result.new.length,4);
 assert.equal(JSON.parse(review(json,3,'review','0'.repeat(64))).error.details.diagnostic_code,'ARCH_POLICY_DIGEST_MISMATCH');
 fs.writeFileSync(source,clean);
 assert.equal(JSON.parse(review(json)).result.new_count,0);
 assert.equal(git('status','--porcelain'),'');
 assert.equal(sha(fs.readFileSync(policy)),sha(rules));
 console.log(fr?'2. Quatre écarts détectés. Le JSON français et anglais est identique. Empreinte incorrecte refusée.':'2. Four violations detected. Identical JSON in both languages. Wrong policy digest rejected.');
 console.log(fr?'3. Fichier restauré. Contrôle statique réussi. Aucun test du calcul exécuté.':'3. File restored. Static checks passed. The calculation was not tested.');
}finally{fs.rmSync(outer,{recursive:true,force:true,maxRetries:5});}
