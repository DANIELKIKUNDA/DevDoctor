"""Read-only pilot for explicit import directives. Never runs project code."""
import argparse
import json
import re
import sys
from functools import lru_cache
from pathlib import Path

from tree_sitter import Language, Parser
import tree_sitter_c_sharp
import tree_sitter_dart
import tree_sitter_java
import tree_sitter_php

LANG = {
    ".java": ("Java", tree_sitter_java.language),
    ".dart": ("Dart", tree_sitter_dart.language),
    ".cs": ("C#", tree_sitter_c_sharp.language),
    ".php": ("PHP", tree_sitter_php.language_php),
}
MAX_BYTES = 2 * 1024 * 1024


@lru_cache(maxsize=4)
def parser(ext):
    return Parser(Language(LANG[ext][1]()))


def walk(root):
    cursor = root.walk()
    while True:
        yield cursor.node
        if cursor.goto_first_child():
            continue
        while not cursor.goto_next_sibling():
            if not cursor.goto_parent():
                return


def children(node):
    return [n for n in node.named_children if not n.is_extra]


def compact(node):
    return "".join(n.text.decode() for n in walk(node) if not n.child_count and not n.is_extra)


def directives(root, forbidden):
    for node in walk(root):
        kind = node.type
        if kind in ("scoped_type_identifier", "scoped_identifier", "field_access",
                    "qualified_name", "relative_name", "alias_qualified_name", "member_access_expression"):
            parent = node.parent
            if parent and parent.type not in ("package_declaration", "import_declaration", "using_directive",
                    "namespace_use_clause", "namespace_use_declaration", "namespace_definition",
                    "namespace_declaration", "file_scoped_namespace_declaration", "scoped_identifier",
                    "scoped_type_identifier", "qualified_name", "member_access_expression", "field_access"):
                # The standalone pilot only knows the requested forbidden segment.
                if kind in ("qualified_name","alias_qualified_name","member_access_expression",
                            "field_access","scoped_identifier","scoped_type_identifier") and "." in compact(node):
                    if forbidden.casefold() not in compact(node).casefold().split("."):
                        continue
                yield node, None
        if kind == "import_declaration":
            parts = children(node)
            name = compact(parts[0])
            if parts[-1].type == "asterisk":
                name += ".*"
            yield node, name
        elif kind == "using_directive":
            name = compact(children(node)[-1])
            yield node, name.removeprefix("global::")
        elif kind == "namespace_use_declaration":
            group = node.child_by_field_name("body")
            prefix = compact(children(node)[0]) + "\\" if group else ""
            for item in children(group or node):
                if item.type == "namespace_use_clause":
                    yield item, (prefix + compact(children(item)[0])).lstrip("\\")
        elif kind == "uri":
            uri = node.text.decode().strip()
            raw = uri.startswith("r")
            if raw:
                uri = uri[1:]
            if len(uri) < 2 or uri[0] not in "'\"" or uri[-1] != uri[0] or (
                not raw and any(c in uri[1:-1] for c in ("\\", "$", "'", '"'))
            ):
                yield node, None
            else:
                yield node, uri[1:-1]
        elif kind in ("include_expression", "include_once_expression",
                      "require_expression", "require_once_expression"):
            yield node, None


def inspect_file(path, forbidden):
    ext = path.suffix.lower()
    report = {"file": str(path), "language": LANG.get(ext, ("unknown",))[0],
              "imports": [], "issues": []}
    issues = report["issues"]
    if ext not in LANG:
        issues.append("unsupported")
        return report
    try:
        if any(p.is_symlink() or getattr(p, "is_junction", lambda: False)()
               for p in (path, *path.parents)) or not path.is_file():
            issues.append("not-regular-or-linked")
            return report
        with path.open("rb") as stream:
            data = stream.read(MAX_BYTES + 1)
        if len(data) > MAX_BYTES:
            issues.append("size-limit")
            return report
        data.decode("utf-8")
        if not data.strip() or b"\0" in data:
            issues.append("empty-or-binary")
            return report
        root = parser(ext).parse(data).root_node
        if root.has_error:
            issues.append("syntax")
            return report
        if ext == ".php" and not any(n.type == "php_tag" for n in walk(root)):
            issues.append("no-php")
            return report
        for n, target in directives(root, forbidden):
            row, col = n.start_point
            if not target:
                issues.append(f"unresolved:{row + 1}")
                continue
            parts = re.split(r"[./\\:]+", target.casefold())
            report["imports"].append(dict(target=target, line=row + 1, byte_column=col + 1,
                                          forbidden=forbidden.casefold() in parts))
    except (OSError, UnicodeError, ValueError, IndexError):
        issues.append("read-or-parser-error")
    return report


def audit(files, forbidden):
    reports = [inspect_file(p, forbidden) for p in files]
    violations = sum(i["forbidden"] for f in reports for i in f["imports"])
    incomplete = any(f["issues"] for f in reports)
    return {"scope": "explicit-directives-only", "forbidden_segment": forbidden,
            "files": reports, "violations": violations, "incomplete": incomplete,
            "exit": 10 if violations else 14 if incomplete else 0}


if __name__ == "__main__":
    cli = argparse.ArgumentParser()
    cli.add_argument("--forbid", required=True)
    cli.add_argument("files", type=Path, nargs="+")
    args = cli.parse_args()
    if not re.fullmatch(r"[\w-]+", args.forbid):
        cli.error("Expected one namespace or path segment")
    result = audit(args.files, args.forbid)
    print(json.dumps(result, indent=2))
    sys.exit(result["exit"])
