package receipt

import (
	"encoding/binary"
	"errors"
	"io"
	"math/big"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDiskSortCoalescesAcrossMergeLevels(t *testing.T) {
	dir := t.TempDir()
	sorter := newSpillSorter(dir, 2)
	huge := new(big.Int).Lsh(big.NewInt(1), 255*8)
	huge.Sub(huge, big.NewInt(1))
	// This makes 511 chunks. The last merge has more than 16 pending
	// runs, even after eagerly compacting two full levels.
	repeats := int64(340)
	for i := int64(0); i < repeats; i++ {
		for _, record := range []diskRecord{{1<<33 | 2, huge}, {0, new(big.Int)}, {1 << 33, big.NewInt(5)}} {
			if err := sorter.add(record.key, record.count); err != nil {
				t.Fatal(err)
			}
		}
	}
	reused := big.NewInt(17)
	if err := sorter.add(^uint64(0), reused); err != nil {
		t.Fatal(err)
	}
	reused.SetInt64(42)
	run, err := sorter.finish()
	if err != nil {
		t.Fatal(err)
	}
	if run.distinct != 4 || run.nonzero != 3 {
		t.Fatalf("run metadata = %+v, want four records and three nonzero counts", run)
	}
	listing, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(listing) != 1 || listing[0].Name() != filepath.Base(run.path) {
		t.Fatalf("unexpected scratch files after merge: %v", listing)
	}
	reader, err := openDiskRun(run)
	if err != nil {
		t.Fatal(err)
	}
	defer reader.close()
	want := []diskRecord{
		{0, new(big.Int)},
		{1 << 33, big.NewInt(5 * repeats)},
		{1<<33 | 2, new(big.Int).Mul(huge, big.NewInt(repeats))},
		{^uint64(0), big.NewInt(17)},
	}
	for _, record := range want {
		key, count, err := reader.next()
		if err != nil {
			t.Fatal(err)
		}
		if key != record.key || count.Cmp(record.count) != 0 {
			t.Fatalf("record = (%d,%s), want (%d,%s)", key, count, record.key, record.count)
		}
	}
	if _, _, err := reader.next(); err != io.EOF {
		t.Fatalf("end of merged run = %v, want EOF", err)
	}
}

func TestDiskSortEmptyRun(t *testing.T) {
	run, err := newSpillSorter(t.TempDir(), 5).finish()
	if err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(run.path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Size() != 0 || run.distinct != 0 || run.nonzero != 0 {
		t.Fatalf("empty run has size %d and metadata %+v", info.Size(), run)
	}
	reader, err := openDiskRun(run)
	if err != nil {
		t.Fatal(err)
	}
	defer reader.close()
	if _, _, err := reader.next(); err != io.EOF {
		t.Fatalf("empty run = %v, want EOF", err)
	}
}

func TestDiskSortRejectsReuseAfterFailedSpill(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "absent")
	sorter := newSpillSorter(dir, 1)
	if err := sorter.add(0, big.NewInt(1)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("write to absent scratch directory = %v, want a missing path error", err)
	}
	if _, err := sorter.finish(); err == nil {
		t.Fatal("finish silently ignored the failed spill")
	}
}

func TestDiskRunRejectsMalformedData(t *testing.T) {
	valid := make([]byte, diskHeaderSize+1)
	binary.BigEndian.PutUint64(valid[:8], 4)
	binary.BigEndian.PutUint16(valid[8:diskHeaderSize], 1)
	valid[diskHeaderSize] = 15
	badLength := append([]byte(nil), valid...)
	binary.BigEndian.PutUint16(badLength[8:diskHeaderSize], maxDiskCountBytes+1)
	zero := append([]byte(nil), valid[:diskHeaderSize]...)
	binary.BigEndian.PutUint16(zero[8:diskHeaderSize], 0)
	testCases := []struct {
		name         string
		data         []byte
		distinct     int
		nonzero      int
		validRecords int
		wantErr      string
	}{
		{"missing entire record", valid[:0], 1, 1, 0, "unexpected EOF"},
		{"partial key", valid[:5], 1, 1, 0, "unexpected EOF"},
		{"partial count", valid[:diskHeaderSize], 1, 1, 0, "unexpected EOF"},
		{"trailing data", append(append([]byte(nil), valid...), 0), 1, 1, 1, "unexpected data"},
		{"repeated key", append(append([]byte(nil), valid...), valid...), 2, 2, 1, "strictly increasing"},
		{"leading zero", append(append([]byte(nil), valid[:diskHeaderSize]...), 0), 1, 1, 0, "invalid nonzero"},
		{"incorrect nonzero total", append([]byte(nil), valid...), 1, 0, 0, "invalid nonzero"},
		{"missing nonzero record", zero, 1, 1, 1, "nonzero total does not match"},
		{"oversized count", badLength, 1, 1, 0, "invalid count run magnitude length"},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "run")
			if err := os.WriteFile(path, tc.data, 0o600); err != nil {
				t.Fatal(err)
			}
			reader, err := openDiskRun(diskRun{path: path, distinct: tc.distinct, nonzero: tc.nonzero})
			if err != nil {
				t.Fatal(err)
			}
			defer reader.close()
			for i := 0; i < tc.validRecords; i++ {
				if _, _, err := reader.next(); err != nil {
					t.Fatal(err)
				}
			}
			if _, _, err := reader.next(); err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("read malformed record = %v, want %q", err, tc.wantErr)
			}
		})
	}
}

func TestDiskMergeKeepsInputsAfterFailedRead(t *testing.T) {
	dir := t.TempDir()
	good, err := writeDiskRun(dir, func(w *diskRunWriter) error { return w.write(1, big.NewInt(2)) })
	if err != nil {
		t.Fatal(err)
	}
	broken, err := writeDiskRun(dir, func(w *diskRunWriter) error { return w.write(2, big.NewInt(3)) })
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Truncate(broken.path, 2); err != nil {
		t.Fatal(err)
	}
	if _, err := mergeDiskRuns(dir, []diskRun{good, broken}); !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Fatalf("merge malformed run = %v, want unexpected EOF", err)
	}
	for _, run := range []diskRun{good, broken} {
		if _, err := os.Stat(run.path); err != nil {
			t.Fatalf("failed merge removed its input: %v", err)
		}
	}
	listing, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(listing) != 2 {
		t.Fatalf("failed merge left an output scratch file: %v", listing)
	}
}
