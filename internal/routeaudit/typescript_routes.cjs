// Static TypeScript AST inspection. Only the separately trusted parser is
// required. No candidate module, package.json, config or imports are executed.
const fs = require("node:fs");
const {createHash}=require("node:crypto");
const ts = require(process.argv[1]);
const sources = JSON.parse(fs.readFileSync(0,"utf8"));
const result = Object.create(null);
const methods = new Set(["get","post","put","patch","delete","head","options","trace","connect"]);

function scan(file,item){
  const sf=ts.createSourceFile(file,Buffer.from(item.data,"base64").toString("utf8"),ts.ScriptTarget.Latest,true,item.script_kind==="ts"?ts.ScriptKind.TS:item.script_kind==="js"?ts.ScriptKind.JS:undefined);
  if(sf.parseDiagnostics?.length)return {error:true};
  const out={nodes:[],declarations:[],mounts:[],calls:[],traces:[],unresolved:[],unsupported:[]};
  const all=[];
  function walk(n){all.push(n);ts.forEachChild(n,walk)}
  walk(sf);
  const ln=n=>sf.getLineAndCharacterOfPosition(n.getStart(sf)).line+1;
  const note=(n,code,message,unsupported=false)=>out[unsupported?"unsupported":"unresolved"].push({line:ln(n),code,message});
  const unwrap=n=>{while(n&&(ts.isParenthesizedExpression(n)||ts.isAsExpression(n)||ts.isNonNullExpression(n)||ts.isTypeAssertionExpression(n)))n=n.expression;return n};
  const id=n=>n&&ts.isIdentifier(n)?n.text:"";
  const literal=n=>n&&(ts.isStringLiteral(n)||ts.isNoSubstitutionTemplateLiteral(n))?n.text:null;
  const prop=n=>n&&ts.isPropertyAccessExpression(n)?n.name.text:"";
  const pname=n=>n&&(ts.isIdentifier(n)||ts.isStringLiteral(n))?n.text:"";
  const imported=new Map(), vars=new Map(), funcs=new Map(), duplicate=new Set();
  const unique=(m,k,v)=>{if(!k)return;if(m.has(k)){duplicate.add(k)}else m.set(k,v)};
  // Deliberately only unambiguous same-file names; no module execution or
  // guessing based solely on a variable named "api", "router" or "request".
  for(const n of all){
    if(ts.isImportDeclaration(n)&&n.importClause&&ts.isStringLiteral(n.moduleSpecifier)){
      const m=n.moduleSpecifier.text, c=n.importClause;
      if(c.name)unique(imported,c.name.text,{module:m,symbol:"default"});
      if(c.namedBindings&&ts.isNamedImports(c.namedBindings))for(const x of c.namedBindings.elements)unique(imported,x.name.text,{module:m,symbol:(x.propertyName||x.name).text});
      if(c.namedBindings&&ts.isNamespaceImport(c.namedBindings))unique(imported,c.namedBindings.name.text,{module:m,symbol:"*"});
    }else if(ts.isVariableDeclaration(n)&&id(n.name)){
      const k=id(n.name),v=unwrap(n.initializer);
      unique(vars,k,v);
      if(v&&ts.isCallExpression(v)&&id(v.expression)==="require"&&literal(v.arguments[0])!==null)unique(imported,k,{module:literal(v.arguments[0]),symbol:"default"});
      if(v&&(ts.isArrowFunction(v)||ts.isFunctionExpression(v)))unique(funcs,k,v);
    }else if(ts.isFunctionDeclaration(n)&&n.name){unique(funcs,n.name.text,n)}
  }
  for(const k of duplicate){imported.delete(k);vars.delete(k);funcs.delete(k)}
  const getImport=k=>imported.get(k);
  const packageName=n=>{
    if(!n)return "";
    if(ts.isIdentifier(n))return getImport(n.text)?.module||"";
    return "";
  };
  const instances=new Map(), exports=new Map();
  const putExport=(k,v)=>{if(k&&v){if(!exports.has(k))exports.set(k,[]);exports.get(k).push(v)}};
  function fixed(n,depth=0){
    n=unwrap(n);if(!n||depth>5)return null;
    const l=literal(n);if(l!==null)return l;
    if(ts.isIdentifier(n)&&vars.has(n.text)&&!duplicate.has(n.text))return fixed(vars.get(n.text),depth+1);
    if(ts.isBinaryExpression(n)&&n.operatorToken.kind===ts.SyntaxKind.PlusToken){
      const a=fixed(n.left,depth+1),b=fixed(n.right,depth+1);return a!==null&&b!==null?a+b:null;
    }
    return null;
  }
  function routeInstance(n,k){
    if(!n||!ts.isCallExpression(n))return null;
    const fn=n.expression, imp=getImport(id(fn));
    if(imp&&["express","fastify"].includes(imp.module)){
      const kind=imp.module==="express"&&imp.symbol==="Router"?"router":"app";
      return {kind,framework:imp.module};
    }
    if(ts.isPropertyAccessExpression(fn)&&fn.name.text==="Router"&&packageName(fn.expression)==="express")return {kind:"router",framework:"express"};
    return null;
  }
  function objectShape(body){
    if(!body)return "";
    const fields=new Map(), ids=[];
    function visit(v,k,depth){
      if(depth>8||fields.size>=256||fields.has(k))return false;
      v=unwrap(v);
      if(ts.isObjectLiteralExpression(v)){
        if(v.properties.length>64)return false;
        fields.set(k,"object");
        for(const p of v.properties){
          if(!ts.isPropertyAssignment(p))return false;
          const key=pname(p.name);
          if(!/^[A-Za-z_][A-Za-z_0-9]{0,63}$/.test(key)||key==="__proto__"||key==="toJSON")return false;
          if(!visit(p.initializer,k==="$"?key:k+"."+key,depth+1))return false;
        }
      }else if(ts.isArrayLiteralExpression(v)){
        if(v.elements.length>64)return false;
        fields.set(k,"array");
        for(let i=0;i<v.elements.length;i++)if(ts.isSpreadElement(v.elements[i])||!visit(v.elements[i],k+"["+i+"]",depth+1))return false;
      }else{
        const num=ts.isNumericLiteral(v)?v:ts.isPrefixUnaryExpression(v)&&v.operator===ts.SyntaxKind.MinusToken&&ts.isNumericLiteral(v.operand)?v.operand:null;
        let raw;
        if(num){
          const value=Number(num.text)*(v===num?1:-1);
          if(Number.isFinite(value)&&Math.abs(value)<=Number.MAX_SAFE_INTEGER){
            raw=Buffer.alloc(9);raw[0]=110;raw.writeDoubleBE(value||0,1);
          }
        }else if(literal(v)!==null)raw="s"+literal(v);
        else if(v.kind===ts.SyntaxKind.TrueKeyword)raw="true";
        else if(v.kind===ts.SyntaxKind.FalseKeyword)raw="false";
        else if(v.kind===ts.SyntaxKind.NullKeyword)raw="null";
        if(raw!==undefined)ids.push("@"+k+":"+createHash("sha256").update(raw).digest("hex"));
        fields.set(k,num?(Number.isInteger(Number(num.text))?"integer":"number"):literal(v)!==null?"string":[ts.SyntaxKind.TrueKeyword,ts.SyntaxKind.FalseKeyword].includes(v.kind)?"boolean":v.kind===ts.SyntaxKind.NullKeyword?"null":"?");
      }
      return true;
    }
    if(!visit(body,"$",0)||fields.get("$")==="?")return "";
    return Array.from(fields,([k,v])=>k+":"+v).concat(ids).join(" ");
  }
  function responseInfo(owner,n){
    const handler=n.arguments[n.arguments.length-1];
    if(!handler||(!ts.isArrowFunction(handler)&&!ts.isFunctionExpression(handler)))return {};
    let body=handler.body;
    if(ts.isBlock(body)){
      if(body.statements.length!==1)return {};
      const st=body.statements[0];
      if(!ts.isReturnStatement(st)&&!ts.isExpressionStatement(st))return {};
      body=st.expression;
    }
    if(!body)return {};
    body=unwrap(body);
    if(ts.isCallExpression(body)&&ts.isPropertyAccessExpression(body.expression)&&body.arguments.length===1&&
       ["send","json"].includes(body.expression.name.text)&&handler.parameters.length>1){
      let recv=body.expression.expression,status="";
      if(ts.isCallExpression(recv)&&ts.isPropertyAccessExpression(recv.expression)&&["status","code"].includes(recv.expression.name.text)&&recv.arguments.length===1){
        const v=recv.arguments[0];
        if(ts.isNumericLiteral(v)&&/^[1-5][0-9]{2}$/.test(v.text))status=v.text;
        recv=recv.expression.expression;
      }
      if(id(recv)&&id(recv)===id(handler.parameters[1].name))return {response_shape:objectShape(body.arguments[0]),status};
    }
    return owner.framework==="fastify"?{response_shape:objectShape(body)}:{};
  }
  if(item.backend){
    for(const n of all){
      if(!ts.isVariableDeclaration(n)||!id(n.name)||duplicate.has(id(n.name)))continue;
      const k=id(n.name),r=routeInstance(unwrap(n.initializer),k);
      if(!r)continue;
      const g={id:file+":"+ln(n)+":"+k,name:k,line:ln(n),framework:r.framework,kind:r.kind,prefix:"",known:true,exports:[]};
      instances.set(k,g);out.nodes.push(g);
      // Exported const.
      const statement=n.parent?.parent;
      if(statement?.modifiers?.some(m=>m.kind===ts.SyntaxKind.ExportKeyword))putExport(k,k);
    }
    for(const n of all){
      if(ts.isExportAssignment(n)){if(id(n.expression))putExport("default",id(n.expression))}
      else if(ts.isExportDeclaration(n)&&!n.moduleSpecifier&&n.exportClause&&ts.isNamedExports(n.exportClause)){
        for(const e of n.exportClause.elements)putExport(e.name.text,(e.propertyName||e.name).text);
      }else if(ts.isBinaryExpression(n)&&n.operatorToken.kind===ts.SyntaxKind.EqualsToken){
        if(ts.isPropertyAccessExpression(n.left)&&id(n.left.expression)==="module"&&n.left.name.text==="exports")putExport("default",id(n.right));
        if(ts.isPropertyAccessExpression(n.left)&&id(n.left.expression)==="exports")putExport(n.left.name.text,id(n.right));
      }
    }
    for(const [key,list] of exports)if(list.length===1&&instances.has(list[0]))instances.get(list[0]).exports.push(key);
    const emit=(owner,n,method,pathExpr)=>{
      const p=fixed(pathExpr);
      out.declarations.push({...responseInfo(owner,n),instance:owner.id,method:method.toUpperCase(),path:p||"",known:p!==null,line:ln(n)});
    };
    const member=(obj,k)=>obj&&ts.isObjectLiteralExpression(obj)?obj.properties.find(x=>ts.isPropertyAssignment(x)&&pname(x.name)===k)?.initializer:undefined;
    for(const n of all){
      if(!ts.isCallExpression(n)||!ts.isPropertyAccessExpression(n.expression))continue;
      const f=n.expression,owner=instances.get(id(f.expression)),method=f.name.text;
      if(!owner){
        if(id(f.expression)==="ipcMain"&&method==="handle")note(n,"IPC_UNSUPPORTED","Canal IPC Electron hors audit HTTP.",true);
        continue;
      }
      if(methods.has(method)&&n.arguments.length>=2){emit(owner,n,method,n.arguments[0]);continue}
      if(method==="route"&&owner.framework==="fastify"){
        const o=unwrap(n.arguments[0]),m=member(o,"method"),u=member(o,"url");
        const vals=m&&ts.isArrayLiteralExpression(m)?m.elements.map(x=>fixed(x)):[fixed(m)];
        if(vals.every(x=>x&&methods.has(x.toLowerCase()))){for(const x of vals)emit(owner,n,x,u)}
        else note(n,"METHOD_DYNAMIC","Méthodes Fastify calculées ou non vérifiables.");
        continue;
      }
      if(method==="use"&&owner.framework==="express"){
        let prefix="",start=0;
        if(n.arguments.length>1&&fixed(n.arguments[0])!==null){prefix=fixed(n.arguments[0]);start=1}
        else if(n.arguments.length>1&&!id(n.arguments[0])){
          // Dynamic first argument is only relevant if a router is passed.
          prefix=null;start=1;
        }
        for(const a of n.arguments.slice(start)){
          const k=id(a),child=instances.get(k),imp=getImport(k);
          if(!child&&!(imp&&imp.module.startsWith(".")&&a===n.arguments[n.arguments.length-1]))continue;
          const mount={parent:owner.id,prefix:prefix||"",known:prefix!==null,line:ln(n),language:"javascript"};
          if(child)mount.child=child.id;else{mount.module=imp.module;mount.symbol=imp.symbol}
          // A path identifier followed by router is ambiguous unless fixed.
          if(start===0&&n.arguments.length>1&&n.arguments[0]!==a&&!getImport(id(n.arguments[0]))&&!instances.has(id(n.arguments[0])))mount.known=false;
          out.mounts.push(mount);
        }
      }else if(method==="register"&&owner.framework==="fastify"){
        const k=id(n.arguments[0]),child=instances.get(k),imp=getImport(k);
        const option=unwrap(n.arguments[1]);const p=member(option,"prefix");
        if(child){out.mounts.push({parent:owner.id,child:child.id,prefix:p?fixed(p)||"":"",known:!p||fixed(p)!==null,line:ln(n),language:"javascript"})}
        else {
          note(n,"FASTIFY_PLUGIN_UNRESOLVED","Plugin Fastify non résolu statiquement ; préfixe ou routes possibles inconnus.");
        }
      }
    }
  }

  if(item.frontend){
    // Candidate functions with unique names; derive simple forwarding wrappers
    // from calls to fetch, never from their names alone.
    const markers=n=>"\x01"+n+"\x02";
    // The value of a variable, when the source proves it: one declaration in
    // scope, never assigned again. Undefined means that nothing is proven.
    const symbol=n=>checker.getSymbolAtLocation(n);
    let assigned;
    function reassigned(s){
      if(!assigned){
        assigned=new Set();
        const mark=n=>{n=unwrap(n);if(!n)return;if(ts.isIdentifier(n)){const s=ts.isShorthandPropertyAssignment(n.parent)?checker.getShorthandAssignmentValueSymbol(n.parent):symbol(n);if(s)assigned.add(s)}else if(ts.isArrayLiteralExpression(n)||ts.isObjectLiteralExpression(n)||ts.isSpreadElement(n)||ts.isSpreadAssignment(n)||ts.isPropertyAssignment(n)||ts.isShorthandPropertyAssignment(n)||ts.isBinaryExpression(n))ts.forEachChild(n,mark)};
        for(const n of all){
          if(ts.isBinaryExpression(n)&&n.operatorToken.kind>=ts.SyntaxKind.FirstAssignment&&n.operatorToken.kind<=ts.SyntaxKind.LastAssignment)mark(n.left);
          else if((ts.isPrefixUnaryExpression(n)||ts.isPostfixUnaryExpression(n))&&[ts.SyntaxKind.PlusPlusToken,ts.SyntaxKind.MinusMinusToken].includes(n.operator))mark(n.operand);
          else if((ts.isForOfStatement(n)||ts.isForInStatement(n))&&!ts.isVariableDeclarationList(n.initializer))mark(n.initializer);
        }
      }
      return assigned.has(s);
    }
    function proven(n){
      const s=symbol(n),d=s?.valueDeclaration;
      return d&&ts.isVariableDeclaration(d)&&d.initializer&&s.declarations.length===1&&!reassigned(s)?d.initializer:undefined;
    }
    // A declared type may exclude a competing literal route. A name never does.
    const typed=item.script_kind==="ts"||!item.script_kind&&/\.[mc]?tsx?$/.test(file);
    function constraint(n){
      n=unwrap(n);
      if(ts.isCallExpression(n)&&n.arguments.length>0&&global(n.expression)){
        if(["Number","parseInt","parseFloat"].includes(n.expression.text))return {number:true};
        if(["encodeURIComponent","String"].includes(n.expression.text))return constraint(n.arguments[0]);
      }
      if(!typed)return {};
      const t=checker.getTypeAtLocation(n),parts=t.isUnion()?t.types:[t];
      if(parts.every(x=>x.flags&(ts.TypeFlags.NumberLike|ts.TypeFlags.BigIntLike)))return {number:true};
      if(parts.length<=64&&parts.every(x=>x.isStringLiteral()&&/^[\w.-]+$/.test(x.value)))return {values:parts.map(x=>x.value)};
      return {};
    }
    const names=(...values)=>values.flatMap(v=>v.names??[]);
    function expr(n,params=[],depth=0){
      n=unwrap(n);if(!n||depth>8)return null;
      const l=literal(n);if(l!==null)return {v:l,fallback:false,template:false};
      if(ts.isIdentifier(n)){
        const value=proven(n);if(value)return expr(value,params,depth+1);
        const i=params.indexOf(n.text),s=symbol(n),d=s?.valueDeclaration;
        return i>=0&&d&&ts.isParameter(d)&&d.parent===params.owner&&!reassigned(s)?{v:markers(i),fallback:false,template:true}:null;
      }
      if(ts.isBinaryExpression(n)){
        const op=n.operatorToken.kind;
        if(op===ts.SyntaxKind.QuestionQuestionToken||op===ts.SyntaxKind.BarBarToken){
          // An explicit literal default is evidence of the default path only.
          const a=expr(n.left,params,depth+1);
          if(a&&!a.v.includes("\x01"))return a;
          const b=expr(n.right,params,depth+1);return b?{...b,fallback:true}:null;
        }
        if(op===ts.SyntaxKind.PlusToken){
          const a=expr(n.left,params,depth+1),b=expr(n.right,params,depth+1);
          if(a&&b)return {v:a.v+b.v,fallback:a.fallback||b.fallback,template:a.template||b.template,names:names(a,b)};
        }
      }
      if(ts.isTemplateExpression(n)){
        let v=n.head.text,fallback=false,template=false,found=[];
        for(const sp of n.templateSpans){
          let a=expr(sp.expression,params,depth+1);
          if(!a){
            // Whole segment only. An arbitrary appended suffix could be query
            // or another path: do not guess its value.
            if(v.includes("?")||v.includes("#")){a={v:"",fallback:false,template:true}}
            else if(v.endsWith("/")&&(sp.literal.text===""||/^[/?#]/.test(sp.literal.text))){
              const c=constraint(sp.expression);
              a=c.values?.length===1?{v:c.values[0],fallback:false,template:true}:{v:"{*}",fallback:false,template:true,names:[c]};
            }
            else return null;
          }
          v+=a.v+sp.literal.text;found.push(...names(a));fallback ||= a.fallback;template ||= a.template;
        }
        return {v,fallback,template,names:found};
      }
      if(ts.isCallExpression(n)&&ts.isPropertyAccessExpression(n.expression)&&n.expression.name.text==="replace"){
        // Common configured base path normalizing a trailing slash.
        const a=expr(n.expression.expression,params,depth+1);
        const pattern=n.arguments[0],replacement=literal(n.arguments[1]);
        if(a&&pattern&&pattern.getText(sf)==="/\\/$/"&&replacement==="")return {...a,v:a.v.replace(/\/$/,"")};
      }
      return null;
    }
    // Address traces are deliberately independent of the call resolver. A
    // literal in an imported helper or a dead function is evidence of shape
    // only. Comments and external URLs are not searched as local addresses.
    const unknown="\x03";
    const traceLimit=2048;
    const combineTrace=(a,b)=>a.length+b.length<=traceLimit?a+b:unknown;
    function traceValue(n,depth=0){
      n=unwrap(n);if(!n||depth>8)return unknown;
      const l=literal(n);if(l!==null)return l.length<=traceLimit?l:unknown;
      if(ts.isIdentifier(n)&&vars.has(n.text))return traceValue(vars.get(n.text),depth+1);
      if(ts.isBinaryExpression(n)){
        if(n.operatorToken.kind===ts.SyntaxKind.PlusToken)
          return combineTrace(traceValue(n.left,depth+1),traceValue(n.right,depth+1));
        if(n.operatorToken.kind===ts.SyntaxKind.QuestionQuestionToken||n.operatorToken.kind===ts.SyntaxKind.BarBarToken){
          const left=traceValue(n.left,depth+1);
          return left.includes(unknown)?traceValue(n.right,depth+1):left;
        }
      }
      if(ts.isTemplateExpression(n)){
        let v=n.head.text;
        for(const sp of n.templateSpans)v=combineTrace(combineTrace(v,traceValue(sp.expression,depth+1)),sp.literal.text);
        return v;
      }
      return unknown;
    }
    const traceSeen=new Set();
    for(const n of all){
      const isTemplate=ts.isTemplateExpression(n);
      const isConcat=ts.isBinaryExpression(n)&&n.operatorToken.kind===ts.SyntaxKind.PlusToken;
      const l=literal(n);
      if(l===null&&!isTemplate&&!isConcat)continue;
      let v=traceValue(n);
      if(v.length>2048)continue;
      let dynamic=v.includes(unknown)||v.includes("{*}");
      // An unknown base preceding a slash contributes only a suffix.
      // An unknown final concatenation may be a query or more path; keep
      // the known shape but explicitly tag the evidence as dynamic.
      let prefix=v.startsWith(unknown+"/");
      if(prefix)v=v.slice(1);
      const separator=v.search(/[?#]/);
      if(separator>=0)v=v.slice(0,separator);
      if(!v.startsWith("/")||v.startsWith("//"))continue;
      if(v.endsWith(unknown)&&!v.endsWith("/"+unknown))v=v.slice(0,-1);
      v=v.split("/").map(seg=>seg===unknown?"{*}":seg).join("/");
      if(v.includes(unknown)||v==="/")continue;
      if(!/^\/(?:[A-Za-z0-9._~%:{}*\/-]+)$/.test(v))continue;
      const kind=dynamic||prefix?"dynamic_template":isTemplate||isConcat?"template":"literal";
      const key=ln(n)+":"+v+":"+kind;
      if(traceSeen.has(key))continue;
      traceSeen.add(key);
      if(out.traces.length>=20000){out.trace_limited=true;break}
      out.traces.push({path:v,line:ln(n),kind});
    }
    function optionMethod(n,params=[]){
      n=unwrap(n);
      if(!n)return {fixed:"GET"};
      if(ts.isIdentifier(n)){
        const i=params.indexOf(n.text);if(i>=0)return {forward:i};
        return null;
      }
      if(!ts.isObjectLiteralExpression(n))return null;
      let result={fixed:"GET"};
      for(const p of n.properties){
        if(ts.isSpreadAssignment(p)){
          const i=params.indexOf(id(p.expression));result=i>=0?{forward:i}:null;
        }else if(ts.isPropertyAssignment(p)&&pname(p.name)==="method"){
          const m=fixed(p.initializer);result=m&&methods.has(m.toLowerCase())?{fixed:m.toUpperCase()}:null;
        }else if(ts.isShorthandPropertyAssignment(p)&&p.name.text==="method")result=null;
      }
      return result;
    }
    // Suppress globals shadowed by parameters/locals in this file. Binding of
    // ordinary identifiers is resolved in-memory by the trusted AST checker.
    let checker;
    const options={noLib:true,noResolve:true,types:[],allowJs:true,target:ts.ScriptTarget.Latest};
    const host={getSourceFile:f=>f===file?sf:undefined,getDefaultLibFileName:()=>"",writeFile:()=>{},getCurrentDirectory:()=>"",getDirectories:()=>[],fileExists:f=>f===file,readFile:()=>undefined,getCanonicalFileName:f=>f,useCaseSensitiveFileNames:()=>true,getNewLine:()=>"\n"};
    checker=ts.createProgram([file],options,host).getTypeChecker();
    const global=n=>ts.isIdentifier(n)&&!(checker.getSymbolAtLocation(n)?.declarations||[]).length;
    const isFetch=n=>id(n)==="fetch"&&global(n)||ts.isPropertyAccessExpression(n)&&n.name.text==="fetch"&&["window","globalThis","self"].includes(id(n.expression))&&global(n.expression);
    // Only names and literal types. Never serialize values or execute user code.
    function bodyShape(call){
      const f=call.expression,a=call.arguments;
      let body;
      if(isFetch(f)){
        if(!a[1])return "-";
        if(!ts.isObjectLiteralExpression(a[1]))return "";
        for(const p of a[1].properties){
          if(!ts.isPropertyAssignment(p)||!pname(p.name))return "";
          if(pname(p.name)==="body")body=p.initializer;
        }
        if(!body)return "-";
        if(!ts.isCallExpression(body)||body.arguments.length!==1||!ts.isPropertyAccessExpression(body.expression)||body.expression.name.text!=="stringify"||id(body.expression.expression)!=="JSON"||!global(body.expression.expression))return "";
        body=body.arguments[0];
      }else if(ts.isPropertyAccessExpression(f)&&packageName(f.expression)==="axios"&&["post","put","patch"].includes(f.name.text)){
        body=a[1];if(!body)return "-";
      }else return "";
      return objectShape(body);
    }
    function inputFacts(call,value){
      const f=call.expression,args=call.arguments;
      const fetchCall=isFetch(f);
      const axios=ts.isPropertyAccessExpression(f)&&packageName(f.expression)==="axios";
      const facts={headers:[],query:[],authorization:"unknown"};
      if(!fetchCall&&!axios)return {dynamic_query:true,dynamic_headers:true};
      const query=value.v.split("#")[0].split("?").slice(1).join("?");
      if(query.length>4096)facts.dynamic_query=true;
      else for(const k of new URLSearchParams(query).keys())if(k.length<=100)facts.query.push(k);
      if(value.template&&value.v.includes("?"))facts.dynamic_query=true;
      const options=args[fetchCall?1:(["post","put","patch"].includes(f.name.text)?2:1)];
      if(!options)return facts;
      function read(obj,key){
        if(!ts.isObjectLiteralExpression(obj))return null;
        let found;
        for(const p of obj.properties){
          if(!ts.isPropertyAssignment(p)||!pname(p.name))return null;
          if(pname(p.name)===key)found=p.initializer;
        }
        return found;
      }
      for(const where of (axios?["headers","params"]:["headers"])){
        const headers=where==="headers",dyn=headers?"dynamic_headers":"dynamic_query";
        const obj=read(options,where);
        if(obj===undefined)continue;
        if(!obj||!ts.isObjectLiteralExpression(obj)||obj.properties.length>128){facts[dyn]=true;continue}
        for(const p of obj.properties){
          if(!ts.isPropertyAssignment(p)||!pname(p.name)){facts[dyn]=true;continue}
          const key=pname(p.name),v=p.initializer;
          if(key.length>100)continue;
          if(headers){
            facts.headers.push(key.toLowerCase());
            if(key.toLowerCase()==="authorization"){
              const text=literal(v);
              facts.authorization=text===null?"unknown":(/^Bearer\s+\S+/i.test(text)?"bearer":/^Basic\s+\S+/i.test(text)?"basic":"other");
            }
          }else if(v.kind!==ts.SyntaxKind.NullKeyword&&id(v)!=="undefined")facts.query.push(key);
        }
      }
      if(axios&&read(options,"auth")!==undefined)facts.dynamic_headers=true;
      return facts;
    }
    const summaries=new Map();
    function signature(call,params){
      const f=call.expression,a=call.arguments;
      if(isFetch(f))return {value:expr(a[0],params),method:optionMethod(a[1],params),sink:true};
      if(ts.isPropertyAccessExpression(f)&&methods.has(f.name.text)&&packageName(f.expression)==="axios"){
        return {value:expr(a[0],params),method:{fixed:f.name.text.toUpperCase()},sink:true};
      }
      const summary=summaries.get(id(f));
      if(!summary)return null;
      const v=expr(a[summary.pathArg],params);
      if(!v)return {value:null,method:null,sink:true};
      const method=summary.fixed?{fixed:summary.fixed}:optionMethod(a[summary.methodArg],params);
      return {value:{v:summary.prefix+v.v,fallback:summary.fallback||v.fallback,template:v.template,names:v.names},method,sink:true};
    }
    const functions=[...funcs.entries()];
    const nestedCalls=fn=>{const l=[];function rec(n){if(ts.isCallExpression(n))l.push(n);ts.forEachChild(n,rec)};if(fn.body)rec(fn.body);return l};
    for(let pass=0;pass<5;pass++){
      let changed=false;
      for(const [k,fn] of functions){
        if(summaries.has(k))continue;
        const params=fn.parameters.map(p=>id(p.name));params.owner=fn;
        const found=[];
        for(const c of nestedCalls(fn)){
          const s=signature(c,params);
          if(!s||!s.value||!s.method)continue;
          const v=s.value.v,m=s.method;
          const match=v.match(/^(.*)\x01(\d+)\x02$/);
          if(!match||match[1].includes("\x01")||match[1].includes("{*}"))continue;
          const candidate={prefix:match[1],pathArg:Number(match[2]),fallback:s.value.fallback,fixed:m.fixed,methodArg:m.forward};
          if(candidate.prefix!==""&&!candidate.prefix.startsWith("/"))continue;
          found.push(candidate);
        }
        if(found.length&&found.every(x=>JSON.stringify(x)===JSON.stringify(found[0]))){summaries.set(k,found[0]);changed=true}
      }
      if(!changed)break;
    }
    for(const n of all){
      if(!ts.isCallExpression(n))continue;
      if(ts.isPropertyAccessExpression(n.expression)&&id(n.expression.expression)==="ipcRenderer"&&n.expression.name.text==="invoke"){
        note(n,"IPC_UNSUPPORTED","Canal IPC Electron hors audit HTTP.",true);continue;
      }
      const s=signature(n,[]);
      if(!s)continue;
      if(!s.value||!s.method?.fixed||s.value.v.includes("\x01")){
        note(n,"CLIENT_DYNAMIC","Chemin ou méthode du client non vérifiable statiquement.");continue;
      }
      if(!s.value.v.startsWith("/")||s.value.v.startsWith("//")){
        note(n,"CLIENT_EXTERNAL_OR_DYNAMIC","Origine du client externe ou non vérifiable ; aucune correspondance locale attribuée.");continue;
      }
      out.calls.push({facts:inputFacts(n,s.value),body_shape:bodyShape(n),method:s.method.fixed,path:s.value.v,variables:s.value.names??[],line:ln(n),
        evidence:s.value.fallback?"configured_default":s.value.template?"path_template":summaries.has(id(n.expression))?"forwarding_wrapper":"literal"});
    }
  }
  if(out.nodes.length+out.declarations.length+out.mounts.length+out.calls.length+out.unresolved.length+out.unsupported.length>20000)return {error:true};
  return out;
}
for(const [file,item] of Object.entries(sources)){
  try{result[file]=scan(file,item)}catch{result[file]={error:true}}
}
process.stdout.write(JSON.stringify(result));
