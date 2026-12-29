package main

import (
	"fmt"
	"io"

	"github.com/vxxqv/counts-matrix-receipt/internal/receipt"
)

// Accept only the aggregate representation. CI reports never need the inputs.
func writeMarkdown(w io.Writer, s receipt.SharingSummary) error {
	f, o := s.Axes.Features, s.Axes.Observations
	_, err := fmt.Fprintf(w, `### Counts Matrix Receipt · %s

**Changed counts after coalescing** · %d

| Axis | Added | Removed | Reordered |
| --- | ---: | ---: | :---: |
| Features | %d | %d | %t |
| Observations | %d | %d | %t |

| Storage | Baseline | Candidate |
| --- | ---: | ---: |
| Triplets | %d | %d |
| Duplicate triplets | %d | %d |
| Explicit zeros | %d | %d |
| Nonzero entries | %d | %d |

A layout or ordering change alone can preserve equality.
`, s.State, s.ChangedCount, f.AddedCount, f.RemovedCount, f.OrderChanged,
		o.AddedCount, o.RemovedCount, o.OrderChanged,
		s.Baseline.TripletCount, s.Candidate.TripletCount,
		s.Baseline.DuplicateTriplets, s.Candidate.DuplicateTriplets,
		s.Baseline.ExplicitZeros, s.Candidate.ExplicitZeros,
		s.Baseline.NonzeroCount, s.Candidate.NonzeroCount)
	return err
}
