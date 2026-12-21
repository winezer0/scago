# Implementation notes

## 2026-12-22: Common inventory candidate

- Baseline `91cdc49c63ec17062799237168e3e982e29ea453`; isolated `feat/unified-inventory`. Public ownership: `inventory` owns facts/identities/evidence/merge; `sbom` owns standard conversion and aliases the common types. Neither package imports either scanner or TanSpec. The old TanSpec standard parser was moved rather than duplicated.
- Internal schema 1.0 retains occurrence graphs, conflicting declarations, resolution decisions and actual execution references. PURL qualifiers and query context survive normalization. Missing PURLs remain attributable facts. Source claims in imported SBOMs remain separate from execution provenance.
- Standard export expands occurrences into distinct BOM references; only standard facts and expressible graph/source fields round-trip. Full candidate and resolver evidence is deliberately not hidden in custom SBOM properties.
- Regression review corrected per-occurrence file projection, SPDX original-reference loss, anonymous-root collisions across analyzers, and invalid empty CycloneDX PURL/array fields. Optional scope is separate from development. Thirteen ecosystem identity/import controls are included; this does not implement thirteen parsers or range resolvers.
- Independent `GOWORK=off` package tests and vet pass; measured package coverage is recorded in the TanSpec integration acceptance. Existing dependency-cache behavior is unchanged. No release, main merge, or consumer dependency upgrade has been authorized by this implementation step.
