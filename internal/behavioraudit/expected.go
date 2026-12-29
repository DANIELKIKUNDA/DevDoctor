package behavioraudit

import (
	"bytes"
	"fmt"
	"sort"
)

// CheckExpected compares supplied evidence only. It does not execute a project
// or attest to the provenance, freshness or completeness of the observations.
func CheckExpected(path, pin string, observed []byte) ([]string, int, error) {
	raw, err := readPinned(path, pin, maxOutputBytes)
	if err != nil {
		return nil, 0, err
	}
	return compareExpected(raw, observed)
}

func compareExpected(raw, observed []byte) ([]string, int, error) {
	table := func(data []byte) (map[string]any, error) {
		v, e := parseJSON(data)
		m, ok := v.(map[string]any)
		if e != nil || !ok || len(m) > 256 || len(data) > maxOutputBytes {
			return nil, fmt.Errorf("invalid scenario table")
		}
		for k := range m {
			if !idRE.MatchString(k) {
				return nil, fmt.Errorf("invalid scenario identifier")
			}
		}
		return m, nil
	}
	want, err := table(raw)
	if err != nil || len(want) == 0 || unsafeInput(want) {
		return nil, 0, fmt.Errorf("invalid expectations")
	}
	got, err := table(observed)
	if err != nil {
		return nil, 0, err
	}
	for id := range got {
		if _, ok := want[id]; !ok {
			return nil, 0, fmt.Errorf("unexpected scenario")
		}
	}
	bad := []string{}
	for id, expected := range want {
		actual, ok := got[id]
		a, e1 := canonicalJSON(actual)
		b, e2 := canonicalJSON(expected)
		if e1 != nil || e2 != nil {
			return nil, 0, fmt.Errorf("cannot compare values")
		}
		if !ok || !bytes.Equal(a, b) {
			bad = append(bad, id)
		}
	}
	sort.Strings(bad)
	return bad, len(want), nil
}
