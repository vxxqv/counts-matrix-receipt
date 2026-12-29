package main

import (
	"encoding/xml"
	"fmt"
	"io"

	"github.com/vxxqv/counts-matrix-receipt/internal/receipt"
)

type suite struct {
	XMLName  xml.Name    `xml:"testsuite"`
	Name     string      `xml:"name,attr"`
	Tests    int         `xml:"tests,attr"`
	Failures int         `xml:"failures,attr"`
	Cases    []assertion `xml:"testcase"`
}

type assertion struct {
	Class   string  `xml:"classname,attr"`
	Name    string  `xml:"name,attr"`
	Failure *string `xml:"failure,omitempty"`
}

func writeJUnit(w io.Writer, s receipt.SharingSummary) error {
	result := suite{Name: "counts-matrix-receipt"}
	add := func(name string, failed bool, reason string) {
		test := assertion{Class: result.Name, Name: name}
		if failed {
			result.Failures++
			test.Failure = &reason
		}
		result.Tests++
		result.Cases = append(result.Cases, test)
	}
	for _, axis := range []struct {
		name           string
		added, removed int
	}{
		{"features", s.Axes.Features.AddedCount, s.Axes.Features.RemovedCount},
		{"observations", s.Axes.Observations.AddedCount, s.Axes.Observations.RemovedCount},
	} {
		add(axis.name, axis.added != 0 || axis.removed != 0, fmt.Sprintf("%d added, %d removed", axis.added, axis.removed))
	}
	add("counts", s.ChangedCount != 0, fmt.Sprintf("%d changed counts", s.ChangedCount))
	enc := xml.NewEncoder(w)
	enc.Indent("", "  ")
	return enc.Encode(result)
}
