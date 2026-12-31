// Package domain holds the file format and the states of a transfer.
package domain

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"time"
)

const (
	bundleFormat  = "go-starter-bundle"
	bundleVersion = 1
	// MaxBundleBytes keeps one file within the packet size of default databases.
	MaxBundleBytes = 8 << 20
	// MaxEntries keeps a review short enough for one request.
	MaxEntries = 5000
)

var (
	ErrInvalidBundle  = errors.New("import_export: not a bundle of this product")
	ErrBundleVersion  = errors.New("import_export: bundle version is not supported")
	ErrBundleDamaged  = errors.New("import_export: bundle does not match its checksum")
	ErrBundleTooLarge = errors.New("import_export: bundle is too large")
)

// Sections holds the entries of a bundle by section name.
type Sections map[string][]json.RawMessage

func (sections Sections) count() (count int) {
	for _, entries := range sections {
		count += len(entries)
	}
	return count
}

type bundle struct {
	Format     string          `json:"format"`
	Version    int             `json:"version"`
	ExportedAt time.Time       `json:"exported_at"`
	Checksum   string          `json:"checksum"`
	Data       json.RawMessage `json:"data"`
}

// Seal writes a bundle. The checksum covers the data without whitespace, so a
// file that was only reformatted is still accepted.
func Seal(sections Sections, exportedAt time.Time) (content []byte, checksum string, err error) {
	if sections.count() > MaxEntries {
		return nil, "", ErrBundleTooLarge
	}
	data, err := json.Marshal(sections)
	if err != nil {
		return nil, "", err
	}
	checksum = checksumOf(data)
	content, err = json.Marshal(bundle{
		Format: bundleFormat, Version: bundleVersion, ExportedAt: exportedAt.UTC(), Checksum: checksum, Data: data,
	})
	if err != nil {
		return nil, "", err
	}
	if len(content) > MaxBundleBytes {
		return nil, "", ErrBundleTooLarge
	}
	return content, checksum, nil
}

// Open checks a bundle. The checksum finds damage; it does not prove who made
// the file, so every entry is still checked like any other input.
func Open(content []byte) (Sections, string, error) {
	if len(content) > MaxBundleBytes {
		return nil, "", ErrBundleTooLarge
	}
	var file bundle
	if err := json.Unmarshal(content, &file); err != nil || file.Format != bundleFormat {
		return nil, "", ErrInvalidBundle
	}
	if file.Version != bundleVersion {
		return nil, "", ErrBundleVersion
	}
	var compact bytes.Buffer
	if err := json.Compact(&compact, file.Data); err != nil {
		return nil, "", ErrInvalidBundle
	}
	if checksumOf(compact.Bytes()) != file.Checksum {
		return nil, "", ErrBundleDamaged
	}
	var sections Sections
	if err := json.Unmarshal(file.Data, &sections); err != nil {
		return nil, "", ErrInvalidBundle
	}
	if sections.count() > MaxEntries {
		return nil, "", ErrBundleTooLarge
	}
	return sections, file.Checksum, nil
}

func checksumOf(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}
