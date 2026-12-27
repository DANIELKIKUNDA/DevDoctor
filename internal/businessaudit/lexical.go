package businessaudit

import (
	"regexp"
	"strings"
	"unicode"
)

var camel = regexp.MustCompile(`([a-z])([A-Z])`)
var comparison = regexp.MustCompile(`(?:<=?|>=?)\s*-?[0-9]+`)
var arithmetic = regexp.MustCompile(`[A-Za-z0-9_.)]\s*[+*%-]\s*[A-Za-z0-9_(]`)
var identifiers = regexp.MustCompile(`[\p{L}_][\p{L}\p{N}_]*`)
var noiseName = regexp.MustCompile(`(?i)\b(?:validate|validation|format|serialize|deserialize|render|display|parse|configure|setup|bootstrap|wire)\w*\s*\(`)

// This deliberately limited scanner rejects regex literals, templates, JSX and
// ambiguous slash tokens. It never interprets project strings as source.
func lexical(src string, path string, terms vocabulary) ([]signal, bool) {
	techWords := map[string]bool{}
	for _, w := range terms.TechnicalAge {
		techWords[w] = true
	}
	tokenize := func(name string) []string {
		return strings.FieldsFunc(strings.ToLower(camel.ReplaceAllString(name, "${1}_${2}")), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
	}
	contextTechnical := false
	for _, w := range tokenize(path) {
		contextTechnical = contextTechnical || techWords[w]
	}
	moneyWords := map[string]bool{}
	metricWords := map[string]bool{}
	for _, w := range terms.Money {
		moneyWords[w] = true
	}
	for _, w := range terms.Metrics {
		metricWords[w] = true
	}
	if !strings.Contains(src, "\n") {
		src += "\n"
	}
	var clean strings.Builder
	quote := rune(0)
	escaped := false
	block := false
	lineComment := false
	rr := []rune(src)
	for i := 0; i < len(rr); i++ {
		c := rr[i]
		next := rune(0)
		if i+1 < len(rr) {
			next = rr[i+1]
		}
		if c == '\n' {
			clean.WriteRune(c)
			lineComment = false
			if quote != 0 {
				return nil, false
			}
			continue
		}
		if lineComment {
			continue
		}
		if block {
			if c == '*' && next == '/' {
				block = false
				i++
				clean.WriteByte(' ')
			}
			continue
		}
		if quote != 0 {
			if escaped {
				escaped = false
				continue
			}
			if c == '\\' {
				escaped = true
				continue
			}
			if c == quote {
				quote = 0
				clean.WriteByte(' ')
			}
			continue
		}
		if c == '\'' || c == '"' {
			quote = c
			clean.WriteByte(' ')
			continue
		}
		if c == '/' && next == '/' {
			lineComment = true
			i++
			continue
		}
		if c == '/' && next == '*' {
			block = true
			i++
			clean.WriteByte(' ')
			continue
		}
		if c == '/' || c == '`' {
			return nil, false
		}
		if unicode.IsControl(c) && c != '\t' && c != '\r' {
			return nil, false
		}
		clean.WriteRune(c)
	}
	if block || quote != 0 {
		return nil, false
	}
	var out []signal
	for i, line := range strings.Split(clean.String(), "\n") {
		if noiseName.MatchString(line) {
			continue
		}
		money, metric := false, false
		for _, name := range identifiers.FindAllString(line, -1) {
			words := tokenize(name)
			technical := false
			for _, w := range words {
				technical = technical || techWords[w]
			}
			for _, w := range words {
				money = money || moneyWords[w]
				if w == "age" && (technical || len(words) == 1 && contextTechnical) {
					continue
				}
				metric = metric || metricWords[w]
			}
		}
		if money && arithmetic.MatchString(line) {
			out = append(out, signal{"BUSINESS_MONEY_CALCULATION", i + 1})
		}
		if metric && comparison.MatchString(line) {
			out = append(out, signal{"BUSINESS_FIXED_THRESHOLD", i + 1})
		}
		if metric && strings.Contains(line, "if") && strings.Count(line, "&&")+strings.Count(line, "||") >= 2 && len(comparison.FindAllString(line, -1)) >= 3 {
			out = append(out, signal{"BUSINESS_COMPLEX_CONDITION", i + 1})
		}
	}
	return out, true
}
