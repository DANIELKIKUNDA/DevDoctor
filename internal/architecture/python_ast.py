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
results = {}
for filename, encoded in json.load(sys.stdin).items():
    result = {"imports": [], "sql": []}
    results[filename] = result
    try:
        tree = ast.parse(base64.b64decode(encoded), filename=filename)
    except (SyntaxError, ValueError) as error:
        result["error"] = "invalid syntax at line " + str(getattr(error, "lineno", "?"))
        continue
    joined_parts = set()
    docstrings = set()
    for node in ast.walk(tree):
        if isinstance(node, ast.JoinedStr):
            joined_parts.update(id(n) for n in ast.walk(node) if n is not node)
        if isinstance(node, (ast.Module, ast.FunctionDef, ast.AsyncFunctionDef, ast.ClassDef)) and node.body:
            if isinstance(node.body[0], ast.Expr):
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
        if SQL.match(value):
            result["sql"].append({"line": node.lineno, "fingerprint": hashlib.sha256(ast.dump(node, include_attributes=False).encode("utf-8")).hexdigest()})
    result["imports"].sort(key=lambda item: (item["line"], item["module"], item["name"]))
    result["sql"].sort(key=lambda item: (item["line"], item["fingerprint"]))
json.dump(results, sys.stdout)
