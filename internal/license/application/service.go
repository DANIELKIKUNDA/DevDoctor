// Package application answers two questions: may this computer use DevDoctor,
// and is this key good for it? Files, machine and signature are ports.
package application

import (
	"errors"
	"time"

	"github.com/DANIELKIKUNDA/DevDoctor/internal/license/domain"
)

// Record is what DevDoctor remembers on this computer. Nothing is sent.
type Record struct {
	Started time.Time `json:"started"`
	Seen    time.Time `json:"seen"`
	Key     string    `json:"key,omitempty"`
}

type Store interface {
	Load() Record // the zero value on a new computer
	Save(Record) error
}

type Verifier interface {
	Open(key string) (domain.Licence, error)
}

type Service struct {
	Store    Store
	Keys     Verifier
	Machine  string // code of this computer, empty when unknown
	Released time.Time
	Now      func() time.Time
}

var (
	ErrOtherMachine = errors.New("this key belongs to another computer; send the code of this computer to get yours / cette clé appartient à un autre ordinateur ; envoyez le code de cet ordinateur pour recevoir la vôtre")
	ErrOutdated     = errors.New("this key does not cover this version; renew it or keep the earlier version / cette clé ne couvre pas cette version ; renouvelez-la ou gardez la version précédente")
)

// Status starts the trial on a new computer. A folder that cannot be written,
// as in the closed environment of an assistant, does not stop the work.
func (s *Service) Status() domain.Status {
	now := s.Now().UTC().Truncate(time.Second)
	r := s.Store.Load()
	changed := false
	if r.Started.IsZero() {
		r.Started, changed = now, true
	}
	if now.Sub(r.Seen) >= time.Hour {
		r.Seen, changed = now, true
	}
	if changed {
		_ = s.Store.Save(r)
	}
	var licence *domain.Licence
	if r.Key != "" {
		if l, err := s.Keys.Open(r.Key); err == nil {
			licence = &l
		}
	}
	return s.evaluate(r, licence, now)
}

func (s *Service) evaluate(r Record, l *domain.Licence, now time.Time) domain.Status {
	return domain.Situation{Licence: l, Machine: s.Machine, Started: r.Started, Seen: r.Seen, Now: now, Released: s.Released}.Evaluate()
}

// Activate keeps the former key unless the new one works here.
func (s *Service) Activate(key string) (domain.Status, error) {
	before := s.Status()
	l, err := s.Keys.Open(key)
	if err != nil {
		return before, err
	}
	r := s.Store.Load()
	status := s.evaluate(r, &l, s.Now().UTC())
	switch status.State {
	case domain.OtherMachine:
		return before, ErrOtherMachine
	case domain.Outdated:
		return before, ErrOutdated
	}
	r.Key = key
	return status, s.Store.Save(r)
}
