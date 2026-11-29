"""Write a synthetic feature-by-observation count bundle with SciPy."""

import argparse
from pathlib import Path

import numpy as np
import scipy
from scipy.io import mmread, mmwrite
from scipy.sparse import coo_array


parser = argparse.ArgumentParser(description=__doc__)
parser.add_argument("directory", type=Path)
args = parser.parse_args()
root = args.directory
root.mkdir(parents=True, exist_ok=True)

# Three features, five observations, one repeated coordinate and one explicit zero.
rows = [1, 0, 2, 0, 1, 0, 1, 0]
columns = [2, 1, 4, 3, 0, 1, 1, 0]
values = np.array([8, 2, 0, 3, 5, 4, 2, 1], dtype=np.int64)
baseline = coo_array((values, (rows, columns)), shape=(3, 5))
mmwrite(root / "baseline.mtx", baseline, field="integer", symmetry="general")
mmwrite(root / "force-real.mtx", baseline, field="real", symmetry="general")
for axis, labels in (
    ("features", ["001", "F-001", "F-empty"]),
    ("observations", ["O-B", "O-D", "O-C", "O-A", "O-empty"]),
):
    (root / f"baseline.{axis}.tsv").write_text(
        "\n".join(labels) + "\n", encoding="utf-8", newline="\n"
    )

reloaded = mmread(root / "baseline.mtx")
assert reloaded.nnz == 8
assert np.array_equal(reloaded.toarray(), [[1, 6, 0, 3, 0], [5, 2, 8, 0, 0], [0, 0, 0, 0, 0]])

# An independent edge case for exact accumulation at the signed 64-bit boundary.
big = coo_array((np.array([np.iinfo(np.int64).max, 1], dtype=np.int64), ([0, 0], [0, 0])))
mmwrite(root / "wide-sum.mtx", big, field="integer", symmetry="general")
print(f"SciPy {scipy.__version__} wrote eight COO records, including a duplicate and a zero.")
print(f"SciPy int64 CSR sum of the separate boundary fixture: {mmread(root / 'wide-sum.mtx').tocsr()[0, 0]}")
