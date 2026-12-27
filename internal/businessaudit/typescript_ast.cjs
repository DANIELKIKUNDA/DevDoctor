// Trusted static parser; never evaluate candidate text or load its config.
const ts=require(process.argv[1]);
const payload=JSON.parse(require('fs').readFileSync(0,'utf8'));
const sources=payload.sources;
const money=new Set(payload.vocabulary.money);
const metrics=new Set(payload.vocabulary.metrics);
const technicalAge=new Set(payload.vocabulary.technical_age);
const noise=new Set('validate validation format serialize deserialize render display parse build wire configure setup to_dto from_dto'.split(' '));
const words=s=>String(s||'').replace(/([a-z])([A-Z])/g,'$1_$2').toLowerCase().split(/[^\p{L}\p{N}]+/u);
const has=(a,b)=>[...a].some(v=>b.has(v));
function ids(n){const r=new Set();let technical=has(words(n.getSourceFile().fileName),technicalAge);for(let p=n.parent;p;p=p.parent){if((ts.isFunctionDeclaration(p)||ts.isMethodDeclaration(p))&&p.name&&has(words(p.name.getText()),technicalAge))technical=true}function visit(x){if(ts.isIdentifier(x)){const tokens=words(x.text);for(const w of tokens){if(w==="age"&&(has(tokens,technicalAge)||tokens.length===1&&technical))continue;r.add(w)}}ts.forEachChild(x,visit)}visit(n);return r}
const arith=new Set([ts.SyntaxKind.PlusToken,ts.SyntaxKind.MinusToken,ts.SyntaxKind.AsteriskToken,ts.SyntaxKind.SlashToken,ts.SyntaxKind.PercentToken,ts.SyntaxKind.AsteriskAsteriskToken]);
const compare=new Set([ts.SyntaxKind.LessThanToken,ts.SyntaxKind.LessThanEqualsToken,ts.SyntaxKind.GreaterThanToken,ts.SyntaxKind.GreaterThanEqualsToken]);
function numeric(n){return ts.isNumericLiteral(n)||(ts.isPrefixUnaryExpression(n)&&n.operator===ts.SyntaxKind.MinusToken&&ts.isNumericLiteral(n.operand))}
function isComparison(n){return ts.isBinaryExpression(n)&&compare.has(n.operatorToken.kind)&&has(ids(n),metrics)}
const out=Object.create(null);
for(const [file,b64] of Object.entries(sources)){
 try{
  const sf=ts.createSourceFile(file,Buffer.from(b64,'base64').toString('utf8'),ts.ScriptTarget.Latest,true);
  if(sf.parseDiagnostics.length){out[file]={error:'syntax'};continue}
  const signals=new Map();
  const emit=(code,n)=>{const line=sf.getLineAndCharacterOfPosition(n.getStart(sf)).line+1;signals.set(line+':'+code,{line,code})};
  function condition(n){let count=0;function visit(x){if(isComparison(x))count++;ts.forEachChild(x,visit)}visit(n);if(count>=3&&[...ids(n)].filter(x=>metrics.has(x)).length>=2)emit('BUSINESS_COMPLEX_CONDITION',n)}
  function visit(n){
   if(ts.isJsxElement(n)||ts.isJsxSelfClosingElement(n)||ts.isJsxFragment(n))return;
   if((ts.isFunctionDeclaration(n)||ts.isMethodDeclaration(n)||ts.isVariableDeclaration(n)||ts.isPropertyAssignment(n))&&n.name&&has(words(n.name.getText(sf)),noise))return;
   if(ts.isBinaryExpression(n)){
    if(arith.has(n.operatorToken.kind)&&has(ids(n),money))emit('BUSINESS_MONEY_CALCULATION',n);
    if(isComparison(n)&&(numeric(n.left)||numeric(n.right)))emit('BUSINESS_FIXED_THRESHOLD',n);
   }
   if(ts.isIfStatement(n)||ts.isConditionalExpression(n))condition(n.expression||n.condition);
   ts.forEachChild(n,visit);
  }
  visit(sf);
  const all=[...signals.values()].sort((a,b)=>a.line-b.line||a.code.localeCompare(b.code));
  out[file]={signals:all.slice(0,2000),total:all.length};
 } catch(e){out[file]={error:'syntax_or_resource'}}
}
process.stdout.write(JSON.stringify(out));
