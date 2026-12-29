# Changelog

## 0.5.0

- Send aggregate Markdown directly to a job summary.
- Export JUnit XML with separate assertions for features, observations and counts.
- Keep comparison exit codes and existing JSON formats unchanged.

## 0.4.1

- Publish optional totals from the Nextflow example while retaining the underlying comparison receipt and exit status.
- Make the matching native binary archive easier to choose from the project site.

## 0.4.0

- Add a counts-only comparison summary for sharing decisions, structural totals, and sizes of differences.
- Open the summary in the browser viewer without exposing identifiers, coordinates, or fingerprints.
- Verify the same exact detailed receipts and cross-check the new summary from staged binaries.

## 0.3.0

- Add `verify` to replay a saved JSON receipt against the original bundles. A matching receipt verifies successfully even when it records count differences.
- Document verification with both comparison engines and test edited receipts, exact counts, and source file changes.

## 0.2.0

- Add `--scratch-dir` to compare up to 10 million triplets per bundle with disk-backed sorting. The default comparison and receipt schema keep their existing behavior.
- Add tests for exact cross-run sums, order and transpose parity, scratch cleanup, and the disk-mode limit. Provide an independent synthetic capacity check with known source and semantic digests.

## 0.1.0

- Compare exact keyed Matrix Market counts, verify both axes, and report evidence for changes that leave all row and column totals equal.
