package performance

import (
	"math"
	"testing"
	"time"
)

func TestCompareLowerIsBetterRegression(t *testing.T) {
	now := time.Now()
	xs := []Sample{{Metric: "lat", Value: 100, Unit: "ms", LowerIsBetter: true, RecordedAt: now.Add(-2 * time.Minute)}, {Metric: "lat", Value: 102, Unit: "ms", LowerIsBetter: true, RecordedAt: now.Add(-time.Minute)}, {Metric: "lat", Value: 130, Unit: "ms", LowerIsBetter: true, RecordedAt: now}}
	r := Compare(xs, 10)
	if len(r.Regressions) != 1 || !r.Comparisons[0].Regression {
		t.Fatalf("%+v", r)
	}
}
func TestCompareHigherIsBetterRegression(t *testing.T) {
	now := time.Now()
	xs := []Sample{{Metric: "rps", Value: 100, Unit: "rps", RecordedAt: now.Add(-time.Minute)}, {Metric: "rps", Value: 80, Unit: "rps", RecordedAt: now}}
	r := Compare(xs, 10)
	if len(r.Regressions) != 1 {
		t.Fatalf("%+v", r)
	}
}
func TestMedian(t *testing.T) {
	if median([]float64{3, 1, 2}) != 2 || median([]float64{1, 3}) != 2 {
		t.Fatal("median")
	}
}
func TestParseGoBenchmark(t *testing.T) {
	s := ParseGoBenchmark("BenchmarkHash-8  1000  123.4 ns/op  64 B/op  2 allocs/op\n", time.Now())
	if len(s) != 3 || s[0].Metric != "go.BenchmarkHash.ns/op" || math.Abs(s[0].Value-123.4) > .01 {
		t.Fatalf("%+v", s)
	}
}
func TestStoreRoundTripAndCorruption(t *testing.T) {
	st := Store{StateDir: t.TempDir()}
	if err := st.Add(Sample{Metric: "x", Value: 1, Unit: "ms"}); err != nil {
		t.Fatal(err)
	}
	xs, err := st.Load()
	if err != nil || len(xs) != 1 {
		t.Fatalf("%+v %v", xs, err)
	}
	if err := st.Add(Sample{Metric: "x", Value: math.NaN()}); err == nil {
		t.Fatal("nan accepted")
	}
}
