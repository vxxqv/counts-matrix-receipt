package receipt

import (
	"encoding/hex"
	"errors"
	"fmt"
	"hash"
	"math/big"
	"os"
	"slices"
)

const (
	diskMaxTriplets = 10_000_000
	diskMatrixBytes = 1 << 30
	diskChunkSize   = 64_000
)

// CompareDisk compares exact counts using a private temporary directory under scratchDir.
func CompareDisk(baselineManifest, candidateManifest, scratchDir string) (Report, error) {
	return compareDisk(baselineManifest, candidateManifest, scratchDir, diskChunkSize)
}

func compareDisk(baselineManifest, candidateManifest, scratchDir string, chunkSize int) (report Report, err error) {
	workspace, err := os.MkdirTemp(scratchDir, "counts-matrix-receipt-")
	if err != nil {
		return Report{}, fmt.Errorf("create scratch workspace: %w", err)
	}
	defer func() {
		if removeErr := os.RemoveAll(workspace); removeErr != nil {
			report = Report{}
			err = errors.Join(err, fmt.Errorf("remove scratch workspace: %w", removeErr))
		}
	}()
	baseline, err := readDiskBundle(baselineManifest, workspace, chunkSize)
	if err != nil {
		return Report{}, fmt.Errorf("baseline: %w", err)
	}
	candidate, err := readDiskBundle(candidateManifest, workspace, chunkSize)
	if err != nil {
		return Report{}, fmt.Errorf("candidate: %w", err)
	}
	return compareDiskBundles(baseline, candidate)
}

type diskBundle struct {
	bundle
	run                       diskRun
	sortedFeatures, sortedObs []string
}

func rankAxis(ids []string) ([]string, []uint32) {
	sorted := slices.Clone(ids)
	slices.Sort(sorted)
	positions := make(map[string]uint32, len(ids))
	for i, id := range sorted {
		positions[id] = uint32(i)
	}
	ranks := make([]uint32, len(ids))
	for i, id := range ids {
		ranks[i] = positions[id]
	}
	return sorted, ranks
}

func readDiskBundle(manifest, workspace string, chunkSize int) (diskBundle, error) {
	b, matrixPath, err := readBundleAxes(manifest)
	if err != nil {
		return diskBundle{}, err
	}
	features, featureRank := rankAxis(b.features)
	obs, obsRank := rankAxis(b.observations)
	sorter := newSpillSorter(workspace, chunkSize)
	m, source, err := scanMatrix(matrixPath, b.summary.Rows, b.summary.Columns, diskMaxTriplets, diskMatrixBytes, func(point coordinate, count *big.Int) error {
		feature, observation := b.featureObservation(point)
		key := uint64(featureRank[feature])<<32 | uint64(obsRank[observation])
		return sorter.add(key, count)
	})
	if err != nil {
		return diskBundle{}, fmt.Errorf("matrix %q: %w", matrixPath, err)
	}
	run, err := sorter.finish()
	if err != nil {
		return diskBundle{}, fmt.Errorf("finish sorting matrix %q: %w", matrixPath, err)
	}
	m.duplicates = m.triplets - run.distinct
	b.finishSummary(m, source, run.nonzero)
	return diskBundle{bundle: b, run: run, sortedFeatures: features, sortedObs: obs}, nil
}

func compareDiskBundles(baseline, candidate diskBundle) (report Report, err error) {
	left, err := openDiskRun(baseline.run)
	if err != nil {
		return Report{}, fmt.Errorf("read baseline scratch file: %w", err)
	}
	defer func() { err = errors.Join(err, left.close()) }()
	right, err := openDiskRun(candidate.run)
	if err != nil {
		return Report{}, fmt.Errorf("read candidate scratch file: %w", err)
	}
	defer func() { err = errors.Join(err, right.close()) }()
	leftDigest := startSemanticDigest(baseline.features, baseline.observations, baseline.run.nonzero)
	rightDigest := startSemanticDigest(candidate.features, candidate.observations, candidate.run.nonzero)
	report, err = compareSorted(baseline.bundle, candidate.bundle, baseline.readEntries(left, leftDigest), candidate.readEntries(right, rightDigest))
	if err != nil {
		return Report{}, err
	}
	report.Baseline.SemanticSHA256 = hex.EncodeToString(leftDigest.Sum(nil))
	report.Candidate.SemanticSHA256 = hex.EncodeToString(rightDigest.Sum(nil))
	return report, nil
}

func (b diskBundle) readEntries(reader *diskRunReader, digest hash.Hash) nextEntry {
	return func() (entry, error) {
		for {
			key, count, err := reader.next()
			if err != nil {
				return entry{}, err
			}
			feature, observation := uint32(key>>32), uint32(key)
			if feature >= uint32(len(b.sortedFeatures)) || observation >= uint32(len(b.sortedObs)) {
				return entry{}, errors.New("scratch record has an out-of-range axis rank")
			}
			if count.Sign() == 0 {
				continue
			}
			value := entry{cell: cell{b.sortedFeatures[feature], b.sortedObs[observation]}, count: count}
			hashEntry(digest, value)
			return value, nil
		}
	}
}
