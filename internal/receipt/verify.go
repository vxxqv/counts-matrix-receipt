package receipt

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"unicode/utf8"
)

// A v1 report has at most 120 sampled IDs (256 bytes each before JSON escaping)
// and 40 exact count strings, leaving room for the fixed fields and formatting.
const maxReceiptBytes = 256 << 10

// Verify reports whether recomputing a comparison reproduces the saved receipt,
// allowing insignificant JSON whitespace only.
func Verify(savedPath, baselineManifest, candidateManifest, scratchDir string) (bool, error) {
	saved, err := readSavedReceipt(savedPath)
	if err != nil {
		return false, fmt.Errorf("saved receipt: %w", err)
	}
	var header struct {
		Format string `json:"format"`
	}
	if err := json.Unmarshal(saved, &header); err == nil && header.Format == sharingSummaryFormat {
		return false, errors.New("saved receipt is a counts-only summary; verify requires a detailed receipt from compare --format json")
	}
	var report Report
	if scratchDir == "" {
		report, err = Compare(baselineManifest, candidateManifest)
	} else {
		report, err = CompareDisk(baselineManifest, candidateManifest, scratchDir)
	}
	if err != nil {
		return false, err
	}
	computed, err := json.Marshal(report)
	if err != nil {
		return false, fmt.Errorf("encode recomputed receipt: %w", err)
	}
	return bytes.Equal(saved, computed), nil
}

func readSavedReceipt(path string) ([]byte, error) {
	file, err := openRegular(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	raw, err := io.ReadAll(io.LimitReader(file, maxReceiptBytes+1))
	if err != nil {
		return nil, err
	}
	if len(raw) > maxReceiptBytes {
		return nil, fmt.Errorf("exceeds %d-byte limit", maxReceiptBytes)
	}
	if !utf8.Valid(raw) {
		return nil, errors.New("invalid UTF-8")
	}
	// Compact validates JSON without discarding duplicate properties, changing
	// key order, interpreting numbers, or rewriting string escapes.
	var compact bytes.Buffer
	if err := json.Compact(&compact, raw); err != nil {
		return nil, fmt.Errorf("invalid JSON: %w", err)
	}
	return compact.Bytes(), nil
}
