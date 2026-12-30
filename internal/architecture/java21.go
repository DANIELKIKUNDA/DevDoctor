package architecture

import (
	"bufio"
	"context"
	_ "embed"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

//go:embed java21.txt
var javaSource string

var javaAdapter = analyzerAdapter{"java21-explicit-imports", 1, loadJavaFacts}

func javaEnabled() bool { return os.Getenv("DEVDOCTOR_JAVA21") != "" }

func loadJavaFacts(ctx context.Context, req analyzerRequest) (readFacts, error) {
	if len(req.paths) == 0 {
		return nil, nil
	}
	if len(req.paths) > 2000 {
		return nil, fmt.Errorf("Java: more than 2000 sources")
	}
	exe := os.Getenv("DEVDOCTOR_JAVA21")
	if !filepath.IsAbs(exe) {
		return nil, fmt.Errorf("DEVDOCTOR_JAVA21 must be absolute")
	}
	exe, err := filepath.EvalSymlinks(exe)
	if err != nil {
		return nil, err
	}
	root, err := filepath.Abs(req.tree.root)
	if err != nil {
		return nil, err
	}
	root, err = filepath.EvalSymlinks(root)
	if err != nil {
		return nil, err
	}
	if rel, e := filepath.Rel(root, exe); e == nil && filepath.IsLocal(rel) {
		return nil, fmt.Errorf("Java executable inside project")
	}
	tmp, err := os.MkdirTemp("", "dd-java-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(tmp)
	if err = os.WriteFile(filepath.Join(tmp, "ImportFacts.java"), []byte(javaSource), 0600); err != nil {
		return nil, err
	}
	remaining := int64(16 << 20)
	for i, p := range req.paths {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		fi, e := req.tree.stat(p, true)
		if e != nil || !fi.Mode().IsRegular() || fi.Size() > remaining {
			return nil, fmt.Errorf("Java input rejected: %s", p)
		}
		data, e := req.tree.readFile(p)
		remaining -= int64(len(data))
		if e != nil || remaining < 0 || !utf8.Valid(data) {
			return nil, fmt.Errorf("invalid Java input: %s", p)
		}
		if e = os.WriteFile(filepath.Join(tmp, strconv.Itoa(i)+".java"), data, 0600); e != nil {
			return nil, e
		}
	}
	ctx, cancel := context.WithTimeout(ctx, 40*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, exe, "-Xmx192m", "-Dfile.encoding=UTF-8", "-Dstdout.encoding=UTF-8", "ImportFacts.java", strconv.Itoa(len(req.paths)))
	cmd.Dir = tmp
	cmd.Env = []string{"CLASSPATH=."}
	for _, key := range []string{"SystemRoot", "TEMP", "TMP", "LANG"} {
		if val := os.Getenv(key); val != "" {
			cmd.Env = append(cmd.Env, key+"="+val)
		}
	}
	output, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("Java 21 parsing failed (JDK, syntax, size or timeout): %w", err)
	}
	return resolveJava(req.paths, string(output))
}

func resolveJava(paths []string, output string) (readFacts, error) {
	facts := map[string]*fileFacts{}
	types := map[string][]string{}
	packages := map[string]bool{}
	scanner := bufio.NewScanner(strings.NewReader(output))
	for scanner.Scan() {
		a := strings.Split(scanner.Text(), "\t")
		if len(a) != 4 {
			return nil, fmt.Errorf("invalid Java output")
		}
		id, e := strconv.Atoi(a[0])
		line, e2 := strconv.Atoi(a[2])
		if e != nil || e2 != nil || id < 0 || id >= len(paths) || line < 1 {
			return nil, fmt.Errorf("invalid Java position")
		}
		p := paths[id]
		f := facts[p]
		if a[1] == "unit" && f == nil {
			facts[p] = &fileFacts{}
			continue
		}
		if f == nil {
			return nil, fmt.Errorf("missing Java unit")
		}
		switch a[1] {
		case "limited":
			f.javaLimited = true
		case "type":
			if i := strings.LastIndexByte(a[3], '.'); i > 0 {
				packages[a[3][:i]] = true
			}
			types[a[3]] = append(types[a[3]], p)
		case "qualified":
			f.imports = append(f.imports, sourceDependency{Import: a[3], Line: line, TargetRel: ":qualified"})
		case "import", "static", "platform":
			f.imports = append(f.imports, sourceDependency{Import: a[3], Line: line, Platform: a[1] == "platform"})
			if a[1] == "static" {
				f.imports[len(f.imports)-1].TargetRel = ":static"
			}
		default:
			return nil, fmt.Errorf("unexpected Java record")
		}
	}
	if scanner.Err() != nil || len(facts) != len(paths) {
		return nil, fmt.Errorf("incomplete Java output")
	}
	for _, owners := range types {
		if len(owners) > 1 {
			for _, p := range owners {
				facts[p].javaLimited = true
			}
		}
	}
	for _, f := range facts {
		kept := f.imports[:0]
		for i := range f.imports {
			entry := f.imports[i]
			if entry.TargetRel == ":qualified" && !hasProjectPrefix(entry.Import, packages) {
				continue
			}
			kept = append(kept, entry)
		}
		f.imports = kept
		for i := range f.imports {
			d := &f.imports[i]
			if d.Platform {
				continue
			}
			key := d.Import
			if d.TargetRel == ":qualified" {
				// A static method/field may follow the type name.
				for len(types[key]) == 0 && strings.Count(key, ".") > 1 {
					key = key[:strings.LastIndexByte(key, '.')]
				}
			}
			if d.TargetRel == ":static" {
				if j := strings.LastIndexByte(key, '.'); j >= 0 {
					key = key[:j]
				}
			}
			d.TargetRel = ""
			if owners := types[key]; len(owners) == 1 {
				d.TargetRel = owners[0]
			} else {
				f.javaLimited = true
			}
		}
	}
	return func(p string) (fileFacts, error) {
		if f := facts[p]; f != nil {
			return *f, nil
		}
		return fileFacts{}, fmt.Errorf("unknown Java file")
	}, nil
}
