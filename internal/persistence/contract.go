// Package persistence verifies a configured application persistence path against
// a newly-created local PostgreSQL cluster, not an existing project database.
package persistence

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

type Contract struct {
	Version        int      `json:"version"`
	Schema         string   `json:"schema"`
	Table          string   `json:"table"`
	KeyColumn      string   `json:"key_column"`
	ValueColumn    string   `json:"value_column"`
	Setup          []string `json:"setup"`
	Write          []string `json:"write"`
	Read           []string `json:"read"`
	TimeoutSeconds int      `json:"timeout_seconds"`
	ReadOnly       bool     `json:"read_only"`
}

var identifier = regexp.MustCompile(`^[a-zA-Z_][a-zA-Z0-9_]{0,62}$`)

func Load(root, relative string) (Contract, error) {
	var c Contract
	if relative == "" || filepath.IsAbs(relative) || filepath.VolumeName(relative) != "" || strings.HasPrefix(relative, "/") || strings.HasPrefix(relative, "\\") || strings.Contains(relative, ":") {
		return c, fmt.Errorf("contract must be project-relative")
	}
	root, err := filepath.Abs(root)
	if err != nil {
		return c, err
	}
	root, err = filepath.EvalSymlinks(root)
	if err != nil {
		return c, err
	}
	path, err := filepath.EvalSymlinks(filepath.Join(root, relative))
	if err != nil {
		return c, err
	}
	rel, err := filepath.Rel(root, path)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return c, fmt.Errorf("contract escapes project")
	}
	f, err := os.Open(path)
	if err != nil {
		return c, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() > 65536 {
		return c, fmt.Errorf("contract must be a regular JSON file of at most 64 KiB")
	}
	dec := json.NewDecoder(io.LimitReader(f, 65537))
	dec.DisallowUnknownFields()
	if err = dec.Decode(&c); err != nil {
		return c, fmt.Errorf("invalid persistence contract: %w", err)
	}
	var extra any
	if err = dec.Decode(&extra); err != io.EOF {
		return c, fmt.Errorf("unexpected trailing contract content")
	}
	return c, c.Validate()
}

func (c *Contract) Validate() error {
	if c.Version != 1 {
		return fmt.Errorf("persistence contract version must be 1")
	}
	for _, v := range []string{c.Schema, c.Table, c.KeyColumn, c.ValueColumn} {
		if !identifier.MatchString(v) {
			return fmt.Errorf("schema/table/columns must be simple SQL identifiers")
		}
	}
	if c.KeyColumn == c.ValueColumn {
		return fmt.Errorf("key and value columns must differ")
	}
	if c.TimeoutSeconds == 0 {
		c.TimeoutSeconds = 45
	}
	if c.TimeoutSeconds < 5 || c.TimeoutSeconds > 180 {
		return fmt.Errorf("timeout_seconds must be 5..180")
	}
	for _, argv := range [][]string{c.Setup, c.Write, c.Read} {
		if len(argv) == 0 || len(argv) > 64 || strings.TrimSpace(argv[0]) == "" {
			return fmt.Errorf("setup, write and read must be nonempty direct argv arrays")
		}
		for _, a := range argv {
			if strings.ContainsRune(a, 0) || len(a) > 4096 {
				return fmt.Errorf("invalid command argument")
			}
		}
	}
	return nil
}
