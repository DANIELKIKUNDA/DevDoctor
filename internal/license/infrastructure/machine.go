package infrastructure

import (
	"crypto/sha256"
	"encoding/base32"
	"strings"
)

// MachineCode names this computer without revealing its system identifier.
func MachineCode() string { return codeOf(systemID()) }

func codeOf(id string) string {
	id = strings.ToLower(strings.TrimSpace(id))
	if id == "" {
		return ""
	}
	sum := sha256.Sum256([]byte("VolcanoTech DevDoctor machine\n" + id))
	code := base32.StdEncoding.EncodeToString(sum[:10])
	return code[:4] + "-" + code[4:8] + "-" + code[8:12] + "-" + code[12:]
}
