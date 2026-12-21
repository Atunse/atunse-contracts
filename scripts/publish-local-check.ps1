# publish-local-check.ps1 -- verify everything is ready to publish without
# actually publishing. Run this before tagging a release.
#
# Usage: .\scripts\publish-local-check.ps1 -Version 0.2.0

param(
    [Parameter(Mandatory=$true)]
    [string]$Version
)

$ErrorActionPreference = "Stop"

Write-Host "==> Checking version: $Version"

# Lint + build + test
Write-Host "`n==> Running make lint + generate + test ..."
python scripts/check-format.py
buf lint
buf generate
uv sync --directory gen/python --locked
uv run --directory gen/python --locked python ../../scripts/check-fixtures.py
uv build --directory gen/python
cd gen/go; go test ./...; cd ../..
cd fakes/go; go test ./...; cd ../..
cd gen/ts
pnpm install --frozen-lockfile
pnpm exec tsc --noEmit
pnpm run build
pnpm run pack:check
cd ../..

# TypeScript pack dry run
Write-Host "`n==> TypeScript pack dry run ..."
Set-Location gen/ts
pnpm pack --dry-run
Set-Location ../..

# Python wheel
Write-Host "`n==> Python wheel ..."
Get-ChildItem gen/python/dist/ | Format-Table Name, Length

Write-Host "`n==> All checks passed. Ready to publish v$Version."
Write-Host "    To release:"
Write-Host "    1. git tag v$Version"
Write-Host "    2. git push origin v$Version"
Write-Host "    The publish.yml workflow will run automatically."
Write-Host "    Required secrets: NPM_TOKEN, PYPI_TOKEN (set in GitHub repo settings -> Secrets -> Actions)"
