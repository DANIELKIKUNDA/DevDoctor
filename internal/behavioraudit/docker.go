package behavioraudit

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

type limitedOutput struct {
	buf      bytes.Buffer
	limit    int
	overflow bool
}

func (w *limitedOutput) Write(p []byte) (int, error) {
	n := len(p)
	remaining := w.limit - w.buf.Len()
	if n > remaining {
		w.overflow = true
		if remaining > 0 {
			_, _ = w.buf.Write(p[:remaining])
		}
	} else {
		_, _ = w.buf.Write(p)
	}
	return n, nil
}

// Do not inherit application secrets, proxy settings, Docker contexts,
// credential helpers, SSH agents, or runtime preload/import variables.
func systemEnv(exe string) []string {
	pathParts := []string{filepath.Dir(exe)}
	var env []string
	for _, entry := range os.Environ() {
		key, value, _ := strings.Cut(entry, "=")
		switch strings.ToUpper(key) {
		case "SYSTEMROOT", "WINDIR":
			if runtime.GOOS == "windows" {
				env = append(env, key+"="+value)
				pathParts = append(pathParts, filepath.Join(value, "System32"))
			}
		case "COMSPEC", "PATHEXT":
			if runtime.GOOS == "windows" {
				env = append(env, key+"="+value)
			}
		}
	}
	if runtime.GOOS != "windows" {
		pathParts = append(pathParts, "/usr/bin", "/bin")
	}
	env = append(env, "PATH="+strings.Join(pathParts, string(os.PathListSeparator)), "LANG=C", "LC_ALL=C")
	return env
}

type dockerRunner struct {
	exe, host, config, temp, image string
	env                            []string
}

func newDockerRunner(ctx context.Context, root, temp, image string) (scenarioRunner, error) {
	exe, err := exec.LookPath("docker")
	if err != nil {
		return nil, fmt.Errorf("local Docker Linux engine required; no host execution fallback")
	}
	exe, err = resolve(exe)
	if err != nil || !outside(root, exe) {
		return nil, fmt.Errorf("Docker executable must be independently installed outside checkout")
	}
	config := filepath.Join(temp, "docker-config")
	if err = os.Mkdir(config, 0700); err != nil {
		return nil, fmt.Errorf("cannot create private Docker config")
	}
	env := append(systemEnv(exe), "HOME="+temp, "USERPROFILE="+temp, "TMP="+temp, "TEMP="+temp, "TMPDIR="+temp, "DOCKER_CONFIG="+config)
	d := &dockerRunner{exe: exe, config: config, temp: temp, image: image, env: env}
	hosts := []string{"unix:///var/run/docker.sock"}
	if runtime.GOOS == "windows" {
		hosts = []string{"npipe:////./pipe/docker_engine", "npipe:////./pipe/dockerDesktopLinuxEngine"}
	}
	var engine bool
	for _, host := range hosts {
		d.host = host
		out, _, e := d.command(ctx, 10*time.Second, nil, 4096, "info", "--format", "{{.OSType}} {{.MemoryLimit}} {{.SwapLimit}} {{.PidsLimit}} {{.CPUCfsQuota}}")
		if e == nil && strings.TrimSpace(string(out)) == "linux true true true true" {
			engine = true
			break
		}
	}
	if !engine {
		return nil, fmt.Errorf("local Docker Linux engine with resource-limit support unavailable; remote Docker contexts are not accepted")
	}
	out, _, err := d.command(ctx, 10*time.Second, nil, maxContractBytes, "image", "inspect", image)
	if err != nil {
		return nil, fmt.Errorf("approved local image unavailable; no image pull performed")
	}
	var images []struct {
		ID     string `json:"Id"`
		Config struct {
			Env     []string       `json:"Env"`
			Volumes map[string]any `json:"Volumes"`
		} `json:"Config"`
	}
	if json.Unmarshal(out, &images) != nil || len(images) != 1 || images[0].ID != image {
		return nil, fmt.Errorf("local Docker image identity mismatch")
	}
	if len(images[0].Config.Volumes) > 0 {
		return nil, fmt.Errorf("approved image declares writable volumes; use an isolated test image without volumes")
	}
	for _, entry := range images[0].Config.Env {
		key, value, ok := strings.Cut(entry, "=")
		if !ok || sensitiveName(key) || unsafeInput(value) {
			return nil, fmt.Errorf("approved image contains URL or credential-like environment defaults")
		}
	}
	return d, nil
}

func (d *dockerRunner) command(ctx context.Context, timeout time.Duration, stdin []byte, limit int, args ...string) ([]byte, []byte, error) {
	sub, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	argv := append([]string{"--host", d.host, "--config", d.config}, args...)
	cmd := exec.CommandContext(sub, d.exe, argv...)
	cmd.Dir = d.temp
	cmd.Env = d.env
	cmd.Stdin = bytes.NewReader(stdin)
	cmd.WaitDelay = 2 * time.Second
	out := &limitedOutput{limit: limit}
	errOut := &limitedOutput{limit: limit}
	cmd.Stdout = out
	cmd.Stderr = errOut
	err := cmd.Run()
	if sub.Err() != nil {
		return out.buf.Bytes(), errOut.buf.Bytes(), fmt.Errorf("isolated command timed out or was cancelled")
	}
	if out.overflow || errOut.overflow {
		return out.buf.Bytes(), errOut.buf.Bytes(), fmt.Errorf("isolated command output exceeded limit")
	}
	return out.buf.Bytes(), errOut.buf.Bytes(), err
}
func randomName() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	return "devdoctor-behavior-" + hex.EncodeToString(b[:]), nil
}
func safeMount(path string) bool {
	return filepath.IsAbs(path) && !strings.ContainsAny(path, ",\r\n\x00")
}
func (d *dockerRunner) observe(ctx context.Context, source, harness string, s Scenario) (obs rawObservation, err error) {
	obs.exit = -1
	start := time.Now()
	defer func() { obs.duration = time.Since(start) }()
	if !safeMount(source) || !safeMount(harness) {
		return obs, fmt.Errorf("snapshot path unsupported by isolated mount")
	}
	name, e := randomName()
	if e != nil {
		return obs, fmt.Errorf("cannot create fresh isolation identity")
	}
	// Never reuse a container, even when base and candidate bytes match.
	// Remove by unique name on cancellation/creation failure as well.
	createdID := ""
	defer func() {
		cleanupCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		if createdID != "" {
			if _, _, e = d.command(cleanupCtx, 10*time.Second, nil, 4096, "rm", "-f", createdID); e != nil {
				err = fmt.Errorf("isolated container cleanup failed")
			}
		} else {
			// A failed create can race with its response. Look only for the
			// random name and our unique label before removing any object.
			out, _, inspectErr := d.command(cleanupCtx, 5*time.Second, nil, 4096, "container", "inspect", "--format", "{{.Id}} {{index .Config.Labels \"com.volcanotech.devdoctor.behavior\"}}", name)
			if inspectErr == nil {
				fields := strings.Fields(string(out))
				if len(fields) != 2 || !shaRE.MatchString(fields[0]) || fields[1] != name {
					err = fmt.Errorf("isolated container cleanup identity could not be verified")
					return
				}
				if _, _, e = d.command(cleanupCtx, 5*time.Second, nil, 4096, "rm", "-f", fields[0]); e != nil {
					err = fmt.Errorf("isolated container cleanup failed")
				}
			}
		}
	}()
	argv := []string{
		"create", "--pull", "never", "--name", name, "--hostname", "devdoctor-behavior",
		"--label", "com.volcanotech.devdoctor.behavior=" + name,
		"--interactive", "--network", "none", "--read-only", "--cap-drop", "ALL", "--security-opt", "no-new-privileges:true",
		"--user", "65534:65534", "--pids-limit", "64", "--memory", "512m", "--memory-swap", "512m", "--cpus", "1",
		"--ipc", "none", "--no-healthcheck", "--log-driver", "none",
		"--tmpfs", "/tmp:rw,noexec,nosuid,nodev,size=64m,mode=1777",
		"--mount", "type=bind,src=" + source + ",dst=/project,readonly",
		"--mount", "type=bind,src=" + harness + ",dst=/harness,readonly",
		"--workdir", "/project", "--entrypoint", "/harness",
	}
	for _, setting := range []string{"HOME=/tmp", "TMPDIR=/tmp", "APP_ENV=test", "NODE_ENV=test", "DEVDOCTOR_BEHAVIOR_TEST=1", "TZ=UTC", "LANG=C.UTF-8", "PYTHONDONTWRITEBYTECODE=1", "PYTHONHASHSEED=0"} {
		argv = append(argv, "--env", setting)
	}
	argv = append(argv, d.image, s.ID)
	out, _, e := d.command(ctx, 20*time.Second, nil, 4096, argv...)
	if e != nil {
		return obs, fmt.Errorf("cannot create isolated test container")
	}
	id := strings.TrimSpace(string(out))
	if !shaRE.MatchString(id) {
		return obs, fmt.Errorf("isolated container identity invalid")
	}
	createdID = id
	if e = d.verifyContainer(ctx, id); e != nil {
		return obs, e
	}
	// No shell command or project-provided command line is interpreted:
	// the approved external harness is the only entrypoint and receives
	// the approved scenario ID plus canonical JSON as data.
	input := append(append([]byte(nil), s.Input...), '\n')
	stdout, _, startErr := d.command(ctx, time.Duration(s.TimeoutSeconds)*time.Second, input, maxOutputBytes, "start", "--attach", "--interactive", id)
	if startErr != nil {
		// Only a normal nonzero application exit can still be an
		// observation. A timeout, overflow or unavailable process is not.
		if _, ok := startErr.(*exec.ExitError); !ok {
			return obs, startErr
		}
	}
	stateRaw, _, e := d.command(ctx, 10*time.Second, nil, 4096, "container", "inspect", "--format", "{{json .State}}", id)
	if e != nil {
		return obs, fmt.Errorf("isolated exit status unavailable")
	}
	var state struct {
		Status    string `json:"Status"`
		ExitCode  int    `json:"ExitCode"`
		OOMKilled bool   `json:"OOMKilled"`
		Error     string `json:"Error"`
	}
	if json.Unmarshal(stateRaw, &state) != nil || state.Status != "exited" || state.OOMKilled || state.Error != "" || state.ExitCode < 0 || state.ExitCode > 124 {
		return obs, fmt.Errorf("isolated test did not produce normal observed exit")
	}
	if startErr != nil && startErr.(*exec.ExitError).ExitCode() != state.ExitCode {
		return obs, fmt.Errorf("isolated command and observed exit disagree")
	}
	obs.exit = state.ExitCode
	obs.output = stdout
	return obs, nil
}

func (d *dockerRunner) verifyContainer(ctx context.Context, id string) error {
	raw, _, err := d.command(ctx, 10*time.Second, nil, maxContractBytes, "container", "inspect", id)
	if err != nil {
		return fmt.Errorf("isolated container configuration unavailable")
	}
	var objects []struct {
		ID     string `json:"Id"`
		Image  string `json:"Image"`
		Config struct {
			User       string   `json:"User"`
			WorkingDir string   `json:"WorkingDir"`
			Entrypoint []string `json:"Entrypoint"`
			Env        []string `json:"Env"`
		}
		HostConfig struct {
			NetworkMode    string            `json:"NetworkMode"`
			ReadonlyRootfs bool              `json:"ReadonlyRootfs"`
			Privileged     bool              `json:"Privileged"`
			CapDrop        []string          `json:"CapDrop"`
			CapAdd         []string          `json:"CapAdd"`
			SecurityOpt    []string          `json:"SecurityOpt"`
			PidsLimit      int64             `json:"PidsLimit"`
			Memory         int64             `json:"Memory"`
			MemorySwap     int64             `json:"MemorySwap"`
			NanoCPUs       int64             `json:"NanoCpus"`
			IpcMode        string            `json:"IpcMode"`
			PidMode        string            `json:"PidMode"`
			Tmpfs          map[string]string `json:"Tmpfs"`
			LogConfig      struct {
				Type string `json:"Type"`
			} `json:"LogConfig"`
		}
		Mounts []struct {
			Type        string `json:"Type"`
			Destination string `json:"Destination"`
			RW          bool   `json:"RW"`
		}
	}
	if json.Unmarshal(raw, &objects) != nil || len(objects) != 1 {
		return fmt.Errorf("isolated container inspection invalid")
	}
	o := objects[0]
	h := o.HostConfig
	if o.ID != id || o.Image != d.image || o.Config.User != "65534:65534" || o.Config.WorkingDir != "/project" ||
		len(o.Config.Entrypoint) != 1 || o.Config.Entrypoint[0] != "/harness" || h.NetworkMode != "none" || !h.ReadonlyRootfs || h.Privileged ||
		len(h.CapAdd) > 0 || !contains(h.CapDrop, "ALL") || (!contains(h.SecurityOpt, "no-new-privileges:true") && !contains(h.SecurityOpt, "no-new-privileges=true") && !contains(h.SecurityOpt, "no-new-privileges")) ||
		h.PidsLimit != 64 || h.Memory != 512<<20 || h.MemorySwap != 512<<20 || h.NanoCPUs != 1000000000 || h.IpcMode != "none" || h.PidMode == "host" || h.LogConfig.Type != "none" {
		return fmt.Errorf("required runtime isolation is not active")
	}
	if len(h.Tmpfs) != 1 || !strings.Contains(h.Tmpfs["/tmp"], "noexec") || !strings.Contains(h.Tmpfs["/tmp"], "nosuid") || !strings.Contains(h.Tmpfs["/tmp"], "nodev") || !(strings.Contains(h.Tmpfs["/tmp"], "size=64m") || strings.Contains(h.Tmpfs["/tmp"], "size=67108864")) {
		return fmt.Errorf("bounded temporary isolation is not active")
	}
	for _, entry := range o.Config.Env {
		key, value, ok := strings.Cut(entry, "=")
		if !ok || sensitiveName(key) || unsafeInput(value) {
			return fmt.Errorf("container contains URL or credential-like environment settings")
		}
	}
	// Docker's bounded /tmp tmpfs is represented in HostConfig.Tmpfs,
	// and may appear in Mounts on some engine versions. Only the two
	// explicitly approved read-only host bind mounts are allowed.
	seen := map[string]bool{}
	for _, m := range o.Mounts {
		if m.Type == "tmpfs" && m.Destination == "/tmp" {
			continue
		}
		if m.Type != "bind" || m.RW || (m.Destination != "/project" && m.Destination != "/harness") || seen[m.Destination] {
			return fmt.Errorf("unexpected or writable host mount")
		}
		seen[m.Destination] = true
	}
	if !seen["/project"] || !seen["/harness"] {
		return fmt.Errorf("required read-only snapshot mounts absent")
	}
	return nil
}
func contains(values []string, want string) bool {
	for _, v := range values {
		if strings.EqualFold(v, want) {
			return true
		}
	}
	return false
}

// removePrivateTree removes only paths created by this package. Windows
// read-only snapshot files may require clearing their read-only attribute.
func removePrivateTree(root string) error {
	_ = filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.Type()&os.ModeSymlink != 0 {
			return nil
		}
		if d.IsDir() {
			_ = os.Chmod(path, 0700)
		} else {
			_ = os.Chmod(path, 0600)
		}
		return nil
	})
	return os.RemoveAll(root)
}

var _ io.Writer = (*limitedOutput)(nil)
