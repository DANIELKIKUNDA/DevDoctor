// Read component syntax only. Do not compile or evaluate the scripts.
const {parse:vue}=require("./node_modules/@vue/compiler-sfc/dist/compiler-sfc.esm-browser.js")
const {parse:svelte}=require("./node_modules/svelte/compiler/index.js")
module.exports=function extract(source,name) {
 const blocks=[]
 const push=(start,end,lang,src)=>{
  if(src||!["js","ts","tsx","jsx","javascript","typescript"].includes(lang))throw Error("unsupported script attributes")
  blocks.push({start,end,lang})
 }
 if(/\.vue$/i.test(name)){
  const {descriptor,errors}=vue(source,{filename:name,sourceMap:false,ignoreEmpty:false})
  if(errors.length)throw Error("Vue syntax error")
  for(const b of [descriptor.script,descriptor.scriptSetup]){
   if(b)push(b.loc.start.offset,b.loc.end.offset,b.lang||"js","src" in b.attrs)
  }
 }else{
  const tree=svelte(source,{modern:true})
  for(const b of [tree.module,tree.instance]){
   if(!b)continue
   const attrs=b.attributes||[]
   const lang=attrs.find(a=>a.name==="lang")
   push(b.content.start,b.content.end,lang?lang.value?.[0]?.data:"js",attrs.some(a=>a.name==="src"))
  }
 }
 // Preserve original line breaks, including CRLF, and separate adjacent blocks.
 const blank=text=>text.replace(/[^\r\n\u2028\u2029]/g," ")
 let cursor=0,text="",lang="js"
 for(const b of blocks.sort((a,b)=>a.start-b.start)){
  if(cursor&&b.lang!==lang)throw Error("mixed script dialects")
  lang=b.lang
  text+=blank(source.slice(cursor,b.start))+(cursor?";":"")+source.slice(b.start,b.end)
  cursor=b.end
 }
 return {text, lang}
}
