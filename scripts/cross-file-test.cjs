'use strict';
// Exercise the embedded parser exactly like the CLI. No project files on disk.
const fs=require('node:fs'),assert=require('node:assert/strict');
const {spawnSync}=require('node:child_process');
const parser=fs.readFileSync(__dirname+'/../internal/architecture/typescript_ast.cjs','utf8');
const W='ARCH_TS_CQRS_WRITE', U='ARCH_TS_UNVERIFIED';
const write='export const change=(c:any)=>c.update({});';
const read='export const change=(c:any)=>c.findMany();';
const caller='import {change} from "./helper";\nchange(db.payment)';
const cases=[
 [caller,write,W],
 [caller,read],
 [caller, 'export function change(c:any){c.save()} ',W],
 [caller, 'export function change(c:any){c[method]()} ',U],
 [caller, 'export function change(c:any){c.query("DELETE FROM bills")} ',W],
 [caller, 'export function change(c:any){c.query("SELECT 1")} '],
 [caller, 'export function change(c:any){c.query(sql)} ',U],
 ['import {change as act} from "./helper.js";\nconst a=act; a(db.payment)',write,W],
 ['import act from "./helper";\nact(db.payment)','export default function act(c:any){c.deleteMany()}',W],
 ['import act from "./helper";\nact(db.payment)','export default (c:any)=>c.create({})',W],
 ['import * as h from "./helper";\nh.change(db.payment)',write,W],
 ['import * as h from "./helper";\nh["change"](db.payment)',write,W],
 ['import * as h from "./helper";\nh[k](db.payment)',write,U],
 ['import {change} from "./helper";\nchange(other)',write],
 ['import {change} from "./helper";\nfunction local(change){change(db.payment)}',write],
 [caller,'export {change} from "./sub";',W,{'sub/index.ts':write}],
 [caller,'export * from "./sub";',W,{'sub.ts':write}],
 [caller,'import {change as step} from "./sub"; export function change(c){step(c)}',W,{'sub.ts':write}],
 [caller,'import {change as step} from "./sub"; export function change(c){step(c)}',undefined,{'sub.ts':read}],
 ['import {change} from "./helper";\nchange(db).invoice.update({})','export const change=c=>c;',W],
 ['import {change} from "./helper";\nchange(db,"DELETE FROM t")','export const change=(c,s)=>c.query(s)',W],
 ['import {change} from "./helper";\nchange(db,"SELECT 1")','export const change=(c,s)=>c.query(s)'],
 ['import {change} from "./helper";\nchange()','export function change(){db.invoice.save()}',W],
 ['import {change} from "./helper";\nclass A {read(){change(this.prisma.invoice)}}',write,W],
 ['import {change} from "./missing";\nchange(db)',write,U],
 [caller,'export const somethingElse=42;',U],
 [caller,write,U,{'helper.js':read}],
 [caller,'export {change} from "./sub"',U,{'sub.ts':'export {change} from "./helper"'}],
 ['import {change} from "../outside";\nchange(db.payment)',write,U],
 ['import {change} from "external";\nchange(db.payment)',write],
 ['const h=await import("./helper");\nh.change(db)',write,U],
 ['const h=require("./helper");\nh.change(db)',write,U],
 ['import {change} from "@lib/helper";\nchange(db.payment)',write,W],
 [caller,'throw new Error("should never run"); '+read],
 [caller,'export function change(c){const k="up"+"date";c[k]({})}',W],
];
const sources={}, effect_rules={}, aliases={};
for (const [i,[src,helper,,extras]] of cases.entries()){
 const folder='suite'+i+'/';
 const name=folder+'read.ts';
 aliases['@lib'+i+'/']=folder;
 for (const [path,code] of Object.entries({'read.ts':src.replace('@lib/','@lib'+i+'/'),'helper.ts':helper,...extras}))
   sources[folder+path]=Buffer.from(code).toString('base64');
 effect_rules[name]={clients:['db','this.prisma']};
}
function scan(sources){
 const p=spawnSync(process.execPath,['-e',parser,process.env.DEVDOCTOR_TYPESCRIPT_MODULE],
  {input:JSON.stringify({sources,effect_rules,aliases}),encoding:'utf8',timeout:20000});
 assert.equal(p.status,0,p.stderr);
 const result=JSON.parse(p.stdout);
 for (const item of Object.values(result)) assert.ok(!item.error,item.error);
 return result;
}
const result=scan(sources);
const reversed=scan(Object.fromEntries(Object.entries(sources).reverse()));
assert.deepEqual(result,reversed);
for(const [i,[src,helper,expected]] of cases.entries()){
 const item=result['suite'+i+'/read.ts'];
 assert.deepEqual(item.effects.map(e=>[e.code,e.line]),expected?[[expected,2]]:[],i+' '+src+' '+helper);
 assert.ok(!JSON.stringify(item.effects).includes('DELETE FROM'));
}
console.log('Cross-file checks:',cases.length,'passed in both input orders');
