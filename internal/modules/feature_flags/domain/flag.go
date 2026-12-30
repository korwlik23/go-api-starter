// Package domain holds the feature flag rules: valid values, versioned updates
// and how a flag is decided for one subject. It has no storage or HTTP knowledge.
package domain

import (
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	maxKeyLength         = 64
	maxDescriptionLength = 200
)

var (
	ErrInvalidFlag     = errors.New("feature_flags: invalid flag")
	ErrVersionConflict = errors.New("feature_flags: version conflict")
)

var keyPattern = regexp.MustCompile(`^[a-z][a-z0-9]*(?:[._-][a-z0-9]+)*$`)

type Flag struct {
	Key         string
	Description string
	Enabled     bool
	// RolloutPercentage is the share of subjects (0-100) an enabled flag is on for.
	RolloutPercentage int
	// Public flags are readable without signing in.
	Public    bool
	Version   int64
	UpdatedAt time.Time
}

// Values are the fields an administrator may change.
type Values struct {
	Description       string
	Enabled           bool
	RolloutPercentage int
	Public            bool
}

func NewFlag(key string, values Values, now time.Time) (Flag, error) {
	if len(key) > maxKeyLength || !keyPattern.MatchString(key) {
		return Flag{}, ErrInvalidFlag
	}
	return Flag{Key: key}.with(values, 1, now)
}

// Update replaces every editable field. The caller must name the version it
// read, so two administrators cannot silently overwrite each other.
func (flag Flag) Update(values Values, expectedVersion int64, now time.Time) (Flag, error) {
	if flag.Version != expectedVersion {
		return Flag{}, ErrVersionConflict
	}
	return flag.with(values, flag.Version+1, now)
}

func (flag Flag) with(values Values, version int64, now time.Time) (Flag, error) {
	description := strings.TrimSpace(values.Description)
	if !utf8.ValidString(description) || utf8.RuneCountInString(description) > maxDescriptionLength ||
		values.RolloutPercentage < 0 || values.RolloutPercentage > 100 {
		return Flag{}, ErrInvalidFlag
	}
	flag.Description = description
	flag.Enabled = values.Enabled
	flag.RolloutPercentage = values.RolloutPercentage
	flag.Public = values.Public
	flag.Version = version
	flag.UpdatedAt = now
	return flag, nil
}

// EnabledFor decides the flag for one subject. The answer is stable for a
// subject, and raising the percentage only ever adds subjects. A partial
// rollout is off when the subject is unknown.
func (flag Flag) EnabledFor(subject string) bool {
	switch {
	case !flag.Enabled || flag.RolloutPercentage <= 0:
		return false
	case flag.RolloutPercentage >= 100:
		return true
	case subject == "":
		return false
	default:
		return Bucket(flag.Key, subject) < flag.RolloutPercentage
	}
}

// Bucket places a subject in 0-99 for one flag: the first four bytes of
// SHA-256("<key>:<subject>") as a big-endian integer, modulo 100. Clients that
// evaluate public flags themselves must use the same formula.
func Bucket(key, subject string) int {
	digest := sha256.Sum256([]byte(key + ":" + subject))
	return int(binary.BigEndian.Uint32(digest[:4]) % 100)
}
