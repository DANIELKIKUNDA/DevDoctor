// Package domain holds the rules of a DevDoctor licence. It reads no file, no
// clock and no network: everything arrives as a value.
package domain

import (
	"errors"
	"strings"
	"time"
)

// TrialDays is the free use of a new computer.
const TrialDays = 14

// clockSlack accepts a clock that was corrected by a few hours.
const clockSlack = 48 * time.Hour

type Kind string

const (
	Machine Kind = "machine" // one computer, sold directly
	Skill   Kind = "skill"   // comes with a skill bought on a marketplace
)

// Licence is what the publisher signs.
type Licence struct {
	ID      string    `json:"id"`
	Holder  string    `json:"holder"`
	Kind    Kind      `json:"kind"`
	Machine string    `json:"machine,omitempty"`
	Issued  time.Time `json:"issued"`
	Updates time.Time `json:"updates"` // versions published until this day are covered
}

var ErrIncomplete = errors.New("incomplete licence / licence incomplète")

// Validate refuses a licence that could not be honoured.
func (l Licence) Validate() error {
	if strings.TrimSpace(l.ID) == "" || strings.TrimSpace(l.Holder) == "" || l.Issued.IsZero() || !l.Updates.After(l.Issued) {
		return ErrIncomplete
	}
	if l.Kind == Machine && len(NormalizeMachine(l.Machine)) == machineLength || l.Kind == Skill && l.Machine == "" {
		return nil
	}
	return ErrIncomplete
}

const machineLength = 16

// NormalizeMachine forgives the dashes, spaces and small letters of a typed code.
func NormalizeMachine(code string) string {
	return strings.Map(func(r rune) rune {
		switch {
		case r >= 'a' && r <= 'z':
			return r - 'a' + 'A'
		case r >= 'A' && r <= 'Z', r >= '2' && r <= '7':
			return r
		}
		return -1
	}, code)
}

type State string

const (
	Trial        State = "trial"
	Active       State = "active"
	Expired      State = "expired"       // the trial is over
	OtherMachine State = "other_machine" // the key belongs to another computer
	Outdated     State = "outdated"      // the program is newer than the covered versions
)

// Situation is everything the verdict depends on.
type Situation struct {
	Licence  *Licence
	Machine  string
	Started  time.Time // first use on this computer
	Seen     time.Time // latest moment already observed
	Now      time.Time
	Released time.Time // publication of the running program
}

type Status struct {
	State   State     `json:"state"`
	Days    int       `json:"days"` // days left in the trial
	Holder  string    `json:"holder,omitempty"`
	Updates time.Time `json:"updates"`
	Machine string    `json:"machine"`
}

// Allowed tells whether DevDoctor may check a project.
func (s Status) Allowed() bool { return s.State == Active || s.Days > 0 }

func (s Situation) problem() State {
	switch l := s.Licence; {
	case l == nil:
		return Trial
	case l.Kind == Machine && NormalizeMachine(l.Machine) != NormalizeMachine(s.Machine):
		return OtherMachine
	case s.Released.After(l.Updates):
		return Outdated
	}
	return Active
}

// Evaluate never lets a clock set back extend the trial.
func (s Situation) Evaluate() Status {
	out := Status{State: s.problem(), Machine: s.Machine}
	if s.Licence != nil {
		out.Holder, out.Updates = s.Licence.Holder, s.Licence.Updates
	}
	if out.State == Active {
		return out
	}
	now := s.Now
	if s.Seen.Sub(now) > clockSlack {
		now = s.Seen
	}
	if used := now.Sub(s.Started); used < 0 {
		out.Days = TrialDays
	} else {
		out.Days = max(0, TrialDays-int(used/(24*time.Hour)))
	}
	if out.State == Trial && out.Days == 0 {
		out.State = Expired
	}
	return out
}
