"""Extract explicit PHP and C# imports. Only parse the supplied text."""
import sys
import json
import re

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


def scope_of(n, root, sep):
    """Namespace that encloses a node, including declarations without a body."""
    names = []
    top = n
    while n is not None and n.parent is not None:
        n = n.parent
        if n.type in ("namespace_declaration", "namespace_definition") and n.child_by_field_name("name"):
            names.insert(0, compact(n.child_by_field_name("name")))
        if n.parent is not None:
            top = n
    if not names:
        for c in root.named_children:
            if c.start_byte > top.start_byte:
                break
            if c.type == "file_scoped_namespace_declaration" or (
                    c.type == "namespace_definition" and c.child_by_field_name("body") is None):
                name = c.child_by_field_name("name")
                names = [compact(name)] if name else []
    return sep.join(names)


def literal_include(node):
    """Return a constant include path, or None. __DIR__ and dirname are resolved."""
    if node.type == "parenthesized_expression":
        return literal_include(children(node)[0])
    if node.type in ("string", "encapsed_string"):
        parts = children(node)
        if any(c.type not in ("string_content", "string_value") for c in parts):
            return None
        return "".join(c.text.decode() for c in parts)
    if node.type == "name" and node.text == b"__DIR__":
        return "."
    if node.type == "function_call_expression" and compact(node) in ("dirname(__FILE__)", "dirname(__DIR__)"):
        return "." if "__FILE__" in compact(node) else ".."
    if node.type == "binary_expression" and any(c.type == "." for c in node.children):
        left, right = (literal_include(c) for c in children(node))
        if left is not None and right is not None:
            return left + right
    return None


def arity(node):
    params = next((c for c in node.named_children if c.type == "type_parameter_list"), None)
    return len(children(params)) if params else 0


# Positions where a single identifier can only be a type.
cs_type_parents = {"base_list", "type_argument_list", "attribute", "generic_name", "primary_constructor_base_type"}
php_type_parents = {"named_type", "object_creation_expression", "base_clause", "class_interface_clause", "attribute"}


def simple_type(node, field, php):
    """Tell whether a one-word name is used as a type, not as a value or member."""
    parent = node.parent
    if parent is None:
        return False
    if php:
        first = children(parent)[0] == node
        return (parent.type in php_type_parents or field == "scope"
                or parent.type == "class_constant_access_expression" and first
                or parent.type == "binary_expression" and field == "right"
                and any(c.type == "instanceof" for c in parent.children))
    if parent.type == "generic_name" or parent.type == "attribute":
        return children(parent)[0] == node
    if parent.type == "qualified_name":
        # Db.Inner names a nested type of Db, or a namespace.
        outer = parent
        while outer.parent and outer.parent.type == "qualified_name":
            outer = outer.parent
        return (children(parent)[0] == node and outer.parent is not None and outer.parent.type not in (
            "namespace_declaration", "file_scoped_namespace_declaration", "using_directive"))
    return (field in ("type", "returns") or parent.type in cs_type_parents
            or parent.type in ("as_expression", "is_expression") and field == "right"
            or parent.type == "member_access_expression" and field == "expression")


def declared_names(ordered):
    """Names a C# file gives to its own types and to its values or members.

    "public Db Db { get; }" is common: a value never hides the type in a type
    position, only at the start of an expression such as Db.Open().
    """
    local_types, values = set(), set()
    for n in ordered:
        if n.type in ("attribute", "qualified_name", "member_access_expression", "namespace_declaration",
                      "file_scoped_namespace_declaration", "generic_name", "alias_qualified_name"):
            continue
        names = {c.text.decode() for i, c in enumerate(n.children)
                 if c.type == "identifier" and n.field_name_for_child(i) in ("name", "left", "alias")}
        (local_types if n.type in types or n.type in ("type_parameter", "using_directive") else values).update(names)
    return local_types, values


def scan_template(text):
    """A Blade view is HTML with short PHP expressions. Read fully qualified class
    names only; templates declare no type and need no opening tag."""
    text = re.sub(r"\{\{--.*?--\}\}", lambda m: re.sub(r"[^\n]", " ", m.group()), text, flags=re.S)
    items = [{"uri": m.group(1), "line": text.count("\n", 0, m.start()) + 1, "kind": "qualified", "scope": ""}
             for m in re.finditer(r"(?<![\w\\])\\?([A-Z]\w*(?:\\[A-Z]\w*)+)", text)]
    return {"defs": [], "items": items, "error": ""}


def scan(lang, text):
    if lang == "blade":
        return scan_template(text)
    php = lang == "php"
    root = parsers[lang].parse(text.encode()).root_node
    if root.has_error:
        return {"error": "syntax"}
    if php and not any(n.type == "php_tag" for n in root.named_children):
        return {"error": "missing PHP tag"}
    sep = "\\" if php else "."
    items, defs, aliases = [], [], {}
    error = ""
    current = ""

    def add(target, node, kind, scope=""):
        items.append({"uri": target, "line": node.start_point.row + 1, "kind": kind, "scope": scope})

    def define(scope, name, kind="", node=None):
        partial = node is not None and any(c.type == "modifier" and c.text == b"partial" for c in node.children)
        defs.append({"scope": scope, "name": name, "kind": kind, "partial": partial,
                     "arity": arity(node) if node is not None and not php else 0})

    def absolute(name, scope):
        """Apply PHP name rules: leading separator, namespace keyword, alias, current scope."""
        if name.startswith(sep):
            return name[1:]
        first, _, rest = name.partition(sep)
        if first.lower() == "namespace" and rest:
            name = rest
        elif first.lower() in aliases:
            return aliases[first.lower()] + (sep + rest if rest else "")
        return scope + sep + name if scope else name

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
                    define(scope, compact(name), "", part)
                continue
            if php and part.type == "function_definition":
                define(scope, compact(part.child_by_field_name("name")), "function")
                continue
            if php and part.type == "const_element":
                define(scope, compact(children(part)[0]), "function")
                continue
            if part is not body and part.type == "namespace_declaration":
                name = compact(part.child_by_field_name("name"))
                scope = scope + sep + name if scope else name
            queue.extend((c, scope) for c in reversed(children(part)))
    ordered = list(nodes(root))
    for n in ordered:
        if n.type != "namespace_use_declaration":
            continue
        group = n.child_by_field_name("body")
        prefix = compact(children(n)[0]) + sep if group else ""
        for item in children(group or n):
            if item.type != "namespace_use_clause":
                continue
            names = children(item)
            target = (prefix + compact(names[0])).lstrip(sep)
            if any(c.type in ("function", "const") for c in list(n.children) + list(item.children)):
                add(target, item, "function")
                continue
            alias = item.child_by_field_name("alias")
            aliases[(compact(alias) if alias else target.rpartition(sep)[2]).lower()] = target
            add(target, item, "type")
    local_types, values = (set(), set()) if php else declared_names(ordered)
    simple = set()
    for parent in ordered:
        for i, n in enumerate(parent.children):
            if n.type != ("name" if php else "identifier"):
                continue
            if not simple_type(n, parent.field_name_for_child(i), php):
                continue
            name, scope = n.text.decode(), scope_of(n, root, sep)
            if php:
                if name.lower() in ("self", "static", "parent") or name.lower() in aliases:
                    continue
                name, scope = absolute(name, scope), ""
            elif name in local_types or name in values and parent.type == "member_access_expression":
                continue
            kind = "simple"
            if php and parent.type in ("base_clause", "class_interface_clause"):
                kind = "inheritance"
            elif php and parent.type == "object_creation_expression":
                kind = "construct"
            # A return type can precede a real construction on the same line.
            if (name, scope, kind) not in simple:
                simple.add((name, scope, kind))
                add(name, n, kind, scope)
    for n in ordered:
        if n.type == "extern_alias_directive":
            error = "indirect dependency"
        if n.type in ("include_expression", "include_once_expression", "require_expression",
                      "require_once_expression"):
            target = literal_include(children(n)[0])
            if target:
                add(target, n, "include")
            else:
                error = "indirect dependency"
        if php and n.type == "use_declaration":
            for name in children(n):
                if name.type in ("name", "qualified_name", "relative_name"):
                    target = absolute(compact(name), scope_of(n, root, sep))
                    if name.type != "name" or compact(name).lower() not in aliases:
                        add(target, name, "trait")
        if n.type in ("qualified_name", "alias_qualified_name", "member_access_expression", "relative_name"):
            parent = n.parent
            if parent and parent.type in ("qualified_name", "alias_qualified_name", "member_access_expression"):
                continue
            if parent and parent.type in ("namespace_declaration", "file_scoped_namespace_declaration",
                                          "namespace_use_clause", "using_directive", "namespace_definition",
                                          "use_declaration"):
                continue
            if not php and n.type == "member_access_expression" and not children(n):
                continue
            target = compact(n)
            if php and n.type == "member_access_expression":
                continue  # $this->amount is a property, not a class name
            if php:
                target = absolute(target, scope_of(n, root, sep))
                if sep in target:
                    add(target, n, "qualified")
                continue
            scope = "" if target.startswith("global::") else scope_of(n, root, sep)
            target = target.removeprefix("global::")
            if sep in target or n.type == "alias_qualified_name":
                add(target, n, "member" if n.type == "member_access_expression" else "qualified", scope)
                items[-1]["value"] = target.partition(sep)[0] in values | local_types
        if n.type == "using_directive":
            target = compact(children(n)[-1])
            scope = "" if target.startswith("global::") else scope_of(n, root, sep)
            target = target.removeprefix("global::")
            kind = "type" if any(c.type == "static" for c in n.children) else (
                "alias" if n.child_by_field_name("name") else "namespace")
            add(target, n, kind, scope)
    return {"defs": defs, "items": items, "error": error}


for line in sys.stdin.buffer:
    try:
        print(json.dumps(scan(*json.loads(line))), flush=True)
    except (AttributeError, IndexError, RecursionError, UnicodeError):
        print('{"error":"unsupported syntax"}', flush=True)
