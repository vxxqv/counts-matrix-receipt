# Counts Matrix Receipt

[![CI](https://github.com/vxxqv/counts-matrix-receipt/actions/workflows/ci.yml/badge.svg?branch=main)](https://github.com/vxxqv/counts-matrix-receipt/actions/workflows/ci.yml) [![Versioned Zenodo archives](https://zenodo.org/badge/DOI/10.5281/zenodo.24661761.svg)](https://doi.org/10.5281/zenodo.24661761)

Verify that a sparse count matrix survived an export between tools. Compare two Matrix Market bundles by literal feature and observation IDs. An equivalent export may transpose the matrix, reorder either axis, and store the same counts in a different sparse representation. A changed count fails the check even when every row and column total still matches.

[Browser examples and quick start](https://vxxqv.github.io/counts-matrix-receipt/) · [Release downloads](https://github.com/vxxqv/counts-matrix-receipt/releases) · [v0.4.0 source archive](https://doi.org/10.5281/zenodo.24664507)

## Installation

Choose the Windows, macOS, or Linux build for your processor and verify its archive against the checksum manifest from the same release. The released binary runs from the extracted folder. [Choose and verify a download](https://vxxqv.github.io/counts-matrix-receipt/#guide)

With Go 1.24 or newer, build from this checkout. The program has no third-party runtime dependencies.

```sh
go build -o counts-matrix-receipt ./cmd/counts-matrix-receipt
```

Use `-o counts-matrix-receipt.exe` and `./counts-matrix-receipt.exe` on Windows.

## Usage

Run the example from the repository root. SciPy wrote the baseline, and R Matrix wrote the candidate after transposing and reordering both axes.

```sh
./counts-matrix-receipt compare --baseline examples/handoff/baseline.json --candidate examples/handoff/equivalent.json
```

The test finds zero changed counts. The two semantic hashes match, and the text receipt reports both reordered axes and the changed sparse layout. [Worked handoff](docs/handoff.md) · [Saved receipt](examples/receipts/equivalent.json)

Replace the candidate path with `examples/handoff/drift.json` for an export with four different counts, identical keyed marginal totals, and identical nonzero count. For instance, feature `001` and observation `O-D` went from `6` to `5`. [Drift receipt](examples/receipts/drift.json)

Use `--format json` to save machine-readable evidence. The command returns `0` for equal bundles, `1` for valid bundles with differences, and `2` for invalid input or I/O errors. On `2`, input diagnostics are written to stderr instead of emitting a success or difference receipt. [JSON contract](docs/receipt-format.md)

### Verify a saved receipt

Build from this checkout and check the saved drift receipt against its original bundles.

```sh
./counts-matrix-receipt verify --report examples/receipts/drift.json --baseline examples/handoff/baseline.json --candidate examples/handoff/drift.json
```

The command prints `Verified receipt.` and exits `0` because the saved four differences are reproduced. It exits `1` if a valid JSON file differs from the recomputed receipt, or `2` for invalid input or operational errors. Add `--scratch-dir` to verify larger bundles with the same disk-backed engine used by `compare`. [Matching rules and size limit](docs/receipt-format.md#verifying-a-saved-receipt)

### Export an aggregate summary

```bash
./counts-matrix-receipt compare --baseline examples/handoff/baseline.json --candidate examples/handoff/drift.json --counts-only > handoff.summary.json
```

The summary retains the comparison state, axis totals and reorder flags, matrix dimensions, sparse layout totals, and the total number of changed counts. It omits literal IDs, exact changed values, filenames, and hashes. Review the aggregate figures before sharing. Keep a separate detailed JSON receipt and the input bundles for `verify`. [Summary fields and exit behavior](docs/receipt-format.md#sharing-summary)

## Review comparisons in CI

Use `--format markdown` for a job summary or `--format junit` for three independent checks on feature IDs, observation IDs and counts. Both formats omit identifiers, individual values and fingerprints. [Worked example and CI setup](docs/ci-reports.md)

## Input bundles

Each input manifest identifies the matrix and the two ordered, headerless sidecars. Relative paths resolve from that manifest's directory.

```json
{
  "matrix": "matrix.mtx.gz",
  "features": "features.tsv.gz",
  "observations": "barcodes.tsv.gz",
  "orientation": "feature-by-observation"
}
```

- Use `observation-by-feature` when the matrix rows are observations. Declare each bundle's orientation even if the matrix is square.
- The feature sidecar uses its first TSV field for the literal ID. The observation sidecar uses one ID per line. UTF-8 IDs, including `001` and `1`, are distinct. Each axis must have an exact match to its matrix dimension and its own unique IDs. Empty or duplicate labels fail validation.
- Accept general coordinate Matrix Market with an `integer` field or an integral `real` field. Counts are nonnegative and parsed without floating-point conversion. Repeated coordinates are summed exactly. Explicit zeros are equivalent to implicit zeros, while all-zero features and observations remain part of the axes. [Matrix Market format](https://math.nist.gov/MatrixMarket/formats.html) · [10x feature-barcode MEX layout](https://www.10xgenomics.com/support/software/cell-ranger/latest/analysis/outputs/cr-outputs-mex-matrices)
- Plain and gzip-compressed inputs are supported. The source hashes identify the original bytes, so recompressing an export may change its source hash while preserving the semantic hash.

The default in-memory mode accepts up to **1,000,000 triplet records** per bundle. Pass `--scratch-dir` with an existing local directory to compare up to **10,000,000 triplet records** per bundle using disk-backed sorting. Both modes have the same 250,000-ID limit per axis and produce the same receipt for the same inputs. [Disk-backed quick start and measured capacity](docs/disk-backed.md) · [Input limits](docs/receipt-format.md#input-and-resource-limits)

To retain a detailed or aggregate receipt for each valid comparison in a workflow, run the [standalone Nextflow example](integrations/nextflow/README.md).

For established count-label errors or values rounded by an earlier exporter, keep the original source bundle for an independent comparison.

## Project scope

Counts Matrix Receipt checks explicit sparse counts and both complete axis ID sets. It complements tools for typed observation metadata and flat result tables. A receipt describes the supplied exports. Its exact guarantee applies to serialized count values and the label assignments declared by each bundle.

Run `go test ./...` to verify the parser, comparisons, source hashes, sample receipts, and CLI exit codes. [MIT license](LICENSE)
