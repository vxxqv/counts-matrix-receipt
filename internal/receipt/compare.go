package receipt

import (
	"fmt"
	"math/big"
	"slices"
)

const sampleLimit = 20

type AxisChange struct {
	AddedCount    int      `json:"addedCount"`
	RemovedCount  int      `json:"removedCount"`
	AddedSample   []string `json:"addedSample"`
	RemovedSample []string `json:"removedSample"`
	OrderChanged  bool     `json:"orderChanged"`
}

type Axes struct {
	Features     AxisChange `json:"features"`
	Observations AxisChange `json:"observations"`
}

type Change struct {
	FeatureID     string `json:"featureId"`
	ObservationID string `json:"observationId"`
	Baseline      string `json:"baseline"`
	Candidate     string `json:"candidate"`
}

type Report struct {
	SchemaVersion    int      `json:"schemaVersion"`
	State            string   `json:"state"`
	Baseline         Summary  `json:"baseline"`
	Candidate        Summary  `json:"candidate"`
	Axes             Axes     `json:"axes"`
	ChangedCount     int      `json:"changedCount"`
	Changes          []Change `json:"changes"`
	ChangesTruncated bool     `json:"changesTruncated"`
}

// Compare validates two local bundles and compares exact counts by literal axis IDs.
func Compare(baselineManifest, candidateManifest string) (Report, error) {
	baseline, err := readBundle(baselineManifest)
	if err != nil {
		return Report{}, fmt.Errorf("baseline: %w", err)
	}
	candidate, err := readBundle(candidateManifest)
	if err != nil {
		return Report{}, fmt.Errorf("candidate: %w", err)
	}
	return compareBundles(baseline, candidate), nil
}

func compareBundles(baseline, candidate bundle) Report {
	report := Report{
		SchemaVersion: 1, State: "equal", Baseline: baseline.summary, Candidate: candidate.summary,
		Axes: Axes{
			Features:     compareAxis(baseline.features, candidate.features),
			Observations: compareAxis(baseline.observations, candidate.observations),
		},
		Changes: make([]Change, 0),
	}
	for i, j := 0, 0; i < len(baseline.entries) || j < len(candidate.entries); {
		var cmp int
		switch {
		case i == len(baseline.entries):
			cmp = 1
		case j == len(candidate.entries):
			cmp = -1
		default:
			cmp = compareCells(baseline.entries[i].cell, candidate.entries[j].cell)
		}
		switch {
		case cmp < 0:
			value := baseline.entries[i]
			report.record(value.cell, value.count, nil)
			i++
		case cmp > 0:
			value := candidate.entries[j]
			report.record(value.cell, nil, value.count)
			j++
		default:
			before, after := baseline.entries[i], candidate.entries[j]
			if before.count.Cmp(after.count) != 0 {
				report.record(before.cell, before.count, after.count)
			}
			i++
			j++
		}
	}
	report.ChangesTruncated = report.ChangedCount > len(report.Changes)
	if report.ChangedCount != 0 || report.Axes.Features.hasDrift() || report.Axes.Observations.hasDrift() {
		report.State = "different"
	}
	return report
}

func (report *Report) record(key cell, baseline, candidate *big.Int) {
	report.ChangedCount++
	if len(report.Changes) < sampleLimit {
		before, after := "0", "0"
		if baseline != nil {
			before = baseline.String()
		}
		if candidate != nil {
			after = candidate.String()
		}
		report.Changes = append(report.Changes, Change{key.feature, key.observation, before, after})
	}
}

func (axis AxisChange) hasDrift() bool { return axis.AddedCount != 0 || axis.RemovedCount != 0 }

func compareAxis(baseline, candidate []string) AxisChange {
	baselineSet, candidateSet := axisSet(baseline), axisSet(candidate)
	removed, beforeShared := axisDifference(baseline, candidateSet)
	added, afterShared := axisDifference(candidate, baselineSet)
	slices.Sort(removed)
	slices.Sort(added)
	return AxisChange{
		AddedCount: len(added), RemovedCount: len(removed),
		AddedSample: added[:min(len(added), sampleLimit)], RemovedSample: removed[:min(len(removed), sampleLimit)],
		OrderChanged: !slices.Equal(beforeShared, afterShared),
	}
}

func axisSet(ids []string) map[string]bool {
	set := make(map[string]bool, len(ids))
	for _, id := range ids {
		set[id] = true
	}
	return set
}

func axisDifference(ids []string, other map[string]bool) (difference, shared []string) {
	difference = make([]string, 0)
	for _, id := range ids {
		if other[id] {
			shared = append(shared, id)
		} else {
			difference = append(difference, id)
		}
	}
	return difference, shared
}
