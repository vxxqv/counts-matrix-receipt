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
  counts-matrix-receipt compare --baseline bundle.json --candidate bundle.json [--format text|json]
  counts-matrix-receipt --help
  counts-matrix-receipt --version

Compare two local Matrix Market count bundles by their literal feature and observation IDs.
Exit 0 means equal, 1 means differences, and 2 means invalid input or an operational error.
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
	if len(args) == 0 || args[0] != "compare" {
		fmt.Fprint(stderr, usage)
		return 2
	}
	if len(args) == 2 && (args[1] == "--help" || args[1] == "-h") {
		return writeResult(stdout, stderr, usage)
	}
	options := flag.NewFlagSet("compare", flag.ContinueOnError)
	options.SetOutput(stderr)
	options.Usage = func() { fmt.Fprint(stderr, usage) }
	baseline := options.String("baseline", "", "path to baseline manifest")
	candidate := options.String("candidate", "", "path to candidate manifest")
	format := options.String("format", "text", "report format (text or json)")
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
	if *format != "text" && *format != "json" {
		fmt.Fprintln(stderr, "error: --format must be text or json")
		return 2
	}
	report, err := receipt.Compare(*baseline, *candidate)
	if err != nil {
		fmt.Fprintln(stderr, "error:", err)
		return 2
	}
	if *format == "json" {
		encoder := json.NewEncoder(stdout)
		encoder.SetIndent("", "  ")
		err = encoder.Encode(report)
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

func writeResult(stdout, stderr io.Writer, result string) int {
	if _, err := io.WriteString(stdout, result); err != nil {
		fmt.Fprintln(stderr, "error writing output:", err)
		return 2
	}
	return 0
}
