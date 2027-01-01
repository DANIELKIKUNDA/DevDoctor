package guard

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/DANIELKIKUNDA/DevDoctor/internal/architecture"
)

// The Git hook judges the exact content of the next commit. The files on the
// disk may differ: partial staging, forgotten files, later edits. The index is
// copied to a temporary folder, so the project itself is never touched.

const (
	maxStagedFiles = 200000
	maxStagedBytes = 512 << 20
	maxOtherBytes  = 1 << 20 // larger non-source files only need to exist
)

type stagedFile struct {
	name, mode, id string
	size           int64
}

// stagedGit keeps the environment set by Git: "git commit FILE" prepares its own
// index and names it in GIT_INDEX_FILE.
func stagedGit(ctx context.Context, top string, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, "git", append([]string{"--no-pager", "-c", "core.fsmonitor=false"}, args...)...)
	cmd.Dir = top
	cmd.Env = append(os.Environ(), "GIT_NO_REPLACE_OBJECTS=1", "GIT_TERMINAL_PROMPT=0")
	return cmd
}

// exportIndex writes the staged tree in dst and returns the submodules, whose
// sources are not part of the commit.
func exportIndex(ctx context.Context, top, dst string) (submodules []string, err error) {
	// write-tree builds the very tree that the commit will record.
	tree, err := stagedGit(ctx, top, "write-tree").Output()
	if err != nil {
		return nil, fmt.Errorf("the staged content cannot be read / contenu préparé illisible: %w", err)
	}
	list, err := stagedGit(ctx, top, "ls-tree", "-r", "-l", "-z", "--full-tree", strings.TrimSpace(string(tree))).Output()
	if err != nil {
		return nil, err
	}
	var files []stagedFile
	var request strings.Builder
	var total int64
	made := map[string]bool{}
	for _, record := range strings.Split(strings.TrimSuffix(string(list), "\x00"), "\x00") {
		if record == "" {
			continue
		}
		meta, name, ok := strings.Cut(record, "\t")
		fields := strings.Fields(meta)
		if !ok || len(fields) != 4 || len(files) >= maxStagedFiles || !safeName(name) {
			return nil, fmt.Errorf("unsupported staged path / chemin préparé non pris en charge: %q", name)
		}
		if dir := path.Dir(name); !made[dir] {
			made[dir] = true
			if err := os.MkdirAll(filepath.Join(dst, filepath.FromSlash(dir)), 0700); err != nil {
				return nil, err
			}
		}
		if fields[0] == "160000" {
			submodules = append(submodules, name)
			if err := os.MkdirAll(filepath.Join(dst, filepath.FromSlash(name)), 0700); err != nil {
				return nil, err
			}
			continue
		}
		size, err := strconv.ParseInt(fields[3], 10, 64)
		if err != nil {
			return nil, err
		}
		if size > maxOtherBytes && architecture.SourceLanguage(name) == "" && fields[0] != "120000" {
			if err := create(dst, name, nil); err != nil {
				return nil, err
			}
			continue
		}
		if total += size; total > maxStagedBytes {
			return nil, errors.New("staged content over 512 MiB / contenu préparé de plus de 512 Mio")
		}
		files = append(files, stagedFile{name, fields[0], fields[2], size})
		request.WriteString(fields[2] + "\n")
	}
	if len(files) == 0 {
		return submodules, nil
	}
	cmd := stagedGit(ctx, top, "cat-file", "--batch")
	cmd.Stdin = strings.NewReader(request.String())
	pipe, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	reader := bufio.NewReaderSize(pipe, 1<<16)
	for _, f := range files {
		if err = extract(reader, dst, f); err != nil {
			_ = cmd.Process.Kill()
			_ = cmd.Wait()
			return nil, err
		}
	}
	return submodules, cmd.Wait()
}

func safeName(name string) bool {
	if !filepath.IsLocal(filepath.FromSlash(name)) || strings.Contains(name, "\\") || path.Clean(name) != name {
		return false
	}
	for _, segment := range strings.Split(name, "/") {
		if strings.EqualFold(segment, ".git") {
			return false
		}
	}
	return true
}

func create(dst, name string, data []byte) error {
	// Exclusive creation also refuses two names that this disk cannot tell apart.
	f, err := os.OpenFile(filepath.Join(dst, filepath.FromSlash(name)), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	_, err = f.Write(data)
	return errors.Join(err, f.Close())
}

func extract(reader *bufio.Reader, dst string, f stagedFile) error {
	header, err := reader.ReadString('\n')
	if err != nil {
		return err
	}
	if header != fmt.Sprintf("%s blob %d\n", f.id, f.size) {
		return fmt.Errorf("unexpected Git object / objet Git inattendu: %s", f.name)
	}
	data := make([]byte, f.size+1)
	if _, err := io.ReadFull(reader, data); err != nil {
		return err
	}
	data = data[:f.size]
	// Links are created last-resort as text, as Git does without link support.
	if f.mode == "120000" && os.Symlink(filepath.FromSlash(string(data)), filepath.Join(dst, filepath.FromSlash(f.name))) == nil {
		return nil
	}
	return create(dst, f.name, data)
}

// committed reads the rules recorded by a commit, if any.
func committed(ctx context.Context, root, ref string) (Config, bool, error) {
	var data bytes.Buffer
	cmd := exec.CommandContext(ctx, "git", "-C", root, "cat-file", "blob", ref+":./"+ConfigFile)
	cmd.Stdout = &data
	if cmd.Run() != nil {
		return Config{}, false, nil
	}
	c, err := Decode(data.Bytes())
	return c, true, err
}

// everCommitted also finds rules that were deleted since, on any branch.
func everCommitted(ctx context.Context, root string) bool {
	for _, args := range [][]string{{"ls-files", "--", ConfigFile}, {"log", "--all", "-1", "--format=%H", "--", ConfigFile}} {
		out, err := gitOutput(ctx, root, args...)
		var exit *exec.ExitError
		if err == nil && out != "" || errors.As(err, &exit) && exit.ExitCode() < 0 {
			return true // found, or stopped before the answer: ask the owner
		}
	}
	return false
}

// withoutProjectTools removes the project's own folders from PATH: an analyzer
// must never come from the code it checks, and the copy has another root.
func withoutProjectTools(root string) error {
	var kept []string
	for _, dir := range filepath.SplitList(os.Getenv("PATH")) {
		if !filepath.IsAbs(dir) {
			continue
		}
		real, err := filepath.EvalSymlinks(dir)
		if err != nil || !outside(root, dir) || !outside(root, real) {
			continue
		}
		kept = append(kept, dir)
	}
	for _, name := range []string{"DEVDOCTOR_JAVA21", "DEVDOCTOR_NS_PYTHON", "DEVDOCTOR_NS_DEPS", "DEVDOCTOR_DART_PYTHON", "DEVDOCTOR_DART_DEPS", "DEVDOCTOR_TYPESCRIPT_MODULE", "DEVDOCTOR_FLUTTER_ROOT"} {
		tool := os.Getenv(name)
		if tool == "" {
			continue
		}
		if real, err := filepath.EvalSymlinks(tool); err != nil || !outside(root, real) {
			return fmt.Errorf("%s: analyzer inside the project / analyseur dans le projet", name)
		}
	}
	return os.Setenv("PATH", strings.Join(kept, string(os.PathListSeparator)))
}

// RunStaged checks the content of the next commit.
func (s Store) RunStaged(ctx context.Context, start string) (Result, error) {
	project, entry, findErr := s.Find(start)
	top, err := gitOutput(ctx, start, "rev-parse", "--show-toplevel")
	if err != nil {
		return Result{}, err
	}
	if top, err = Canonical(filepath.FromSlash(top)); err != nil {
		return Result{}, err
	}
	if project == "" {
		project = top // the rules file may have been deleted
	}
	rel, err := filepath.Rel(top, project)
	if err != nil || !filepath.IsLocal(rel) {
		return Result{}, fmt.Errorf("%w: %s", ErrNotConfigured, top)
	}
	head, inHead, headErr := committed(ctx, project, "HEAD")
	tmp, err := os.MkdirTemp("", "devdoctor-commit-")
	if err != nil {
		return Result{}, err
	}
	defer os.RemoveAll(tmp)
	if tmp, err = filepath.EvalSymlinks(tmp); err != nil {
		return Result{}, err
	}
	submodules, err := exportIndex(ctx, top, tmp)
	if err != nil {
		return Result{}, err
	}
	copied := filepath.Join(tmp, rel)
	staged, stagedErr := readShared(copied)
	rules := entry.Config
	unverified := findErr != nil
	switch {
	case !unverified:
	case inHead && headErr == nil:
		rules = head
	case stagedErr == nil:
		rules = staged
	case inHead || !errors.Is(stagedErr, ErrNotConfigured):
		return Result{}, ErrInvalid
	default:
		return Result{}, findErr
	}
	if err := os.MkdirAll(copied, 0700); err != nil {
		return Result{}, err
	}
	if err := withoutProjectTools(project); err != nil {
		return Result{}, err
	}
	// The commit decides which analyzers are needed, not the working folder.
	Providers(ctx, project, Languages(ctx, copied))
	en := rules.Lang == "en"
	r := Check(withChanged(ctx, project, "--cached", "HEAD"), copied, rules)
	r.Project = filepath.Base(project)
	absent := errors.Is(stagedErr, ErrNotConfigured)
	changed := !absent && (stagedErr != nil || staged.digest() != rules.digest()) || absent && inHead
	if changed && unverified && stagedErr == nil {
		// Concluding a merge may bring the rules of the other branch.
		if other, ok, err := committed(ctx, project, "MERGE_HEAD"); ok && err == nil && other.digest() == staged.digest() {
			changed = false
		}
	}
	if changed {
		r.changedRules(en)
	}
	if unverified {
		r.unapproved(en)
	}
	for _, name := range submodules {
		if within, err := filepath.Rel(rel, filepath.FromSlash(name)); err == nil && filepath.IsLocal(within) {
			r.review(en, func(en bool) Issue {
				return Issue{Level: Orange, Code: "SUBMODULE_UNCHECKED", File: filepath.ToSlash(within),
					Title: text(en, "Ce sous-module n’est pas contrôlé ici.", "This submodule is not checked here."),
					Why:   text(en, "Son code appartient à un autre dépôt et ne fait pas partie de ce commit.", "Its code belongs to another repository and is not part of this commit."),
					Fix:   text(en, "Activez DevDoctor dans le dépôt du sous-module.", "Enable DevDoctor in the repository of the submodule.")}
			})
		}
	}
	return r, nil
}
