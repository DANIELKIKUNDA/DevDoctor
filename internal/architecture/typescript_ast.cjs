// Embedded static parser. TypeScript is an explicitly trusted, external
// provider; the audited project is never require()'d or run.
const fs = require("node:fs");
const ts = require(process.argv[1]);
const crypto = require("node:crypto");
const {sources, http_files, dynamic_imports, effect_rules, aliases} = JSON.parse(fs.readFileSync(0, "utf8"));
const httpFiles = new Set(http_files || []);
const result = Object.create(null);
// Only audited bytes are visible to this compiler. Never read tsconfig,
// package metadata, ambient types or paths outside the supplied snapshot.
const posix = require("node:path").posix;
const prefixes = Object.keys(aliases || {}).sort((a,b)=>b.length-a.length);
const extensions = [".ts",".tsx",".js",".jsx",".mjs",".cjs"];
const extract=process.argv[2]?require(process.argv[2]):null;
const componentNames = new Set();
const files = new Map();
const linked = Object.values(effect_rules || {}).some(r=>r.clients?.length);
for (const [name, encoded] of Object.entries(sources)) {
  let text=Buffer.from(encoded,"base64").toString("utf8");
  let kind;
  if (/\.(vue|svelte)$/i.test(name)) {
    componentNames.add(name);
    try {
      const block=extract(text,name);
      text=block.text;
      kind=({js:ts.ScriptKind.JS,javascript:ts.ScriptKind.JS,ts:ts.ScriptKind.TS,typescript:ts.ScriptKind.TS,jsx:ts.ScriptKind.JSX,tsx:ts.ScriptKind.TSX})[block.lang];
    } catch {
      result[name]={component_issue:"invalid or unsupported component"};
      continue;
    }
  }
  const file = ts.createSourceFile(name,text,ts.ScriptTarget.Latest,true,kind);
  // Plain scripts must not accidentally share globals with unrelated inputs.
  if (linked && !file.externalModuleIndicator) file.externalModuleIndicator = true;
  files.set(name,file);
}
const localPath = (spec, from) => {
  if (/^\.\.?\//.test(spec)) return posix.join(posix.dirname(from),spec);
  if (/^@[^/]+[/][^/]+$/.test(spec) && aliases?.[spec+"/"]) return aliases[spec+"/"];
  const prefix = prefixes.find(p=>spec.startsWith(p));
  if (prefix) return posix.join(aliases[prefix],spec.slice(prefix.length));
};
const resolveModule = (spec, from) => {
  const path = localPath(spec,from);
  if (!path || path===".." || path.startsWith("../") || posix.isAbsolute(path)) return;
  const names = [path,...extensions.map(ext=>path+ext)];
  if(extract&&!posix.extname(path))for(const ext of [".vue",".svelte"]) names.push(path+ext,posix.join(path,"index"+ext));
  if (path.endsWith(".js")) names.push(path.slice(0,-3)+".ts",path.slice(0,-3)+".tsx");
  names.push(...extensions.map(ext=>posix.join(path,"index"+ext)));
  const matches = [...new Set(names.filter(f=>files.has(f)))];
  if (matches.length!==1) return;
  return {resolvedFileName:matches[0], extension:posix.extname(matches[0]), isExternalLibraryImport:false};
};
let graphChecker;
for (const [name,sf] of files) {
  const diagnostics = sf.parseDiagnostics || [];
  if (diagnostics.length) {
    const d = diagnostics[0];
    const line = sf.getLineAndCharacterOfPosition(d.start || 0).line + 1;
    result[name] = { error: "TypeScript syntax diagnostic TS" + d.code + " at line " + line };
    continue;
  }
  const imports = [], http = [], unverifiable_imports = [];
  let checker;
  const buildChecker = () => {
    if (linked && graphChecker) return graphChecker;
    const opts = {noLib:true, noResolve:!linked, types:[], allowJs:true, target:ts.ScriptTarget.Latest,
      skipLibCheck:true, jsx:ts.JsxEmit.Preserve};
    const host = {
      getSourceFile: file => linked || file===name ? files.get(file) : undefined,
      getDefaultLibFileName: () => "", writeFile: () => {},
      getCurrentDirectory: () => "", getDirectories: () => [],
      fileExists: file => files.has(file), readFile: () => undefined,
      getCanonicalFileName: file => file, useCaseSensitiveFileNames: () => true,
      resolveModuleNames: (specs,from) => specs.map(spec=>resolveModule(spec,from)),
      getNewLine: () => "\n",
    };
    const bound = ts.createProgram(linked?[...files.keys()]:[name],opts,host).getTypeChecker();
    if (linked) graphChecker=bound;
    return bound;
  };
  const globalIdentifier = node => {
    if (!ts.isIdentifier(node)) return false;
    checker ||= buildChecker();
    const symbol = checker.getSymbolAtLocation(node);
    return !symbol || !(symbol.declarations || []).length;
  };
  const unwrap = n => {
    while (ts.isParenthesizedExpression(n) || ts.isNonNullExpression(n)
      || ts.isAsExpression(n) || ts.isTypeAssertionExpression(n)) n = n.expression;
    return n;
  };
  const WATCHED = new Set(["fetch", "XMLHttpRequest", "WebSocket", "EventSource", "WebTransport", "navigator"]);
  const apiName = expr => {
    expr = unwrap(expr);
    if (ts.isIdentifier(expr) && WATCHED.has(expr.text) && globalIdentifier(expr)) return expr.text;
    if (ts.isPropertyAccessExpression(expr) || ts.isElementAccessExpression(expr)) {
      const receiver = unwrap(expr.expression);
      if (!ts.isIdentifier(receiver) || !["globalThis", "window", "self", "global"].includes(receiver.text) || !globalIdentifier(receiver)) return "";
      if (ts.isPropertyAccessExpression(expr)) return expr.name.text;
      if (expr.argumentExpression && ts.isStringLiteral(expr.argumentExpression)) return expr.argumentExpression.text;
    }
    return "";
  };
  // Reading the global (const f = fetch) is reported too: calling the alias
  // later would otherwise be invisible. A type such as typeof fetch is not a call.
  const NETWORK_NEW = new Set(["XMLHttpRequest", "WebSocket", "EventSource", "WebTransport"]);
  const isBeacon = expr => {
    expr = unwrap(expr);
    if (!ts.isPropertyAccessExpression(expr) || expr.name.text !== "sendBeacon") return false;
    return apiName(expr.expression) === "navigator";
  };
  const callee = node => {
    let n = node;
    while (n.parent && unwrap(n.parent) !== n.parent && unwrap(n.parent) === unwrap(n)) n = n.parent;
    return n.parent && ts.isCallExpression(n.parent) && n.parent.expression === n;
  };
  const fetchReference = node => {
    if (apiName(node) !== "fetch" || callee(node)) return false;
    if (ts.isIdentifier(node)) {
      const p = node.parent;
      if (ts.isPropertyAccessExpression(p) && p.name === node) return false;
      if (ts.isPropertyAssignment(p) && p.name === node) return false;
      if (ts.isQualifiedName(p) || ts.isTypeQueryNode(p) || ts.isTypeReferenceNode(p)) return false;
      if ((ts.isMethodDeclaration(p) || ts.isPropertySignature(p) || ts.isMethodSignature(p)
        || ts.isPropertyDeclaration(p) || ts.isEnumMember(p) || ts.isJsxAttribute(p)
        || ts.isImportSpecifier(p) || ts.isExportSpecifier(p) || ts.isBindingElement(p)) && p.initializer !== node) return false;
      return true;
    }
    return ts.isPropertyAccessExpression(node) || ts.isElementAccessExpression(node);
  };
  const add = (node) => {
    if (node && (ts.isStringLiteral(node) || ts.isNoSubstitutionTemplateLiteral(node))) {
      imports.push({spec: node.text, line: sf.getLineAndCharacterOfPosition(node.getStart(sf)).line + 1});
    }
  };
  // Evaluate each reachable helper under the caller’s policy.
  const rule = effect_rules?.[name];
  const effects = [];
  const clients = new Set(rule?.clients || []);
  // Local summaries resolve only immutable values. Budgets stop recursion and
  // prevent an exponential expansion when a helper calls other helpers.
  const writes = new Set(["create","createMany","createManyAndReturn","update","updateMany",
    "updateManyAndReturn","upsert","insert","delete","deleteMany","save","remove",
    "destroy","increment","decrement","$executeRaw","$executeRawUnsafe","truncate","bulkCreate"]);
  const sqlMethods = new Set(["query","execute","raw","$queryRaw","$queryRawUnsafe","exec","run"]);
  const roots = new Set(["Date","Math","crypto","process","performance","globalThis","window","global","self"]);
  const decl = n => {
    checker ||= buildChecker();
    let symbol=checker.getSymbolAtLocation(n);
    if (linked && symbol && (symbol.flags & ts.SymbolFlags.Alias))
      symbol=checker.getAliasedSymbol(symbol);
    return symbol?.valueDeclaration;
  };
  const immutable = d => d && ts.isVariableDeclaration(d) && d.initializer &&
    ts.isVariableDeclarationList(d.parent) && (d.parent.flags & ts.NodeFlags.Const);
  let budget = 100000, stopped=false;
  const step = () => {
    if (--budget>=0) return true;
    stopped=true;
    return false;
  };
  const resolve = (expr,bindings,depth=0) => {
    let n=unwrap(expr);
    while (ts.isIdentifier(n) && depth++<12 && step()) {
      const d=decl(n);
      if (d && bindings.has(d)) {
        const actual=bindings.get(d);
        n=unwrap(actual.node); bindings=actual.scope;
      } else if (immutable(d)) n=unwrap(d.initializer);
      else if (d && ts.isExportAssignment(d)) n=unwrap(d.expression);
      else break;
    }
    return {n,bindings};
  };
  const literal = (expr,scope,depth=0) => {
    if (!expr || depth>12 || !step()) return null;
    const {n,bindings}=resolve(expr,scope);
    if (ts.isStringLiteralLike(n)) return n.text.length<=65536?n.text:null;
    if (ts.isBinaryExpression(n) && n.operatorToken.kind===ts.SyntaxKind.PlusToken) {
      const a=literal(n.left,bindings,depth+1), b=literal(n.right,bindings,depth+1);
      return a!==null && b!==null && a.length+b.length<=65536?a+b:null;
    }
    if (ts.isTemplateExpression(n)) {
      let val=n.head.text;
      for (const span of n.templateSpans) {
        const part=literal(span.expression,bindings,depth+1);
        if (part===null || val.length+part.length+span.literal.text.length>65536) return null;
        val+=part+span.literal.text;
      }
      return val;
    }
    return null;
  };
  const property = (n,scope) => ts.isPropertyAccessExpression(n)?n.name.text:
    ts.isElementAccessExpression(n)?literal(n.argumentExpression,scope):null;
  const fnOf = (expr,scope) => {
    const {n}=resolve(expr,scope);
    let d=ts.isIdentifier(n)?decl(n):n;
    if (ts.isPropertyAccessExpression(n) || ts.isElementAccessExpression(n)) {
      const base=resolve(n.expression,scope).n;
      const key=property(n,scope);
      const mod=ts.isIdentifier(base) && decl(base);
      if (!key || !mod || !ts.isSourceFile(mod)) return null;
      let sym=checker.getExportsOfModule(mod.symbol).find(s=>s.name===key);
      if (sym && (sym.flags & ts.SymbolFlags.Alias)) sym=checker.getAliasedSymbol(sym);
      d=sym?.valueDeclaration;
      if (immutable(d)) d=resolve(d.initializer,scope).n;
      if (d && ts.isExportAssignment(d)) d=resolve(d.expression,scope).n;
      if (d && ts.isIdentifier(d)) d=decl(d);
    }
    return d && (ts.isFunctionDeclaration(d)||ts.isFunctionExpression(d)||ts.isArrowFunction(d)) && d.body?d:null;
  };
  const bind = (fn,args,scope) => {
    const local=new Map(scope);
    fn.parameters.forEach((p,i)=>{
      if (ts.isIdentifier(p.name) && !p.dotDotDotToken && args[i] && !ts.isSpreadElement(args[i]))
        local.set(p,{node:args[i],scope});
    });
    return local;
  };
  const pathOf = (node,scope,depth=0) => {
    if (!node || depth>12 || !step()) return [];
    node=unwrap(node);
    if (node.kind===ts.SyntaxKind.ThisKeyword) return ["this"];
    if (ts.isMetaProperty(node) && node.keywordToken===ts.SyntaxKind.ImportKeyword && node.name.text==="meta") return ["import.meta"];
    if (ts.isCallExpression(node)) {
      const fn=fnOf(node.expression,scope);
      if (!fn) return [];
      const body=fn.body;
      const ret=!ts.isBlock(body)?body:body.statements.length===1 && ts.isReturnStatement(body.statements[0])?body.statements[0].expression:null;
      return ret?pathOf(ret,bind(fn,node.arguments,scope),depth+1):[];
    }
    if (ts.isElementAccessExpression(node)||ts.isPropertyAccessExpression(node)) {
      const owner=pathOf(node.expression,scope,depth+1);
      return owner.length?[...owner,property(node,scope)??""]: [];
    }
    if (!ts.isIdentifier(node)) return [];
    const d=decl(node);
    if (d && scope.has(d)) {
      const a=scope.get(d);
      return pathOf(a.node,a.scope,depth+1);
    }
    if (clients.has(node.text)) return [node.text];
    if (roots.has(node.text) && globalIdentifier(node)) return [node.text];
    if (immutable(d)) return pathOf(d.initializer,scope,depth+1);
    if (d && ts.isBindingElement(d) && ts.isObjectBindingPattern(d.parent) && !d.dotDotDotToken) {
      const v=d.parent.parent, field=d.propertyName || d.name;
      if (immutable(v) && (ts.isIdentifier(field)||ts.isStringLiteral(field))) {
        const base=pathOf(v.initializer,scope,depth+1);
        if (base.length) return [...base,field.text];
      }
    }
    return [];
  };
  // SQL lexical check only. Neither the query nor any values enter the report.
  // Skip quoted text, identifiers, dollar strings, line and nested block comments.
  const sqlKind = sql => {
    if (sql===null) return "unknown";
    const tokens=[];
    for (let i=0;i<sql.length;) {
      const ch=sql[i], pair=sql.slice(i,i+2);
      if (/\s/.test(ch)) {i++;continue;}
      if (pair==="--") {i=sql.indexOf("\n",i+2);if(i<0)break;continue;}
      if (pair==="/*") {
        if (sql[i+2]==="!") return "unknown";
        let nesting=1;i+=2;
        while(i<sql.length && nesting) {
          const p=sql.slice(i,i+2);
          if(p==="/*"){nesting++;i+=2;} else if(p==="*/"){nesting--;i+=2;} else i++;
        }
        if(nesting)return "unknown";
        continue;
      }
      if (ch==="'"||ch==='"'||ch.charCodeAt(0)===96) {
        let closed=false;i++;
        while(i<sql.length) {
          const c=sql[i++];
          if(c==="\\" && sql[i]===ch)return "unknown";
          if(c===ch){if(sql[i]===ch)i++;else{closed=true;break;}}
        }
        if(!closed)return "unknown";
        tokens.push("?");continue;
      }
      if(ch==="$"){
        const tag=sql.slice(i).match(/^\$(?:[a-z_]\w*)?\$/i)?.[0];
        if(tag){const end=sql.indexOf(tag,i+tag.length);if(end<0)return "unknown";i=end+tag.length;tokens.push("?");continue;}
      }
      if(/[A-Za-z_]/.test(ch)){
        const start=i++;
        while(i<sql.length && /[\w$]/.test(sql[i]))i++;
        tokens.push(sql.slice(start,i).toUpperCase());
      }else{tokens.push(ch);i++;}
    }
    const all=tokens.join(" ");
    if(tokens.some(t=>/^(?:INSERT|UPDATE|DELETE|UPSERT|MERGE|TRUNCATE|ALTER|DROP|CREATE|GRANT|REVOKE|VACUUM|COPY|REINDEX)$/.test(t)) ||
       /\b(?:REPLACE INTO|LOCK TABLE|REFRESH MATERIALIZED VIEW|FOR (?:KEY )?SHARE)\b|\b(?:NEXTVAL|SETVAL|PG_NOTIFY|PG_(?:TRY_)?ADVISORY_(?:XACT_)?LOCK(?:_SHARED)?) \(/.test(all))return "write";
    if(tokens.includes("INTO") && tokens.includes("SELECT"))return "write";
    const parts=all.split(";").map(s=>s.trim()).filter(Boolean);
    return parts.length && parts.every(s=>/^(?:SELECT|WITH|VALUES|SHOW|EXPLAIN)\b/.test(s))?"read":"unknown";
  };
  // A client escaping to an unresolved local import is not a proven read.
  const localImport = (expr,scope) => {
    let n=resolve(expr,scope).n;
    while (ts.isPropertyAccessExpression(n)||ts.isElementAccessExpression(n)) {
      if (!step()) return false;
      n=resolve(n.expression,scope).n;
    }
    if (ts.isAwaitExpression(n)) n=unwrap(n.expression);
    if (ts.isCallExpression(n)) {
      if (n.expression.kind===ts.SyntaxKind.ImportKeyword) return true;
      if (ts.isIdentifier(n.expression) && n.expression.text==="require" && globalIdentifier(n.expression))
        return !n.arguments[0] || !ts.isStringLiteralLike(n.arguments[0]) ||
          !!localPath(n.arguments[0].text,n.getSourceFile().fileName);
    }
    if (!ts.isIdentifier(n)) return false;
    checker ||= buildChecker();
    let d=checker.getSymbolAtLocation(n)?.declarations?.[0];
    if (!d || !(ts.isImportSpecifier(d)||ts.isImportClause(d)||ts.isNamespaceImport(d))) return false;
    while (d && !ts.isImportDeclaration(d)) d=d.parent;
    return !!d && !!localPath(d.moduleSpecifier.text,d.getSourceFile().fileName);
  };
  const carriesClient = (arg,scope) => {
    const path=pathOf(arg,scope);
    return clients.has(path.slice(0,path[0]==="this"?2:1).join("."));
  };
  const emitted=new Set();
  const effect = (node,code,api,origin=node) => {
    const file=node.getSourceFile();
    const cross=file!==sf;
    const key=[file.fileName,node.pos,code,api,origin.pos].join(":");
    if(emitted.has(key))return;
    emitted.add(key);
    effects.push({code,api,line:sf.getLineAndCharacterOfPosition((cross?origin:node).getStart(sf)).line+1,
      fingerprint:crypto.createHash("sha256").update(code+":"+api+":"+(cross?file.fileName+":":"")+node.getText(file)+(origin===node?"":":"+origin.getText(sf))).digest("hex")});
  };
  const calls=new Map();
  const empty=new Map();
  const inspectEffects = (node,scope=empty,stack=[],origin=node) => {
    const call=ts.isCallExpression(node), construct=ts.isNewExpression(node), tagged=ts.isTaggedTemplateExpression(node);
    const env=rule.environment && property(node,scope)==="env";
    if (!call && !construct && !tagged && !env) return;
    if (call && clients.size && step()) {
      const fn=fnOf(node.expression,scope);
      if ((!fn || stack.includes(fn) || fn.parameters.some(p=>p.dotDotDotToken || !ts.isIdentifier(p.name))) &&
          (localImport(node.expression,scope) || (fn && fn.getSourceFile()!==sf)) &&
          node.arguments.some(arg=>carriesClient(ts.isSpreadElement(arg)?arg.expression:arg,scope))) {
        effect(node,"ARCH_TS_UNVERIFIED","import",origin);
      }
      if (fn && !stack.includes(fn) && (fn.parameters.length || fn.getSourceFile()!==sf)) {
        if(stack.length>=8){stopped=true;return;}
        if(!calls.has(fn)){
          const list=[];
          const collect=n=>{
            if(ts.isFunctionLike(n))return;
            if(ts.isCallExpression(n)||ts.isTaggedTemplateExpression(n))list.push(n);
            ts.forEachChild(n,collect);
          };
          collect(fn.body);calls.set(fn,list);
        }
        const local=bind(fn,node.arguments,scope);
        for(const n of calls.get(fn)){
          if(!step())break;
          inspectEffects(n,local,[...stack,fn],origin);
        }
      }
    }
    const expr=env ? node : (tagged ? node.tag : node.expression);
    let path=pathOf(expr,scope);
    if (!path.length) return;
    if (["globalThis","global","window","self"].includes(path[0])) path=path.slice(1);
    const api=path.join(".");
    if (env) {
      if (api==="process.env" || api==="import.meta.env") effect(node,"ARCH_TS_ENV",api);
      return;
    }
    if (!stack.length && rule.clock && ((api==="Date" && (call || (construct && !node.arguments?.length))) ||
        (call && ["Date.now","performance.now"].includes(api)))) effect(node,"ARCH_TS_CLOCK",api);
    if (!stack.length && rule.random && call && ["Math.random","crypto.randomUUID","crypto.getRandomValues"].includes(api))
      effect(node,"ARCH_TS_RANDOM",api);
    const n=path[0]==="this"?2:1, method=path.at(-1);
    if (!(call||tagged) || path.length<=n || !clients.has(path.slice(0,n).join(".")))return;
    if (stack.length && node.getSourceFile()===sf && pathOf(expr,empty).join(".")===api && !sqlMethods.has(method))return;
    if(writes.has(method))effect(node,"ARCH_TS_CQRS_WRITE",method,origin);
    else if(!method)effect(node,"ARCH_TS_UNVERIFIED","computed",origin);
    else if(sqlMethods.has(method)){
      const arg=tagged?node.template:node.arguments[0];
      const kind=sqlKind(literal(arg,scope));
      if(kind==="write")effect(node,"ARCH_TS_CQRS_WRITE",method,origin);
      if(kind==="unknown")effect(node,"ARCH_TS_UNVERIFIED",method,origin);
    }
  };
  const visit = (node) => {
    if (rule) inspectEffects(node);
    if (ts.isImportDeclaration(node) || ts.isExportDeclaration(node)) {
      add(node.moduleSpecifier);
    } else if (ts.isImportEqualsDeclaration(node)
      && ts.isExternalModuleReference(node.moduleReference)) {
      add(node.moduleReference.expression);
    } else if (ts.isImportTypeNode(node) && ts.isLiteralTypeNode(node.argument)) {
      add(node.argument.literal);
    } else if (ts.isCallExpression(node) && node.arguments.length >= 1
      && (node.expression.kind === ts.SyntaxKind.ImportKeyword
        || (node.arguments.length === 1 && ts.isIdentifier(node.expression) && node.expression.text === "require"))) {
      add(node.arguments[0]);
      if ((dynamic_imports || componentNames.has(name)) && !(ts.isStringLiteral(node.arguments[0]) || ts.isNoSubstitutionTemplateLiteral(node.arguments[0]))
          && (node.expression.kind === ts.SyntaxKind.ImportKeyword
              || globalIdentifier(node.expression))) {
        unverifiable_imports.push({line: sf.getLineAndCharacterOfPosition(node.getStart(sf)).line + 1,
          fingerprint: crypto.createHash("sha256").update(node.getText(sf)).digest("hex")});
      }
    }
    if (httpFiles.has(name) && (ts.isCallExpression(node) || ts.isNewExpression(node))) {
      const api = apiName(node.expression);
      if ((ts.isCallExpression(node) && api === "fetch") ||
          (ts.isNewExpression(node) && NETWORK_NEW.has(api)) ||
          (ts.isCallExpression(node) && isBeacon(node.expression))) {
        http.push({api: api || "sendBeacon", line: sf.getLineAndCharacterOfPosition(node.getStart(sf)).line + 1,
          fingerprint: crypto.createHash("sha256").update(node.getText(sf)).digest("hex")});
      }
    }
    if (httpFiles.has(name) && (ts.isIdentifier(node) || ts.isPropertyAccessExpression(node)
        || ts.isElementAccessExpression(node)) && fetchReference(node)) {
      http.push({api: "fetch", line: sf.getLineAndCharacterOfPosition(node.getStart(sf)).line + 1,
        fingerprint: crypto.createHash("sha256").update("reference:" + node.getText(sf)).digest("hex")});
    }
    ts.forEachChild(node, visit);
  };
  visit(sf);
  if (stopped) effect(sf,"ARCH_TS_UNVERIFIED","analysis-limit");
  imports.sort((a, b) => a.line - b.line || (a.spec < b.spec ? -1 : a.spec > b.spec ? 1 : 0));
  unverifiable_imports.sort((a, b) => a.line - b.line || a.fingerprint.localeCompare(b.fingerprint));
  result[name] = {imports, http, unverifiable_imports, effects, effects_checked: !!rule};
}
process.stdout.write(JSON.stringify(result));
