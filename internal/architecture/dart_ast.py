"""Extract explicit Dart directives from stdin. Never evaluate project code."""
import json
import sys

if len(sys.argv) > 1:
    sys.path.insert(0, sys.argv[1])

from tree_sitter import Language, Parser
import tree_sitter_dart

parser = Parser(Language(tree_sitter_dart.language()))


def scan(source):
    root = parser.parse(source.encode("utf-8")).root_node
    if root.has_error:
        return {"error": "syntax"}
    items = []
    for directive in root.named_children:
        if directive.type not in ("import_or_export", "part_directive", "part_of_directive"):
            continue
        nodes = [directive]
        count = 0
        while nodes:
            node = nodes.pop()
            if node.type != "uri":
                nodes.extend(reversed(node.named_children))
                continue
            count += 1
            raw = node.text.decode("utf-8")
            if raw.startswith("r"):
                raw = raw[1:]
            if (len(raw) < 3 or raw[0] not in ("'", '"') or raw[0] != raw[-1]
                    or any(c in raw[1:-1] for c in ("'", '"', "$", "\\", "\n", "\r", "\0"))):
                return {"error": "unsupported URI"}
            items.append({"uri": raw[1:-1], "line": node.start_point.row + 1,
                          "owner": directive.type == "part_of_directive",
                          "part": directive.type == "part_directive"})
        if not count:
            return {"error": "no literal URI"}
    return {"items": items}


for line in sys.stdin.buffer:
    print(json.dumps(scan(json.loads(line))), flush=True)
