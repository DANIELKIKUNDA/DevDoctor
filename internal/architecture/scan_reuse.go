package architecture

import (
	"context"
	"crypto/sha256"
	"fmt"
	"os"
)

type scanReuseKey struct{}
type fullArchitectureScanKey struct{}

// WithFullArchitectureScan disables the memory projection and AST reuse for
// independent differential verification. It does not change the policy.
func WithFullArchitectureScan(ctx context.Context) context.Context {
	return context.WithValue(ctx, fullArchitectureScanKey{}, true)
}

type astReuseKey struct {
	Path     string
	Digest   [32]byte
	Contract bool
	Dynamic  bool
}
type providerStamp struct {
	path string
	info os.FileInfo
}

func stampProvider(path string) (providerStamp, error) {
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() {
		return providerStamp{}, fmt.Errorf("trusted analyzer provider is unavailable")
	}
	return providerStamp{path, info}, nil
}
func (s providerStamp) verify(path string) error {
	actual, err := stampProvider(path)
	if err != nil || s.path != path || !os.SameFile(s.info, actual.info) || s.info.Size() != actual.info.Size() || !s.info.ModTime().Equal(actual.info.ModTime()) {
		return fmt.Errorf("trusted analyzer provider changed during comparison")
	}
	return nil
}

type scanReuse struct {
	python         map[astReuseKey]pythonResult
	js             map[astReuseKey]jsResult
	pythonProvider providerStamp
	jsProvider     providerStamp
	nodeProvider   providerStamp
	estimatedBytes int
}

// Keep a bounded working set for large projects; any result beyond the
// per-comparison cache budget is simply parsed again in the current tree.
const maxASTReuseEntries = 4096
const maxASTReuseBytes = 16 << 20

func newScanReuse(ctx context.Context) context.Context {
	if ctx.Value(fullArchitectureScanKey{}) != nil {
		return context.WithValue(ctx, scanReuseKey{}, (*scanReuse)(nil))
	}
	return context.WithValue(ctx, scanReuseKey{}, &scanReuse{python: map[astReuseKey]pythonResult{}, js: map[astReuseKey]jsResult{}})
}
func scanReuseFrom(ctx context.Context) *scanReuse {
	v, _ := ctx.Value(scanReuseKey{}).(*scanReuse)
	return v
}
func reuseKey(path string, data []byte, contract, dynamic bool) astReuseKey {
	return astReuseKey{path, sha256.Sum256(data), contract, dynamic}
}
func (s *scanReuse) reserve(weight int) bool {
	if len(s.python)+len(s.js) >= maxASTReuseEntries || weight > maxASTReuseBytes-s.estimatedBytes {
		return false
	}
	s.estimatedBytes += weight
	return true
}
func (s *scanReuse) rememberPython(key astReuseKey, value pythonResult) {
	weight := 256 + len(key.Path)
	for _, list := range [][]pythonImport{value.Imports, value.DynamicImports} {
		for _, x := range list {
			weight += 64 + len(x.Module) + len(x.Name)
		}
	}
	for _, x := range value.AttributeImports {
		weight += 48
		for _, name := range x.Candidates {
			weight += 16 + len(name)
		}
	}
	for _, list := range [][]pythonSQL{value.SQL, value.Writes, value.ORMWrites} {
		for _, x := range list {
			weight += 48 + len(x.Fingerprint)
		}
	}
	for _, x := range value.UnverifiableImports {
		weight += 48 + len(x.Fingerprint)
	}
	if s.reserve(weight) {
		s.python[key] = value
	}
}
func (s *scanReuse) rememberJS(key astReuseKey, value jsResult) {
	weight := 256 + len(key.Path)
	for _, x := range value.Imports {
		weight += 48 + len(x.Spec)
	}
	for _, x := range value.Effects {
		weight += 96 + len(x.API) + len(x.Code) + len(x.Fingerprint)
	}
	for _, x := range value.HTTP {
		weight += 64 + len(x.API) + len(x.Fingerprint)
	}
	for _, x := range value.UnverifiableImports {
		weight += 48 + len(x.Fingerprint)
	}
	if s.reserve(weight) {
		s.js[key] = value
	}
}
