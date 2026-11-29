package receipt

import (
	"bufio"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"unicode"
	"unicode/utf8"
)

const (
	maxMatrixBytes = 256 << 20
	maxAxisBytes   = 64 << 20
	maxAxisIDs     = 250_000
	maxIDBytes     = 256
	maxLineBytes   = 16 << 10
	maxTriplets    = 1_000_000
)

// Source identifies the original on-disk bytes, including compression when used.
type Source struct {
	SHA256 string `json:"sha256"`
}

func readSource(path string, limit int64, decode func(io.Reader) error) (Source, error) {
	file, err := openRegular(path)
	if err != nil {
		return Source{}, err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return Source{}, err
	}
	if info.Size() > limit {
		return Source{}, fmt.Errorf("source exceeds the %d-byte limit", limit)
	}
	raw := &io.LimitedReader{R: file, N: limit + 1}
	hash := sha256.New()
	buffer := bufio.NewReader(io.TeeReader(raw, hash))
	var stream io.Reader = buffer
	magic, _ := buffer.Peek(2)
	if bytes.Equal(magic, []byte{0x1f, 0x8b}) || strings.HasSuffix(strings.ToLower(path), ".gz") {
		compressed, err := gzip.NewReader(buffer)
		if err != nil {
			return Source{}, fmt.Errorf("invalid gzip stream: %w", err)
		}
		defer compressed.Close()
		stream = compressed
	}
	decoded := &io.LimitedReader{R: stream, N: limit + 1}
	parseErr := decode(decoded)
	if decoded.N == 0 || raw.N == 0 {
		return Source{}, fmt.Errorf("input exceeds the %d-byte source or decoded limit", limit)
	}
	if parseErr != nil {
		return Source{}, parseErr
	}
	return Source{SHA256: hex.EncodeToString(hash.Sum(nil))}, nil
}

func openRegular(path string) (*os.File, error) {
	info, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, errors.New("input must be a regular file")
	}
	return os.Open(path)
}

func scannerFor(r io.Reader) *bufio.Scanner {
	s := bufio.NewScanner(r)
	s.Buffer(make([]byte, 4096), maxLineBytes)
	return s
}

func readAxis(path string, featureAxis bool) ([]string, Source, error) {
	ids := make([]string, 0)
	seen := make(map[string]int)
	source, err := readSource(path, maxAxisBytes, func(r io.Reader) error {
		scanner := scannerFor(r)
		for scanner.Scan() {
			lineNumber := len(ids) + 1
			if lineNumber > maxAxisIDs {
				return fmt.Errorf("axis exceeds %d IDs", maxAxisIDs)
			}
			line := scanner.Text()
			if lineNumber == 1 {
				line = strings.TrimPrefix(line, "\uFEFF")
			}
			if !utf8.ValidString(line) {
				return fmt.Errorf("line %d: invalid UTF-8", lineNumber)
			}
			id, _, hasColumns := strings.Cut(line, "\t")
			if hasColumns && !featureAxis {
				return fmt.Errorf("line %d: expected a single observation ID", lineNumber)
			}
			if len(id) > maxIDBytes || strings.TrimSpace(id) == "" || strings.ContainsFunc(id, unicode.IsControl) {
				return fmt.Errorf("line %d: empty, invalid or overlong axis ID", lineNumber)
			}
			if firstLine, found := seen[id]; found {
				return fmt.Errorf("line %d: duplicate axis ID %q, first seen on line %d", lineNumber, id, firstLine)
			}
			seen[id] = lineNumber
			ids = append(ids, id)
		}
		return scanner.Err()
	})
	return ids, source, err
}
