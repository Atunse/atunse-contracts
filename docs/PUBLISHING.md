# Publishing and staging contract checks

## Package versions and tags

Keep the Python project and npm package versions aligned with the release version.
The generated Go module path is `atunse-contracts`. It is currently consumed
from the local workspace using `replace` directives; its bare module path is not
published to a Go module proxy. The corresponding repository release tag for
Python and npm is `v0.1.0`.

Read-only lookups of `@jamesadewara/atunse-contracts` on npm and
`atunse-contracts` on PyPI returned 404 on 2026-12-09, so neither package is
currently published. This does not confirm that the names are available or that
the release publisher owns the npm scope. Verify name availability, scope
ownership, and trusted-publisher/provenance configuration before publishing.
Do not publish from a developer workstation or commit registry credentials.

Before creating release tags:

1. Update both package versions together and review the package contents.
2. Run `make lint breaking generate test`.
3. Confirm the release commit is on the approved branch and that the Buf breaking
   check has a real baseline.
4. Build packages with `uv build --directory gen/python` and
   `pnpm --dir gen/ts run build`; inspect npm files with
   `pnpm --dir gen/ts run pack:check`.
5. Publish only after registry ownership, provenance, and publisher credentials
   are explicitly configured and approved.

## Staging contract tests

`make contract-test` performs only read-only requests against the control-plane,
platform, and media APIs. It requires `ATUNSE_CONTRACT_ENV=staging`, HTTPS service
URLs, one staging bearer token per service, and an existing staging media UUID.
Tokens are read from the environment, sent only in Authorization headers, and
never printed. The tests call:

- `GET /v1/cases`
- `GET /v1/me`
- `GET /v1/media/{mediaId}`

Example PowerShell setup:

```powershell
$env:ATUNSE_CONTRACT_ENV = "staging"
$env:ATUNSE_CONTROL_PLANE_URL = "https://control-plane.staging.your-domain.tld"
$env:ATUNSE_CONTROL_PLANE_TOKEN = "<staging token>"
$env:ATUNSE_PLATFORM_URL = "https://platform.staging.your-domain.tld"
$env:ATUNSE_PLATFORM_TOKEN = "<staging token>"
$env:ATUNSE_MEDIA_URL = "https://media.staging.your-domain.tld"
$env:ATUNSE_MEDIA_TOKEN = "<staging token>"
$env:ATUNSE_STAGING_MEDIA_ID = "<staging media UUID>"
make contract-test
```

Use a dedicated staging tenant and test media object. The harness deliberately
rejects placeholder `.example` hosts and has not been run because staging
endpoints and credentials are not configured in this repository.
