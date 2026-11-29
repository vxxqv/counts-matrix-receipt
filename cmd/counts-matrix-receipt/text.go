package main

import (
	"fmt"
	"io"
	"strings"

	"github.com/vxxqv/counts-matrix-receipt/internal/receipt"
)

func writeText(out io.Writer, report receipt.Report) error {
	var text strings.Builder
	fmt.Fprintf(&text, "Count bundles are %s.\n", report.State)
	for _, side := range []struct {
		name  string
		value receipt.Summary
	}{{"Baseline", report.Baseline}, {"Candidate", report.Candidate}} {
		fmt.Fprintf(&text, "%s  %d × %d (%s)\n",
			side.name, side.value.Rows, side.value.Columns, side.value.Orientation,
		)
		fmt.Fprintf(&text, "  Records  %d triplets · %d duplicate · %d explicit zero · %d nonzero after coalescing\n",
			side.value.TripletCount, side.value.DuplicateTriplets, side.value.ExplicitZeros, side.value.NonzeroCount)
		fmt.Fprintf(&text, "  Semantic SHA-256  %s\n", side.value.SemanticSHA256)
	}
	for _, axis := range []struct {
		name  string
		value receipt.AxisChange
	}{{"Features", report.Axes.Features}, {"Observations", report.Axes.Observations}} {
		fmt.Fprintf(&text, "%s  %d added, %d removed", axis.name, axis.value.AddedCount, axis.value.RemovedCount)
		if axis.value.OrderChanged {
			fmt.Fprint(&text, ", shared IDs reordered")
		}
		fmt.Fprintln(&text)
		if len(axis.value.AddedSample) > 0 {
			fmt.Fprintf(&text, "  Added IDs  %q\n", axis.value.AddedSample)
		}
		if len(axis.value.RemovedSample) > 0 {
			fmt.Fprintf(&text, "  Removed IDs  %q\n", axis.value.RemovedSample)
		}
	}
	fmt.Fprintf(&text, "Changed counts  %d\n", report.ChangedCount)
	for _, change := range report.Changes {
		fmt.Fprintf(&text, "  feature %q, observation %q  %s → %s\n",
			change.FeatureID, change.ObservationID, change.Baseline, change.Candidate)
	}
	if report.ChangesTruncated {
		fmt.Fprintf(&text, "  Showing %d of %d changed counts.\n", len(report.Changes), report.ChangedCount)
	}
	_, err := io.WriteString(out, text.String())
	return err
}
