package maturity

import "testing"

func TestLevels(t *testing.T) {
	cases := []struct {
		i    Inputs
		want string
	}{{Inputs{}, "UNPROVEN"}, {Inputs{ConfigValid: true}, "CONFIGURED"}, {Inputs{ConfigValid: true, PreflightReady: true}, "READY"}, {Inputs{ConfigValid: true, PreflightReady: true, HasRun: true, RunSuccessful: true}, "VERIFIED"}, {Inputs{ConfigValid: true, PreflightReady: true, HasRun: true, RunSuccessful: true, CertificationFresh: true, CertificationVerdict: "CERTIFIED"}, "CERTIFIED"}, {Inputs{ConfigValid: true, PreflightReady: true, HasRun: true, RunSuccessful: true, CertificationFresh: true, CertificationVerdict: "CERTIFIED", ReleaseLocalPassed: true}, "RELEASE_CANDIDATE"}, {Inputs{ConfigValid: true, PreflightReady: true, HasRun: true, RunSuccessful: true, CertificationFresh: true, CertificationVerdict: "CERTIFIED", ReleaseLocalPassed: true, ExternalGatesPassed: true}, "RELEASE_READY"}}
	for _, c := range cases {
		if g := Evaluate(c.i).Level; g != c.want {
			t.Errorf("got %s want %s", g, c.want)
		}
	}
}
