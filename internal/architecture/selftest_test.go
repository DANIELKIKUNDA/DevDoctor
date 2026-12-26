package architecture

import (
	"context"
	"testing"
)

func TestSelfTestDetectsBuiltInTrapsAndRecovers(t *testing.T) {
	r, e := SelfTest(context.Background())
	if e != nil || !r.Passed || len(r.Scenarios) != 19 || r.Warnings != 1 || r.Injected != 15 || r.Before != 0 || r.After != 0 {
		t.Fatalf("%+v %v", r, e)
	}
}
