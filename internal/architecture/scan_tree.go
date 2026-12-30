package architecture

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// scanTree presents either the ordinary filesystem or a bounded, verified
// Git projection. It never reads a candidate file when representing the base.
type scanTree struct {
	root      string
	projected *virtualBaseline
	// Import targets already looked up during this scan; nil disables the memo.
	targets map[string]string
}

func (s scanTree) walk(fn fs.WalkDirFunc) error {
	if s.projected == nil {
		return filepath.WalkDir(s.root, fn)
	}
	var visit func(string, virtualEntry) error
	visit = func(rel string, entry virtualEntry) error {
		name := filepath.Join(s.root, filepath.FromSlash(rel))
		err := fn(name, entry, nil)
		if err == filepath.SkipDir && entry.dir {
			return nil
		}
		if err != nil {
			return err
		}
		if entry.dir {
			for _, child := range s.projected.children[rel] {
				if err := visit(child.name, child); err != nil {
					return err
				}
			}
		}
		return nil
	}
	return visit(".", virtualEntry{baselineTreeEntry: baselineTreeEntry{name: ".", dir: true}})
}

func (s scanTree) stat(rel string, lstat bool) (os.FileInfo, error) {
	if s.projected != nil {
		if e, ok := s.projected.lookup(rel); ok {
			return e, nil
		}
		return nil, fs.ErrNotExist
	}
	full := filepath.Join(s.root, filepath.FromSlash(rel))
	if lstat {
		return os.Lstat(full)
	}
	return os.Stat(full)
}
func (s scanTree) readFile(rel string) ([]byte, error) {
	if s.projected != nil {
		e, ok := s.projected.lookup(rel)
		if !ok || e.dir {
			return nil, fs.ErrNotExist
		}
		return s.projected.sources[e.name], nil
	}
	return os.ReadFile(filepath.Join(s.root, filepath.FromSlash(rel)))
}

type virtualEntry struct{ baselineTreeEntry }

func (e virtualEntry) Name() string { return path.Base(e.name) }
func (e virtualEntry) Size() int64  { return e.size }
func (e virtualEntry) Mode() fs.FileMode {
	if e.dir {
		return fs.ModeDir | 0700
	}
	return 0600
}
func (e virtualEntry) ModTime() time.Time         { return time.Time{} }
func (e virtualEntry) IsDir() bool                { return e.dir }
func (e virtualEntry) Sys() any                   { return nil }
func (e virtualEntry) Type() fs.FileMode          { return e.Mode().Type() }
func (e virtualEntry) Info() (fs.FileInfo, error) { return e, nil }

type virtualBaseline struct {
	entries  map[string]virtualEntry
	folded   map[string]string
	children map[string][]virtualEntry
	sources  map[string][]byte
	digests  map[string][]byte
	// An unusual lookup can have platform-specific semantics (e.g. Windows
	// short names or filesystem case folding). Revert to the original disk
	// projection instead of guessing or reporting a weaker answer.
	needsDisk bool
}

const maxVirtualEntries = 50000
const maxVirtualSourceBytes int64 = 64 << 20

func plainVirtualPath(name string) bool {
	if len(name) > 240 || strings.Contains(name, "~") {
		return false
	}
	for _, r := range name {
		if r < 32 || r > 126 {
			return false
		}
	}
	for _, segment := range strings.Split(name, "/") {
		if len(segment) > 255 {
			return false
		}
	}
	return name == "." || safeProjectedTreePath(name)
}

func virtualEligible(entries []baselineTreeEntry) bool {
	if len(entries) > maxVirtualEntries {
		return false
	}
	var size int64
	for _, entry := range entries {
		// Go module analysis consumes arbitrary auxiliary files, and Go's
		// parser is intentionally left on the original verified disk path.
		if !plainVirtualPath(entry.name) || strings.EqualFold(entry.name, "go.mod") || strings.EqualFold(entry.name, "go.sum") || strings.EqualFold(filepath.Ext(entry.name), ".go") {
			return false
		}
		if !entry.dir && virtualSourceNeeded(entry.name) {
			if entry.size > maxVirtualSourceBytes-size {
				return false
			}
			size += entry.size
		}
	}
	return true
}

// dependencyManifest names the files that tell a library from a local source.
// The Git baseline must read the same ones as the working tree.
func dependencyManifest(rel string) bool {
	switch name := path.Base(rel); {
	case name == "pubspec.yaml" || name == "pubspec.lock":
		return dartEnabled()
	case name == "composer.json" || name == "Directory.Packages.props" || strings.HasSuffix(name, ".csproj"):
		return nsEnabled()
	case javaManifest(name):
		return javaEnabled()
	}
	return false
}

func virtualSourceNeeded(rel string) bool {
	return dependencyManifest(rel) || supportedSourceExtension(strings.ToLower(filepath.Ext(rel)))
}
func baselineBlobNeeded(rel string) bool {
	return dependencyManifest(rel) || SourceLanguage(rel) != "" || filepath.Base(rel) == "go.mod" || filepath.Base(rel) == "go.sum"
}
func (v *virtualBaseline) lookup(rel string) (virtualEntry, bool) {
	rel = filepath.ToSlash(filepath.Clean(filepath.FromSlash(rel)))
	if !plainVirtualPath(rel) {
		v.needsDisk = true
		return virtualEntry{}, false
	}
	if rel == "." {
		return virtualEntry{baselineTreeEntry: baselineTreeEntry{name: ".", dir: true}}, true
	}
	if entry, ok := v.entries[rel]; ok {
		return entry, true
	}
	if _, ok := v.folded[strings.ToUpper(rel)]; ok {
		// Even on macOS/Windows, actual volume case behavior may vary.
		v.needsDisk = true
	}
	return virtualEntry{}, false
}

func loadVirtualBaseline(ctx context.Context, root string, entries []baselineTreeEntry) (*virtualBaseline, error) {
	v := &virtualBaseline{entries: map[string]virtualEntry{}, folded: map[string]string{}, children: map[string][]virtualEntry{}, sources: map[string][]byte{}, digests: map[string][]byte{}}
	var sources []baselineTreeEntry
	var batch strings.Builder
	for _, entry := range entries {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		e := virtualEntry{entry}
		v.entries[entry.name] = e
		v.folded[strings.ToUpper(entry.name)] = entry.name
		parent := path.Dir(entry.name)
		v.children[parent] = append(v.children[parent], e)
		if !entry.dir && baselineBlobNeeded(entry.name) {
			sources = append(sources, entry)
			batch.WriteString(entry.oid + "\n")
		}
	}
	for parent := range v.children {
		sort.Slice(v.children[parent], func(i, j int) bool { return v.children[parent][i].Name() < v.children[parent][j].Name() })
	}
	if len(sources) == 0 {
		return v, nil
	}
	cmd := gitCommand(ctx, root, "cat-file", "--batch")
	cmd.Stdin = strings.NewReader(batch.String())
	pipe, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	if err = cmd.Start(); err != nil {
		return nil, err
	}
	success := false
	defer func() {
		if !success {
			_ = cmd.Process.Kill()
			_ = cmd.Wait()
		}
	}()
	reader := bufio.NewReader(pipe)
	for _, entry := range sources {
		if err = ctx.Err(); err != nil {
			return nil, err
		}
		var data bytes.Buffer
		var sink io.Writer = io.Discard
		if virtualSourceNeeded(entry.name) {
			sink = &data
		}
		digest, e := readVerifiedBlob(reader, sink, entry)
		if e != nil {
			return nil, diagnostic("ARCH_BASE_SOURCE_REWRITTEN", "A source blob in the baseline could not be verified against its Git object ID.", entry.name, e)
		}
		if virtualSourceNeeded(entry.name) {
			if int64(data.Len()) != entry.size {
				return nil, fmt.Errorf("verified source size mismatch")
			}
			v.sources[entry.name] = data.Bytes()
		}
		v.digests[entry.name] = digest
		countTiming(ctx, "baseline_source_blobs_verified")
	}
	if _, err = reader.ReadByte(); err != io.EOF {
		return nil, fmt.Errorf("unexpected data following baseline source objects")
	}
	err = cmd.Wait()
	success = true
	if err != nil {
		return nil, err
	}
	return v, nil
}
