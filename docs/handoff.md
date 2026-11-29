# Reproduce the SciPy and R handoff

The fixtures use anonymous IDs and synthetic integer counts. SciPy 1.17.1 wrote the original 3 × 5 COO matrix with eight triplets. One coordinate occurs twice and another stores zero explicitly. R 4.6.1 with Matrix 1.7.5 read the original and coalesced the duplicate. It then reordered both axes, transposed the matrix, discarded the stored zero, and wrote six triplets. R checked the entire matrix after undoing the transpose and reorder. [SciPy COO](https://docs.scipy.org/doc/scipy/reference/generated/scipy.sparse.coo_array.html) · [R Matrix input and output](https://stat.ethz.ch/R-manual/R-devel/library/Matrix/html/externalFormats.html)

The R writer drops dimension names. The script writes both axes as separate ordered sidecars and independently checks the candidate after reattaching them. This is the distinction between validating an `.mtx` file and conserving a labeled matrix. A [reported Scanpy sidecar issue](https://github.com/scverse/scanpy/issues/1916) shows an analogous manual transpose and label assignment in the wild. A [historical Scanpy label parsing failure](https://github.com/scverse/scanpy/issues/3909) was fixed by reading sidecar values as strings.

| Candidate | Verified result |
| --- | --- |
| `equivalent.json` | Reordering, transpose, duplicate recovery, and explicit zero removal preserve the ID-keyed counts and the semantic hash. |
| `drift.json` | Four counts change. Both complete keyed marginal vectors, shape, and nonzero count still match. |
| `swapped-labels.json` | The matrix bytes are identical to `equivalent.json`, but two exchanged observation labels change four counts by ID. |
| `integral-real.json` | SciPy's `real` field spelling preserves all the source counts exactly. |

Generate new test files with Python and SciPy, and with Rscript and the Matrix package. The checked-in fixtures are kept byte-for-byte so their source SHA-256 values remain verifiable across Git checkouts. R may write different line endings on a different platform. These can change the byte hashes while leaving the semantic result stable.

```sh
python examples/generate/write_baseline.py replay
Rscript --vanilla examples/generate/reexport.R replay
```

Copy the `examples/handoff/*.json` manifests into `replay` to point to the files produced by these commands. The generators take only the local output directory. R and SciPy are needed for regeneration only.

There is also a separate arithmetic boundary probe in the Python generator. It stores `9223372036854775807` and `1` as two triplets for one cell. Converting that raw COO fixture to a signed `int64` CSR matrix produced a negative value with SciPy 1.17.1. Counts Matrix Receipt's arbitrary-precision regression test obtains `9223372036854775808`. This fixture tests numerical bounds on synthetic data.
