# Compare exported count bundles in Nextflow

Run this standalone DSL2 example after two tools export paired Matrix Market bundles. Each bundle is a local directory containing `bundle.json` and its matrix, feature IDs, and observation IDs. Use paths in the manifest relative to that directory. [Bundle contract](../../docs/receipt-format.md)

On Linux or macOS, use Nextflow 26.10.7, Java 21, and Bash. The task checks for Counts Matrix Receipt `v0.2.0`, released from source commit `364e261432d8f677585624054e1778813d4a422d`. Choose the executable for the machine running the task. [Nextflow 26.10.7](https://github.com/nextflow-io/nextflow/releases/tag/v26.10.7) · [Counts Matrix Receipt v0.2.0](https://github.com/vxxqv/counts-matrix-receipt/releases/tag/v0.2.0)

## Download the Linux x86-64 release

The commands below use the GitHub CLI and a fresh directory. Use the matching asset and checksum from the same release for a different platform.

```sh
asset=counts-matrix-receipt-v0.2.0-linux-amd64.tar.gz
mkdir -p build/counts-release
gh release download v0.2.0 --repo vxxqv/counts-matrix-receipt \
  --pattern "$asset" --dir build/counts-release
(
  cd build/counts-release
  printf '%s  %s\n' '7d40d9300eb84e3363af7551cfb8516ac2b0ae778b688ebc9d8aab685a84f817' "$asset" | sha256sum -c - &&
    tar -xzf "$asset"
)
build/counts-release/counts-matrix-receipt --version
```

## Compare two exports

Run from the repository root and choose a new publication directory for each pair.

```sh
nextflow run integrations/nextflow/main.nf \
  --cli "$PWD/build/counts-release/counts-matrix-receipt" \
  --baseline "/path/to/reference export" \
  --candidate "/path/to/candidate export" \
  -output-dir build/counts-comparison
```

Nextflow stages the bundle directories and executable under fixed task names. The task uses a scratch directory inside its own work directory and publishes `receipt.json` and `receipt.status`. [Nextflow path inputs](https://docs.seqera.io/nextflow/process#input-files-path) · [Workflow outputs](https://docs.seqera.io/nextflow/workflow#workflow-outputs)

| Comparator status | Task outcome |
| --- | --- |
| `0` | Publishes the equal receipt and writes `0` to `receipt.status`. |
| `1` | Publishes the difference receipt and writes `1` to `receipt.status`. Review it or branch on the status in a downstream process. |
| `2` | The process fails with status `2`. Nextflow reports the comparator diagnostic in the task log and publishes neither result file. |

## Test the example

The smoke test creates three synthetic bundle pairs using the repository's checked-in fixtures. It verifies the exact JSON and status for equal and differing pairs and checks that a missing candidate matrix fails without publication.

```sh
nextflow lint integrations/nextflow/main.nf
python3 integrations/nextflow/smoke-test.py \
  --cli "$PWD/build/counts-release/counts-matrix-receipt"
```

Pass `--task-only` to run the same comparisons through the Bash task directly. The default additionally exercises Nextflow staging, execution, and publication.

The GitHub Actions job runs the full smoke test on Linux x86-64 with checksum-verified releases of Nextflow 26.10.7, Temurin 21.0.13.1+2, and Counts Matrix Receipt v0.2.0. On Windows, run the full Nextflow check in WSL. [Workflow](../../.github/workflows/nextflow.yml) · [Nextflow platform requirements](https://docs.seqera.io/nextflow/install)
