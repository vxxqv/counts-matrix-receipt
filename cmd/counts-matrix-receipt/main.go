package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"

	"github.com/vxxqv/counts-matrix-receipt/internal/receipt"
)

var version = "dev"

const usage = `Usage:
  counts-matrix-receipt compare --baseline bundle.json --candidate bundle.json [--format text|json|markdown|junit] [--counts-only] [--scratch-dir DIR]
  counts-matrix-receipt verify --report receipt.json --baseline bundle.json --candidate bundle.json [--scratch-dir DIR]
  counts-matrix-receipt --help
  counts-matrix-receipt --version

Compare two local Matrix Market count bundles by their literal feature and observation IDs.
Use --counts-only for aggregate JSON. Markdown and JUnit always omit IDs, exact values, and hashes.
Verify a detailed JSON receipt by recomputing the comparison from the same two local bundles.
Use --scratch-dir to compare larger inputs using temporary files in an existing local directory.
For compare, exit 0 means equal and 1 means different bundles.
For verify, exit 0 means the receipt matches and 1 means it differs.
Either command exits 2 for invalid input or an operational error.
`

func main() { os.Exit(run(os.Args[1:], os.Stdout, os.Stderr)) }

func run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 1 {
		switch args[0] {
		case "help", "--help", "-h":
			return writeResult(stdout, stderr, usage)
		case "--version":
			return writeResult(stdout, stderr, version+"\n")
		}
	}
	if len(args) == 0 || (args[0] != "compare" && args[0] != "verify") {
		fmt.Fprint(stderr, usage)
		return 2
	}
	if len(args) == 2 && (args[1] == "--help" || args[1] == "-h") {
		return writeResult(stdout, stderr, usage)
	}
	command := args[0]
	options := flag.NewFlagSet(command, flag.ContinueOnError)
	options.SetOutput(stderr)
	options.Usage = func() { fmt.Fprint(stderr, usage) }
	baseline := options.String("baseline", "", "path to baseline manifest")
	candidate := options.String("candidate", "", "path to candidate manifest")
	scratchDir := options.String("scratch-dir", "", "existing directory for temporary sorted runs")
	var format, reportPath string
	var countsOnly bool
	if command == "verify" {
		options.StringVar(&reportPath, "report", "", "path to saved JSON receipt")
	} else {
		options.StringVar(&format, "format", "text", "report format (text, json, markdown or junit)")
		options.BoolVar(&countsOnly, "counts-only", false, "write aggregate sharing summary as JSON")
	}
	if err := options.Parse(args[1:]); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if *baseline == "" || *candidate == "" || options.NArg() != 0 {
		fmt.Fprintln(stderr, "error: provide --baseline and --candidate with no positional arguments")
		return 2
	}
	if command == "verify" {
		if reportPath == "" {
			fmt.Fprintln(stderr, "error: provide --report with the path to a saved JSON receipt")
			return 2
		}
		return verify(reportPath, *baseline, *candidate, *scratchDir, stdout, stderr)
	}
	if countsOnly {
		formatSet := false
		options.Visit(func(option *flag.Flag) {
			if option.Name == "format" {
				formatSet = true
			}
		})
		if !formatSet {
			format = "json"
		}
	}
	if format != "text" && format != "json" && format != "markdown" && format != "junit" {
		fmt.Fprintln(stderr, "error: --format must be text, json, markdown or junit")
		return 2
	}
	if countsOnly && format == "text" {
		fmt.Fprintln(stderr, "error: --counts-only requires JSON, Markdown or JUnit output")
		return 2
	}
	var report receipt.Report
	var err error
	if *scratchDir == "" {
		report, err = receipt.Compare(*baseline, *candidate)
	} else {
		report, err = receipt.CompareDisk(*baseline, *candidate, *scratchDir)
	}
	if err != nil {
		fmt.Fprintln(stderr, "error:", err)
		return 2
	}
	if format == "markdown" {
		err = writeMarkdown(stdout, report.SharingSummary())
	} else if format == "junit" {
		err = writeJUnit(stdout, report.SharingSummary())
	} else if format == "json" {
		encoder := json.NewEncoder(stdout)
		encoder.SetIndent("", "  ")
		if countsOnly {
			err = encoder.Encode(report.SharingSummary())
		} else {
			err = encoder.Encode(report)
		}
	} else {
		err = writeText(stdout, report)
	}
	if err != nil {
		fmt.Fprintln(stderr, "error writing report:", err)
		return 2
	}
	if report.State == "different" {
		return 1
	}
	return 0
}

func verify(reportPath, baseline, candidate, scratchDir string, stdout, stderr io.Writer) int {
	match, err := receipt.Verify(reportPath, baseline, candidate, scratchDir)
	if err != nil {
		fmt.Fprintln(stderr, "error:", err)
		return 2
	}
	if match {
		return writeResult(stdout, stderr, "Verified receipt.\n")
	}
	if code := writeResult(stdout, stderr, "Receipt differs.\n"); code != 0 {
		return code
	}
	return 1
}

func writeResult(stdout, stderr io.Writer, result string) int {
	if _, err := io.WriteString(stdout, result); err != nil {
		fmt.Fprintln(stderr, "error writing output:", err)
		return 2
	}
	return 0
}
