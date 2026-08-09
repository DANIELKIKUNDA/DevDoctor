package config

import (
	"fmt"
	"strconv"
	"strings"
	"unicode/utf8"
)

// DevDoctor intentionally accepts a conservative YAML subset for its versioned
// configuration contract. Ambiguous/advanced YAML features (anchors, aliases,
// tags, merge keys, block scalars) are rejected instead of interpreted.

type yamlLine struct {
	number int
	indent int
	text   string
}

func parseYAML(data []byte) (*node, error) {
	if !utf8.Valid(data) {
		return nil, fmt.Errorf("configuration must be valid UTF-8")
	}
	text := strings.TrimPrefix(string(data), "\ufeff")
	text = strings.ReplaceAll(text, "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")

	physical := strings.Split(text, "\n")
	lines := make([]yamlLine, 0, len(physical))
	for i, raw := range physical {
		lineNo := i + 1
		indent := 0
		for indent < len(raw) && raw[indent] == ' ' {
			indent++
		}
		if indent < len(raw) && raw[indent] == '\t' {
			return nil, fmt.Errorf("line %d: tabs are not allowed for indentation", lineNo)
		}
		if indent%2 != 0 {
			return nil, fmt.Errorf("line %d: indentation must use multiples of two spaces", lineNo)
		}
		body, err := stripComment(raw[indent:])
		if err != nil {
			return nil, fmt.Errorf("line %d: %w", lineNo, err)
		}
		body = strings.TrimSpace(body)
		if body == "" {
			continue
		}
		if body == "---" || body == "..." {
			return nil, fmt.Errorf("line %d: YAML document markers are not supported", lineNo)
		}
		lines = append(lines, yamlLine{number: lineNo, indent: indent, text: body})
	}

	if len(lines) == 0 {
		return nil, fmt.Errorf("configuration is empty")
	}
	if lines[0].indent != 0 {
		return nil, fmt.Errorf("line %d: root mapping must start at column 1", lines[0].number)
	}
	root, next, err := parseBlock(lines, 0, 0)
	if err != nil {
		return nil, err
	}
	if next != len(lines) {
		return nil, fmt.Errorf("line %d: unexpected trailing content", lines[next].number)
	}
	if root.kind != nodeMap {
		return nil, fmt.Errorf("configuration root must be a mapping")
	}
	return root, nil
}

func parseBlock(lines []yamlLine, start, indent int) (*node, int, error) {
	if start >= len(lines) {
		return nullNode(0), start, nil
	}
	if lines[start].indent != indent {
		return nil, start, fmt.Errorf("line %d: unexpected indentation", lines[start].number)
	}
	if isSequenceLine(lines[start].text) {
		return parseSequence(lines, start, indent)
	}
	return parseMapping(lines, start, indent)
}

func parseMapping(lines []yamlLine, start, indent int) (*node, int, error) {
	result := mapNode(lines[start].number)
	i := start
	for i < len(lines) {
		ln := lines[i]
		if ln.indent < indent {
			break
		}
		if ln.indent > indent {
			return nil, i, fmt.Errorf("line %d: unexpected indentation", ln.number)
		}
		if isSequenceLine(ln.text) {
			return nil, i, fmt.Errorf("line %d: sequence item is not valid in a mapping without a key", ln.number)
		}
		key, rest, err := splitKeyValue(ln.text)
		if err != nil {
			return nil, i, fmt.Errorf("line %d: %w", ln.number, err)
		}
		if key == "<<" {
			return nil, i, fmt.Errorf("line %d: YAML merge keys are not supported", ln.number)
		}
		if _, exists := result.mapping[key]; exists {
			return nil, i, fmt.Errorf("line %d: duplicate key %q", ln.number, key)
		}

		if rest != "" {
			child, err := parseInlineValue(rest, ln.number)
			if err != nil {
				return nil, i, fmt.Errorf("line %d: key %q: %w", ln.number, key, err)
			}
			result.mapping[key] = child
			i++
			continue
		}

		if i+1 >= len(lines) || lines[i+1].indent <= indent {
			result.mapping[key] = nullNode(ln.number)
			i++
			continue
		}
		if lines[i+1].indent != indent+2 {
			return nil, i, fmt.Errorf("line %d: nested content must be indented exactly two spaces", lines[i+1].number)
		}
		child, next, err := parseBlock(lines, i+1, indent+2)
		if err != nil {
			return nil, i, err
		}
		result.mapping[key] = child
		i = next
	}
	return result, i, nil
}

func parseSequence(lines []yamlLine, start, indent int) (*node, int, error) {
	result := sequenceNode(lines[start].number)
	i := start
	for i < len(lines) {
		ln := lines[i]
		if ln.indent < indent {
			break
		}
		if ln.indent > indent {
			return nil, i, fmt.Errorf("line %d: unexpected indentation in sequence", ln.number)
		}
		if !isSequenceLine(ln.text) {
			break
		}
		rest := strings.TrimSpace(strings.TrimPrefix(ln.text, "-"))
		if rest == "" {
			if i+1 >= len(lines) || lines[i+1].indent <= indent {
				result.sequence = append(result.sequence, nullNode(ln.number))
				i++
				continue
			}
			if lines[i+1].indent != indent+2 {
				return nil, i, fmt.Errorf("line %d: nested sequence content must be indented exactly two spaces", lines[i+1].number)
			}
			child, next, err := parseBlock(lines, i+1, indent+2)
			if err != nil {
				return nil, i, err
			}
			result.sequence = append(result.sequence, child)
			i = next
			continue
		}
		if looksLikeMappingEntry(rest) {
			return nil, i, fmt.Errorf("line %d: mapping-style sequence items are not supported; use a named mapping", ln.number)
		}
		child, err := parseInlineValue(rest, ln.number)
		if err != nil {
			return nil, i, fmt.Errorf("line %d: %w", ln.number, err)
		}
		result.sequence = append(result.sequence, child)
		i++
	}
	return result, i, nil
}

func parseInlineValue(value string, line int) (*node, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return nullNode(line), nil
	}
	if value == "{}" {
		return mapNode(line), nil
	}
	if value == "[]" {
		return sequenceNode(line), nil
	}
	if strings.HasPrefix(value, "[") {
		return parseFlowSequence(value, line)
	}
	if strings.HasPrefix(value, "{") {
		return nil, fmt.Errorf("non-empty flow mappings are not supported")
	}
	if value == "|" || value == ">" || strings.HasPrefix(value, "|") || strings.HasPrefix(value, ">") {
		return nil, fmt.Errorf("block scalars are not supported")
	}
	if strings.HasPrefix(value, "&") || strings.HasPrefix(value, "*") || strings.HasPrefix(value, "!") {
		return nil, fmt.Errorf("YAML anchors, aliases, and tags are not supported")
	}

	parsed, err := parseScalar(value)
	if err != nil {
		return nil, err
	}
	return scalarNode(line, parsed), nil
}

func parseFlowSequence(value string, line int) (*node, error) {
	if !strings.HasSuffix(value, "]") {
		return nil, fmt.Errorf("unterminated flow sequence")
	}
	inner := strings.TrimSpace(value[1 : len(value)-1])
	result := sequenceNode(line)
	if inner == "" {
		return result, nil
	}
	parts, err := splitCommaAware(inner)
	if err != nil {
		return nil, err
	}
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part == "" {
			return nil, fmt.Errorf("empty item in flow sequence")
		}
		if strings.HasPrefix(part, "[") || strings.HasPrefix(part, "{") {
			return nil, fmt.Errorf("nested flow collections are not supported")
		}
		parsed, err := parseScalar(part)
		if err != nil {
			return nil, err
		}
		result.sequence = append(result.sequence, scalarNode(line, parsed))
	}
	return result, nil
}

func parseScalar(value string) (any, error) {
	if strings.ContainsRune(value, '\x00') {
		return nil, fmt.Errorf("NUL bytes are not allowed")
	}
	if strings.HasPrefix(value, "\"") {
		if !strings.HasSuffix(value, "\"") || len(value) < 2 {
			return nil, fmt.Errorf("unterminated double-quoted scalar")
		}
		unquoted, err := strconv.Unquote(value)
		if err != nil {
			return nil, fmt.Errorf("invalid double-quoted scalar: %w", err)
		}
		return unquoted, nil
	}
	if strings.HasPrefix(value, "'") {
		if !strings.HasSuffix(value, "'") || len(value) < 2 {
			return nil, fmt.Errorf("unterminated single-quoted scalar")
		}
		inner := value[1 : len(value)-1]
		return strings.ReplaceAll(inner, "''", "'"), nil
	}
	lower := strings.ToLower(value)
	switch lower {
	case "true":
		return true, nil
	case "false":
		return false, nil
	case "null", "~":
		return nil, nil
	}
	if i, err := strconv.Atoi(value); err == nil {
		return i, nil
	}
	return value, nil
}

func splitKeyValue(text string) (string, string, error) {
	quote := rune(0)
	escaped := false
	for idx, r := range text {
		if quote == '"' && escaped {
			escaped = false
			continue
		}
		if quote == '"' && r == '\\' {
			escaped = true
			continue
		}
		if quote != 0 {
			if r == quote {
				quote = 0
			}
			continue
		}
		if r == '\'' || r == '"' {
			quote = r
			continue
		}
		if r == ':' {
			key := strings.TrimSpace(text[:idx])
			if key == "" {
				return "", "", fmt.Errorf("mapping key cannot be empty")
			}
			if !validKey(key) {
				return "", "", fmt.Errorf("invalid mapping key %q", key)
			}
			return key, strings.TrimSpace(text[idx+1:]), nil
		}
	}
	return "", "", fmt.Errorf("expected 'key: value' mapping entry")
}

func validKey(key string) bool {
	for i, r := range key {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9' && i > 0) || r == '_' || r == '-' || r == '.' {
			continue
		}
		return false
	}
	return true
}

func isSequenceLine(text string) bool {
	return text == "-" || strings.HasPrefix(text, "- ")
}

func stripComment(text string) (string, error) {
	quote := rune(0)
	escaped := false
	for idx, r := range text {
		if quote == '"' && escaped {
			escaped = false
			continue
		}
		if quote == '"' && r == '\\' {
			escaped = true
			continue
		}
		if quote != 0 {
			if r == quote {
				quote = 0
			}
			continue
		}
		if r == '\'' || r == '"' {
			quote = r
			continue
		}
		if r == '#' && (idx == 0 || text[idx-1] == ' ' || text[idx-1] == '\t') {
			return strings.TrimRight(text[:idx], " \t"), nil
		}
	}
	if quote != 0 {
		return "", fmt.Errorf("unterminated quoted scalar")
	}
	return text, nil
}

func splitCommaAware(text string) ([]string, error) {
	var parts []string
	start := 0
	quote := rune(0)
	escaped := false
	for idx, r := range text {
		if quote == '"' && escaped {
			escaped = false
			continue
		}
		if quote == '"' && r == '\\' {
			escaped = true
			continue
		}
		if quote != 0 {
			if r == quote {
				quote = 0
			}
			continue
		}
		if r == '\'' || r == '"' {
			quote = r
			continue
		}
		if r == ',' {
			parts = append(parts, text[start:idx])
			start = idx + 1
		}
	}
	if quote != 0 {
		return nil, fmt.Errorf("unterminated quoted scalar in flow sequence")
	}
	parts = append(parts, text[start:])
	return parts, nil
}

func looksLikeMappingEntry(text string) bool {
	quote := rune(0)
	escaped := false
	for idx, r := range text {
		if quote == '"' && escaped {
			escaped = false
			continue
		}
		if quote == '"' && r == '\\' {
			escaped = true
			continue
		}
		if quote != 0 {
			if r == quote {
				quote = 0
			}
			continue
		}
		if r == '\'' || r == '"' {
			quote = r
			continue
		}
		if r != ':' {
			continue
		}
		key := strings.TrimSpace(text[:idx])
		if key == "" || !validKey(key) {
			return false
		}
		rest := text[idx+1:]
		return rest == "" || strings.HasPrefix(rest, " ") || strings.HasPrefix(rest, "\t")
	}
	return false
}
