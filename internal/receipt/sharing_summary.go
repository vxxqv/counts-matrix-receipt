package receipt

const sharingSummaryFormat = "counts-matrix-receipt-summary-v1"

// SharingSummary records aggregate findings without coordinates or fingerprints.
type SharingSummary struct {
	Format       string       `json:"format"`
	State        string       `json:"state"`
	Baseline     bundleTotals `json:"baseline"`
	Candidate    bundleTotals `json:"candidate"`
	Axes         axisTotals   `json:"axes"`
	ChangedCount int          `json:"changedCount"`
}

type bundleTotals struct {
	Orientation       string `json:"orientation"`
	Rows              int    `json:"rows"`
	Columns           int    `json:"columns"`
	Field             string `json:"field"`
	TripletCount      int    `json:"tripletCount"`
	DuplicateTriplets int    `json:"duplicateTriplets"`
	ExplicitZeros     int    `json:"explicitZeros"`
	NonzeroCount      int    `json:"nonzeroCount"`
}

type axisTotals struct {
	Features     axisCounts `json:"features"`
	Observations axisCounts `json:"observations"`
}

type axisCounts struct {
	AddedCount   int  `json:"addedCount"`
	RemovedCount int  `json:"removedCount"`
	OrderChanged bool `json:"orderChanged"`
}

// SharingSummary returns the explicit subset of evidence included in counts-only output.
func (report Report) SharingSummary() SharingSummary {
	return SharingSummary{
		Format:    sharingSummaryFormat,
		State:     report.State,
		Baseline:  totalsForBundle(report.Baseline),
		Candidate: totalsForBundle(report.Candidate),
		Axes: axisTotals{
			Features:     totalsForAxis(report.Axes.Features),
			Observations: totalsForAxis(report.Axes.Observations),
		},
		ChangedCount: report.ChangedCount,
	}
}

func totalsForBundle(summary Summary) bundleTotals {
	return bundleTotals{
		Orientation:       summary.Orientation,
		Rows:              summary.Rows,
		Columns:           summary.Columns,
		Field:             summary.Field,
		TripletCount:      summary.TripletCount,
		DuplicateTriplets: summary.DuplicateTriplets,
		ExplicitZeros:     summary.ExplicitZeros,
		NonzeroCount:      summary.NonzeroCount,
	}
}

func totalsForAxis(axis AxisChange) axisCounts {
	return axisCounts{
		AddedCount:   axis.AddedCount,
		RemovedCount: axis.RemovedCount,
		OrderChanged: axis.OrderChanged,
	}
}
