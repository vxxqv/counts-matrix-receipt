# Compare a larger export using temporary disk space

Choose an existing local folder with space for temporary files. On a shared system, use a private folder on approved storage because files contain exact counts and references to sorted axis positions.

```sh
mkdir -p ./scratch
counts-matrix-receipt compare --baseline baseline/bundle.json --candidate candidate/bundle.json --scratch-dir ./scratch --format json
```

On Windows, run `New-Item -ItemType Directory -Path .\scratch` before invoking the command with the same flag. The program creates and removes a uniquely named subdirectory for each invocation, including handled failures. After a process kill or a machine shutdown, check for leftover `counts-matrix-receipt-*` subdirectories under the location you supplied.

The disk path sorts batches of up to 64,000 raw triplets and merges up to 16 runs at once. It compares the resulting streams by feature and observation ID, coalesces duplicates with exact integers, and hashes the same representation as the standard mode. Axis labels and their ranks still use memory. The matrix limits are 10 million raw triplets and 1 GiB each, measured both on disk and after gzip decoding. Scratch usage varies with count magnitude and duplication. Allow several GiB for inputs near the bound, especially wide count values.

## Reproduce the capacity check

Use Python 3.11 or later. The script generates and removes its own plain Matrix Market bundles in the system temporary location. It reverses both axes, transposes the candidate, reverses its body order, and verifies the semantic digest and each original file hash independently through Python. Generation and verification outside the executable are excluded from the timing.

```sh
python examples/scale/check_capacity.py /path/to/counts-matrix-receipt --mode disk --triplets 100000 --repeat 1
```

Use `--triplets 1000000` for direct comparison with `--mode memory`. `--triplets 10000000` exercises the disk limit. Peak working set is recorded on Windows when the operating system reports it. The script emits JSON to standard output.

## Measured capacity on one Windows system

These results used an AMD Ryzen 7 5800U machine with local NTFS storage. Time is the median of three CLI runs on the same synthetic pair. Memory is the highest observed peak working set. The exact digest agreed in all runs.

| Version and mode | Triplets in each input | Median time | Peak working set |
| --- | ---: | ---: | ---: |
| 0.1.0, memory | 1,000,000 | 2.86 s | 307.1 MiB |
| 0.2.0 release candidate, disk | 1,000,000 | 2.75 s | 65.2 MiB |
| 0.2.0 release candidate, disk | 10,000,000 | 40.22 s | 71.9 MiB |
| Published 0.2.0 Windows binary, disk | 10,000,000 | 46.01 s | 105.5 MiB |

The benchmark uses small integer counts and 100 observations per feature. Disk, memory, and runtime will vary with the storage device, machine, and input structure.

The released binary also compared all 2,498,225 nonzero counts in a public 10x matrix against an R re-export. SciPy independently confirmed no changes after both axes were reordered and the matrix was transposed. [Reproduce the public re-export](../examples/public-handoff/README.md)
