package performance

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/DANIELKIKUNDA/DevDoctor/internal/platform/atomicfile"
	"github.com/DANIELKIKUNDA/DevDoctor/internal/platform/privatefile"
)

type Sample struct {
	Metric        string    `json:"metric"`
	Value         float64   `json:"value"`
	Unit          string    `json:"unit"`
	LowerIsBetter bool      `json:"lower_is_better"`
	Source        string    `json:"source,omitempty"`
	GitHead       string    `json:"git_head,omitempty"`
	RecordedAt    time.Time `json:"recorded_at"`
}
type Comparison struct {
	Metric       string  `json:"metric"`
	Unit         string  `json:"unit"`
	Current      float64 `json:"current"`
	Baseline     float64 `json:"baseline"`
	DeltaPercent float64 `json:"delta_percent"`
	Regression   bool    `json:"regression"`
	Samples      int     `json:"samples"`
}
type Report struct {
	Comparisons      []Comparison `json:"comparisons"`
	Regressions      []string     `json:"regressions"`
	ThresholdPercent float64      `json:"threshold_percent"`
	GeneratedAt      time.Time    `json:"generated_at"`
}
type Store struct{ StateDir string }

func (s Store) Add(sample Sample) error {
	if strings.TrimSpace(sample.Metric) == "" || math.IsNaN(sample.Value) || math.IsInf(sample.Value, 0) {
		return errors.New("invalid performance sample")
	}
	if sample.RecordedAt.IsZero() {
		sample.RecordedAt = time.Now().UTC()
	}
	path := filepath.Join(s.StateDir, "performance", "metrics.ndjson")
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	f, err := privatefile.Open(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY)
	if err != nil {
		return err
	}
	defer f.Close()
	b, err := json.Marshal(sample)
	if err != nil {
		return err
	}
	if _, err = f.Write(append(b, '\n')); err != nil {
		return err
	}
	return f.Sync()
}
func (s Store) Load() ([]Sample, error) {
	path := filepath.Join(s.StateDir, "performance", "metrics.ndjson")
	f, err := os.Open(path)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var out []Sample
	scan := bufio.NewScanner(f)
	line := 0
	for scan.Scan() {
		line++
		var x Sample
		if err := json.Unmarshal(scan.Bytes(), &x); err != nil {
			return nil, fmt.Errorf("metrics line %d: %w", line, err)
		}
		out = append(out, x)
	}
	return out, scan.Err()
}
func Compare(samples []Sample, threshold float64) Report {
	if threshold <= 0 {
		threshold = 10
	}
	r := Report{ThresholdPercent: threshold, GeneratedAt: time.Now().UTC()}
	by := map[string][]Sample{}
	for _, s := range samples {
		k := s.Metric + "\x00" + s.Unit
		by[k] = append(by[k], s)
	}
	keys := make([]string, 0, len(by))
	for k := range by {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		xs := by[k]
		sort.SliceStable(xs, func(i, j int) bool { return xs[i].RecordedAt.Before(xs[j].RecordedAt) })
		if len(xs) < 2 {
			continue
		}
		cur := xs[len(xs)-1]
		prev := make([]float64, 0, len(xs)-1)
		for _, x := range xs[:len(xs)-1] {
			prev = append(prev, x.Value)
		}
		base := median(prev)
		delta := 0.0
		if base != 0 {
			delta = (cur.Value - base) / math.Abs(base) * 100
		}
		reg := false
		if cur.LowerIsBetter {
			reg = delta > threshold
		} else {
			reg = delta < -threshold
		}
		c := Comparison{Metric: cur.Metric, Unit: cur.Unit, Current: cur.Value, Baseline: base, DeltaPercent: delta, Regression: reg, Samples: len(xs)}
		r.Comparisons = append(r.Comparisons, c)
		if reg {
			r.Regressions = append(r.Regressions, cur.Metric)
		}
	}
	return r
}

var benchRE = regexp.MustCompile(`^(Benchmark\S+)\s+\d+\s+([0-9.]+)\s+ns/op(?:\s+([0-9.]+)\s+B/op)?(?:\s+([0-9.]+)\s+allocs/op)?`)

func ParseGoBenchmark(text string, at time.Time) []Sample {
	var out []Sample
	for _, line := range strings.Split(text, "\n") {
		m := benchRE.FindStringSubmatch(strings.TrimSpace(line))
		if m == nil {
			continue
		}
		name := strings.Split(m[1], "-")[0]
		v, _ := strconv.ParseFloat(m[2], 64)
		out = append(out, Sample{Metric: "go." + name + ".ns/op", Value: v, Unit: "ns/op", LowerIsBetter: true, Source: "go-benchmark", RecordedAt: at})
		if m[3] != "" {
			v, _ = strconv.ParseFloat(m[3], 64)
			out = append(out, Sample{Metric: "go." + name + ".B/op", Value: v, Unit: "B/op", LowerIsBetter: true, Source: "go-benchmark", RecordedAt: at})
		}
		if m[4] != "" {
			v, _ = strconv.ParseFloat(m[4], 64)
			out = append(out, Sample{Metric: "go." + name + ".allocs/op", Value: v, Unit: "allocs/op", LowerIsBetter: true, Source: "go-benchmark", RecordedAt: at})
		}
	}
	return out
}
func median(v []float64) float64 {
	if len(v) == 0 {
		return 0
	}
	x := append([]float64(nil), v...)
	sort.Float64s(x)
	m := len(x) / 2
	if len(x)%2 == 1 {
		return x[m]
	}
	return (x[m-1] + x[m]) / 2
}
func WriteReport(path string, r Report) error {
	b, err := json.MarshalIndent(r, "", "  ")
	if err != nil {
		return err
	}
	return atomicfile.Write(path, append(b, '\n'), 0o600)
}
