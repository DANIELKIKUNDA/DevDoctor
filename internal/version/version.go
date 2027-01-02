package version

import "time"

var (
	Version = "1.2.0"
	Commit  = "unknown"
	Date    = "unknown"
)

// Released decides which licences cover this version. Change it with Version.
var Released = time.Date(2027, 1, 2, 0, 0, 0, 0, time.UTC)

type Info struct {
	Version string `json:"version"`
	Commit  string `json:"commit"`
	Date    string `json:"date"`
}

func Current() Info {
	return Info{Version: Version, Commit: Commit, Date: Date}
}
