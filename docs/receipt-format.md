# Receipt format

Use `--format json` to write one UTF-8 JSON object to stdout. The receipt contains evidence about inputs read to completion. Successful and different results share schema version `1`.

| Field | Meaning |
| --- | --- |
| `schemaVersion` | Integer `1` |
| `state` | `equal` if every ID and exact count agrees, or `different` if any axis membership or count differs |
| `baseline`, `candidate` | Physical `rows` and `columns`, declared `orientation` and `field`, `tripletCount`, `duplicateTriplets`, `explicitZeros`, `nonzeroCount`, `semanticSha256`, and the SHA-256 of each original byte stream in `sources.matrix`, `sources.features`, and `sources.observations` |
| `axes.features`, `axes.observations` | `addedCount`, `removedCount`, two bounded samples of IDs, and `orderChanged` for the relative order of IDs common to both inputs |
| `changedCount` | Number of distinct ID pairs with different counts after duplicate coalescing |
| `changes` | First 20 count differences in UTF-8 order, with `featureId`, `observationId`, and decimal strings `baseline` and `candidate` |
| `changesTruncated` | Whether `changedCount` exceeds the number of listed changes |

The report treats missing nonzero records as `0` for purposes of sparse cell comparison. Axis differences report whether an ID itself is missing, including when the entire axis member is zero. `duplicateTriplets` counts each occurrence after a coordinate's first appearance. `explicitZeros` counts input records whose values are exactly zero. `nonzeroCount` counts distinct nonzero coordinates after coalescing. Axis samples each contain up to 20 IDs in UTF-8 order. JSON uses strings for exact counts so readers can preserve values outside JavaScript's safe-integer range.

## CI formats

Markdown and JUnit are aggregate views of the same comparison. Only detailed JSON supports replay. See [CI reports](ci-reports.md) for the assertion rules.

## Sharing summary

Use `compare --counts-only` to write the aggregate JSON summary to stdout. Save it with a distinct name, such as `handoff.summary.json`. The flag selects JSON automatically and also works with explicit `--format json`. It rejects `--format text`.

| Field | Meaning |
| --- | --- |
| `format` | String `counts-matrix-receipt-summary-v1` |
| `state` | Comparison result, `equal` or `different`, using the same rules as a detailed receipt |
| `baseline`, `candidate` | Physical `rows` and `columns`, declared `orientation` and `field`, and totals for `tripletCount`, `duplicateTriplets`, `explicitZeros`, and `nonzeroCount` |
| `axes.features`, `axes.observations` | `addedCount`, `removedCount`, and `orderChanged` for IDs common to both inputs |
| `changedCount` | Total number of different coordinate counts after duplicate coalescing |

The summary excludes sampled IDs, exact changed values, filenames, source checksums, and semantic digests. Dimensions, structural information, and small totals remain visible. Review these fields before sharing. `--counts-only` changes the output only. Comparison still uses the full local inputs and the usual scratch files when you pass `--scratch-dir`. Invalid input or operational errors produce diagnostics on stderr and no summary.

`verify` requires a detailed JSON receipt generated with `compare --format json`. It rejects the sharing summary with exit `2`.

## Verifying a saved receipt

Use `verify --report PATH --baseline BUNDLE --candidate BUNDLE` to recompute the entire v1 report locally, including original source hashes and exact count strings. Declare each bundle in its original baseline or candidate role. Either comparison engine produces the same verify result when both can read the inputs.

Verification ignores JSON whitespace outside strings, including changes in indentation and line endings. Keep the keys in the order emitted by `compare --format json` and preserve the text of each JSON value. Extra or duplicate properties and changed key order, number spelling, or string escapes cause a mismatch. A source byte change such as recompression also causes a mismatch even if the semantic hashes stay the same.

| Exit | Meaning |
| --- | --- |
| `0` | All saved evidence matches, including a report with `state` set to `different`. |
| `1` | The stored document is valid JSON and differs from the recomputed report. |
| `2` | Invalid arguments, a counts-only summary, malformed or unreadable saved JSON, invalid bundle inputs, or an operational error. |

The command accepts one regular UTF-8 JSON file up to 256 KiB, including formatting whitespace. On exit `0` or `1`, stdout contains only the verification result and omits IDs. Input and operational diagnostics go to stderr.

## Semantic SHA-256

The semantic digest uses SHA-256 over the canonical sequence below. Every list cardinality and every string byte length uses an unsigned 64-bit big-endian prefix. Write each string as its byte-length prefix followed by its UTF-8 bytes.

1. Write the string `counts-matrix-receipt-semantic-v1`.
2. Write the feature count and the complete list of feature IDs sorted by UTF-8 bytes.
3. Write the observation count and the complete list of observation IDs sorted by UTF-8 bytes.
4. Write the nonzero cell count. Then write one `(feature ID, observation ID, canonical decimal count)` string triple per nonzero cell, sorted first by feature ID and then observation ID.

Source hashes digest the matrix and each sidecar exactly as read on disk, including compression. Semantic comparison aligns the parsed labels and exact count values independently of the computed hash. The hash intentionally excludes source path, physical axis order, coordinate order, gzip metadata, additional feature columns, and the manifest's formatting.

## Input and resource limits

| Input | Limit |
| --- | --- |
| Manifest | 64 KiB UTF-8 JSON with precisely four unique properties |
| Saved receipt for `verify` | 256 KiB including formatting whitespace |
| Matrix file | 256 MiB on disk and after gzip decoding. With `--scratch-dir`, 1 GiB. |
| Each axis TSV | 64 MiB on disk and after gzip decoding |
| Matrix coordinates | 1,000,000 declared and actual raw triplets per bundle. With `--scratch-dir`, 10,000,000. |
| Each axis | 250,000 IDs, up to 256 UTF-8 bytes per ID |
| Line scanning | 16 KiB scanner buffer, including newline/terminator handling |
| Count tokens | 96 ASCII bytes, with real-field exponent within ±128 |

The program requires full stable axis labels. A blank sidecar can describe a dimension of zero. An optional first-line UTF-8 BOM is consumed, and the line ending is removed. Additional feature columns are ignored. Label strings are compared as written without numeric conversion, case folding, or Unicode normalization. Count tokens for `integer` use optional `+` or `-` followed by digits and must have a nonnegative numerical value. A `real` field may also use decimal/exponent notation and must represent exact nonnegative integers. Dense, symmetric, complex, and pattern matrices return exit `2`.

The default mode sorts nonzero cells in memory. Disk mode holds the axes in memory and writes private sorted batches to the directory you supply. Both modes compare the same exact keyed counts, preserve duplicate and explicit-zero evidence, and emit the same JSON receipt. [Disk usage, cleanup, and reproducible capacity checks](disk-backed.md)
