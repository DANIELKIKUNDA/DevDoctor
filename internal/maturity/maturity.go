package maturity

type Inputs struct {
	ConfigValid          bool
	PreflightReady       bool
	HasRun               bool
	RunSuccessful        bool
	CertificationFresh   bool
	CertificationVerdict string
	ReleaseLocalPassed   bool
	ExternalGatesPassed  bool
}
type Result struct {
	Level   string   `json:"level"`
	Rank    int      `json:"rank"`
	Reasons []string `json:"reasons"`
}

func Evaluate(i Inputs) Result {
	r := Result{Level: "UNPROVEN", Rank: 0}
	if !i.ConfigValid {
		r.Reasons = append(r.Reasons, "configuration is not validated")
		return r
	}
	r = Result{Level: "CONFIGURED", Rank: 1}
	if !i.PreflightReady {
		r.Reasons = append(r.Reasons, "preflight is not ready")
		return r
	}
	r = Result{Level: "READY", Rank: 2}
	if !i.HasRun || !i.RunSuccessful {
		r.Reasons = append(r.Reasons, "no successful current run")
		return r
	}
	r = Result{Level: "VERIFIED", Rank: 3}
	if !i.CertificationFresh || i.CertificationVerdict != "CERTIFIED" {
		r.Reasons = append(r.Reasons, "fresh certification is missing")
		return r
	}
	r = Result{Level: "CERTIFIED", Rank: 4}
	if !i.ReleaseLocalPassed {
		r.Reasons = append(r.Reasons, "local release gates are incomplete")
		return r
	}
	r = Result{Level: "RELEASE_CANDIDATE", Rank: 5}
	if !i.ExternalGatesPassed {
		r.Reasons = append(r.Reasons, "native/CI/provider external gates remain pending")
		return r
	}
	return Result{Level: "RELEASE_READY", Rank: 6}
}
