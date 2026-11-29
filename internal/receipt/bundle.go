package receipt

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"hash"
	"io"
	"math/big"
	"path/filepath"
	"slices"
	"strings"
	"unicode/utf8"
)

const (
	featureByObservation = "feature-by-observation"
	observationByFeature = "observation-by-feature"
	maxManifestBytes     = 64 << 10
)

type Sources struct {
	Matrix       Source `json:"matrix"`
	Features     Source `json:"features"`
	Observations Source `json:"observations"`
}

type Summary struct {
	Orientation       string  `json:"orientation"`
	Rows              int     `json:"rows"`
	Columns           int     `json:"columns"`
	Field             string  `json:"field"`
	TripletCount      int     `json:"tripletCount"`
	DuplicateTriplets int     `json:"duplicateTriplets"`
	ExplicitZeros     int     `json:"explicitZeros"`
	NonzeroCount      int     `json:"nonzeroCount"`
	SemanticSHA256    string  `json:"semanticSha256"`
	Sources           Sources `json:"sources"`
}

type cell struct{ feature, observation string }

type entry struct {
	cell
	count *big.Int
}

type bundle struct {
	summary                Summary
	features, observations []string
	entries                []entry
}

func compareCells(a, b cell) int {
	if cmp := strings.Compare(a.feature, b.feature); cmp != 0 {
		return cmp
	}
	return strings.Compare(a.observation, b.observation)
}

func readBundle(path string) (bundle, error) {
	b, matrixPath, err := readBundleAxes(path)
	if err != nil {
		return bundle{}, err
	}
	m, source, err := readMatrix(matrixPath, b.summary.Rows, b.summary.Columns)
	if err != nil {
		return bundle{}, fmt.Errorf("matrix %q: %w", matrixPath, err)
	}
	b.entries = make([]entry, 0, len(m.counts))
	for point, count := range m.counts {
		if count.Sign() == 0 {
			continue
		}
		b.entries = append(b.entries, entry{cell: b.label(point), count: count})
	}
	slices.SortFunc(b.entries, func(a, b entry) int { return compareCells(a.cell, b.cell) })
	b.finishSummary(m, source, len(b.entries))
	b.summary.SemanticSHA256 = semanticDigest(b.features, b.observations, b.entries)
	return b, nil
}

func readBundleAxes(path string) (bundle, string, error) {
	manifest, err := readManifest(path)
	if err != nil {
		return bundle{}, "", err
	}
	features, featureSource, err := readAxis(manifest["features"], true)
	if err != nil {
		return bundle{}, "", fmt.Errorf("features %q: %w", manifest["features"], err)
	}
	observations, observationSource, err := readAxis(manifest["observations"], false)
	if err != nil {
		return bundle{}, "", fmt.Errorf("observations %q: %w", manifest["observations"], err)
	}
	rows, columns := len(features), len(observations)
	if manifest["orientation"] == observationByFeature {
		rows, columns = columns, rows
	}
	return bundle{
		features: features, observations: observations,
		summary: Summary{
			Orientation: manifest["orientation"], Rows: rows, Columns: columns,
			Sources: Sources{Features: featureSource, Observations: observationSource},
		},
	}, manifest["matrix"], nil
}

func (b bundle) featureObservation(point coordinate) (int, int) {
	if b.summary.Orientation == observationByFeature {
		return point.column, point.row
	}
	return point.row, point.column
}

func (b bundle) label(point coordinate) cell {
	feature, observation := b.featureObservation(point)
	return cell{b.features[feature], b.observations[observation]}
}

func (b *bundle) finishSummary(m matrix, source Source, nonzero int) {
	b.summary.Field = m.field
	b.summary.TripletCount, b.summary.DuplicateTriplets, b.summary.ExplicitZeros = m.triplets, m.duplicates, m.zeros
	b.summary.NonzeroCount = nonzero
	b.summary.Sources.Matrix = source
}

func readManifest(path string) (map[string]string, error) {
	file, err := openRegular(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	contents, err := io.ReadAll(io.LimitReader(file, maxManifestBytes+1))
	if err != nil {
		return nil, err
	}
	if len(contents) > maxManifestBytes || !utf8.Valid(contents) {
		return nil, errors.New("manifest must be UTF-8 JSON of at most 64 KiB")
	}
	decoder := json.NewDecoder(bytes.NewReader(contents))
	start, err := decoder.Token()
	if err != nil || start != json.Delim('{') {
		return nil, errors.New("manifest must be a JSON object")
	}
	manifest := make(map[string]string, 4)
	for decoder.More() {
		token, err := decoder.Token()
		key, isKey := token.(string)
		if err != nil || !isKey {
			return nil, errors.New("invalid manifest property")
		}
		switch key {
		case "matrix", "features", "observations", "orientation":
		default:
			return nil, fmt.Errorf("unknown manifest property %q", key)
		}
		if _, found := manifest[key]; found {
			return nil, fmt.Errorf("duplicate manifest property %q", key)
		}
		var value string
		if err := decoder.Decode(&value); err != nil || value == "" {
			return nil, fmt.Errorf("manifest property %q must be a nonempty string", key)
		}
		manifest[key] = value
	}
	if _, err := decoder.Token(); err != nil {
		return nil, fmt.Errorf("invalid manifest object: %w", err)
	}
	if _, err := decoder.Token(); err != io.EOF {
		return nil, errors.New("expected one JSON manifest object")
	}
	for _, key := range []string{"matrix", "features", "observations"} {
		source, ok := manifest[key]
		if !ok {
			return nil, fmt.Errorf("missing manifest property %q", key)
		}
		if !filepath.IsAbs(source) {
			source = filepath.Join(filepath.Dir(path), source)
		}
		manifest[key] = source
	}
	if orientation := manifest["orientation"]; orientation != featureByObservation && orientation != observationByFeature {
		return nil, fmt.Errorf("orientation must be %q or %q", featureByObservation, observationByFeature)
	}
	return manifest, nil
}

func semanticDigest(features, observations []string, entries []entry) string {
	digest := startSemanticDigest(features, observations, len(entries))
	for _, value := range entries {
		hashEntry(digest, value)
	}
	return hex.EncodeToString(digest.Sum(nil))
}

func startSemanticDigest(features, observations []string, entries int) hash.Hash {
	digest := sha256.New()
	hashString(digest, "counts-matrix-receipt-semantic-v1")
	for _, ids := range [][]string{features, observations} {
		sorted := slices.Clone(ids)
		slices.Sort(sorted)
		hashLength(digest, len(sorted))
		for _, id := range sorted {
			hashString(digest, id)
		}
	}
	hashLength(digest, entries)
	return digest
}

func hashEntry(digest hash.Hash, value entry) {
	hashString(digest, value.feature)
	hashString(digest, value.observation)
	hashString(digest, value.count.String())
}

func hashLength(digest hash.Hash, length int) {
	var value [8]byte
	binary.BigEndian.PutUint64(value[:], uint64(length))
	digest.Write(value[:])
}

func hashString(digest hash.Hash, value string) {
	hashLength(digest, len(value))
	io.WriteString(digest, value)
}
