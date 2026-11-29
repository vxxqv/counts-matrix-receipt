"""Validate a 10x public filtered Matrix Market export without downloading any reads."""

import argparse
import gzip
import hashlib
import json
from pathlib import Path
import subprocess
import tarfile

import numpy as np
from scipy import io, sparse


RELEASE_MD5 = "0bb2f675b59c3d208200aea57a31044b"
ARCHIVE_SHA256 = "9beae9e7852b2514b4449ecdc5d5a762445289dcfbe5ddb70a44866380b673ce"
BEFORE = {"matrix": "matrix.mtx.gz", "features": "features.tsv.gz", "observations": "barcodes.tsv.gz"}
AFTER = {"matrix": "matrix.mtx", "features": "features.tsv", "observations": "barcodes.tsv"}


def digest_file(path, algorithm="sha256"):
    with path.open("rb") as stream:
        return hashlib.file_digest(stream, algorithm).hexdigest()


def extract(archive, output):
    if digest_file(archive, "md5") != RELEASE_MD5 or digest_file(archive) != ARCHIVE_SHA256:
        raise ValueError("The downloaded 10x matrix archive does not match its published checksum")
    output.mkdir()
    with tarfile.open(archive, "r:gz") as zipped:
        for child in BEFORE.values():
            member = zipped.getmember("filtered_feature_bc_matrix/" + child)
            if not member.isfile() or member.size > 20_000_000:
                raise ValueError("Unexpected processed-matrix archive member")
            with zipped.extractfile(member) as stream, (output / child).open("wb") as out:
                while buffer := stream.read(1024 * 1024):
                    out.write(buffer)


def manifest(directory, names, orientation):
    path = directory / "bundle.json"
    with path.open("x", encoding="ascii") as stream:
        json.dump({**names, "orientation": orientation}, stream)
    return path


def read_labels(path):
    opener = gzip.open if path.suffix == ".gz" else open
    with opener(path, "rt", encoding="utf-8") as source:
        return [line.rstrip("\r\n").split("\t", 1)[0] for line in source]


def read_canonical(directory, keys, transpose=False):
    features = read_labels(directory / keys["features"])
    observations = read_labels(directory / keys["observations"])
    if len(set(features)) != len(features) or len(set(observations)) != len(observations):
        raise ValueError("Duplicate axis labels in the public replay")
    feature_order = sorted(range(len(features)), key=lambda i: features[i].encode("utf-8"))
    observation_order = sorted(range(len(observations)), key=lambda i: observations[i].encode("utf-8"))
    matrix = sparse.csr_matrix(io.mmread(directory / keys["matrix"]))
    if transpose:
        matrix = matrix.T.tocsr()
    if matrix.shape != (len(features), len(observations)):
        raise ValueError("The Matrix Market dimensions do not match its label files")
    if not np.all(np.isfinite(matrix.data) & (matrix.data >= 0) & (matrix.data < 2**53)
                  & (np.floor(matrix.data) == matrix.data)):
        raise ValueError("The public replay expects small nonnegative integers")
    matrix = matrix[feature_order, :][:, observation_order].astype(np.int64)
    matrix.eliminate_zeros()
    matrix.sort_indices()
    return [features[i] for i in feature_order], [observations[i] for i in observation_order], matrix


def canonical_digest(features, observations, matrix):
    digest = hashlib.sha256()

    def string(value):
        data = str(value).encode("utf-8")
        return len(data).to_bytes(8, "big") + data

    digest.update(string("counts-matrix-receipt-semantic-v1"))
    feature_bytes = list(map(string, features))
    observation_bytes = list(map(string, observations))
    for axis in (feature_bytes, observation_bytes):
        digest.update(len(axis).to_bytes(8, "big"))
        for value in axis:
            digest.update(value)
    digest.update(int(matrix.nnz).to_bytes(8, "big"))
    encoded_counts = {int(count): string(int(count)) for count in np.unique(matrix.data)}
    for row, feature in enumerate(feature_bytes):
        for ptr in range(matrix.indptr[row], matrix.indptr[row + 1]):
            digest.update(feature + observation_bytes[matrix.indices[ptr]] + encoded_counts[matrix.data[ptr]])
    return digest.hexdigest()


def check(root, archive, cli, rscript):
    before, after, scratch = (root / name for name in ("before", "after", "scratch"))
    extract(archive, before)
    r_example = str(Path(__file__).resolve().with_name("reexport.R"))
    r_summary = subprocess.check_output([rscript, "--vanilla", r_example, str(before), str(after)], text=True).strip().splitlines()[-1]
    scratch.mkdir()
    baseline = manifest(before, BEFORE, "feature-by-observation")
    candidate = manifest(after, AFTER, "observation-by-feature")
    compare = [cli, "compare", "--baseline", baseline, "--candidate", candidate, "--format", "json"]
    default = subprocess.run(compare, capture_output=True, timeout=60)
    if default.returncode != 2 or default.stdout or b"invalid triplet count" not in default.stderr:
        raise ValueError(f"Expected an above-limit diagnostic in the default mode: {default.stderr!r}")
    result = subprocess.run([*compare, "--scratch-dir", scratch], capture_output=True, timeout=180, check=True)
    if result.stderr or any(scratch.iterdir()):
        raise ValueError("Diagnostics or temporary files remained after an equal comparison")
    report = json.loads(result.stdout)
    before_f, before_o, before_m = read_canonical(before, BEFORE)
    after_f, after_o, after_m = read_canonical(after, AFTER, transpose=True)
    if before_f != after_f or before_o != after_o or (before_m != after_m).nnz:
        raise ValueError("Independent SciPy check found a difference in the keyed counts")
    expected = canonical_digest(before_f, before_o, before_m)
    if report["state"] != "equal" or report["changedCount"] != 0:
        raise ValueError("The released CLI did not confirm the equal public handoff")
    for side, directory, keys in (("baseline", before, BEFORE), ("candidate", after, AFTER)):
        summary = report[side]
        if summary["semanticSha256"] != expected or summary["nonzeroCount"] != before_m.nnz:
            raise ValueError(f"Unexpected {side} semantic receipt")
        for role, file in keys.items():
            if summary["sources"][role]["sha256"] != digest_file(directory / file):
                raise ValueError(f"Unexpected {side} {role} source hash")
    if not all(report["axes"][axis]["orderChanged"] for axis in ("features", "observations")):
        raise ValueError("The CLI missed the explicit axis reordering")
    return {"archive_sha256": digest_file(archive), "r_versions_and_shape": r_summary,
            "feature_ids": len(before_f), "observation_ids": len(before_o), "nonzero_count": before_m.nnz,
            "semantic_sha256": expected, "changed_count": report["changedCount"],
            "shipped_cli_sha256": digest_file(Path(cli)), "default_mode_exit": default.returncode,
            "disk_mode_exit": result.returncode}


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--root", type=Path, required=True)
    parser.add_argument("--archive", type=Path, required=True)
    parser.add_argument("--cli", required=True)
    parser.add_argument("--rscript", required=True)
    args = parser.parse_args()
    args.root.mkdir()
    print(json.dumps(check(args.root, args.archive, args.cli, args.rscript), indent=2))
