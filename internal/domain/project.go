package domain

// Project is the normalized identity of the project currently controlled by DevDoctor.
type Project struct {
	ID      string
	Name    string
	Root    string
	Profile string
}
