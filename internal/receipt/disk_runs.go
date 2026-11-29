package receipt

import (
	"bufio"
	"cmp"
	"container/heap"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math/big"
	"os"
	"slices"
)

const (
	diskMergeFanIn = 16
	diskHeaderSize = 10 // uint64 key and uint16 magnitude length
	// Each parsed count fits in fewer than 256 bytes. Summing at most
	// MaxInt triplets can add at most eight bytes to its magnitude.
	maxDiskCountBytes = 264
)

type diskRun struct {
	path              string
	distinct, nonzero int
}

type diskRecord struct {
	key   uint64
	count *big.Int
}

type spillSorter struct {
	dir      string
	chunk    []diskRecord
	levels   [][]diskRun
	finished bool
}

func newSpillSorter(dir string, chunkSize int) *spillSorter {
	return &spillSorter{dir: dir, chunk: make([]diskRecord, 0, max(1, chunkSize))}
}

func (s *spillSorter) add(key uint64, value *big.Int) error {
	if s.finished {
		return errors.New("count sorter already finished")
	}
	if value == nil || value.Sign() < 0 || value.BitLen() > maxDiskCountBytes*8 {
		return errors.New("invalid count for disk sort")
	}
	s.chunk = append(s.chunk, diskRecord{key, new(big.Int).Set(value)})
	if len(s.chunk) == cap(s.chunk) {
		if err := s.spill(); err != nil {
			s.finished = true
			return err
		}
	}
	return nil
}

func (s *spillSorter) spill() error {
	if len(s.chunk) == 0 {
		return nil
	}
	slices.SortFunc(s.chunk, func(a, b diskRecord) int { return cmp.Compare(a.key, b.key) })
	run, err := writeDiskRun(s.dir, func(w *diskRunWriter) error {
		for i := 0; i < len(s.chunk); {
			key := s.chunk[i].key
			count := s.chunk[i].count
			i++
			for i < len(s.chunk) && s.chunk[i].key == key {
				count.Add(count, s.chunk[i].count)
				i++
			}
			if err := w.write(key, count); err != nil {
				return err
			}
		}
		return nil
	})
	clear(s.chunk)
	s.chunk = s.chunk[:0]
	if err != nil {
		return err
	}
	// Compact a full level immediately so pending file metadata grows with
	// the number of merge levels, independent of the number of chunks.
	for level := 0; ; level++ {
		if level == len(s.levels) {
			s.levels = append(s.levels, nil)
		}
		s.levels[level] = append(s.levels[level], run)
		if len(s.levels[level]) < diskMergeFanIn {
			return nil
		}
		run, err = mergeDiskRuns(s.dir, s.levels[level])
		if err != nil {
			return err
		}
		s.levels[level] = s.levels[level][:0]
	}
}

func (s *spillSorter) finish() (diskRun, error) {
	if s.finished {
		return diskRun{}, errors.New("count sorter already finished")
	}
	s.finished = true
	if err := s.spill(); err != nil {
		return diskRun{}, err
	}
	var pending []diskRun
	for _, level := range s.levels {
		pending = append(pending, level...)
	}
	if len(pending) == 0 {
		return writeDiskRun(s.dir, func(*diskRunWriter) error { return nil })
	}
	for len(pending) > 1 {
		next := make([]diskRun, 0, (len(pending)+diskMergeFanIn-1)/diskMergeFanIn)
		for batch := range slices.Chunk(pending, diskMergeFanIn) {
			if len(batch) == 1 {
				next = append(next, batch[0])
				continue
			}
			run, err := mergeDiskRuns(s.dir, batch)
			if err != nil {
				return diskRun{}, err
			}
			next = append(next, run)
		}
		pending = next
	}
	return pending[0], nil
}

type diskRunWriter struct {
	diskRun
	buffer *bufio.Writer
}

func writeDiskRun(dir string, write func(*diskRunWriter) error) (diskRun, error) {
	file, err := os.CreateTemp(dir, "counts-run-*")
	if err != nil {
		return diskRun{}, fmt.Errorf("create count run: %w", err)
	}
	w := diskRunWriter{diskRun: diskRun{path: file.Name()}, buffer: bufio.NewWriterSize(file, 32<<10)}
	if err = write(&w); err == nil {
		err = w.buffer.Flush()
	}
	err = errors.Join(err, file.Close())
	if err != nil {
		return diskRun{}, fmt.Errorf("write count run: %w", errors.Join(err, os.Remove(file.Name())))
	}
	return w.diskRun, nil
}

func (w *diskRunWriter) write(key uint64, count *big.Int) error {
	length := (count.BitLen() + 7) / 8
	if length > maxDiskCountBytes {
		return errors.New("combined count exceeds disk record size")
	}
	var record [diskHeaderSize + maxDiskCountBytes]byte
	binary.BigEndian.PutUint64(record[:8], key)
	binary.BigEndian.PutUint16(record[8:diskHeaderSize], uint16(length))
	count.FillBytes(record[diskHeaderSize : diskHeaderSize+length])
	if _, err := w.buffer.Write(record[:diskHeaderSize+length]); err != nil {
		return err
	}
	w.distinct++
	if length != 0 {
		w.nonzero++
	}
	return nil
}

type diskRunReader struct {
	file      *os.File
	buffer    *bufio.Reader
	previous  uint64
	remaining int
	nonzero   int
	started   bool
}

func openDiskRun(run diskRun) (*diskRunReader, error) {
	if run.distinct < 0 || run.nonzero < 0 || run.nonzero > run.distinct {
		return nil, errors.New("invalid count run totals")
	}
	file, err := os.Open(run.path)
	if err != nil {
		return nil, fmt.Errorf("open count run: %w", err)
	}
	return &diskRunReader{
		file: file, buffer: bufio.NewReaderSize(file, 32<<10),
		remaining: run.distinct, nonzero: run.nonzero,
	}, nil
}

func (r *diskRunReader) next() (uint64, *big.Int, error) {
	if r.remaining == 0 {
		if r.nonzero != 0 {
			return 0, nil, errors.New("count run nonzero total does not match its records")
		}
		if _, err := r.buffer.ReadByte(); err != nil {
			return 0, nil, err
		}
		return 0, nil, errors.New("unexpected data after final count run record")
	}
	var header [diskHeaderSize]byte
	if err := readDiskBytes(r.buffer, header[:]); err != nil {
		return 0, nil, fmt.Errorf("read count run header: %w", err)
	}
	key := binary.BigEndian.Uint64(header[:8])
	if r.started && key <= r.previous {
		return 0, nil, errors.New("count run keys are not strictly increasing")
	}
	length := int(binary.BigEndian.Uint16(header[8:]))
	if length > maxDiskCountBytes {
		return 0, nil, errors.New("invalid count run magnitude length")
	}
	var bytes [maxDiskCountBytes]byte
	if err := readDiskBytes(r.buffer, bytes[:length]); err != nil {
		return 0, nil, fmt.Errorf("read count run magnitude: %w", err)
	}
	if length != 0 {
		if bytes[0] == 0 || r.nonzero <= 0 {
			return 0, nil, errors.New("invalid nonzero count run record")
		}
		r.nonzero--
	}
	r.previous, r.started = key, true
	r.remaining--
	return key, new(big.Int).SetBytes(bytes[:length]), nil
}

func readDiskBytes(r io.Reader, dst []byte) error {
	_, err := io.ReadFull(r, dst)
	if err == io.EOF {
		return io.ErrUnexpectedEOF
	}
	return err
}

func (r *diskRunReader) close() error { return r.file.Close() }

type diskCursor struct {
	diskRecord
	reader *diskRunReader
}

type diskQueue []*diskCursor

func (q diskQueue) Len() int           { return len(q) }
func (q diskQueue) Less(i, j int) bool { return q[i].key < q[j].key }
func (q diskQueue) Swap(i, j int)      { q[i], q[j] = q[j], q[i] }
func (q *diskQueue) Push(x any)        { *q = append(*q, x.(*diskCursor)) }
func (q *diskQueue) Pop() any {
	last := len(*q) - 1
	x := (*q)[last]
	(*q)[last] = nil
	*q = (*q)[:last]
	return x
}

func (q *diskQueue) advance() error {
	cursor := (*q)[0]
	key, count, err := cursor.reader.next()
	switch err {
	case nil:
		cursor.diskRecord = diskRecord{key, count}
		heap.Fix(q, 0)
	case io.EOF:
		heap.Pop(q)
	default:
		return err
	}
	return nil
}

func mergeDiskRuns(dir string, runs []diskRun) (diskRun, error) {
	merged, err := writeDiskRun(dir, func(w *diskRunWriter) (err error) {
		queue := make(diskQueue, 0, len(runs))
		for _, run := range runs {
			reader, readErr := openDiskRun(run)
			if readErr != nil {
				return readErr
			}
			defer func() { err = errors.Join(err, reader.close()) }()
			key, count, readErr := reader.next()
			if readErr == io.EOF {
				continue
			}
			if readErr != nil {
				return readErr
			}
			queue = append(queue, &diskCursor{diskRecord{key, count}, reader})
		}
		heap.Init(&queue)
		for queue.Len() > 0 {
			key, count := queue[0].key, queue[0].count
			if err := queue.advance(); err != nil {
				return err
			}
			for queue.Len() > 0 && queue[0].key == key {
				count.Add(count, queue[0].count)
				if err := queue.advance(); err != nil {
					return err
				}
			}
			if err := w.write(key, count); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return diskRun{}, err
	}
	for _, run := range runs {
		if err := os.Remove(run.path); err != nil {
			return diskRun{}, fmt.Errorf("remove merged count run: %w", err)
		}
	}
	return merged, nil
}
