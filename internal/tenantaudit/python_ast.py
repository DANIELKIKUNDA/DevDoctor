# Static only: AST parsing of supplied bytes. Never import or execute project modules.
import ast
import base64
import json
import re
import sys

payload = json.load(sys.stdin)
tables = {t["name"].lower(): t for t in payload["tables"]}
def table_for(name):
    name = name.lower()
    if name in tables:
        return tables[name]["name"]
    tail = name.rsplit(".", 1)[-1]
    if tail in tables:
        return tables[tail]["name"]
    return None

sql_start = re.compile(r"^\s*(?:(?:--[^\n]*\n|/\*[\s\S]*?\*/)\s*)*(?:SELECT|UPDATE|DELETE|INSERT|WITH|MERGE|TRUNCATE)\b", re.I)

def literal(node):
    if isinstance(node, ast.Constant) and isinstance(node.value, str):
        return node.value, False
    if isinstance(node, ast.JoinedStr):
        return "".join(v.value if isinstance(v, ast.Constant) and isinstance(v.value, str) else "__DD_DYNAMIC__" for v in node.values), True
    if isinstance(node, ast.BinOp) and isinstance(node.op, ast.Add):
        a, ad = literal(node.left)
        b, bd = literal(node.right)
        if a is not None or b is not None:
            return (a if a is not None else "__DD_DYNAMIC__") + (b if b is not None else "__DD_DYNAMIC__"), ad or bd or a is None or b is None
    if isinstance(node, ast.BinOp) and isinstance(node.op, ast.Mod):
        a, _ = literal(node.left)
        if a is not None:
            return a, True
    return None, False

def dotted(node):
    if isinstance(node, ast.Name):
        return node.id
    if isinstance(node, ast.Attribute):
        p=dotted(node.value)
        return p+"."+node.attr if p else ""
    return ""

parsed = {}
known = {}
ambiguous = set()
def add_mapping(alias, table):
    if not alias or not table:
        return
    if alias in known and known[alias] != table:
        ambiguous.add(alias)
    else:
        known[alias] = table

for table in payload["tables"]:
    for model in table.get("models") or []:
        add_mapping(model, table["name"])
        add_mapping(model.rsplit(".", 1)[-1], table["name"])

# Explicit declarative table-name mappings discovered without importing files.
for name, encoded in payload["sources"].items():
    try:
        tree = ast.parse(base64.b64decode(encoded), filename="<source>")
        nodes = list(ast.walk(tree))
        if len(nodes)>120000:
            parsed[name] = (None, "AST node limit")
            continue
        parsed[name] = (encoded, None)
        for node in nodes:
            if not isinstance(node, ast.ClassDef):
                continue
            for item in node.body:
                if isinstance(item, (ast.Assign, ast.AnnAssign)):
                    targets = item.targets if isinstance(item, ast.Assign) else [item.target]
                    if any(isinstance(t, ast.Name) and t.id=="__tablename__" for t in targets):
                        value,_ = literal(item.value)
                        if value:
                            add_mapping(node.name, table_for(value) or "__unscoped__")
    except (SyntaxError, ValueError, UnicodeError, RecursionError, MemoryError):
        parsed[name] = (None, "Python parse failed")

def analyze(tree):
    result={"sql":[], "orm":[], "unknown":[], "error":""}
    nodes=list(ast.walk(tree))
    parents={}
    for node in nodes:
        for child in ast.iter_child_nodes(node):
            parents[child]=node
    aliases={k:v for k,v in known.items() if k not in ambiguous and v in tables}
    imported={}
    sqlalchemy=False
    for n in nodes:
        if isinstance(n,ast.Import):
            for x in n.names:
                if x.name=="sqlalchemy" or x.name.startswith("sqlalchemy."):
                    sqlalchemy=True
                    imported[x.asname or x.name.split(".")[0]]=x.name
        elif isinstance(n,ast.ImportFrom):
            module=n.module or ""
            if module=="sqlalchemy" or module.startswith("sqlalchemy."):
                sqlalchemy=True
            for x in n.names:
                a=x.asname or x.name
                imported[a]=module+"."+x.name
                for candidate in (module+"."+x.name,x.name):
                    if candidate in aliases:
                        aliases[a]=aliases[candidate]
                        break

    def model(node):
        name=dotted(node)
        if not name:
            return ""
        for candidate in (name, name.split(".")[0], name.rsplit(".",1)[-1]):
            if candidate in aliases:
                return candidate
        # Model.column or Model.c.column
        parts=name.split(".")
        for i in range(len(parts)-1,0,-1):
            candidate=".".join(parts[:i])
            if candidate in aliases:
                return candidate
        return ""

    def fname(node):
        raw=dotted(node)
        if raw in imported:
            raw=imported[raw]
        return raw.rsplit(".",1)[-1]

    # Simple static aliases: aliased(Student) and Table("students", ...).
    for n in nodes:
        if isinstance(n,ast.Assign) and isinstance(n.value,ast.Call):
            fn=fname(n.value.func)
            if fn=="aliased" and n.value.args:
                m=model(n.value.args[0])
                if m:
                    for target in n.targets:
                        if isinstance(target,ast.Name): aliases[target.id]=aliases[m]
            if fn=="Table" and n.value.args:
                value,dyn=literal(n.value.args[0])
                if value and not dyn:
                    t=table_for(value)
                    if t:
                        for target in n.targets:
                            if isinstance(target,ast.Name): aliases[target.id]=t

    # Literal SQL: maximal literal/f-string/concatenation nodes only. SQL
    # comments and quoted strings are interpreted by the Go lexer.
    sql_seen=set()
    for n in nodes:
        if not isinstance(n,(ast.Constant,ast.JoinedStr,ast.BinOp)):
            continue
        parent=parents.get(n)
        if isinstance(parent,ast.Expr): # standalone strings/docstrings are not executed SQL
            continue
        if isinstance(parent,(ast.JoinedStr,ast.FormattedValue)) or (isinstance(parent,ast.BinOp) and isinstance(parent.op,(ast.Add,ast.Mod))):
            continue
        text,dyn=literal(n)
        if text and sql_start.match(text):
            key=(n.lineno,n.col_offset,text,dyn)
            if key not in sql_seen:
                sql_seen.add(key)
                result["sql"].append({"line":n.lineno,"text":text,"dynamic":dyn})

    def chain(node):
        if not isinstance(node,ast.Call):
            return []
        fn=node.func
        if isinstance(fn,ast.Attribute) and isinstance(fn.value,ast.Call):
            return chain(fn.value)+[(fn.attr,node)]
        return [(fname(fn),node)]

    def column(node):
        if not isinstance(node,ast.Attribute):
            return None
        m=model(node.value)
        if not m:
            return None
        table=tables.get(aliases[m])
        if table and node.attr.lower()==table["tenant_column"].lower():
            return m
        return None

    def bound(node):
        # Variable or literal syntactic scope only; identity provenance and
        # authorization are outside this audit.
        if isinstance(node,ast.Constant):
            return node.value is not None and not isinstance(node.value,bool)
        if isinstance(node,ast.Name):
            return node.id not in aliases
        if isinstance(node,ast.Attribute):
            return not model(node.value)
        if isinstance(node,ast.Call) and fname(node.func)=="bindparam":
            return bool(node.args)
        return False

    def assigned(node):
        p=parents.get(node)
        if not isinstance(p,(ast.Assign,ast.AnnAssign)):
            return ""
        targets=p.targets if isinstance(p,ast.Assign) else [p.target]
        return targets[0].id if len(targets)==1 and isinstance(targets[0],ast.Name) else ""

    # Don't classify incrementally rebuilt statements as definite omissions.
    modified=set()
    for n in nodes:
        if isinstance(n,ast.Call) and isinstance(n.func,ast.Attribute) and isinstance(n.func.value,ast.Name) and n.func.attr in ("where","filter","filter_by","join","values"):
            modified.add(n.func.value.id)

    known_builder=set()
    orm_seen=set()
    for n in nodes:
        if not isinstance(n,ast.Call):
            continue
        parent=parents.get(n)
        if isinstance(parent,ast.Attribute) and isinstance(parents.get(parent),ast.Call) and parents[parent].func is parent:
            continue
        calls=chain(n)
        if not calls:
            continue
        op,root=calls[0]
        ops={"select":"select","query":"select","update":"update","delete":"delete","insert":"insert","get":"select"}
        if op not in ops:
            continue
        # A recognized configured model is required before calling an ORM
        # table scoped. Generic methods alone are not sufficient.
        refs={}
        for arg in root.args:
            m=model(arg)
            if m: refs[m]=aliases[m]
        if not refs:
            # Unmapped SQLAlchemy entities are not guessed to be tenant
            # tables; report unsupported construction explicitly.
            if sqlalchemy and op != "get":
                result["unknown"].append(n.lineno)
            continue
        operation=ops[op]
        for method,call in calls:
            if method in ("join","outerjoin","select_from"):
                for arg in call.args[:1]:
                    m=model(arg)
                    if m:refs[m]=aliases[m]
        anchors=set()
        id_filters=set()
        if op=="get" and len(root.args)==2 and len(refs)==1 and bound(root.args[1]):
            id_filters.update(refs)
        links=[]
        complex_shape=bool(assigned(n) in modified)
        tenant_assignment=False
        def id_model(expr):
            if isinstance(expr,ast.Attribute) and expr.attr.lower()=="id": return model(expr.value)
            return None
        def predicate(expr,where=True):
            nonlocal complex_shape
            if isinstance(expr,ast.BoolOp) and isinstance(expr.op,ast.And):
                for value in expr.values:predicate(value,where)
            elif isinstance(expr,ast.BinOp) and isinstance(expr.op,ast.BitAnd):
                predicate(expr.left,where);predicate(expr.right,where)
            elif isinstance(expr,ast.Call) and fname(expr.func)=="and_":
                for arg in expr.args:predicate(arg,where)
            elif isinstance(expr,ast.Compare) and len(expr.ops)==1 and isinstance(expr.ops[0],ast.Eq):
                l,r=expr.left,expr.comparators[0]
                if where:
                    if id_model(l) in refs and bound(r): id_filters.add(id_model(l))
                    if id_model(r) in refs and bound(l): id_filters.add(id_model(r))
                a,b=column(l),column(r)
                if a and b:links.append((a,b))
                elif a and bound(r):anchors.add(a)
                elif b and bound(l):anchors.add(b)
                elif a or b:complex_shape=True
            elif isinstance(expr,(ast.BoolOp,ast.BinOp,ast.UnaryOp,ast.Call)):
                # OR/NOT/raw text and computed expressions are not inferred.
                complex_shape=True
        for method,call in calls:
            if method in ("where","filter"):
                for arg in call.args:predicate(arg)
            elif method=="filter_by":
                if len(refs)!=1:complex_shape=True
                else:
                    m=next(iter(refs))
                    for kw in call.keywords:
                        if kw.arg=="id" and bound(kw.value):id_filters.add(m)
                        if kw.arg==tables[refs[m]]["tenant_column"]:
                            if bound(kw.value):anchors.add(m)
                            else:complex_shape=True
            elif method=="join":
                for arg in call.args[1:]:predicate(arg,False)
            elif method=="outerjoin":
                complex_shape=True
            elif method=="values" and operation in ("insert","update"):
                for kw in call.keywords:
                    for m,t in refs.items():
                        if kw.arg==tables[t]["tenant_column"]:
                            if operation=="update":tenant_assignment=True
                            elif bound(kw.value):anchors.add(m)
                            else:complex_shape=True
                if call.args:complex_shape=True
            elif method in ("union","union_all","except_","intersect","from_statement"):
                complex_shape=True
        change=True
        while change:
            change=False
            for a,b in links:
                if a in anchors and b not in anchors:anchors.add(b);change=True
                if b in anchors and a not in anchors:anchors.add(a);change=True
        key=(n.lineno,n.col_offset,operation,tuple(sorted(refs)))
        if key in orm_seen:continue
        orm_seen.add(key)
        if assigned(n):known_builder.add(assigned(n))
        result["orm"].append({"line":n.lineno,"operation":operation,
            "refs":[{"name":t,"scoped":m in anchors,"id_filtered":m in id_filters} for m,t in sorted(refs.items())],
            "uncertain":complex_shape,"tenant_assignment":tenant_assignment})

    # A direct ORM construction submitted to add() is an INSERT candidate.
    for n in nodes:
        if not isinstance(n,ast.Call) or fname(n.func)!="add" or not n.args or not isinstance(n.args[0],ast.Call):
            continue
        obj=n.args[0];m=model(obj.func)
        if not m:continue
        table=aliases[m];column_name=tables[table]["tenant_column"]
        kw=next((k for k in obj.keywords if k.arg==column_name),None)
        result["orm"].append({"line":n.lineno,"operation":"insert","refs":[{"name":table,"scoped":bool(kw and bound(kw.value))}],
            "uncertain":bool(obj.args or any(k.arg is None for k in obj.keywords)),"tenant_assignment":False})

    # Unknown database-execution expressions are explicitly NOT certified.
    # Restrict detection to common database receivers or SQLAlchemy imports,
    # and skip known fixed literals/builders to reduce noise.
    fixed_sql_vars=set()
    for q in nodes:
        if isinstance(q,ast.Assign):
            text,_=literal(q.value)
            if text and sql_start.match(text):
                for target in q.targets:
                    if isinstance(target,ast.Name):fixed_sql_vars.add(target.id)
    for n in nodes:
        if not isinstance(n,ast.Call) or not n.args:
            continue
        fn=fname(n.func)
        if fn not in ("execute","executemany","text","scalar","scalars","read_sql","read_sql_query"):
            continue
        receiver=dotted(n.func.value).lower() if isinstance(n.func,ast.Attribute) else ""
        if not sqlalchemy and fn not in ("text","read_sql","read_sql_query") and not any(x in receiver for x in ("conn","cursor","session","db")):
            continue
        arg=n.args[0]
        value,_=literal(arg)
        if value and sql_start.match(value):continue
        if isinstance(arg,ast.Name) and arg.id in known_builder:continue
        if isinstance(arg,ast.Call) and (fname(arg.func)=="text" or chain(arg)[0][0] in ("select","update","delete","insert","query")):continue
        if isinstance(arg,ast.Name) and arg.id in fixed_sql_vars:
            continue
        result["unknown"].append(n.lineno)
    result["unknown"]=sorted(result["unknown"])
    result["sql"].sort(key=lambda x:x["line"])
    result["orm"].sort(key=lambda x:(x["line"],x["operation"]))
    return result

output={}
for name,(encoded,error) in parsed.items():
    if error:
        output[name]={"error":error}
    else:
        try:
            tree=ast.parse(base64.b64decode(encoded),filename="<source>")
            output[name]=analyze(tree)
        except (SyntaxError, UnicodeError, RecursionError, ValueError, TypeError, AttributeError, IndexError, MemoryError):
            output[name]={"error":"AST analysis incomplete"}
json.dump(output,sys.stdout,separators=(",",":"))
