'use strict';
const assert=require('node:assert/strict'),fs=require('node:fs'),os=require('node:os'),path=require('node:path');
const {spawnSync}=require('node:child_process');
const tmp=fs.mkdtempSync(path.join(os.tmpdir(),'dd-check-'));
const bin=path.resolve(__dirname,'..',process.platform==='win32'?'devdoctor.exe':'devdoctor');
const contract=path.join(tmp,'expected.json'),observations=path.join(tmp,'observed.json');
const lang=process.argv[2]||'fr';
const fr=lang==='fr';
try{
 const expected={balance:60,cross_school:false,duplicate_receipts:1};
 const bytes=JSON.stringify(expected);
 fs.writeFileSync(contract,bytes);
 const pin=require('node:crypto').createHash('sha256').update(bytes).digest('hex');
 function run(data,digest=pin){
   fs.writeFileSync(observations,typeof data==='string'?data:JSON.stringify(data));
   const p=spawnSync(bin,['--lang',lang,'--format','agent-json','audit','expected',contract,digest,observations],{cwd:tmp,encoding:'utf8',timeout:20000});
   assert.ok(p.stdout,p.stderr);const r=JSON.parse(p.stdout);
   assert.equal(r.exit_code,p.status);assert.equal(r.project_executed,false);
   return r;
 }
 const calculate=(a,b,bug)=>bug?a+b:a-b;
 const read=(owner,requester,bug)=>bug||owner===requester;
 const count=(ids,bug)=>bug?ids.length:new Set(ids).size;
 for(const fault of ['none','balance','cross_school','duplicate_receipts','missing','restored']){
   const result={balance:calculate(100,40,fault==='balance'),cross_school:read('A','B',fault==='cross_school'),duplicate_receipts:count(['D1','D1'],fault==='duplicate_receipts')};
   if(fault==='missing')delete result.cross_school;
   const r=run(result),pass=['none','restored'].includes(fault);
   assert.equal(r.status,pass?'pass':'failed');assert.deepEqual(r.different_or_missing,pass?[]:[fault==='missing'?'cross_school':fault]);
   console.log(fr?'Solde attendu 60 USD, obtenu':'Expected balance USD 60, actual',result.balance,'|',fr?'Scénario en défaut ou absent':'Failed or missing scenario',r.different_or_missing.join(', ')||'—');
 }
 for(const arg of [[expected,'0'.repeat(64)],['{"balance":60,"balance":140}'],[{...expected,extra:3}],['invalid']])assert.equal(run(...arg).status,'error');
 assert.equal(run({...expected,balance:'60'}).status,'failed');
 assert.equal(run({...expected,balance:60.01}).status,'failed');
 console.log(fr?'Essais métier réussis sur des fonctions fictives. Aucune application réelle exécutée.':'Business checks passed on fictional functions. No real application was executed.');
}finally{fs.rmSync(tmp,{recursive:true,force:true});}
