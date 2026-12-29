# CI reports

Use Markdown to review a comparison in a job summary and JUnit XML to see which checks failed. Both formats use aggregate values only. Dimensions and small counts can still be sensitive. Inspect stderr separately because invalid inputs can produce diagnostics containing local paths.

## Example with intentional drift

Run from the repository root after building the binary. The two example matrices have identical marginal totals and four changed counts. Both commands return 1 and still write a report.

```sh
./counts-matrix-receipt compare --baseline examples/handoff/baseline.json --candidate examples/handoff/drift.json --format markdown > summary.md
./counts-matrix-receipt compare --baseline examples/handoff/baseline.json --candidate examples/handoff/drift.json --format junit > counts.xml
```

Switch to `equivalent.json` for a passing example with a reordered, transposed matrix.

## Reading the verdict

| JUnit test | Fails when |
| --- | --- |
| features | A feature ID was added or removed |
| observations | An observation ID was added or removed |
| counts | At least one coalesced coordinate differs |

Changes in order alone pass. A failed comparison exits 1 regardless of the number of failed assertions. An input or output error exits 2. Discard any output from that run, including files created by shell redirection. A replay requires a separate detailed JSON receipt.

## GitHub Actions

After building the binary on a Linux runner, append Markdown directly to the job summary. The shell preserves the comparison exit status.

```yaml
- name: Compare the exported matrix
  run: |
    ./counts-matrix-receipt compare \
      --baseline examples/handoff/baseline.json \
      --candidate examples/handoff/equivalent.json \
      --format markdown >> "$GITHUB_STEP_SUMMARY"
```

For JUnit, redirect to a fresh file with `--format junit > counts.xml` and configure your test viewer to read the XML even when the comparison reports drift. Keep a different file for each comparison.
