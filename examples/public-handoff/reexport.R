args <- commandArgs(trailingOnly = TRUE)
if (length(args) != 2) stop("Supply the extracted baseline path and an unused candidate directory")
before <- args[[1]]
after <- args[[2]]
if (!dir.create(after, showWarnings = FALSE)) stop("Candidate output must be new")

library(Matrix)
features <- readLines(gzfile(file.path(before, "features.tsv.gz")), encoding = "UTF-8")
observations <- readLines(gzfile(file.path(before, "barcodes.tsv.gz")), encoding = "UTF-8")
counts <- readMM(gzfile(file.path(before, "matrix.mtx.gz")))
stopifnot(nrow(counts) == length(features), ncol(counts) == length(observations))
reoriented <- t(counts[rev(seq_len(nrow(counts))), rev(seq_len(ncol(counts)))])
writeMM(reoriented, file.path(after, "matrix.mtx"))
writeLines(rev(features), file.path(after, "features.tsv"), useBytes = TRUE)
writeLines(rev(observations), file.path(after, "barcodes.tsv"), useBytes = TRUE)
cat(as.character(getRversion()), as.character(packageVersion("Matrix")), nrow(counts), ncol(counts), nnzero(counts), "\n")
