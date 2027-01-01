package domain

import (
	"testing"
	"time"
)

func TestEvaluate(t *testing.T) {
	day := 24 * time.Hour
	start := time.Date(2027, 1, 2, 9, 0, 0, 0, time.UTC)
	mine, other := "ABCD-EFGH-IJKL-MNOP", "ZZZZ-EFGH-IJKL-MNOP"
	key := func(kind Kind, machine string) *Licence {
		return &Licence{ID: "1", Holder: "A", Kind: kind, Machine: machine, Issued: start, Updates: start.AddDate(1, 0, 0)}
	}
	for name, c := range map[string]struct {
		s       Situation
		state   State
		days    int
		allowed bool
	}{
		"first minute":           {Situation{Now: start}, Trial, 14, true},
		"last day":               {Situation{Now: start.Add(14*day - time.Second)}, Trial, 1, true},
		"trial over":             {Situation{Now: start.Add(14 * day)}, Expired, 0, false},
		"clock set back":         {Situation{Now: start.Add(day), Seen: start.Add(20 * day)}, Expired, 0, false},
		"clock corrected":        {Situation{Now: start.Add(day), Seen: start.Add(day + 3*time.Hour)}, Trial, 13, true},
		"clock before the start": {Situation{Now: start.Add(-time.Hour)}, Trial, 14, true},
		"own computer":           {Situation{Now: start.Add(900 * day), Licence: key(Machine, "abcd efgh ijkl mnop")}, Active, 0, true},
		"copied key, trial left": {Situation{Now: start.Add(day), Licence: key(Machine, other)}, OtherMachine, 13, true},
		"copied key, no trial":   {Situation{Now: start.Add(30 * day), Licence: key(Machine, other)}, OtherMachine, 0, false},
		"skill":                  {Situation{Now: start.Add(30 * day), Licence: key(Skill, "")}, Active, 0, true},
		"version too new":        {Situation{Now: start.Add(500 * day), Released: start.AddDate(1, 0, 1), Licence: key(Machine, mine)}, Outdated, 0, false},
		"covered version, later": {Situation{Now: start.Add(5000 * day), Released: start.AddDate(1, 0, 0), Licence: key(Machine, mine)}, Active, 0, true},
	} {
		c.s.Started, c.s.Machine = start, mine
		got := c.s.Evaluate()
		if got.State != c.state || got.Days != c.days || got.Allowed() != c.allowed {
			t.Errorf("%s: %+v", name, got)
		}
	}
	// A computer without a code never matches a key made for a computer.
	if got := (Situation{Started: start, Now: start.Add(30 * day), Licence: key(Machine, mine)}).Evaluate(); got.Allowed() {
		t.Error("unknown computer accepted", got)
	}
}

func TestValidate(t *testing.T) {
	now := time.Now()
	good := Licence{ID: "1", Holder: "A", Kind: Machine, Machine: "ABCDEFGHIJKLMNOP", Issued: now, Updates: now.Add(time.Hour)}
	if err := good.Validate(); err != nil {
		t.Fatal(err)
	}
	for name, change := range map[string]func(*Licence){
		"no holder": func(l *Licence) { l.Holder = " " }, "short machine": func(l *Licence) { l.Machine = "ABC" }, "no machine": func(l *Licence) { l.Machine = "" },
		"unknown kind": func(l *Licence) { l.Kind = "x" }, "skill with machine": func(l *Licence) { l.Kind = Skill }, "no end": func(l *Licence) { l.Updates = time.Time{} },
	} {
		l := good
		change(&l)
		if l.Validate() == nil {
			t.Error(name)
		}
	}
}
