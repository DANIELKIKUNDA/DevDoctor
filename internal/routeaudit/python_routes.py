# Static FastAPI route inventory. Never execute or import the candidate.
import ast, hashlib, struct
import base64
import json
import sys

METHODS = {"get", "post", "put", "patch", "delete", "head", "options", "trace", "connect"}

def response_shape(fn):
    ids=[]
    body = fn.body
    if len(body) != 1 or not isinstance(body[0], ast.Return):
        return ""
    fields = {}
    def visit(value,name,depth):
        if depth>8 or len(fields)>=256 or name in fields:
            return False
        if isinstance(value,ast.Dict):
            fields[name]="object"
            if len(value.keys)>64:return False
            for k,v in zip(value.keys,value.values):
                if not isinstance(k,ast.Constant) or not isinstance(k.value,str):return False
                key=k.value
                if not key.isascii() or not key.isidentifier() or len(key)>64:return False
                if not visit(v,key if name=="$" else name+"."+key,depth+1):return False
        elif isinstance(value,ast.List):
            fields[name]="array"
            if len(value.elts)>64:return False
            for i,v in enumerate(value.elts):
                if isinstance(v,ast.Starred) or not visit(v,f"{name}[{i}]",depth+1):return False
        elif isinstance(value,ast.Constant) or (isinstance(value,ast.UnaryOp) and isinstance(value.op,ast.USub) and isinstance(value.operand,ast.Constant) and type(value.operand.value) in (int,float)):
            if isinstance(value,ast.UnaryOp):value=ast.Constant(-value.operand.value)
            x=value.value
            raw=None
            if isinstance(x,str):raw=("s"+x).encode()
            elif x is None or isinstance(x,bool):raw=json.dumps(x).encode()
            elif type(x) in (int,float) and abs(x)<=9007199254740991:raw=b"n"+struct.pack(">d",x or 0)
            if raw is not None:ids.append("@"+name+":"+hashlib.sha256(raw).hexdigest())
            fields[name]={str:"string",bool:"boolean",int:"integer",float:"number",type(None):"null"}.get(type(value.value),"?")
        else:fields[name]="?"
        return True
    if not visit(body[0].value,"$",0) or fields["$"]=="?":return ""
    return " ".join([k+":"+v for k,v in fields.items()]+ids)

def arg(call, key, pos=None):
    for k in call.keywords:
        if k.arg == key:
            return k.value
    if pos is not None and len(call.args) > pos:
        return call.args[pos]

def string(n, default=None):
    if n is None:
        return default
    return n.value if isinstance(n, ast.Constant) and isinstance(n.value, str) else None

def name(n):
    if isinstance(n, ast.Name):
        return n.id
    if isinstance(n, ast.Attribute) and isinstance(n.value, ast.Name):
        return n.value.id + "." + n.attr
    return None

class Scope:
    def __init__(self, parent=None):
        self.parent = parent
        self.bindings = {}
    def put(self, key, value):
        # Multiple distinct assignments are not inferred as a unique binding.
        old = self.bindings.get(key)
        self.bindings[key] = value if old is None or old == value else ("ambiguous",)
    def get(self, key):
        if key in self.bindings:
            return self.bindings[key]
        return self.parent.get(key) if self.parent else None

def scan(file, tree):
    out = {"nodes": [], "declarations": [], "mounts": [], "unresolved": [], "unsupported": []}
    def note(n, code, message, unsupported=False):
        out["unsupported" if unsupported else "unresolved"].append({"line": n.lineno, "code": code, "message": message})
    def own_nodes(seq):
        stack = list(reversed(seq))
        while stack:
            n = stack.pop()
            yield n
            if not isinstance(n, (ast.FunctionDef, ast.AsyncFunctionDef, ast.ClassDef, ast.Lambda)):
                stack.extend(reversed(list(ast.iter_child_nodes(n))))
    def lookup(scope, value):
        x = name(value)
        if x is None: return None
        if "." in x:
            a, b = x.split(".", 1)
            v = scope.get(a)
            if v and v[0] == "module":
                if v[1] == "fastapi" and b in {"FastAPI", "APIRouter"}: return ("ctor", b)
                return ("import", v[1], b)
        return scope.get(x)
    def observe_scope(seq, parent=None, parameters=()):
        scope = Scope(parent)
        for p in parameters: scope.put(p, ("other",))
        items = list(own_nodes(seq))
        # First collect recognized imports (no source code execution).
        for n in items:
            if isinstance(n, ast.ImportFrom):
                module = "." * n.level + (n.module or "")
                for a in n.names:
                    if module == "fastapi" and a.name in {"FastAPI", "APIRouter"}:
                        scope.put(a.asname or a.name, ("ctor", a.name))
                    else:
                        scope.put(a.asname or a.name, ("import", module, a.name))
            elif isinstance(n, ast.Import):
                for a in n.names:
                    scope.put(a.asname or a.name.split(".")[0], ("module", a.name if a.asname else a.name.split(".")[0]))
        created = []
        for n in items:
            if isinstance(n, ast.Assign):
                targets, value = n.targets, n.value
            elif isinstance(n, ast.AnnAssign):
                targets, value = [n.target], n.value
            else: continue
            for t in targets:
                if not isinstance(t, ast.Name): continue
                binding = lookup(scope, value.func) if isinstance(value, ast.Call) else None
                if binding and binding[0] == "ctor":
                    kind = "router" if binding[1] == "APIRouter" else "app"
                    prefix = string(arg(value, "prefix"), "") if kind == "router" else ""
                    id = f"{file}:{n.lineno}:{t.id}"
                    node = {"id": id, "name": t.id, "framework": "fastapi", "kind": kind, "prefix": prefix or "",
                            "known": prefix is not None, "line": n.lineno, "exports": [t.id] if parent is None else []}
                    created.append((t.id,node))
                    scope.put(t.id, ("node", id))
                else:
                    scope.put(t.id, ("other",))
        # Rebound objects are not credited as uniquely recognized constructors.
        for key,node in created:
            if scope.get(key) == ("node",node["id"]):
                out["nodes"].append(node)
            else:
                note(tree.body[0] if not seq else seq[0], "ROUTER_BINDING_AMBIGUOUS", "Objet routeur réaffecté ou ambigu.")
        def emit_route(owner, call, method, methods_arg=None,shape=""):
            if owner is None or owner[0] != "node":
                note(call,"ROUTER_UNRESOLVED","Objet FastAPI routeur non résolu.")
                return
            path = string(arg(call,"path",0))
            methods = [method.upper()] if method else None
            if methods_arg is not None:
                if isinstance(methods_arg,(ast.List,ast.Tuple)):
                    methods=[string(x) for x in methods_arg.elts]
                    if not methods or any(v is None for v in methods): methods=None
                else: methods=None
            if methods is None:
                note(call,"METHOD_DYNAMIC","Méthode de route calculée ou non vérifiable.");return
            status=arg(call,"status_code")
            code=str(status.value) if isinstance(status,ast.Constant) and type(status.value)==int and 100<=status.value<600 else ""
            for m in methods:
                out["declarations"].append({"instance":owner[1],"method":m.upper(),"path":path or "",
                                            "status":code,"response_shape":shape,"known":path is not None,"line":call.lineno})
        def decoration(d,fn):
            if not isinstance(d, ast.Call) or not isinstance(d.func,ast.Attribute):return
            method=d.func.attr
            if method not in METHODS|{"api_route","websocket"}:return
            owner=lookup(scope,d.func.value)
            if owner and owner[0]=="node":
                if method=="websocket":
                    note(d,"WEBSOCKET_UNSUPPORTED","Route WebSocket hors périmètre HTTP.",True);return
                if method=="api_route":
                    emit_route(owner,d,"GET",arg(d,"methods"),response_shape(fn))
                else:emit_route(owner,d,method,shape=response_shape(fn))
            elif isinstance(d.func.value,ast.Name) and ("router" in d.func.value.id.lower() or d.func.value.id=="app"):
                note(d,"ROUTER_UNRESOLVED","Décorateur de route sur un objet non résolu.")
        for n in items:
            if isinstance(n,(ast.FunctionDef,ast.AsyncFunctionDef)):
                for d in n.decorator_list:decoration(d,n)
                args=n.args
                ps=[a.arg for a in [*args.posonlyargs,*args.args,*args.kwonlyargs]]
                if args.vararg:ps.append(args.vararg.arg)
                if args.kwarg:ps.append(args.kwarg.arg)
                observe_scope(n.body,scope,ps)
            elif isinstance(n,ast.ClassDef):
                observe_scope(n.body,scope)
            elif isinstance(n,ast.Call) and isinstance(n.func,ast.Attribute):
                owner=lookup(scope,n.func.value)
                meth=n.func.attr
                if not owner or owner[0]!="node":continue
                if meth=="add_api_route":
                    emit_route(owner,n,"GET",arg(n,"methods"))
                elif meth in {"include_router","mount"}:
                    child=lookup(scope,arg(n,"router",0) if meth=="include_router" else arg(n,"app",1))
                    prefix=string(arg(n,"prefix"),"") if meth=="include_router" else string(arg(n,"path",0))
                    if not child or child[0] not in {"node","import"}:
                        note(n,"ROUTER_UNRESOLVED","Rattachement d'un routeur FastAPI non résolu.");continue
                    mount={"parent":owner[1],"prefix":prefix or "","known":prefix is not None,"line":n.lineno,"language":"python"}
                    if child[0]=="node":mount["child"]=child[1]
                    else:mount["module"],mount["symbol"]=child[1:]
                    out["mounts"].append(mount)
                elif meth=="add_api_websocket_route":
                    note(n,"WEBSOCKET_UNSUPPORTED","Route WebSocket hors périmètre HTTP.",True)
    observe_scope(tree.body)
    return out

sources = json.load(sys.stdin)
results = {}
for filename,item in sources.items():
    try:
        tree=ast.parse(base64.b64decode(item["data"]),filename=filename)
        results[filename]=scan(filename,tree)
    except (SyntaxError,ValueError,RecursionError,TypeError):
        results[filename]={"error":True}
json.dump(results,sys.stdout)
