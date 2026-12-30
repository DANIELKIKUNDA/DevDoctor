"""Extract explicit PHP and C# imports. Only parse the supplied text."""
import sys
import json

if len(sys.argv) > 1:
    sys.path.insert(0, sys.argv[1])
from tree_sitter import Language, Parser
import tree_sitter_php
import tree_sitter_c_sharp

parsers = {"php": Parser(Language(tree_sitter_php.language_php())),
           "cs": Parser(Language(tree_sitter_c_sharp.language()))}
types = {"class_declaration", "interface_declaration", "enum_declaration",
         "trait_declaration", "record_declaration", "struct_declaration", "delegate_declaration"}


def children(n):
    return [c for c in n.named_children if not c.is_extra]


def compact(node):
    if not node.child_count:
        return node.text.decode()
    return "".join(compact(c) for c in node.children if not c.is_extra)


def nodes(root):
    todo = [root]
    while todo:
        node = todo.pop()
        yield node
        todo.extend(reversed(children(node)))


def scan(lang, text):
    php = lang == "php"
    root = parsers[lang].parse(text.encode()).root_node
    if root.has_error:
        return {"error": "syntax"}
    if php and not any(n.type == "php_tag" for n in root.named_children):
        return {"error": "missing PHP tag"}
    sep = "\\" if php else "."
    items, defs = [], []
    error = ""
    current = ""
    for n in root.named_children:
        if n.type in ("namespace_definition", "namespace_declaration", "file_scoped_namespace_declaration"):
            name = n.child_by_field_name("name")
            ns = compact(name) if name else ""
            body = n.child_by_field_name("body")
            if n.type == "file_scoped_namespace_declaration":
                current = ns
                body = n
            if body is None:
                current = ns
                continue
        else:
            ns, body = current, n
        queue = [(body, ns)]
        while queue:
            part, scope = queue.pop()
            if part.type in types:
                name = part.child_by_field_name("name")
                if name:
                    defs.append([scope, compact(name)])
                continue
            if part is not body and part.type == "namespace_declaration":
                name = compact(part.child_by_field_name("name"))
                scope = scope + sep + name if scope else name
            queue.extend((c, scope) for c in reversed(children(part)))
    for n in nodes(root):
        if n.type in ("include_expression", "include_once_expression", "require_expression",
                      "require_once_expression", "use_declaration", "extern_alias_directive"):
            error = "indirect dependency"
        if n.type in ("qualified_name", "alias_qualified_name", "member_access_expression", "relative_name"):
            parent = n.parent
            if parent and parent.type in ("qualified_name", "alias_qualified_name", "member_access_expression"):
                continue
            if parent and parent.type in ("namespace_declaration", "file_scoped_namespace_declaration",
                                          "namespace_use_clause", "using_directive", "namespace_definition"):
                continue
            if not php and n.type == "member_access_expression" and not children(n):
                continue
            target = compact(n).lstrip(sep).removeprefix("global::")
            if sep in target or n.type in ("relative_name", "alias_qualified_name"):
                items.append([target, n.start_point.row + 1, "qualified"])
        if n.type == "namespace_use_declaration":
            group = n.child_by_field_name("body")
            prefix = compact(children(n)[0]) + sep if group else ""
            for item in children(group or n):
                if item.type != "namespace_use_clause":
                    continue
                if any(c.type in ("function", "const") for c in list(n.children)+list(item.children)):
                    error = "function or constant import"
                    continue
                target = (prefix + compact(children(item)[0])).lstrip(sep)
                items.append([target, item.start_point.row + 1, "type"])
        elif n.type == "using_directive":
            target = compact(children(n)[-1]).removeprefix("global::")
            kind = "type" if any(c.type == "static" for c in n.children) else (
                "alias" if n.child_by_field_name("name") else "namespace")
            items.append([target, n.start_point.row + 1, kind])
    return {"defs": [{"scope": s, "name": t} for s,t in defs],
            "items": [{"uri": u, "line": l, "kind": k} for u,l,k in items], "error": error}


for line in sys.stdin.buffer:
    try:
        print(json.dumps(scan(*json.loads(line))), flush=True)
    except (AttributeError, IndexError, RecursionError, UnicodeError):
        print('{"error":"unsupported syntax"}', flush=True)
