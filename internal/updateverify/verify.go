package updateverify

import (
	"bufio"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
)

type Result struct {
	File     string `json:"file"`
	Expected string `json:"expected"`
	Actual   string `json:"actual"`
	Verified bool   `json:"verified"`
}

func Verify(manifestPath, filePath string) (Result, error) {
	expected, err := expectedHash(manifestPath, filepath.Base(filePath))
	if err != nil {
		return Result{}, err
	}
	f, err := os.Open(filePath)
	if err != nil {
		return Result{}, err
	}
	defer f.Close()
	h := sha256.New()
	buf := make([]byte, 128*1024)
	for {
		n, e := f.Read(buf)
		if n > 0 {
			h.Write(buf[:n])
		}
		if errors.Is(e, io.EOF) {
			break
		}
		if e != nil {
			return Result{}, e
		}
	}
	actual := hex.EncodeToString(h.Sum(nil))
	return Result{File: filePath, Expected: expected, Actual: actual, Verified: strings.EqualFold(expected, actual)}, nil
}
func expectedHash(path, name string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	s := bufio.NewScanner(f)
	found := ""
	for s.Scan() {
		fields := strings.Fields(s.Text())
		if len(fields) < 2 {
			continue
		}
		hash := strings.ToLower(fields[0])
		file := strings.TrimPrefix(fields[len(fields)-1], "*")
		file = strings.TrimPrefix(file, "./")
		file = strings.ReplaceAll(file, "\\", "/")
		if filepath.Base(filepath.FromSlash(file)) != name || !validSHA(hash) {
			continue
		}
		if found != "" && !strings.EqualFold(found, hash) {
			return "", errors.New("conflicting SHA-256 entries for binary basename")
		}
		found = hash
	}
	if err := s.Err(); err != nil {
		return "", err
	}
	if found == "" {
		return "", errors.New("file not present in SHA-256 manifest")
	}
	return found, nil
}

func validSHA(v string) bool {
	if len(v) != 64 {
		return false
	}
	for _, r := range v {
		if !((r >= '0' && r <= '9') || (r >= 'a' && r <= 'f')) {
			return false
		}
	}
	return true
}
