import ast, json, sys, base64, re
money = {"amount","price","fee","fees","tax","discount","balance","salary","payment","total","montant","prix","solde","frais","taxe","remise","salaire","paiement"}
metrics = money | {"age","score","grade","retards","lateness","absence","absences","credits","quantity","quantite","stock","capacity","seats","points","note","notes","moyenne","average","attendance"}
noise = {"validate","validation","format","serialize","deserialize","render","display","parse","build","wire","configure","setup","to_dto","from_dto"}
def words(name):
    return set(re.sub(r'([a-z])([A-Z])',r'\1_\2',name).lower().split('_'))
def names(node):
    out = set()
    for n in ast.walk(node):
        if isinstance(n,ast.Name): out |= words(n.id)
        if isinstance(n,ast.Attribute): out |= words(n.attr)
    return out
def numeric(node):
    return isinstance(node,ast.Constant) and type(node.value) in (int,float)
class Visitor(ast.NodeVisitor):
    def __init__(self): self.signals=set()
    def emit(self,code,node): self.signals.add((node.lineno,code))
    def visit_FunctionDef(self,node):
        if not words(node.name)&noise: self.generic_visit(node)
    visit_AsyncFunctionDef=visit_FunctionDef
    def visit_BinOp(self,node):
        if isinstance(node.op,(ast.Add,ast.Sub,ast.Mult,ast.Div,ast.FloorDiv,ast.Mod,ast.Pow)) and names(node)&money:
            self.emit("BUSINESS_MONEY_CALCULATION",node)
        self.generic_visit(node)
    def visit_Compare(self,node):
        if any(isinstance(op,(ast.Lt,ast.LtE,ast.Gt,ast.GtE)) for op in node.ops) and any(numeric(n) for n in [node.left]+node.comparators) and names(node)&metrics:
            self.emit("BUSINESS_FIXED_THRESHOLD",node)
        self.generic_visit(node)
    def visit_If(self,node):
        criteria=[n for n in ast.walk(node.test) if isinstance(n,ast.Compare) and names(n)&metrics]
        if len(criteria)>=3 and len(names(node.test)&metrics)>=2: self.emit("BUSINESS_COMPLEX_CONDITION",node)
        self.generic_visit(node)
out={}
for path, data in json.load(sys.stdin).items():
    try:
        v=Visitor(); v.visit(ast.parse(base64.b64decode(data), filename="<source>"))
        out[path]={"signals":[{"line":l,"code":c} for l,c in sorted(v.signals)][:2000], "total":len(v.signals)}
    except (SyntaxError,ValueError,RecursionError,UnicodeError,MemoryError):
        out[path]={"error":"syntax_or_resource"}
json.dump(out,sys.stdout)
