# Stage native release archives

From a clean checkout, use Go 1.27.4 and Python 3.12 to build the x64 and ARM64 archives for Linux, macOS, and Windows. Give the command a new destination and the version you intend to stage.

```sh
python -B scripts/stage-release.py --version v0.3.0 --output dist
python -B scripts/smoke-release.py --archives dist --version v0.3.0
```

Use `dev` for an untagged test build. For a tagged release, set the top-level version in `CITATION.cff` before tagging and use the exact source checkout. The staging script checks that version, builds with cgo disabled, verifies the recorded binary platforms, checks archive contents, and records a SHA-256 for each file. The smoke script verifies the archive for the current host and checks both matching and mismatching saved receipts in disk mode. To compare archive bytes across builds, use the same source bytes and versions of Go, Python, and its compression library.

[Release staging](../.github/workflows/release-staging.yml) runs the build from tags and runs the packaged CLI on Linux, macOS, and Windows. It places the archives and checksums in the `native-release-archives` workflow artifact. Download the artifact only after the native replay jobs pass and confirm the workflow ran at the intended source revision before creating a release.
