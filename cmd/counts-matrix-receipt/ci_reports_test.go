package main

import (
	"bytes"
	"encoding/xml"
	"io"
	"path/filepath"
	"strings"
	"testing"
)

func TestCIFormats(t *testing.T) {
	dir := filepath.Join("..", "..", "examples", "handoff")
	for _, name := range []string{"equivalent", "drift"} {
		for _, format := range []string{"markdown", "junit"} {
			args := []string{"compare", "--baseline", filepath.Join(dir, "baseline.json"), "--candidate", filepath.Join(dir, name+".json"), "--format", format}
			want, changed := 0, "0"
			if name == "drift" {
				want, changed = 1, "4"
			}
			var out, diag, disk bytes.Buffer
			if code := run(args, &out, &diag); code != want || diag.Len() != 0 {
				t.Fatalf("%s %s: %d %s", name, format, code, diag.String())
			}
			if code := run(append(args, "--counts-only", "--scratch-dir", t.TempDir()), &disk, &diag); code != want || disk.String() != out.String() {
				t.Fatalf("disk mismatch %s %s", name, format)
			}
			if strings.Contains(out.String(), "baseline.json") || strings.Contains(out.String(), "sha256") {
				t.Fatal("unexpected source metadata")
			}
			if format == "markdown" {
				if !strings.Contains(out.String(), "coalescing** · "+changed) || !strings.Contains(out.String(), "| Features | 0 | 0 | true |") {
					t.Fatal(out.String())
				}
			} else {
				var doc suite
				if err := xml.Unmarshal(out.Bytes(), &doc); err != nil || doc.Tests != 3 || len(doc.Cases) != 3 || doc.Failures != want {
					t.Fatal(out.String(), err)
				}
				if (doc.Cases[2].Failure != nil) != (want == 1) {
					t.Fatal("incorrect count verdict")
				}
			}
			if code := run(args, brokenOutput{}, io.Discard); code != 2 {
				t.Errorf("%s write failure: %d", format, code)
			}
			var invalid bytes.Buffer
			if code := run([]string{"compare", "--format", format}, &invalid, io.Discard); code != 2 || invalid.Len() != 0 {
				t.Fatal("invalid comparison emitted report")
			}
		}
	}
}

type brokenOutput struct{}

func (brokenOutput) Write([]byte) (int, error) { return 0, io.ErrClosedPipe }
