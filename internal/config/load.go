package config

import (
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"strings"

	"github.com/DANIELKIKUNDA/DevDoctor/internal/apperr"
	"github.com/DANIELKIKUNDA/DevDoctor/internal/ports"
)

const (
	SchemaVersion  = 1
	configRelPath  = ".devdoctor/devdoctor.yaml"
	maxConfigBytes = 1 << 20
)

func Load(filesystem ports.FileSystem, projectRoot, requestedProfile string) (Resolved, error) {
	const op = "config.Load"
	root, err := filepath.Abs(projectRoot)
	if err != nil {
		return Resolved{}, apperr.Wrap(apperr.CodeConfigInvalid, op, "cannot resolve project root", err)
	}
	root = filepath.Clean(root)
	configPath := filepath.Join(root, filepath.FromSlash(configRelPath))

	info, err := filesystem.Stat(configPath)
	if err != nil {
		if isNotExist(err) {
			e := apperr.New(apperr.CodeConfigNotFound, op, "DevDoctor configuration not found")
			apperr.WithDetail(e, "path", configPath)
			return Resolved{}, e
		}
		return Resolved{}, apperr.Wrap(apperr.CodeConfigInvalid, op, "cannot inspect DevDoctor configuration", err)
	}
	if info.IsDir() {
		return Resolved{}, apperr.New(apperr.CodeConfigInvalid, op, "DevDoctor configuration path is a directory")
	}
	if info.Size() > maxConfigBytes {
		return Resolved{}, apperr.New(apperr.CodeConfigInvalid, op, "DevDoctor configuration exceeds the 1 MiB safety limit")
	}

	data, err := filesystem.ReadFile(configPath)
	if err != nil {
		return Resolved{}, apperr.Wrap(apperr.CodeConfigInvalid, op, "cannot read DevDoctor configuration", err)
	}
	if len(data) > maxConfigBytes {
		return Resolved{}, apperr.New(apperr.CodeConfigInvalid, op, "DevDoctor configuration exceeds the 1 MiB safety limit")
	}

	return Parse(data, root, requestedProfile)
}

// Parse validates the same schema and resolved paths as Load, without reading
// or writing a configuration file. Used for read-only proposal previews.
func Parse(data []byte, projectRoot, requestedProfile string) (Resolved, error) {
	const op = "config.Parse"
	root, err := filepath.Abs(projectRoot)
	if err != nil {
		return Resolved{}, apperr.Wrap(apperr.CodeConfigInvalid, op, "cannot resolve project root", err)
	}
	root = filepath.Clean(root)
	configPath := filepath.Join(root, filepath.FromSlash(configRelPath))
	if len(data) > maxConfigBytes {
		return Resolved{}, apperr.New(apperr.CodeConfigInvalid, op, "DevDoctor configuration exceeds the 1 MiB safety limit")
	}
	rootNode, err := parseYAML(data)
	if err != nil {
		e := apperr.Wrap(apperr.CodeConfigInvalid, op, "invalid DevDoctor YAML configuration", err)
		apperr.WithDetail(e, "reason", err.Error())
		return Resolved{}, e
	}
	cfg, err := decodeConfig(rootNode)
	if err != nil {
		e := apperr.Wrap(apperr.CodeConfigInvalid, op, "invalid DevDoctor configuration schema", err)
		apperr.WithDetail(e, "reason", err.Error())
		return Resolved{}, e
	}
	resolved, err := validateAndResolve(cfg, root, configPath, requestedProfile)
	if err != nil {
		return Resolved{}, err
	}
	return resolved, nil
}

func isNotExist(err error) bool {
	return errors.Is(err, fs.ErrNotExist)
}

func resolvePath(root, value string) string {
	if strings.TrimSpace(value) == "" {
		return ""
	}
	if filepath.IsAbs(value) {
		return filepath.Clean(value)
	}
	return filepath.Clean(filepath.Join(root, filepath.FromSlash(value)))
}

func ensureNoNUL(path, value string) error {
	if strings.ContainsRune(value, '\x00') {
		return fmt.Errorf("%s contains a NUL byte", path)
	}
	return nil
}
