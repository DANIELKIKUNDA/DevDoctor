package version

import "testing"

func TestCurrentReturnsBuildVariables(t *testing.T) {
	oldVersion, oldCommit, oldDate := Version, Commit, Date
	t.Cleanup(func() { Version, Commit, Date = oldVersion, oldCommit, oldDate })
	Version, Commit, Date = "1.2.3", "abc", "now"
	got := Current()
	if got.Version != "1.2.3" || got.Commit != "abc" || got.Date != "now" {
		t.Fatalf("Current() = %#v", got)
	}
}
