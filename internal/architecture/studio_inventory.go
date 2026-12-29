package architecture

import (
	"context"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/DANIELKIKUNDA/DevDoctor/internal/config"
)

// CountStudioSource shares the scanner's extension rules. Discovery is not
// evidence of an executed check. Paths already passed Studio's metadata filter.
func (i *SourceInventory) CountStudioSource(rel string) bool {
	if i.Languages == nil {
		*i = newInventory()
	}
	ext := strings.ToLower(filepath.Ext(rel))
	supported := supportedSourceExtension(ext)
	i.discover(rel, supported)
	if !supported {
		i.record(rel, "unsupported")
		return false
	}
	if ext == ".go" && strings.HasSuffix(rel, "_test.go") {
		i.record(rel, "excluded")
		return false
	}
	return true
}

// Trial uses the static source scanner only. Never run go list or repository scripts.
func Trial(ctx context.Context, root string, policy config.ArchitecturePolicy) (Report, error) {
	return Check(context.WithValue(ctx, proposalCoverageScanKey{}, true), root, policy)
}

// Presence probe only. Do not start Node while opening Studio.
func StudioTypeScriptReady(root string) bool {
	_, err := trustedTypeScriptProvider(root)
	if err != nil {
		return false
	}
	_, err = exec.LookPath("node")
	return err == nil
}
