# Re-export the synthetic fixture with Matrix::writeMM after transpose and reorder.
args <- commandArgs(trailingOnly = TRUE)
stopifnot(length(args) == 1L)
root <- args[[1]]
suppressPackageStartupMessages(library(Matrix))

feature_ids <- readLines(file.path(root, "baseline.features.tsv"), encoding = "UTF-8")
observation_ids <- readLines(file.path(root, "baseline.observations.tsv"), encoding = "UTF-8")
baseline <- methods::as(readMM(file.path(root, "baseline.mtx")), "CsparseMatrix")
dimnames(baseline) <- list(feature_ids, observation_ids)
expected <- matrix(c(1, 6, 0, 3, 0, 5, 2, 8, 0, 0, 0, 0, 0, 0, 0), 3, byrow = TRUE)
stopifnot(identical(unname(as.matrix(baseline)), expected))

next_features <- c("F-001", "F-empty", "001")
next_observations <- c("O-A", "O-C", "O-empty", "O-B", "O-D")
export_reordered <- function(value, name) {
    reordered <- drop0(t(value[next_features, next_observations]))
    target <- file.path(root, name)
    invisible(writeMM(reordered, target))
    reloaded <- readMM(target)
    stopifnot(all(vapply(dimnames(reloaded), is.null, logical(1))))
    dimnames(reloaded) <- list(next_observations, next_features)
    restored <- t(reloaded)[feature_ids, observation_ids]
    stopifnot(identical(as.matrix(restored), as.matrix(value)))
}

export_reordered(baseline, "reordered-transpose.mtx")
writeLines(next_features, file.path(root, "candidate.features.tsv"), useBytes = TRUE)
writeLines(next_observations, file.path(root, "candidate.observations.tsv"), useBytes = TRUE)

# The four altered cells cancel in each affected row and column.
changed <- baseline
changed["001", "O-D"] <- changed["001", "O-D"] - 1
changed["001", "O-B"] <- changed["001", "O-B"] + 1
changed["F-001", "O-D"] <- changed["F-001", "O-D"] + 1
changed["F-001", "O-B"] <- changed["F-001", "O-B"] - 1
stopifnot(identical(rowSums(baseline), rowSums(changed)))
stopifnot(identical(colSums(baseline), colSums(changed)))
stopifnot(nnzero(baseline) == nnzero(changed))
stopifnot(sum(as.matrix(baseline) != as.matrix(changed)) == 4)
export_reordered(changed, "equal-marginal-drift.mtx")

swapped <- next_observations
swapped[c(1, 2)] <- swapped[c(2, 1)]
writeLines(swapped, file.path(root, "swapped.observations.tsv"), useBytes = TRUE)
cat("Matrix", as.character(packageVersion("Matrix")), "verified both exports after alignment.\n")
