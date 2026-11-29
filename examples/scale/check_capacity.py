"""Replay a deterministic synthetic sparse comparison and verify its receipt."""

import argparse
import ctypes
from ctypes import wintypes
import hashlib
import json
from pathlib import Path
import platform
import statistics
import subprocess
from tempfile import TemporaryDirectory
from time import perf_counter


class ProcessCounters(ctypes.Structure):
    _fields_ = [
        ("size", wintypes.DWORD), ("page_faults", wintypes.DWORD),
        *[(label, ctypes.c_size_t) for label in (
            "peak_working_set", "working_set", "peak_paged_pool", "paged_pool",
            "peak_non_paged_pool", "non_paged_pool", "pagefile", "peak_pagefile",
        )],
    ]


COUNTS_PER_FEATURE = 100


def generate(root, triplets, reverse):
    extent = triplets // COUNTS_PER_FEATURE
    root.mkdir()
    keys = range(extent, 0, -1) if reverse else range(1, extent + 1)
    for prefix, name in (("F", "features.tsv"), ("O", "observations.tsv")):
        (root / name).write_text(
            "".join(f"{prefix}{key:06d}\n" for key in keys), encoding="ascii", newline="\n"
        )
    with (root / "matrix.mtx").open("w", encoding="ascii", newline="\n") as matrix:
        matrix.write(f"%%MatrixMarket matrix coordinate integer general\n{extent} {extent} {triplets}\n")
        indices = range(triplets - 1, -1, -1) if reverse else range(triplets)
        for i in indices:
            feature, position = divmod(i, COUNTS_PER_FEATURE)
            observation = (feature * 17 + position) % extent
            if reverse:
                row, column = extent - observation, extent - feature
            else:
                row, column = feature + 1, observation + 1
            matrix.write(f"{row} {column} {i % 503 + 2}\n")
    manifest = root / "bundle.json"
    orientation = "observation-by-feature" if reverse else "feature-by-observation"
    manifest.write_text(json.dumps({
        "matrix": "matrix.mtx", "features": "features.tsv",
        "observations": "observations.tsv", "orientation": orientation,
    }) + "\n", encoding="ascii", newline="\n")
    return manifest


def independent_digest(triplets):
    extent = triplets // COUNTS_PER_FEATURE
    digest = hashlib.sha256()

    def encoded(text):
        payload = text.encode("ascii")
        return len(payload).to_bytes(8, "big") + payload

    digest.update(encoded("counts-matrix-receipt-semantic-v1"))
    axes = [[encoded(f"{prefix}{index + 1:06d}") for index in range(extent)] for prefix in ("F", "O")]
    for axis in axes:
        digest.update(extent.to_bytes(8, "big"))
        for id_bytes in axis:
            digest.update(id_bytes)
    digest.update(triplets.to_bytes(8, "big"))
    counts = [encoded(str(i + 2)) for i in range(503)]
    for feature in range(extent):
        physical_start = feature * COUNTS_PER_FEATURE
        offset = feature * 17 % extent
        entries = sorted(((offset + pos) % extent, pos) for pos in range(COUNTS_PER_FEATURE))
        for observation, offset_in_feature in entries:
            count = counts[(physical_start + offset_in_feature) % 503]
            digest.update(axes[0][feature] + axes[1][observation] + count)
    return digest.hexdigest()


def sha256_file(path):
    with path.open("rb") as stream:
        return hashlib.file_digest(stream, "sha256").hexdigest()


def peak_working_set(child):
    if platform.system() != "Windows":
        return None
    counters = ProcessCounters()
    counters.size = ctypes.sizeof(counters)
    sample = ctypes.WinDLL("psapi").GetProcessMemoryInfo
    sample.argtypes = [wintypes.HANDLE, ctypes.POINTER(ProcessCounters), wintypes.DWORD]
    sample.restype = wintypes.BOOL
    if not sample(wintypes.HANDLE(int(child._handle)), ctypes.byref(counters), counters.size):
        return None
    return round(counters.peak_working_set / 1024**2, 1)


def invoke(exe, baseline, candidate, scratch):
    args = [str(exe), "compare", "--baseline", str(baseline), "--candidate", str(candidate), "--format", "json"]
    if scratch is not None:
        args.extend(("--scratch-dir", str(scratch)))
    start = perf_counter()
    with subprocess.Popen(args, stdout=subprocess.PIPE, stderr=subprocess.PIPE) as child:
        try:
            stdout, stderr = child.communicate(timeout=300)
        except subprocess.TimeoutExpired:
            child.kill()
            child.communicate()
            raise
        elapsed = round(perf_counter() - start, 3)
        memory = peak_working_set(child)
    return child.returncode, stdout, stderr, elapsed, memory


def compare(exe, triplets, repetitions, mode):
    with TemporaryDirectory(prefix="counts-matrix-scale-") as path:
        root = Path(path)
        baseline = generate(root / "baseline", triplets, False)
        candidate = generate(root / "candidate", triplets, True)
        scratch = root / "scratch"
        scratch.mkdir()
        expected_digest = independent_digest(triplets)
        files = {"matrix": "matrix.mtx", "features": "features.tsv", "observations": "observations.tsv"}
        expected_sources = {
            side: {key: {"sha256": sha256_file(root / side / name)} for key, name in files.items()}
            for side in ("baseline", "candidate")
        }
        records = []
        for _ in range(repetitions):
            code, stdout, stderr, seconds, memory = invoke(exe, baseline, candidate, scratch if mode == "disk" else None)
            if code != 0 or stderr:
                raise RuntimeError(f"comparison returned {code}: {stderr.decode(errors='replace')}")
            report = json.loads(stdout)
            if report["state"] != "equal" or report["changedCount"] != 0:
                raise RuntimeError("equivalent bundles did not compare equal")
            for side in ("baseline", "candidate"):
                summary = report[side]
                if (summary["nonzeroCount"] != triplets or summary["semanticSha256"] != expected_digest
                        or summary["sources"] != expected_sources[side]):
                    raise RuntimeError(f"wrong counts, semantic digest, or source hashes for {side}")
            if not all(report["axes"][axis]["orderChanged"] for axis in ("features", "observations")):
                raise RuntimeError("expected both axes to have changed order")
            if any(scratch.iterdir()):
                raise RuntimeError("temporary scratch files were left behind")
            records.append({"seconds": seconds, "peak_working_set_mib": memory})
        peak = [run["peak_working_set_mib"] for run in records if run["peak_working_set_mib"] is not None]
        return {
            "mode": mode, "triplets_per_input": triplets, "axis_labels_per_input_axis": triplets // COUNTS_PER_FEATURE,
            "semantic_sha256": expected_digest, "runs": records,
            "median_seconds": statistics.median(run["seconds"] for run in records),
            "max_peak_working_set_mib": max(peak) if peak else None,
        }


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("executable", type=Path)
    parser.add_argument("--triplets", type=int, choices=(100_000, 1_000_000, 10_000_000), default=100_000)
    parser.add_argument("--mode", choices=("memory", "disk"), default="disk")
    parser.add_argument("--repeat", type=int, choices=range(1, 11), default=1)
    args = parser.parse_args()
    exe = args.executable.resolve(strict=True)
    report = {
        "tool_version": subprocess.check_output([str(exe), "--version"], text=True).strip(),
        "binary_sha256": sha256_file(exe),
        "host_os": platform.system(), "architecture": platform.machine(),
        **compare(exe, args.triplets, args.repeat, args.mode),
    }
    print(json.dumps(report, indent=2))


if __name__ == "__main__":
    main()
