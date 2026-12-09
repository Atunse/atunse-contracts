# Contract versioning

- Tag compatible contract releases with SemVer Git tags: `vMAJOR.MINOR.PATCH`.
- Keep changes additive within a major version. A breaking change requires a new major version and a migration plan.
- CI compares against the newest release tag reachable from `main`. Before a contracts baseline exists on `main`, the breaking check reports that there is no prior schema to compare.
- Generate code with the pinned plugins in `buf.gen.yaml`; generated output belongs under `gen/` and must not be edited by hand.
