params {
    cli: Path
    baseline: Path
    candidate: Path
}

process COMPARE_COUNTS {
    cache false

    input:
    path cli, stageAs: 'receipt-cli'
    path baseline, stageAs: 'baseline-bundle'
    path candidate, stageAs: 'candidate-bundle'
    path entrypoint, stageAs: 'compare.sh'

    output:
    tuple path('receipt.json'), path('receipt.status')

    script:
    'bash compare.sh'
}

workflow {
    main:
    if (!params.cli.isFile()) {
        error '--cli must point to the released executable'
    }
    if (!params.baseline.isDirectory() || !params.candidate.isDirectory()) {
        error '--baseline and --candidate must point to bundle directories'
    }
    entrypoint = projectDir.resolve('compare.sh')
    receipts = COMPARE_COUNTS(params.cli, params.baseline, params.candidate, entrypoint)

    publish:
    comparison = receipts
}

output {
    comparison {
        path '.'
        mode 'copy'
        overwrite false
    }
}
