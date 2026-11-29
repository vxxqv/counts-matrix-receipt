params {
    cli: Path
    baseline: Path
    candidate: Path
    receipt_mode: String = 'detailed'
}

process COMPARE_COUNTS {
    cache false

    input:
    path cli, stageAs: 'receipt-cli'
    path baseline, stageAs: 'baseline-bundle'
    path candidate, stageAs: 'candidate-bundle'
    path entrypoint, stageAs: 'compare.sh'
    val receipt_mode

    output:
    tuple path('receipt.json'), path('receipt.status')

    script:
    if (receipt_mode == 'counts-only') {
        'bash compare.sh counts-only'
    }
    else {
        'bash compare.sh'
    }
}

workflow {
    main:
    if (!params.cli.isFile()) {
        error '--cli must point to the released executable'
    }
    if (!params.baseline.isDirectory() || !params.candidate.isDirectory()) {
        error '--baseline and --candidate must point to bundle directories'
    }
    if (params.receipt_mode != 'detailed' && params.receipt_mode != 'counts-only') {
        error '--receipt_mode must be detailed or counts-only'
    }
    entrypoint = projectDir.resolve('compare.sh')
    receipts = COMPARE_COUNTS(params.cli, params.baseline, params.candidate, entrypoint, params.receipt_mode)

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
