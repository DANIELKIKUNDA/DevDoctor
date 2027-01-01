// Package updatecheck asks, only when the owner clicks, whether a newer version
// was published. It sends nothing about the user and never installs anything.
package updatecheck

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// Repository holds the public downloads, not the source code.
const Repository = "DANIELKIKUNDA/DevDoctor-Telechargements"

var api = "https://api.github.com"

type Answer struct {
	Current string `json:"current"`
	Latest  string `json:"latest,omitempty"` // empty before the first publication
	Newer   bool   `json:"newer"`
	Page    string `json:"page,omitempty"`
}

var ErrOffline = errors.New("no answer; check your connection or try again later / pas de réponse ; vérifiez votre connexion ou réessayez plus tard")

func Ask(ctx context.Context, current string) (Answer, error) {
	out := Answer{Current: current}
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, "GET", api+"/repos/"+Repository+"/releases/latest", nil)
	if err != nil {
		return out, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return out, ErrOffline
	}
	defer res.Body.Close()
	if res.StatusCode == http.StatusNotFound {
		return out, nil
	}
	var release struct {
		Tag string `json:"tag_name"`
	}
	if res.StatusCode != 200 || json.NewDecoder(http.MaxBytesReader(nil, res.Body, 1<<20)).Decode(&release) != nil {
		return out, ErrOffline
	}
	if _, ok := parse(release.Tag); !ok {
		return out, ErrOffline
	}
	out.Latest = strings.TrimPrefix(release.Tag, "v")
	out.Newer = Newer(out.Latest, current)
	// Never an address chosen by the answer.
	out.Page = "https://github.com/" + Repository + "/releases/latest"
	return out, nil
}

func parse(v string) ([3]int, bool) {
	var out [3]int
	parts := strings.Split(strings.TrimPrefix(v, "v"), ".")
	if len(parts) != 3 {
		return out, false
	}
	for i, p := range parts {
		n, err := strconv.Atoi(p)
		if err != nil || n < 0 || len(p) > 6 {
			return out, false
		}
		out[i] = n
	}
	return out, true
}

// Newer compares numbers, not letters: 1.10.0 follows 1.9.0.
func Newer(a, b string) bool {
	x, ok1 := parse(a)
	y, ok2 := parse(b)
	if !ok1 || !ok2 {
		return false
	}
	for i := range x {
		if x[i] != y[i] {
			return x[i] > y[i]
		}
	}
	return false
}
