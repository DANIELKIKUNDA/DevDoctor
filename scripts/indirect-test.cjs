'use strict';
const assert=require('node:assert/strict');
const fs=require('node:fs');
const {spawnSync}=require('node:child_process');
const parser=fs.readFileSync(__dirname+'/../internal/architecture/typescript_ast.cjs','utf8');
const cases=[
 ['function change(x){x.save()} change(db.invoice)',1],
 ['function f(x){x.update({})} const g=y=>f(y); g(db.payment)',1],
 ['const table=x=>x.bill; table(db).deleteMany()',1],
 ['const k="up"+"date"; db.bill[k]({})',1],
 ['const f=(x)=>x(); f(db.user.delete)',1],
 ['const query=(c,s)=>c.query(s); query(db,"DELETE FROM t")',1],
 ['db.query("WITH a AS (DELETE FROM t RETURNING id) SELECT id FROM a")',1],
 ['db.query("SELECT 1; /* comment */ UPDATE t SET amount=5")',1],
 ['db.query("select * from x FOR NO KEY UPDATE")',1],
 ['db.query("SELECT nextval(1)")',1],
 ['db.execute("MERGE INTO invoices USING payments ON false")',1],
 ['db.query("SELECT a INTO backup FROM t")',1],
 ['const q="DELE"+"TE FROM t"; db.raw(q)',1],
 ['db.$queryRaw`DELETE FROM fees`',1],
 ['db.query(dynamic)',0,1],
 ['db.user[method](data)',0,1],
 ['db.query("CALL unknown()")',0,1],
 ['db.query("SELECT 1 /* missing")',0,1],
 ['const f=x=>x.findMany();f(db.user);f(other)',0],
 ['const f=x=>x.update();f(other)',0],
 ['db.query("SELECT \'UPDATE x\', $$DELETE FROM t$$, updated_at FROM t /* DROP TABLE z */")',0],
 ['db.query("SELECT 1 -- DELETE FROM t")',0],
 ['db.query("WITH totals AS (SELECT id FROM fees) SELECT * FROM totals")',0],
 ['db.query("SELECT \\"delete\\", created_at FROM xyz WHERE id=$1",[n])',0],
 ['const f=x=>f(x); f(db)',0],
 ['class A {read(){const f=(client)=>client.invoice.upsert({});f(this.prisma)}}',1],
 ['db.query("SELECT 1 /* nested /* DELETE */ DROP */")',0],
 ['function sum(a,b){return a+b}; sum(2,3)',0]
];
const sources={},effect_rules={};
cases.forEach(([code],i)=>{sources[i+'.ts']=Buffer.from(code).toString('base64');effect_rules[i+'.ts']={clients:['db','this.prisma']};});
const p=spawnSync(process.execPath,['-e',parser,process.env.DEVDOCTOR_TYPESCRIPT_MODULE],{input:JSON.stringify({sources,effect_rules}),encoding:'utf8',timeout:20000});
assert.equal(p.status,0,p.stderr);
const out=JSON.parse(p.stdout);
cases.forEach(([code,w,u=0],i)=>{
 const r=out[i+'.ts'];assert.ok(!r.error,r.error+' '+code);
 assert.deepEqual(r.effects.map(x=>x.code).sort(),[...Array(w).fill('ARCH_TS_CQRS_WRITE'),...Array(u).fill('ARCH_TS_UNVERIFIED')],code);
 assert.ok(!JSON.stringify(r).includes('FROM t'));
});
console.log('Local calls and SQL:',cases.length,'passed');
