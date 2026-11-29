package main

import (
	"bytes"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"github.com/vxxqv/counts-matrix-receipt/internal/receipt"
)

func TestRun(t *testing.T) {
	handoff := filepath.Join("..", "..", "examples", "handoff")
	for _, tc := range []struct {
		name, candidate, format string
		code                    int
		want                    string
	}{
		{"equal JSON", "equivalent.json", "json", 0, "equal"},
		{"drift JSON", "drift.json", "json", 1, "different"},
		{"drift text", "drift.json", "text", 1, "Changed counts  4"},
		{"bad format", "drift.json", "xml", 2, "--format must be"},
		{"missing file", "absent.json", "json", 2, "candidate"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var out, diagnostics bytes.Buffer
			args := []string{"compare", "--baseline", filepath.Join(handoff, "baseline.json"),
				"--candidate", filepath.Join(handoff, tc.candidate), "--format", tc.format}
			if got := run(args, &out, &diagnostics); got != tc.code {
				t.Fatalf("exit %d, want %d (%s)", got, tc.code, diagnostics.String())
			}
			if tc.code == 2 {
				if out.Len() != 0 || !strings.Contains(diagnostics.String(), tc.want) {
					t.Fatalf("wrong error streams: stdout=%s stderr=%s", out.String(), diagnostics.String())
				}
				return
			}
			if diagnostics.Len() != 0 {
				t.Fatalf("unexpected stderr: %s", diagnostics.String())
			}
			if tc.format == "json" {
				var report receipt.Report
				if err := json.Unmarshal(out.Bytes(), &report); err != nil || report.State != tc.want || report.SchemaVersion != 1 {
					t.Fatalf("unexpected JSON state or schema: %s %v", out.String(), err)
				}
			} else if !strings.Contains(out.String(), tc.want) {
				t.Fatalf("unexpected text report: %s", out.String())
			}
		})
	}
}

func TestRunDisk(t *testing.T) {
	handoff := filepath.Join("..", "..", "examples", "handoff")
	args := []string{"compare", "--baseline", filepath.Join(handoff, "baseline.json"),
		"--candidate", filepath.Join(handoff, "drift.json"), "--format", "json"}
	var expected, got, diagnostics bytes.Buffer
	if code := run(args, &expected, &diagnostics); code != 1 {
		t.Fatalf("memory comparison returned %d: %s", code, diagnostics.String())
	}
	scratch := t.TempDir()
	if code := run(append(args, "--scratch-dir", scratch), &got, &diagnostics); code != 1 {
		t.Fatalf("disk comparison returned %d: %s", code, diagnostics.String())
	}
	if !bytes.Equal(expected.Bytes(), got.Bytes()) {
		t.Fatal("disk comparison changed the JSON receipt")
	}
	got.Reset()
	if code := run(append(args, "--scratch-dir", filepath.Join(scratch, "absent")), &got, &diagnostics); code != 2 ||
		got.Len() != 0 || !strings.Contains(diagnostics.String(), "scratch workspace") {
		t.Fatalf("invalid scratch directory returned %d, stdout %q, stderr %q", code, got.String(), diagnostics.String())
	}
}
