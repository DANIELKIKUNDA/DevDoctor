// Embedded static parser. TypeScript is an explicitly trusted, external
// provider; the audited project is never require()'d or run.
const fs = require("node:fs");
const ts = require(process.argv[1]);
const crypto = require("node:crypto");
const {sources, http_files, dynamic_imports, effect_rules} = JSON.parse(fs.readFileSync(0, "utf8"));
const httpFiles = new Set(http_files || []);
const result = Object.create(null);
for (const [name, encoded] of Object.entries(sources)) {
  const sf = ts.createSourceFile(name, Buffer.from(encoded, "base64").toString("utf8"),
    ts.ScriptTarget.Latest, true);
  const diagnostics = sf.parseDiagnostics || [];
  if (diagnostics.length) {
    const d = diagnostics[0];
    const line = sf.getLineAndCharacterOfPosition(d.start || 0).line + 1;
    result[name] = { error: "TypeScript syntax diagnostic TS" + d.code + " at line " + line };
    continue;
  }
  const imports = [], http = [], unverifiable_imports = [];
  // Bind only this source in memory, with no libraries, module resolution,
  // project configuration, filesystem lookups or type-check diagnostics.
  // An actual local declaration (including a parameter/import) shadows a global.
  // Built only when a name of interest really appears: most files never need it.
  let checker;
  const buildChecker = () => {
    const opts = {noLib: true, noResolve: true, types: [], allowJs: true, target: ts.ScriptTarget.Latest};
    const host = {
      getSourceFile: file => file === name ? sf : undefined,
      getDefaultLibFileName: () => "", writeFile: () => {},
      getCurrentDirectory: () => "", getDirectories: () => [],
      fileExists: file => file === name, readFile: () => undefined,
      getCanonicalFileName: file => file, useCaseSensitiveFileNames: () => true,
      getNewLine: () => "\n",
    };
    return ts.createProgram([name], opts, host).getTypeChecker();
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
  // Resolve literal property paths and immutable local aliases only. The checker
  // runs on this SourceFile, without loading tsconfig, project code or libraries.
  const rule = effect_rules?.[name];
  const effects = [];
  const clients = new Set(rule?.clients || []);
  const writes = new Set(["create","createMany","createManyAndReturn","update","updateMany",
    "updateManyAndReturn","upsert","insert","delete","deleteMany","save","remove",
    "destroy","increment","decrement","$executeRaw","$executeRawUnsafe"]);
  const property = node => ts.isPropertyAccessExpression(node) ? node.name.text :
    ts.isElementAccessExpression(node) && node.argumentExpression &&
    ts.isStringLiteralLike(node.argumentExpression) ? node.argumentExpression.text : "";
  const roots = new Set(["Date","Math","crypto","process","performance","globalThis","window","global","self"]);
  const pathOf = (node, depth=0) => {
    if (depth>12) return [];
    node = unwrap(node);
    if (node.kind===ts.SyntaxKind.ThisKeyword) return ["this"];
    if (ts.isMetaProperty(node) && node.keywordToken===ts.SyntaxKind.ImportKeyword && node.name.text==="meta") return ["import.meta"];
    const prop=property(node);
    if (prop) {
      const owner=pathOf(node.expression,depth+1);
      return owner.length ? [...owner,prop] : [];
    }
    if (!ts.isIdentifier(node)) return [];
    if (clients.has(node.text)) return [node.text];
    if (roots.has(node.text) && globalIdentifier(node)) return [node.text];
    checker ||= buildChecker();
    const d=checker.getSymbolAtLocation(node)?.valueDeclaration;
    if (d && ts.isVariableDeclaration(d) && d.initializer && ts.isVariableDeclarationList(d.parent) &&
        (d.parent.flags & ts.NodeFlags.Const)) return pathOf(d.initializer,depth+1);
    if (d && ts.isBindingElement(d) && ts.isObjectBindingPattern(d.parent) && !d.dotDotDotToken) {
      const v=d.parent.parent, field=d.propertyName || d.name;
      if (ts.isVariableDeclaration(v) && v.initializer && ts.isVariableDeclarationList(v.parent)
          && (v.parent.flags & ts.NodeFlags.Const) && (ts.isIdentifier(field)||ts.isStringLiteral(field))) {
        const base=pathOf(v.initializer,depth+1);
        if (base.length) return [...base,field.text];
      }
    }
    return [];
  };
  const effect = (node,code,api) => effects.push({code,api,
    line:sf.getLineAndCharacterOfPosition(node.getStart(sf)).line+1,
    fingerprint:crypto.createHash("sha256").update(code+":"+api+":"+node.getText(sf)).digest("hex")});
  const inspectEffects = node => {
    const call=ts.isCallExpression(node), construct=ts.isNewExpression(node), tagged=ts.isTaggedTemplateExpression(node);
    const env=rule.environment && property(node)==="env";
    if (!call && !construct && !tagged && !env) return;
    const expr=env ? node : (tagged ? node.tag : node.expression);
    let path=pathOf(expr);
    if (!path.length) return;
    if (["globalThis","global","window","self"].includes(path[0])) path=path.slice(1);
    const api=path.join(".");
    if (env) {
      if (api==="process.env" || api==="import.meta.env") effect(node,"ARCH_TS_ENV",api);
      return;
    }
    if (rule.clock && ((api==="Date" && (call || (construct && !node.arguments?.length))) ||
        (call && ["Date.now","performance.now"].includes(api)))) effect(node,"ARCH_TS_CLOCK",api);
    if (rule.random && call && ["Math.random","crypto.randomUUID","crypto.getRandomValues"].includes(api))
      effect(node,"ARCH_TS_RANDOM",api);
    const n=path[0]==="this"?2:1, method=path.at(-1);
    if ((call||tagged) && path.length>n && clients.has(path.slice(0,n).join(".")) && writes.has(method))
      effect(node,"ARCH_TS_CQRS_WRITE",method);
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
      if (dynamic_imports && !(ts.isStringLiteral(node.arguments[0]) || ts.isNoSubstitutionTemplateLiteral(node.arguments[0]))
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
  imports.sort((a, b) => a.line - b.line || (a.spec < b.spec ? -1 : a.spec > b.spec ? 1 : 0));
  unverifiable_imports.sort((a, b) => a.line - b.line || a.fingerprint.localeCompare(b.fingerprint));
  result[name] = {imports, http, unverifiable_imports, effects, effects_checked: !!rule};
}
process.stdout.write(JSON.stringify(result));
