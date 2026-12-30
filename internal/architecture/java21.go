package architecture

import (
	"bufio"
	"context"
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"fmt"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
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
	return resolveJava(req.paths, unauditedJava(req), string(output))
}

func resolveJava(paths []string, outside map[string]string, output string) (readFacts, error) {
	facts := map[string]*fileFacts{}
	types := map[string][]string{}
	packages := map[string]bool{}
	members := map[string][]string{}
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
			// package-info.java legitimately declares no type.
			f.javaLimited = f.javaLimited || a[3] != "empty" || path.Base(p) != "package-info.java"
		case "reflection":
			sum := sha256.Sum256([]byte(a[3]))
			f.unknown = append(f.unknown, unverifiableImport{Line: line, Fingerprint: hex.EncodeToString(sum[:])})
		case "type":
			if i := strings.LastIndexByte(a[3], '.'); i > 0 {
				packages[a[3][:i]] = true
				if m := members[a[3][:i]]; len(m) == 0 || m[len(m)-1] != p {
					members[a[3][:i]] = append(m, p)
				}
			}
			types[a[3]] = append(types[a[3]], p)
		case "qualified":
			f.imports = append(f.imports, sourceDependency{Import: a[3], Line: line, TargetRel: ":qualified"})
		case "import", "static", "platform":
			f.imports = append(f.imports, sourceDependency{Import: a[3], Line: line, TargetRel: ":" + a[1], Platform: a[1] == "platform"})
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
	roots := projectRoots(packages, ".", "java")
	remaining := 50000
	for _, p := range paths {
		f := facts[p]
		var kept []sourceDependency
		for _, d := range f.imports {
			kind := d.TargetRel
			d.TargetRel = ""
			if d.Platform || kind == ":qualified" && !hasProjectPrefix(d.Import, packages) {
				if d.Platform {
					kept = append(kept, d)
				}
				continue
			}
			var owners []string
			name, wildcard := strings.CutSuffix(d.Import, ".*")
			if kind == ":import" && wildcard && packages[name] {
				owners = members[name]
			} else {
				// A nested type, a static member or a field may follow the type name.
				for {
					if owners = types[name]; len(owners) > 0 || strings.Count(name, ".") < 1 {
						break
					}
					name = name[:strings.LastIndexByte(name, '.')]
				}
				if len(owners) > 1 {
					owners = nil
				}
			}
			if len(owners) == 0 {
				if target := unauditedTarget(d.Import, outside); target != "" {
					d.TargetRel = target
					kept = append(kept, d)
					continue
				}
				// Nothing named java.* can come from a library.
				d.External = !strings.HasPrefix(d.Import, "java.") && !ownedName(name0(d.Import), roots, ".")
				f.javaLimited = f.javaLimited || !d.External
				kept = append(kept, d)
				continue
			}
			remaining -= len(owners)
			if remaining < 0 {
				return nil, fmt.Errorf("Java graph exceeds 50000 edges")
			}
			for _, owner := range owners {
				if owner == p {
					continue
				}
				d.TargetRel = owner
				kept = append(kept, d)
			}
		}
		f.imports = kept
	}
	return func(p string) (fileFacts, error) {
		if f := facts[p]; f != nil {
			return *f, nil
		}
		return fileFacts{}, fmt.Errorf("unknown Java file")
	}, nil
}

var javaPackage = regexp.MustCompile(`(?m)^[ \t]*package[ \t]+([\w.]+)[ \t]*;`)

// unauditedJava maps package.Type, and package.*, to local sources that have no
// architecture group. Only the package line is read; nothing is compiled.
func unauditedJava(req analyzerRequest) map[string]string {
	out := map[string]string{}
	remaining := int64(16 << 20)
	for i, p := range req.outside {
		st, err := req.tree.stat(p, true)
		if i >= 20000 || err != nil || !st.Mode().IsRegular() || st.Size() > 2<<20 || st.Size() > remaining {
			continue
		}
		data, err := req.tree.readFile(p)
		if err != nil {
			continue
		}
		remaining -= st.Size()
		if m := javaPackage.FindSubmatch(data); m != nil {
			for _, name := range []string{string(m[1]) + "." + strings.TrimSuffix(path.Base(p), ".java"), string(m[1]) + ".*"} {
				if out[name] == "" {
					out[name] = p
				}
			}
		}
	}
	return out
}

// unauditedTarget also accepts a nested type or a static member.
func unauditedTarget(name string, outside map[string]string) string {
	if target := outside[name]; target != "" {
		return target
	}
	name = name0(name)
	for {
		if target := outside[name]; target != "" {
			return target
		}
		i := strings.LastIndexByte(name, '.')
		if i < 0 {
			return ""
		}
		name = name[:i]
	}
}

func name0(name string) string { return strings.TrimSuffix(name, ".*") }
