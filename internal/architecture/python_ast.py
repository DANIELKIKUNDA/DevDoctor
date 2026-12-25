# Embedded static analyzer. Input is base64 source bytes; never imports audited modules.
import ast
import base64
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
                or re.search(r"\b(?:NEXTVAL|SETVAL|PG_ADVISORY_LOCK|PG_ADVISORY_XACT_LOCK) \(", text))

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


results = {}
request = json.load(sys.stdin)
read_only = set(request["read_only"])
for filename, encoded in request["sources"].items():
    check_writes = filename in read_only
    result = {"imports": [], "sql": [], "writes": []}
    results[filename] = result
    try:
        tree = ast.parse(base64.b64decode(encoded), filename=filename)
    except (SyntaxError, ValueError) as error:
        result["error"] = "invalid syntax at line " + str(getattr(error, "lineno", "?"))
        continue
    joined_parts = set()
    docstrings = set()
    concat_parts = set()
    for node in ast.walk(tree):
        if check_writes and isinstance(node, ast.BinOp) and isinstance(node.op, ast.Add) and literal_value(node) is not None:
            concat_parts.update(id(n) for n in ast.walk(node) if n is not node)
        if isinstance(node, ast.JoinedStr):
            joined_parts.update(id(n) for n in ast.walk(node) if n is not node)
        if isinstance(node, (ast.Module, ast.FunctionDef, ast.AsyncFunctionDef, ast.ClassDef)) and node.body:
            if isinstance(node.body[0], ast.Expr) and isinstance(node.body[0].value, ast.Constant) and isinstance(node.body[0].value.value, str):
                docstrings.add(id(node.body[0].value))
    for node in ast.walk(tree):
        if isinstance(node, ast.Import):
            for name in node.names:
                result["imports"].append({"module": name.name, "level": 0, "name": "", "line": node.lineno})
        elif isinstance(node, ast.ImportFrom):
            for name in node.names:
                result["imports"].append({"module": node.module or "", "level": node.level, "name": name.name, "line": node.lineno})
        if id(node) in docstrings or id(node) in joined_parts:
            continue
        value = ""
        if isinstance(node, ast.Constant) and isinstance(node.value, str):
            value = node.value
        elif isinstance(node, ast.JoinedStr):
            value = "".join(part.value if isinstance(part, ast.Constant) and isinstance(part.value, str) else "{x}" for part in node.values)
        if check_writes and id(node) not in concat_parts:
            combined = literal_value(node)
            if combined is not None and looks_mutating_sql(combined):
                result["writes"].append({"line": node.lineno, "fingerprint": fingerprint(node)})
        if SQL.match(value):
            result["sql"].append({"line": node.lineno, "fingerprint": hashlib.sha256(ast.dump(node, include_attributes=False).encode("utf-8")).hexdigest()})
    result["writes"].sort(key=lambda item: (item["line"], item["fingerprint"]))
    result["imports"].sort(key=lambda item: (item["line"], item["module"], item["name"]))
    result["sql"].sort(key=lambda item: (item["line"], item["fingerprint"]))
json.dump(results, sys.stdout)
