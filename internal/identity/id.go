package identity

import (
	"crypto/rand"
	"encoding/base32"
	"fmt"
	"regexp"
	"strings"
	"time"
)

var safeCheckID = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,63}$`)

var rawBase32 = base32.StdEncoding.WithPadding(base32.NoPadding)

func NewRunID(now time.Time) (string, error) {
	suffix, err := randomSuffix(8)
	if err != nil {
		return "", fmt.Errorf("generate run id entropy: %w", err)
	}
	stamp := now.UTC().Format("20060102T150405.000Z")
	return "DD-RUN-" + stamp + "-" + suffix, nil
}

func NewCheckExecutionID(runID, checkID string) (string, error) {
	if strings.TrimSpace(runID) == "" {
		return "", fmt.Errorf("run id is required")
	}
	if !safeCheckID.MatchString(checkID) {
		return "", fmt.Errorf("invalid check id %q", checkID)
	}
	suffix, err := randomSuffix(5)
	if err != nil {
		return "", fmt.Errorf("generate check id entropy: %w", err)
	}
	return "DD-CHECK-" + checkID + "-" + suffix, nil
}

func ValidCheckID(value string) bool { return safeCheckID.MatchString(value) }

func randomSuffix(size int) (string, error) {
	buf := make([]byte, size)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return strings.ToUpper(rawBase32.EncodeToString(buf)), nil
}
