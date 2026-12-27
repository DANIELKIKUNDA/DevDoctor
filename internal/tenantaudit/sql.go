package tenantaudit

import (
	"strings"
	"unicode"
)

type sqlToken struct {
	text, kind string
	line       int
}

func identStart(c byte) bool { return c == '_' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' }
func identPart(c byte) bool  { return identStart(c) || c >= '0' && c <= '9' || c == '$' }
func sqlLex(input string, startLine int) ([]sqlToken, bool) {
	tokens := []sqlToken{}
	line := startLine
	push := func(text, kind string, l int) {
		// PostgreSQL quoted identifiers preserve spelling. Folding them could
		// conflate distinct aliases or tenant columns and falsely prove a filter.
		if kind != "quotedident" {
			text = strings.ToLower(text)
		}
		tokens = append(tokens, sqlToken{text, kind, l})
	}
	for i := 0; i < len(input); {
		if len(tokens) >= 200000 {
			return tokens, false
		}
		c := input[i]
		l := line
		if unicode.IsSpace(rune(c)) {
			if c == '\n' {
				line++
			}
			i++
			continue
		}
		if i+1 < len(input) && input[i:i+2] == "--" {
			for i < len(input) && input[i] != '\n' {
				i++
			}
			continue
		}
		if i+1 < len(input) && input[i:i+2] == "/*" {
			i += 2
			nest := 1
			for i < len(input) && nest > 0 {
				if i+1 < len(input) && input[i:i+2] == "/*" {
					nest++
					i += 2
				} else if i+1 < len(input) && input[i:i+2] == "*/" {
					nest--
					i += 2
				} else {
					if input[i] == '\n' {
						line++
					}
					i++
				}
			}
			if nest > 0 {
				return tokens, false
			}
			continue
		}
		if c == '\'' || c == '"' || c == '`' {
			quote := c
			i++
			var b strings.Builder
			closed := false
			for i < len(input) {
				d := input[i]
				if d == '\n' {
					line++
				}
				if d == quote {
					if i+1 < len(input) && input[i+1] == quote {
						b.WriteByte(d)
						i += 2
						continue
					}
					i++
					closed = true
					break
				}
				if d == '\\' && quote == '\'' && i+1 < len(input) {
					i += 2
					continue
				}
				b.WriteByte(d)
				i++
			}
			if !closed {
				return tokens, false
			}
			if quote == '\'' {
				push("literal", "literal", l)
			} else {
				push(b.String(), "quotedident", l)
			}
			continue
		}
		if c == '$' {
			j := i + 1
			for j < len(input) && (identStart(input[j]) || input[j] >= '0' && input[j] <= '9') {
				j++
			}
			if j < len(input) && input[j] == '$' {
				tag := input[i : j+1]
				end := strings.Index(input[j+1:], tag)
				if end < 0 {
					return tokens, false
				}
				i = j + 1 + end + len(tag)
				line += strings.Count(input[j+1:i], "\n")
				push("literal", "literal", l)
				continue
			}
			if j > i+1 && input[i+1] >= '0' && input[i+1] <= '9' {
				push("param", "param", l)
				i = j
				continue
			}
		}
		if c == ':' && i+1 < len(input) && identStart(input[i+1]) && (i == 0 || input[i-1] != ':') {
			j := i + 2
			for j < len(input) && identPart(input[j]) {
				j++
			}
			push("param", "param", l)
			i = j
			continue
		}
		if c == '%' && i+1 < len(input) {
			if input[i+1] == 's' || input[i+1] == 'd' {
				push("param", "param", l)
				i += 2
				continue
			}
			if input[i+1] == '(' {
				end := strings.Index(input[i+2:], ")s")
				if end >= 0 {
					push("param", "param", l)
					i = i + 2 + end + 2
					continue
				}
			}
		}
		if c == '?' {
			push("param", "param", l)
			i++
			continue
		}
		if c >= '0' && c <= '9' {
			j := i + 1
			for j < len(input) && (input[j] >= '0' && input[j] <= '9' || input[j] == '.') {
				j++
			}
			push("literal", "literal", l)
			i = j
			continue
		}
		if identStart(c) {
			j := i + 1
			for j < len(input) && identPart(input[j]) {
				j++
			}
			push(input[i:j], "ident", l)
			i = j
			continue
		}
		if i+1 < len(input) {
			pair := input[i : i+2]
			if pair == "!=" || pair == "<>" || pair == "<=" || pair == ">=" || pair == "::" || pair == "||" {
				push(pair, "symbol", l)
				i += 2
				continue
			}
		}
		push(string(c), "symbol", l)
		i++
		if len(tokens) > 200000 {
			return tokens, false
		}
	}
	return tokens, true
}

func identifier(t sqlToken) bool     { return t.kind == "ident" || t.kind == "quotedident" }
func word(t sqlToken, w string) bool { return t.kind == "ident" && t.text == w }
func anyWord(t sqlToken, ws ...string) bool {
	for _, w := range ws {
		if word(t, w) {
			return true
		}
	}
	return false
}
func operation(t sqlToken) bool {
	return anyWord(t, "select", "update", "delete", "insert", "merge", "truncate")
}
func topIndices(ts []sqlToken) []int {
	out := []int{}
	depth := 0
	for i, t := range ts {
		if t.text == ")" {
			depth--
		}
		if depth == 0 {
			out = append(out, i)
		}
		if t.text == "(" {
			depth++
		}
	}
	return out
}
func queryLike(ts []sqlToken) bool { return len(ts) > 0 && (operation(ts[0]) || word(ts[0], "with")) }

func auditSQL(r *Report, p Policy, file string, line int, sql string, dynamic bool) {
	if dynamic {
		r.dynamic(file, line)
		return
	}
	ts, ok := sqlLex(sql, line)
	if !ok {
		r.ParseErrorCount++
		r.add("TENANT_PARSE_UNSUPPORTED", file, line, "", "sql", "Texte SQL non analysable entièrement ; périmètre non vérifié.")
		return
	}

	// Split top-level multiple statements; nested semicolons in quoted data
	// cannot separate statements because literals are single tokens.
	start := 0
	depth := 0
	for i, t := range ts {
		if t.text == "(" {
			depth++
		}
		if t.text == ")" {
			depth--
		}
		if depth < 0 {
			r.ParseErrorCount++
			r.add("TENANT_PARSE_UNSUPPORTED", file, line, "", "sql", "Parenthèses SQL non équilibrées ; périmètre non vérifié.")
			return
		}
		if t.text == ";" && depth == 0 {
			auditQuery(r, p, file, ts[start:i], 0)
			start = i + 1
		}
	}
	if depth != 0 {
		r.ParseErrorCount++
		r.add("TENANT_PARSE_UNSUPPORTED", file, line, "", "sql", "Parenthèses SQL non équilibrées ; périmètre non vérifié.")
		return
	}
	auditQuery(r, p, file, ts[start:], 0)
}

type tableRef struct {
	name, alias string
	table       *Table
	target      bool
}

var reservedAlias = map[string]bool{"where": true, "join": true, "inner": true, "left": true, "right": true, "full": true, "outer": true, "cross": true, "natural": true, "on": true, "using": true, "set": true, "from": true, "returning": true, "union": true, "intersect": true, "except": true, "group": true, "order": true, "limit": true, "offset": true, "having": true, "for": true, "values": true, "select": true, "conflict": true, "do": true, "as": true, "window": true, "fetch": true, "into": true}

func parseTable(ts []sqlToken, start int, p Policy, target bool) (tableRef, int, bool) {
	if start < len(ts) && word(ts[start], "only") {
		start++
	}
	if start >= len(ts) || !identifier(ts[start]) {
		return tableRef{}, start, false
	}
	parts := []string{ts[start].text}
	i := start + 1
	for i+1 < len(ts) && ts[i].text == "." && identifier(ts[i+1]) {
		parts = append(parts, ts[i+1].text)
		i += 2
	}
	name := strings.Join(parts, ".")
	alias := parts[len(parts)-1]
	if i < len(ts) && word(ts[i], "as") {
		i++
		if i >= len(ts) || !identifier(ts[i]) {
			return tableRef{}, i, false
		}
		alias = ts[i].text
		i++
	} else if i < len(ts) && identifier(ts[i]) && (ts[i].kind == "quotedident" || !reservedAlias[ts[i].text]) {
		alias = ts[i].text
		i++
	}
	return tableRef{name: name, alias: alias, table: p.lookup(name), target: target}, i, true
}
func simpleValue(t []sqlToken) bool {
	return len(t) == 1 && (t[0].kind == "param" || t[0].kind == "literal")
}
func splitTuple(ts []sqlToken, start int) ([][]sqlToken, int, bool) {
	if start < 0 || start >= len(ts) || ts[start].text != "(" {
		return nil, start, false
	}
	fields := [][]sqlToken{}
	depth := 1
	part := start + 1
	for i := part; i < len(ts); i++ {
		switch ts[i].text {
		case "(":
			depth++
		case ")":
			depth--
			if depth == 0 {
				fields = append(fields, ts[part:i])
				return fields, i + 1, true
			}
		case ",":
			if depth == 1 {
				fields = append(fields, ts[part:i])
				part = i + 1
			}
		}
	}
	return nil, start, false
}
func auditQuery(r *Report, p Policy, file string, ts []sqlToken, depth int) {
	if len(ts) == 0 {
		return
	}
	if depth > 40 {
		r.ParseErrorCount++
		r.add("TENANT_PARSE_UNSUPPORTED", file, ts[0].line, "", "sql", "Limite d’imbrication SQL dépassée.")
		return
	}
	// Analyze nested query blocks independently and replace with opaque
	// placeholder tokens. Outer predicates cannot borrow a subquery's scope.
	closing := map[int]int{}
	stack := []int{}
	for i, t := range ts {
		if t.text == "(" {
			stack = append(stack, i)
		}
		if t.text == ")" && len(stack) > 0 {
			j := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			closing[j] = i
		}
	}
	flat := make([]sqlToken, 0, len(ts))
	for i := 0; i < len(ts); i++ {
		if j, ok := closing[i]; ok && queryLike(ts[i+1:j]) {
			auditQuery(r, p, file, ts[i+1:j], depth+1)
			flat = append(flat, sqlToken{"subquery", "subquery", ts[i].line})
			i = j
			continue
		}
		flat = append(flat, ts[i])
	}
	ts = flat
	top := topIndices(ts)
	start := 0
	for _, i := range top {
		if anyWord(ts[i], "union", "intersect", "except") {
			auditQuery(r, p, file, ts[start:i], depth+1)
			start = i + 1
			if start < len(ts) && anyWord(ts[start], "all", "distinct") {
				start++
			}
		}
	}
	if start > 0 {
		auditQuery(r, p, file, ts[start:], depth+1)
		return
	}
	opIndex := -1
	for _, i := range top {
		if operation(ts[i]) {
			opIndex = i
			break
		}
	}
	if opIndex < 0 {
		return
	}
	op := ts[opIndex].text
	r.CheckedSQL++
	refs := []tableRef{}
	outer := false
	joinCount := 0
	leftJoin := false
	complex := word(ts[0], "with")
	inFrom := false
	writeTarget := -1
	insertEnd := -1
	add := func(ref tableRef) {
		if ref.target {
			writeTarget = len(refs)
		}
		refs = append(refs, ref)
	}
	for _, i := range top {
		if i < opIndex {
			continue
		}
		t := ts[i]
		if anyWord(t, "left", "right", "full", "natural") {
			outer = true
		}
		if word(t, "join") {
			joinCount++
			if i > 0 && word(ts[i-1], "left") || i > 1 && word(ts[i-1], "outer") && word(ts[i-2], "left") {
				leftJoin = true
			}
		}

		if anyWord(t, "where", "group", "order", "limit", "having", "returning", "set", "values") {
			inFrom = false
		}
		target := false
		parse := false
		next := i + 1
		switch {
		case op == "update" && i == opIndex:
			target = true
			parse = true
		case op == "insert" && word(t, "into") && writeTarget < 0:
			target = true
			parse = true
		case op == "delete" && word(t, "from") && writeTarget < 0:
			target = true
			parse = true
			inFrom = true
		case op == "truncate" && (i == opIndex || t.text == ","):
			target = true
			parse = true
			if next < len(ts) && word(ts[next], "table") {
				next++
			}
		case op == "merge" && word(t, "into") && writeTarget < 0:
			target = true
			parse = true
			complex = true
		case anyWord(t, "from", "join", "using"):
			if op == "insert" && word(t, "from") {
				complex = true
			}
			if word(t, "using") && op != "delete" && op != "merge" {
				continue
			}
			parse = true
			inFrom = true
		case inFrom && t.text == ",":
			parse = true
		}
		if parse {
			if ref, end, ok := parseTable(ts, next, p, target); ok {
				add(ref)
				if op == "insert" && target {
					insertEnd = end
				}
			} else {
				complex = true
			}
		}
	}
	relevant := false
	for _, ref := range refs {
		if ref.table != nil {
			relevant = true
		}
	}
	if !relevant {
		return
	}
	r.TenantSQL++
	if op == "insert" {
		// INSERT ... SELECT has a separate read scope even if the target
		// itself is outside the configured tenant inventory.
		for _, i := range top {
			if i > opIndex && word(ts[i], "select") {
				auditQuery(r, p, file, ts[i:], depth+1)
				break
			}
		}
		if writeTarget < 0 || refs[writeTarget].table == nil {
			return
		}
		ref := refs[writeTarget]
		tenant := ref.table.TenantColumn
		position := -1
		columns, _, ok := splitTuple(ts, insertEnd)
		if ok {
			for i, col := range columns {
				if len(col) == 1 && identifier(col[0]) && col[0].text == tenant {
					position = i
					break
				}
			}
		}
		if position < 0 {
			r.add("TENANT_WRITE_SCOPE_MISSING", file, ts[opIndex].line, ref.table.Name, op, "INSERT sans colonne d’école/compte explicite ; vérifier l’affectation et les contraintes de base de données.")
			return
		}
		values := -1
		uncertain := complex
		for _, i := range top {
			if word(ts[i], "values") {
				values = i + 1
			}
			if anyWord(ts[i], "select", "conflict", "default") {
				uncertain = true
			}
		}
		if values < 0 {
			uncertain = true
		} else {
			i := values
			rows := 0
			for i < len(ts) && ts[i].text == "(" {
				fields, next, valid := splitTuple(ts, i)
				if !valid {
					uncertain = true
					break
				}
				rows++
				if position >= len(fields) || !simpleValue(fields[position]) {
					r.add("TENANT_WRITE_SCOPE_MISSING", file, ts[opIndex].line, ref.table.Name, op, "Valeur d’école/compte absente, NULL, par défaut ou calculée ; vérifier chaque ligne insérée.")
					return
				}
				i = next
				if i < len(ts) && ts[i].text == "," {
					i++
					continue
				}
				break
			}
			if rows == 0 {
				uncertain = true
			}
		}
		if uncertain {
			r.add("TENANT_SCOPE_UNVERIFIABLE", file, ts[opIndex].line, ref.table.Name, op, "Source de l’INSERT ou traitement des conflits non vérifié statiquement.")
		}
		return
	}

	if op == "merge" || op == "truncate" {
		for _, ref := range refs {
			if ref.table != nil {
				r.add("TENANT_WRITE_SCOPE_MISSING", file, ts[opIndex].line, ref.table.Name, op, "Effets de MERGE/TRUNCATE à examiner explicitement ; aucune garantie d’isolation déduite.")
			}
		}
		return
	}
	type columnNode struct {
		ref    int
		column string
	}
	anchored := map[columnNode]bool{}
	links := map[columnNode][]columnNode{}
	tenantColumns := map[string]bool{}
	for _, ref := range refs {
		if ref.table != nil {
			tenantColumns[ref.table.TenantColumn] = true
		}
	}
	aliases := map[string]int{}
	for i, ref := range refs {
		if _, ok := aliases[ref.alias]; ok {
			aliases[ref.alias] = -1
			complex = true
		} else {
			aliases[ref.alias] = i
		}
	}
	mentioned := map[string]bool{}
	idFiltered := map[int]bool{}
	linkedOnly := map[int]bool{}
	// Predicate-only regions, never SELECT expressions or SET assignments.
	mode := ""
	predicates := []struct {
		start, end int
		on         bool
	}{}
	regionStart := -1
	on := false
	closeRegion := func(end int) {
		if regionStart >= 0 {
			predicates = append(predicates, struct {
				start, end int
				on         bool
			}{regionStart, end, on})
			regionStart = -1
		}
	}
	for _, i := range top {
		t := ts[i]
		if anyWord(t, "where", "on") {
			closeRegion(i)
			regionStart = i + 1
			on = word(t, "on")
			mode = t.text
			continue
		}
		if regionStart >= 0 && anyWord(t, "join", "left", "right", "full", "inner", "cross", "natural", "group", "order", "having", "limit", "offset", "window", "returning", "fetch", "for") {
			closeRegion(i)
			mode = ""
		}
		if op == "update" && word(t, "set") {
			mode = "set"
			continue
		}
		if mode == "set" && anyWord(t, "from", "where", "returning") {
			mode = ""
		}
		if mode == "set" && i+1 < len(ts) && ts[i+1].text == "=" && writeTarget >= 0 {
			ref := refs[writeTarget]
			if ref.table != nil && identifier(t) && t.text == ref.table.TenantColumn {
				r.add("TENANT_WRITE_TENANT_COLUMN", file, t.line, ref.table.Name, op, "UPDATE modifie la colonne d’école/compte ; vérifier que le rattachement ne peut pas changer involontairement.")
			}
		}
	}
	closeRegion(len(ts))
	// A bridge alias need not be marked tenant-owned in the policy. Its
	// exact qualified column can participate in an explicit equality, but only
	// the configured table's actual tenant column is ever considered scoped.
	columnFor := func(part []sqlToken) (columnNode, bool) {
		var col string
		i := 0
		switch len(part) {
		case 1:
			if !identifier(part[0]) || len(refs) != 1 || refs[0].table == nil {
				return columnNode{}, false
			}
			col = part[0].text
		case 3:
			if !identifier(part[0]) || part[1].text != "." || !identifier(part[2]) {
				return columnNode{}, false
			}
			col = part[2].text
			var ok bool
			i, ok = aliases[part[0].text]
			if !ok || i < 0 {
				return columnNode{}, false
			}
		default:
			return columnNode{}, false
		}
		return columnNode{i, col}, true
	}
	refFor := func(part []sqlToken) (columnNode, bool) {
		n, ok := columnFor(part)
		if !ok {
			return columnNode{}, false
		}
		i, col := n.ref, n.column
		if !tenantColumns[col] {
			return columnNode{}, false
		}
		ref := refs[i]
		if ref.table != nil && ref.table.TenantColumn != col {
			return columnNode{}, false
		}
		return columnNode{i, col}, true
	}
	isConfigured := func(n columnNode) bool { return refs[n.ref].table != nil && refs[n.ref].table.TenantColumn == n.column }
	for _, pr := range predicates {
		t := ts[pr.start:pr.end]
		bad := false
		for _, tok := range t {
			if anyWord(tok, "or", "not", "between", "case", "when", "then", "else", "end") {
				bad = true
			}
			if identifier(tok) && tenantColumns[tok.text] {
				mentioned[tok.text] = true
			}
		}
		if bad {
			complex = true
			continue
		}
		// Recognize complete conjunct atoms only: a predicate such as
		// (a.school_id=:s) IS FALSE or COALESCE(a.school_id=:s,true) cannot
		// borrow an equality from inside a larger expression.
		for _, atom := range conjuncts(t) {
			eq := -1
			for _, i := range topIndices(atom) {
				if atom[i].text == "=" {
					if eq >= 0 {
						eq = -1
						break
					}
					eq = i
				}
			}
			if eq <= 0 || eq >= len(atom)-1 {
				continue
			}
			left, right := atom[:eq], atom[eq+1:]
			if !pr.on {
				if n, ok := columnFor(left); ok && n.column == "id" && simpleValue(right) {
					idFiltered[n.ref] = true
				}
				if n, ok := columnFor(right); ok && n.column == "id" && simpleValue(left) {
					idFiltered[n.ref] = true
				}
			}
			li, lok := refFor(left)
			ri, rok := refFor(right)
			if lok && rok && li != ri {
				if li.column != ri.column && !(isConfigured(li) && isConfigured(ri)) {
					continue
				}
				if pr.on && outer {
					// Retain the simple safe prior LEFT JOIN case: the anchored
					// preserved side can restrict matched right rows. Never infer
					// backwards, through unlisted bridges or complex outer chains.
					if op == "select" && leftJoin && joinCount == 1 && len(refs) == 2 && isConfigured(li) && isConfigured(ri) {
						if li.ref == 0 && ri.ref == 1 {
							links[li] = append(links[li], ri)
						} else if ri.ref == 0 && li.ref == 1 {
							links[ri] = append(links[ri], li)
						}
						linkedOnly[li.ref] = true
						linkedOnly[ri.ref] = true
					}
					continue
				}
				links[li] = append(links[li], ri)
				links[ri] = append(links[ri], li)
				linkedOnly[li.ref] = true
				linkedOnly[ri.ref] = true
				continue
			}
			if lok && rok {
				linkedOnly[li.ref] = true
				continue
			} // tautology: no anchor
			if pr.on && outer {
				continue
			}
			if lok && simpleValue(right) {
				anchored[li] = true
			}
			if rok && simpleValue(left) {
				anchored[ri] = true
			}
		}
	}
	queue := make([]columnNode, 0, len(anchored))
	for n := range anchored {
		queue = append(queue, n)
	}
	for i := 0; i < len(queue); i++ {
		for _, n := range links[queue[i]] {
			if !anchored[n] {
				anchored[n] = true
				queue = append(queue, n)
			}
		}
	}
	for i, ref := range refs {
		if ref.table == nil || anchored[columnNode{i, ref.table.TenantColumn}] && !complex {
			continue
		}
		code := "TENANT_PREDICATE_MISSING"
		msg := "Aucune égalité directe école/compte avec un paramètre ou une valeur, ni jointure rattachée à cette égalité, reconnue pour cette table. Vérifier la requête et son contexte."
		if ref.target && (op == "update" || op == "delete") {
			code = "TENANT_WRITE_SCOPE_MISSING"
			msg = "Écriture sans filtre d’école/compte reconnu sur sa cible. Vérifier le rattachement et les autorisations."
		}
		if complex || mentioned[ref.table.TenantColumn] && !linkedOnly[i] {
			code = "TENANT_SCOPE_UNVERIFIABLE"
			msg = "Filtre d’école/compte ou forme de requête complexe/ambiguë ; périmètre non vérifiable statiquement."
		}
		if idFiltered[i] && !complex {
			msg += idRLSAdvisory
		}
		r.add(code, file, ts[opIndex].line, ref.table.Name, op, msg)
	}
}

// Flatten only syntactically complete AND groups. A group with trailing
// operators is not stripped, which prevents treating its nested equality
// as a top-level tenant predicate. Bounded stack avoids recursive overflow.
func conjuncts(ts []sqlToken) [][]sqlToken {
	out := [][]sqlToken{}
	pending := [][]sqlToken{ts}
	budget := 64*len(ts) + 64
	for len(pending) > 0 {
		t := pending[len(pending)-1]
		pending = pending[:len(pending)-1]
		if len(t) == 0 {
			continue
		}
		// Strip whole parenthesis groups, never partial ones.
		for len(t) >= 2 && t[0].text == "(" && t[len(t)-1].text == ")" {
			budget -= len(t)
			if budget < 0 {
				return nil
			}
			depth := 0
			whole := true
			for i, x := range t {
				if x.text == "(" {
					depth++
				}
				if x.text == ")" {
					depth--
					if depth == 0 && i != len(t)-1 {
						whole = false
						break
					}
				}
			}
			if !whole {
				break
			}
			t = t[1 : len(t)-1]
		}
		start := 0
		budget -= len(t)
		if budget < 0 {
			return nil
		}
		for _, i := range topIndices(t) {
			if word(t[i], "and") {
				pending = append(pending, t[start:i])
				start = i + 1
			}
		}
		if start > 0 {
			pending = append(pending, t[start:])
			continue
		}
		if len(t) > 0 {
			out = append(out, t)
		}
	}
	return out
}
