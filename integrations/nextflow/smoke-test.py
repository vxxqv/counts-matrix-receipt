"""Replay release fixtures through the local Nextflow example."""

import argparse
import json
from pathlib import Path
import re
import shutil
import subprocess
import tempfile


INTEGRATION = Path(__file__).resolve().parent
EXAMPLES = INTEGRATION.parents[1] / "examples"


def make_bundle(name, folder):
    folder.mkdir()
    manifest = EXAMPLES / "handoff" / f"{name}.json"
    data = json.loads(manifest.read_text(encoding="utf-8"))
    shutil.copyfile(manifest, folder / "bundle.json")
    for key in ("matrix", "features", "observations"):
        shutil.copyfile(manifest.parent / data[key], folder / data[key])
    return folder


def expected_summary(detail):
    bundle_fields = (
        "orientation", "rows", "columns", "field", "tripletCount",
        "duplicateTriplets", "explicitZeros", "nonzeroCount",
    )
    axis_fields = ("addedCount", "removedCount", "orderChanged")
    return {
        "format": "counts-matrix-receipt-summary-v1",
        "state": detail["state"],
        "baseline": {key: detail["baseline"][key] for key in bundle_fields},
        "candidate": {key: detail["candidate"][key] for key in bundle_fields},
        "axes": {
            axis: {key: detail["axes"][axis][key] for key in axis_fields}
            for axis in ("features", "observations")
        },
        "changedCount": detail["changedCount"],
    }


def run_case(root, cli, base, candidate, name, mode, options):
    case = f"{mode} {name}"
    if options.task_only:
        output = root / case
        output.mkdir()
        shutil.copy2(cli, output / "receipt-cli")
        shutil.copytree(base, output / "baseline-bundle")
        shutil.copytree(candidate, output / "candidate-bundle")
        shutil.copyfile(INTEGRATION / "compare.sh", output / "compare.sh")
        cmd = [options.bash, "compare.sh"]
        if mode == "counts-only":
            cmd.append(mode)
        cwd = output
    else:
        output = root / f"published {case}"
        cmd = [
            options.nextflow, "run", str(INTEGRATION / "main.nf"),
            "-work-dir", str(root / f"work {case}"), "-output-dir", str(output),
            "--cli", str(cli), "--baseline", str(base), "--candidate", str(candidate),
        ]
        if mode == "counts-only":
            cmd.extend(("--receipt_mode", mode))
        cwd = root

    done = subprocess.run(cmd, cwd=cwd, capture_output=True, text=True, timeout=120, check=False)
    combined = f"{done.stdout}\n{done.stderr}"
    if name == "invalid":
        assert done.returncode != 0, combined
        if options.task_only:
            assert done.returncode == 2, combined
        else:
            assert re.search(r"error exit status \(2\)|Command exit status:\s+2\b", combined), combined
        assert "candidate:" in combined, combined
        assert not (output / "receipt.json").exists()
        assert not (output / "receipt.status").exists()
        if options.task_only:
            assert not list(output.glob("receipt.*"))
            assert not any((output / "scratch").iterdir())
        return

    assert done.returncode == 0, combined
    assert (output / "receipt.status").read_text(encoding="utf-8").strip() == str(int(name == "drift"))
    expected = (EXAMPLES / "receipts" / f"{name}.json").read_bytes()
    actual = (output / "receipt.json").read_bytes()
    if mode == "counts-only":
        assert json.loads(actual) == expected_summary(json.loads(expected)), (
            f"{case}: summary fields or values differ from the expected aggregates"
        )
    else:
        assert actual == expected, f"{case}: receipt bytes differ from the checked-in example"
    if options.task_only:
        assert not any((output / "scratch").iterdir())


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--cli", type=Path, required=True, help="release v0.4.0 executable")
    parser.add_argument("--nextflow", default="nextflow", help="Nextflow launcher on PATH or by full path")
    parser.add_argument("--task-only", action="store_true", help="test the task command without Nextflow")
    parser.add_argument("--bash", default="bash", help="Bash executable used by --task-only")
    options = parser.parse_args()
    cli = options.cli.resolve(strict=True)
    with tempfile.TemporaryDirectory(prefix="counts-nextflow-") as temp:
        root = Path(temp)
        base = make_bundle("baseline", root / "reference with spaces")
        equal = make_bundle("equivalent", root / "reordered [candidate]")
        drift = make_bundle("drift", root / "changed candidate")
        invalid = make_bundle("drift", root / "damaged candidate")
        bad_manifest = invalid / "bundle.json"
        bad = json.loads(bad_manifest.read_text(encoding="utf-8"))
        bad["matrix"] = "missing.mtx"
        bad_manifest.write_text(json.dumps(bad), encoding="utf-8")
        for mode in ("detailed", "counts-only"):
            for name, candidate in (("equivalent", equal), ("drift", drift), ("invalid", invalid)):
                run_case(root, cli, base, candidate, name, mode, options)
    scope = "Task shell" if options.task_only else "Nextflow"
    print(f"{scope}: detailed and aggregate receipts match; invalid input fails without publishing.")


if __name__ == "__main__":
    main()
