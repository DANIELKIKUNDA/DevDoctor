package businessaudit

import (
	"errors"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Vocabulary is shared by the AST providers and the limited lexical fallback.
// 'total' is deliberately not a financial or business term by itself.
var moneyTerms = strings.Fields("amount price fee fees tax discount balance salary payment montant prix solde frais taxe remise salaire paiement")
var defaultBusinessTerms = strings.Fields("age score grade retards lateness absence absences credits quantity quantite stock capacity seats points note notes moyenne average attendance abandon abandons inscrit inscrits inscription inscriptions dropout dropouts enrolled enrolment enrollment")

// Technical age indicators are shared by Python, TypeScript, and lexical
// providers; explicit business age identifiers (e.g. student_age) remain.
var technicalAgeTerms = strings.Fields("hb heartbeat health monitor monitoring readiness liveness cache token session uptime elapsed duration latency timeout retry connection socket process request response ping ttl seconds millis milliseconds timestamp")

type vocabulary struct {
	TechnicalAge []string `json:"technical_age"`
	Money        []string `json:"money"`
	Metrics      []string `json:"metrics"`
}
type providerInput struct {
	Sources    map[string][]byte `json:"sources"`
	Vocabulary vocabulary        `json:"vocabulary"`
}

func normalizeTerms(input []string) ([]string, error) {
	if len(input) > 100 {
		return nil, errors.New("business_terms must contain at most 100 terms")
	}
	set := map[string]bool{}
	for _, s := range input {
		s = strings.ToLower(strings.TrimSpace(s))
		if utf8.RuneCountInString(s) < 2 || utf8.RuneCountInString(s) > 40 {
			return nil, errors.New("business_terms entries must be 2–40 letters or digits")
		}
		for i, r := range s {
			if !unicode.IsLetter(r) && (i == 0 || !unicode.IsDigit(r)) {
				return nil, errors.New("business_terms entries must be literal identifier tokens (letters or digits)")
			}
		}
		set[s] = true
	}
	out := make([]string, 0, len(set))
	for s := range set {
		out = append(out, s)
	}
	sort.Strings(out)
	return out, nil
}
func vocab(extra []string) vocabulary {
	m := append([]string(nil), moneyTerms...)
	metrics := append(append(append([]string(nil), m...), defaultBusinessTerms...), extra...)
	return vocabulary{Money: m, Metrics: metrics, TechnicalAge: append([]string(nil), technicalAgeTerms...)}
}
