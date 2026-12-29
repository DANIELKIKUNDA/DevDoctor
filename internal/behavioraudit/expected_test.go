package behavioraudit

import "testing"

func TestBehaviorIndependentExpected(t *testing.T) {
	s := exampleScenario()
	s.ExpectedOutput = []byte(`{"amount":60,"status":"ok"}`)
	for _, tc := range []struct{ a, b, status string }{
		{"60", "60.00", "pass"},
		{"140", "140", "failed"},
		{"60", "140", "failed"},
		{"140", "60", "failed"},
	} {
		row := ScenarioReport{Baseline: &Observation{}, Candidate: &Observation{}}
		obs := func(v string) rawObservation {
			return rawObservation{output: []byte(`{"amount":` + v + `,"status":"ok"}`)}
		}
		compareScenario(s, obs(tc.a), obs(tc.b), &row)
		if row.Status != tc.status {
			t.Fatalf("expected %s, got %+v", tc.status, row)
		}
	}
	for _, invalid := range []string{`{}`, `{"a":1,"a":2}`, `[]`, `{"a":true} false`} {
		if _, _, err := compareExpected([]byte(invalid), []byte("{}")); err == nil {
			t.Fatal("invalid contract accepted")
		}
	}
}
