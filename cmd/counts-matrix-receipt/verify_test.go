package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeTestFile(t *testing.T, path string, content []byte) string {
	t.Helper()
	if err := os.WriteFile(path, content, 0600); err != nil {
		t.Fatal(err)
	}
	return path
}

func assertVerify(t *testing.T, args []string, code int, diagnostic string) {
	t.Helper()
	var out, errOut bytes.Buffer
	if got := run(append([]string{"verify"}, args...), &out, &errOut); got != code {
		t.Fatalf("exit %d, want %d: stdout=%q stderr=%q", got, code, out.String(), errOut.String())
	}
	wantOutput := ""
	switch code {
	case 0:
		wantOutput = "Verified receipt.\n"
	case 1:
		wantOutput = "Receipt differs.\n"
	}
	if out.String() != wantOutput || (diagnostic == "" && errOut.Len() != 0) ||
		(diagnostic != "" && !strings.Contains(errOut.String(), diagnostic)) {
		t.Fatalf("unexpected streams: stdout=%q stderr=%q", out.String(), errOut.String())
	}
}

func TestVerifySavedReceipt(t *testing.T) {
	examples := filepath.Join("..", "..", "examples")
	handoff := filepath.Join(examples, "handoff")
	baseline := filepath.Join(handoff, "baseline.json")
	clean := filepath.Join(examples, "receipts", "equivalent.json")
	drift := filepath.Join(examples, "receipts", "drift.json")
	stored, err := os.ReadFile(drift)
	if err != nil {
		t.Fatal(err)
	}
	var compact bytes.Buffer
	if err := json.Compact(&compact, stored); err != nil {
		t.Fatal(err)
	}
	verifyArgs := func(path, candidate string) []string {
		return []string{"--report", path, "--baseline", baseline, "--candidate", filepath.Join(handoff, candidate)}
	}
	t.Run("saved equal", func(t *testing.T) {
		assertVerify(t, verifyArgs(clean, "equivalent.json"), 0, "")
	})
	t.Run("saved drift", func(t *testing.T) {
		assertVerify(t, verifyArgs(drift, "drift.json"), 0, "")
	})
	t.Run("changed input", func(t *testing.T) {
		assertVerify(t, verifyArgs(drift, "equivalent.json"), 1, "")
	})
	t.Run("missing input", func(t *testing.T) {
		assertVerify(t, verifyArgs(drift, "absent.json"), 2, "candidate:")
	})
	t.Run("missing or non-regular report", func(t *testing.T) {
		dir := t.TempDir()
		assertVerify(t, verifyArgs(filepath.Join(dir, "absent.json"), "drift.json"), 2, "saved receipt:")
		assertVerify(t, verifyArgs(dir, "drift.json"), 2, "must be a regular file")
	})

	const leadingFields = `{"schemaVersion":1,"state":"different",`
	for _, tc := range []struct {
		name, content string
		code          int
		diagnostic    string
	}{
		{"formatting whitespace", " \t\r\n" + compact.String() + "\n\t", 0, ""},
		{"changed field", strings.Replace(compact.String(), `"changedCount":4`, `"changedCount":5`, 1), 1, ""},
		{"extra field", `{"unexpected":0,` + compact.String()[1:], 1, ""},
		{"duplicate field", `{"schemaVersion":1,` + compact.String()[1:], 1, ""},
		{"reordered fields", strings.Replace(compact.String(), leadingFields, `{"state":"different","schemaVersion":1,`, 1), 1, ""},
		{"equivalent escape", strings.Replace(compact.String(), `"featureId":"001"`, `"featureId":"\u003001"`, 1), 1, ""},
		{"valid non-object", `null`, 1, ""},
		{"malformed", `{"schemaVersion":`, 2, "invalid JSON"},
		{"trailing object", compact.String() + ` {}`, 2, "invalid JSON"},
		{"invalid UTF-8", `"` + string([]byte{0xff}) + `"`, 2, "invalid UTF-8"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := writeTestFile(t, filepath.Join(t.TempDir(), "receipt.json"), []byte(tc.content))
			assertVerify(t, verifyArgs(path, "drift.json"), tc.code, tc.diagnostic)
		})
	}
	t.Run("receipt size", func(t *testing.T) {
		const limit = 256 << 10
		atLimit := compact.String() + strings.Repeat(" ", limit-compact.Len())
		path := filepath.Join(t.TempDir(), "receipt.json")
		assertVerify(t, verifyArgs(writeTestFile(t, path, []byte(atLimit)), "drift.json"), 0, "")
		assertVerify(t, verifyArgs(writeTestFile(t, path, []byte(atLimit+" ")), "drift.json"), 2, "exceeds 262144-byte limit")
	})
}

func TestVerifyWideCountsInBothEngines(t *testing.T) {
	dir := t.TempDir()
	writeTestFile(t, filepath.Join(dir, "features.tsv"), []byte("001\n"))
	writeTestFile(t, filepath.Join(dir, "observations.tsv"), []byte("obs-é\n"))
	const prefix = "%%MatrixMarket matrix coordinate real general\n1 1 1\n1 1 "
	baseline := writeTestFile(t, filepath.Join(dir, "baseline.json"), []byte(`{"matrix":"baseline.mtx","features":"features.tsv","observations":"observations.tsv","orientation":"feature-by-observation"}`))
	candidate := writeTestFile(t, filepath.Join(dir, "candidate.json"), []byte(`{"matrix":"candidate.mtx","features":"features.tsv","observations":"observations.tsv","orientation":"feature-by-observation"}`))
	writeTestFile(t, filepath.Join(dir, "baseline.mtx"), []byte(prefix+"1e128\n"))
	candidateMatrix := writeTestFile(t, filepath.Join(dir, "candidate.mtx"), []byte(prefix+"2e128\n"))

	var generated, diagnostics bytes.Buffer
	inputs := []string{"--baseline", baseline, "--candidate", candidate}
	if code := run(append([]string{"compare", "--format", "json"}, inputs...), &generated, &diagnostics); code != 1 {
		t.Fatalf("generating drift receipt returned %d: %s", code, diagnostics.String())
	}
	savedPath := writeTestFile(t, filepath.Join(dir, "saved.json"), generated.Bytes())
	scratch := t.TempDir()
	args := append([]string{"--report", savedPath}, inputs...)
	assertVerify(t, args, 0, "")
	assertVerify(t, append(args, "--scratch-dir", scratch), 0, "")
	entries, err := os.ReadDir(scratch)
	if err != nil || len(entries) != 0 {
		t.Fatalf("scratch cleanup: %v %v", entries, err)
	}
	t.Run("same counts with different source bytes", func(t *testing.T) {
		writeTestFile(t, candidateMatrix, []byte(prefix+"2e128\n% added comment\n"))
		assertVerify(t, args, 1, "")
		assertVerify(t, append(args, "--scratch-dir", scratch), 1, "")
		writeTestFile(t, candidateMatrix, []byte(prefix+"2e128\n"))
	})

	original := []byte(`"2` + strings.Repeat("0", 128) + `"`)
	if !bytes.Contains(generated.Bytes(), original) {
		t.Fatal("generated receipt lost the wide exact count")
	}
	altered := []byte(`"2` + strings.Repeat("0", 127) + `1"`)
	writeTestFile(t, savedPath, bytes.Replace(generated.Bytes(), original, altered, 1))
	assertVerify(t, args, 1, "")
	assertVerify(t, append(args, "--scratch-dir", scratch), 1, "")
	assertVerify(t, append(args, "--scratch-dir", filepath.Join(scratch, "missing")), 2, "scratch workspace")
}

func TestVerifyOptions(t *testing.T) {
	inputs := []string{"--baseline", "baseline.json", "--candidate", "candidate.json"}
	assertVerify(t, inputs, 2, "provide --report")
	assertVerify(t, append(inputs, "--format", "json"), 2, "flag provided but not defined: -format")
	assertVerify(t, append(inputs, "--report", "saved.json", "extra"), 2, "no positional arguments")
}
