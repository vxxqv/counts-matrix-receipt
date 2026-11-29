package receipt

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const banner = "%%MatrixMarket matrix coordinate integer general\n"

func TestWriterHandoff(t *testing.T) {
	root := filepath.Join("..", "..", "examples", "handoff")
	baseline := filepath.Join(root, "baseline.json")
	for _, tc := range []struct {
		name, state string
		changed     int
		reordered   bool
	}{
		{"equivalent", "equal", 0, true},
		{"integral-real", "equal", 0, false},
		{"drift", "different", 4, true},
		{"swapped-labels", "different", 4, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			report, err := Compare(baseline, filepath.Join(root, tc.name+".json"))
			if err != nil {
				t.Fatal(err)
			}
			if report.State != tc.state || report.ChangedCount != tc.changed || len(report.Changes) != tc.changed {
				t.Fatalf("unexpected receipt: %+v", report)
			}
			if (report.Baseline.SemanticSHA256 == report.Candidate.SemanticSHA256) != (tc.state == "equal") {
				t.Fatal("semantic digest does not agree with the actual comparison")
			}
			if report.Axes.Features.OrderChanged != tc.reordered || report.Axes.Observations.OrderChanged != tc.reordered {
				t.Fatalf("unexpected relative axis order: %+v", report.Axes)
			}
			if report.Baseline.TripletCount != 8 || report.Baseline.NonzeroCount != 6 || report.Candidate.NonzeroCount != 6 ||
				report.Baseline.DuplicateTriplets != 1 || report.Baseline.ExplicitZeros != 1 {
				t.Fatalf("unexpected sparse representation summaries: %+v", report)
			}
			if tc.name == "equivalent" || tc.name == "drift" {
				checkSavedReceipt(t, tc.name, report)
			}
		})
	}
}

func checkSavedReceipt(t *testing.T, name string, report Report) {
	t.Helper()
	snapshot, err := os.ReadFile(filepath.Join("..", "..", "examples", "receipts", name+".json"))
	if err != nil {
		t.Fatal(err)
	}
	var stored Report
	if err := json.Unmarshal(snapshot, &stored); err != nil {
		t.Fatal(err)
	}
	actual, err := json.Marshal(report)
	if err != nil {
		t.Fatal(err)
	}
	expected, err := json.Marshal(stored)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(expected, actual) {
		t.Fatalf("saved %s receipt differs from actual receipt", name)
	}
}

func TestGzipAndExactDuplicateSum(t *testing.T) {
	root := t.TempDir()
	write(t, root, "features.tsv", "001\tSynthetic name\tType\n")
	write(t, root, "observations.tsv", "O-1\n")
	baselineMatrix := banner + "1 1 2\n1 1 9223372036854775807\n1 1 1\n"
	view := gzipBytes(t, baselineMatrix)
	write(t, root, "before.mtx.gz", string(view))
	write(t, root, "after.mtx", banner+"1 1 1\n1 1 9223372036854775808\n")
	baseline := manifest(t, root, "before", "before.mtx.gz", "features.tsv", "observations.tsv", featureByObservation)
	candidate := manifest(t, root, "after", "after.mtx", "features.tsv", "observations.tsv", featureByObservation)
	report, err := Compare(baseline, candidate)
	if err != nil || report.State != "equal" || report.Baseline.DuplicateTriplets != 1 {
		t.Fatalf("duplicate sum did not match: %+v %v", report, err)
	}
	if report.Baseline.Sources.Matrix.SHA256 != fmt.Sprintf("%x", sha256.Sum256(view)) {
		t.Fatalf("gzip source hash is incorrect: %s", report.Baseline.Sources.Matrix.SHA256)
	}
	write(t, root, "after.mtx", banner+"1 1 0\n")
	report, err = Compare(baseline, candidate)
	if err != nil || len(report.Changes) != 1 || report.Changes[0] != (Change{"001", "O-1", "9223372036854775808", "0"}) {
		t.Fatalf("exact changed count missing: %+v %v", report.Changes, err)
	}
	write(t, root, "before.mtx.gz", string(view[:len(view)-4]))
	if _, err := Compare(baseline, candidate); err == nil {
		t.Fatal("accepted truncated gzip")
	}
}

func TestAllZeroAxisDriftAndSquareOrientation(t *testing.T) {
	root := t.TempDir()
	write(t, root, "before-features.tsv", "F-1\nF-2\n")
	write(t, root, "after-features.tsv", "F-1\nF-new\n")
	write(t, root, "observations.tsv", "A\nZ\n")
	write(t, root, "before.mtx", banner+"2 2 1\n1 2 5\n")
	write(t, root, "after.mtx", banner+"2 2 1\n2 1 5\n")
	baseline := manifest(t, root, "before", "before.mtx", "before-features.tsv", "observations.tsv", featureByObservation)
	candidate := manifest(t, root, "after", "after.mtx", "after-features.tsv", "observations.tsv", observationByFeature)
	r, err := Compare(baseline, candidate)
	if err != nil || r.State != "different" || r.ChangedCount != 0 || r.Axes.Features.RemovedCount != 1 ||
		r.Axes.Features.AddedCount != 1 || r.Axes.Features.AddedSample[0] != "F-new" || r.Axes.Features.RemovedSample[0] != "F-2" {
		t.Fatalf("lost complete axis membership: %+v %v", r, err)
	}
	candidate = manifest(t, root, "after-original", "after.mtx", "before-features.tsv", "observations.tsv", observationByFeature)
	r, err = Compare(baseline, candidate)
	if err != nil || r.State != "equal" {
		t.Fatalf("did not use explicit orientation on square input: %+v %v", r, err)
	}
	candidate = manifest(t, root, "after-wrong", "after.mtx", "before-features.tsv", "observations.tsv", featureByObservation)
	r, err = Compare(baseline, candidate)
	if err != nil || r.State != "different" || r.ChangedCount != 2 {
		t.Fatalf("guessed orientation from shape: %+v %v", r, err)
	}
}

func TestInvalidInputs(t *testing.T) {
	root := t.TempDir()
	write(t, root, "ok.mtx", banner+"2 2 1\n1 2 5\n")
	write(t, root, "f.tsv", "F-1\nF-2\n")
	write(t, root, "o.tsv", "O-1\nO-2\n")
	good := manifest(t, root, "good", "ok.mtx", "f.tsv", "o.tsv", featureByObservation)
	for _, tc := range []struct{ name, file, data, detail string }{
		{"duplicate labels", "f.tsv", "F-1\nF-1\n", "duplicate axis ID"},
		{"axis length", "o.tsv", "O-1\n", "orientation and labels require"},
		{"empty label", "f.tsv", "F-1\n\tName\n", "empty, invalid or overlong"},
		{"invalid UTF-8", "o.tsv", "O-1\n\xff\n", "invalid UTF-8"},
		{"missing labels", "missing.tsv", "", "features"},
		{"short body", "ok.mtx", banner + "2 2 2\n1 1 1\n", "expected 2 triplets"},
		{"extra body", "ok.mtx", banner + "2 2 0\n1 1 1\n", "more than 0 declared"},
		{"out of range", "ok.mtx", banner + "2 2 1\n0 2 1\n", "coordinate outside"},
		{"negative", "ok.mtx", banner + "2 2 1\n1 2 -1\n", "nonnegative whole-number"},
		{"fractional", "ok.mtx", "%%MatrixMarket matrix coordinate real general\n2 2 1\n1 2 1e-1\n", "nonnegative whole-number"},
		{"fraction syntax", "ok.mtx", "%%MatrixMarket matrix coordinate real general\n2 2 1\n1 2 2/1\n", "nonnegative whole-number"},
		{"huge exponent", "ok.mtx", "%%MatrixMarket matrix coordinate real general\n2 2 1\n1 2 1e129\n", "exponent exceeds"},
		{"unsupported symmetry", "ok.mtx", "%%MatrixMarket matrix coordinate integer symmetric\n2 2 0\n", "expected general coordinate"},
		{"entry limit", "ok.mtx", banner + "2 2 1000001\n", "invalid triplet count"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			isolated := t.TempDir()
			for _, name := range []string{"ok.mtx", "f.tsv", "o.tsv"} {
				data, err := os.ReadFile(filepath.Join(root, name))
				if err != nil {
					t.Fatal(err)
				}
				write(t, isolated, name, string(data))
			}
			features := "f.tsv"
			if tc.file == "missing.tsv" {
				features = tc.file
			} else {
				write(t, isolated, tc.file, tc.data)
			}
			bad := manifest(t, isolated, "bad", "ok.mtx", features, "o.tsv", featureByObservation)
			if _, err := Compare(good, bad); err == nil || !strings.Contains(err.Error(), tc.detail) {
				t.Fatalf("expected diagnostic %q, got %v", tc.detail, err)
			}
		})
	}
}

func TestManifestRejectsAmbiguousInputs(t *testing.T) {
	root := t.TempDir()
	for _, tc := range []struct{ json, diagnostic string }{
		{`{"matrix":"one","matrix":"two"}`, "duplicate manifest property"},
		{`{"matrix":null}`, "must be a nonempty string"},
		{`{"matrix":"local","cells":"wrong field"}`, "unknown manifest property"},
		{`{"matrix":"local"} {}`, "expected one JSON manifest object"},
		{`{"matrix":"local","features":"f","observations":"o"}`, "orientation must be"},
	} {
		path := write(t, root, "bundle.json", tc.json)
		if _, err := readManifest(path); err == nil || !strings.Contains(err.Error(), tc.diagnostic) {
			t.Errorf("%s expected %q, got %v", tc.json, tc.diagnostic, err)
		}
	}
}

func TestComparisonEvidenceBound(t *testing.T) {
	root := t.TempDir()
	var ids, triplets strings.Builder
	for i := 1; i <= 21; i++ {
		fmt.Fprintf(&ids, "O-%02d\n", i)
		fmt.Fprintf(&triplets, "1 %d 1\n", i)
	}
	write(t, root, "f.tsv", "F\n")
	write(t, root, "o.tsv", ids.String())
	write(t, root, "baseline.mtx", banner+"1 21 0\n")
	write(t, root, "candidate.mtx", banner+"1 21 21\n"+triplets.String())
	baseline := manifest(t, root, "baseline", "baseline.mtx", "f.tsv", "o.tsv", featureByObservation)
	candidate := manifest(t, root, "candidate", "candidate.mtx", "f.tsv", "o.tsv", featureByObservation)
	r, err := Compare(baseline, candidate)
	if err != nil || r.State != "different" || r.ChangedCount != 21 || len(r.Changes) != 20 || !r.ChangesTruncated {
		t.Fatalf("wrong evidence limit: %+v %v", r, err)
	}
	if r.Changes[0].ObservationID != "O-01" || r.Changes[19].ObservationID != "O-20" {
		t.Fatalf("evidence must follow the declared order: %+v", r.Changes)
	}
}

func write(t *testing.T, dir, name, data string) string {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func manifest(t *testing.T, dir, name, matrix, features, observations, orientation string) string {
	t.Helper()
	data, err := json.Marshal(map[string]string{
		"matrix": matrix, "features": features, "observations": observations, "orientation": orientation,
	})
	if err != nil {
		t.Fatal(err)
	}
	return write(t, dir, name+".json", string(data))
}

func gzipBytes(t *testing.T, value string) []byte {
	t.Helper()
	var b bytes.Buffer
	w := gzip.NewWriter(&b)
	if _, err := w.Write([]byte(value)); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}
