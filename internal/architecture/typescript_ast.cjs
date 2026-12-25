// Embedded static parser. TypeScript is an explicitly trusted, external
// provider; the audited project is never require()'d or run.
const fs = require("node:fs");
const ts = require(process.argv[1]);
const sources = JSON.parse(fs.readFileSync(0, "utf8"));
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
  const imports = [];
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
    }
    ts.forEachChild(node, visit);
  };
  visit(sf);
  imports.sort((a, b) => a.line - b.line || (a.spec < b.spec ? -1 : a.spec > b.spec ? 1 : 0));
  result[name] = {imports};
}
process.stdout.write(JSON.stringify(result));
