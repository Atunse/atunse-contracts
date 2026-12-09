$ErrorActionPreference = 'Stop'

if (-not (Get-Command buf -ErrorAction SilentlyContinue)) {
    throw 'Buf CLI is required. Install the pinned version documented in SETUP.md.'
}

buf generate
if ($LASTEXITCODE -ne 0) {
    exit $LASTEXITCODE
}
