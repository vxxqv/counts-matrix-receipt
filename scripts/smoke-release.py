"""Verify a staged archive and run the matching executable on this machine."""

import argparse
import hashlib
from pathlib import Path
import platform
import re
import subprocess
import tarfile
from tempfile import TemporaryDirectory
from zipfile import ZipFile


ROOT = Path(__file__).resolve().parents[1]


def smoke(archives, version):
    if not re.fullmatch(r"dev|v[0-9]+\.[0-9]+\.[0-9]+", version):
        raise ValueError("Version must be dev or vMAJOR.MINOR.PATCH")
    system = platform.system().lower()
    architecture = {"amd64": "amd64", "x86_64": "amd64", "arm64": "arm64", "aarch64": "arm64"}.get(platform.machine().lower())
    if system not in {"darwin", "linux", "windows"} or architecture is None:
        raise ValueError("This host does not match a released operating system and architecture")
    names = dict(line.split(maxsplit=1)[::-1] for line in (archives / "SHA256SUMS.txt").read_text("ascii").splitlines())
    extension = ".zip" if system == "windows" else ".tar.gz"
    bundle = archives / f"counts-matrix-receipt-{version}-{system}-{architecture}{extension}"
    with bundle.open("rb") as stream:
        if hashlib.file_digest(stream, "sha256").hexdigest() != names.get(bundle.name):
            raise ValueError(f"Archive checksum did not match: {bundle.name}")
    with TemporaryDirectory(prefix="counts-release-smoke-") as workdir:
        scratch = Path(workdir)
        executable = scratch / ("counts-matrix-receipt.exe" if system == "windows" else "counts-matrix-receipt")
        if system == "windows":
            with ZipFile(bundle) as zipped:
                executable.write_bytes(zipped.read(executable.name))
        else:
            with tarfile.open(bundle, "r:gz") as zipped:
                member = zipped.getmember(executable.name)
                if not member.isfile() or member.mode != 0o755:
                    raise ValueError("Expected the binary to be a regular executable archive member")
                with zipped.extractfile(member) as stream:
                    executable.write_bytes(stream.read())
                executable.chmod(0o755)
        actual_version = subprocess.check_output([executable, "--version"], text=True).strip()
        if actual_version != version:
            raise ValueError(f"Executable reported {actual_version}, expected {version}")
        handoff = ROOT / "examples" / "handoff"
        for case, expected_status in (("equivalent", 0), ("drift", 1)):
            args = [executable, "compare", "--baseline", handoff / "baseline.json", "--candidate",
                    handoff / f"{case}.json", "--scratch-dir", scratch, "--format", "json"]
            result = subprocess.run(args, capture_output=True, timeout=40)
            if result.returncode != expected_status:
                raise ValueError(f"{case} returned {result.returncode} instead of {expected_status}")
            saved = ROOT / "examples" / "receipts" / f"{case}.json"
            if result.stderr or result.stdout != saved.read_bytes():
                raise ValueError(f"{case} did not reproduce the saved receipt")
            verify = [executable, "verify", "--baseline", handoff / "baseline.json", "--candidate",
                      handoff / f"{case}.json", "--scratch-dir", scratch, "--report"]
            opposite = "drift" if case == "equivalent" else "equivalent"
            different = saved.with_name(f"{opposite}.json")
            for stored_report, status in ((saved, 0), (different, 1)):
                replay = subprocess.run([*verify, stored_report], capture_output=True, timeout=40)
                if replay.returncode != status or replay.stderr:
                    raise ValueError(f"{case} verification against {stored_report.name} did not return {status}")
            if case == "drift":
                summary = subprocess.run([*args, "--counts-only"], capture_output=True, timeout=40)
                expected = ROOT / "site" / "examples" / "drift-summary.json"
                if summary.returncode != 1 or summary.stderr or summary.stdout != expected.read_bytes():
                    raise ValueError("The staged binary did not reproduce the counts-only summary")
                for mode, marker in (("markdown", b"coalescing**"), ("junit", b'failures="1"')):
                    check = subprocess.run([*args[:-1], mode], capture_output=True, timeout=40)
                    if check.returncode != 1 or check.stderr or marker not in check.stdout:
                        raise ValueError(f"Unexpected {mode} export from staged binary")
                summary_file = scratch / "handoff.summary.json"
                summary_file.write_bytes(summary.stdout)
                rejected = subprocess.run([*verify, summary_file], capture_output=True, timeout=40)
                if rejected.returncode != 2 or rejected.stdout or b"verify requires a detailed receipt" not in rejected.stderr:
                    raise ValueError("The staged binary treated the sharing summary as replay evidence")
                summary_file.unlink()
        if sorted(path.name for path in scratch.iterdir()) != [executable.name]:
            raise ValueError("The comparator left temporary files behind")
    print(f"{bundle.name} passed native comparison and verification checks")


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--archives", type=Path, required=True)
    parser.add_argument("--version", required=True)
    options = parser.parse_args()
    smoke(options.archives.resolve(), options.version)
