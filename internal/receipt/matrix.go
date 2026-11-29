package receipt

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"math/big"
	"regexp"
	"strconv"
	"strings"
)

const maxCountTokenBytes = 96

var (
	integerToken = regexp.MustCompile(`^[+-]?[0-9]+$`)
	realToken    = regexp.MustCompile(`^[+-]?(?:[0-9]+(?:\.[0-9]*)?|\.[0-9]+)(?:[eE]([+-]?[0-9]+))?$`)
)

type coordinate struct{ row, column int }

type matrix struct {
	rows, columns, triplets, duplicates, zeros int
	field                                      string
	counts                                     map[coordinate]*big.Int
}

func readMatrix(path string, rows, columns int) (matrix, Source, error) {
	counts := make(map[coordinate]*big.Int)
	duplicates := 0
	m, source, err := scanMatrix(path, rows, columns, maxTriplets, maxMatrixBytes, func(point coordinate, count *big.Int) error {
		if previous, exists := counts[point]; exists {
			previous.Add(previous, count)
			duplicates++
		} else {
			counts[point] = count
		}
		return nil
	})
	m.counts, m.duplicates = counts, duplicates
	return m, source, err
}

func scanMatrix(path string, rows, columns, tripletLimit int, byteLimit int64, consume func(coordinate, *big.Int) error) (matrix, Source, error) {
	var m matrix
	source, err := readSource(path, byteLimit, func(r io.Reader) error {
		var parseErr error
		m, parseErr = parseMatrix(r, rows, columns, tripletLimit, consume)
		return parseErr
	})
	return m, source, err
}

func parseMatrix(r io.Reader, expectedRows, expectedColumns, tripletLimit int, consume func(coordinate, *big.Int) error) (matrix, error) {
	s := scannerFor(r)
	if !s.Scan() {
		if err := s.Err(); err != nil {
			return matrix{}, err
		}
		return matrix{}, errors.New("missing Matrix Market header")
	}
	header := strings.Fields(strings.ToLower(s.Text()))
	if len(header) != 5 || header[0] != "%%matrixmarket" || header[1] != "matrix" ||
		header[2] != "coordinate" || (header[3] != "integer" && header[3] != "real") || header[4] != "general" {
		return matrix{}, errors.New("expected general coordinate Matrix Market with an integer or integral real field")
	}
	m := matrix{field: header[3]}
	line := 1
	if err := readDimensions(s, &line, &m, expectedRows, expectedColumns, tripletLimit); err != nil {
		return matrix{}, err
	}
	actual := 0
	for s.Scan() {
		line++
		if ignoredLine(s.Text()) {
			continue
		}
		actual++
		if actual > m.triplets {
			return matrix{}, fmt.Errorf("line %d: more than %d declared triplets", line, m.triplets)
		}
		point, count, err := m.parseTriplet(strings.Fields(s.Text()))
		if err != nil {
			return matrix{}, fmt.Errorf("line %d: %w", line, err)
		}
		if count.Sign() == 0 {
			m.zeros++
		}
		if err := consume(point, count); err != nil {
			return matrix{}, fmt.Errorf("line %d: %w", line, err)
		}
	}
	if err := s.Err(); err != nil {
		return matrix{}, err
	}
	if actual != m.triplets {
		return matrix{}, fmt.Errorf("expected %d triplets, found %d", m.triplets, actual)
	}
	return m, nil
}

func readDimensions(s *bufio.Scanner, line *int, m *matrix, expectedRows, expectedColumns, tripletLimit int) error {
	for s.Scan() {
		(*line)++
		if ignoredLine(s.Text()) {
			continue
		}
		fields := strings.Fields(s.Text())
		if len(fields) != 3 {
			return fmt.Errorf("line %d: expected rows, columns and triplet count", *line)
		}
		var err error
		if m.rows, err = natural(fields[0], maxAxisIDs); err != nil {
			return fmt.Errorf("line %d: invalid row count: %w", *line, err)
		}
		if m.columns, err = natural(fields[1], maxAxisIDs); err != nil {
			return fmt.Errorf("line %d: invalid column count: %w", *line, err)
		}
		if m.triplets, err = natural(fields[2], tripletLimit); err != nil {
			return fmt.Errorf("line %d: invalid triplet count: %w", *line, err)
		}
		if m.rows != expectedRows || m.columns != expectedColumns {
			return fmt.Errorf("matrix declares %d × %d; orientation and labels require %d × %d", m.rows, m.columns, expectedRows, expectedColumns)
		}
		return nil
	}
	if err := s.Err(); err != nil {
		return err
	}
	return errors.New("missing Matrix Market dimensions")
}

func ignoredLine(line string) bool {
	line = strings.TrimSpace(line)
	return line == "" || strings.HasPrefix(line, "%")
}

func natural(token string, bound int) (int, error) {
	value, err := strconv.ParseUint(token, 10, 32)
	if err != nil || value > uint64(bound) {
		return 0, fmt.Errorf("expected decimal integer in 0..%d", bound)
	}
	return int(value), nil
}

func (m *matrix) parseTriplet(fields []string) (coordinate, *big.Int, error) {
	if len(fields) != 3 {
		return coordinate{}, nil, errors.New("expected row, column and count")
	}
	row, rowErr := natural(fields[0], m.rows)
	column, columnErr := natural(fields[1], m.columns)
	if rowErr != nil || columnErr != nil || row == 0 || column == 0 {
		return coordinate{}, nil, fmt.Errorf("coordinate outside the 1-based %d × %d matrix", m.rows, m.columns)
	}
	count, err := parseCount(fields[2], m.field)
	if err != nil {
		return coordinate{}, nil, err
	}
	return coordinate{row: row - 1, column: column - 1}, count, nil
}

func parseCount(token, field string) (*big.Int, error) {
	const countError = "expected a nonnegative whole-number count"
	if len(token) > maxCountTokenBytes {
		return nil, fmt.Errorf("count token exceeds %d bytes", maxCountTokenBytes)
	}
	if integerToken.MatchString(token) {
		value, ok := new(big.Int).SetString(token, 10)
		if ok && value.Sign() >= 0 {
			return value, nil
		}
		return nil, errors.New(countError)
	}
	if field != "real" {
		return nil, errors.New(countError)
	}
	parts := realToken.FindStringSubmatch(token)
	if parts == nil {
		return nil, errors.New(countError)
	}
	if parts[1] != "" {
		exponent, err := strconv.Atoi(parts[1])
		if err != nil || exponent < -128 || exponent > 128 {
			return nil, errors.New("real-field exponent exceeds ±128")
		}
	}
	value, ok := new(big.Rat).SetString(token)
	if !ok || value.Sign() < 0 || !value.IsInt() {
		return nil, errors.New(countError)
	}
	return value.Num(), nil
}
