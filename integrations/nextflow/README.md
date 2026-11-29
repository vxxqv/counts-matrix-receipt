# Compare exported count bundles in Nextflow

Run this standalone DSL2 example after two tools export paired Matrix Market bundles. Each bundle is a local directory containing `bundle.json` and its matrix, feature IDs, and observation IDs. Use paths in the manifest relative to that directory. [Bundle contract](../../docs/receipt-format.md)

On Linux or macOS, use Nextflow 26.10.7, Java 21, and Bash. The task checks for Counts Matrix Receipt `v0.4.0`, released from source commit `09ca640d88c4c88b8b61c2d61572d60c3268ad4d`. Choose the executable for the machine running the task. [Nextflow 26.10.7](https://github.com/nextflow-io/nextflow/releases/tag/v26.10.7) · [Counts Matrix Receipt v0.4.0](https://github.com/vxxqv/counts-matrix-receipt/releases/tag/v0.4.0)

## Download the Linux x86-64 release

The commands below use the GitHub CLI and a fresh directory. Use the matching asset and checksum from the same release for a different platform.

```sh
asset=counts-matrix-receipt-v0.4.0-linux-amd64.tar.gz
mkdir -p build/counts-release
gh release download v0.4.0 --repo vxxqv/counts-matrix-receipt \
  --pattern "$asset" --dir build/counts-release
(
  cd build/counts-release
  printf '%s  %s\n' 'c46aa598be215a87bd8770c8526bb3549f04ee5564fbe910ce077228137fc567' "$asset" | sha256sum -c - &&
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

The default `--receipt_mode detailed` retains source hashes and exact difference witnesses for local review and `verify`. For an aggregate result, add `--receipt_mode counts-only` and choose a fresh output directory. Both modes run the same comparison and publish the same filenames. The aggregate omits literal IDs, exact changed values, filenames, and hashes. Review its dimensions and totals before sharing, and keep detailed diagnostics in the task log local. [Summary fields and verification behavior](../../docs/receipt-format.md#sharing-summary)

| Comparator status | Task outcome |
| --- | --- |
| `0` | Publishes the equal receipt and writes `0` to `receipt.status`. |
| `1` | Publishes the difference receipt and writes `1` to `receipt.status`. Review it or branch on the status in a downstream process. |
| `2` | The process fails with status `2`. Nextflow reports the comparator diagnostic in the task log and publishes neither result file. |

## Test the example

The smoke test runs both receipt modes on equal and changed synthetic bundles. It checks the detailed receipt bytes, the complete aggregate fields and values, and the status files. A missing candidate matrix must fail without publication in either mode.

```sh
nextflow lint integrations/nextflow/main.nf
python3 integrations/nextflow/smoke-test.py \
  --cli "$PWD/build/counts-release/counts-matrix-receipt"
```

Pass `--task-only` to run the same comparisons through the Bash task directly. The default additionally exercises Nextflow staging, execution, and publication.

The GitHub Actions job runs the full smoke test on Linux x86-64 with checksum-verified releases of Nextflow 26.10.7, Temurin 21.0.13.1+2, and Counts Matrix Receipt v0.4.0. On Windows, run the full Nextflow check in WSL. [Workflow](../../.github/workflows/nextflow.yml) · [Nextflow platform requirements](https://docs.seqera.io/nextflow/install)
