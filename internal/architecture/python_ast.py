# Embedded static analyzer. Input is base64 source bytes; never imports audited modules.
import ast
import base64
import gc
import json
import hashlib
import re
import sys

SQL = re.compile(
    r"^\s*(?:--[^\n]*\n\s*)*(?:"
    r"SELECT\s+[\s\S]+?\s+FROM\s|"
    r"INSERT\s+INTO\s|UPDATE\s+[\w.\"{}]+\s+[\s\S]*?\bSET\s|"
    r"DELETE\s+FROM\s|WITH\s+\w+\s*(?:\([^)]*\)\s*)?AS\s*\(|"
    r"MERGE\s+INTO\s|TRUNCATE\s|LOCK\s+TABLE\s)",
    re.IGNORECASE,
)
# Lex SQL-like literals before matching writes: ignore quoted data/identifiers
# and comments rather than treating "SELECT 'DELETE FROM ...'" as a mutation.
# "Select one from the list" is a sentence shown to a person, not a query.
PROSE = re.compile(r"^\s*SELECT\b[^;=*(]*?\sFROM\s+(?:the|this|these|those|your|our)\s+[a-z]", re.IGNORECASE)

def looks_sql(value):
    return bool(SQL.match(value)) and not PROSE.match(value)

SQL_TOKENS = re.compile(
    r"--[^\n]*|/\*[\s\S]*?\*/|\$(?P<tag>[A-Za-z_]\w*|)\$[\s\S]*?\$(?P=tag)\$"
    r"|(?:[eE])?'(?:''|\\.|[^'])*'|\"(?:\"\"|[^\"])*\"|\{x\}|[A-Za-z_][\w$]*|[^\s]",
)
WRITE_START = re.compile(r"^(?:SELECT|WITH|INSERT|UPDATE|DELETE|MERGE|TRUNCATE|LOCK|CREATE|ALTER|DROP|COPY|CALL|DO|GRANT|REVOKE|REFRESH|EXPLAIN|VACUUM|REINDEX|COMMENT)\b")
WRITE_SEQUENCE = re.compile(
    r"\b(?:INSERT INTO|DELETE FROM|MERGE INTO|UPDATE [\w. <>()]+? SET|"
    r"TRUNCATE(?: TABLE)?|LOCK TABLE|FOR (?:NO KEY )?UPDATE|FOR (?:KEY )?SHARE|"
    r"CREATE (?:TEMP(?:ORARY)? |UNLOGGED )?(?:TABLE|INDEX|VIEW|SCHEMA|FUNCTION|PROCEDURE|SEQUENCE|TYPE)|"
    r"ALTER (?:TABLE|INDEX|VIEW|SCHEMA|FUNCTION|PROCEDURE|SEQUENCE|TYPE)|"
    r"DROP (?:TABLE|INDEX|VIEW|SCHEMA|FUNCTION|PROCEDURE|SEQUENCE|TYPE)|"
    r"REFRESH MATERIALIZED VIEW|COMMENT ON)\b"
)

def looks_mutating_sql(value):
    tokens = []
    for match in SQL_TOKENS.finditer(value):
        token = match.group()
        if token.startswith(("--", "/*")):
            continue
        if token.startswith(("'", '"', "$", "{x}")) or token[:2].lower() == "e'":
            tokens.append("<>")
        else:
            tokens.append(token.upper())
    # Match command keywords only in SQL-looking strings, allowing semicolons,
    # data-modifying CTEs, and locking reads. Punctuation separates identifiers.
    text = " ".join(tokens)
    if not WRITE_START.match(text):
        return False
    # CALL/DO, COPY and privilege changes are conservatively treated as
    # potentially mutating. SELECT INTO creates a relation (PostgreSQL).
    return bool(WRITE_SEQUENCE.search(text)
                or re.search(r"(?:^|; )\s*(?:CALL|DO|COPY|GRANT|REVOKE|VACUUM|REINDEX)\b", text)
                or re.search(r"(?:^|; |\) )SELECT\b[^;]*\bINTO\b", text)
                or re.search(r"\b(?:NEXTVAL|SETVAL|PG_NOTIFY|PG_LOGICAL_EMIT_MESSAGE|LO_CREATE|LO_CREAT|LO_UNLINK|LO_PUT|LO_FROM_BYTEA|LOWRITE|PG_(?:TRY_)?ADVISORY_(?:XACT_)?LOCK(?:_SHARED)?) \(", text))

def literal_value(node):
    if isinstance(node, ast.Constant) and isinstance(node.value, str):
        return node.value
    if isinstance(node, ast.JoinedStr):
        return "".join(part.value if isinstance(part, ast.Constant) and isinstance(part.value, str) else "{x}" for part in node.values)
    if isinstance(node, ast.BinOp) and isinstance(node.op, ast.Add):
        left, right = literal_value(node.left), literal_value(node.right)
        if left is not None and right is not None:
            return left + right
    return None

def fingerprint(node):
    return hashlib.sha256(ast.dump(node, include_attributes=False).encode("utf-8")).hexdigest()


# Direct SQLAlchemy imports and explicitly typed/constructed Session/Table
# objects. No package import, execution or arbitrary method-name guessing.
CORE_MUTATIONS = {"insert", "update", "delete"}
SESSION_MUTATIONS = {"add", "add_all", "delete", "merge", "flush",
                     "bulk_save_objects", "bulk_insert_mappings", "bulk_update_mappings"}
SESSION_TYPES = {"sqlalchemy.orm.Session", "sqlalchemy.orm.session.Session",
                 "sqlalchemy.ext.asyncio.AsyncSession", "sqlalchemy.ext.asyncio.session.AsyncSession"}
TABLE_TYPES = {"sqlalchemy.Table", "sqlalchemy.sql.schema.Table"}
CORE_MODULES = {"sqlalchemy", "sqlalchemy.sql", "sqlalchemy.sql.expression", "sqlalchemy.sql.dml"}

def orm_writes(tree):
    """Resolve declarations per lexical scope. Never evaluate application code."""
    found = []
    sessions, tables = "<session>", "<table>"

    class Visitor(ast.NodeVisitor):
        def __init__(self, env, fields=None):
            self.env = env
            self.fields = fields

        def value(self, expr):
            if isinstance(expr, ast.Name):
                return self.env.get(expr.id, "")
            if isinstance(expr, ast.Attribute):
                parent = self.value(expr.value)
                if parent == "<self>" and self.fields is not None:
                    return self.fields.get(expr.attr, "")
                return parent + "." + expr.attr if parent else ""
            if isinstance(expr, ast.Call):
                return self.instance(self.value(expr.func))
            return ""

        def instance(self, name):
            if name in SESSION_TYPES:
                return sessions
            if name in TABLE_TYPES:
                return tables
            return ""

        def annotation(self, expr):
            if isinstance(expr, ast.Constant) and isinstance(expr.value, str):
                try:
                    expr = ast.parse(expr.value, mode="eval").body
                except (SyntaxError, ValueError, RecursionError):
                    return ""
            return self.instance(self.value(expr))

        def bind(self, target, value):
            if isinstance(target, ast.Name):
                self.env[target.id] = value
            elif isinstance(target, (ast.List, ast.Tuple)):
                for item in target.elts:
                    self.bind(item, "")
            elif isinstance(target, ast.Attribute) and self.value(target.value) == "<self>":
                if self.fields is not None:
                    self.fields[target.attr] = value

        def visit_Import(self, node):
            for name in node.names:
                head = name.name.split(".")[0]
                self.env[name.asname or head] = name.name if name.asname else head

        def visit_ImportFrom(self, node):
            for name in node.names:
                self.env[name.asname or name.name] = (
                    node.module + "." + name.name if node.module and not node.level else "")

        def visit_Assign(self, node):
            self.visit(node.value)
            value = self.value(node.value)
            for target in node.targets:
                self.visit(target)
                self.bind(target, value)

        def visit_AnnAssign(self, node):
            self.generic_visit(node)
            self.bind(node.target, self.annotation(node.annotation) or self.value(node.value))

        def visit_withitem(self, node):
            self.generic_visit(node)
            self.bind(node.optional_vars, self.value(node.context_expr))

        def visit_ClassDef(self, node):
            for expr in scope_header(node):
                self.visit(expr)
            fields = {}
            methods = []
            body = Visitor(dict(self.env), fields)
            for item in node.body:
                if isinstance(item, (ast.FunctionDef, ast.AsyncFunctionDef)):
                    methods.append(item)
                else:
                    body.visit(item)
            # Each method inherits only the class declarations and constructor.
            for method in sorted(methods, key=lambda m: m.name != "__init__"):
                local = fields if method.name == "__init__" else dict(fields)
                Visitor(dict(self.env), local).function(method, True)
            self.env[node.name] = ""

        def function(self, node, method=False):
            for expr in scope_header(node):
                self.visit(expr)
            args = node.args
            body = [node.body] if isinstance(node, ast.Lambda) else node.body
            declared = ImportScope()
            classify_scope(declared, body, args)
            env = dict(self.env)
            for key in declared.bindings.keys() - declared.globals - declared.nonlocals:
                env.pop(key, None)
            for i, arg in enumerate([*args.posonlyargs, *args.args, *args.kwonlyargs]):
                env[arg.arg] = ("<self>" if method and i == 0 and arg.arg == "self"
                                else self.annotation(arg.annotation))
            child = Visitor(env, self.fields if method else dict(self.fields or {}))
            for item in body:
                child.visit(item)

        visit_FunctionDef = visit_AsyncFunctionDef = visit_Lambda = function

        def comprehension(self, node):
            child = Visitor(dict(self.env), self.fields)
            for gen in node.generators:
                child.visit(gen.iter)
                child.bind(gen.target, "")
                for cond in gen.ifs:
                    child.visit(cond)
            if isinstance(node, ast.DictComp):
                child.visit(node.key)
                child.visit(node.value)
            else:
                child.visit(node.elt)

        visit_ListComp = visit_SetComp = visit_DictComp = visit_GeneratorExp = comprehension

        def visit_Call(self, node):
            module, _, member = self.value(node.func).rpartition(".")
            if ((module in CORE_MODULES and member in CORE_MUTATIONS)
                    or (module == sessions and member in SESSION_MUTATIONS)
                    or (module == tables and member in CORE_MUTATIONS)):
                found.append({"line": node.lineno, "fingerprint": fingerprint(node)})
            elif (isinstance(node.func, ast.Attribute) and node.func.attr == "commit"
                    and not node.args and not node.keywords):
                # A read never needs commit(), whatever the receiver is called.
                found.append({"line": node.lineno, "fingerprint": fingerprint(node)})
            self.generic_visit(node)

    Visitor({}).visit(tree)
    return found


# Lexical name collection for the supported import APIs. Scope-local declarations
# (including parameters) shadow outer aliases and builtins; an unrelated method
# with the name import_module is not a dynamic import. This is not a data-flow
# proof: aliases introduced via assignments, reflection and monkeypatching cannot
# be inferred reliably and are not guessed.
class ImportScope:
    def __init__(self, parent=None, class_scope=False):
        self.parent = parent
        self.class_scope = class_scope
        self.bindings = {}
        self.globals = set()
        self.nonlocals = set()

    def bind(self, name, kind="other"):
        self.bindings.setdefault(name, set()).add(kind)

    def resolve(self, name):
        if name in self.globals and self.parent:
            root = self.parent
            while root.parent:
                root = root.parent
            return root.resolve(name)
        if name in self.nonlocals and self.parent:
            return self.parent.resolve(name)
        if name in self.bindings:
            kinds = self.bindings[name]
            return next(iter(kinds)) if len(kinds) == 1 else "other"
        if self.parent:
            return self.parent.resolve(name)
        return {"__import__": "builtin_import", "globals": "builtin_globals",
                "exec": "builtin_exec", "eval": "builtin_exec"}.get(name, "other")


SCOPE_NODES = (ast.FunctionDef, ast.AsyncFunctionDef, ast.ClassDef, ast.Lambda,
               ast.ListComp, ast.SetComp, ast.DictComp, ast.GeneratorExp)
COMP_NODES = (ast.ListComp, ast.SetComp, ast.DictComp, ast.GeneratorExp)


def scope_header(node):
    # Expressions evaluated in the enclosing scope, not the function/class
    # body's lexical scope.
    if isinstance(node, ast.ClassDef):
        return [*node.decorator_list, *node.bases, *node.keywords]
    if isinstance(node, (ast.FunctionDef, ast.AsyncFunctionDef, ast.Lambda)):
        args = node.args
        anns = [a.annotation for a in [*args.posonlyargs, *args.args, *args.kwonlyargs,
                                       *([args.vararg] if args.vararg else []),
                                       *([args.kwarg] if args.kwarg else [])] if a.annotation]
        return [*getattr(node, "decorator_list", []), *args.defaults,
                *[d for d in args.kw_defaults if d], *anns,
                *([node.returns] if getattr(node, "returns", None) else [])]
    if isinstance(node, COMP_NODES):
        return [node.generators[0].iter]
    return []


def direct_nodes(nodes):
    # Walk each scope once, excluding all nested scope bodies.
    stack = list(reversed(nodes))
    while stack:
        node = stack.pop()
        yield node
        children = scope_header(node) if isinstance(node, SCOPE_NODES) else list(ast.iter_child_nodes(node))
        stack.extend(reversed(children))


def classify_scope(scope, nodes, args=None):
    if args:
        for arg in [*args.posonlyargs, *args.args, *args.kwonlyargs,
                    *([args.vararg] if args.vararg else []), *([args.kwarg] if args.kwarg else [])]:
            scope.bind(arg.arg)
    for node in direct_nodes(nodes):
        if isinstance(node, ast.Global):
            scope.globals.update(node.names)
        elif isinstance(node, ast.Nonlocal):
            scope.nonlocals.update(node.names)
        elif isinstance(node, ast.Import):
            for name in node.names:
                identifier = name.asname or name.name.split(".")[0]
                module = name.name if name.asname else name.name.split(".")[0]
                scope.bind(identifier, module if module in {"importlib", "builtins"} else "other")
        elif isinstance(node, ast.ImportFrom):
            for name in node.names:
                kind = "other"
                if not node.level and node.module == "importlib" and name.name == "import_module":
                    kind = "import_module"
                if not node.level and node.module == "builtins" and name.name == "__import__":
                    kind = "builtin_import"
                scope.bind(name.asname or name.name, kind)
        elif isinstance(node, ast.Name) and isinstance(node.ctx, (ast.Store, ast.Del)):
            scope.bind(node.id)
        elif isinstance(node, (ast.FunctionDef, ast.AsyncFunctionDef, ast.ClassDef)):
            scope.bind(node.name)
        elif isinstance(node, ast.ExceptHandler) and node.name:
            scope.bind(node.name)
        elif hasattr(ast, "MatchAs") and isinstance(node, (ast.MatchAs, ast.MatchStar)) and node.name:
            scope.bind(node.name)
        elif hasattr(ast, "MatchMapping") and isinstance(node, ast.MatchMapping) and node.rest:
            scope.bind(node.rest)


def fixed_string(node):
    return node.value if isinstance(node, ast.Constant) and isinstance(node.value, str) else None


MODULE_NAME = re.compile(r"^[\w-]+(?:\.[\w-]+)*$", re.UNICODE)


def call_arg(node, i, keyword):
    for kw in node.keywords:
        if kw.arg == keyword:
            return kw.value
    return node.args[i] if len(node.args) > i else None


def import_entry(module, level, name, node):
    return {"module": module, "level": level, "name": name, "line": node.lineno}


DYNAMIC_APIS = {"import_module", "__import__", "exec", "eval"}


def dynamic_imports(tree):
    fixed, unknown = [], []

    def inspect(call, scope):
        expr, api = call.func, "other"
        if isinstance(expr, ast.Name):
            api = scope.resolve(expr.id)
        elif isinstance(expr, ast.Attribute) and isinstance(expr.value, ast.Name):
            receiver = scope.resolve(expr.value.id)
            if receiver == "importlib" and expr.attr == "import_module":
                api = "import_module"
            elif receiver == "builtins" and expr.attr == "__import__":
                api = "builtin_import"
        if api == "builtin_exec":
            # The executed text may import anything: report it, never guess.
            unknown.append({"line": call.lineno, "fingerprint": fingerprint(call)})
            return
        if api not in {"import_module", "builtin_import"}:
            return
        name = fixed_string(call_arg(call, 0, "name"))
        def unverifiable():
            unknown.append({"line": call.lineno, "fingerprint": fingerprint(call)})
        if name is None:
            unverifiable()
            return
        if api == "import_module":
            level = len(name) - len(name.lstrip("."))
            if level:
                package = fixed_string(call_arg(call, 1, "package"))
                if not package or not MODULE_NAME.fullmatch(package):
                    unverifiable()
                    return
                parts = package.split(".")
                if level > len(parts):
                    unverifiable()
                    return
                suffix = name[level:]
                name = ".".join(parts[:len(parts) - level + 1]) + ("." + suffix if suffix else "")
            if not MODULE_NAME.fullmatch(name):
                unverifiable()
                return
            fixed.append(import_entry(name, 0, "", call))
            return
        # __import__ supports an optional level and fromlist. A relative level
        # is interpretable only for the current module's globals.
        level_arg = call_arg(call, 4, "level")
        level = level_arg.value if isinstance(level_arg, ast.Constant) and type(level_arg.value) is int else 0 if level_arg is None else None
        if level is None or level < 0 or (name and not MODULE_NAME.fullmatch(name)) or (not name and not level):
            unverifiable()
            return
        if level:
            glob = call_arg(call, 1, "globals")
            if not (isinstance(glob, ast.Call) and isinstance(glob.func, ast.Name)
                    and glob.func.id == "globals" and not glob.args and not glob.keywords
                    and scope.resolve("globals") == "builtin_globals"):
                unverifiable()
                return
        fromlist = call_arg(call, 3, "fromlist")
        if isinstance(fromlist, (ast.Tuple, ast.List)) and fromlist.elts:
            members = [fixed_string(elt) for elt in fromlist.elts]
            if all(v and (v == "*" or MODULE_NAME.fullmatch(v)) for v in members):
                fixed.extend(import_entry(name, level, v, call) for v in members)
                return
        # A fixed top-level module is always meaningful even if fromlist
        # cannot be resolved; record missing submodule evidence separately.
        fixed.append(import_entry(name, level, "", call))
        if fromlist is not None and not (
                isinstance(fromlist, (ast.Tuple, ast.List)) and not fromlist.elts
                or isinstance(fromlist, ast.Constant) and fromlist.value is None):
            unverifiable()

    def walk_scope(nodes, parent=None, args=None, class_scope=False):
        scope = ImportScope(parent, class_scope)
        classify_scope(scope, nodes, args)
        for node in direct_nodes(nodes):
            if isinstance(node, ast.Call):
                inspect(node, scope)
            elif isinstance(node, SCOPE_NODES):
                # Class locals are not captured by nested methods or
                # comprehensions. Class headers do use enclosing locals.
                lexical_parent = scope.parent if scope.class_scope else scope
                if isinstance(node, ast.ClassDef):
                    walk_scope(node.body, lexical_parent, class_scope=True)
                elif isinstance(node, (ast.FunctionDef, ast.AsyncFunctionDef)):
                    walk_scope(node.body, lexical_parent, node.args)
                elif isinstance(node, ast.Lambda):
                    walk_scope([node.body], lexical_parent, node.args)
                else:
                    body = [node.key, node.value] if isinstance(node, ast.DictComp) else [node.elt]
                    for i, gen in enumerate(node.generators):
                        body.extend([gen.target, *gen.ifs])
                        if i:
                            body.append(gen.iter)
                    walk_scope(body, lexical_parent)
    walk_scope(tree.body)
    fixed.sort(key=lambda x: (x["line"], x["module"], x["name"]))
    unknown.sort(key=lambda x: (x["line"], x["fingerprint"]))
    return fixed, unknown


def attribute_imports(nodes):
    # import a.b ; a.c.value also reaches module a.c once anything loaded it.
    # Only names bound by imports alone are followed; Go keeps local modules only.
    aliases, loaded, other = {}, set(), set()
    for node in nodes:
        if isinstance(node, ast.Import):
            for name in node.names:
                head = name.name.split(".")[0]
                aliases.setdefault(name.asname or head, set()).add(name.name if name.asname else head)
                loaded.add(name.name)
        elif isinstance(node, ast.ImportFrom):
            for name in node.names:
                if node.module and not node.level:
                    aliases.setdefault(name.asname or name.name, set()).add(node.module + "." + name.name)
                    loaded.add(node.module + "." + name.name)
                else:
                    other.add(name.asname or name.name)
        elif isinstance(node, ast.Name) and not isinstance(node.ctx, ast.Load):
            other.add(node.id)
        elif isinstance(node, ast.arg):
            other.add(node.arg)
        elif isinstance(node, (ast.FunctionDef, ast.AsyncFunctionDef, ast.ClassDef)):
            other.add(node.name)
    found, inner = [], set()
    if not aliases:
        return found
    for node in nodes:
        if not isinstance(node, ast.Attribute) or id(node) in inner:
            continue
        parts, expr = [], node
        while isinstance(expr, ast.Attribute):
            inner.add(id(expr))
            parts.append(expr.attr)
            expr = expr.value
        if not isinstance(expr, ast.Name) or expr.id in other or len(aliases.get(expr.id, ())) != 1:
            continue
        head = next(iter(aliases[expr.id]))
        names = head.split(".") + parts[::-1]
        # Longest first; the caller keeps the first that is a project module.
        known = max([len(head.split("."))] + [i for i in range(1, len(names) + 1) if ".".join(names[:i]) in loaded])
        chains = [".".join(names[:i]) for i in range(len(names), known, -1)]
        if chains:
            found.append({"candidates": chains, "line": node.lineno})
    return found


def analyze_source(filename, encoded, check_writes, dynamic):
    result = {"imports": [], "sql": [], "writes": [], "orm_writes": []}
    try:
        # Only strict base64 of the original source is a valid protocol
        # value. An empty string is valid; JSON null and invalid base64
        # must never be treated as an empty source.
        if not isinstance(encoded, str):
            raise TypeError("invalid source payload")
        source = base64.b64decode(encoded, validate=True)
    except (TypeError, ValueError):
        result["error"] = "source analysis could not decode this file"
        result["error_kind"] = "analysis"
        return result
    try:
        tree = ast.parse(source, filename=filename)
    except (SyntaxError, ValueError) as error:
        result["error"] = "invalid syntax at line " + str(getattr(error, "lineno", "?"))
        return result
    nodes = list(ast.walk(tree))
    if dynamic:
        # Compare parsed names (already normalized by Python), never source text.
        names = {n.id if isinstance(n, ast.Name) else n.attr if isinstance(n, ast.Attribute) else n.name
                 for n in nodes if isinstance(n, (ast.Name, ast.Attribute, ast.alias))}
        used = names & DYNAMIC_APIS
        result["dynamic_imports"], result["unverifiable_imports"] = dynamic_imports(tree) if used else ([], [])
    result["attribute_imports"] = attribute_imports(nodes)
    joined_parts = set()
    inert = set()
    docstrings = set()
    concat_parts = set()
    for node in nodes:
        if isinstance(node, ast.Expr) and isinstance(node.value, (ast.Constant, ast.JoinedStr)):
            # A string on its own line is a comment: it is never executed.
            inert.add(id(node.value))
        if isinstance(node, ast.BinOp) and isinstance(node.op, ast.Add) and literal_value(node) is not None:
            concat_parts.update(id(n) for n in ast.walk(node) if n is not node)
        if isinstance(node, ast.JoinedStr):
            joined_parts.update(id(n) for n in ast.walk(node) if n is not node)
        if isinstance(node, (ast.Module, ast.FunctionDef, ast.AsyncFunctionDef, ast.ClassDef)) and node.body:
            if isinstance(node.body[0], ast.Expr) and isinstance(node.body[0].value, ast.Constant) and isinstance(node.body[0].value.value, str):
                docstrings.add(id(node.body[0].value))
    for node in nodes:
        if isinstance(node, ast.Import):
            for name in node.names:
                result["imports"].append({"module": name.name, "level": 0, "name": "", "line": node.lineno})
        elif isinstance(node, ast.ImportFrom):
            for name in node.names:
                result["imports"].append({"module": node.module or "", "level": node.level, "name": name.name, "line": node.lineno})
        if id(node) in docstrings or id(node) in joined_parts or id(node) in inert:
            continue
        value = ""
        if isinstance(node, ast.Constant) and isinstance(node.value, str):
            value = node.value
        elif isinstance(node, ast.JoinedStr):
            value = "".join(part.value if isinstance(part, ast.Constant) and isinstance(part.value, str) else "{x}" for part in node.values)
        elif isinstance(node, ast.BinOp) and id(node) not in concat_parts:
            value = literal_value(node) or ""
        if check_writes and id(node) not in concat_parts:
            combined = literal_value(node)
            if combined is not None and looks_mutating_sql(combined):
                result["writes"].append({"line": node.lineno, "fingerprint": fingerprint(node)})
        if id(node) not in concat_parts and looks_sql(value):
            result["sql"].append({"line": node.lineno, "fingerprint": hashlib.sha256(ast.dump(node, include_attributes=False).encode("utf-8")).hexdigest()})
    if check_writes:
        result["orm_writes"] = sorted(orm_writes(tree), key=lambda item: (item["line"], item["fingerprint"]))
    result["writes"].sort(key=lambda item: (item["line"], item["fingerprint"]))
    result["imports"].sort(key=lambda item: (item["line"], item["module"], item["name"]))
    result["sql"].sort(key=lambda item: (item["line"], item["fingerprint"]))
    return result


# Syntax trees are released by reference counting; cycle scans only cost time.
gc.disable()
results = {}
request = json.load(sys.stdin)
read_only = set(request["read_only"])
for filename, encoded in request["sources"].items():
    try:
        results[filename] = analyze_source(
            filename, encoded, filename in read_only,
            request.get("dynamic_imports", False),
        )
    except Exception:
        # Unexpected per-source parser/analyzer errors fail closed, with
        # the source identity but no raw source, traceback or secrets.
        results[filename] = {"error": "source analysis could not complete this file",
                             "error_kind": "analysis"}
json.dump(results, sys.stdout)
