package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCountsOnlyOmitsInputDetailsInBothEngines(t *testing.T) {
	dir := t.TempDir()
	write := func(name, contents string) string {
		return writeTestFile(t, filepath.Join(dir, name), []byte(contents))
	}
	baseline := write("synth-baseline.json", `{"matrix":"synth-baseline.mtx","features":"synth-baseline-f.tsv","observations":"synth-baseline-o.tsv","orientation":"feature-by-observation"}`)
	candidate := write("synth-candidate.json", `{"matrix":"synth-candidate.mtx","features":"synth-candidate-f.tsv","observations":"synth-candidate-o.tsv","orientation":"observation-by-feature"}`)
	write("synth-baseline-f.tsv", "feature-a\nfeature-synthetic-removed\nfeature-b\n")
	write("synth-candidate-f.tsv", "feature-b\nfeature-synthetic-added\nfeature-a\n")
	write("synth-baseline-o.tsv", "obs-a\nobs-synthetic-removed\nobs-b\n")
	write("synth-candidate-o.tsv", "obs-b\nobs-synthetic-added\nobs-a\n")
	write("synth-baseline.mtx", "%%MatrixMarket matrix coordinate integer general\n3 3 6\n1 1 121212\n1 1 2\n2 2 424242\n3 3 27\n1 2 0\n3 1 99\n")
	write("synth-candidate.mtx", "%%MatrixMarket matrix coordinate integer general\n3 3 5\n3 3 343434\n2 2 565656\n1 1 27\n3 1 99\n2 1 0\n")
	args := []string{"compare", "--baseline", baseline, "--candidate", candidate}
	var detailed, diagnostics bytes.Buffer
	if code := run(append(args, "--format", "json"), &detailed, &diagnostics); code != 1 {
		t.Fatalf("expected a detailed drift receipt, exit %d: %s", code, diagnostics.String())
	}
	for _, marker := range []string{"feature-synthetic-removed", "obs-synthetic-added", "121214", "343434"} {
		if !strings.Contains(detailed.String(), marker) {
			t.Fatalf("fixture does not exercise %q", marker)
		}
	}

	const want = `{
		"format":"counts-matrix-receipt-summary-v1","state":"different",
		"baseline":{"orientation":"feature-by-observation","rows":3,"columns":3,"field":"integer",
			"tripletCount":6,"duplicateTriplets":1,"explicitZeros":1,"nonzeroCount":4},
		"candidate":{"orientation":"observation-by-feature","rows":3,"columns":3,"field":"integer",
			"tripletCount":5,"duplicateTriplets":0,"explicitZeros":1,"nonzeroCount":4},
		"axes":{"features":{"addedCount":1,"removedCount":1,"orderChanged":true},
			"observations":{"addedCount":1,"removedCount":1,"orderChanged":true}},
		"changedCount":3
	}`
	var expected bytes.Buffer
	if err := json.Compact(&expected, []byte(want)); err != nil {
		t.Fatal(err)
	}

	scratch := t.TempDir()
	for _, engine := range []struct {
		name string
		args []string
	}{
		{"memory", append(args, "--counts-only")},
		{"scratch", append(args, "--counts-only", "--scratch-dir", scratch)},
	} {
		t.Run(engine.name, func(t *testing.T) {
			var summary, stderr, canonical bytes.Buffer
			if code := run(engine.args, &summary, &stderr); code != 1 || stderr.Len() != 0 {
				t.Fatalf("exit %d, stderr %q", code, stderr.String())
			}
			if err := json.Compact(&canonical, summary.Bytes()); err != nil {
				t.Fatal(err)
			}
			// Compare the full object so future receipt fields cannot leak into the summary.
			if !bytes.Equal(expected.Bytes(), canonical.Bytes()) {
				t.Fatalf("unexpected aggregate fields: %s", summary.String())
			}
		})
	}
	files, err := os.ReadDir(scratch)
	if err != nil || len(files) != 0 {
		t.Fatalf("scratch cleanup: %v %v", files, err)
	}
}

func TestCountsOnlyCLI(t *testing.T) {
	examples := filepath.Join("..", "..", "examples", "handoff")
	baseline := filepath.Join(examples, "baseline.json")
	candidate := filepath.Join(examples, "equivalent.json")
	args := []string{"compare", "--baseline", baseline, "--candidate", candidate, "--counts-only"}
	t.Run("explicit JSON and unverifiable summary", func(t *testing.T) {
		var out, stderr bytes.Buffer
		if code := run(append(args, "--format", "json"), &out, &stderr); code != 0 || stderr.Len() != 0 ||
			!strings.Contains(out.String(), `"state": "equal"`) {
			t.Fatalf("exit %d stdout=%q stderr=%q", code, out.String(), stderr.String())
		}
		dir := t.TempDir()
		saved := writeTestFile(t, filepath.Join(dir, "handoff.summary.json"), out.Bytes())
		assertVerify(t, []string{"--report", saved, "--baseline", baseline, "--candidate", candidate},
			2, "counts-only summary; verify requires a detailed receipt")
		assertVerify(t, []string{"--report", saved, "--baseline", filepath.Join(dir, "absent.json"), "--candidate", candidate},
			2, "counts-only summary; verify requires a detailed receipt")
	})
	for _, item := range []struct {
		name, diagnostic string
		extra            []string
	}{
		{"text conflict", "--counts-only requires JSON", []string{"--format", "text"}},
		{"empty explicit format", "--format must be", []string{"--format", ""}},
		{"invalid input", "candidate:", []string{"--candidate", filepath.Join(examples, "absent.json")}},
	} {
		t.Run(item.name, func(t *testing.T) {
			var out, stderr bytes.Buffer
			if code := run(append(args, item.extra...), &out, &stderr); code != 2 || out.Len() != 0 ||
				!strings.Contains(stderr.String(), item.diagnostic) {
				t.Fatalf("exit %d stdout=%q stderr=%q", code, out.String(), stderr.String())
			}
		})
	}
}

func TestDetailedReceiptsStillMatchSavedBytes(t *testing.T) {
	examples := filepath.Join("..", "..", "examples")
	handoff := filepath.Join(examples, "handoff")
	for _, item := range []struct {
		caseName string
		exitCode int
	}{{"equivalent", 0}, {"drift", 1}} {
		t.Run(item.caseName, func(t *testing.T) {
			name := item.caseName + ".json"
			expected, err := os.ReadFile(filepath.Join(examples, "receipts", name))
			if err != nil {
				t.Fatal(err)
			}
			var out, stderr bytes.Buffer
			args := []string{"compare", "--baseline", filepath.Join(handoff, "baseline.json"),
				"--candidate", filepath.Join(handoff, name), "--format", "json"}
			if code := run(args, &out, &stderr); code != item.exitCode || stderr.Len() != 0 ||
				!bytes.Equal(expected, out.Bytes()) {
				t.Fatalf("exit %d, stderr %q, saved report equal %t", code, stderr.String(), bytes.Equal(expected, out.Bytes()))
			}
		})
	}
}
