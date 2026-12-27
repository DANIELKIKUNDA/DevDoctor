package routeaudit

import (
	"bytes"
	"regexp"
	"strings"
)

// Accept a single top-level inline script at the beginning of a Vue SFC,
// preceded by whitespace/BOM/HTML comments or one mechanically closed
// top-level template (its contents are not analyzed). This is deliberately
// narrower than a complete Vue compiler and never interprets a template.
var templateOpen = regexp.MustCompile(`(?i)^<template(?:\s|>)`)
var htmlTag = regexp.MustCompile(`(?i)^<(/?)([a-z][a-z0-9:_-]*)(?:\s|/?>)`)
var vueOpen = regexp.MustCompile(`(?i)^<script(?:\s|>)`)
var vueClose = regexp.MustCompile(`(?i)</script\s*>`)
var vueAgain = regexp.MustCompile(`(?i)<script(?:\s|>)`)
var vueAttr = regexp.MustCompile(`^\s+([A-Za-z][A-Za-z0-9_-]*)(?:\s*=\s*(?:"([^"]*)"|'([^']*)'|([A-Za-z0-9_-]+)))?`)

func vueScript(data []byte) ([]byte, string, bool) {
	text := string(data)
	rest := strings.TrimPrefix(text, "\ufeff")
	var ok bool
	rest, ok = skipVueTrivia(rest)
	if !ok {
		return nil, "", false
	}
	if templateOpen.MatchString(rest) {
		index, ok := skipVueTemplate(rest)
		if !ok {
			return nil, "", false
		}
		rest, ok = skipVueTrivia(rest[index:])
		if !ok {
			return nil, "", false
		}
	}
	if !vueOpen.MatchString(rest) {
		return nil, "", false
	}
	offset := len(text) - len(rest)
	end := strings.Index(rest, ">")
	if end < 0 {
		return nil, "", false
	}
	attributes := rest[len("<script"):end]
	kind := "js"
	seen := map[string]bool{}
	for strings.TrimSpace(attributes) != "" {
		a := vueAttr.FindStringSubmatch(attributes)
		if len(a) == 0 {
			return nil, "", false
		}
		key := strings.ToLower(a[1])
		if seen[key] {
			return nil, "", false
		}
		seen[key] = true
		value := ""
		for _, v := range a[2:] {
			if v != "" {
				value = strings.ToLower(v)
				break
			}
		}
		switch key {
		case "setup":
			if value != "" || strings.Contains(a[0], "=") {
				return nil, "", false
			}
		case "lang":
			switch value {
			case "js", "javascript":
				kind = "js"
			case "ts", "typescript":
				kind = "ts"
			default:
				return nil, "", false
			}
		default: // src, module, custom compiler attributes: do not guess.
			return nil, "", false
		}
		attributes = attributes[len(a[0]):]
	}
	start := offset + end + 1
	close := vueClose.FindStringIndex(text[start:])
	if close == nil {
		return nil, "", false
	}
	tail := text[start+close[1]:]
	if vueAgain.MatchString(tail) {
		return nil, "", false
	}
	// Padding restores original line numbers even for multiline attributes.
	padding := bytes.Repeat([]byte("\n"), strings.Count(text[:start], "\n"))
	code := append(padding, []byte(text[start:start+close[0]])...)
	return code, kind, true
}

func skipVueTrivia(rest string) (string, bool) {
	for {
		rest = strings.TrimLeft(rest, " \t\r\n")
		if !strings.HasPrefix(rest, "<!--") {
			return rest, true
		}
		i := strings.Index(rest, "-->")
		if i < 0 {
			return "", false
		}
		rest = rest[i+3:]
	}
}

// Skip only well-bounded template markup, tracking nested template tags,
// quoted attributes and comments. Never accept a script tag found inside
// this region as the SFC script. Complex/malformed markup stays unsupported.
func skipVueTemplate(s string) (int, bool) {
	depth := 0
	for i := 0; i < len(s); {
		rest := s[i:]
		if strings.HasPrefix(rest, "<!--") {
			k := strings.Index(rest, "-->")
			if k < 0 {
				return 0, false
			}
			i += k + 3
			continue
		}
		if strings.HasPrefix(rest, "{{") {
			k := strings.Index(rest, "}}")
			if k < 0 {
				return 0, false
			}
			// An interpolation containing apparent markup is too ambiguous
			// for this intentionally limited scanner.
			if strings.Contains(rest[:k], "<") {
				return 0, false
			}
			i += k + 2
			continue
		}
		if rest[0] != '<' {
			i++
			continue
		}
		m := htmlTag.FindStringSubmatch(rest)
		if len(m) == 0 {
			i++
			continue
		}
		name := strings.ToLower(m[2])
		if name == "script" || name == "style" {
			return 0, false
		}
		var quote byte
		j := 1
		for ; j < len(rest); j++ {
			c := rest[j]
			if quote != 0 {
				if c == quote {
					quote = 0
				}
				continue
			}
			if c == '\'' || c == '"' {
				quote = c
				continue
			}
			if c == '<' {
				return 0, false
			}
			if c == '>' {
				break
			}
		}
		if j == len(rest) || quote != 0 {
			return 0, false
		}
		tag := strings.TrimSpace(rest[:j])
		if name == "template" {
			if m[1] == "/" {
				if depth == 0 {
					return 0, false
				}
				depth--
				if depth == 0 {
					return i + j + 1, true
				}
			} else if !strings.HasSuffix(tag, "/") {
				depth++
			}
		}
		i += j + 1
		if depth == 0 {
			return 0, false
		}
	}
	return 0, false
}
