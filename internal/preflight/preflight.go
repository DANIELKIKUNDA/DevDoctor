package preflight

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/DANIELKIKUNDA/DevDoctor/internal/config"
)

type Status string

const (
	StatusPass Status = "PASS"
	StatusFail Status = "FAIL"
	StatusWarn Status = "WARN"
	StatusNA   Status = "NOT_APPLICABLE"
)

type Check struct {
	ID       string `json:"id"`
	Status   Status `json:"status"`
	Required bool   `json:"required"`
	Observed string `json:"observed,omitempty"`
	Expected string `json:"expected,omitempty"`
	Message  string `json:"message,omitempty"`
}
type Snapshot struct {
	OS          string    `json:"os"`
	Arch        string    `json:"arch"`
	Timestamp   time.Time `json:"timestamp"`
	Checks      []Check   `json:"checks"`
	Fingerprint string    `json:"fingerprint"`
	Ready       bool      `json:"ready"`
	DiskFreeMB  int64     `json:"disk_free_mb"`
}

func Run(ctx context.Context, root, stateDir string, cfg config.PreflightConfig, profile ...string) Snapshot {
	s := Snapshot{OS: runtime.GOOS, Arch: runtime.GOARCH, Timestamp: time.Now().UTC(), Ready: true, DiskFreeMB: -1}
	if len(profile) > 0 && strings.TrimSpace(profile[0]) != "" {
		s.Checks = append(s.Checks, Check{ID: "profile.selected", Status: StatusPass, Required: true, Observed: strings.TrimSpace(profile[0])})
	}
	ids := make([]string, 0, len(cfg.Tools))
	for id := range cfg.Tools {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		req := cfg.Tools[id]
		c := Check{ID: "tool." + id, Required: req.Required, Expected: req.VersionContains}
		path, err := exec.LookPath(req.Executable)
		if err != nil {
			c.Status = choose(req.Required, StatusFail, StatusWarn)
			c.Message = "executable not found"
			if req.Required {
				s.Ready = false
			}
			s.Checks = append(s.Checks, c)
			continue
		}
		c.Observed = path
		c.Status = StatusPass
		if len(req.VersionArgs) > 0 {
			vctx, cancel := context.WithTimeout(ctx, 5*time.Second)
			out, e := exec.CommandContext(vctx, path, req.VersionArgs...).CombinedOutput()
			cancel()
			version := strings.TrimSpace(string(out))
			if len(version) > 300 {
				version = version[:300]
			}
			c.Observed = version
			if e != nil {
				c.Status = choose(req.Required, StatusFail, StatusWarn)
				c.Message = "version command failed"
				if req.Required {
					s.Ready = false
				}
			} else if req.VersionContains != "" && !strings.Contains(version, req.VersionContains) {
				c.Status = choose(req.Required, StatusFail, StatusWarn)
				c.Message = "version expectation not satisfied"
				if req.Required {
					s.Ready = false
				}
			}
		}
		s.Checks = append(s.Checks, c)
	}
	vars := make([]string, 0, len(cfg.Variables))
	for id := range cfg.Variables {
		vars = append(vars, id)
	}
	sort.Strings(vars)
	for _, id := range vars {
		req := cfg.Variables[id]
		_, ok := os.LookupEnv(id)
		c := Check{ID: "env." + id, Required: req.Required, Observed: map[bool]string{true: "present", false: "missing"}[ok]}
		if ok {
			c.Status = StatusPass
		} else {
			c.Status = choose(req.Required, StatusFail, StatusWarn)
			if req.Required {
				s.Ready = false
			}
		}
		s.Checks = append(s.Checks, c)
	}
	services := make([]string, 0, len(cfg.Services))
	for id := range cfg.Services {
		services = append(services, id)
	}
	sort.Strings(services)
	for _, id := range services {
		req := cfg.Services[id]
		timeout := 1500 * time.Millisecond
		if req.Timeout != "" {
			if d, e := time.ParseDuration(req.Timeout); e == nil {
				timeout = d
			}
		}
		addr := net.JoinHostPort(req.Host, strconv.Itoa(req.Port))
		c := Check{ID: "service." + id, Required: req.Required, Expected: addr}
		conn, e := net.DialTimeout("tcp", addr, timeout)
		if e == nil {
			_ = conn.Close()
			c.Status = StatusPass
			c.Observed = "reachable"
		} else {
			c.Status = choose(req.Required, StatusFail, StatusWarn)
			c.Observed = "unreachable"
			c.Message = e.Error()
			if req.Required {
				s.Ready = false
			}
		}
		s.Checks = append(s.Checks, c)
	}
	paths := make([]string, 0, len(cfg.Paths))
	for id := range cfg.Paths {
		paths = append(paths, id)
	}
	sort.Strings(paths)
	for _, id := range paths {
		req := cfg.Paths[id]
		p := filepath.Join(root, filepath.FromSlash(req.Path))
		c := Check{ID: "path." + id, Required: req.Required, Expected: req.Path}
		info, e := os.Stat(p)
		if e != nil {
			c.Status = choose(req.Required, StatusFail, StatusWarn)
			c.Message = e.Error()
			if req.Required {
				s.Ready = false
			}
		} else {
			c.Status = StatusPass
			c.Observed = map[bool]string{true: "directory", false: "file"}[info.IsDir()]
			if req.Writable {
				target := p
				if !info.IsDir() {
					target = filepath.Dir(p)
				}
				f, e := os.CreateTemp(target, ".devdoctor-writecheck-")
				if e != nil {
					c.Status = choose(req.Required, StatusFail, StatusWarn)
					c.Message = "not writable"
					if req.Required {
						s.Ready = false
					}
				} else {
					name := f.Name()
					_ = f.Close()
					_ = os.Remove(name)
				}
			}
		}
		s.Checks = append(s.Checks, c)
	}
	if mb, e := diskFreeMB(root); e == nil {
		s.DiskFreeMB = mb
		c := Check{ID: "disk.free", Required: cfg.DiskMinMB > 0, Observed: fmt.Sprintf("%d MB", mb), Expected: fmt.Sprintf(">= %d MB", cfg.DiskMinMB), Status: StatusPass}
		if cfg.DiskMinMB > 0 && mb < int64(cfg.DiskMinMB) {
			c.Status = StatusFail
			c.Message = "insufficient disk space"
			s.Ready = false
		}
		s.Checks = append(s.Checks, c)
	} else {
		s.Checks = append(s.Checks, Check{ID: "disk.free", Status: StatusWarn, Observed: "unknown", Message: e.Error()})
	}
	if e := probeWritableState(stateDir); e != nil {
		s.Ready = false
		s.Checks = append(s.Checks, Check{ID: "state.writable", Status: StatusFail, Required: true, Message: e.Error()})
	} else {
		s.Checks = append(s.Checks, Check{ID: "state.writable", Status: StatusPass, Required: true, Observed: "writable"})
	}
	s.Fingerprint = fingerprint(s)
	return s
}
func choose(required bool, a, b Status) Status {
	if required {
		return a
	}
	return b
}
func probeWritableState(dir string) error {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	if err := os.Chmod(dir, 0o700); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".preflight-")
	if err != nil {
		return err
	}
	n := f.Name()
	if err := f.Close(); err != nil {
		return err
	}
	return os.Remove(n)
}
func fingerprint(s Snapshot) string {
	h := sha256.New()
	fmt.Fprintln(h, s.OS, s.Arch)
	for _, c := range s.Checks {
		observed := c.Observed
		switch {
		case c.ID == "disk.free":
			// Exact free bytes are volatile and must not stale evidence after writing logs.
			observed = ""
		case c.ID == "state.writable":
			observed = ""
		case strings.HasPrefix(c.ID, "service."):
			// Reachability is represented by the status; error text/latency is volatile.
			observed = ""
		}
		fmt.Fprintln(h, c.ID, c.Status, observed, c.Expected)
	}
	return hex.EncodeToString(h.Sum(nil))
}
