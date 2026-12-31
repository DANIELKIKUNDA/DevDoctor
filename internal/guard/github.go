package guard

import (
	"context"
	"encoding/json"
	"net/http"
	"time"
)

var githubAPI = "https://api.github.com"

// Remote is what GitHub shows to everybody. DevDoctor sends no account and no
// code, and asks only when the owner clicks.
type Remote struct {
	Visible  bool   `json:"visible"`            // public repository
	Branch   string `json:"branch,omitempty"`   // default branch
	Run      string `json:"run,omitempty"`      // conclusion of the last check, or its status
	Time     string `json:"time,omitempty"`     // date of the last check
	URL      string `json:"url,omitempty"`      // page of the last check
	Required string `json:"required,omitempty"` // yes, no or unknown
	Offline  bool   `json:"offline,omitempty"`  // no usable answer
}

func AskGitHub(ctx context.Context, repo string) Remote {
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	out := Remote{Required: "unknown"}
	get := func(path string, v any) int {
		req, err := http.NewRequestWithContext(ctx, "GET", githubAPI+"/repos/"+repo+path, nil)
		if err != nil {
			return 0
		}
		req.Header.Set("Accept", "application/vnd.github+json")
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			return 0
		}
		defer res.Body.Close()
		if res.StatusCode == 200 && json.NewDecoder(http.MaxBytesReader(nil, res.Body, 8<<20)).Decode(v) != nil {
			return 0
		}
		return res.StatusCode
	}
	var project struct {
		Branch string `json:"default_branch"`
	}
	switch get("", &project) {
	case 200:
		out.Visible, out.Branch = true, project.Branch
	case http.StatusNotFound: // private, or no such repository
		return out
	default: // no connection, or too many questions
		out.Offline = true
		return out
	}
	var runs struct {
		Runs []struct {
			Status, Conclusion string
			URL                string `json:"html_url"`
			Time               string `json:"updated_at"`
		} `json:"workflow_runs"`
	}
	if get("/actions/workflows/devdoctor.yml/runs?per_page=1", &runs) == 200 && len(runs.Runs) > 0 {
		r := runs.Runs[0]
		if out.Run = r.Conclusion; out.Run == "" {
			out.Run = r.Status
		}
		out.Time, out.URL = r.Time, r.URL
	}
	var rules []struct {
		Type       string
		Parameters struct {
			Checks []struct{ Context string } `json:"required_status_checks"`
		}
	}
	var branch struct {
		Protection struct {
			Checks struct{ Contexts []string } `json:"required_status_checks"`
		}
	}
	a, b := get("/rules/branches/"+project.Branch, &rules), get("/branches/"+project.Branch, &branch)
	for _, rule := range rules {
		for _, check := range rule.Parameters.Checks {
			if rule.Type == "required_status_checks" && check.Context == "devdoctor" {
				out.Required = "yes"
			}
		}
	}
	for _, name := range branch.Protection.Checks.Contexts {
		if name == "devdoctor" {
			out.Required = "yes"
		}
	}
	if out.Required != "yes" && a == 200 && b == 200 {
		out.Required = "no"
	}
	return out
}
