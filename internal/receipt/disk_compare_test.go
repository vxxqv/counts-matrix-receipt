package receipt

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestDiskReceiptsMatchInMemoryReceipts(t *testing.T) {
	root := filepath.Join("..", "..", "examples", "handoff")
	baseline := filepath.Join(root, "baseline.json")
	for _, name := range []string{"equivalent", "integral-real", "drift", "swapped-labels"} {
		t.Run(name, func(t *testing.T) {
			candidate := filepath.Join(root, name+".json")
			want, err := Compare(baseline, candidate)
			if err != nil {
				t.Fatal(err)
			}
			scratch := t.TempDir()
			got, err := compareDisk(baseline, candidate, scratch, 2)
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(got, want) {
				t.Fatalf("disk receipt differs: got %+v, want %+v", got, want)
			}
			assertScratchClean(t, scratch)
		})
	}
}

func TestDiskComparisonCoalescesAcrossRuns(t *testing.T) {
	root, scratch := t.TempDir(), t.TempDir()
	write(t, root, "f.tsv", "β\n01\nempty\n")
	write(t, root, "o.tsv", "a\n10\ná\n")
	write(t, root, "f-transposed.tsv", "empty\nβ\n01\n")
	write(t, root, "o-transposed.tsv", "á\na\n10\n")
	const big = "9223372036854775807"
	raw := banner + "3 3 6\n1 2 " + big + "\n3 1 0\n2 3 9\n1 2 1\n3 1 0\n2 3 1\n"
	write(t, root, "before.mtx.gz", string(gzipBytes(t, raw)))
	write(t, root, "after.mtx", banner+"3 3 2\n1 3 10\n3 2 9223372036854775808\n")
	baseline := manifest(t, root, "before", "before.mtx.gz", "f.tsv", "o.tsv", featureByObservation)
	candidate := manifest(t, root, "after", "after.mtx", "f-transposed.tsv", "o-transposed.tsv", observationByFeature)
	report, err := compareDisk(baseline, candidate, scratch, 1)
	if err != nil {
		t.Fatal(err)
	}
	if report.State != "equal" || report.ChangedCount != 0 || report.Baseline.NonzeroCount != 2 ||
		report.Baseline.ExplicitZeros != 2 || report.Baseline.DuplicateTriplets != 3 ||
		report.Baseline.SemanticSHA256 != report.Candidate.SemanticSHA256 ||
		!report.Axes.Features.OrderChanged || !report.Axes.Observations.OrderChanged {
		t.Fatalf("unexpected coalescing evidence: %+v", report)
	}
	assertScratchClean(t, scratch)
}

func TestDiskComparisonCleansUpAfterSecondInputFails(t *testing.T) {
	root, scratch := t.TempDir(), t.TempDir()
	write(t, scratch, "keep.txt", "Existing user file\n")
	write(t, root, "f.tsv", "f\n")
	write(t, root, "o.tsv", "o\n")
	write(t, root, "before.mtx", banner+"1 1 2\n1 1 1\n1 1 1\n")
	write(t, root, "after.mtx", banner+"1 1 3\n1 1 2\n1 1 0\n1 1 -1\n")
	baseline := manifest(t, root, "before", "before.mtx", "f.tsv", "o.tsv", featureByObservation)
	candidate := manifest(t, root, "after", "after.mtx", "f.tsv", "o.tsv", featureByObservation)
	_, err := compareDisk(baseline, candidate, scratch, 1)
	if err == nil || !strings.Contains(err.Error(), "candidate:") || !strings.Contains(err.Error(), "nonnegative whole-number") {
		t.Fatalf("unexpected error: %v", err)
	}
	remaining, err := os.ReadDir(scratch)
	if err != nil || len(remaining) != 1 || remaining[0].Name() != "keep.txt" {
		t.Fatalf("scratch leftovers or changed user files: %v, error %v", remaining, err)
	}
}

func TestDiskComparisonRejectsOverLimitHeader(t *testing.T) {
	root, scratch := t.TempDir(), t.TempDir()
	write(t, root, "f.tsv", "f\n")
	write(t, root, "o.tsv", "o\n")
	write(t, root, "before.mtx", banner+"1 1 0\n")
	write(t, root, "after.mtx", banner+"1 1 10000001\n")
	baseline := manifest(t, root, "before", "before.mtx", "f.tsv", "o.tsv", featureByObservation)
	candidate := manifest(t, root, "after", "after.mtx", "f.tsv", "o.tsv", featureByObservation)
	_, err := CompareDisk(baseline, candidate, scratch)
	if err == nil || !strings.Contains(err.Error(), "invalid triplet count") {
		t.Fatalf("unexpected limit error: %v", err)
	}
	assertScratchClean(t, scratch)
}

func assertScratchClean(t *testing.T, dir string) {
	t.Helper()
	leftovers, err := os.ReadDir(dir)
	if err != nil || len(leftovers) != 0 {
		t.Fatalf("scratch workspace leaked: %v, error %v", leftovers, err)
	}
}
