# Re-export a public 10x filtered count matrix

This example checks the published filtered Matrix Market export for 10x Genomics' PBMC 1k v3 dataset. The exercise uses only the processed count matrix and its two label files. R Matrix transposes the counts and reverses both ID orders. SciPy independently matches every keyed value and encodes the canonical digest from the original export. [Dataset and license](https://www.10xgenomics.com/datasets/1-k-pbm-cs-from-a-healthy-donor-v-3-chemistry-3-standard-3-0-0) · [Published matrix checksum](https://www.10xgenomics.com/analysis-guides/tutorial-navigating-10x-barcoded-bam-files)

The 10x file contains **33,538 feature IDs**, **1,222 observation IDs**, and **2,498,225 nonzero counts**. The default mode rejected it at the one-million-triplet limit. Disk mode returned `0`, recorded both order changes, and found zero changed counts. The source checksums identify each physical export separately. The independent semantic checksum matched both sides of the receipt. [Saved verification result](expected-0.2.0.json)

## Reproduce the comparison

Install Counts Matrix Receipt 0.2.0, Python 3.11 or later with NumPy and SciPy, and R with Matrix. The recorded run used R 4.6.1, Matrix 1.7.5, NumPy 2.5.0 and SciPy 1.17.1. From the repository root, download the original 10x file and choose a new output directory.

```sh
curl --fail --location --output pbmc_1k_v3_filtered_feature_bc_matrix.tar.gz https://cf.10xgenomics.com/samples/cell-exp/3.0.0/pbmc_1k_v3/pbmc_1k_v3_filtered_feature_bc_matrix.tar.gz
python examples/public-handoff/check_public.py \
  --archive pbmc_1k_v3_filtered_feature_bc_matrix.tar.gz \
  --root public-handoff-replay \
  --cli /path/to/counts-matrix-receipt \
  --rscript Rscript
```

On Windows, use the extracted `counts-matrix-receipt.exe`, and provide the path to `Rscript.exe` if it is outside your path. The script checks 10x's published MD5 and the saved SHA-256 before extracting the three expected files. It leaves the two processed bundles in the new directory for inspection. It does not fetch any sequencing reads. The downloaded data are distributed by 10x Genomics under CC BY 4.0 and are not included in this repository. [Exact executable release](https://github.com/vxxqv/counts-matrix-receipt/releases/tag/v0.2.0)
