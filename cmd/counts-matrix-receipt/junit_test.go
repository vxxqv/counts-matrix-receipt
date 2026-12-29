package main

import (
	"bytes"
	"encoding/xml"
	"testing"

	"github.com/vxxqv/counts-matrix-receipt/internal/receipt"
)

func TestJUnitAxisFailuresWithoutCountDrift(t *testing.T) {
	var s receipt.SharingSummary
	s.Axes.Observations.RemovedCount = 3
	s.Axes.Features.AddedCount = 1
	var out bytes.Buffer
	if err := writeJUnit(&out, s); err != nil {
		t.Fatal(err)
	}
	var doc suite
	if err := xml.Unmarshal(out.Bytes(), &doc); err != nil {
		t.Fatal(err)
	}
	if doc.Failures != 2 || len(doc.Cases) != 3 || doc.Cases[2].Failure != nil {
		t.Fatal(out.String())
	}
	for i, reason := range []string{"1 added, 0 removed", "0 added, 3 removed"} {
		if got := doc.Cases[i].Failure; got == nil || *got != reason {
			t.Fatal(out.String())
		}
	}
}
