// Embedded static parser. TypeScript is an explicitly trusted, external
// provider; the audited project is never require()'d or run.
const fs = require("node:fs");
const ts = require(process.argv[1]);
const crypto = require("node:crypto");
const {sources, http_files, dynamic_imports} = JSON.parse(fs.readFileSync(0, "utf8"));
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
  let checker;
  if (httpFiles.has(name) || dynamic_imports) {
    const opts = {noLib: true, noResolve: true, types: [], allowJs: true, target: ts.ScriptTarget.Latest};
    const host = {
      getSourceFile: file => file === name ? sf : undefined,
      getDefaultLibFileName: () => "", writeFile: () => {},
      getCurrentDirectory: () => "", getDirectories: () => [],
      fileExists: file => file === name, readFile: () => undefined,
      getCanonicalFileName: file => file, useCaseSensitiveFileNames: () => true,
      getNewLine: () => "\n",
    };
    checker = ts.createProgram([name], opts, host).getTypeChecker();
  }
  const globalIdentifier = node => {
    if (!ts.isIdentifier(node)) return false;
    const symbol = checker.getSymbolAtLocation(node);
    return !symbol || !(symbol.declarations || []).length;
  };
  const unwrap = n => {
    while (ts.isParenthesizedExpression(n) || ts.isNonNullExpression(n)
      || ts.isAsExpression(n) || ts.isTypeAssertionExpression(n)) n = n.expression;
    return n;
  };
  const apiName = expr => {
    expr = unwrap(expr);
    if (ts.isIdentifier(expr) && globalIdentifier(expr)) return expr.text;
    if (ts.isPropertyAccessExpression(expr) || ts.isElementAccessExpression(expr)) {
      const receiver = unwrap(expr.expression);
      if (!ts.isIdentifier(receiver) || !["globalThis", "window", "self", "global"].includes(receiver.text) || !globalIdentifier(receiver)) return "";
      if (ts.isPropertyAccessExpression(expr)) return expr.name.text;
      if (expr.argumentExpression && ts.isStringLiteral(expr.argumentExpression)) return expr.argumentExpression.text;
    }
    return "";
  };
  const add = (node) => {
    if (node && (ts.isStringLiteral(node) || ts.isNoSubstitutionTemplateLiteral(node))) {
      imports.push({spec: node.text, line: sf.getLineAndCharacterOfPosition(node.getStart(sf)).line + 1});
    }
  };
  const visit = (node) => {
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
    if (httpFiles.has(name) && checker && (ts.isCallExpression(node) || ts.isNewExpression(node))) {
      const api = apiName(node.expression);
      if ((ts.isCallExpression(node) && api === "fetch") ||
          (ts.isNewExpression(node) && api === "XMLHttpRequest")) {
        http.push({api, line: sf.getLineAndCharacterOfPosition(node.getStart(sf)).line + 1,
          fingerprint: crypto.createHash("sha256").update(node.getText(sf)).digest("hex")});
      }
    }
    ts.forEachChild(node, visit);
  };
  visit(sf);
  imports.sort((a, b) => a.line - b.line || (a.spec < b.spec ? -1 : a.spec > b.spec ? 1 : 0));
  unverifiable_imports.sort((a, b) => a.line - b.line || a.fingerprint.localeCompare(b.fingerprint));
  result[name] = {imports, http, unverifiable_imports};
}
process.stdout.write(JSON.stringify(result));
