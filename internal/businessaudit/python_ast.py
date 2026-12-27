import ast, json, sys, base64, re
payload = json.load(sys.stdin)
money = set(payload["vocabulary"]["money"])
metrics = set(payload["vocabulary"]["metrics"])
technical_age = set(payload["vocabulary"]["technical_age"])
noise = {"validate","validation","format","serialize","deserialize","render","display","parse","build","wire","configure","setup","to_dto","from_dto"}
def words(name):
    return set(re.split(r'[\W_]+',re.sub(r'([a-z])([A-Z])',r'\1_\2',name).lower()))
def metric_words(name, context):
    w=words(name)
    if "age" in w and (w & technical_age or w=={"age"} and context): w.discard("age")
    return w
def names(node, context=False):
    out = set()
    for n in ast.walk(node):
        if isinstance(n,ast.Name): out |= metric_words(n.id,context)
        if isinstance(n,ast.Attribute): out |= metric_words(n.attr,context)
    return out
def numeric(node):
    return isinstance(node,ast.Constant) and type(node.value) in (int,float)
class Visitor(ast.NodeVisitor):
    def __init__(self,path): self.signals=set(); self.technical=bool(words(path)&technical_age)
    def emit(self,code,node): self.signals.add((node.lineno,code))
    def visit_FunctionDef(self,node):
        if not words(node.name)&noise:
            prior=self.technical; self.technical=prior or bool(words(node.name)&technical_age)
            self.generic_visit(node); self.technical=prior
    visit_AsyncFunctionDef=visit_FunctionDef
    def visit_BinOp(self,node):
        if isinstance(node.op,(ast.Add,ast.Sub,ast.Mult,ast.Div,ast.FloorDiv,ast.Mod,ast.Pow)) and names(node)&money:
            self.emit("BUSINESS_MONEY_CALCULATION",node)
        self.generic_visit(node)
    def visit_Compare(self,node):
        if any(isinstance(op,(ast.Lt,ast.LtE,ast.Gt,ast.GtE)) for op in node.ops) and any(numeric(n) for n in [node.left]+node.comparators) and names(node,self.technical)&metrics:
            self.emit("BUSINESS_FIXED_THRESHOLD",node)
        self.generic_visit(node)
    def visit_If(self,node):
        criteria=[n for n in ast.walk(node.test) if isinstance(n,ast.Compare) and names(n,self.technical)&metrics]
        if len(criteria)>=3 and len(names(node.test,self.technical)&metrics)>=2: self.emit("BUSINESS_COMPLEX_CONDITION",node)
        self.generic_visit(node)
out={}
for path, data in payload["sources"].items():
    try:
        v=Visitor(path); v.visit(ast.parse(base64.b64decode(data), filename="<source>"))
        out[path]={"signals":[{"line":l,"code":c} for l,c in sorted(v.signals)][:2000], "total":len(v.signals)}
    except (SyntaxError,ValueError,RecursionError,UnicodeError,MemoryError):
        out[path]={"error":"syntax_or_resource"}
json.dump(out,sys.stdout)
