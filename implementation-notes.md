# Implementation notes

## 2026-12-29: Native source attribution during TanSpec SDK integration

- Root cause: inventory Merge always added an execution-only reference, duplicating existing located references and mutating declaration evidence after identities had been generated. Moved fallback ownership to WithOrigin before identity/link rebinding; Merge now preserves the bound facts. A fallback is supplied only when that fact has no native evidence. Missing declaration evidence does not borrow another fact's source position. Two native nodes at the same pnpm path remain two facts, with no extra generic third reference.
- Offline Maven publication exposed a second source gap: dependencies with unfetched descriptors retained declaration locations but no component discovery evidence. Graph publication now reuses native incoming declaration evidence for the dependency component and occurrence node. Empty descriptor references are not retained. No file positions are invented and no UI masking or cross-component deduplication is used.
- Tests cover the supplied perfect-debounce node IDs, missing/one/two references, immutable independent results, declaration identity rebinding, JSON readback, missing dependency descriptors and a successful local-descriptor control. Inventory/SBOM package tests pass with 88.9%/90.0% statement coverage; selected Maven dependency/SDK/resolve/workspace/scope/graph/source/evidence tests pass with 76.3%. Targeted vet and formatting/whitespace checks pass. TanSpec SDK-to-worker/SQLite/detail/export regression also passes in the temporary four-module workspace.
- Only core source/provenance responsibilities changed; no platform or engine dependency was introduced. The fix is based on 7b8e629. User approved merging and publication on 2026-12-29; this patch is prepared for SDK tag v0.1.9 after standalone targeted regression. No schema migration is introduced. The SDK tag is the Go module release; CLI release assets are outside this SDK integration.

## 2026-12-28: Maven descriptor retrieval and terminal coverage diagnostics

- Implemented in the existing isolated `feat/core-convergence` worktree, based on scago `514c712`. `maven.Repository.ResolvePOM` owns bounded descriptor retrieval, raw POM identity validation, same-repository SNAPSHOT transactions and final coverage diagnostics. It reuses `mavenrepo.Settings/Routes/Fetch`, `inventory.MetadataFailureCode` and existing concrete-version validation. `mavenrepo.HTTPFetcher` now preserves typed causes, Retry-After and cache cooldown without printing repository addresses or credentials. No engine/platform import, module dependency, cache implementation or process-global state was added.
- Source behavior was checked against unchanged OpenSCA `9700b23`: `maven_origin.go`, `maven_repository.go`, `maven_snapshot.go`, `common/repo.go` and `common/repo_retry.go`. Retained local-first lookup, base-SNAPSHOT POM first, metadata plus selected POM in the same repository, unclassified POM selection by greatest updated/first on ties, legacy timestamp/buildNumber fallback, timestamp pins in base SNAPSHOT directories and shared descriptors for type/classifier variants. MurphySec `beabd55` uses metadata-first and a different candidate selection rule; this phase does not claim equivalence between those policies. Frozen native executables and source packages remain untouched.
- Audit error boundary: permitted-source recovery suppresses intermediate coverage failures; exhausted sources return nil POM plus deduplicated GAV-owned diagnostics with nil error, preserving all different resource failure classes. Configuration errors and task cancellation remain errors. Downstream graph construction must retain known nodes; that graph integration is not delivered yet. Repository has no implicit defaults, public fallback or host environment reads. Offline uses only the caller's Local provider; disk-cache/offline reuse needs explicit future caller assembly.
- Reuse review caught two incomplete initial approaches before acceptance: a fixed 100 ms retry ignored Retry-After/cooldown, and retaining only the last SNAPSHOT resource failure hid earlier authentication errors. Replaced these with the checked native two-attempt/250 ms minimum policy, bounded Retry-After handling, existing dependencycache.ErrCooldown and per-resource terminal classes. Interrupted body reads can retry; cancellation, exhausted request deadlines, certificate failures and nontransient statuses do not. Retry waits never extend the per-resource default thirty-second budget. The SDK creates no second cache; injected Fetch owns credential-scoped caching and request cancellation.
- Review also found that rejecting a fully read, valid POM solely because Close failed would differ from the native acceptance path. It now preserves the model and emits an execution warning with CoverageNone. Unexpanded descriptor coordinate expressions have the existing coordinate-unresolved diagnostic, rather than falsely asserting invalid XML/identity. Current identity validation accepts only literal GAV and literal parent group/version inheritance; full interpolation and effective-model identity remain pending.
- Initial blocked-mirror regression failed because its fixture omitted the URL required by existing managed Settings.Validate. Corrected the fixture to valid blocked-mirror configuration; production validation was not weakened. Tests then verified no access to the blocked mirror or its original source. No previous failing solution was reapplied.
- Actual Windows verification: `go test ./maven ./mavenrepo ./cmd/scago ./inventory -count=1 -cover` passes (92.5%, 91.0%, 79.3%, 76.4% respectively), with scoped `go vet` passing. Cases include same-repository transaction order, latest/tied selection, legacy and pinned snapshots, wrong/malformed descriptors, inherited and unresolved identity, successful source recovery, terminal mixed classes, transient retries, Retry-After fallback, cooldown, cancellation/recovery, byte limits/closure, offline/policy/blocked-mirror enforcement and real local HTTP mirror credential routing/timeouts. Original baseline sources remain clean. No full suite, race, live external repository or new native-equivalence replay is claimed.
- The CLI and maven.Scan still produce declaration-only inventory. Descriptor retrieval is an independently callable SDK capability; it is not connected to effective models or transitive traversal yet. Range selection, native settings discovery/merge/proxies, reactor/parent/BOM/profile models and mediation remain pending. Next: trace the old effective-model chain and migrate its bounded capabilities with explicit expected-result fixtures, then join retrieval and graph construction. No production package replacement, TanSpec integration, commit, merge or release is included.

## 2026-12-28: Independent scan capture and Maven declaration slice

- Implementation remains in `feat/core-convergence` at `C:/ISEC/Deving/worktrees/scago-core-convergence`. The frozen native binaries still use their original packages; no production OpenSCA/MurphySec replacement, TanSpec integration, dependency release, merge or publication occurred.
- Boundaries: `maven.Parse` owns bounded raw XML and presence-aware source models; `maven.Scan` owns declaration projection into the existing inventory. `cmd/scago` owns file boundaries and serialization. Python scripts own independent process lifecycle and immutable baseline validation. No platform/native-engine import or new module dependency was introduced. Inventory now names the already-supported `declared_exact` evidence value with `VersionSourceDeclaredExact`.
- The Maven vertical slice performs no network, filesystem access inside the SDK, interpolation, effective-model calculation, build or mediation. Actual dependency Version stays empty even for exact syntax. Each declaration owns an occurrence; duplicate versionless identities share a component while retaining individual declarations. Conflicting aggregate declarations clear both the summary version and its source. Parent/properties/management/profiles/modules require incomplete diagnostics. Default limits: 4 MiB input, 64 XML levels and 100000 elements; UTF-8/ASCII only. Source positions stay explicitly unknown.
- Independent replay verifies pinned baseline/binary digests, clones input into isolated homes/caches, freezes the empty offline repository condition and disables builds. It retains source hashes, commands, outputs and execution states. Timeout, excessive logs, launch failure, missing/invalid output, source changes and exit/outcome mismatch cannot become empty success. This is process/workspace isolation with offline flags, not an OS network sandbox or online-metadata reproducibility claim.
- Following the user's explicit selection, removed the automatic inventory comparison packages, their dedicated tests and the mandatory process dependency. The runner is now `scripts/run_scans.py`; report schema 2 contains per-engine executions and no equivalence verdict. Exit 0 means valid capture, including usable partial/empty results; exit 2 means capture failure. Original artifacts and snapshots remain untouched. Functional correctness is established by explicit expected results; differences are investigated against raw artifacts and source call paths.
- Manual analysis of initial artifacts: OpenSCA's module context includes a native dependency path, MurphySec uses a relative POM path, and the candidate marks declaration phase. Root evidence and redundant empty declarations also differ. All three direct fixtures contain the same project-to-library topology; representation differences must not be interpreted as changed dependency edges. The old normalizers mark non-empty literal versions with missing source as `actual`; this does not by itself prove a version-selection error or artifact existence. Candidate dependencies are declarations only. Old effective defaults (optional false, MurphySec compile scope) and candidate raw-field absence describe different model stages. Missing metadata versus unattempted resolution are distinct valid diagnostics. Candidate source line reporting remains less precise than OpenSCA's declaration line 8. Comparing component counts alone is insufficient.
- Regression investigation found that clearing conflicting aggregate declarations during incremental merging could let a third declaration restore a misleading summary. Validation now happens after all declaration evidence is merged; the three-declaration regression checks separate instances and empty aggregate version/source.
- Initial Windows offline artifacts remain at `C:/ISEC/Deving/worktrees/scago-baselines/replay-candidate-direct-02` and `replay-candidate-empty-02`, retained as historical evidence. Direct fixture: all three engines exit 1, partial, one dependency; empty fixture: all three exit 3, empty, zero dependencies. Both original inputs and all copied sources remain unchanged. These runs establish independent execution, not Maven parity.
- Maven/core targeted verification before this removal passed for `./maven ./cmd/scago ./inventory ./sbom ./mavenrepo`, with statement coverage 93.7%, 79.3%, 76.4%, 90.4%, 89.1%. After removal, Python discovery runs 12 tests successfully, including baseline/candidate capture without extra processes, independent engine states, preserved artifacts/logs/digests, re-read reports, overwrite refusal, timeout/log budgets and CLI capture-only exit semantics. No full suite, race or online repository verification is included.
- Removal acceptance: `go test ./cmd/... ./maven ./inventory -count=1`, matching `go vet`, candidate CLI build and `git diff --check` pass. Fresh CLI captures at `C:/ISEC/Deving/worktrees/scago-baselines/capture-direct-01` and `capture-empty-01` both exit 0. Each records exactly the three scanner executions; direct results are partial/exit 1/one dependency and empty results are empty/exit 3/zero dependencies. Originals and copied sources remain unchanged. No equivalence result or extra analysis process is produced; capture success is not functional acceptance.
- Next bounded phase remains Maven artifact metadata/effective model and native mediation, with fixtures and explicit acceptance per capability. Maven is not complete; other ecosystems, production replacement and TanSpec integration remain pending. See `maven/README.md` and `scripts/README.md` for public boundaries and scan/capture exit codes.

## 2026-12-28: Core convergence bootstrap and independent CLI baselines

- Created isolated worktree `C:/ISEC/Deving/worktrees/scago-core-convergence`, branch `feat/core-convergence`, from clean scago `514c712`. Original main and both native engines remain unchanged. TanSpec integration is deferred until independent core acceptance and publication.
- Added development-only Python baseline freezer and tests under `scripts/`; no production package or module dependency changed. It pins source commits, rejects dirty sources and module replacements, disables Go workspace and inherited GOFLAGS, builds with readonly modules, verifies source state again and publishes a new bundle only after both builds succeed. Existing bundle directories are never overwritten.
- Initial Windows amd64 bundle: `C:/ISEC/Deving/worktrees/scago-baselines/initial-20261228`; OpenSCA `9700b232afe41ad22131ae6df6fc81069d66d0b6`, MurphySec `beabd55cf62d2e55bbcd67b021bc7ce775e7dbd1`. Both build with Go 1.26.4; binary digests were checked and both `--help` invocations exit 0. This is a build/startup baseline, not scan-result acceptance.
- Five baseline-tool tests pass, covering workspace isolation, revision/dirty/replacement guards, multiple module decoding, overwrite refusal, manifest digests, cleanup and failed-build publication. Targeted `go test ./inventory ./sbom ./mavenrepo -count=1` passes; full-suite/race and coverage were not run.
- Bootstrap follow-up delivered the independent process scan runner and bounded Maven SDK/CLI slice described above. No native parser package has been replaced; no claim of completed ecosystem migration acceptance.

## 2026-12-24: Maven target scenarios

- `inventory.Environment` owns the unified Maven snapshot; `java>=7/v1` denotes raw `[1.7,1.9),[9,)`, not `[7,)`. Explicit numeric lists preserve family/patch precision. Python and unknown fields are rejected.
- `mavenversion` owns symbolic JDK predicates and task-local scenario exploration. Engines resolve each hypothesis natively before merging. POM compiler/toolchain/property declarations contribute candidates and provenance without narrowing the fallback or overriding explicit targets.
- Unresolved predicates remain conditional with coverage diagnostics. At most 128 native attempts are allowed; exceeding the bound returns an error without publishing a truncated graph. No runtime executable, host OS, or finite future JDK enumeration is used.
- Declarations retain conjunctions; separate declarations represent alternative paths. Activation is confirmed when any unconditional declaration exists, conditional when all paths have conditions, and unknown without declarations. This is relative to the target policy, not proof of deployment.
- A shared CLI capability assertion makes old binaries reject the new policy instead of ignoring JSON fields. Evaluator revision participates in platform cache fingerprints.
- Targeted inventory/Maven tests and four-path engine acceptance passed in the TanSpec workspace. Coordinated module releases remain pending; do not claim published consumers compile with the new contract yet.
- Endpoint regression exposed semver.Set.Intersect creating a unit span for touching open bounds. JDK-domain interval algebra now retains bound openness and uses Maven's native parser/comparator, shared by both engines. Tests cover empty production gaps, closed singleton intersections, unions, patch precision and input immutability; targeted inventory/Maven coverage is 73.5% / 84.5%.

## 2026-12-23: Parser source evidence metadata

- References optionally retain `kind`, `original_name` and `version_reason`. Initial kinds are manifest declarations, source imports and installation commands; absence means that the producer did not report a kind. Existing JSON readers remain compatible with these additive fields.
- Source spelling is evidence, not a distribution-name mapping or a resolved version assertion. File positions retain their explicit coordinate conventions. JSON roundtrip and evidence deduplication are covered by `TestSourceEvidenceSurvivesJSONAndMerge`.
- No Maven mediation algorithm was moved into scago. Engine selection and graph traversal remain independently owned, as requested.
- Verified with the TanSpec local go.work: inventory tests and targeted vet passed. This contract change is committed on the existing feature branch; no main merge or tag publication is included.

## 2026-12-23: 16-character inventory identity hashes

- New inventory identities use the first 64 bits of SHA-256, rendered as 16 lowercase hexadecimal characters. Component, node, declaration, relation, query, decision and diagnostic aggregation identities share this size; package-cache digests remain full length.
- `Normalize` continues preserving existing non-empty identifiers, including the prior 32-character format. `WithOrigin` regenerates bound identifiers as 16 characters and remaps references. No schema or database migration is needed; historical persisted results keep their identifiers until rescanned.
- This reduces the hash space from 128 to 64 bits. Collisions remain theoretically possible, so these identifiers are only for deterministic inventory references, not security tokens.

## 2026-12-23: Compact inventory identity hashes

- `inventory.identity` now emits the first 128 bits of SHA-256 as 32 lowercase hexadecimal characters for every generated typed inventory ID. Component, node, declaration, relation, query and decision references and diagnostic aggregation keys use the same format; package-cache digests remain full SHA-256.
- Existing non-empty IDs in serialized inventories remain readable and are preserved by `Normalize`. `WithOrigin` regenerates IDs and remaps references using the new format. The JSON shape is unchanged, so schema version 1.0 remains in place. Existing persisted results are not rewritten; rescans publish the compact IDs.
- TanSpec, MurphySec and OpenSCA module files now pin scago pseudo-version `v0.1.1-0.20261223032730-cc646bedc06b`. Local worktree acceptance uses TanSpec's ignored `go.work`; standalone consumers can fetch this version after the scago commit is published.

## 2026-12-22: Maven target environment and structured diagnostics (branch candidate)

- The inventory contract owns diagnostic category, coverage impact, POM/component/Profile, unknown conditions and execution evidence. Identical diagnostics are deduplicated by the complete JSON identity; different owners and evidence survive. Normalization and origin binding own their slices.
- MavenEnvironment freezes target JDK, explicit profile selections and user properties. Empty fields remain unknown. Typed metadata failure classification distinguishes missing, authentication, connection, timeout, cancellation and invalid metadata without inspecting error wording or exposing repository credentials.
- Moved OpenSCA's tested JDK activation matching into versionaudit/mavenversion.MatchJDK. Both engines use it for explicit target environments; unsupported or unresolved selectors remain unknown.
- Passed inventory and mavenversion tests and scoped vet. Statement coverage: inventory 72.8%, mavenversion 94.5%; these are actual package measurements, not a repository-wide threshold claim. Four-repository source integration uses TanSpec's go.work.example. No release or remote publication in this task.

## 2026-12-22: Common inventory candidate

- Baseline `91cdc49c63ec17062799237168e3e982e29ea453`; isolated `feat/unified-inventory`. Public ownership: `inventory` owns facts/identities/evidence/merge; `sbom` owns standard conversion and aliases the common types. Neither package imports either scanner or TanSpec. The old TanSpec standard parser was moved rather than duplicated.
- Internal schema 1.0 retains occurrence graphs, conflicting declarations, resolution decisions and actual execution references. PURL qualifiers and query context survive normalization. Missing PURLs remain attributable facts. Source claims in imported SBOMs remain separate from execution provenance.
- Standard export expands occurrences into distinct BOM references; only standard facts and expressible graph/source fields round-trip. Full candidate and resolver evidence is deliberately not hidden in custom SBOM properties.
- Regression review corrected per-occurrence file projection, SPDX original-reference loss, anonymous-root collisions across analyzers, and invalid empty CycloneDX PURL/array fields. Optional scope is separate from development. Thirteen ecosystem identity/import controls are included; this does not implement thirteen parsers or range resolvers.
- Independent `GOWORK=off` package tests and vet pass; measured package coverage is recorded in the TanSpec integration acceptance. Existing dependency-cache behavior is unchanged. No release, main merge, or consumer dependency upgrade has been authorized by this implementation step.

## 2026-12-22 — Project occurrences and publication integrity

- Real Java consumption exposed declarations discarded when a consumed reactor artifact shared its package identity with a source module. Internal normalization now transfers facts to the project record by full component identity, preserving consumed occurrences, declarations and evidence. Duplicate roots merge evidence instead of dropping later analyzers. The standard projection still emits separate source/application and consumed/library records.
- CycloneDX directness is inferred from original BOM references before PURL aliasing. Aggregation combines directness only for the same component identity; framework-qualified identities remain independent. Recomputing directness from a root PURL was rejected because it would incorrectly promote mediated transitive versions.
- Internal serialization validates references and limits before publication, matching the read contract. This also exposed TanSpec's query projection carrying declarations whose observed graph had been cleared; that projection was corrected at its owner instead of weakening inventory validation.
- Targeted inventory/SBOM tests and vet pass, including dangling references, preserved declarations across two analyzers, framework identity, duplicate occurrences and source-versus-consumed module round trips. Measured statement coverage: inventory 68.9%, sbom 90.4%. Consumer integration and real-project comparison are recorded in TanSpec's implementation notes.

## 2026-12-22: Shared version tools and linked effective declarations

- Moved the identical engine declaration parser, ecosystem comparisons, explicit endpoint candidates, catalog session, bounded directory transport and registry configuration into versionaudit. Environment(cacheNamespace) preserves caller-owned engine cache namespaces; Directory(client) retains injected HTTP configuration. Dependencies are pinned to the versions already used by the engines. No engine/platform imports or implicit dependency-graph candidate expansion.
- Added native Maven hard constraints, literal interval endpoints and nearest/first ordinary preferences as shared utilities. Native graph traversal/catalog selection remains engine-owned; this is distinct from TanSpec minimum-candidate audit policy.
- Decisions now explicitly reference node_id/declaration_ids; origin rebinding updates both. DeclarationResolutions indexes only explicit references, retains conflicts/exclusions and never matches names across analyzers. Query consumers keep decision IDs. JSON/reference/origin/merge, scoped version-tool tests and vet pass; no formal publication.


## 2026-12-22: Separate native Maven version rules

- Retain previous commits and work on the existing isolated branch. Move native constraints and their tests from scago/versionaudit into scago/versionaudit/mavenversion; expose Constraints, ParseConstraints and IsHardRequirement, with no legacy forwarding API. Both engine Maven callers import the subpackage directly.
- The subpackage depends on the generic IsConcreteVersion ecosystem validation entry point; the parent never imports the child. Existing concrete validation is reused, including selector rejection. Graph traversal and catalog selection remain caller-owned. Native Maven selection and platform minimum-candidate policy are unchanged.
- Verification: standalone scago versionaudit/... tests and vet; MurphySec module/maven and inspector tests/vet; OpenSCA Java and inventory tests/vet; TanSpec scoped Worker audit regression. Platform SDK adapter packages compiled under the local four-repository workspace. No release pins, service replacement, schema changes, full-suite or race testing.
- Supplementary SDK/CLI endpoint parity passes with both binaries built from this workspace and explicit TANSPEC_TEST_OPENSCA_BINARY / TANSPEC_MURPHYSEC_BINARY. The first run selected bundled older CLIs and failed the inventory format contract; no production binaries were replaced. Go import inspection confirms no parent-to-child dependency.

## 2026-12-22: Shared version audit split and standalone checks

- Common normalization and concrete-version checks live in scago/versionaudit; Maven syntax and ordering live in scago/versionaudit/mavenversion. The native consumers no longer duplicate this boundary.
- The candidate is scago commit 8891a35a3e8d76ae3c42764a9435de66b4b2c1b3, fixed by consumer modules as v0.1.1-0.20261222092353-8891a35a3e8d.
- GOWORK=off versionaudit tests and vet pass. No ecosystem parser migration beyond the Maven version rules is claimed.

## 2026-12-23: Structured diagnostic instance attribution

- Extended inventory.Diagnostic with occurrence references, count, explicit attribution completeness and optional severity. A diagnostic subject (POM/Profile/condition) remains distinct from affected dependency instances. Unknown attribution never proves development-only impact.
- AggregateDiagnostics groups structured subjects, canonicalizes condition/evidence order, retains distinct instances and combines attribution conservatively. Incomplete preserves raw coverage semantics; IncompleteForScope is the explicit audit-policy projection. WithOrigin remaps diagnostic component/node/declaration references. ValidateReferences checks occurrence links; explicit graph filtering clears removed links and revokes attribution completeness.
- Repository HTTP 401 and 403 now have distinct authentication/permission diagnostic codes. No URL or credential inspection is used.
- Local four-worktree verification uses TanSpec's ignored go.work. Public packages remain independent of TanSpec. Targeted inventory tests and graph round trips passed; inventory package statement coverage was 73.4%. Source publication and consumer dependency pinning remain separate delivery steps.

## 2026-12-24: Task-scoped Maven metadata reuse

- Added dependencycache.WithSession and ReadFile at the existing download boundary. One scan owns bounded raw HTTP/local-file bytes (64 MiB, 4096 entries, 4 MiB per body) and coalesces concurrent identical reads. Models, Profile activation and version mediation remain engine-owned and scenario-local. Missing local files are not retained; cancellation is never cached. Capacity exhaustion falls through without failing analysis.
- Resource keys contain only repository URL/artifact path, not request headers or authentication fingerprints, as explicitly requested. Task entries keep request/configuration guards in memory and replace a resource entry when they change. Requests with explicit headers never read/write shared disk entries; authenticated metadata can only be reused in its task. Cookie jars bypass reuse; cookie-bearing responses with no jar can reuse raw bytes but never replay/store Set-Cookie. no-store and Vary:* still bypass response caching.
- Shared disk storage uses v2 to separate the new URL-only identity from old header-keyed entries. Old v1 files are not deleted or migrated. Header-free metadata retains existing expiry, revalidation, offline and locking behavior.
- Failed attempts retain only error/status and Retry-After as task-local backoff state; they never cache an error page or cookies. First short cooldown preserves the engines' 250 ms recovery retry; repeated failures cool down for 30 seconds, or longer when Retry-After requires it. Original failure causes/statuses survive so fallback and coverage diagnostics remain meaningful.
- Real replay showed the initial attempt was insufficient: excluding Set-Cookie prevented task reuse, and applying no-store to rate-limit backoff ignored a roughly 900-second Retry-After. Kept HTTP cache policy separate from request scheduling. With those corrected, a real OpenSCA replay recorded 27,563 memory outcomes and 635 cooldown outcomes, but reached the existing 128-scenario limit with no graph. This does not establish successful real-project analysis.
- Targeted dependencycache tests and vet pass; statement coverage is 82.2%. Tests cover request coalescing, independent tasks, source/credential changes without credential keys, disk isolation, fallback, expiry/recovery, Retry-After, cancellation, local snapshots and bounded admission. Consumer verification uses the existing ignored go.work; no publication or native arbitration extraction.

## 2026-12-24: Correlate target activation predicates without changing mediation

- Added canonical target activation conditions in the existing Maven target-domain package. Identical environment/OS facts share one choice across POMs; file facts retain their owning POM, and exists/missing are complements. Equality constraints eliminate conflicting architecture/name/version or environment values. Only proven OS-family exclusions are applied; mac/unix overlap and opaque regex conditions remain possible. Regex text preserves case.
- Read-only evaluation and conjunction vetoes prevent diagnostics or known false/contradictory conditions from creating branches. Existing JDK range restriction, native engine mediation and the 128-attempt failure boundary remain intact. Debug tracing exposes the pending condition and hypothesis.
- Targeted mavenversion/dependencycache tests and vet pass with the coordinated workspace. Measured statement coverage: mavenversion 86.2%, dependencycache 82.2%. Cross-POM facts, contradictory conditions, mutually exclusive values, negation, relative-file owners and overlapping families have regressions.
- User selected delivery option C: ship these bounded fixes, retaining the failed real-project acceptance. Cross-POM property-use analysis and a conditional-graph contract are not implemented. No claim that all unknown Profile combinations can now be resolved.

## 2026-12-24: Demand-driven Maven Profile properties

- Added immutable ConditionalProperty values in mavenversion. Native parsers keep their own property values/evidence; the shared helper only selects a conditional override in its current Scenario. Unread properties do not request a scenario. Earlier overrides, fallback values and activeByDefault suppression are evaluated on demand.
- A first implementation still read earlier overrides while the later override was unresolved. The ordered-override regression exposed four completed hypotheses instead of three. Unknown reads now return a provisional native value and request replay without reading earlier overrides; Explore discards that draft before publication. Known suppression/false activation short-circuits irrelevant predicates.
- Targeted mavenversion tests and vet pass. Regressions cover unread bindings, fallback/override order, conditional defaults, known suppression and known-false overrides. Consumers use the coordinated ignored go.work; no identity, inventory schema, native version mediation or branch-limit changes.
- This is demand-driven property resolution, not a complete cross-POM dependency-impact solver. Graph-bearing Profile combinations can still exceed 128 attempts. TanSpec records the separate real-project acceptance; no publication or main merge.

## 2026-12-24: Publish completed Maven hypotheses within an exploration budget

- The user approved changing the exhaustion contract: return completed native graphs with explicit partial coverage instead of discarding every result. Explore now returns ScenarioLimitError (wrapping ErrScenarioLimit) with attempt/completed/pending counts and pending hypotheses. Its shared mvn_profile_exploration_limited diagnostic is task-wide, coverage-incomplete and cannot be removed by development-scope projection. Zero completed graphs still means no publishable inventory.
- Depth-first completion within a target and round-robin scheduling across target JDKs replace breadth-first expansion. A draft records all unknown predicates it reads; disjoint prefix assignments are replayed before acceptance. This avoids one whole-model replay per unknown predicate. Conditional-property drafts remain provisional, never published; native mediation remains engine-owned.
- Bound both native attempts (128) and retained complete graphs (16). The first depth-first-only attempt still ran beyond five minutes on real vrs-web; a 90-second stack/CPU sample showed repeated native POM/model parsing and allocation. Attempt limits alone did not bound retained graph/export cost. Batched reads plus the completed-graph cap resolved this replay. These are domain defaults, not claims of exhaustive coverage or a wall-clock guarantee for an individual native resolution.
- Tests cover 100 independent reads reaching a complete graph on call two, exhaustive 8/16-assignment boundaries without false partial status, target fairness, zero completed results, draft rejection, and native-error/cancellation/deadline propagation after prior completed results. Shared tests and vet pass; measured statement coverage: mavenversion 88.8%, inventory 73.5%. No full-suite or race result is claimed.
- Both engines' real vrs-web SDK/CLI replays now retain 400 components: 30 native resolutions, 16 completed graphs, five pending hypotheses. The 34-case real Maven oracle passes. No full cross-POM impact solver, POM-depth pruning, release/tag or main merge; consumers still use the coordinated ignored go.work.


## 2026-12-24: Explicit Maven platform and incomplete identities

- MavenEnvironment.OS freezes target Java os.name/os.arch/os.version. WithTargetOS applies facts to each replay; no scanning-host inference. Supported OS-name/family implications rule out contradictory hypotheses. Empty or unsupported facts remain unknown.
- Optional identity_status=incomplete distinguishes unresolved expressions from concrete package identities. The original expression, IDs and graph remain internal evidence. Stable coverage diagnostics, matching exclusion and JSON roundtrip are tested.
- CycloneDX omits unresolved PURLs and attributes analyzer identity evidence to name instead. Components and graph references remain exportable. No database migration or native mediation extraction.
- inventory/sbom/mavenversion tests and vet pass, including explicit platform, negation/regex, idempotence, serialization and export. Consumers still use source go.work; no release is claimed.

- Final shared statement coverage: inventory 74.3%, sbom 90.4%, mavenversion 88.6%. No repository-wide coverage threshold is claimed. Final reviewed adapter packages and TanSpec backend build pass.

## 2026-12-24: Package query projection and non-propagated evidence

- MavenPackageQuery is an explicit opt-in projection for package/version matchers. It removes only classifier/type from a copy, rejects unknown core coordinates and unrelated qualifiers, and never guesses a platform. General ForMatching remains strict; observed component identity is unchanged.
- Standalone declarations retain subject/owner PURL, context, disposition/reason, conditions, exclusions and source references without inventing effective nodes. Deterministic IDs include declaration scopes and origin-bound evidence. Normalize, serialization and native output limits bound evidence size.
- inventory/sbom tests and vet pass, covering projection boundaries, independent-origin merge, reference validity and JSON roundtrip. An initial merge fixture omitted Result.Origin; corrected the fixture to exercise actual origin binding.
- No native Maven mediation was extracted. Coordinated consumers still require local go.work; no formal release or dependency upgrade is claimed.

## Shared Maven repository routing and catalogs (2026-12-26)

- Added `mavenrepo` as the public dependency-neutral owner of repository/mirror/server DTOs, validated native settings rendering, mirror matching/selection and final server-ID routing, bounded complete metadata XML reading, and a catalog with explicit anonymous release-only fallback. Native project/profile evaluation and local/download cache ownership stay with the calling engines. HTTPFetcher clones the caller client and refuses authenticated redirects to a different origin; callers retain transport and network authorization ownership. No Maven dependency mediation was extracted.
- Settings are sensitive runtime/storage objects, never report DTOs. URL userinfo/query/fragment and credential interpolation/encrypted password syntax are rejected for managed settings. Identical final mirror routes combine release/snapshot policies and avoid repeated fetches; version union removes duplicates. Valid empty native catalogs suppress fallback. MaxMetadataBytes bounds uncompressed reads; malformed trailing roots/text are rejected.
- `go test -cover ./mavenrepo` under the coordinated local go.work passed at 89.1%, covering real private HTTP authentication, final mirror credentials, exclusions/exact precedence/blocked mirrors, empty catalogs, fallback without private credentials, snapshots, duplicate policies/versions, XML escaping and invalid settings. Targeted vet passed. The two engine branches and TanSpec next compile and test against this working copy; there is no dependency on those consumers. No full-suite/race or formal published version is claimed yet; upstream merge/publication awaits user confirmation.
- Publication approved by the user: v0.1.5. Repeated `GOWORK=off go test -mod=readonly -count=1 -cover ./mavenrepo` against this standalone repository: passed, 89.1%. Coordinated consumers must use the published module and checksums before their own releases; local go.work is acceptance tooling only. No full-suite/race or remote-CI success is inferred from this local result.

## npm rule observations (2026-12-27, acceptance candidate)

- Added inventory.NPMOverrideObservations to the existing provenance boundary; no new package, JSON model, database field or dependency on an engine/platform. It preserves top-level selectors, original nested values/replacement/reference syntax, native JSON and file-only source evidence using the existing override Decision. Effective is deliberately empty. Context distinguishes unverified rules from ignored non-root/workspace rules. Unsupported shapes remain observable; no override evaluation, installation, lock rewrite or conflict assertion is performed. Informational policy diagnostics have CoverageNone, so query coverage and rule verification remain separate.
- Added shared reason constants for ordinary declarations shadowed by optionalDependencies and optional declarations absent from a v2/v3 lock. Native callers supply root classification and own file IO/graph semantics. This does not claim complete npm workspace-glob or solver compatibility. Source coordinates are unknown, not fabricated. Existing public provenance fields suffice; no schema migration is introduced.
- Coordinated worktree tests: go test -count=1 -cover ./inventory ./sbom passed at 76.4% / 90.4%; targeted vet passed. Observation tests cover nested rules, dollar references, replacement packages, ignored workspace rules, unsupported shapes, absent/null/empty input, stable order, preserved raw JSON and no coverage degradation. Both engine SDK/CLI integrations and TanSpec real SQLite/PostgreSQL publication/restart passed. This is the implementation candidate, not a published module. Proposed next release: v0.1.6; merge/publication awaits user confirmation.
- Boundary review: inventory now has 20 production Go files; the new observation conversion belongs to the existing provenance contract and introduces neither IO nor an engine dependency. A separate npm package would split ownership of the same Decision/Diagnostic model, so it remains here. Standalone GOWORK=off readonly inventory/SBOM tests also passed at 76.4% / 90.4%; no universal coverage threshold is claimed.
- User approved upstream merge/publication and cleanup after acceptance. Release v0.1.6 contains this observation contract; consumers must pin its real published checksum and repeat standalone tests before releasing their own modules. No solver or schema compatibility claim is added by publication.

## Bounded persistent-cache clock tolerance (2026-12-28)

- The user approved a sixty-second tolerance for small WSL wall-clock rollbacks. The new cachetime package owns only persistent timestamp validity: Age returns the original signed age and rejects zero timestamps or values more than sixty seconds in the future. The boundary is inclusive. dependencycache and versionaudit share this implementation; TTL, offline stale reuse, routing and authentication stay with their resource owners. No background clock adjustment, timestamp rewrite, new configuration field or lock takeover policy is introduced.
- POM/HTTP cache entries within tolerance can be reused, while original positive/negative TTL and explicit refresh still apply. Larger future timestamps remain unusable offline and can be conditionally revalidated online. Version directories reject excessive future timestamps both online and offline, while preserving the existing offline reuse of past stale directories. This intentionally tightens the former unbounded future-directory behavior.
- Windows targeted package tests pass: cachetime coverage 100.0%, dependencycache 82.2%, versionaudit 83.1%; scoped go vet passes. Deterministic tests cover exactly sixty seconds and one nanosecond either side, TTL expiry, negative entries, refresh and no timestamp mutation. Native WSL repeats the three package tests successfully. No all-repository or race run is claimed.
- Coordinated TanSpec next validation uses a private modfile pointing at this isolated worktree, not a modified module cache or an unpublished formal requirement. Both actual embedded engine adapters retain their complete PURL set offline at thirty seconds of future skew, reject one-hour skew with explicit incomplete coverage and zero HTTP, then recover online and offline. Platform registry and managed Maven directory tests also pass. The native WSL integration matrix passes three consecutive times. Existing published CLI binaries are unaffected until consumers upgrade and rebuild.
- Candidate branch: fix/cache-clock-tolerance, based on c019f19. Proposed release v0.1.7; upstream merge, publication and worktree cleanup await user confirmation. No consumer module pin or checksum is fabricated before release.
- Publication approved and completed: candidate 03499ac is merged into main and tagged v0.1.7. The public module checksum is h1:Pb4tjUefjtDjJRqpO+yAsH0rwm2tOJ7nKWhsUA5TjgU=. Both tag/main CI checks passed. MurphySec v3.22.23 and OpenSCA v3.1.28 adopt this formal module and their four-platform release workflows succeeded; TanSpec next pins all three versions without local replacements. Temporary candidate worktrees are removed after coordinated acceptance.

## Unified result contract and scope projections (2026-12-28, convergence worktree)

- The user selected the existing inventory contract after reviewing MurphySec's module/tree output and OpenSCA's shared-node graph. Both current source adapters already convert to inventory.Document. Kept the dependency direction (analyzers -> inventory; no analyzer/platform imports) and implemented Result.Normalize/Validate, AllDiagnostics, JSON envelope validation and Scope projections. Maven Scan and Resolve now share the publication boundary instead of separately deciding status. CLI adds optional scago-result-json output; existing default Document/CycloneDX formats remain available.
- Root causes: reference existence alone accepted wrong-component/module declarations and decisions; resolution queries omitted project/standalone declarations; component filtering could leave stale decision/diagnostic links; shallow evidence copies allowed projections to mutate published results. Validation now checks unique IDs and explicit ownership, query indexing covers all declaration containers, projection pruning is shared with matching, and nested evidence is independently owned. Duplicate raw IDs remain errors; identical component/edge observations consolidate without discarding declarations.
- Result task/document schema and origin must agree (missing values can be filled; existing conflicts require explicit WithOrigin). Incomplete diagnostics downgrade complete to partial and keep known facts; informational messages do not. Failed results cannot publish facts. Readback rejects a forged complete status instead of silently repairing persisted data. Task/document copies of the exact same diagnostic are counted once, and outer diagnostic references are rebound during Merge together with graph IDs.
- Added optional Result.Scope after verifying a concrete gap: a persisted production-only complete projection otherwise looked like a full-analysis complete result. Nil denotes the full result; a narrower scope persists and successive projections only narrow it. Full facts remain caller-owned for subsequent views. Scope decisions use occurrence declarations and project relationships, retain shared production descendants, unknown ownership and execution failures. Partial without reported reasons remains conservative. A native aggregate count cannot be reliably partitioned when occurrences are filtered, so the projected count becomes unknown rather than invented.
- Regression inputs reproduce OpenSCA opensca/inventory/graph_test.go and MurphySec inspector/inventory_test.go contracts: module-local declarations/management, independent 2/3 winners, shared identities with separate module nodes, classifier evidence, optional/non-propagated declarations, scope and persistence. Source inspection used OpenSCA 7743909 and MurphySec 79bfc85; OpenSCA's three converter tests passed. Running the broader source entry tests and MurphySec inspector was blocked by their pinned scago v0.1.7 missing the currently imported npmsource package. No source repositories or dependency pins were modified to bypass that failure; these sources are references, not runtime dependencies or an automated comparator.
- Intermediate corrections: an initial component consolidation reduced SBOM TotalComponents before validation. Preserved its raw-record definition and enforce byte/record budgets before dedup; duplicate CycloneDX occurrences are now emitted once per original reference and internal JSON roundtrip is tested. Initially normalizing a legacy matching-only document generated/sorted relationships and changed its existing projection behavior; matching now preserves the legacy package-only path while pruning explicit graphs. Preserve unmapped legacy package edges during ordinary normalization. A pre-existing new Maven shared-graph test incorrectly expected six edges: the optional declaration is intentionally not an effective edge; corrected the count to the five enumerated effective relationships without changing optional assertions. A misplaced import during the validation extraction was fixed before semantic verification; a shell newline-rewrite attempt did not edit the file, so the final correction used an explicit patch rather than repeating the same rewrite.
- Boundary review: inventory has 23 non-test Go files, all under 500 lines. New result, scope and reference-validation files belong to the same serialization/provenance contract and introduce no IO, resolver, registry or platform lifecycle; splitting a second model package would duplicate ownership. Existing fields and schema 1.0 remain, with an additive optional scope field. Newly rebound declaration IDs include their component/owner identity; IDs remain opaque and linked references are remapped.
- Targeted Windows acceptance: go test ./inventory ./sbom ./maven ./cmd/scago -cover -count=1 passed (87.0%, 90.2%, 72.8%, 79.8%). Scoped go vet passed. Core cases cover wrong-but-existing links, independent module winners, exclusions/optional evidence, shared production paths, unknown attribution, task failures, nested ownership, scope persistence/monotonicity, JSON tampering, raw SBOM limits and CLI output-file readback. The Maven percentage includes the still-in-progress independent resolver; no universal coverage target, full-suite/race, real-project Maven parity, engine replacement, TanSpec integration, merge or release is claimed by this result-contract delivery.

## 2026-12-28 — Remote-only Maven CLI and public repository acceptance

- Scope: continued in the existing isolated feat/core-convergence worktree at baseline 514c712. User explicitly deferred local Maven repositories and requested public-repository analysis first. The CLI now calls the independent maven.Resolve rather than declaration-only Scan. It assembles explicit default Central routing or ordered replacement -repo URLs, bounded HTTP access, target-environment JSON, total/resource deadlines and existing Result.ForScope projections. SDK defaults remain free of implicit network/host configuration. No local repository/settings discovery, build execution, vulnerability database, engine replacement or TanSpec integration was added.
- Dependency direction: cmd/scago only owns flags, source-root lifetime, network assembly and output; Maven semantics remain in maven, routing/metadata in mavenrepo, result validation/projection in inventory. os.Root confines module/parent access to the supplied source root. The Maven package has 14 non-test source files, largest 318 lines; responsibilities remain one ecosystem resolver. go list -deps ./cmd/scago contains no OpenSCA/MurphySec/TanSpec imports.
- First online failures and root causes: JUnit's Hamcrest 1.3 POMs declare legal ISO-8859-1, rejected by the initial UTF-8/ASCII-only policy. Added explicit Latin-1 conversion under original-byte bounds, retaining original-byte SHA-256; did not silently reinterpret arbitrary encodings. Guava and other published POMs retain commented-out extension examples. strings.Contains on build XML incorrectly treated comments as effective extensions; replaced it with structural XML inspection. Empty extensions and inactive profile extensions stay graph-neutral, while actual active extensions retain incomplete coverage. New regression cases exercise these exact distinctions. OS profile fields also needed lowercase XML tags; explicit Linux/Windows tests now assert selection.
- Evidence integrity: conditional declarations were receiving conditions after their IDs were created; use the existing inventory.WithOrigin rebinding to update IDs and all relation/decision references together. Each raw dependency now carries its section/record index. Descriptor validators receive the raw response digest before effective-model construction, preserving the correct snapshot in copied remote declarations. Keep raw scope expressions separate from the resolved scope used in graph propagation; preserve optional/exclusion details on omitted declarations and clear conflicting aggregate declared versions. Empty root projects are rejected; incomplete project identity retains known dependencies with coverage diagnostics.
- Controlled HTTP acceptance covers remote parent/BOM, root management of transitive versions, shared production/test descendants, non-propagated optional declarations, independent module winners, actual metadata range selection, invalid-first/valid-second repository recovery, resource timeouts retaining known components, strict environment configuration and output-file re-read. A populated fake ~/.m2 with an extra dependency does not affect the CLI; the requested remote 404 still yields exactly the known library and partial coverage. This fixture is isolated from the actual user home. Source symlink verification was attempted but skipped because this Windows account cannot create symlinks; runtime confinement uses os.Root, but a successful OS-level link/junction acceptance remains outstanding.
- External test command: SCAGO_PUBLIC_MAVEN_TEST=1 and SCAGO_PUBLIC_MAVEN_REPO=https://maven.aliyun.com/repository/central, then go test ./cmd/scago -run '^TestPublicRepository$' -v -count=1. It fetches unmodified published POMs, uses explicit JDK 17/Linux amd64, invokes the real CLI execution path, and fails on network/metadata gaps. Daily tests skip this opt-in test and use controlled HTTP repositories. A previous Central rerun hit HTTP 429 and consequently lacked metadata; that failure is recorded rather than reclassified as success or hidden with a local Maven fallback. Three-project final acceptance passed against the explicit public mirror, not a claim that Central availability is stable.
- JUnit 4.13.2: complete, 2 dependency components, 3 nodes, 3 relations, zero diagnostics. Exact component set is hamcrest-core/hamcrest-library 1.3. Root SHA-256: 569b6977ee4603c965c1c46c3058fa6e969291b0160eb6964dd092cd89eadd94.
- Guava 33.2.1-jre: complete, 6 dependency components, 7 nodes, 6 relations, zero diagnostics. Test asserts the full published dependency identity set, including the empty listenablefuture artifact version. Root SHA-256: 42817bdc1c0c8c737d6b411cfaf4a84769e7d271e879b016fd0850248a06dab5.
- Commons Lang 3.14.0: full result remains partial, 20 dependency components, 21 nodes, 33 relations. Exactly four actual extension declarations remain: easymock-parent:5.2.0, jmh-core:1.37, objenesis-parent:3.3 and jopt-simple:5.0.4; no metadata/unresolved-coordinate gaps are accepted. Other profile notices have CoverageNone. ExcludeDev projection is complete and retains commons-text:1.11.0 (provided) -> commons-lang3:3.13.0. An initial test incorrectly assumed all dependencies were test scope; inspecting the original POM confirmed the provided declaration, so the assertion now checks those two production-scope identities rather than dropping provided scope. This is an explicit unsupported-extension boundary, not equivalent to the complete supported cases. Root SHA-256: 110438863bad37c28f906bf87016e38c7a8c758ba321e09d11dc5a2363a8e79e.
- Targeted Windows verification: go test ./cmd/scago ./maven ./mavenrepo ./inventory ./sbom -cover -count=1 passed, coverage respectively 84.7%, 78.2%, 91.0%, 87.0%, 90.2%. Scoped go vet and git diff --check passed. A separately built scago.exe analyzed the unmodified JUnit POM via the public mirror, exited 0 and persisted/re-read a complete envelope with 2 components and 3 relations; temporary runtime files were removed. No full-suite or race run. Maven coverage remains below 80%; no general coverage threshold is claimed.
- Remaining acceptance: classify actual build extensions without executing project code; enforce budgets across aggregate modules/scenarios and bound recursive model depth; freeze complete public Git source projects and run the untouched old CLIs with aligned remote routes/target configuration. Existing replay tooling is still offline-only, so it has not performed this online parity check. Explain each discrepancy with source evidence and targeted assertions; do not introduce an automated comparator. The published-POM acceptance above does not complete full Git-project, engine parity, production replacement, merge or release acceptance. TanSpec matching remains a later consumer of the component engine.

## 2026-12-28 — Complex Maven models and order-independent reactor resolution

- User-selected scope: strengthen inheritance/BOM, profiles, multiple modules, transitive graphs and extension effects in the existing isolated worktree. TanSpec integration is deferred and its current goal is a parallel component analyzer, keeping the old engines and independent raw results. That future task is recorded in TanSpec TODO; no platform code or old-engine package was changed. No local Maven repository or automatic comparator was introduced.
- Reference semantics were traced in MurphySec's module/maven/resolve_context.go, reactor_models.go and model_capabilities tests, and OpenSCA's profile, reactor-property and BOM-availability tests. Regressions execute scago alone with immutable source fixtures and a controlled HTTP repository; native-engine source is semantic evidence, not a runtime oracle.
- Confirmed failures before changes: raw inheritance keys treated a parent expression and its literal child coordinate as different dependencies, losing inherited version/scope/exclusions; full model construction before module discovery requested a later sibling BOM from the remote repository; repeated reactor GAVs silently selected the last module; extension-only profiles did not trigger conditional graphs or retain profile attribution. A separate parent-property fallback test already passed for unknown/Windows/Linux targets, so no speculative property-fallback rewrite was made.
- Inheritance now compares interpolated group/artifact/type/classifier after final parent/user properties and builtins are available. Profile declarations remain ordered until that merge. Child declaration expressions and evidence remain intact, with child optional presence overriding inherited optional and exclusions merged. Regression also covers inherited management keys, direct management versus imports, first-import precedence, imported BOM property isolation and cyclic BOMs retaining known management.
- reactor.go owns the source-index lifecycle inside the Maven package. Discovery omits BOM management expansion, uses only selected module paths, and rebuilds provisional models until source identities/paths stabilize. A source parent discovered after its consumer can therefore supply properties for a nested module on a later pass. Provisional model/catalog caches are discarded before final effective models and graphs are built from the complete source index. Duplicate GAVs remain explicitly ambiguous: each module's own graph survives, while consumers retain their known dependency without borrowing either candidate's descendants. Discovery is bounded at 32 passes and reports incomplete coverage on nonconvergence. This is not a filesystem-wide POM search or a Maven installation/repository lookup. Remote parent metadata can be requested again between discovery passes; callers may compose the existing metadata cache, but this change does not add persistent caches.
- Structural extension inspection now supplies both profile relevance and active-extension diagnostics. Unknown extension-only activation forks independent target graphs, including suppression of default extensions by an otherwise graph-neutral profile; known inactive extensions produce no coverage gap. Actual extension execution/custom model semantics remain unsupported and explicitly incomplete.
- A second failing regression exposed a cycle returning to the project root: the root was outside the ordinary dependency winner table, so its GAV became an extra dependency instance. Ancestor detection now compares concrete version and variant, emits the cycle reason and retains the omitted raw declaration. A different version with the same GA remains eligible. Ordinary transitive profile graphs were also checked for independent node identities and absence of cross-condition relations; no scenario-engine rewrite was needed.
- New end-to-end CLI regression combines inherited OS-profile management, a later source BOM, a remote transitive dependency and saved Result JSON readback. The HTTP server asserts there are no remote requests for source models or unselected versions. SDK complex-model cases also serialize and strictly read back their results.
- Final targeted verification: go test ./cmd/scago ./maven ./mavenrepo ./inventory ./sbom -cover -count=1 passed with 84.7%, 84.2%, 91.0%, 87.0%, 90.2%; scoped go vet passed. The new test initially used a nonexistent typed status instead of the contract's string status; corrected the test declaration before evaluating behavior. No acceptance assertion was weakened to turn a resolver failure into success. Maven has 15 non-test files; largest effective.go is 348 lines, and the new reactor lifecycle stays within the ecosystem package without adding a parallel public API or reverse dependency.
- Explicit public-mirror rerun passed all three published-POM acceptance subtests: JUnit complete (2 components/3 relations), Guava complete (6/6), Commons Lang partial (20/33) for the same four actual extension declarations, with its production scope complete. Root hashes and identities matched the preceding record. No claim of Central reliability, full Git-source parity, full-suite/race verification, production replacement, merge or release is made. Aggregate module/scenario budgets, recursive model-depth limits, extension impact classification and complete real-source-project/old-engine acceptance remain open.

## 2026-12-28 — Resolve-wide budgets and accepted metadata snapshots

- Authorized scope: implement the first two proposed next tasks, shared Maven scan budgets and task-local accepted metadata reuse, in the existing isolated feat/core-convergence worktree at 514c712. Preserved the earlier uncommitted implementation. No old engine, TanSpec runtime, local Maven repository, persistent cache or automatic comparator was added or changed.
- Root causes confirmed with failing regressions before implementation: graph limits restarted for each module and scenario, so aggregate node/component/edge limits could be bypassed while reporting complete. Model limits counted completed models in caches reset by reactor discovery; recursively loading parents were not counted. One accepted parent was fetched three times across discovery/final construction, and an unchanged transitive POM was fetched again across conditional hypotheses.
- Ownership remains in the Maven package: projectSources owns a single Resolve's source snapshots and shared scanBudget; budget.go owns admission/allocation semantics; metadata_session.go composes accepted raw model and published-catalog reuse into the existing Repository reader. ResolveOptions gains MaxModelDepth, without a second resolver API or reverse dependency. Effective models, reactor indexes and coverage diagnostics remain local to each native hypothesis; the scenario explorer API is unchanged.
- MaxModels now bounds distinct attempted source paths and GAV/routing contexts across all rebuilds/targets, including failed and in-flight reads. Repeated identities do not consume additional admission slots. MaxModelDepth defaults to 128 and bounds parent/BOM construction plus nested module levels including the root; dependency depth remains independently bounded at 256. The root source is seeded from the bytes already validated by Resolve, avoiding a second filesystem read before discovery.
- Graph budgets span retained modules and completed target hypotheses. Nodes count raw occurrences, components count distinct identities including projects, and edges count effective plus omitted dependency records before consolidation. A child node and its edge reserve capacity together. Discarded mediation drafts and unresolved hypothesis drafts release graph reservations; model admissions persist because their reads actually occurred. This preserves exact-boundary range mediation and independent conditional graphs while bounding accumulated retained work. Normalization can reduce output counts, so the limits do not describe only final serialized totals.
- Exceeding a budget preserves the resolved prefix and reports mvn_resolution_limit with incomplete coverage. Task-wide unknown attribution cannot be hidden by a development-scope projection. A leaf descriptor at the exact dependency-depth boundary remains complete. If an effective identity cannot be validated because its parent construction was budget-blocked, that cause survives repository fallback as a budget diagnostic instead of MetadataInvalid. Conversely, an irrelevant relative-parent lookup blocked by model admission does not leave a diagnostic when an accepted reactor parent fully recovers the model.
- Accepted POMs are frozen per final route/resource/policy/credential identity, with original response SHA-256 and source-read notices. Each target rebuilds and revalidates the raw POM; a target-specific rejection uses the existing route/SNAPSHOT fallback without refetching different bytes from an accepted source. Failed, invalid and canceled reads are not stored. The early logical-GAV cache design was refined to physical-source keys so revalidation can preserve immutable bytes and route order together. Routing keys use lossless opaque-byte encoding before JSON hashing; key creation does not mutate caller-owned settings or expose credentials.
- Successful published catalogs, including valid empty catalogs, are reused separately from hypothesis-local reactor facts; failures/cancellation are not cached. Published-cache entry count is bounded by MaxModels, and reaching this optimization's capacity does not turn a successful read into missing evidence. Removed the CLI's redundant Versions callback, which queried the same native catalog already queried by the Maven resolver. A successful mutable-SNAPSHOT metadata selection is frozen only after its selected POM is accepted: future hypotheses keep the selected timestamp, while a missing/invalid selected POM can recover later. The existing base POM -> metadata -> selected POM -> next repository order remains in force.
- CLI exposes max-models, max-model-depth, max-graph-depth, max-nodes, max-components and max-edges. Zero uses SDK defaults; negative values are configuration errors. All six have controlled HTTP tests asserting a persisted/re-read partial Result containing known components and the budget reason, plus negative-value rejection. Overall cancellation returns no draft Result; a fresh scan after cancellation reads metadata normally.
- Added 22 test functions in maven/budget_test.go, maven/session_test.go and cmd/scago/budget_test.go, with table cases for aggregate modules/conditions, loading parents, parent/BOM/module depth, draft release, shared identity accounting, terminal-depth behavior, recovery without false coverage gaps, credential and opaque-byte key isolation, immutable-source revalidation/fallback, failure/invalid/cancel recovery, valid empty catalogs and caller ownership, per-Resolve lifetime, stable accepted SNAPSHOTs, failed SNAPSHOT recovery and native catalog reuse across hypotheses. No native-engine majority or component-count-only assertion is used as a correctness oracle.
- Final targeted Windows verification: go test ./cmd/scago ./maven ./mavenrepo ./inventory ./sbom ./versionaudit/mavenversion -cover -count=1 passed; coverage respectively 85.1%, 87.7%, 91.0%, 87.0%, 90.2%, 88.6%. Scoped go vet passed. Maven has 17 non-test files, largest effective.go at 359 lines. The two added production files own the same ecosystem resolution lifecycle; a separate generic session/model package would duplicate ownership. go list -deps ./cmd/scago contains no OpenSCA/MurphySec/TanSpec imports.
- Public acceptance was explicitly rerun through the real CLI path with SCAGO_PUBLIC_MAVEN_TEST=1 and SCAGO_PUBLIC_MAVEN_REPO=https://maven.aliyun.com/repository/central: JUnit complete (2 components/3 relations), Guava complete (6/6), Commons Lang partial (20/33), exactly the same four actual extension gaps and complete production projection. Root hashes and identities match the earlier record. This verifies the public mirror's published POM cases, not full Git-source or old-engine parity. No full-suite/race, merge, release or production switch was performed.
- Remaining boundaries: aggregate accepted-metadata bytes and process RSS do not yet have an independent hard cap; this iteration bounds model admission, per-resource bytes, model/module depth and retained graph records. Extension impact classification, large complete public source projects and untouched old-CLI online acceptance remain next tasks. TanSpec parallel-engine integration stays deferred in its existing TODO.

## 2026-12-28 — Extension model roles and complete public source acceptance

- Continued in the existing isolated feat/core-convergence worktree at 514c712, preserving earlier uncommitted work. Scope is Maven component parsing over public repositories. No TanSpec runtime, old engine, local Maven repository, automatic comparator, release or production switch changed.
- Root causes reproduced with failing tests: build extensions were immediately converted into model errors and inherited through every consumer, including dependency parents and BOM imports. This made Commons Lang's otherwise resolved closure partial. Plugin-based extensions and .mvn/extensions.xml were not inspected at all, so Guava's own bundle extension was incorrectly reported complete. The old single rule cannot distinguish these opposite errors.
- Extension declarations now remain inside effective models until graph ownership is known. Project/inherited and core extensions retain unknown-impact partial coverage; dependency-descriptor build extensions retain coordinates/source evidence as informational notices, and BOM build configuration does not leak into importers. This follows Maven 3.9.9 DefaultArtifactDescriptorReader's setProcessPlugins(false), not a coordinate allowlist or extension execution. Reference: https://github.com/apache/maven/blob/maven-3.9.9/maven-resolver-provider/src/main/java/org/apache/maven/repository/internal/DefaultArtifactDescriptorReader.java . Loading forms: https://maven.apache.org/guides/mini/guide-using-extensions.html .
- Added extensions.go within the Maven package, reusing existing POM fields, interpolation, source references and inventory diagnostics. Plugin handling includes child disabling, inherited=false, property expansion and pluginManagement injection only for declared plugins. Unknown profiles still use the native scenario explorer. Core configuration is read once before exploration, shared across modules/conditions, and confined to the nearest .mvn directory inside the supplied source FS. CLI still confines sources to the entry POM directory. XML structural validation is reused with explicit root/namespace parameters; byte/depth/element bounds, DTD/foreign-namespace rejection, UTF-8 BOM and EXTENSIONS 1.0.0/1.1.0 are covered. Read/validation failures retain known graphs as partial; cancellation remains an error. Extension JARs and project code are never fetched or executed.
- Daily regressions cover project versus parent versus dependency versus BOM roles for both extension forms; coordinate/profile/element/hash evidence; inactive profiles, disabled flags, unused and activated pluginManagement, inheritance controls and interpolated flags; core namespaces/BOM/comments/invalid XML/DTD/foreign namespaces; invocation-root isolation, unreadable/oversized configuration, and one read across module/conditional graphs. Controlled CLI tests persist and re-read both core/plugin partial results after exclude-dev, keep known dependencies and reject unexpected extension resource requests.
- Complete public Git checkouts were frozen outside the repository at C:/ISEC/Deving/scago-acceptance-20261228. Immutable commits: junit-team/junit4 05fe2a64f59127c02135be22f416e91260d6ede6; apache/commons-lang c8774fa74adbbbcd4e5f915ab6bc3aa10d877419; apache/httpcomponents-core 8fd744d10241e723159c2030f6476fbe903e6ca9; google/guava 0c33dd12b193402cdf6962d43d69743521aa2f76. Annotated release tags were resolved to commits rather than recording tag-object IDs. Root POM SHA-256 values respectively: 569b6977ee4603c965c1c46c3058fa6e969291b0160eb6964dd092cd89eadd94; 53967a8e3c6fd3d0ab60ea0877b18398045c49676f86442f956d820ba27bf55f; 29cd8a1cf9b3307ed4f9f06b33f9452b5070a4ceffcf18635e5e9b83b79fb7a7; 95cdac23c866cf2e75ad57db83d8b0fb343550b1574f8d95cea4f4ec219dc69d.
- Target environment: JDK 17, Linux/amd64, no extra explicit profiles or user properties; only explicit https://maven.aliyun.com/repository/central, project repositories disabled. The final executable scago-final.exe scanned the full unmodified checkout roots and saved raw *-final.json plus stderr outside each checkout. Results (projects/components/nodes/relations): JUnit complete 1/2/3/3; Commons Lang complete 1/20/21/33; HttpCore complete 5/22/77/118; Guava partial 6/104/143/259. Exactly one Guava coverage gap remains: guava/pom.xml declares org.apache.felix:maven-bundle-plugin:5.1.8 with packaging bundle. Its specific model/artifact-handler behavior is not implemented; known graphs remain intact. Guava is a boundary acceptance case, not a complete-resolution claim.
- public_sources_test.go independently verifies fixed commits and clean checkouts (including ignored files), freezes the target environment, invokes the real CLI execution path, saves and validates Result readback, and asserts module identities/versions, observed graph baselines, no cross-module/target edges, local reactor descriptor evidence, optional/scope behavior, path exclusions and arbitration. HttpCore's testing module retains direct optional conscrypt in the H2 module but only the direct test path in testing. Guava exclusions retain the source reactor dependency while omitting excluded published paths. Counts are observed regression baselines, not an independent correctness oracle.
- The first HttpCore acceptance assertion incorrectly attributed reactive-streams 1.0.3 -> 1.0.4 to root dependencyManagement and expected a second management reference. Source inspection shows no such management entry: httpcore5-reactive declares 1.0.4 and precedes RxJava 2's equally near 1.0.3 path. The implementation's nearest/first decision was correct. The test now verifies the winning source declaration and losing remote declaration/decision without inventing a management cause or changing mediation.
- The published-POM acceptance was updated with explicit semantic assertions: Commons Lang now complete with the original four dependency-extension sources still present as notices; Guava now partial with its previously missed root bundle extension, while the exact six dependency identities remain unchanged. JUnit remains complete. An additional exploratory Gson 2.11.0 checkout (828a97be0f8d58108b140b77df8dc76b657f4a87) produced partial coverage for proto/pom.xml's os-maven-plugin:1.7.1 across 16 target hypotheses (58 components, 1760 nodes, 2768 relations); it is not counted as a complete acceptance or added to the four pinned regression cases. No extension allowlist or profile change was used to clear these gaps.
- Targeted Windows verification passed: go test ./cmd/scago ./maven ./mavenrepo ./inventory ./sbom ./versionaudit/mavenversion -cover -count=1, with coverage 85.1%, 88.2%, 91.0%, 87.0%, 90.2%, 88.6%; scoped go vet passed. Online TestPublicRepository and TestPublicSourceProjects passed through the explicit public mirror, including expected partial assertions. Maven now has 18 production files; extensions.go owns extension semantics in the existing ecosystem lifecycle rather than introducing a parallel result or generic engine. No full-suite/race was run.
- Remaining work is specific unknown extension capability support, further public-source correctness cases and untouched old-CLI online capture/manual explanation. Public-mirror success does not establish Maven Central stability or old-engine parity. Aggregate metadata bytes/RSS, broader Maven semantics and the Windows symlink case requiring account privileges remain outside this acceptance. TanSpec parallel-engine integration remains deferred.

## 2026-12-28 — Verified bundle capability and independent public Maven captures

This entry supersedes the preceding Guava partial result for the reviewed 5.1.8 capability. All four approved tasks in this batch are implemented and verified within the boundaries below. Work remains in the existing isolated `feat/core-convergence` worktree, baseline commit `514c7123ccaa6c930c5f3bedd5f754f6cdb5e30c`, preserving earlier uncommitted changes. No old engine source, TanSpec runtime, local Maven repository implementation, automatic comparator, merge or release was added.

### Extension evidence and architectural choice

- Inspected the published `org.apache.felix:maven-bundle-plugin:5.1.8` JAR, source archive, `META-INF/plexus/components.xml`, and POM dependency declarations. The JAR registers a `bundle` DefaultLifecycleMapping and DefaultArtifactHandler with extension `jar`, no default classifier, language `java`, addedToClasspath=true and includesDependencies=false. Build-phase goal mappings do not execute during analysis. No additional Sisu/services registration was found in this JAR. This is a review of published component registrations and static declarations, not a claim to have audited all transitive bytecode. Reference: https://felix.apache.org/documentation/subprojects/apache-felix-maven-bundle-plugin-bnd.html . Artifacts remain outside Git in `C:/ISEC/Deving/scago-acceptance-20261228/extension-evidence`.
- Exact SHA-256: POM `abfe5e1d66f7e2679f05af7129830956079802400b54bdf7c1241b5aac63cb95`; JAR `28a5ca8bb7e2c34f667c6634221f7036a04597791d9a6e456eb26a4af2eb057b`; source archive `b0adfec4f0394e5158369e0c3cc63c9c46c78ba0958a826b9c76cd8fd55b5f9d`; registration XML `f9bf32f08ffaf83b7455ebb4e1c8c8b2fd388ac84510d91cfedaa2afa40602a2`. Runtime checks the exact POM and whole JAR bytes; it does not extract or load the archive. The XML digest records review provenance and is covered by the whole-JAR digest.
- A coordinate-only exemption would hide model uncertainty without implementing behavior. A generic extension executor would run project-selected code and add a second build lifecycle. Instead, `extension_capabilities.go` implements this reviewed declarative behavior and only enables it after both exact artifact hashes match, using the existing routed/bounded/retryable repository reader. It emits `mvn_extension_modelled` with declaration, POM and JAR evidence. The handler actually changes dependency identity and management matching; merely downloading a known coordinate cannot clear the diagnostic.
- Only explicitly enabled project/parent build/plugin forms without custom plugin dependencies are supported. Unknown versions, unresolved flags, custom plugin classpaths (including inherited/pluginManagement dependencies), core loading, missing/offline resources and byte mismatches remain incomplete. Other extensions retain their previous model-role treatment. Verification success is scoped to the Resolve session, routing and credentials; failures are not cached. No generic extension discovery, project execution or transitive plugin-classpath equivalence is claimed. A future extension adapter requires its own semantic review and evidence.
- The initial verification draft incorrectly discarded valid POM/JAR proof if closing an accepted response failed. It was corrected to preserve the accepted bytes and non-coverage cleanup warning, following the existing repository contract. Tests distinguish a valid-body cleanup warning from a failed/incomplete read, and cover later recovery after rejected bytes.

### Artifact identity and regression behavior

- `artifact_types.go` owns declared-type to physical extension/classifier conversion. Maven model inheritance and management injection retain the declared key; resolver conflict identities use the converted artifact variant. Thus test-jar and jar/tests share one winner, while raw type/classifier remain in declaration context and explicit project packaging remains in root-node context. Bundle has no default classifier. Existing built-in test-jar/java-source/javadoc/ejb-client/ejb/maven-plugin mappings share the same conversion path.
- Effective management now retains deterministic insertion/BOM order rather than iterating a map. Physical aliases use first nonempty version/scope and union exclusions, preserving the participating sources. This matches the resolver's separation of model keys from extension/classifier keys and first-value management: https://github.com/apache/maven-resolver/blob/maven-resolver-1.9.22/maven-resolver-util/src/main/java/org/eclipse/aether/util/graph/manager/ClassicDependencyManager.java . A functional alias case verifies a version supplied by the second alias, both exclusions, surviving descendants and all three unique decision evidence references. Its first assertion exposed a duplicated primary management reference; the merge now stores additional sources separately from the chosen primary source. Existing ordinary arbitration evidence is unchanged.
- Added daily regressions for unknown versions/flags/custom classpaths, inherited/managed classpath overrides, both digest mismatches, route fallback, offline/cancellation/size limits, accepted-proof reuse, changed credentials, cleanup warnings and failure recovery. Reduced real-source cases preserve an external component even when an unselected auxiliary POM declares the same GAV, and keep dependency coverage complete when unknown animal-sniffer/file or malformed compiler/JDK profiles only configure build properties. Existing shared-production-descendant tests retain both incoming paths and one expanded descendant edge; scope/exclusion winner semantics remain covered.
- Public tests retain their original module/version/graph/optional/exclusion/mediation assertions. Guava now additionally requires bundle packaging, exactly one modelled-extension notice, exact POM/JAR hashes and all three evidence references. All four source cases require zero coverage gaps, not merely matching counts.
- Maven now has 20 non-test Go files, largest `effective.go` at 341 lines. The two new production files own extension capability and artifact-type semantics within the existing effective-model/graph lifecycle, without a new public API or parallel result model. Splitting these into generic model/helper packages would separate private ownership and increase cross-package coupling, so the cohesive Maven boundary is retained. `go list -deps ./cmd/scago` confirms no OpenSCA, MurphySec or TanSpec dependency.

### Independent capture inputs and outputs

- Added `maven_capture.py` to the existing acceptance scripts; `run_scans.py` accepts explicit `--repository` and `--maven-environment` together. Each engine still gets its own full source copy, HOME and empty cache/local repository. Builds remain off. Target JDK/OS/profiles/properties are materialized for all engines. A loopback recorder serves the same first accepted 200/404/410 response bytes for each requested public resource, saves body hashes and attempts, and leaves transient/incomplete/oversized responses retryable. Accepted resources are recorded, not a claim to mirror every repository resource. No OS network sandbox is supplied. This is external acceptance tooling, not scago local-repository support.
- Offline report schema 2 is preserved; online report schema 3 adds original repository, environment and metadata-manifest digest. Raw inventories, original arguments, logs, exit codes and input/binary hashes stay independent. The script does not normalize IDs/paths/diagnostics across engines, compute differences or declare equivalence. A valid partial result remains partial; capture exit 0 only means usable artifacts were preserved.
- Final build is `C:/ISEC/Deving/scago-acceptance-20261228/scago-maven-verified.exe`, SHA-256 `0ca3b7d601c127a94f6cb9179f77ffdc012807a6b342a6ddb3ba6d01e8483554`. Frozen original CLI bundle remains `C:/ISEC/Deving/worktrees/scago-baselines/initial-20261228`: OpenSCA commit `9700b232afe41ad22131ae6df6fc81069d66d0b6`, binary SHA `660f69ea3c23e64c8716240388a0545d9f615cf3eaf67c457a07c670607ad9df`; MurphySec commit `beabd55cf62d2e55bbcd67b021bc7ce775e7dbd1`, SHA `aa07b581aa2ac35f757c727e8961cfb3bc54151bb56ef440ea75694136ad4c65`. No old CLI was rebuilt against candidate code.
- Source commits/root-POM hashes are unchanged from the preceding four-project record. Target is JDK 17, Linux/amd64, no extra explicit profiles/properties, public upstream `https://maven.aliyun.com/repository/central`. Final raw full Result readbacks are `<project>-maven-verified.json`; independent capture directories are `engines-<project>-maven-verified`, all under `C:/ISEC/Deving/scago-acceptance-20261228`, outside source checkouts. Each contains `input.json`, `report.json`, `metadata/manifest.json`, and per-engine `result.inventory.json`, `execution.json`, logs and explicit configuration. All original and copied source snapshots remained unchanged. Accepted resource counts were JUnit 3, Commons Lang 33, HttpCore 35, Guava 148.

| Complete pinned source | scago status / projects / components / nodes / relations | Frozen OpenSCA status / components | Frozen MurphySec status / components |
|---|---|---|---|
| JUnit 4.13.2 | complete / 1 / 2 / 3 / 3 | complete / 2 | complete / 2 |
| Commons Lang 3.14.0 | complete / 1 / 20 / 21 / 33 | partial / 20 | partial / 20 |
| HttpCore 5.2.4 | complete / 5 / 22 / 77 / 118 | partial / 22 | partial / 22 |
| Guava 33.2.1-jre | complete / 6 / 104 / 143 / 259 | partial / 102 | partial / 104 |

### Manual explanations, not count-based equivalence

- Read each raw artifact's sorted external PURLs independently. JUnit's two Hamcrest 1.3 identities, Commons Lang's 20 and HttpCore's 22 identities agree across the three engines. Guava's 104 external identities agree between MurphySec and scago, including tests/gwt/sources classifiers and distinct versions required by separate modules. OpenSCA's 102 omit failureaccess 1.0.2 and listenablefuture 9999.0-empty-to-avoid-conflict-with-guava from the external list because directory-wide POM discovery classifies their auxiliary `futures` POMs as project roots. Its 16 project identities also include Android/auxiliary entries, versus scago's six selected reactor modules. Frozen `sca/java/sca.go` and `reactor.go` visit undeclared directory POM roots as well as active modules. This is a scan-boundary/root-classification difference, not evidence that two fetched dependency descriptors are missing. The scago auxiliary-POM regression explicitly protects its entry-reactor contract.
- Both old engines mark Commons Lang partial for animal-sniffer profiles in commons-parent 39/58 and the malformed `[9` activation of commons-parent 58's jdk9-compiler profile. Captured XML shows animal-sniffer.signature is only consumed by signature-check plugin configuration and maven.compiler.release only by compiler configuration; neither changes this project's dependency graph. HttpCore's two old gaps are animal-sniffer in commons-parent 52 and httpcomponents-parent 13. Guava's five analogous old Maven gaps are commons-parent 39/42/51/52 and httpcomponents-parent 11; OpenSCA also scans integration-tests/gradle/build.gradle.kts and adds two unsupported Gradle-context gaps. scago's demand-driven profile reads and Maven-entry scope avoid treating those unrelated unknowns as dependency uncertainty. Dependency-relevant unknown profiles still explore separate scenarios and retain exhaustion/failure diagnostics.
- Graph cardinalities have different meanings. MurphySec records occurrence-tree nodes (Commons Lang 34 nodes, HttpCore 123, Guava 272), while scago shares selected component instances within each module/target (21, 77, 143). Commons Lang/HttpCore retain respectively 33/118 relations on both sides. Guava MurphySec has 266 relations: six duplicate component-pair edges from Guava to its ordinary children in guava-gwt, plus one repeated JUnit→hamcrest-core edge in guava-testlib. scago expands each selected shared instance once and retains incoming declarations, producing 259 relations. Per-module relation counts are MurphySec 141/99/20/6 versus scago 135/99/19/6 for gwt/tests/testlib/guava. OpenSCA's 380 Guava relations also include its broader project selection. These counts do not by themselves prove all condition/scope/source evidence equivalent.
- Standalone declaration/decision counts also differ (Guava scago 264/201, MurphySec 23/216, OpenSCA 29/308), reflecting omitted-declaration retention, model/graph stages and traversal/export contracts. No claim of complete per-declaration or all-graph parity is made. Specific functional expectations are tested directly; raw differences are preserved for further cases rather than rewritten to match an old engine.

### Verification and remaining boundary

- Passed `go test ./cmd/scago ./maven ./mavenrepo ./inventory ./sbom ./versionaudit/mavenversion -cover -count=1`: respectively 85.1%, 89.0%, 91.0%, 87.0%, 90.2%, 88.6%. Scoped `go vet` and `git diff --check` passed. No full-suite or race run is claimed.
- Passed `python -B -m unittest discover -s scripts -p 'test_*.py' -v`: 17 tests, including all-three-engine target/repository alignment, actual frozen body/absence/hash readback, transient and truncated-response recovery, input immutability, binary identity, independent partial outcomes and legacy offline behavior.
- Passed opt-in `TestPublicRepository` and `TestPublicSourceProjects` through the explicit public mirror: three published POM cases plus all four clean complete source cases, actual CLI execution, output save/readback and semantic assertions. The published Guava POM is complete at six components/seven nodes/six relations; full Guava source is complete at six modules/104 components/143 nodes/259 relations. Final standalone executable readbacks and all 12 independent engine executions also completed with valid captures. Mirror acceptance does not establish direct Maven Central availability or an independent Maven-build oracle.
- The approved batch is complete, but the overall multi-ecosystem convergence plan stays open. Unknown extensions (including the earlier exploratory Gson os-maven-plugin case), arbitrary extension side effects/transitive classpaths, broader settings and Maven cases, complete declaration/graph equivalence, aggregate metadata/RSS hard caps and the privileged Windows symlink test remain outside acceptance. TanSpec parallel-engine integration and vulnerability matching remain deferred to their existing tasks. No production engine replacement or automatic equivalence gate was introduced.

## 2026-12-29 — Maven workspace discovery and independent reactor resolution

### Boundary and architecture

- The single-entry resolver correctly analyzed its chosen reactor, but did not discover undeclared independent POMs elsewhere in a repository. This explained part of the Guava scope difference with OpenSCA. OpenSCA's directory discovery/profile ownership and MurphySec's per-task result isolation were useful references; a directory-wide GAV source registry would conflate independent projects, while suppressing nested Maven entry points after a directory match would omit undeclared projects. The implementation therefore separates structural path ownership from each reactor's dependency lookup.
- The existing `ResolveOptions` gains `Workspace`; no parallel public resolver or generic multi-ecosystem framework was added. Empty/`.` Path identifies the supplied workspace FS root. CLI `-workspace` requires a directory and retains the default single-entry behavior otherwise. `workspace.go` owns discovery, execution and publication; `workspace_ownership.go` owns structural declarations and independent entry selection. Both reuse Parse/readSnapshot, effective-model interpolation, profile scenario exploration and the existing graph resolver. Repository routes, credentials, raw descriptors and existing resource limits remain in the same session.
- Maven now has 22 production files; inventory has 24. Responsibilities were reviewed: discovery is Maven-specific because inactive profile properties, effective parents and reactor semantics determine ownership. Analysis metadata belongs to the existing shared result contract; it is not a new graph or Maven DTO hierarchy. The cohesive boundaries are retained rather than moving private lifecycle state into generic helper/model packages. New files remain below 500 lines; no dependency on OpenSCA, MurphySec or TanSpec appears in `go list -deps ./cmd/scago`.

### Selection, isolation and partial outcomes

- Walk conventional `pom.xml` paths deterministically; record skipped VCS directories and untraversed links. Unreadable directories/files and bounded parser failures retain their paths and cause categories. Invalid XML with completely read bytes retains its original SHA-256; oversize/unreadable input does not invent an accepted snapshot. Source loading now exposes its snapshot internally through one common implementation, retaining the pre-existing successful-source cache semantics.
- Structural ownership includes ordinary modules and every profile's module declarations, including disabled/inactive profiles with their own properties. Existing effective parents and user properties supply interpolation; only completed conditional branches commit paths. This probe does not resolve BOM management or dependencies. Unresolved boundaries retain independent candidates with an explicit incomplete diagnostic. Declared custom XML module paths are read through the same bounded source loader.
- Unowned POMs become entries even when nested below a selected module directory. Rootless ownership cycles select a deterministic cycle member, cover its descendants and retain cycle diagnostics, including when another independent acyclic project exists. Inactive modules remain unselected; they are not promoted to independent roots. A shared module can belong to multiple entries.
- `resolveGraphs` is the common core for both modes. Each entry/target receives its own effective models, reactor GAV index and mediation state; nearest `.mvn` discovery is entry-specific. Raw accepted sources/descriptors can be reused without granting cross-entry GAV substitution. Explicit relative parents remain valid, and a published dependency matching another independent source project still reads the published POM. `maven_entry` joins module/scenario/scope occurrence context, isolating shared-module instances, declarations and decisions across entries.
- Both structural and active module traversal now share `modulePath`, including source-relative basedir expressions and rejection of unresolved/escaping paths. A graph retention limit must not reclassify an activated source as inactive: selected-model paths are collected independently of retained graph nodes. Invalid discovered source roles/reasons are also preserved rather than overwritten by a successful selection label.
- Invalid entry POMs or local resolution failures produce a failed per-entry summary while other entries continue. Cancellation and invalid global configuration still return an error without a published result. All entries failed with no facts yields failed; mixed outcomes yield partial; fully discovered empty workspaces yield complete/CLI exit 3. In workspace mode valid retained project graphs make a partial result usable with exit 1; all failed entries return exit 2 after saving diagnostics. Consumed source components count as dependencies even when their component facts are normalized into ProjectComponents.

### Shared contract and verification

- Optional `Document.analysis` survives both internal JSON formats, normalization and origin binding. It records workspace root, discovery completeness, path roles/reasons/snapshots/declaring owners, and independent project statuses/selected modules/diagnostic codes. Single-entry output omits it. Deep cloning protects caller slices. Readback rejects missing owners, duplicate/invalid inputs or entries, entries without statuses, invalid statuses and missing/duplicate/unselected module references. Result completeness includes discovery and entry outcomes. Scope projection retains original project statuses and cannot erase discovery or entry failures; eligible dependency-only gaps can still be projected through the existing contract.
- Cross-analyzer `Merge` leaves discovery plans in independent Results rather than inventing a combined plan. CycloneDX remains a standard fact export and does not preserve execution-analysis metadata. No automatic comparator, old engine modification, local Maven repository, vulnerability matching or TanSpec integration was introduced.
- Daily tests use in-memory inputs and controlled HTTP: inactive module ownership, inactive-profile/parent/user properties, nested independent POMs, custom XML and basedir paths, same-GAV independent source versus published dependency, distinct same-GAV reactor BOMs managing a shared consumer to versions 1 and 2, shared-module occurrence isolation, ownership cycles with descendants and independent controls, missing/invalid/unreadable sources, source/model/graph limits, cancellation, entry-specific core extensions and CLI save/readback/overwrite refusal. Internal JSON tests reject contradictory completeness and invalid analysis references. Initial compilation found naming collisions with the existing exclusion constant and test fixture helper; workspace-specific names were used, preserving the original scope and fixture behavior.
- Passed `go test ./cmd/scago ./maven ./mavenrepo ./inventory ./sbom ./versionaudit/mavenversion -cover -count=1`: 86.0%, 89.9%, 91.0%, 87.7%, 90.2%, 88.6%, respectively. Matching `go vet` and `git diff --check` passed. No full-suite or race run is claimed.
- Passed opt-in `go test ./cmd/scago -run '^TestPublic(Source|Workspace)Projects$' -count=1` with the unchanged four clean commits from the preceding record, explicit Aliyun Central mirror and JDK 17/Linux/amd64. The original single-entry counts and semantic assertions still pass. Workspace assertions additionally require correct independent entry paths, entry/module/scenario edge isolation, Android/JRE source evidence and published-descriptor evidence for the consumed failureaccess component.
- A fresh standalone executable was built in a temporary directory and invoked as a process for each of the four complete source repositories with `-workspace -format scago-result-json -out ...`; all exited 0, and each saved JSON was read back. Outputs remained outside the clean source checkouts and were temporary verification artifacts. Workspace observations are:

| Pinned source | Independent entries | Source component identities | External components | Nodes | Relations | Status |
|---|---:|---:|---:|---:|---:|---|
| JUnit 4.13.2 | 1 | 1 | 2 | 3 | 3 | complete |
| Commons Lang 3.14.0 | 1 | 1 | 20 | 21 | 33 | complete |
| HttpCore 5.2.4 | 1 | 5 | 22 | 77 | 118 | complete |
| Guava 33.2.1 | 5 | 14 | 102 | 211 | 380 | complete |

- Guava adds `android/pom.xml` plus the three `futures` entry POMs to the original root reactor. Its 104-to-102 external-list change is classification, not dependency loss: failureaccess 1.0.2 and listenablefuture 9999.0-empty-to-avoid-conflict-with-guava are both source identities and consumed dependency instances; tests require both roles. Independent futures source does not replace the published descriptor. The Android reactor adds its selected source modules and graph contexts. These workspace counts do not establish parity with all old engine nodes, Gradle contexts or per-declaration records; no new old-engine capture or independent Maven-build oracle was run in this batch.
- This completes the approved Maven workspace fusion batch. Unknown extensions/generated modules, broader settings/Maven semantics, privileged Windows symlink behavior and aggregate memory/metadata hard caps retain their prior acceptance limits. Cross-ecosystem discovery extraction waits for another ecosystem; TanSpec parallel-engine integration and vulnerability matching remain separate TODOs. Work stays in `feat/core-convergence`; no commit, merge, push, release or worktree cleanup was performed.

## 2026-12-29 — 默认目录发现、子 POM 选择事实和逐层父模型激活

- 按用户确认的组合方案继续在独立 `feat/core-convergence` 工作区实施。CLI 指定目录默认发现全部 POM，不再需要早期 `-workspace` 开关；直接指定 POM 文件保持单入口，SDK 沿用 `ResolveOptions.Workspace`。根 README、Maven README 和原 TODO 已同步当前行为，前一批显式开关验收仅作为历史记录。
- 先核对 MurphySec `module_profiles_test.go`、`target_environment.go`、`resolve_context.go` 和 OpenSCA `profile_boundaries_test.go`、`reactor.go`、`pom.go` 的既有规则。保留普通/激活 profile 的模块可达性判断；对纳入的当前 POM 先处理本层 profile，再沿 `<parent>` 链逐层处理，随后合并继承。激活状态不按同名 ID 自动传播，父模块声明不继承给子 POM，聚合关系不产生模型继承。显式禁用优先且不依赖参数顺序；未知目标事实不使用宿主机补齐，已知 false 合取项先否决未知条件。
- 根因一：原 `InputUnselected` 只表示最终模块列表没有该路径，无法区分确定未激活、未完成探索和选中后解析失败。新增完成场景的原生模块选择轨迹，选择在读取/深度检查前记录，仅在场景完成后接纳；图保留条数和 provisional 分支不能作为激活证据。`inputs[].selections` 按入口记录 active/conditional/inactive/unexplored、原因与条件，`projects[].selection_complete` 描述探索及相关模块边界。缺失、损坏、深度受限的已选输入仍保留选择事实；成功构建模型的模块列表单独保留。
- 信息级 `mvn_module_selection` 从同一份选择事实派生，包含入口、POM、状态、原因、完成条件和模块声明证据；证据保留声明 POM 摘要、原始路径及 `profiles/<id>/modules/<index>`，没有伪造源码行号。共享模块按入口保留不同状态，只要其他入口使用它，就不发布全局 inactive 提示。未激活输入的读取/归属问题暂存，不降低选中图的覆盖；激活后缺失/损坏仍报告 partial。全局目录发现失败继续影响覆盖。
- 默认 `java>=7/v1` 的目标域没有新增 JDK 上限。Java 99 激活和父子共享同一未来 JDK 条件均有回归；探索截断、未知模型扩展或模块路径边界不完整时，未出现的输入记录 unexplored，不能冒充 inactive。输入选择不完整不能被 development/direct 范围投影消除。JSON 保存读回校验拒绝重复/无效入口选择、无完成条件的确定结论、没有完整选择边界支撑的 inactive，以及把 unexplored 改存为整体 complete。新增切片深拷贝测试。
- 根因二由失败用例先复现：结构发现仅处理身份有效的 POM。未激活 owner 的 XML 可读但缺少 artifactId 时，它声明的孙模块丢失归属，被错误提升为独立入口并解析依赖。现按原始模型是否成功解析决定能否读取结构声明，身份错误仍留在原校验边界；不使用目录剪枝或特定坐标豁免。增加 inactive owner 与 selected-invalid owner 两个控制用例；后者保持失败入口及 unexplored 子模块，不将其伪装成独立成功。
- 公共验收新增 `selection_complete` 断言后，首次在 Guava 失败：整体图 complete，但新轨迹重新按原始扩展声明推断未知，忽略了 bundle 的已验证能力。该重复分类方法已撤掉；现在复用各项目依赖图最终的模型/扩展诊断来判断选择边界，保留未知扩展的不完整结论。没有新增扩展允许列表或重复验证请求。增强后的公共断言重跑通过。
- 新增 `workspace_selection.go` 只负责 Maven 选择轨迹汇总和诊断投影，未建立通用 profile 判断器；原 profile/继承/仲裁调用链继续是权威实现。Maven 23 个、inventory 24 个非测试文件已按职责复核：仍分别围绕同一生态解析生命周期和公共清单契约，保留包内聚合；最大手写源文件小于 500 行。`go list -deps ./cmd/scago` 确认无 OpenSCA、MurphySec 或 TanSpec 导入。
- 受控日常回归覆盖默认/显式/禁用选择、同名父子隔离、三层父模型的本层默认抑制、子 profile 属性选择父版本、父模块不继承、共享模块、inactive owner 下的后代、缺失/损坏输入、模型深度及图保留边界、未知模型效果、探索截断和未来 JDK。CLI 两种内部 JSON 格式均实际保存读回，inactive 缺失/损坏输入只产生 info/coverage=none，保持 complete；无外部依赖时退出码仍为 3。
- 最终定向 `go test ./maven ./inventory ./cmd/scago ./sbom ./mavenrepo ./versionaudit/mavenversion -count=1 -cover` 通过；覆盖率依次 91.6%、87.9%、85.8%、90.2%、91.0%、88.6%。同范围 `go vet` 通过。没有运行全量或 race。
- 使用前批相同四个固定、干净公共源码提交、显式 Aliyun Central 镜像和 JDK 17/Linux/amd64，`go test ./cmd/scago -run '^TestPublic(Source|Workspace)Projects$' -count=1 -timeout=20m` 通过。另在临时目录构建真实 scago.exe，逐个以目录路径启动、保存并读回 JSON：JUnit (1 入口/1 源身份/2 外部组件/3 节点/3 关系)、Commons Lang (1/1/20/21/33)、HttpCore (1/5/22/77/118)、Guava (5/14/102/211/380)，均 exit 0/complete 且选择边界完整。源码验收前后保持干净；临时产物已随验证清理。另用真实进程验证 inactive 缺失/损坏 POM 为 exit 3/complete、两条信息诊断。
- 当前变更只影响 scago 的 Maven 目录发现、选择事实及其公共结果契约。旧引擎、TanSpec、漏洞匹配、本地 Maven 仓库和新的自动比较器均未接入。本批没有重新采集旧引擎、执行 Maven 构建或证明整个生态等价；未知扩展、生成模块和更广 Maven 语义仍保留既有验收边界。工作保留在独立分支，未提交、合并、发布或清理工作区。

## 2026-12-29：Maven relocation 与模块选择原因细化

- 用户批准上一轮建议后，继续在独立 worktree `scago-core-convergence`、分支 `feat/core-convergence` 实施。保留已有未提交工作；本批只增强 scago。语义缺口审计先完成 relocation 这一项，未关闭整个 Maven 生态验收。
- 查阅 OpenSCA `opensca/sca/java` 和 MurphySec `module/maven` 当前原生 Maven 路径，均未找到 relocation 专门处理，不能将缺口直接迁入。依据改用 Maven 3.9.9 的 [ArtifactDescriptorReader](https://github.com/apache/maven/blob/maven-3.9.9/maven-resolver-provider/src/main/java/org/apache/maven/repository/internal/DefaultArtifactDescriptorReader.java)、[RelocatedArtifact](https://github.com/apache/maven/blob/maven-3.9.9/maven-resolver-provider/src/main/java/org/apache/maven/repository/internal/RelocatedArtifact.java)、Resolver 1.9.22 [DfDependencyCollector](https://github.com/apache/maven-resolver/blob/maven-resolver-1.9.22/maven-resolver-impl/src/main/java/org/eclipse/aether/internal/impl/collect/df/DfDependencyCollector.java) 和 [迁移指南](https://maven.apache.org/guides/mini/guide-relocation.html)。此结论限定原生 Maven 路径，不推断所有外部构建调用行为。
- 根因是 POM 未建模 distributionManagement/relocation，图在依赖描述确认前就确定冲突身份。先建立失败用例，观察到旧描述文件的 stale 依赖被展开、缺失目标/迁移环被误报 complete。现以消费描述文件为边界，先确定迁移后 GAV 再裁决；保留 type/classifier、原始声明和逐步 `replacement` 证据。目标管理的版本、范围、scope 和排除继续参与原链路；仅版本迁移不重新覆盖迁移版本。父 POM、BOM 和源码项目/reactor 不重写身份，relocation 不继承给子模型。
- `loadModel` 统一原始描述探测与完整有效模型校验，沿用同一仓库回退、身份校验、来源冻结和模型准入，不另建下载器或缓存。普通、可直接核验身份的原始 POM 先探测是否可能迁移，只为选中版本构建完整模型；属性身份或潜在迁移仍通过有效模型确认。所有迁移/目标管理步骤共享 visited 与既有模型深度限制。迁移失败保留已知身份及其他依赖，不回退使用旧闭包。无法读取冲突声明的描述文件时，不能证明它只是旧身份的失败版本，保留原声明证据及不带确定组件归属的覆盖缺口，范围投影不猜测消除。
- 公共项目验证捕获并修正的错误方案如下，后续不得重复采用：

| 错误方案或遗漏 | 实际失败 | 最终处理 |
|---|---|---|
| 将 XML 名称 relocation 全局视为单值 | Commons Lang 的 EasyMock 5.2.0 包含多项合法 shade relocation，变为 metadata_invalid | 仅 distributionManagement 下的 relocation，以及 project/profile 下的 distributionManagement 按新增单值规则校验；新增 shade/重复迁移控制用例 |
| 为每个声明提前构建完整描述模型 | Guava 的失败版本引入 java.home/src.zip 等无关条件，目标探索膨胀、变为 partial | 先探测原始描述，选择后才展开普通有效模型；回归断言失败版本不引入场景/节点 |
| 迁移后不重新应用目标管理 | 受控用例应选择 current:2，却得到 current:1 | 依赖重新进入已有目标管理，保留管理证据 |
| 将目标管理的范围提前压成一个软版本 | 直接 current:3 与迁移目标管理 [1,3) 并存时错误 complete/current:3 | 保留硬约束参与原仲裁，重建时尊重已裁决的目标版本；失败用例修复为 current:2 |
| 用完整依赖图根诊断判定模块选择边界 | 缺失导入 BOM 将确定未激活的模块改为 unexplored | 采用 BOM/依赖前的源码发现模型，加上最终验证的项目/核心扩展影响；保留真正未知的 parent、模块或扩展边界 |
| 将 profile 的 distributionManagement/relocation 注入有效模型 | 最终核对发现 Maven ModelMerger 的合并链不处理 relocation，原实现可能多报迁移组件 | 删除 profile 注入规则；新增 profile 注入/父继承不发生迁移的控制用例，保留 profile 属性参与本层迁移目标展开 |

- profile 选择器直接记录禁用、无激活、条件失败、默认抑制及抑制方；仅完成场景的记录用于报告。模块原因链沿既有声明归属追溯上级，保留直接及阻断祖先声明证据。没有新增第二个激活判断器、输入状态或结果格式；具体原因由 Maven 拥有，公共 inventory 继续使用原有 reason/diagnostics/DecisionReplacement 契约。条件性模块保留选中条件，未完成探索仍不能证明 inactive。
- 同时以失败用例确认 activeByDefault 与 JDK/OS 条件并存时的遗漏：条件 false 后原代码没有进入默认候选，误将模块记为 inactive。按 [Maven ProfileSelector](https://github.com/apache/maven/blob/maven-3.9.9/maven-model-builder/src/main/java/org/apache/maven/model/profile/DefaultProfileSelector.java) 恢复默认回退，仍受本层其他激活 profile 抑制；显式禁用的默认 profile 不再触发无关分支需求。原有父子隔离、未来 JDK、未知事实符号探索及截断规则继续回归通过。
- 新增受控 HTTP/内存回归覆盖连续/分组/属性迁移、profile 属性及非注入边界、原始声明与逐步证据、最近/同深度仲裁、目标硬范围和管理、scope/exclusions、物理 classifier、旧闭包隔离、父/BOM/源码角色、缺失/无效目标、自环/多节点环及深度边界。父继承与 profile 非注入依据为 [Maven ModelMerger](https://github.com/apache/maven/blob/maven-3.9.9/maven-model/src/main/java/org/apache/maven/model/merge/ModelMerger.java)，不能仅从原始 XML 结构推测有效模型行为。CLI 的完整/缺失目标、两种内部 JSON 均保存并读回；缺失目标保持 partial 和替换事实。未激活 POM 的 CLI 原因也在保存读回后断言。
- 最终定向 `go test ./maven ./inventory ./cmd/scago ./sbom ./mavenrepo ./versionaudit/mavenversion -count=1 -cover` 通过，覆盖率依次 **91.9%、87.9%、85.8%、90.2%、91.0%、88.6%**；同范围 `go vet`、gofmt 与 `git diff --check` 通过。未运行全量或 race。Maven 现 25 个、inventory 24 个非测试文件，职责仍为同一生态解析生命周期及公共结果契约；新增 relocation/原因投影文件不引入通用框架，所有手写生产源文件小于 500 行。`go list -deps ./cmd/scago` 确认没有旧引擎或 TanSpec 导入。
- 最终以既有四个固定公共提交、JDK 17/Linux/amd64、显式 Aliyun Central 镜像运行 `go test ./cmd/scago -run '^TestPublic(SourceProjects|WorkspaceProjects|Relocation)$' -count=1 -timeout=20m`，全部通过；原单入口和仓库模式的身份、节点、关系和选择完整性断言保持。新增公开 `ant:ant:1.7.0` 消费用例 complete，迁移至 `org.apache.ant:ant:1.7.0` 并包含 ant-launcher，2 组件/3 节点/2 关系。另在临时目录实际构建并启动 scago.exe，以目录路径审计该消费项目并保存读回：exit 0/complete、1 条 replacement；临时产物已清理。镜像结果不冒称 Central 可用性保证。
- 本批未重新采集旧引擎或加入新真实源码项目对照，不能声称新增语义已经证明三引擎全面等价。未知扩展、构建生成模块、更广 Maven 语义、累计元数据字节和进程内存边界仍按既有任务继续。未接入本地 Maven 仓库、TanSpec、漏洞匹配或自动比较器；没有提交、合并、发布或清理独立工作区。

## 2026-12-29：决策值类型与 SDK 查询契约修复

- 用户选择方案 1，继续在 `scago-core-convergence` / `feat/core-convergence` 修复；保留原有未提交工作。范围为 inventory 决策契约、Maven 图输出及调用方验证，未修改旧引擎或 TanSpec。没有新增生产包；inventory 24 个、Maven 25 个非测试源文件仍分别负责公共清单契约与 Maven 解析生命周期，本批未增加生产源文件，最大手写生产文件分别为 292/371 行。
- 先在原连续迁移用例增加统一查询断言，实际复现失败：图已选择 current@2，`DeclarationResolutions` 却返回 `Version:fixture:current:2`、`Conflict:true`。根因是 Maven 用 `DecisionReplacement.Original/Effective` 存 GAV，而共享查询统一按版本处理，并将连续步骤误当作互相竞争的最终结果。原测试只验证引用、图和序列化，未验证下游决策查询，因此未发现契约错位。
- 对比了显式值类型、独立 relocation 类型、将坐标放附加信息三种方案。采用用户确认的显式值类型：`Decision.ValueKind` 使用公共常量 version/package；package 值为完整 PURL，保留版本、type/classifier。Go 调用方省略类型仍按版本解释，Normalize 补齐类型，避免隐式/显式版本观察产生相同 ID 却无法去重的记录。决策身份包含值类型，附属声明身份包含包路径起点 SubjectPURL，WithOrigin 复用原有完整引用重绑定。
- Maven 仍由原生有效模型、依赖图与仲裁负责选择。图投影复用同一个 artifactPURL 身份构造器，逐步写 package replacement；迁移间重新管理版本、最终冲突赢家改变版本时，明确增加 package mediation 连接，避免共享层猜测缺失步骤。原始版本表达式到最终版本仍有独立 version 决策，原声明及描述文件证据保留。未给公共 inventory 加 Maven 管理、profile 或图解析规则。
- `DeclarationResolutions` 按显式声明和实例关联，校验无序步骤是否构成从 SubjectPURL 到最终组件的完整、无环、无分叉路径，并核对最终版本。返回 Version/PURL/ComponentID/NodeID 和 DecisionIDs；重复/错误身份、断链、分叉、循环、版本不一致均标记 Conflict，清空未经确认的生效值，保留证据。不把缺失描述文件等解析不足变成公共查询 error。独立声明的节点表示 owner，不能据此冒认依赖身份；其明确版本或排除信息继续可查。
- 内部 Document 和 Result schema 升为 **1.1**：旧读取器忽略未知 value_kind 后会重新将坐标当作版本，不能把此语义变化继续标为 1.0。当前读取器拒绝其他版本，不增加历史结果迁移或猜测类型的兜底；旧结果应保留并交由对应版本读取，或重新分析。调用方接入时需要固定包含新契约的版本；旧引擎仍使用各自固定依赖，不受本工作区代码影响。组件/节点身份算法未改，声明及决策 ID 的新生成和来源重绑包含新增语义，调用方应始终将其视为不透明引用。
- 新增回归覆盖无版本变化的更名、仅版本迁移、连续迁移、管理夹在两次迁移之间、最近/先声明仲裁、硬范围、属性原文、qualifiers、缺失目标保留 partial、乱序/重复步骤证据、断链/分叉/循环、错误实例/重复身份、版本矛盾、独立声明 owner 隔离、排除、未知值类型和非法 PURL。JSON 1.0 拒绝、1.1 保存读回和两来源合并后独立查询均有断言。
- `maven/sdk_resolution_test.go` 使用外部 `maven_test` 包，仅通过公开 Resolve、仓库装配和 inventory API 验证受控 HTTP → Maven 原生解析 → Result JSON 保存读回 → 宿主来源绑定 → 统一查询；不依赖包内私有函数或旧引擎。CLI 两种内部格式的完整/缺失目标保存读回也校验查询身份与版本。
- 最终定向 `go test ./maven ./inventory ./cmd/scago ./sbom ./mavenrepo ./versionaudit/mavenversion -count=1 -cover` 通过，覆盖率依次 **91.9%、88.8%、85.8%、90.2%、91.0%、88.6%**；相同范围 go vet 通过。依赖检查确认 inventory 不依赖 Maven、CLI 为组合入口，无循环或 OpenSCA/MurphySec/TanSpec 导入。没有运行全量或 race。
- 最终使用原四个固定公共提交、JDK 17/Linux/amd64 和显式 Aliyun Central 镜像运行 `go test ./cmd/scago -run '^TestPublic(SourceProjects|WorkspaceProjects|Relocation)$' -count=1 -timeout=20m` 通过。公共源码两种模式在既有身份、图和选择断言外，新增所有已报告决策的共享查询无冲突且具备身份/版本的断言；图规模保持既有基线。公开 Ant 的同版本更名查询也与迁移后图一致。镜像结果不保证 Central 可用性，本批未重新采集旧引擎或证明全生态等价。
- README、inventory/Maven 文档和原 TODO 同步契约及验收边界。工作留在原独立 worktree，未提交、合并、发布、替换引擎或清理工作区。

## 2026-12-29：P0～P3 迁移仲裁、复杂回归、SDK 与新增公共项目

### 根因、规则与架构

- 按用户“实施全部”完成本批，在既有隔离 worktree/`feat/core-convergence` 保留原未提交内容。先沿公开 Resolve → 有效模型/管理 → 描述文件迁移 → BFS 图收集 → 版本固定点 → 图投影 → Result 保存读回/查询检查调用链，随后只在 scago 修改。两旧引擎及 TanSpec 保持原状。
- P0 首个真实缺口：`old@1 → current@1` 与 `current@[2] → last@3` 在原图中被分成 current、last 两组，错误保留 current@1 及其后代。Maven Resolver 的 ConflictMarker 会合并节点及迁移链的物理身份；只对最终 GA 做最近/先声明不足以表达该规则。选择“模块内完整别名组与版本共同收敛”，没有给 inventory 增加 Maven 冲突规则，也没有在投影层事后删组件。
- 新增内部 `graph_aliases.go` 管理当前模块固定点的物理 key 并集和候选选择。保留声明顺序、父实例与原始范围；仅接纳最终可达 owner 的候选，排除被淘汰子树的约束。普通组继续原版本规则；存在迁移的组按全部物理 type/classifier key 合并，选择完整 Artifact，不跨入口、模块、条件或调用共享。范围重选后再次读取/核验该版本的迁移，只有匹配最终身份的获胜声明提供后代及排除项。全组不收敛时仅保留不变选择，变化项未知并带诊断；中间草图释放原图资源计量。
- 原生 Maven 3.9.9 / Resolver 1.9.22 合成项目确认：同一父实例的别名兄弟优先更高的可接受版本；不同父实例、相同深度保持首项；更近路径优先。硬范围可将已迁移到 last@3 的范围请求重新选回 current@1，不能只复用首次迁移的目标闭包。依据为 [ConflictMarker](https://github.com/apache/maven-resolver/blob/maven-resolver-1.9.22/maven-resolver-util/src/main/java/org/eclipse/aether/util/graph/transformer/ConflictMarker.java)、[NearestVersionSelector](https://github.com/apache/maven-resolver/blob/maven-resolver-1.9.22/maven-resolver-util/src/main/java/org/eclipse/aether/util/graph/transformer/NearestVersionSelector.java) 和 [DfDependencyCollector](https://github.com/apache/maven-resolver/blob/maven-resolver-1.9.22/maven-resolver-impl/src/main/java/org/eclipse/aether/internal/impl/collect/df/DfDependencyCollector.java)。此前“old first 选 1”的别名测试预期错误，已依据原生证据改为 2，并保留不同父路径两种顺序控制。
- 原生两种直接声明顺序还确认：即使后一个别名提供获胜版本，最终 scope 保留第一条直接声明；获胜声明提供排除项。原 finalizeScopes 最后一条覆盖第一条，已修正。原始声明 scope/exclusions 不改写，最终节点 scope 向后代传播。跨 GA 的冲突赢家通过原 package mediation 路径连接，公开查询继续核验最终身份与版本。
- 新增负向测试又复现互斥 `[1]`、`[2]` 被别名重新覆盖：过滤掉未知版本候选，也丢掉了它们的硬约束。修复为“身份已知的候选保留约束，只有具体合法版本能获胜”。接着暴露原未知版本图的多个入口会创建相同节点 ID；原收集器仅共享有版本的赢家。现同一选择组共享唯一的未知版本节点，不展开描述文件，保留各入边/声明及部分覆盖。普通组与迁移组均回归，不发布任意旧版本、旧后代，统一查询不把未知恢复成具体版本；独立 known 组件保留。
- 新增生产文件仅 `graph_aliases.go`，Maven 共 26、inventory 24 个非测试源文件。职责复核仍为 Maven 同一解析生命周期、公共结果契约，未因文件数拆出循环依赖或通用框架。最大生产文件为 graph.go 396 行、inventory/identity.go 292 行。`go list -deps ./cmd/scago` 无 OpenSCA/MurphySec/TanSpec 导入，未引入新外部模块或公开接口。

### P1、P2 与失败尝试

- `relocation_mediation_test.go` 覆盖原/目标别名及重新迁移、范围重选闭包、同身份范围、无交集范围、变动固定点选择未知、物理 classifier 独立。`relocation_combinations_test.go` 交叉继承/BOM 自身属性、硬范围、JDK profile、激活/未激活模块、同仓不同模块版本、获胜排除及首条直接 scope；两种顺序均验证最终闭包、声明查询与 JSON 读回。
- 外部 `maven_test` 的 `sdk_workspace_test.go` 仅通过公开 API，经受控 HTTP → Resolve → Result JSON 保存读回 → DirectOnly 投影/查询，验证缺失模块入口 partial、独立入口 complete、共享包逐入口决策不丢失、返回视图及 Analysis/Declaration 的深拷贝。取消用例等待实际请求开始再取消，要求及时返回 context.Canceled 且不发布组件；后续全新 Resolve 成功，取消和资源状态不跨调用泄漏。沿用已有 `sdk_resolution_test.go` 的公开仓库及查询断言，不复制生产逻辑。
- 首次范围用例将同一 GA/type/classifier 的两个范围都写在同一直接依赖列表，实际先在有效模型合并，不能验证图仲裁；改为第二条通过 bridge 引入。首次凭“同深度先声明”推测别名版本选择也被原生 Maven 否定，已撤销错误预期。负向冲突的两次失败分别定位约束丢失、未知 occurrence 重复，均先复现再修根因，未用输出去重或忽略校验错误掩盖。
- 原生 oracle 放在 `C:/ISEC/Deving/scago-acceptance-20261228/native-oracle-3.9.9`；Maven 发行 ZIP 对公开 `.sha512` 校验通过。仅在手工合成 POM 上运行固定 Apache dependency-plugin 3.7.1:tree，不在真实项目执行构建、脚本、钩子或项目扩展。工具的隔离 `oracle-cache` 只属于该验证，不是 scago 的本地仓库功能。命令、源码 POM、tree.txt、进程日志及插件响应记录保留；最初 scope/重选阶段结果分别在 `redirected-pin`、`range-and-other-path-pin`、`alias-siblings-*`、`alias-different-parents`、`alias-*-then-*`。
- 首次排除 oracle 更改了合成 current@2 正文却复用了原生缓存，输出仍显示先前的 last@3，不作为依据。确认原因后仅清空经过绝对路径核验的 `oracle-cache/fixture` 合成缓存并用新目录重跑；有效证据为 `alias-exclusion-clean-old-first/tree.txt` 和 `alias-exclusion-clean-new-first/tree.txt`：均 current@2 → kept@1；前者 test，后者 runtime；excluded 均不保留。历史错误尝试目录保留，后续改变同一合成版本必须重新隔离其描述文件缓存。

### P3 冻结采集与人工差异分析

- 新增固定干净源码：Gson 2.11.0 `828a97be0f8d58108b140b77df8dc76b657f4a87`；Jackson Databind 2.17.2 `091d968751ef00150d22a788fe7f45b7cdcb337a`；Commons Collections 4.4 `cab58b3a8093a2f6b84f12783a3fb358747310f7`（上游 tag 为 `commons-commons-collections-4.4`）。没有改源码或只截取根 POM。目标 JDK 17/Linux/amd64，显式 Aliyun Central 镜像；不使用宿主 settings/项目本地仓库或执行真实项目构建。
- 沿用旧冻结包 `C:/ISEC/Deving/worktrees/scago-baselines/initial-20261228` 的 OpenSCA `9700b232afe41ad22131ae6df6fc81069d66d0b6`、MurphySec `beabd55cf62d2e55bbcd67b021bc7ce775e7dbd1`。最终候选 `scago-maven-aliases-final.exe` SHA256 为 `71431541c217e3c47a64ebef2e4f541b1f6788f23b8bd53faadad95b7e573e36`。每项目单独冻结公共响应，三引擎独立源码副本、HOME 和进程，源码摘要及二进制摘要均核验。
- 采集脚本原固定读 schema 1.0，会将合法新候选误判无效，根因是产物校验仍假设同一契约版本。现按引擎固定旧 1.0/候选 1.1 并记录实际版本；不改写原始 JSON、不调用新读取器转换旧结果、不加入自动比较器。假候选测试 fixture 同步到其真实契约，否则脚本集成测试会失败；18 项脚本测试覆盖各引擎错误/正确 schema 与原文保留。
- 最终证据目录均在 `C:/ISEC/Deving/scago-acceptance-20261228/engines-<项目>-maven-aliases-final`，包含各引擎 `result.inventory.json`/日志、`input.json`、`report.json`、`metadata/manifest.json` 及响应正文。三个 report 全部 valid/source_unchanged，九次独立扫描有效。旧二进制未改，前期 `maven-aliases` 采集也不覆盖。manifest 摘要：Gson `f8373fbfe6b20511d507d07c9141a108161470e0173a4c08fc9301a81739c960`；Jackson `b988d5b8052a73a19638f89b524a2af4c9571342f890a1ce86998b4f6e023363`；Collections `1470c5ed6b92c6e1a4ce6d9cf7665186de4247f50e4a0c5d1d70cc25971a372e`。只冻结实际请求过的资源，不声称整个仓库快照或 OS 网络沙箱。

| 项目 | OpenSCA：组件/节点/关系，状态 | MurphySec：组件/节点/关系，状态 | scago：组件/节点/关系，状态 |
|---|---|---|---|
| Gson | 58/1760/2768 complete | 58/2871/2864 complete | 58/1760/2768 partial |
| Jackson Databind | 29/120/192 complete | 29/193/192 complete | 29/120/192 partial |
| Commons Collections | 5/6/5 partial | 5/6/5 partial | 5/6/5 complete |

- **身份/版本：** 逐方读取排序后的完整外部 PURL 列表人工核对，三个项目分别 58/29/5 项身份与版本一致，含 Gson 多模块 Guava 30.1.1-jre/33.0.0-android/33.1.0-jre 并存及两版 failureaccess；没有将模块内仲裁错误扩为全仓统一版本。Jackson 原始 `${jackson.version.annotations}` / `${jackson.version.core}` 经父/BOM 得到 2.17.2，Byte Buddy 直接测试依赖 1.14.13 胜过 Mockito 传递请求。仅这些固定输入/环境可据此声明身份一致，不能推断全 Maven 生态等价。
- **Gson 覆盖差异：** `proto/pom.xml` 的 kr.motd.maven:os-maven-plugin:1.7.1 是当前未建模 build extension，scago 16 个条件图各保留一条 coverage=incomplete，入口 selection_complete=false，已知 7 个模块及图保留。两旧结果未表达这项不确定性而 complete；不能用其状态抹平未知。发布依赖的 bundle 等扩展按描述文件角色记录 coverage=none。16 个场景来自不同 Guava 描述中的未知远程 src.zip 文件事实，均保留条件，不读取扫描主机。
- **Jackson 覆盖差异：** 当前项目继承 jackson-base 2.17.2 / oss-parent 58 的五种未知扩展：nexus-staging 1.6.13、bundle 5.1.9、maven-scm-manager-plexus 2.0.1、maven-scm-provider-gitexe 2.0.1、wagon-gitsite 0.3.1；4 条目标场景合计 20 条不完整诊断。已支持 bundle 5.1.8 的精确能力不能外推到 5.1.9；不新增坐标白名单消除诊断。两个旧引擎在同输入上没有该未知覆盖事实，仍 complete。test 范围投影后只剩两个 Jackson 编译依赖，partial 不能随过滤而消失。
- **Collections 覆盖差异：** 两旧结果的 partial 来自 commons-parent:48 的 animal-sniffer / japicmp 文件激活未知。冻结 POM 证实其只修改构建插件、报告和用于构建的属性，不改变本次组件/管理/模块/扩展边界；scago 的既有影响分析保留 profile 未知诊断、coverage=none，不人为降低完整依赖图。三方五个组件均为 junit 4.12、hamcrest-core 1.3、easymock 4.0.2、objenesis 3.0.1、commons-lang3 3.9；生产视图外部依赖为空，保持 complete。
- **图表达差异：** OpenSCA/scago 每个条件/模块保留共享 DAG，Gson 同为 112 项目实例+1648 依赖实例，Jackson 4+116。OpenSCA project_components 列表按条件保留 Gson 112/Jackson 4 条同 PURL 记录；scago 归一为 7/1 个源身份，实例仍在 nodes。MurphySec inspector 从值树按路径生成实例并只建每模块一个项目根，因此 Gson 7 根+2864 依赖、Jackson 1+192。检查 `effectiveDependencyGraph.project` 的 test/non-test 双上下文展开及原始产物确认 Gson proto 的 Guava 33.1.0-jre：MurphySec 32 个实例各 6 出边，OpenSCA/scago 16 个共享实例各 6 出边，解释额外 96 条关系；四种受管理声明的重复分支也解释 MurphySec 额外 64 条决策（2016 对 1952）。不能把路径树条数当作多识别组件或 DAG 丢后代。
- **声明/证据差异：** scago 额外记录 non_transitive_scope，Gson 1776、Jackson 144、Collections 9；standalone declarations 因此分别 1856/163/10，而旧结果为 80/19/1（原 optional 事实继续保留）。原始 expression、scope、owner、快照及非传播原因保留。OpenSCA 源码行号与 MurphySec 路径证据不同于 scago 的原始字节摘要/元素路径；未伪造缺失行号或改写旧记录，也未声称逐声明 ID、证据字段或路径完全等价。三方 ID 均为各自原生事实，不直接比较 ID 判解析错误。

### 最终验收和边界

- `go test ./maven ./inventory ./cmd/scago ./sbom ./mavenrepo ./versionaudit/mavenversion -coverprofile <仓库外>/scago-aliases-final.cover -count=1` 通过，覆盖率依次 **92.7%、88.8%、85.8%、90.2%、91.0%、88.6%**。相同六包 `go vet`、gofmt 和依赖方向检查通过；没有运行全量或 race。`graph_aliases.go` 各函数和不稳定选择降级函数的已测语句覆盖均为 100%，不将语句覆盖当作全部语义证明。
- `python -B -X utf8 -m unittest discover -s scripts -p 'test_*.py'` 通过 **18 项**。公开网络验收通过：设置 `SCAGO_PUBLIC_MAVEN_SOURCES=C:/ISEC/Deving/scago-acceptance-20261228`、`SCAGO_PUBLIC_MAVEN_TEST=1`、`SCAGO_PUBLIC_MAVEN_REPO=https://maven.aliyun.com/repository/central` 后执行 `go test ./cmd/scago -run '^TestPublic(SourceProjects|WorkspaceProjects|Relocation|AdditionalProjects)$' -count=1 -timeout=20m`。最终公开运行 20.399 秒通过：原四固定项目单入口/默认目录模式基线保持，公开 Ant complete，新三项目均符合上述语义与覆盖预期。CLI 的文件输出通过 Result 实际解码读回，公共图/范围/决策身份查询也断言；独立候选进程采集验证真实可执行文件。
- 原生 oracle 仅覆盖列出的合成迁移/范围/scope/exclusion 规则，不是对真实项目运行 Maven 的全面等价证明。公开网络测试显式启用，日常回归使用受控 HTTP/内存；镜像验收不保证 Maven Central 直连可用性。本批 P0～P3 完成，未知扩展、构建生成输入、更广 Maven 语义、元数据累计字节/RSS 硬界限和 Windows 特权链接测试仍保持原有边界。没有本地 Maven 仓库实现、漏洞匹配、TanSpec 接入、比较器、生产旧引擎替换、提交、合并、发布或工作区清理。

## 2026-12-29：扩展能力审阅、条件声明与七项目回归

### 根因、方案与实现边界

- 按用户“按建议实施”推进扩展审阅、已确认能力建模、条件必要性核查及真实项目回归。在原独立 worktree、`feat/core-convergence`、基线 `514c7123ccaa6c930c5f3bedd5f754f6cdb5e30c` 保留全部原未提交工作，不改两旧引擎和 TanSpec。
- Jackson 的 20 个原不完整诊断来自五项继承扩展 × 四个条件图，不能用“组件数相同”直接消除。沿 CLI/Resolve → 有效模型/profile/继承/管理 → 项目扩展验证 → 图类型/诊断 → Result 归一化与保存读回核查后，选择“实际发布实现审阅 + 精确 POM/JAR 证明 + 能力效果登记”。拒绝按名称/版本直接豁免，也不加载或执行任意扩展。
- 新增内部 `extension_registry.go`，分别登记 bundle 制品处理、已确认不改变组件图的 SCM/站点传输/部署能力、尚未实现的会话属性转换。`projectExtensions` 和 `verifyExtension` 仍是唯一建模/验证入口，复用受限获取、源路由/凭据、失败恢复及任务内证明缓存；缓存 key 增加注册描述路径。SCM 证据使用真实 `META-INF/sisu/javax.inject.Named`，不再假指向不存在的 Plexus 文件。新增文件职责属于 Maven 模型解释，没有新公开 API、schema、第三方 Go 依赖或并行网络实现。
- 只有 bundle 能力注册 bundle→JAR；SCM、wagon、staging 的验证信息不添加制品处理器。离线、摘要/获取失败、未知版本、自定义插件依赖、未知启用标志及核心加载仍保持未知，不因登记过坐标而放行。

### 实际发布内容审阅

审阅资料位于 `C:/ISEC/Deving/scago-acceptance-20261228/extensions-review`，显式 Aliyun Central 镜像取得六项 POM/JAR/sources.jar 共 18 份响应，全部 HTTP 200。`manifest.json` SHA256 为 `eaa3822cde54afb76a530b3e82d329437b349d08f007f2b3d8072816c6ee5be1`。只解读归档内容，不执行其中代码。生产 POM/JAR 指纹由 `maven/extension_registry.go` 统一维护；源码归档的审阅指纹如下：

| 发布坐标 | sources.jar SHA256 | 已核实行为 |
|---|---|---|
| org.apache.felix:maven-bundle-plugin:5.1.9 | `3df824b04a4872421d174bc1a12d690525f5018a83b833f0dff43b223623c747` | 注册描述与已支持 5.1.8 完全相同，bundle→jar、无默认 classifier、includesDependencies=false |
| org.apache.maven.scm:maven-scm-manager-plexus:2.0.1 | `8f8888cbf6c5c9bf236c7f179195c8b84cbccb788881c6189fd5108dcfd53d8d` | Sisu 注册 DefaultScmManager，提供 SCM 服务 |
| org.apache.maven.scm:maven-scm-provider-gitexe:2.0.1 | `edbbe3b2b6db123be4bf3e636719a77a85bed9384ee9a4551d11b88db7e3491e` | Sisu 注册 GitExeScmProvider，提供 Git 命令能力 |
| org.kathrynhuxtable.maven.wagon:wagon-gitsite:0.3.1 | `d634db04e02d2a96c4d093ee0c297f412bf1db165777e2ad3e0b0f6ba57f8193` | Plexus 注册 gitsite Wagon，提供站点传输 |
| org.sonatype.plugins:nexus-staging-maven-plugin:1.6.13 | `1c16b915328be33d2e2aa7018702470a79adf6294bfb4af47b16e3c9a0cfc637` | DeployLifecycleParticipant 只检查/替换部署插件执行；Sisu 索引仅为加密服务注册，不是依赖模型转换器 |
| kr.motd.maven:os-maven-plugin:1.7.1 | `29e7d0359de5ad2c0d9baa1d676f753afd34657ef4b125cb689f6a3c23180a9a` | afterProjectsRead 参与者，具有全项目/仓库会话的属性注入及依赖插值效果 |

- bundle 5.1.9 注册描述摘要仍为 `f9bf32f08ffaf83b7455ebb4e1c8c8b2fd388ac84510d91cfedaa2afa40602a2`；SCM manager/provider 的 Sisu 索引摘要分别为 `ba9541afe96098670a90393cc6d1e5764a75eebb21df6b7b41d6af16196a19fb`、`2b5c4fa095ca30d2a3d0d19ee0664c2a50602453620649beaae83ddd175b94f0`。完整 JAR 指纹同时绑定其余注册内容。审阅包含发布 POM 的静态依赖声明，不宣称核验所有传递字节码或提供通用插件执行等价性。
- os-maven-plugin 精确版本的 DetectExtension 在 **afterProjectsRead** 运行，递归处理选中项目及其父模型、活动 profile，并更新仓库会话属性。它改写依赖 groupId/artifactId/version/classifier/systemPath/exclusions；不是提前给所有模型字段通用插值，不重新激活 profile/modules，也不改写项目坐标、scope/type/optional。OS/arch、位数和 Linux release 检测需要真实目标事实；现有 Linux/amd64 不足以证明这些全部结果。提前注入或读取扫描宿主环境都会改变审计语义，故本批仅增加实际证明和具体 coverage/incomplete 诊断，**没有完成该转换**。Gson 保持 partial，不能将插件只用于 protoc 配置视为整个会话无影响的证明。
- 初版登记曾把 wagon group 误写为 Apache 命名空间，审阅发布 POM 后在公开验收前修正为 `org.kathrynhuxtable.maven.wagon`。公开测试使用独立采集的坐标及摘要断言，避免测试只导入登记值而相互印证。没有修改上游源码或伪造验证成功。

### 条件分支及针对性测试

- Gson 的 16 个条件图来自 Guava 30.1.1-jre、33.0.0-android 各两个 src.zip 文件条件，Jackson 的 4 个条件图来自 Guava 31.1-jre 的两个条件。发布 POM 表明这些 profile 声明 optional/system 的 jdk:srczip，不能传播到使用者组件图；但是否存在该声明本身仍是条件事实。
- 没有按外部组件集合相同折叠这些图。`conditional_profiles_test.go` 用两个独立文件条件验证四个完成场景：system/optional 不传播、声明只绑定激活条件、所属远程 POM/元素/快照保留；加入默认 compile profile 后，再证明任何一个 srczip profile 激活都会抑制默认依赖。现有构建专用/未读取属性 profile 不分支规则及 Commons Collections complete 控制继续通过。保留证据比隐藏真实条件更符合当前审计契约；未来若压缩表达，必须同时表达逐声明条件和默认抑制，不能只去重节点。
- `extension_registry_test.go` 遍历七项登记，验证版本、插件开关、core、自定义 classpath 边界；接受证明后的有效模型/图测试覆盖直接、父继承、pluginManagement、激活/未激活 profile、继承自定义依赖及缺失证明。证明投影测试预置任务内已接受缓存；实际字节、坏 POM/JAR、回退、恢复、凭据隔离、离线/取消/大小限制仍由共享验证器测试覆盖，公开验收另外验证真实发布字节，未用预置证明替代网络验收。
- `TestPublicAdditionalProjects` 增加独立预期的实际 POM/JAR 摘要及 Plexus/Sisu 位置、16/4/1 场景数断言。Gson 必须仍包含 afterProjectsRead/转换未实现原因；Jackson 只有五项实际验证都保留三份证据才通过，Result JSON 保存读回及生产范围查询继续验证。

### 最终隔离采集和差异解释

- 最终候选 `C:/ISEC/Deving/scago-acceptance-20261228/scago-extension-review-final.exe` SHA256 为 `7542c964e1b880d602f1d0a002524867e496ceea5ead4cecc360b85af8da2f68`。继续使用原冻结 OpenSCA/MurphySec 二进制及固定 Gson/Jackson 提交、JDK17/Linux/amd64、显式公共镜像。每引擎独立源码副本/HOME/进程，共享本项目首次有效公共响应快照，无主机 settings、本地仓库或真实项目构建。六次执行原始产物有效，源目录均未改变。
- 最终原始结果位于 `engines-gson-extension-review-final`、`engines-jackson-databind-extension-review-final`；各自 metadata manifest 摘要为 `d719c47f0b597e541e6af3088370fd2ca47f17cda551febe033838f000a0e861`、`1aad6049a0b207ff74b61bc018919d7a9495632176cdadda4abf2fb25b0a0967`。前期 `extension-review` 以及更早采集均保留。逐引擎读原始列表和路径人工核对，没有新增自动比较器或改写旧 schema。

| 项目 / 引擎 | 外部身份 | 节点 / 关系 | 状态及原因 |
|---|---:|---:|---|
| Gson / OpenSCA | 58 | 1760 / 2768 | complete；旧实现未报告 OS 扩展转换缺口 |
| Gson / MurphySec | 58 | 2871 / 2864 | complete；按路径展开且项目根跨条件合用 |
| Gson / scago | 58 | 1760 / 2768 | partial；16 条 OS 转换缺口带实际 POM/JAR 证明 |
| Jackson / OpenSCA | 29 | 120 / 192 | complete |
| Jackson / MurphySec | 29 | 193 / 192 | complete；树形路径实例较多 |
| Jackson / scago | 29 | 120 / 192 | complete；原 20 个未知扩展记录变为 20 个已验证能力信息 |

- 两项目三方完整外部 PURL/版本列表人工核对一致，包括 Gson 多 Guava/注解版本，以及 Jackson core/annotations 2.17.2、Byte Buddy 1.14.13。没有把节点 ID 或节点数不同当作漏包：Gson OpenSCA/scago 各保留 112 个条件项目节点，MurphySec 7 个根；proto 的 Guava 33.1.0-jre 在前两者为 16 个实例/96 条出边，MurphySec 为 32 个实例/192 条出边，来自测试与非测试路径重复展开，解释多出的 96 条关系。
- 声明差异继续有明确原因：Gson scago 1856 条独立声明为 80 条 external_optional + 1776 条 non_transitive_scope，旧两引擎仅 80；Jackson 为 163 对 19，多 144 条非传播 scope。scago 保留原始来源及条件，没有变成生产依赖，也没有因多记录声明而增加外部身份。诊断证据与覆盖状态的改进不代表逐条旧记录格式等价。

### 实际验收与未完成范围

- 最终 `go test ./maven ./inventory ./cmd/scago ./sbom ./mavenrepo ./versionaudit/mavenversion -coverprofile C:/ISEC/Deving/scago-acceptance-20261228/scago-extension-review-final.cover -count=1` 通过，覆盖率依次 **93.0%、88.8%、85.8%、90.2%、91.0%、88.6%**。外部 SDK 包包含于 Maven 测试，保存读回、范围/查询、局部失败与取消恢复通过。相关六包 vet、格式和依赖方向检查通过；18 项脚本测试通过；没有运行全量/race。
- 固定公共测试以 Maven README 的显式环境执行 `go test ./cmd/scago -run '^TestPublic(SourceProjects|WorkspaceProjects|Relocation|AdditionalProjects)$' -v -count=1 -timeout=20m`，18.150 秒通过：七项目、原四项目两种模式及公开 Ant。新增证明/场景断言后单独重跑 AdditionalProjects，5.917 秒通过。原四项目和 Collections 图基线不变。此处公共仓库为显式镜像，不宣称 Central 直连或所有 Maven 版本均等价。
- Maven 增至 27 个非测试源文件，仍是同一有效模型/依赖图生命周期；inventory 包边界不变，无旧引擎/TanSpec 依赖。未知扩展、os-maven-plugin 会话转换、生成输入、更广 Maven 语义及原资源上限边界继续开放。下一步首先补会话转换阶段和明确目标事实，再做受控原生 Maven OS 插值验证；本批没有执行真实项目扩展、替换旧引擎、接入漏洞匹配/本地仓库、提交、合并、发布或清理工作区。

## 2026-12-29：schema 1.2、图归属和解析上下文整改

本轮在既有独立工作区 `scago-core-convergence`、分支 `feat/core-convergence` 实施。保留原有未提交开发内容；未提交、合并、发布或替换旧引擎。用户明确选择“升级到 1.2，拒绝读取 1.1，删除旧原始产物”，没有实现兼容转换。

### 根因、选择与影响

1. **直接性信息不足。** 原 `Component.Direct=false` 同时表示未报告或传递依赖，直接依赖过滤可把无图的已知组件删成 complete 空结果。保留 bool 并补局部判断无法消歧；现由实例 `Node.directness` 表达 direct/transitive/unknown，组件 bool 只作聚合摘要。有根依赖路径时可取得实例证据；无证据保持 unknown。仅直接依赖视图保留未知、添加 `directness_unknown` 并报告 partial，重复投影不重复诊断，原完整清单不被修改。
2. **引用存在不等于属于正确图。** 原校验只验证节点存在和声明归属，跨入口、模块、场景的两个节点仍可误连。新增公共 `Graph{Origin,Entry,Module,Scenario}` 与 `Node.GraphID`；关系必须在同一图，已提供的节点/声明/决策上下文必须与图一致，已知直接边不能指向声明为 transitive 的节点。图和实例身份包含执行边界，来源绑定同步重建全部引用，同引擎不同运行不能碰撞。Go 构造可归一化省略字段；已提供的错误引用不修复，1.2 原始节点缺失归属/直接性也不在读取时猜测。
3. **属性值与定义来源断开。** `modelProperty.evidence` 原已保存却没有进入插值输出；父属性求值正确，最终决策只指向引用变量的子 POM。现在插值返回实际读取的定义，包括嵌套变量、被选中 profile、用户配置；依赖按字段持有证据，继承/管理只转移实际采用的版本、scope、optional 和排除来源，覆盖值不会混入被覆盖定义的证明。BOM 在自身模型上下文求值并保留导入路径；声明、仲裁、非传播记录和 relocation 步骤统一使用这些证据，不改变原始表达式和已确认版本。
4. **无法恢复有效解析配置。** 原相同组件图在 Linux/Windows 下可能输出相同 JSON，配置指纹也为空。新增 `Document.Resolution`，复用已有公共 `Environment`，Maven 位于 `resolution.environment.maven`；保存版本化策略、默认值生效后的环境、属性名、显式仓库/镜像、来源能力和既有资源限制。实际属性值及凭据参与 SHA-256 指纹，不在配置上下文中公开。缺省填入 `Origin.ConfigFingerprint`；宿主已有执行指纹保持原值。回调只记录存在性，不能用该指纹证明回调实现相同。配置在分支前冻结，结果/范围视图深拷贝；合并不伪造多引擎公共配置，各 Result 继续权威。
5. **扩展准备混入图仲裁。** 原 `buildGraph` 每轮验证扩展并写入有效模型的制品处理器/管理表，无法容纳影响其他模块的会话参与者。改为全部选中模型完成后统一准备会话扩展，再生成各模块独立的 `moduleContext`，最后读取依赖描述并仲裁；图构造只读模块策略。会话诊断按入口/场景保存，核心扩展和已确认的会话转换缺口不再归给单个组件。两场景、三个模块实例的核心扩展测试因此由三条模块诊断改为两条场景诊断；实际配置仍只读取一次。受控测试证明后声明的参与者影响更早模块，仲裁不重试扩展准备。

上述职责仍在原包内：inventory 拥有结果契约/身份/引用/保存/投影，maven 拥有插值、会话准备、模块策略和图语义；没有第二套比较器、网络客户端或解析生命周期。`inventory` 为 26 个、`maven` 为 29 个非测试源文件，已复核属于各自同一领域；所有源文件低于 500 行，无反向旧引擎/TanSpec 依赖或循环。没有为满足文件数机械拆包。

### 版本和历史产物处理

- Document、Result、公开 SDK、CLI、采集脚本统一使用 schema 1.2。序列化入口也拒绝重新发布已有 1.0/1.1；读取失败不覆盖接收值。相比读取 1.1 后猜测新语义，严格拒绝可避免旧结果被视作具备新的图归属、直接性与配置保证。标准 SBOM 继续经自身导入转换，不承诺保留内部完整上下文。
- 清理范围限定 `C:/ISEC/Deving/scago-acceptance-20261228` 中经格式、schema、分析器来源与实际路径检查的旧 scago 清单：**29 份 1.0 + 10 份 1.1，共 39 份、77,029,759 字节**。只删除根目录旧 CLI JSON 或 `engines-*/scago/result.inventory.json`，不遍历删除真实项目源码。删除前后逐文件摘要核对旧引擎清单不变；冻结基线、源码、仓库响应和审阅归档未改动。
- 本轮中间采集目录和草稿候选已清理，仅保留最终 `schema12-verified` 采集。清理后该验收目录为 scago 1.2 三份、OpenSCA 1.0 二十五份、MurphySec 1.0 二十五份；未残留旧 scago 原始清单。历史 `report.json`、执行元数据与本文早期计数只是当时记录，其 scago 清单已删除，不再作为当前有效采集证据。此前“保留旧 scago 原始产物”的记录由本节用户选择取代。

### 实际验收与差异解释

- `go test ./inventory ./maven ./cmd/scago ./sbom ./mavenrepo ./versionaudit/mavenversion -coverprofile C:/ISEC/Deving/scago-acceptance-20261228/scago-schema12-verified.cover -count=1` 通过，覆盖率依次 **89.0%、92.8%、85.8%、90.2%、91.0%、88.6%**。包括外部 SDK、父/BOM/嵌套/profile/用户属性来源、直接性未知保留、跨图误连、来源绑定/合并、不同运行隔离、配置脱敏/深拷贝和 1.1 拒绝回归。相关六包 vet 通过；18 项 Python 脚本测试通过，版本矩阵含 1.0/1.1/1.2/未知版本；没有运行全量或 race。
- 显式 JDK17/Linux/amd64、固定源码和 Aliyun 公共镜像下，`go test ./cmd/scago -run '^TestPublic(SourceProjects|WorkspaceProjects|Relocation|AdditionalProjects)$' -count=1 -timeout=20m` **32.570 秒通过**。覆盖七个公开项目、原四项目的单入口/目录模式及公开 Ant，实际 CLI 保存读回、范围/版本查询与图关键断言通过；组件及图规模维持已有基线。
- 最终候选 `scago-schema12-verified.exe` SHA256：`91bf09e59ec173d36a5d2e47bc8428822a6f683fb81c8ef5623f00e9b03816ef`。同一原冻结旧 CLI、固定项目提交和目标环境下完成三个项目九次独立进程采集，各执行 failure_reason 为空、源码未改变。原始目录为 `engines-gson-schema12-verified`、`engines-jackson-databind-schema12-verified`、`engines-commons-collections-schema12-verified`；metadata manifest SHA256 分别为 `07d4853110317187d43f385fc5c258f0aa9ab2caf9b91899da149eef93681ef4`、`1aad6049a0b207ff74b61bc018919d7a9495632176cdadda4abf2fb25b0a0967`、`1470c5ed6b92c6e1a4ce6d9cf7665186de4247f50e4a0c5d1d70cc25971a372e`。
- 独立读取三引擎各自原始组件列表，人工核对外部 PURL/版本仍为 Gson 58、Jackson 29、Collections 5 项一致，没有按数量代替身份核对，也没有新增比较器。Gson scago/OpenSCA 为 1760 节点/2768 关系，MurphySec 为 2871/2864；Jackson 为 120/192 对 MurphySec 193/192；Collections 三方均 6/5。路径展开与 DAG 差异沿用前节根因。scago 显式保留 112/4/1 个独立图，非项目实例无 unknown 直接性。
- Gson scago 仍 partial，16 条 OS 会话转换缺口携带入口/场景，直接依赖视图也不能隐藏；Jackson scago complete。Collections 两个旧引擎 partial、scago complete：实际 commons-parent:48 的 `animal-sniffer`、`japicmp` 只提供构建/报告插件及其属性，未知文件激活条件没有参与有效组件字段，旧引擎仍将其计为 incomplete。实际仓库 POM 的两个 profile 已核对，无依赖/模块/制品处理扩展，因此本次状态差异不表示缺失组件。
- 实际新清单验证属性来源：Gson protobuf-java 4.26.1 的原始 `${protobufVersion}` 指向 `proto/pom.xml/properties/protobufVersion`；Jackson core 2.17.2 的 `${jackson.version.core}` 同时指向 jackson-bom:2.17.2 的 `properties/jackson.version.core` 与嵌套 `properties/jackson.version`，各有实际描述文件快照。另经公开 Go API 对最终二进制生成的三份原始清单执行 Unmarshal → Result 保存重读 → DirectOnly 投影，并实测拒绝替换为 1.1 的信封，全部通过。

**仍未完成：** os-maven-plugin 实际 OS/位数/Linux release 事实检测与 afterProjectsRead 转换。本轮只修正阶段边界与覆盖表达，没有把未实现转换标为支持。更广 Maven 语义、第二生态、本地 Maven 仓库、TanSpec 并列引擎与漏洞匹配仍按 TODO 推进；本批未执行真实项目构建或扩展代码，也不宣称整个 Maven 生态替代验收完成。

## 2026-12-29：OS 会话转换、实际影响与原生 Maven 验证

继续在既有独立工作区 `scago-core-convergence` / `feat/core-convergence` 实施。本节更新上一阶段 OS 转换的未完成状态，保留此前验收历史；未提交、合并或切换旧引擎。

### 根因与架构选择

此前验证过的 `os-maven-plugin:1.7.1` 一律产生会话级 incomplete，且使模块选择也不完整。实际 Gson 的 OS 变量只出现在 `proto/pom.xml` 的 protobuf 插件 `protocArtifact`，属于构建工具；全部实际组件及远程 POM 无相关未解字段。16 条诊断来自同一缺口的 16 个场景，不是 16 个不同解析错误。

仅按插件名称消除警告会掩盖真实依赖影响，提前把属性注入有效模型又会错误改变 profile、模块和不属于 late 阶段的字段。选择保留已验证发布能力边界，按阶段建立会话字典和选中模型的独立视图，随后在实际保留的依赖上检查未解字段。

1. 延续精确 POM/JAR/注册描述证明，参考已保存的 `DetectExtension`、`Detector`、`RepositorySessionInjector` 源码。规范化显式 OS/arch，建模 name、arch、可确定的 classifier；既不加载扩展类，也不执行构建目标。该版本不接受的显式名称/架构不授权转换，例如 `aarch64` 有效而 `arm64` 不是其已实现别名。
2. 普通插值和模型管理注入先完成，再转换 dependency 的 GA/version/classifier/systemPath/exclusions。源码模型的项目身份、profile/modules、scope/type/optional 保持模型阶段的结果。源数据与 exclusions 不被原位改写；图仲裁继续读取准备好的模块策略，不重复准备扩展。管理表转为物理身份后仍按原有规则参与传递仲裁，不能用 late 新匹配的键补齐原本缺少的直接版本。
3. 仓库会话的系统属性仅供之后构建的远程模型使用，优先级低于 POM 属性与用户属性；远程属性激活也读取这层输入。已作为 parent/BOM 使用的远程有效缓存失效重建，冻结原始字节及仓库/凭据隔离继续复用，源码模型不被重新激活。原生 Maven 的先导入 BOM、再作为依赖读取同一描述文件用例确认这一阶段差异。
4. 有效模型额外保留未叠加用户值的项目属性视图，与现有普通插值视图区分所有权；各视图复用同一属性来源和求值实现。原因是 DetectExtension 的 classifierWithLikes 明确将当前入口项目属性覆盖到用户属性之上，与普通依赖插值相反。条件属性按字典读取求值，不因纯构建配置探测无关条件；实际读取的配置、定义及扩展证明进入字段证据。
5. 已验证扩展发布带入口/场景的 policy 信息。`mvn_os_property_unknown` 仅对管理和可传播性筛选之后仍保留的依赖产生；未使用管理项、插件配置和省略的传递 optional/test 边不造成此缺口。该已知参与者不改变模块选择，未知项目/核心扩展仍保留原来的保守边界。
6. 原生校验发现依赖版本中的未解表达式会在 afterProjectsRead 之前拒绝源模型。scago 仍可恢复 late 坐标并继续分析，但增加带声明/扩展证据的 `mvn_model_invalid`，返回 partial；不静默把原生无效输入发布为完整图。

`maven` 新增 `os_detection.go` 拥有该已审阅版本的规范化规则，`os_session.go` 拥有会话字典、转换与影响诊断；保留在 Maven 能力包内，不新增公共入口、网络获取器或第二套插值/管理算法。现为 31 个非测试源文件，职责复核仍为同一解析领域；源文件均低于 500 行。解析策略升至 `scago-maven/v3` 以区分语义，JSON 维持 schema 1.2，公共目标配置结构未扩展。

### 实际验证和证据

- `go test ./maven ./cmd/scago ./inventory -coverprofile C:/ISEC/Deving/scago-acceptance-20261228/scago-os-session-final.cover -count=1` 通过，包覆盖率分别 **93.1%、85.8%、89.0%**。包含新 OS 回归、原有继承/BOM/profile/多模块、扩展证明边界、外部 SDK、保存读回和范围查询。对应三包 vet 通过；没有运行全量或 race。
- 显式 JDK17/Linux/amd64 和 Aliyun 公共镜像下，`go test ./cmd/scago -run '^TestPublic(SourceProjects|WorkspaceProjects|Relocation|AdditionalProjects)$' -count=1 -timeout=20m` **17.611 秒通过**。七个固定公共项目、原四项目单入口/目录模式及 Ant，实际 CLI 保存读回和关键语义断言通过。
- 最终候选 `scago-os-session-final.exe` SHA256：`13ef969baaad914a1c084a6ee5f4e9bcbfb63268f89669420edcebbb6f34a064`。新目录 `engines-gson-os-session-final`、`engines-jackson-databind-os-session-final`、`engines-commons-collections-os-session-final` 使用原冻结旧 CLI，九次采集均有效、failure_reason 为空且源码未改变。旧引擎版本不变，历史 1.2 采集未覆盖。
- 独立读取三方原始 PURL 列表并核对，Gson 58、Jackson 29、Collections 5 项身份与版本一致；不是仅核对数量。排序 PURL 列表各自摘要分别为 `7b0e380c4c3dead9bbef4f8cf548739bad7846c74d73ba603c6eadc41e8656f4`、`34f739ae83136a3777c59fbc26505cb3a3024ccd05bf0e554a257789a8bc08a2`、`a2e855de754e207a1560e20f6ec29e6b53c10ed2ac8ec1fa94535bee845dde1e`；没有新增比较器。
- Gson scago 由 partial 改为 complete，58 组件/1760 节点/2768 关系、7 个源模块、16 个场景/112 个图保持不变；16 条 OS 泛化缺口改为带实际发布证明的已建模信息。OpenSCA 1760/2768、MurphySec 2871/2864 的 DAG/路径展开差异沿用原解释。Jackson scago complete，29 组件/120 节点/192 关系；MurphySec 193/192 的展开差异未变。Collections scago complete，三方均 5 组件/6 节点/5 关系；两旧引擎仍因纯构建用途的 animal-sniffer/japicmp profile 为 partial，与之前根因一致。
- 原生验收路径：`C:/ISEC/Deving/scago-acceptance-20261228/native-oracle-3.9.9/os-session/verified-final`。固定 Maven 3.9.9、dependency-plugin 3.7.1，仅执行手工合成且使用已审阅 OS 扩展的 POM。**六个正例**为 build-only、user-value、later-participant、descriptor-project-value、pre-injection-descriptor、late-direct；覆盖构建工具隔离、预展开用户值、后模块参与者、管理 classifier、远程属性激活/优先级、BOM 有效缓存阶段及排除项转换。Maven tree 与候选 CLI 独立保存并人工核对具体身份、classifier、版本和边；两方六个正例均退出 0、scago complete。**一个反例** late-version-rejected：Maven 在模型校验时退出 1，scago 保留 native@windows → kept@1，退出 1、partial，并明确 `mvn_model_invalid`；这是审计恢复策略与构建器行为的有意区别。

### 失败尝试与真实边界

最初将版本 late 转换当作可完整执行的正例，原生日志证明它在参与者之前已失败，遂保留为反例并补上述模型诊断；没有通过放宽预期让它变为 complete。最初 build-only 合成例用了未指定版本的虚构插件，导致原生插件版本查询失败；改用固定 dependency-plugin 3.7.1 的未执行配置作为有效对照。重跑时元数据采集器拒绝已有目录，改为新命名验收目录，未删除缓存或覆盖此前失败日志。合成工件版本/正文固定；新增语义使用独立工件名，避免历史缓存误导。单元入口辅助函数最初漏设 Path 和显式仓库，补齐后再验收，没有更改生产默认值或绕过远程来源契约。

仍不具备完整 OS 事实输入：JVM bitness 不等于 CPU arch 推测，Linux release/likes 不能从扫描宿主取得，因此实际依赖读取这些事实或发行版 classifier 后缀时继续 partial。`os.detected.version` 系列不在该参与者的 late 字典，不据 OS.Version 猜测 late 行为。这里保证的是列出条件下的组件解析，而非构建可执行性或所有 Maven 语义；其他未知扩展、构建生成输入、完整 settings/.mvn 会话配置、第二生态及 TanSpec 并列引擎仍按 TODO 推进。没有新增本地 Maven 仓库功能、漏洞匹配或真实项目构建。

## 2026-12-29：未知 OS 属性的 profile 条件解析

本轮修正上一节边界：未解组件字段可产生 partial，但先前 profile 将未提供的会话属性当作不存在，导致相关声明根本没有进入图，事后影响检测无法发现漏报。原生 Maven 3.9.9 的三个受控反例确认：bitness=64 添加 leaf 被漏掉、条件属性覆盖的 leaf@2 错选为 leaf@1、`!os.detected.bitness` 错误添加 leaf；此前三例均误报 complete。

用户选择分别解析激活/不激活分支，并要求控制复杂度。沿用现有属性条件键、相关性判断、延迟求值、互斥推导及探索上限，未添加第二套求解器或 OS 组合枚举。只修改 `profiles.go`、`os_session.go`、`os_detection.go`、`resolution_context.go` 四个生产文件，新增 `profile_properties_test.go`；全部低于 500 行，仍属 Maven 有效模型与会话领域，不新增包或公共接口。解析策略升至 `scago-maven/v4`，schema 保持 1.2，避免新旧激活语义共用配置指纹。

属性事实区分存在性未知、确定不存在、存在但值未知、具体值已知。显式用户属性和 profile 选择优先；源码模型不因 late 属性或远程分支重新激活。已验证参与者保证 name/arch/bitness/classifier 存在，但不猜测未知值，否定存在无需分叉；可能的 Linux release/like 保留未知存在性，确定非 Linux 时视为不存在。仅远程模型注入后读取此事实描述；没有将全部缺失 Maven 属性泛化为未知，也没有新增原始系统属性支持。JVM bitness、Linux release 的强类型任务输入仍待确定，不读取宿主环境。

实际验证：

- `go test ./maven ./cmd/scago ./inventory ./versionaudit/mavenversion -cover -count=1` 通过，覆盖率依次 **93.3%、85.8%、89.0%、88.6%**；同四包 `go vet` 通过。新增十组测试包含三类原始错误、显式覆盖及阶段、Linux 存在性、默认 profile 抑制、无关/不可能条件、八个 POM 共用事实、值互斥、源码模块隔离、父属性继承和既有探索上限。八个 POM 的同一条件只产生两个场景；不同值不会同时激活。探索未完成仍保留已知组件、待决条件和 partial，范围过滤不能消除该缺口。
- 公共镜像及固定提交环境保持不变，`go test ./cmd/scago -run '^TestPublic(SourceProjects|WorkspaceProjects|Relocation|AdditionalProjects)$' -count=1 -timeout=20m` **13.007 秒通过**：七个公共项目、原四项目两种入口及 Ant 的实际 CLI 保存读回与语义断言通过。没有运行全量或 race。
- 新候选 `C:/ISEC/Deving/scago-acceptance-20261228/scago-profile-facts.exe`，SHA256 `ed70c00bd5f7ba9e388b5e6b718a39bdad3fa7c9df62f6089eda2083646ee414`。临时受控 HTTP 仓库提供已审阅扩展及固定合成 POM，CLI 与原生 Maven 3.9.9 独立运行；没有新增比较器或覆盖旧产物。缺失依赖例保留 bitness=64 时有 leaf@1、否则无 leaf 的两张图；条件版本例保留 leaf@2 / leaf@1 各自条件；原生 64 位运行均对应激活图。否定存在例只保留无 leaf 的图，与原生相符。已知 name 对照仍 complete，直接 classifier 使用未知 bitness 的对照仍 partial。临时核验脚本首次误用展示键 scenario 将场景列表合在一起，改用公共 maven_scenario 键重新检查；产品图和测试断言无需修改。

complete 只表示列出假设的条件覆盖完整，不等于真实目标环境已确定；待决条件、未解组件身份、其他未知扩展或原生无效模型仍保留对应 partial。本轮没有扩展目标配置、实现通用 settings、改变旧引擎、合并或提交工作区。

## 2026-12-29：OS 属性存在性保证、检测失败及阶段缓存

用户要求核实否定属性条件是否会漏报，并授权继续完善。只读核查当前 OpenSCA `51c6672dbcdd160dc431c512a096b8ad2799f52e`、MurphySec `79bfc85376613f5bf65ce2a38cf12ecaf237952e`：二者静态路径对未配置的普通属性按不存在判定，未知属性探索仅特殊处理 env.*，未建模 OS 参与者的会话注入；MurphySec 可先调用实际 Maven，失败或禁用后回退静态解析，因此不能把其两条执行路径混为一谈。未修改或重建两旧引擎。

### 根因、选择及修复范围

先前 prepareOSSession 对不被识别的显式 OS/arch 返回空字典，activationProperty 却仍把四个检测属性标为存在；若依赖未直接使用未解字段，结果甚至误报 complete。仅把否定条件强制激活会破坏成功注入语义；对所有属性永远分支又会增大无关探索。选择由会话事实统一提供存在性保证，失败时保留未知和已有条件解析，不新增求解器或目标配置。

1. OS 会话明确保存检测属性存在性。检测未被显式目标拒绝时保留已审阅参与者的字典语义；目标无效时不转换源码模型，增加覆盖诊断 `mvn_os_detection_failed`，附配置引用、扩展声明及精确发布 POM/JAR 证明。即使未使用检测属性，也不能把原生拒绝的环境标为 complete。JVM bitness 及 Linux release 的未知值仍不从宿主取得。
2. 未验证项目/核心扩展可能补充或改写检测属性，因此会话准备统一记录这种未知影响；后续远程 os.detected.* profile 不能仅因用户未配置而判为不存在。显式用户属性及 profile 选择优先。无扩展、未激活扩展、仅用于远程描述文件的构建扩展不据此制造会话分支。此处只改善检测属性条件覆盖，不声称已解析任意未知扩展的模型改写，原有 partial 保留。
3. 模块选择与 afterProjectsRead 检测失败分开：已确认源码模块仍保留其选择事实；检测失败诊断作用于会话组件解析，范围投影不能隐藏。源码 profile 不因远程假设重新激活。
4. 统一 prepareSessionViews，检测成功、检测失败和未验证会话影响均在阶段切换后重建先前远程 parent/BOM 有效视图；冻结原始元数据和凭据隔离继续复用，不重新获取同一 POM。

生产改动限于 `effective.go`、`profiles.go`、`session.go`、`os_session.go`、`resolution_context.go` 五个文件，新增 Maven/CLI 两个行为测试文件，调整一个已有会话测试的构造。不存在新包、外部 API 或第二套解析实现，包职责及依赖方向维持原架构；解析策略更新为 `scago-maven/v5`，schema 仍为 1.2。通用属性存在性四态仍由既有 profile 入口判定，目标配置证据构造统一在 OS 会话中。

### 失败尝试及实际验收

先新增回归复现：Darwin/amd64、Linux/arm64 的检测失败误报 complete；缺失证明、未知版本和未知参与者只返回属性缺失图。首次修复检测状态和未知会话条件后，普通输入通过；将同一描述文件增加为预读取 BOM 后再次失败，说明只改判定入口仍会被有效模型缓存绕过。最终将阶段失效统一到 prepareSessionViews，测试要求 library POM 实际只获取一次，避免用重复下载代替阶段隔离。初次新增配置证据时误把单条 Reference 传给接收切片的 appendReferences，编译拒绝后修正参数类型，再进行全部本轮验收；未改变证据接口。

- `go test ./maven ./cmd/scago ./inventory ./versionaudit/mavenversion -cover -count=1` 通过，覆盖率依次 **93.4%、85.8%、89.0%、88.6%**；同四包 vet 通过。新回归覆盖存在/不存在互斥图、七类检测属性、显式用户值和 profile、无/未激活/描述文件扩展、未验证项目/核心扩展、源码模块隔离、条件版本、预读取 BOM 缓存和范围查询。CLI 经受控 HTTP 仓库将 Result 保存再读回，核对图归属、条件、组件和退出状态；未运行全量或 race。
- 相同固定源码、显式 JDK17/Linux/amd64 及 Aliyun 公共镜像，`go test ./cmd/scago -run '^TestPublic(SourceProjects|WorkspaceProjects|Relocation|AdditionalProjects)$' -count=1 -timeout=20m` 最终 **25.081 秒通过**。包括七个公共项目、原四项目单入口/目录模式及 Ant；此前中间实现的 20.388 秒结果不替代最终缓存修复验收。
- 最终候选 `C:/ISEC/Deving/scago-acceptance-20261228/scago-os-activation-boundaries.exe`，SHA256 `c6542446ec62a750536971eab12299c640d2a990bd93025e6521be2dda860e1a`。临时受控 HTTP 提供原发布扩展字节及固定合成元数据；最终 fixture 使用独立 auditboundaryphase 坐标，同一 library 先作为 BOM、再作为依赖读取，避免修改旧工件正文影响原生缓存。支持的 amd64：Maven 3.9.9/dependency-plugin 3.7.1 退出 0、包含 present@1；scago complete，只有存在分支且相同依赖。插件不接受的 arm64：原生退出 1，明确 unknown os.arch；scago 退出 1、partial，保留存在/不存在的两种审计恢复图和检测失败证据。原生失败不代表两张恢复图在该环境都能执行，也不据此升级 complete。合成仓库没有提供校验文件，原生下载警告与确定的检测拒绝分开判断。核验没有新增比较器、覆盖历史候选或改动真实源码。

保证范围仍是已列出的模型规则和显式输入边界；未验证扩展的其他影响、运行时注入异常、完整 JVM/Linux 事实输入及 settings 语义仍不宣称已支持。没有读取宿主目标事实、引入本地仓库功能、漏洞匹配或接入 TanSpec；工作区未提交、合并或清理。

## 2026-12-29：审计候选链路、标准交换边界及两项公共源码验收

用户确认最终方案并要求开始实施。本轮完成 scago 的 P0～P3：条件结果、版本查询、范围过滤和导出链路；新增两个固定公共项目；冻结旧引擎独立采集并人工解释差异；将确认的问题固化为回归。TanSpec 的适配、数据库匹配和持久化验收是后续阶段，不以 scago 单元测试替代平台的漏洞结论验收。

### 根因与方案选择

1. `inventory.ForMatching` 既判断组件能否匹配，又隐式移除 development-only。上游未明确限制范围时，匹配候选因此被缩小。先用回归复现，再移除隐式过滤，范围统一交给 `Result.ForScope`；项目根的既有排除规则保持原合同。已有图裁剪测试改用确实不可匹配的 incomplete identity，新增测试独立验证开发、optional、未知范围及显式排除。这是公开函数行为变化，消费方若只审计生产依赖必须明确传递范围，不由共享库猜测。旧引擎冻结二进制仍使用各自固定库版本，没有受到开发工作区的替换。
2. `MarshalCycloneDX(Document)` 只接收文档，无法证明 Result 级执行状态。选择新增职责不同的 `MarshalCycloneDXResult(Result)`，校验信封并复用唯一的标准投影；文档入口不新增执行状态猜测。没有复制编码器、引入第二套解析模型或将完整 Result 嵌入 SBOM。
3. OpenFeign 的原探测有 4 个场景，其中一半来自已显式给定 Linux 却仍将 family=linux 判为未知。只读 Maven 3.9.9 的 `OperatingSystemProfileActivator` / `org.apache.maven.utils.Os` 字节码，确认非特殊 family 用目标 os.name 子串匹配。先新增失败用例，再统一修正 `mavenversion.MatchOS` 的 fallback；显式名称可确定正反条件，名称缺失仍探索。补齐 winnt 的特殊规则及 win9x 子串语义，避免把特殊 family 错走普通 fallback。复查未知目标的条件路径时，新增测试复现 NT/9x 同时成立的第四个无效场景，将其互斥规则统一放入既有 disjointOSFamilies，保留其他三个可行场景；未增加第二套求解器。策略更新为 `scago-maven/v6`，schema 仍为 1.2。

### 交换合同与安全边界

CLI CycloneDX 输出通过 Result 入口附带小型 `scago:*` 摘要：analysis-status、audit-scope、projection、full-result-format 及可选 incomplete-reasons；完整条件、声明决策和证据仍使用 Result JSON。每次成功输出标准格式后，stderr 明确说明信息投影边界，退出码仍按原 Result 判定，partial 输出继续保留。conditional-candidates 表示同一入口存在不同条件图，不证明组件同时部署。没有新增必需配置、默认创建第二个文件、自动选择场景或覆盖既有输出。

第三方 CycloneDX JSON/XML 没有这些属性也正常导入，不因扩展缺失跳过组件。已识别摘要及 OpenSCA 的 diagnostic/error 只保留为生产者声明诊断；上游 partial/failed 保留覆盖告警，complete 不能证明上游完整，也不能改写导入来源、组件、版本或匹配策略。未知扩展可被忽略，不能因此拒绝合法组件。此处是 scago 的 SBOM 适配能力；TanSpec 当前导入器尚需后续接入，不能声称已解决其规范化时丢失文档属性的问题。

条件版本回归从真实 CLI 写文件并读回：同一依赖在未知 env 属性激活/不激活时分别使用 leaf@2 / leaf@1；直接声明与传递请求 leaf@99 的仲裁保持独立。验证 DeclarationResolutions 绑定正确节点和条件、全量/生产/仅直接视图的候选集合，以及 CycloneDX 往返后每个项目根只到达其分支版本。匹配视图保留全部合法版本和开发依赖；只有显式范围才剔除。生产者声明不能改变第三方两版本清单的候选，JSON/XML 与内部 JSON 保存读回均覆盖。没有加入漏洞匹配器或比较器。

### 原生判定核验及失败尝试

首先检查了 Plexus Os 工具；进一步沿原生调用路径发现 Maven 3.9.9 使用 model-builder 内的 `org.apache.maven.utils.Os`，因此没有把前一个工具的运行结果作为最终 Maven 证明。最终直接构造 Maven Profile、ActivationOS 和 DefaultProfileActivationContext，以显式 system-property map 调用实际 OperatingSystemProfileActivator。共 12 个正/反例验证 Linux、!linux、solaris、!solaris、BSD、大小写、Windows/NT/9x；scago 缺失名称时仍保持未知的对照由单元和 Maven SDK 测试覆盖。外部 `native-family-v6/profile-result.json`、`windows-result.json` 保留结果，实际 maven-model-builder-3.9.9.jar SHA256 为 `a4377182ac2e5adfe16be3b3c81981a5ecddab014184de72ae1e522f04a77602`。这些调用不执行真实项目、插件或扩展。

首次 CLI 仲裁 fixture 没有提供 losing leaf@99 的 POM，解析器如实报告 metadata unavailable；该用例用于正常仲裁控制，补齐有效描述后完整通过，没有通过忽略元数据失败来修改产品状态。修正 OS family 后，旧 OpenFeign 规模断言失败（实际 510 节点/1068 关系），由已确认的分支排除规则解释后更新基线；未删除原语义断言，也未通过合并剩余文件场景压低规模。

### 公共源码与三方差异

两个 checkout 均从公开仓库固定标签克隆，按实际 HEAD 校验干净状态。Netty 标签对象不等于提交，验收使用解引用后的实际提交：

| 项目 | 固定提交 | scago 外部组件 / 源项目身份 / 节点 / 关系 | 场景 / 独立图 |
|---|---|---|---|
| netty-tcnative 2.0.65.Final | `593db1e4ef822646ee3d209cefcfff021e3d4dba` | 23 / 6 / 592 / 712，complete | 4 / 24 |
| spring-cloud-openfeign 4.1.2 | `ebd5c63de661ea839ea9ea7ddc4b90bc231ad48c` | 181 / 5 / 510 / 1068，complete | 2 / 10 |

Netty 回归验证 profile=all 的 6 个源码模块、源码 classes 消费、继承 optional sources 依赖、明确排除测试范围后只留下 netty-jni-util，以及已验证 os-maven-plugin 的原始 POM/JAR/注册证明。OS/distro 字段主要用于原生构建配置，不能据此声称已解析构建产物。OpenFeign 回归验证源码 BOM 管理 Feign 13.2.1、Cloud 4.1.3、Boot 3.2.6，starter/core/docs 源码消费，直接 optional 不传播到消费模块，测试范围过滤及 Netty 两种发布 native classifier 的完整身份。两个剩余场景来自远程 Infinispan jakarta.txt，未借用宿主文件状态。

使用原 `scripts/run_scans.py`，旧 bundle 仍为 `initial-20261228`。各引擎独立源码副本、空本地 Maven 仓库和相同冻结公共 HTTP 响应，全部关闭构建。最终目录为外部验收根下的 `engines-netty-tcnative-p0p3-verified`、`engines-spring-cloud-openfeign-p0p3-verified`；原 probe 和中间 final 命名产物均保留，不覆盖历史。两次最终采集退出 0、源码保持不变，各引擎均产生有效输出：

| 项目 | OpenSCA | MurphySec | scago |
|---|---|---|---|
| Netty tcnative | 24 组件，partial | 23 组件，partial | 23 组件，complete |
| OpenFeign | 182 组件，partial | 181 组件，partial | 181 组件，complete |

人工逐份阅读组件身份/版本及 classifier 清单：Netty 的 23 项与 OpenFeign 的 181 项依赖身份/版本一致；OpenSCA 另列 `org.apache.maven.wrapper:maven-wrapper:3.2.0`，来源为 `.mvn/wrapper/maven-wrapper.properties` 的 wrapperUrl，属于工具输入范围差异，不是 POM 传递依赖少解析一个。scago 当前只承诺本轮 Maven POM 范围，工具清单应另行建模，不能据数量少直接声称更好。

图规模另有表达差异：Netty 的 Murphy 718 节点/712 边是重复路径展开的树森林，scago 592 节点/712 关系保留共享 DAG 和独立场景；OpenFeign 的 Murphy 1237/1232、OpenSCA 511/1068 与 scago 510/1068 不能直接按节点多少评价覆盖。OpenSCA 的一个额外节点属于 wrapper，项目根还按场景重复列出。scago 以显式 Graph 约束模块和条件边界，未修改旧图来制造相等结果。

旧引擎 partial 包含远程 parent 的 file/OS/JDK 激活未知，以及 CI 环境属性未知。scago 区分对图无影响的构建配置，相关未知保留信息诊断；实际影响依赖的文件条件仍独立解析。此处的 complete 表示已支持规则下给定审计范围的条件覆盖，不等于真实部署环境已确定，也不证明上游扩展、构建输出和所有 Maven 规则均已支持。

### 实际验证与后续

- 五个相关包 `go test ./inventory ./sbom ./cmd/scago ./maven ./versionaudit/mavenversion -cover -count=1` 通过，覆盖率依次 89.0%、90.2%、85.9%、93.4%、88.8%；同范围 vet 通过。
- 九个固定源码项目、原四项目两种入口及 Ant relocation：`go test ./cmd/scago -run '^TestPublic(SourceProjects|WorkspaceProjects|Relocation|AdditionalProjects)$' -count=1 -timeout=20m` 最终 21.962 秒通过，显式 JDK17/Linux/amd64 和 Aliyun 公共镜像，无本地 Maven 仓库功能。中间带 -v 的 19.622 秒验收之后补充 native classifier 和未知 NT/9x 互斥回归，再完成这次最终验收。
- 最终候选 `scago-maven-p0p3-verified.exe` SHA256 为 `e0fb23ad9694999304167d7a8c3496fcd87e76ebb668b38f852b543e74f1f0d6`。候选和三引擎原始结果位于 `C:/ISEC/Deving/scago-acceptance-20261228/`，不覆盖旧二进制和产物。两次最终资源清单摘要分别为 `e1846f7b670439e7afbb46ec962ca63062b9910d607f154779baa954ef31f738`、`17e7084ebea1416b74e70ca7801b717a405fac9359a18fc9b5b96c6a5fe42bb5`。
- 检查依赖方向：CLI → Maven/inventory/sbom，Maven → 公共能力，sbom → inventory；没有旧引擎或 TanSpec 依赖。inventory 26 个、Maven 31 个生产文件仍围绕各自清单合同与 Maven 解析职责，未因文件数机械拆包；生产文件最大为 305 / 404 行，新增 sbom 结果适配保持独立职责。未运行全仓或 race。

后续先按 TODO 接入 TanSpec，保留原始第三方 SBOM 及生产者声明、明确上游覆盖未知，分开数据库查询状态，验证同一输入/数据库/任务策略下漏洞命中和持久化回读。当前没有完成实际数据库漏洞命中等价验收，不能据组件回归通过承诺最终漏洞结论无差异。JVM/Linux 事实输入、settings/private repo、更广目标 OS 规则及构建工具清单仍独立开放；本轮工作继续保留在现有隔离 worktree，未提交、合并或清理。


## 2026-12-29 完整结果格式名称收敛

- 按用户要求，将完整执行结果的格式标识由 `scago-result-json` 改为 `scago-json`；`inventory.FormatResultJSON` 是唯一协议常量。CLI 帮助、CycloneDX 的 `scago:full-result-format`、提示、当前使用文档及测试同步更新，不保留旧名称别名。
- 本次只调整格式名称，完整 Result 的 schema 仍为 1.2，Document 格式 `scago-inventory-json` 及 CLI 默认格式保持现有契约。前文真实验收命令、旧二进制及独立采集产物保留当时名称，不重写历史记录。
- 验证：`go test ./inventory ./sbom ./cmd/scago -cover -count=1` 与 `go vet ./inventory ./sbom ./cmd/scago` 通过；包覆盖率分别为 89.0%、90.2%、85.9%。通过 CLI 字面量 `scago-json` 写出并重新读取完整 Result，确认状态与来源保留；旧名称被参数校验拒绝，CycloneDX 提示新格式名。此次未重跑公共项目采集、全量测试或 race 测试，未修改 TanSpec 或旧引擎。

## 2026-12-29：schema 1.3、显式目标事实及 Maven Wrapper

用户批准本轮 P0～P3，并选择统一扩展、1.3 拒绝旧版、保留历史原始产物。实施继续位于现有独立 worktree scago-core-convergence / feat/core-convergence，基线 514c7123ccaa6c930c5f3bedd5f754f6cdb5e30c；保留原有未提交开发，不创建第二套解析器，不改 TanSpec、旧引擎或冻结基线。

### 契约和全链路

- MavenEnvironment 是唯一目标事实入口。JVMBitness 为 0/32/64；LinuxRelease nil 为未知，空 ID 为观察后没有可用发行版；非空 ID 自身是 like。版本指针 nil 为未知，VersionAbsent 为明确缺失，指向空字符串表示字段存在；IDLike nil/空切片区分未知/明确没有额外 like。Clone/Equal/Validate、CLI 严格 JSON、SDK、解析上下文及配置指纹贯通，JSON 不省略必要的空集合。事实只用于已经通过精确发布证明的 OS 会话；不读取主机、不按架构猜 JVM、不将 late 注入反向用于源码 profile。
- Node.purpose 表达 dependency/build_tool/未知，包和漏洞 QueryID 不因用途改变。工具实例默认进入 ForMatching；Scope.ExcludeTools 和 CLI -exclude-tools 复用统一范围投影，清理工具专属诊断，保留共享普通路径、未知用途及全局失败。标准 CycloneDX 可选 scago:purpose 保存用途，无该属性或未知值不阻止第三方组件入库；完整条件/诊断仍需 scago-json。
- Wrapper 与核心扩展共用 projectSources.mavenDirectory 的最近 .mvn 边界。先查源码 JAR 的 Apache/Takari pom.properties，再查缺少 JAR 时的 properties。复用有界源码读取及共享图分配，不下载/执行工具、不加载类或提取归档，不构造未证实的传递闭包。归档最多 4096 条目，单元数据最多 64 KiB；字节摘要、归档条目或属性键成为证据。声明 URL/坐标只作身份观察，不证明二进制真实性。
- wrapperUrl 仅接受明确 Maven 坐标路径；wrapperVersion 对应 maven-wrapper-distribution，Maven runtime distributionUrl 不能推导 Wrapper 版本。未知身份保留不完整组件，不臆造 Apache group；不一致元数据保留观察到的候选并 partial。损坏的已有 JAR 不被未来下载声明替换。
- Java properties 解析采用 github.com/magiconair/properties v1.19.0，仅 maven 包依赖，统一 ISO-8859-1 字节加载、转义/续行/重复键语义，关闭变量展开，不使用库的文件/URL 加载器。没有新增生产包或平台依赖。inventory 负责通用契约、maven 负责源码工具观察和模型规则、sbom 负责标准交换、CLI 仅装配。
- Document/Result 升为 1.3，策略 scago-maven/v7；1.0/1.1/1.2 读取及重发布均拒绝，不自动迁移。本轮保留旧原始产物和所有历史二进制，不能把旧 schema 的结果当作具备新字段保证。完整格式仍为 scago-json，默认仍为 scago-inventory-json。采集脚本按引擎分别接受冻结旧版 1.0 / 候选 1.3。

### 失败尝试与根因

1. 仅解析 Wrapper 配置时，JUnit/Netty 的 properties 只有 Maven runtime 地址，被保留为未知工具；真实源码实际包含 Wrapper JAR。核查归档自述坐标后统一补齐本地有界归档观察，JUnit 为 io.takari:maven-wrapper:0.2.3，Netty/OpenFeign 为 Apache 3.2.0。Guava/Jackson 没有 JAR，使用明确下载声明 3.2.0；Jackson 脚本的 3.1.0 只是未来下载的回退值，不能覆盖配置。没有增加硬编码项目判断。
2. 九项目双环境的标准导出回读最初失败：HttpCore 22→25、Guava 103→109、Gson 58→59、Netty 24→25、OpenFeign 182→184。根因是把用途附进 Component.Context 后 identityContext 将其加入包身份，源码被消费实例因 dependency 用途与项目根分裂，回读变成额外外部候选。统一从包/查询身份上下文中移除用途，实例身份单独包含用途；补齐同包工具/普通实例、项目根及真实项目候选集合回归。不能用放宽计数或忽略根项目解决。
3. schema 拒绝测试最初仍替换字面量 1.2，升级后没有改到输入，导致预期拒绝失败。改用 SchemaVersion 构造输入并逐一验证 1.0/1.1/1.2，未修改读取器以兼容旧版。
4. 排除唯一工具后，标准格式只余项目根，SBOM 读取返回 ErrNoScannableComponent；这是无可匹配依赖的合法边界，测试原先只接受 ErrEmpty，补齐断言，未通过制造虚假组件改变产品行为。
5. 尝试用 {} 进行三方采集时，已有对齐采集器要求显式 JDK，且冻结引擎不认识新类型事实。校验在执行前拒绝，未生成有效产物；保留采集契约，以三方共有 JDK17 分别配已知/未知 OS。全未知和新类型字段在九项目候选 CLI 测试独立验收，不将两者冒充同一范围。

### 实际验收

- CLI profile 审计矩阵 12 组覆盖无/未激活/default、多 profile、OS/env/JDK、显式启停和未知环境，实际写出 scago-json 并回读，验证各图包集合、匹配视图与标准投影。目标事实另覆盖版本未知/不存在/空值、like 顺序、32 位 JVM/64 位架构、远程条件分支与源码阶段隔离。
- os-maven-plugin 1.7.1 原发布 JAR 的 Detector 通过注入属性和文件提供者独立验证五例：JVM32/amd64、多个 like 请求顺序、发行版 ID 本身、版本存在但为空、没有可用 release。外部 native-target-facts-v7 保存 Java 源码、class 和 validation.log；只调用检测器，不构建或执行真实项目。
- 针对五包执行 go test ./inventory ./sbom ./cmd/scago ./maven ./versionaudit/mavenversion -cover -count=1 和相同范围 go vet，均通过；补齐事实校验/指纹测试后 inventory/maven 再验收通过。最终覆盖率分别为 inventory 89.4%、sbom 90.0%、CLI 86.0%、maven 93.1%、mavenversion 88.8%。scripts/test_run_scans.py 的八项测试通过，包含候选 1.3 和旧引擎 1.0 的引擎/版本组合。
- 公共用例命令：go test ./cmd/scago -run '^TestPublic(SourceProjects|WorkspaceProjects|Relocation|AdditionalProjects|TargetEnvironmentProjects)$' -v -count=1 -timeout=20m，Aliyun Central 镜像、九个既有固定提交、源码始终干净，60.408 秒通过。含九项目×两环境的 CLI 保存读回、标准候选往返、原四项目单入口/目录、其余五项目及 Ant relocation。原 POM 语义/规模断言仍在显式排除且已验证工具的视图中执行，默认结果不排除工具。

| 目录模式（含工具） | 明确目标候选 / 图 / 节点 / 关系 | 全未知候选 / 图 / 节点 / 关系 | 全未知状态 |
|---|---|---|---|
| junit4 | 3 / 1 / 4 / 4 | 3 / 1 / 4 / 4 | complete |
| commons-lang | 20 / 1 / 21 / 33 | 20 / 1 / 21 / 33 | complete |
| httpcore | 22 / 5 / 77 / 118 | 22 / 10 / 154 / 236 | complete |
| guava | 103 / 14 / 216 / 385 | 103 / 25 / 426 / 767 | complete |
| gson | 58 / 112 / 1760 / 2768 | 58 / 112 / 1760 / 2768 | partial |
| jackson-databind | 30 / 4 / 124 / 196 | 30 / 8 / 248 / 392 | complete |
| commons-collections | 5 / 1 / 6 / 5 | 5 / 1 / 6 / 5 | complete |
| netty-tcnative | 24 / 24 / 596 / 716 | 24 / 24 / 596 / 716 | complete |
| spring-cloud-openfeign | 182 / 10 / 512 / 1070 | 182 / 80 / 4096 / 8544 | partial |

明确目标为 JDK17、Linux/amd64、JVM64、Ubuntu22.04/debian；均 complete。全未知 {} 不注入宿主数据，Gson/OpenFeign 实际原因都是 mvn_profile_exploration_limited，既有上限尚留待决假设。Gson 外部 gson-schema13-unknown-result.json 记录 24 次解析、16 个完成场景、1 个待决假设；不能因已观察候选数量没变宣称完整。九项目断言只验证该明确环境候选被保留或有对应未知身份，不证明所有目标穷尽。

### 冻结旧引擎独立采集与差异

旧 bundle initial-20261228 不变；新候选 scago-maven-schema13-v7.exe，SHA256 78fe881f10fb426308488b80e509e46346f2182dffc903f5ad0fd67afb46602b。所有证据保存在 C:/ISEC/Deving/scago-acceptance-20261228/，未覆盖旧产物。四个目录 engines-{netty-tcnative,spring-cloud-openfeign}-schema13-v7-{known,os-unknown}，独立源码副本、空本地仓库、构建关闭及同次冻结公共响应。十二次执行均有效，原始与复制源码未变化。

| 项目 / 三方共有环境 | OpenSCA | MurphySec | scago |
|---|---|---|---|
| Netty / JDK17+Linux/amd64 | 24 partial | 23 partial | 24 complete |
| Netty / JDK17+未知 OS | 24 partial | 23 partial | 24 complete |
| OpenFeign / JDK17+Linux/amd64 | 182 partial | 181 partial | 182 complete |
| OpenFeign / JDK17+未知 OS | 182 partial | 181 partial | 182 partial |

人工阅读原始 PURL/版本列表：明确环境中 Netty 原 23 项、OpenFeign 原 181 项 POM 依赖身份一致；scago 现在额外覆盖 Apache Wrapper 3.2.0，与 OpenSCA 工具身份一致。OpenSCA 证据来自 Wrapper JAR 内 pom.xml，scago 来自相同 JAR 的 pom.properties 及字节 SHA；MurphySec 没有该工具候选。此前将 Netty 的 OpenSCA 工具归因 properties 不够准确，实际 JAR 证据已在本轮重新核实；旧输出保持原样，历史分析由本记录纠正。

节点/边依然不能按总量强求相同：Netty scago 的 596/716 包含四个场景各自工具关系，OpenSCA 为 593/712，Murphy 为树展开 718/712；OpenFeign scago 512/1070 包含两个工具实例，OpenSCA 511/1068、Murphy 1237/1232。用途、模块/条件归属及共享 DAG 是表示差异，不是增加重复包冒充覆盖。

旧引擎 partial 包括 commons-parent animal-sniffer 的未知文件以及 OS/JDK/build profile 等；scago 保留图无影响条件为非覆盖诊断，实际影响依赖的条件分别探索。OpenFeign 未知 OS 的 scago 同样触及探索上限：25 次解析、16 场景、1 待决假设，保留 182 个身份、4096 节点、8560 关系且 partial；与全未知 {} 的 8544 关系不同，原因是给定 JDK17 的条件域不同，不能混称同一输入。四次 metadata manifest 摘要依次为 Netty known/os-unknown 均 e1846f7b670439e7afbb46ec962ca63062b9910d607f154779baa954ef31f738，OpenFeign known d808190e064c6115ef3ab60c3558f80c16ea2eddb79fd2cd3b519ad911b9a0b8、os-unknown 05764568f394e79250c33b433d58be14a55cb331f7367429497f4104439b9a1f。未新增比较器或自动跨引擎结论。

### 架构复核与保留边界

相关包依赖仍为 CLI → Maven/inventory/sbom，Maven → inventory/mavenrepo/版本能力/properties，sbom → inventory，无 TanSpec 或旧引擎反向依赖。inventory 27、maven 34 个生产文件超过预警值，复核后仍分别围绕清单合同和 Maven 解析，新增 purpose、release、wrapper/archive 具有明确子能力职责，不为文件数机械拆包；最大生产文件分别为 319/404 行，sbom 为 365、CLI 225 行。

工具身份不完整、未知扩展、未穷尽条件及生成输入继续如实报告 partial。没有新增本地仓库功能、通用 settings、任意插件/脚本执行，也没有完成 TanSpec 数据库漏洞命中及持久化验收。当前验证证明列出目标下的组件候选与交换链路，不能替代最终平台漏洞结论验收。未运行全仓或 race；未提交、合并或清理工作区。
## 2026-12-28 Project-local npm archive identity (candidate)

- Added localpackage as the common metadata/identity boundary used by the two SDKs. It depends on the standard library and the existing semver module; SDK lockfile parsing and inventory projection remain SDK responsibilities. Read never extracts an archive, executes package code, or performs network requests. Resolver owns one lockfile's identity cache; it is deliberately not a cross-task cache.
- Concrete lockfile identity takes precedence. Otherwise read only the canonical regular package/package.json entry from a project-local .tgz/.tar.gz/.tar. Filename text is never a version source. Keep the original file: declaration separately; absent/invalid metadata and name conflicts produce explicit unresolved identities through the SDK.
- os.Root confines file and symlink resolution to the supplied real project root. Compressed bytes and expanded tar bytes are independently limited to 32 MiB, metadata to 1 MiB, entries to 4096, archive attempts to 128 per resolver, and each read to two seconds plus the caller's cancellation. The cache drops dependency maps and limits identity lengths. These are bounded local-file reads, not a guarantee that filesystem calls themselves are interruptible.
- Reject duplicate metadata entries, duplicate top-level JSON keys, metadata links, truncated/corrupt archives, invalid identities, directories and out-of-project sources. Declarations inside archive metadata do not establish resolved transitive dependency edges.
- Passed go test ./localpackage -cover (89.8%); ./inventory also passes (76.4%, unchanged legacy coverage). Cases include valid/renamed archives, metadata precedence, conflicts, per-scan cache lifetime, compressed/expanded/entry/attempt budgets, relative paths, cancellation and external-symlink confinement when host privileges allow creating that fixture. No full-suite/race acceptance is claimed.
- Candidate implementation is isolated on fix/local-package-inventory from 514c712. SDK integration uses explicit temporary Go workspaces. No release version or downstream checksum has been fabricated; merge/publication awaits coordinated acceptance.

## 2026-12-28 HTTP(S) source scope confirmed

- User explicitly confirmed extending the candidate to HTTPS archive dependencies without downloading them. Renamed the new, unpublished shared package to npmsource and its local reader to ReadLocalArchive. Resolver handles file:/HTTP(S) source classification and identity precedence; only local files can invoke the bounded reader.
- Remote archives require concrete lockfile metadata, with remote_lockfile provenance; missing/range/conflicting metadata returns a typed unresolved source. Never guess from URL filenames and never substitute registry versions. The common source context is npm_package_source; typed codes are package_source_unresolved and package_source_identity_conflict. Local provenance remains local_lockfile/local_archive.
- New online HTTP test counts requests and proves zero downloads for known, missing, ranged and conflicting identities. Local safety and cache regressions remain green. Final measured npmsource coverage is 90.4%; inventory coverage remains 76.4%. The earlier localpackage candidate name in the preceding entry is superseded, not a supported compatibility API.


## 2026-12-29: Coordinated inventory diagnostic patch release

- User approved scago v0.1.8 and OpenSCA v3.1.29 from main, including the already-reviewed pnpm local/HTTP archive identity work. Export DiagnosticDependencyVersionUnresolved as the shared wire-code authority; consumers no longer need undeclared local workspace symbols. Added unresolved-version JSON/coverage readback coverage. No registry candidate or remote archive download is used as installed-version evidence.
- GOWORK=off targeted inventory and npmsource tests passed, selected statement coverage 76.4% / 90.4%; package vet passed. This does not claim full-suite/race acceptance. The release must precede the OpenSCA module update so downstream builds can use published dependencies.

## 2026-12-29：共享 SDK 契约与原生适配联验（候选）

- 本轮按用户确认，让 scago 既产出自有结果，也作为已有引擎的基础 SDK 接受原生结果。统一数据契约归 inventory，标准交换归 sbom；原生类型遍历归各引擎适配层。没有引入引擎注册框架、比较器、核心到引擎的生产依赖，也没有启动 TanSpec 平台替换。
- 基线为 feat/core-convergence 的 514c712 与此前 Maven/schema 1.3 工作。先保存检查点 1be988e，再将主线已有 npm 来源身份及诊断提交 d5cd388/a2f010c/d0ce707 合入本开发分支，合并提交 05dd1af。两引擎已使用这些共享能力，缺失它们会使联验错误地反映基础版本差异。唯一冲突是实施记录，完整保留两侧内容；未合回主线或发布。
- 方案取舍：不让核心导入 MurphySec/OpenSCA 原生类型；不从标准 SBOM 反推其完整原生图。两个引擎自己的 Inventory 映射继续为唯一转换源，新 InventoryResult 仅承担执行信封发布，复用 inventory.NewResult。Execution.Status 未提供为未知覆盖/partial；producer error 有事实为 partial、无事实为 failed。状态、引用、归属和 JSON 校验复用既有 Result，不复制规则；NewResult 返回的 error 只表示契约无效，执行错误保存在信封，原引擎 API 仍返回原 error。
- 原 ResolutionContext 平铺了 Maven 配置，通用 SDK 会暴露不适用的默认假值。现改为公共 policy/fingerprint/source_path/limits 与可选 MavenResolutionContext；Maven 位于 resolution.maven.environment，属性明文和凭据仍不发布。未知原生元数据保持 nil，不伪造 discovery、OS、用途或条件。
- 当前 1.3 尚未发布，本轮统一其草稿布局。读取 ResolutionContext 使用严格字段校验，拒绝此前平铺 1.3 草稿，避免相同版本号下静默丢失环境；历史原始产物保留，不做猜测转换。ContextEntry/Scenario 改为生态无关 entry/scenario；Graph.OriginalRef 区分目标假设未知但确为独立的原生图，不编造 OS/profile 条件。
- 原生适配缺口实测：OpenSCA 的依赖路径被当作模块归属，原有诊断回归出现跨图边失败；全局指针去重也会合并不同根的共享 DAG。修正为逐根局部去重、Graph 原始引用隔离、文件路径保留在 Evidence，并保留框架/条件上下文。独立未传播声明绑定已知 owner 节点，不能仅凭同路径合并。
- MurphySec 原先把所有非 transitive 顶层项都当作直接依赖。改为保留 native unknown 后，完整 SDK 回归发现 pnpm 的 5/6/9 importer 直接性未发布，旧兜底掩盖此缺口，17 个已有复杂用例报告根边减少。没有放宽关系断言或恢复未知即直接的兜底；在 pnpm normalizeTrees 的 importer 声明边界标记明确直接性，保留原根边与本地包后代。模块/节点独立观察按 owner 绑定，模块图按原始引用保留。
- 验收脚本 scripts/test_sdk_consumers.py 属开发侧：临时 workspace 组合显式检出的三个模块，核对 module 身份、最高 Go 指令和核心生产依赖方向，运行各消费方自己的预期断言；没有引擎间自动等价比较。workspace 使用相对路径并安全引用，不改生产模块版本，不提交 replace 或生成虚构 tag。正式 scago 发布后才协调更新引擎依赖。
- 首次联验保留在仓库外 sdk-contract-20261229，早期绝对路径 workspace 选择失败和 PowerShell 未引用正则管道未产生有效测试；改用相对模块路径和参数数组调用。正常测试曾发现 Maven 测试局部 configuration 别名未随字段迁移，补齐调用方后通过，未改变验收语义。
- TanSpec 当前仍使用自己的原生/SPDX 标准归一化链路，本轮未改平台源码。独立引擎保存/展示、结果持久化和实际漏洞命中仍须平台单独验收；共享候选回归不等于最终漏洞结果一致性证明。冻结旧 CLI 和历史采集完全保留。工作区与分支等待用户审阅，不自动合并、发布或清理。

### 本轮最终验证与边界

- 从 scago worktree 运行 `python -B scripts/test_sdk_consumers.py --opensca-root C:/ISEC/Deving/worktrees/opensca-sdk-contract --murphysec-root C:/ISEC/Deving/worktrees/murphysec-sdk-contract`：通过。脚本的核心 go list -deps 方向检查通过；三个模块的相关包 test -mod=readonly -count=1 -cover -timeout=120s 和 vet 全部通过。
- scago 范围为 inventory/sbom/npmsource/maven/cmd/scago，覆盖率依次 89.4%/90.0%/90.4%/93.1%/86.0%。最终增加“非法 producer 状态即使伴随执行失败也拒绝”的发布边界后，单独重跑 inventory test -cover 与 vet 通过，89.4%。
- OpenSCA 范围为 opensca/inventory、opensca、cmd/format、opensca/settings，覆盖率依次 85.3%/69.8%/34.2%/91.8%。MurphySec 范围为 inspector、sca、cmd/murphy/internal/scan、module/pnpm，依次 72.2%/89.9%/66.5%/25.3%。以上是相关包整体语句覆盖，包含既有低覆盖路径，不宣称统一 80% 达标。
- 联验脚本的模块身份/Go 指令/路径引用两个 Python 用例通过；三个候选 worktree git diff --check 通过。核心 inventory 28、maven 34 个生产文件仍分别负责共享清单契约和 Maven 解析，超过数量预警后复核未引入混合业务职责；最大文件为 319/404 行。OpenSCA 适配包 3 文件最大 226 行，MurphySec inspector 8 文件最大 438 行，不机械拆包。
- 最终日志位于仓库外 C:/ISEC/Deving/scago-acceptance-20261228/sdk-contract-20261229/sdk-verification-owned-evidence.log；此前失败及改进过程日志保留，inventory 最终边界为 core-status-contract.log/core-status-vet.log。没有运行全仓/race、重新采集真实公共项目或重写历史基线；本轮验证是共享 SDK/受控原生解析链路，不是新的公共项目或平台漏洞验收。
- 最后确认 scago/main、MurphySec/main、TanSpec/stable/v0.9 无本轮改动；OpenSCA/main 仅保留先前已有的 PHP 测试改动。三个候选工作区无 go.mod/go.sum/go.work 改动，尚未合并、发布或清理。

## 2026-12-29：缺省覆盖统一与公共 Maven 复验（P0/P1）

### 根因、取舍与影响

此前 NewResult 把缺省 Status 解释为覆盖未知，但 Result.Normalize 将其补成 complete；直接构造、JSON 发布和范围投影可能绕过生产者覆盖声明。规则现集中在 Normalize：空状态为 partial，附 analysis_coverage_unknown；NewResult 仅转换执行结果并复用它。重复 Normalize、序列化/回读、ForScope 和 Result CycloneDX 导出均保留未知覆盖与事实，范围过滤不能把它升级成 complete。存储 JSON 的状态缺失仍由 Validate 拒绝，不以写入侧默认补齐规则猜测历史生产者声明。

没有保留“构造入口不同就采用不同默认状态”的双轨方案，也没有让公共层推断 Maven 是否完整。Scan、Resolve 和 ResolveWorkspace 在各自负责的分析范围内显式声明 complete；既有诊断/发现状态负责降为 partial，目录内全失败继续 failed。Scan 的简单空 POM 仅表示声明范围完整，不承诺传递解析。当前 1.3 尚未发布，延续版本并说明草稿行为变化；各引擎原生 SDK 默认仍未知覆盖，冻结旧 CLI 的历史状态依据其退出码独立保存，二者不能混同。

首次 P0 回归发现目录解析还以空字符串初始化状态，且已知完整的测试 fixture 依赖旧默认值。根因是调用方没有显式表达生产者声明；已迁移目录入口及专门验证完整图的 fixture，保留原覆盖/路径断言，没有放宽测试。新增无事实/有事实×Normalize/NewResult/Marshal/ForScope 矩阵、三次幂等归一化、非法存储状态不改接收器，以及标准导出 partial 原因和候选往返断言。P0 首次失败与修复后日志分别为 p0-first.log / p0-regression.log。

### 真实项目与可复核证据

产物根目录为 C:/ISEC/Deving/scago-acceptance-20261228/status-contract-20261229，历史文件保留。新候选 scago-status-unified.exe 由 GOWORK=off 的 go build -o <该路径> ./cmd/scago 构建，SHA256 为 1517235efd428cbd22f53522002025e1a3a462beb43bfa8faf38aaf532e4fcc3。candidate.json 保存 Go1.26.4/windows-amd64、工作树 HEAD 05dd1afae0728596d4be034f6b626b0c74671d74、未提交状态、构建参数和 214 个 Go/模块文件摘要；二进制包含本轮及此前未提交候选实现，不能只按 HEAD 重建。

测试新增可选 SCAGO_PUBLIC_MAVEN_EVIDENCE，保留每个项目/目标的环境、CLI 参数/退出码/日志/源码提交、完整 Result 及 CycloneDX。默认仍用临时目录；源码内输出和已存在的运行目录拒绝。首轮误把九个 checkout 的共同容器当作单个源码根，阻止了合法的兄弟产物目录，目标矩阵尚未执行；修正为逐 checkout 检查并回归“不碰源码/不覆盖旧目录”。失败日志 public-validation.log 保留，其中原四项目单入口/目录及五个扩展项目均 PASS，Ant 当时未启用。随后单独启用 SCAGO_PUBLIC_MAVEN_TEST=1，重跑目标矩阵、目录保护和公开 Ant，49.969 秒通过，日志 public-target-validation.log，无需重跑已通过且未受修改影响的其他用例。

命令环境：
- SCAGO_PUBLIC_MAVEN_SOURCES=C:/ISEC/Deving/scago-acceptance-20261228
- SCAGO_PUBLIC_MAVEN_REPO=https://maven.aliyun.com/repository/central
- SCAGO_PUBLIC_MAVEN_EVIDENCE=<产物根>/public
- GOWORK 为仓库外 sdk-contract-20261229/go.work，未写入模块文件。
- 首轮：go test ./cmd/scago -run '^TestPublic(SourceProjects|WorkspaceProjects|Relocation|AdditionalProjects|TargetEnvironmentProjects)$' -v -count=1 -timeout=25m。
- 修正后：go test ./cmd/scago -run '^TestPublic(TargetEnvironmentProjects|EvidencePreservesEarlierRunsAndSource|Relocation)$' -v -count=1 -timeout=25m，额外启用上述 SCAGO_PUBLIC_MAVEN_TEST。

九项目继续使用既有固定提交，前后校验干净。明确目标为 JDK17、Linux/amd64、JVM64、Ubuntu22.04/debian；全未知为 {}，不注入宿主事实。18 组完整 JSON 均通过保存/回读、图/入口/场景归属、明确候选保留和标准候选集合往返。明确目标候选依项目顺序 junit4、commons-lang、httpcore、guava、gson、jackson-databind、commons-collections、netty-tcnative、spring-cloud-openfeign 为 3/20/22/103/58/30/5/24/182，全部 complete。全未知的观察候选数量相同，Gson/OpenFeign 仍 partial：本次分别记录 24 次解析/16 完成场景/1 待决假设，26/16/6；其余 complete。不能用相同数量证明未探索目标没有其他依赖。探索策略与上限未改；探索前沿计数的可复现性和图增长仍由后续 P2 核查。

### 冻结三引擎原始采集与人工解释

初始 bundle initial-20261228 未变，OpenSCA 9700b232afe41ad22131ae6df6fc81069d66d0b6、MurphySec beabd55cf62d2e55bbcd67b021bc7ce775e7dbd1。通过 scripts/run_scans.py 的既有 replay 对 Gson、OpenFeign、Netty 分别采集 JDK17+Linux/amd64（explicit）、仅 JDK17（os-unknown）。六次各用独立源码副本、空本地仓库、构建关闭及同次公共响应记录；18 个独立进程均有效，原始及副本源码未改。共有环境不携带旧引擎不支持的新字段，不能把此处 os-unknown 和候选矩阵的全未知混称。

| 项目/共有目标 | OpenSCA | MurphySec | scago |
|---|---|---|---|
| Gson / explicit | 58 complete | 58 complete | 58 complete |
| Gson / os-unknown | 58 complete | 58 complete | 58 complete |
| OpenFeign / explicit | 182 partial | 181 partial | 182 complete |
| OpenFeign / os-unknown | 182 partial | 181 partial | 182 partial |
| Netty / explicit | 24 partial | 23 partial | 24 complete |
| Netty / os-unknown | 24 partial | 23 partial | 24 complete |

人工阅读各自原始 PURL/版本/qualifier 清单，Gson 58 项一致；Netty 23 项 POM 依赖和 OpenFeign 181 项 POM 依赖一致，包括 native classifier、多版本、测试依赖。scago/OpenSCA 额外识别 Wrapper 3.2.0，MurphySec 没有该工具。两项目同一源码 JAR 的 SHA256=e63a53cfb9c4d291ebe3c2b0edacb7622bbc480326beaa5a0456e412f52f066a，内部 pom.properties 明确 groupId/artifactId/version；scago 保留其条目和字节摘要并按各条件挂 build_tool，OpenSCA 的实际证据为相同 JAR 内 pom.xml。不是从文件名、仓库最新版本或用途猜测的组件。

节点/边是表示差异，不能当作遗漏判据：明确目标 Gson 的 scago/OpenSCA 为 1760/2768，MurphySec 为 2871/2864；原始关系中前两者各有 544 个多父节点，MurphySec 为树展开（多父节点 0）。scago 去重源项目身份为 7 项、保留 112 个条件项目节点，冻结 OpenSCA 将 112 个项目实例放入 project_components，MurphySec 为 7 个项目根。Netty 的 scago 596/716 比 OpenSCA 593/712 多三个工具条件实例及四条工具关系；OpenFeign 的 512/1070 对 511/1068 多一个工具实例及两条工具关系。未知 OS OpenFeign 的 scago 4096/8560 保留 80 图，旧 OpenSCA 2296/4806、MurphySec 5549/5544；分支完成边界和 DAG/树表达不同，不宣称所有路径等价。

旧引擎 partial 的代表原因重新检查了本次冻结响应：commons-parent 的 animal-sniffer 仅含 activation/properties/build；Netty graal、qdox solaris 只有属性，jboss include-jdk-misc 为属性/build。旧引擎保守记录未知 file/JDK/OS/environment 激活，scago 按实际图字段读取、默认 profile 抑制和既有扩展证明处理，图无影响的不降低组件覆盖。未知 OS 的 OpenFeign 仍有真正未穷尽分支：25 次解析、16 场景、1 待决，保持 partial。Gson 给定 JDK17 已 complete；完全未知则触及前沿上限，不能说“未知 OS 必然 partial”，也不能忽略其他未知目标。

每次完整命令、二进制摘要、原始 JSON 摘要、源码快照和仓库响应摘要在各 engines-<项目>-<目标>/report.json、execution.json 和 metadata 中保存。六次 manifest SHA256：
- Gson explicit：21638f930cdd85ba9f016b5ae306d1f1137ab2ca939a58975a2a38d44440427a
- Gson os-unknown：9323492ba63d76602caff265738855ef9acd8ce24fc28c58ef9931b3adc4e659
- OpenFeign explicit：1daf6ac5af5cae952839e10c852cac40f2e0def4cc4e404971a8c43956890eef
- OpenFeign os-unknown：d808190e064c6115ef3ab60c3558f80c16ea2eddb79fd2cd3b519ad911b9a0b8
- Netty explicit/os-unknown：e1846f7b670439e7afbb46ec962ca63062b9910d607f154779baa954ef31f738

### 验收范围与未完成项

go test ./inventory ./sbom ./maven ./cmd/scago -count=1 通过。scripts/test_sdk_consumers.py 的三模块联验及 vet 通过，生产依赖方向检查通过。相关包覆盖率：scago inventory 88.7%、sbom 90.0%、npmsource 90.4%、maven 93.1%、CLI 86.0%；OpenSCA 85.3%/69.8%/34.2%/91.8%，MurphySec 72.2%/89.9%/66.5%/25.3%，包顺序同上一节；日志 sdk-validation.log。未扩展全仓或 race。

inventory 28、maven 34 个生产文件仍超预警值，复核职责分别为共享清单与 Maven 解析，没有新增生产包或反向依赖；最大生产文件 319/404 行，CLI225、sbom365。没有新增比较器、读取本地 Maven 仓库、修改 TanSpec、执行真实项目构建或验证漏洞数据库命中。当前候选尚未正式发布，最终平台漏洞结果、条件增长优化、依赖版本固定、合并发布继续为独立未完成任务；本轮不自动提交、合并或清理工作区。

## 2026-12-29：Maven 条件影响、可复现性与按需版本求值（Goal 本轮）

### 复现结论与测量口径

在既有独立 worktree scago-core-convergence / feat/core-convergence、HEAD 05dd1af 上继续实施，保留此前候选改动。先用上一轮不可变二进制 scago-status-unified.exe 核查，不先假设存在随机错误。Gson/OpenFeign 的固定源码、环境 {}、显式仓库配置和冻结响应各重复六次独立 CLI 进程；新候选也各重复六次。每个阶段使用同一记录服务地址，种入此前采集的已接受响应并验证资源正文摘要；所有运行新增资源为零。两阶段服务端口与解析策略不同，不能直接用跨阶段的结果摘要判定语义差异。

只去掉 document.created_at、对 JSON 对象键规范化，数组、组件、声明、条件、决策、路径、诊断、状态及待决前沿均保留。旧、新各十二次在各自同输入组中完全稳定，没有复现随机结果；没有为假定的 map 问题增加排序或改写条件标识。摘要分别为：
- 旧 OpenFeign a1a9c3f9b045a278112f8cf5fd781d28ef332c7a41578b6f7c123a01814d9129；旧 Gson 63e8279ac48b5610e674ed3139a1e39ddb31ca68be3d79968918102c1916036a。
- 新 OpenFeign 1d87aecac2dd741e9ce240d685a650894db0249474a3e8a2ff70315b9794f619；新 Gson d1cbbd917a6e21e0a3f3ebe3c3dc77c8ca54c0b2c034430de356768d98905971。

| 全未知项目 | 旧尝试 / 完成 / 待决 | 新尝试 / 完成 / 待决 | 新候选 / 模块图 | 状态 |
|---|---|---|---|---|
| OpenFeign | 26 / 16 / 6 | 25 / 16 / 5 | 182 / 80 | partial |
| Gson | 24 / 16 / 1 | 24 / 16 / 1 | 58 / 112 | partial |

同一个完成目标场景可以有多个模块图，16 是场景限制，不是全部图数量。以上是解析次数测量，不宣称已经测得稳定的耗时提升。当前已观察候选没有减少，不能据此证明未完成分支无新组件。

### 根因、统一方案与保留边界

过度探索有三个入口：管理表构造提前读取未使用版本；属性型默认 profile 提前迫使无关激活条件分叉；远程 parent/BOM/依赖描述文件的 modules 被当成本地源码选择影响。冻结 OpenFeign 响应中，metrics-parent 4.2.25 的 jdk17 仅包含远程 modules 和构建配置，xmlunit-parent 2.9.1 的 java8+ 包含远程 modules 及构建属性；这些模块不是本次源码入口。netty-parent 4.1.110.Final 的 java11 还修改 jboss.marshalling.version，只有依赖确实采用它才应触发条件读取。这些原始 POM 保存在 baseline-spring-cloud-openfeign/metadata，未硬编码项目名来过滤。

选择沿既有属性读取链路减少探索，不新增独立影响分析器、全局有效模型缓存、子图去重器或比较器。管理匹配键仍按原语义求值；非 import 的版本绑定定义模型，实际被管理注入、传递覆盖、relocation 目标或物理别名合并采用时才读取。BOM 导入版本加载前仍求值；导入版本引用 BOM 自己的属性，继承管理项在消费子模型求值。显式依赖版本不会读取被其覆盖的管理版本。默认属性实际使用时继续保留其他 profile 对默认项的抑制，含依赖/源码模块等直接效果的默认 profile 仍须探索相关条件。

managed_version.go 是 Maven 内部能力，不扩展 inventory DTO 或导出接口；绑定只属于一次目标假设。管理版本延迟读取仍复用 expandWithEvidence 和 OS 会话字段转换，顺序为定义模型插值、再应用已有的 afterProjectsRead 字典；不会用导入者属性重写 BOM、反向激活源码 profile 或跨阶段借用有效模型。原始 POM/版本目录沿用任务内已接受来源缓存，模型与会话状态不跨场景或任务复用。跨凭据、路由、独立入口及模型阶段的既有边界不变。

condition_influence_test.go 在旧代码上复现：20 个未使用的条件属性/管理版本触及上限，partial 且 16 组图；修复后 complete 且 1 组图。另覆盖显式版本不读管理值、实际管理条件版本、属性默认抑制、BOM 定义属性及源码/远程 modules 的区别。condition_management_test.go 覆盖条件传递管理、条件 BOM 导入版本、relocation 目标、物理别名首个非空版本、延迟 OS 管理值、BOM 作用域及缺失事实保留未知组件。condition_isolation_test.go 八次调用交替未知与显式环境，核查继承与子模块覆盖、JSON 原样稳定、返回值修改不污染后续调用、调用方配置不变，并断言同任务每个实际读取的 POM 只读一次。

完整条件、非传播声明、模块与路径不按候选集合相同而合并。原有未知扩展、生成输入、未解组件身份和探索未完成仍有具体原因并保持 partial；未提高或删除既有 128 次尝试 / 16 个完成场景限制。解析策略从 scago-maven/v7 升至 v8，指纹相应变化；公共 JSON 保持未发布的 1.3，没有静默转换历史原始产物。

### 失败尝试与回归

influence-before.log 保存新用例在旧实现上的失败。第一次抽取公共 OS 字段转换时，传值的 modelDependency 与指向外层字段的指针混用，返回旧副本覆盖了更新；已有 OS 原位转换回归立即发现，influence-first.log 保留。修正为接收依赖指针、统一原位更新，实际声明和延迟版本调用同一转换源；influence-second.log 的 Maven/版本包均通过，未通过恢复旧兜底处理。

后补的复杂测试第一次缺少 relocation 中间 current:1 描述文件，导致真实 metadata_not_found，补齐必要原始 fixture。缺失 OS 管理版本的组件按既有合同保留 Version 为空，而不是删除组件；最初测试期望空版本列表，日志显示 [] 实际含一个空字符串，后来明确断言单个空版本候选。management-first.log 与 sdk-validation.log 保留这些测试错误，management-final.log 与 sdk-final.log 保存修正后的验证。没有改生产语义迎合错误预期。

### 真实项目与冻结旧引擎人工核查

产物根为 C:/ISEC/Deving/scago-acceptance-20261228/maven-conditions-20261229，历史目录和二进制均未覆盖。新二进制 scago-condition-v8.exe SHA256 为 5eb951ce3d00cdc5b99b50737c0b67bbb1e2cdbe37f4620ac74110e254aec5fa。candidate.json 保存 Go1.26.4/windows-amd64、HEAD、分支、未提交状态及 218 个 Go/模块文件摘要；二进制以 GOWORK=off 构建，构建后仅新增/调整测试，生产 Go 源码未再改变，不能只凭 HEAD 重建候选。

公共验收命令：go test ./cmd/scago -run '^TestPublic(SourceProjects|WorkspaceProjects|Relocation|AdditionalProjects|TargetEnvironmentProjects|EvidencePreservesEarlierRunsAndSource)$' -v -count=1 -timeout=25m。环境为既有九项目固定源码根、显式 Aliyun Central 镜像、SCAGO_PUBLIC_MAVEN_TEST=1、SCAGO_PUBLIC_MAVEN_EVIDENCE=<本产物根>/public，GOWORK 指向外部 sdk-contract-20261229/go.work。74.498 秒通过，日志 public-validation.log；包含九项目 18 组环境、既有单入口/目录及 Ant relocation。

明确环境 JDK17/Linux-amd64/JVM64/Ubuntu22.04-debian 下九项目均 complete，候选依次为 3/20/22/103/58/30/5/24/182。全未知 {} 的 Gson/OpenFeign 为 partial，其余 complete，所有组通过完整 Result 保存读回、图/场景边界、明确环境候选保留及 CycloneDX 匹配候选往返。源码前后干净且固定提交不变；每组原始环境、参数、日志、结果和标准投影保存在 public。通过测试不等于 18 组分析都 complete。

冻结 bundle initial-20261228 不变：OpenSCA 9700b232afe41ad22131ae6df6fc81069d66d0b6、MurphySec beabd55cf62d2e55bbcd67b021bc7ce775e7dbd1。对 Gson、Netty、OpenFeign 使用 scripts/run_scans.py，显式 --baseline-bundle、--source、--output、--candidate、--repository、--maven-environment 和 --timeout 600，分别独立采集 JDK17+Linux/amd64 及仅 JDK17/未知 OS，共六份采集、18 次有效执行。每份保留独立源码副本、空本地仓库、构建关闭、冻结公共响应与 manifest、原始 schema 1.0 旧清单及 schema 1.3 新清单。原源码和副本均未改变，不把旧原始结果按新合同重读或重标版本。

| 项目 / 两种共有环境 | OpenSCA 候选 / 状态 | MurphySec 候选 / 状态 | scago 候选 / 状态 |
|---|---|---|---|
| Gson / 明确 OS、未知 OS | 58 / complete | 58 / complete | 58 / complete |
| Netty / 明确 OS、未知 OS | 24 / partial | 23 / partial | 24 / complete |
| OpenFeign / 明确 OS | 182 / partial | 181 / partial | 182 / complete |
| OpenFeign / 未知 OS | 182 / partial | 181 / partial | 182 / partial |

人工阅读原始身份/版本和 classifier：Gson 58 个 POM 身份一致，Netty 共有的 23 个及 OpenFeign 共有的 181 个 POM 身份未见差异；Netty 的 netty-jni-util sources、OpenFeign 的 Netty linux-x86_64/osx-x86_64 变体均保留。scago/OpenSCA 多出的 Apache Maven Wrapper 3.2.0 来自源码同一 JAR，SHA 为 e63a53cfb9c4d291ebe3c2b0edacb7622bbc480326beaa5a0456e412f52f066a；OpenSCA 读取 JAR 内 pom.xml，scago 保存 pom.properties 条目与 JAR 字节证据，MurphySec 未提供此工具。未运行或执行 Wrapper。

图数量差异保留原因：Gson OpenSCA/scago 为 1760 节点/2768 关系，MurphySec 2871/2864，后者按树展开共享后代；Netty OpenSCA 593/712、scago 596/716，增加的是四场景各自 Wrapper 根关系；明确 OpenFeign OpenSCA 511/1068、scago 512/1070，同样是逐场景工具归属。未知 OS 的 OpenFeign OpenSCA 2296/4806、MurphySec 5549/5544、scago 4096/8560，旧图表示与条件策略不同，不能声称全部路径等价。完整未知 {} 的 scago 为 4096/8544，与已知 JDK17 的 8560 关系不同，属于不同输入。

旧 Netty partial 来自 commons-parent 39/47 的 animal-sniffer 未知文件；未知 OS 另包含 native 构建 profile。旧 OpenFeign partial 包括 graal、asciidoc、animal-sniffer、JBoss multi-release、CI 等构建相关未知激活。scago 对无组件影响的配置保留 coverage=none 信息，对实际依赖/声明条件保留独立图，未只删除诊断来升 complete。未知 OS 的新 OpenFeign 同样实际未完成：25 次尝试、16 个完成场景、1 个待决假设，partial。没有引擎间自动等价判定或新增比较器，也不将候选一致当作 TanSpec 漏洞结果已经验收。

### 联验、架构及交付边界

scripts/test_sdk_consumers.py 最终通过：三个模块自己的相关包测试、vet、生产依赖方向均通过，日志 sdk-final.log。scago inventory/sbom/npmsource/maven/cmd/scago 覆盖为 88.7%/90.0%/90.4%/93.2%/86.0%；OpenSCA opensca/inventory、opensca、cmd/format、opensca/settings 为 85.3%/69.8%/34.2%/91.8%；MurphySec inspector、sca、cmd/murphy/internal/scan、module/pnpm 为 72.2%/89.9%/66.5%/25.3%。未宣称低覆盖的既有包达到统一阈值。另 go test ./maven ./versionaudit/mavenversion -count=1 -cover 通过，版本包 88.8%，并单独完成其 vet。

gofmt 无剩余文件，三个候选 worktree 的 git diff --check 通过，模块文件未改变。Maven 35 个生产文件、inventory 28 个超过数量预警，复核仍各自围绕 Maven 解析和共享清单；最大文件分别 406/319 行，新内部版本绑定没有引入混合业务、引擎反向依赖或额外框架。没有运行全仓或 race，没有修改旧引擎生产实现、发布版本、接入 TanSpec、合并或清理候选工作区。

本 Goal 的本轮范围已完成：同输入稳定性核查、条件影响追踪、测量后减少无关探索及约定回归通过。进一步未知域穷尽、通用有效模型/子图缓存、更广 Maven 行为仍需独立测量与任务安排；当前保留的 partial 是已知边界，不包装成完整结果。

## 2026-12-29：探索与累计资源 Goal，第一阶段记录

用户明确选择 schema 1.4、拒绝旧版、保留历史产物，以及累计实际读取量/保留元数据逻辑字节双上限；后续强调必要覆盖优先。完整目标还包括累计资源生命周期、按测量优化复用、固定输入稳定性、九项目 18 组与冻结旧引擎独立采集，不能用本阶段测试代替最终验收，不发布或接入 TanSpec。

### 已实施的探索契约

inventory.MavenExplorationLimits 定义唯一默认值、有效正数校验与 JSON DTO；maven.ResolveOptions.Exploration、CLI 两项参数、ResolutionContext.Maven.Exploration、配置指纹复用同一配置。Explore 原接口直接增加配置参数，没有 WithOptions/V2 并行接口；所有核心及两个候选 SDK 的调用方同步迁移，原生 SDK 暂传零值保留原默认策略。每次入口依赖探索及每次结构归属探测分别应用上限，累计模型/图预算仍归整个 Resolve。完成场景可包含多模块图，未改为图数量上限。

原有 128 次尝试/16 个完成场景作为默认值保留，显式正数可调整，没有额外隐藏场景上限。非法输入在探索前拒绝；达到任一边界时只有仍有待决前沿才报告 ScenarioLimitError，未穷尽保留完成结果、条件及 partial，取消/原生失败仍沿原契约返回。存储的 Maven 上下文必须携带实际有效限制。schema 从 1.3 升至 1.4，策略 v8 升至 v9；读取和重新发布旧版均拒绝，采集脚本只把当前候选绑定到 1.4，冻结引擎仍为 1.0。历史产物没有覆盖、重标或删除。

### 已完成验证与测量

配置表驱动测试覆盖默认/显式/独立限制/负数；版本包覆盖完成数与尝试数边界、穷尽恰好达到完成上限、非法配置不执行回调。Maven 构造 5 个真正改变组件的独立条件，受限 1/默认16 均 partial，32 场景时 complete、共6个组件，确定依赖和每个分支条件保留；CLI 1/2 场景验证实际退出状态、组件及 Result 保存读回的有效参数。配置指纹分别核查两个参数改变；旧版本拒绝回归补充 1.3。

实际命令 go test ./inventory ./sbom ./maven ./versionaudit/mavenversion ./cmd/scago -count=1 -timeout=10m 通过；两个候选引擎分别在 opensca/sca/java、module/maven 运行 Target/Deferred/MetadataSession/ProfileDiagnostic 相关回归通过，Murphy inspector 命中相关结果回归，OpenSCA inventory 在该限定正则下没有匹配测试，不用其空运行冒充覆盖。随后 scripts/test_sdk_consumers.py 完成三个模块各自相关包测试、vet 与核心生产依赖方向检查；核心 inventory/sbom/npmsource/maven/cmd/scago 覆盖88.6/90.0/90.4/93.1/86.2%，其他包范围同既有脚本。采集脚本8项 Python 回归通过。没有运行全仓或 race，模块文件未修改。

资源与探索测量根 C:/ISEC/Deving/scago-acceptance-20261228/maven-resources-20261229，原 baseline.cpu/mem 为未修改 v8 的四组 Gson/OpenFeign CLI 测试，全部通过，复用390份冻结响应、无新增。四次测试累计 alloc_space 约12.48GiB，不是峰值或保留内存；主要分配为 appendReferences 1.96GB、management 累计3.45GB以及 JSON/证据复制。Gson/OpenFeign 单环境接受响应体合计约0.74MB/3.29MB，不能把原始数据尺寸当作有效模型或输出实际内存。

exploration-v9/summary.json 保存全未知两项目各1/16/32/64完成上限、尝试上限512的8次新 CLI 测量、完整参数和结果；各次仍无新增响应。Gson 32/64均 complete、58候选/224图/3520节点/5536关系；16为partial、24次尝试/16完成/1待决。OpenFeign 16/32/64分别25/53/104次尝试，16/32/64完成，5/9/7待决；182候选均保留，图80/160/320，关系8544/17102/34222，均partial。增加覆盖需要保留更完整的条件路径，不能据相同候选集合合并。测量二进制 scago-exploration-v9.exe SHA256=7062393a0432bca20d36abc9b85f2d07af4a667d0f3d7a60795db5a9507aadfa；此后只新增文档和 GoDoc，尚未实现资源计量或复用优化。

### 尚未完成

累计读取/保留逻辑字节控制仍待实现：必须覆盖源码 POM、版本目录、SNAPSHOT、Local/Versions 回调、核心扩展及验证 JAR/Wrapper，不能只计 repository.read 而遗漏 Catalog 路径。失败读取/重试计入实际读取量，成功缓存复用不重复计入保留量，保留逻辑字节不冒充进程内存。需要验证资源耗尽保留已确认结果、清理及任务/场景隔离，再按上述分配热点测量后选择复用方案；最终18组及冻结采集待最终候选重做。必要覆盖优先，不能用过小上限或静默忽略缺口获得低开销或 complete。

## 2026-12-29：探索与累计资源 Goal 完成及最终验收

本节是上述第一阶段的后续最终状态。在 scago-core-convergence / feat/core-convergence、HEAD 05dd1af 的既有独立 worktree 继续，保留此前工作；候选消费者仍为 opensca-sdk-contract / murphysec-sdk-contract。用户强调必要覆盖优先，本轮不通过忽略真实条件、版本或路径省资源。资源限制仅作异常保护，达到限制须保留事实并公开未知范围。本节完成已确认 Goal 的配置、资源、实测复用与约定验收，不代表所有 Maven 未知条件已穷尽；未发布、合并或接入 TanSpec。

### 统一资源契约与计量边界

- inventory.MavenMetadataLimits 是累计元数据参数的唯一 DTO/默认值/校验入口；ResolveOptions.MetadataLimits、CLI -max-read-bytes / -max-retained-metadata-bytes、resolution.maven.metadata_limits 和配置指纹使用同一有效配置。零值默认累计读取 1073741824 字节（1 GiB）、保留逻辑元数据 536870912 字节（512 MiB），负数拒绝。选择高于本批固定公共样本原始输入量的保护值，不用小额度制造省资源效果；不声称这些值对所有项目最优。
- 保持 schema 1.4、策略 scago-maven/v9。1.0/1.1/1.2/1.3 读取和重发布拒绝；此前未发布、缺少 metadata_limits 的阶段 1.4 草稿也拒绝完整 Maven 上下文读取，避免缺少限制字段被静默补齐。原生外部引擎可以不提供 Maven 上下文。历史二进制、源码、日志和原始结果全部保留，不重标或自动转换。
- 计量范围包括源码 POM、远程 POM、版本目录原始 XML、SNAPSHOT 元数据、Local/Versions 回调、核心扩展及验证 JAR、Wrapper 配置和源码 JAR。SDK 实际消费正文/返回输入的字节，包括失败读取、重试及错误回调返回的数据；不是 TCP 流量。Local 回调按返回正文，Versions 回调按字符串 UTF-8 字节合计，内部隐藏 I/O/分配由调用方负责约束。
- 流式读取保留一个实际计入读取量的探测字节，以区分精确 EOF 和截断；超过阈值后不接受截断数据，后续新的 Fetch 不再执行，但已接受缓存仍可继续使用。返回型回调数据已经存在时如实累计其全部长度，不能只计额度余量假装实际读取较少。
- 保留量是已接受输入在任务存储中代表的原始大小，不是实际 Go 堆、驻留内存或累计分配量；来源身份去重。原生目录按 XML 原始字节，回调目录按返回列表字节；未进入缓存的目录不计为保留。归档派生内容不重复收取已经计量的原始归档。失败的保留准入不提交缓存，也不占用额度，后续更小输入仍可准入。
- 每次 Resolve 持有自己的资源账本和元数据存储，各入口/场景共享已接受原始资源，有效模型仍各自独立；所有返回路径 defer release，reader 在读取点关闭。结果归一化后独立拥有证据。没有全局缓存或本地 Maven 仓库。
- 资源超限使用 mvn_metadata_read_limit / mvn_metadata_retention_limit，带 observed/limit/资源和未知范围；不误标 invalid XML、404 或 inactive。确认过的组件、版本、声明、条件和路径继续返回，缺少后代保持 partial。入口未接受事实时 SDK 返回显式 partial，不偷换到 Scan；CLI 无有效依赖部分结果和工作区全部入口失败仍使用原有退出/生命周期语义。正常无资源诊断时不额外执行一次全结果 Normalize。

### 准入失败提交临时模型的根因与修复

TestUnadmittedDescriptorCannotCommitProvisionalModel 先复现失败：root 声明 library:1，保留额度只容纳 root，而 library POM 内有 uncommitted:9。Repository 的 validate 回调先构造 accepted 临时有效模型，随后 remember 准入失败，Repository 返回 POM=nil 和诊断；loadModel 原先只检查回调捕获的 accepted，仍把未准入模型作为成功模型提交，甚至使用空响应摘要。

统一在有效模型提交边界同时要求 result.POM 与 accepted 非空，准入失败后不信任临时模型；继续保留已确认的 library:1 声明，但不发布未接受描述文件的 uncommitted:9 闭包。没有增加坐标特判或第二条解析路径。原始失败及修复后相关资源/条件回归分别保存在外部 resource-admission-before.log / resource-admission-after.log；该回归先失败后通过。资源控制的早期公共性能采样没有触发额度，不能替代此失败回归。

### 根据测量选择复用方式

1. 已接受原始 POM/目录继续任务内复用，管理值、默认抑制、属性求值、OS 会话和模块选择仍属于场景。直接跨场景共享有效模型或仅按组件集合合并图会混淆实际字段影响，本轮不引入这种缓存。
2. 四组公共场景采样中，资源控制版本累计分配 pprof 为 12679.44 MB，appendReferences 为 1905.44 MB；management 累计约 3402.77 MB。热点之一是 dependencyEvidence 为固定九字段反复克隆完整证据切片，以及 reflect.DeepEqual 对完整 Reference 的反复装箱。
3. appendReferences 保留独立拥有切片的契约；dependencyEvidence 改为一次计算容量、在本次调用独占缓冲中按原字段顺序追加，仍按完整值去重。标量字段先比较，Location 保留值比较；不改写输入或指向的位置。没有跨调用/场景共享缓冲，没有共享可变模型。property_evidence_test.go 验证顺序、去重、不同地址等值位置、nil 与返回值修改不回写输入。
4. evidence-benchmark-before.log / after.log 的三个固定用例、每次200ms重复三轮：literal 1440 B/10 alloc →144 B/1 alloc；version 2880 B/13→288 B/1；repeated 5472 B/29→896 B/1。这只证明局部构造，不外推整机吞吐。
5. 同390份冻结响应的四组最终采样为11041.71 MB，较资源控制版本累计分配降低约12.9%；management累计降至1735.28 MB。对应 metadata-control-v9/control.mem 与 evidence-reuse-profile-v9/reuse.mem、各自CPU、测试二进制和日志。采样 alloc_space 是四次执行累计分配，不是峰值或同时驻留内存；未做峰值内存验收，也不以一次运行耗时承诺吞吐提升。

### 可复现性与探索覆盖

外部证据根 C:/ISEC/Deving/scago-acceptance-20261228/maven-resources-20261229。最终 CLI 为 reuse-validation-v9/scago-maven-v9.exe，SHA256=f614206dc0d1b77c9141cc477f371951fdb6377047287a7ae1c7d32d4d16a97a；优化前资源版本 scago-resources-before-reuse.exe SHA256=5646c5629ffa3cf16cfbd6ef3fc8aacb5eb94be2c2c283e4a3d1b9acc9efd315。两者均已包含临时模型准入修复，差异是证据构造优化。candidate.json 固定源码文件摘要、HEAD、分支、Go1.26.4及二进制摘要；最终源码与该清单逐项一致。

Gson/OpenFeign 各测明确环境、全未知默认配置及全未知扩大配置，优化前后各两个独立 CLI，共24次。每组使用同一记录地址、同一源码/环境和390份固定响应，新增资源零；仅删除 document.created_at 后对完整 Result 计算摘要，六组各四次摘要完全一致，包括组件、版本、证据、条件、路径、诊断及覆盖前沿。Gson扩大配置为512/32，complete、58候选/224图；OpenFeign为512/64，partial、182候选/320图。没有将本引擎结果摘要核查包装成跨引擎比较器。

此前 exploration-v9/summary.json 的8次1/16/32/64测量仍保留。默认128次尝试/16完成场景不改变；Gson全未知32可穷尽，OpenFeign64仍有7个待决假设。相同候选数量不能证明所有条件路径已覆盖，不把 partial 提升为 complete。

### 最终回归与接受边界

- final-targeted.log：go test ./inventory ./sbom ./npmsource ./maven ./mavenrepo ./versionaudit/mavenversion ./cmd/scago -count=1 -timeout=15m 及同七包 go vet 均通过。新增业务回归包括精确边界、失败读取/重试、缓存复用、目录原始XML/回调、SNAPSHOT、核心扩展/Wrapper/JAR证明、工作区早期结果保留、活跃但未读取子模块、条件版本/条件保留及新任务恢复。
- final-sdk-and-scripts.log：scripts/test_sdk_consumers.py 使用两候选消费者独立断言，三个模块相关包测试、vet、核心无反向依赖检查通过；另分别执行原生 opensca/sca/java、module/maven 的 Target|Deferred|Metadata|Profile|Scenario 相关回归和vet，均通过。核心 inventory/sbom/npmsource/maven/cmd/scago 覆盖88.9/90.0/90.4/93.2/86.8%；OpenSCA inventory85.3%、opensca69.8%、cmd/format34.2%、settings91.8%；Murphy inspector72.2%、sca89.9%、scan66.5%、pnpm25.3%，不声称所有旧包满足额外覆盖率阈值。mavenrepo/mavenversion 本轮执行测试和vet，未重新测量包覆盖率。
- 第一次从根目录以 unittest scripts/... 启动两脚本回归，因脚本目录未在导入路径而失败；日志保留，不修改业务代码迁就启动错误。改到 scripts 目录执行 python -B -m unittest test_run_scans test_sdk_consumers_test，10项通过。最终脚本验证成功见 final-sdk-and-scripts.log，不能把原错误命令声明为成功。
- public-final-v9/public-validation.log：设置固定公共源码目录、记录仓库和外部证据目录，执行 go test ./cmd/scago -run '^TestPublic(SourceProjects|WorkspaceProjects|Relocation|AdditionalProjects|TargetEnvironmentProjects|EvidencePreservesEarlierRunsAndSource)$' -v -count=1 -timeout=25m，通过（Go63.478s）。原有单入口/目录/五扩展项目和公开Ant全部通过；九个固定项目每个明确/全未知环境共18组均完成CLI保存读回、图归属、覆盖诊断和CycloneDX候选往返，源码提交/清洁状态前后验证。390份种入响应加195份新接受响应，均保留在该次metadata manifest。
- 最终九项目候选数依次JUnit3、Lang20、HttpCore22、Guava103、Gson58、Jackson30、Collections5、Netty24、OpenFeign182；明确环境全部complete。全未知Gson/OpenFeign仍为partial，原因只有未穷尽探索；其余complete。默认字节限制没有触发，未知结果保留本次明确环境的全部候选；这一对照不证明未知域所有组件都已发现。
- 源文件均不超过500行；inventory29、maven36个非测试文件触发职责复核。前者仍是统一事实/图/发布与校验契约，后者仍是Maven有效模型、会话、解析及任务资源生命周期。新metadata_budget.go只拥有任务计量和资源诊断，仓库/来源沿既有session装配，inventory参数不依赖具体解析器；未为计数另建领域包或复制Catalog规则。三个模块依赖方向、gofmt、diff --check通过，模块文件未变；没有运行全仓或race测试。

### 冻结旧引擎独立采集及人工差异

frozen-engines-final-v9 下为 Gson、Netty、OpenFeign ×明确JDK17/Linux/amd64及仅JDK17/未知OS六份采集、18次有效执行。仍使用不可变 initial-20261228 bundle（OpenSCA9700b232afe41ad22131ae6df6fc81069d66d0b6、MurphySec beabd55cf62d2e55bbcd67b021bc7ce775e7dbd1）与上述最终候选，逐项验证二进制摘要；不把新scago编入冻结旧引擎。脚本保存独立源码副本、空本地仓库、关闭构建、共同冻结响应和每进程命令/退出码；failure_reason均为空，原源码/副本未变化。旧结果schema1.0与候选1.4各自校验，不用新读取器重解释旧结果。

按 namespace/name/version/classifier 人工阅读独立原始清单及诊断，本次明确环境的结论：

| 项目 | OpenSCA / Murphy / scago候选 | 组件与图差异原因 |
|---|---|---|
| Gson | 58 / 58 / 58 | 58项POM身份/版本相同，Guava的多个版本及ASM7.2/9.6均保留。OpenSCA与scago1760节点/2768边，Murphy2871/2864是逐路径树展开；OpenSCA项目根实例112，scago唯一项目7配112个显式场景图，不能按project_components长度认定多报。三方在本次JDK17下均complete。 |
| Netty | 24 / 23 / 24 | 共同23项POM身份/版本，包括netty-jni-util的sources classifier；差一项是org.apache.maven.wrapper:maven-wrapper:3.2.0，Murphy没有收录。OpenSCA593节点/712边、scago596/716，后者有4条build_tool根路径；Murphy718/712为树展开。旧引擎animal-sniffer文件激活不确定导致partial，scago保留图无影响的诊断并complete。 |
| OpenFeign | 182 / 181 / 182 | 共同181项POM身份/版本，含netty-native的linux-x86_64与osx-x86_64，不按目标Linux丢弃声明明确的classifier；Wrapper造成相对Murphy多1项。明确环境OpenSCA511/1068、scago512/1070为两条工具根路径差异，Murphy1237/1232为树展开。旧引擎的graal、asciidoc、JBoss构建profile及旧OS family/JDK判定仍产生partial；scago按实际组件图影响处理，明确环境complete。 |

Wrapper证据来自源码.mvn/wrapper/maven-wrapper.jar，SHA256=e63a53cfb9c4d291ebe3c2b0edacb7622bbc480326beaa5a0456e412f52f066a。OpenSCA记录内嵌pom.xml，scago记录归档摘要及pom.properties坐标；没有执行或下载Wrapper。工具用途与普通依赖身份分开，不能因工具路径多就声称多出POM依赖。

未知OS情况下，Netty旧引擎另外记录Windows构建profile不确定，scago仍complete；Gson仅JDK17已complete，不能与完全未知{}下的partial混淆。OpenFeign旧OpenSCA2296节点/4806边、Murphy5549/5544，scago4096/8560、80图且partial，明确记录25次解析/16完成/1待决；完全未知{}是4096/8544、5待决，输入不同不相互替代。条件枚举及树/DAG表达都影响图数量，不能据候选数量相同宣称所有路径或条件等价。

本轮没有自动跨引擎比较器、漏洞数据库匹配或TanSpec持久化/漏洞结果验收。真实未知前沿、进一步有效模型/子图复用、更广Maven语义与正式发布/平台接入仍留待独立任务；已完成的配置、资源保护、局部安全复用与约定回归均有当前候选证据。

最终闭环索引为外部 maven-resources-20261229/final-audit.json：重新核查24份完整结果摘要、18组目标用例及其实际缺口、6份三引擎报告/18进程状态、2641条元数据正文摘要、最终候选源码与二进制摘要。相关测试/静态检查均已取得退出码，三个模块go.mod/go.sum未变；首次Python启动错误单独保留并由正确目录下10项通过记录闭环。所有命令会话已收集结束，最终仅同步既有文档，没有再修改已验收的生产源码。

## 2026-12-29：合并复核与下一阶段规划

用户要求规划下一步，当前结果无问题即合并更新。本次范围为scago本地main；两个原生引擎候选适配仍在各自隔离工作区，远程推送、依赖发布固定及TanSpec接入不属于本次操作。

合并前main为d0ce707，功能分支feat/core-convergence为05dd1af并含本轮未提交实现。确认main工作区干净、main是功能分支祖先，采用快进合并保留已有历史；本轮224个Go/模块源码摘要与已验收最终候选清单完全一致。原始18组回归、24次稳定性和6次冻结三引擎采集的证据保留，完整索引仍是maven-resources-20261229/final-audit.json。

另外关闭临时Go workspace，在scago自身模块以GOWORK=off运行七个受影响包的go test -mod=readonly（-count=1 -timeout=15m）及go vet，均通过，确认独立模块构建不依赖两个候选引擎或临时替换。命令与退出码见外部maven-resources-20261229/merge-review/independent-module.log及review.json，没有扩大到全仓或race。之后只补充既有TODO与本记录，不更改已验收生产源码。

下一阶段计划见共享依赖解析工具包方案第19节：先追踪OpenFeign待决条件的实际影响，再改进目标内部深度优先带来的覆盖顺序；按测量决定进一步安全复用，并执行固定输入/九项目18组/受影响项目冻结采集。Gson32穷尽、OpenFeign64仍partial是当前边界，不因此宣称Maven未知环境全部完成；本次只记录规划，不提前实现新策略或变更外部契约。

快进合并后复核主工作区源码与已验收摘要一致，再清理scago本次临时worktree和已合并功能分支；两个SDK worktree及仓库外历史原始产物保留。历史Go workspace保存当时路径，后续SDK联验使用主工作区的scripts/test_sdk_consumers.py重新按当前路径装配临时workspace，不改写历史验收配置。

提交前的文件归属保护曾因验收清单使用Windows反斜杠、Git路径使用正斜杠而中止，尚未暂存或提交；统一为仓库相对路径后70个改动文件均属于已验收源码或本轮文档/脚本。只规范化校验路径，不改写源码或原验收摘要。

本轮实现已以8b3d0b7提交并快进合入本地main。后置原始字节校验发现主工作区原有dependencycache/storage.go、storage_test.go与go.sum仍为CRLF，Git已提交内容为LF且摘要与验收完全一致；快进合并不会重写内容未变的既有文件，因此产生物理字节差异。逐文件确认仅换行不同后，以当前HEAD的已提交字节统一工作区物理换行，224个Go/模块文件的原始摘要全部恢复一致，Git仍干净，没有源码语义或依赖变化。换行统一后曾出现Git状态标记修改但diff为空，已确认工作区/索引/HEAD三方字节完全相同；仅重新登记三文件以刷新索引统计，暂存差异仍为空。前述路径分隔符与本次物理换行是不同的Windows校验边界，均在保护检查处定位并闭环，未降低校验或重做解析修补；证据见merge-review/checkout-differences.json及合并日志。

## 2026-12-29：按消费需求探索 Maven 条件效果

从干净 main 525cf3d 创建 feat/maven-demand-conditions 与独立工作区 scago-maven-demand。保留完整父链及既有探索器；没有增加 CLI 参数或外部字段，schema 仍为1.4，解析策略升至 scago-maven/v10，使配置指纹区分新语义。默认128次尝试/16个完成场景及资源上限不变。没有修改、替换或发布两个原生引擎，也未接入 TanSpec。

### 根因与实现边界

- 原来把任何 dependencyManagement 都当成立即的图效果，即使20个条件管理项一个也不使用，也会达到16场景并 partial。现在只对字面量、非 import 的管理键记录场景内需求；模型注入及根管理覆盖传递依赖时请求相应条件，草稿仍由原探索器丢弃并重放，完整结果经过原继承/管理/冲突解析路径生成。管理项缺失的负向查询同样触发需求，不能只索引草稿中已存在的条目。
- 子级已确定的标量管理字段屏蔽祖先对应字段；排除项仍保守保留。本地条目和较早的 BOM 导入屏蔽整个后续导入条目。显式声明的版本不会因只提供版本的管理项而展开条件。根管理按模块的 artifact handler 转换键，保留 test-jar 与 jar/tests 别名的传递覆盖。默认 profile 的抑制条件仍绑定声明 POM，按被消费的效果求值。
- BOM 导入、动态管理键/动态 import scope、仓库及模块影响继续保守处理。并非只选几个父 POM，也不按组件名单事后删除分支；不能证明无影响的条件仍探索，未穷尽仍 partial。
- 沿实际角色继续核查发现：依赖描述符的 build extension 不执行，但激活判断先于角色消费，仍为 Infinispan 父描述符 jakarta-transform 的文件条件展开。新增场景内 extensionDemand：仅选中项目及其可继承父声明由 projectExtensions 消费，依赖描述符和 BOM 不消费；inherited=false、源码扩展和默认抑制分别回归。与扩展共处的管理项、属性等效果独立保留。
- extensionDiagnostics(false) 原先通过 activeExtensions 普通插值读取条件插件版本，信息诊断也能请求探索。现统一使用 observe 插值：通过原激活判定只观察确定值，未知表达式原样保留，不调用延迟生命周期 evaluator、不触发条件，也不以系统属性覆盖未知项目属性。项目实际能力验证和依赖字段仍使用正常求值。这使信息诊断不再改变依赖覆盖。

### 复用与资源

先采样再优化，没有引入跨场景的有效模型或子图缓存。OpenFeign 的管理表构造是明显热点：以前每层导入都复制大声明及证据，且在确认优先级前构造被丢弃的项。现在同一假设内使用不可变 managementEntry 链共享 BOM 声明，实际消费者才构造导入路径证据；原声明、版本定义模型和 OS session 的归属保留。消费者修改返回的容器不污染共享输入，结构改变仅在 maven 内部。没有按相同组件集合合并不同条件路径。

隔离管理条目复用阶段的同390响应、同80图 OpenFeign 采样累计分配由7568.74 MB降至6866.28 MB，约9.3%；management 自身 flat 从893.70 MB降至226.66 MB。证据为外部 maven-demand-v10-profile-before 与 maven-demand-v10-profile-final 的 cpu/mem.pprof。该采样是累计分配，并非峰值内存；后续角色/观察修复又改变了所覆盖的场景，不将不同场景的时间或分配量直接当作同工作量性能承诺。

新增需求/角色能力仍在 maven 包，依赖方向保持 maven → inventory/mavenversion，没有新公共接口或反向依赖。非测试源文件已超过20个预警线，本轮按管理消费与扩展角色两个现有 Maven 子能力审查；没有为了文件数机械拆包，各文件仍低于500行。

### 验收与真实差异

- go test ./maven ./versionaudit/mavenversion ./cmd/scago -count=1 -cover 及相同范围 go vet 通过。新增用例覆盖未使用管理项、必要与无关条件混合、父/BOM/描述符/传递管理、缺失版本、默认抑制、版本覆盖、scope/exclusions、别名、保守动态键/import、共享证据所有权、扩展消费者角色及观察诊断。未运行全仓或 race。
- 固定九项目18组明确/全未知目标环境的 CLI 审计、结果读回、图归属及 CycloneDX 候选往返通过。记录在 maven-demand-v10-public-final3，使用既有585份响应，无缺失或新增响应，源提交与清洁状态前后核查。明确环境全部 complete；全未知仅 OpenFeign 仍 partial。Gson 在默认16场景内已 complete，58候选/112图；此前需32场景、224图。HttpCore未知由10图降至5，Guava由25降至14，Jackson由8降至4，均保留原候选。
- OpenFeign 明确环境由10图/512节点/1070关系降至5/256/535，182候选不变。JDK17、未知OS由25次尝试/16完成且待决，变为9个完成场景/45图/2304节点/4815关系并 complete。完全未知不能与仅未知OS混用：默认16场景仍 partial，28次尝试、7待决、80图/4096节点/8551关系；64场景仍 partial，115次尝试、9待决、320图/16384节点/34231关系。
- 全未知待决数量从5变7不是新增无效父文件探索：原16个完成场景全部留在同一JDK区域；当前已覆盖4个JDK条件区域，并进入JDK12/13及aarch64条件。无用的 Infinispan 文件条件和诊断专用JDK1.7条件已消失。前沿大小不能直接当作覆盖进度；仍保留实际待决JDK/OS条件，未声称完全未知已穷尽。
- maven-demand-v10-final3 保存冻结390响应下的独立 CLI 输出、Gson32以及OpenFeign16/64测量；OpenFeign16重复两次完整结果仅排除 created_at 后摘要相同，没有环境或条件污染。该目录还保存OpenFeign × JDK17/Linux/amd64及JDK17/未知OS的6次冻结旧引擎/新候选独立采集。失败原因均为空，原源码与副本不变，没有新跨引擎比较器。
- 人工核查两组均共享181项POM身份/版本，OpenSCA/scago额外保留源码内 Maven Wrapper 3.2.0，Murphy未收录。旧引擎均 partial，旧诊断包括CI环境、animal-sniffer和asciidoc文件激活；scago将无图影响效果作为信息保留，两个对齐目标均 complete。Murphy树展开与OpenSCA/scago的图表达也影响节点/关系数量，不能拿数量直接判漏。没有漏洞数据库匹配或最终漏洞结果等价验收。

最终接受候选、源码摘要、测试原始日志和再次采集闭环索引为外部 maven-demand-v10-accepted；上述 probe/final/final2/final3 是保留的阶段产物，不覆盖或重标。最初测试辅助输入曾重复声明 dependencyManagement，排除声明断言也错误地使用组件的版本化PURL；已按现有POM及声明契约修正测试，未修改引擎迎合断言。外部启动脚本曾误用探索参数名及JavaScript含美元符号的字符串替换，均在入口失败，改用既有 -max-scenario-attempts 和完整参数构造后成功；不将这些启动失败归为解析器失败。

待用户确认后才合并与清理本分支；正式发布、跨场景有效模型/子图复用、其余未知JDK条件的进一步影响证明和TanSpec接入仍为后续任务。

## 2026-12-29：按传播资格消费条件坐标与管理项

在独立工作区 scago-maven-demand、分支 feat/maven-demand-conditions 的干净提交5702ed7上继续实施。此前先用冻结390份仓库响应追踪 OpenFeign 待决条件，并运行21组JDK输入（含边界/未来前缀样例），每组完成9个OS条件场景；SDK匹配候选的完整身份/版本始终为相同182项。Netty 的 JDK 属性只改变不向消费者传播的 JBoss Marshalling optional/test 声明，OS/架构属性只改变同类原生库声明；XMLUnit 的JDK≥14管理项用于其自身测试，JDK≥9则增加真实JAXB路径，不能因候选已存在而删除这条边。调查原始结果保存在外部 openfeign-condition-impact-20261229。

### 根因、方案与实现

- 原流程在确定外部依赖描述符的声明是否传播之前，先展开坐标、版本并注入全部管理值；继承合并和管理表构造也为暂未消费的动态坐标读取条件属性。因此仅用于说明未传播声明的值，也会消耗完整场景。扩大上限会继续枚举这些组合；按组件数量相同跳过条件又不能保证路径、scope、排除和候选完整。本轮选择根据实际字段消费证明无影响，保留原探索器和正常解析路径。
- 新增 preparePropagation：先观察已确定的排除传播原因，再求 optional/scope；缺失 scope 允许读取描述符管理项所提供的 scope，只有资格确定后才消费完整坐标、版本和根管理覆盖。直接依赖、源码模型和已准备的项目会话仍保留完整验证，包括生命周期参与者运行前的版本校验。已确定不传播的声明仍保留原始版本表达式、来源、原因及可观察字段，未知 optional 不再写成 false。
- 继承键先用同一个插值器观察；仅在两条不同语法的键可能碰撞时，读取真实身份并请求既有重放。只读 propertyCandidates 对属性条件的可能字符串做保守上界分析，复用 profileGateState；不激活条件、不调用生命周期 evaluator，不跨任务或场景缓存。相关性忽略只会扩大可能集合；缺失属性、循环或达到原有插值工作量/字节/深度边界时返回未知，继续保守解析，不能据此排除候选。
- 管理表保留未决身份及定义模型/会话，实际模型注入、根覆盖和重定位目标统一通过 lookupManagement/lookupGraphManagement 消费。不同 BOM 中相同表达式可能有不同含义，使用场景内独立存储键，不能按未展开表达式合并；真正的优先级仍由正常重放后的有效身份决定。BOM 导入、动态 import scope、无法排除碰撞的键以及默认 profile 抑制继续保守处理，test-jar 与 jar/tests 等解析器别名保持原语义。
- managementEntry 的不可变声明链继续共享；筛选动态键前只借用语义字段，不为未命中的条目重复复制导入证据。没有待决管理需求时不额外查表。新增文件属于既有 Maven 身份、传播和管理消费能力，没有新包、公共接口或外部字段；maven包42个非测试源文件超过预警线但职责仍为Maven解析，各受影响源文件均低于500行。schema仍为1.4，解析策略升至scago-maven/v11并参与配置指纹。默认128次尝试/16完成场景及累计资源上限保持不变。

### 修复过程中发现的边界

初版资格预判曾合并整个管理项，使回退版本提前变成声明的显式版本，从而不再请求条件版本；原有描述符管理/扩展联合回归准确报出少掉版本2。改为预判只注入scope及其证据，版本、排除与管理决定留给实际消费者，原断言不变并恢复通过。之后检查所有管理表调用发现重定位目标仍直接查旧映射，新建回归复现只得到版本1而未探索版本2；改为复用统一需求/查找入口后两种版本和重定位证据均保留。不同BOM同表达式、条件type/classifier、父继承覆盖和管理scope分别有反向保护测试，避免用跳过所有未知条件的方式修复表面场景数。

### 最终验证与边界

- go test ./maven ./versionaudit/mavenversion ./cmd/scago -count=1 -cover、相同范围go vet、git diff --check及go.mod/go.sum未变化检查通过，覆盖率分别93.2%、88.9%、86.8%。新增测试先复现8类无效探索失败，再覆盖直接optional/test仍解析、条件传播资格、动态管理身份/版本/别名、BOM定义上下文、继承碰撞、重定位和只读证明边界。没有运行全仓或race。
- 九项目18组明确/全未知目标回归全部通过且全部complete；SDK完整结果读回、图归属及CycloneDX匹配候选往返通过。使用原585份冻结响应，无新增或缺失请求，源提交/清洁状态前后不变。原18组与本次18组经inventory.ForMatching逐项验证，完整PURL（含qualifier）、版本和生态一致。
- OpenFeign全未知在默认上限内穷尽8个场景、40图/2048节点/4276关系，182个匹配候选；此前默认16场景仍有待决，80图/4096节点/8551关系且partial。JDK17、未知OS现为4个场景、20图/1024节点/2140关系，明确Linux/amd64仍为5图/256节点/535关系。剩余OS组合是原有保守激活规则，不因图相同而擅自合并。
- 同390份冻结响应下，再跑21组JDK和两次完全未知，共23份最终CLI结果均complete，完整匹配身份/版本逐项等于原182项；两次全未知完整JSON仅排除created_at后SHA256相同。逐模块核查真实节点（含scope/直接性）与关系，两类JDK图均与优化前定向输入一致；JDK≥9的XMLUnit→JAXB真实条件边仍在，不能用候选相同代替图验证。未穷尽或真实缺口的partial规则未改变，现有低上限测试继续通过。
- OpenFeign在JDK17/Linux/amd64与JDK17/未知OS两组，再用冻结旧引擎独立采集6次。两组scago/OpenSCA均182项，Murphy181项，共同181项PURL逐项一致；唯一额外项仍为Maven Wrapper 3.2.0（Murphy未保留），没有新组件差异。旧引擎均partial，新候选均complete；源与副本未变化，failure_reason为空，无新比较器、构建或本地Maven缓存输入。未进行漏洞数据库匹配或最终漏洞结果等价验收。

最终二进制为外部scago-propagation-v11-final.exe，SHA256为e774dc6f3843fe9b791f85660ab95a008b54ead975534966396db703b104ea0b。236份Go/模块源码摘要、测试与图核查在maven-propagation-v11-final；九项目原始输出在maven-propagation-v11-public-final；23份目标结果在maven-propagation-v11-matrix-final；旧引擎独立采集在maven-propagation-v11-frozen-final。probe/accepted及此前阶段产物保留，不覆写历史。完成范围仅限本次scago优化，未合并主工作区、发布或接入TanSpec；合并与工作区清理由用户确认后进行。

用户确认合并后，5702ed7与c3745ec已从525cf3d快进合入本地主工作区main。合并前首次原始对象校验发现go.sum在Git中为LF、验收工作区为CRLF，保护检查在修改主分支之前中止；随后按规范化换行复核确认仅此物理差异，合并后将该文件的物理换行对齐验收产物，依赖和Git内容均未变化。主工作区236份Go/模块文件原始SHA256与最终验收清单全部一致，暂存区无源码差异；据此沿用已通过的针对性测试与真实项目验收，没有重复全量或race。已删除本次临时工作区scago-maven-demand及feat/maven-demand-conditions分支，保留冻结引擎与全部历史产物。合并、换行核查和清理原始记录位于maven-propagation-v11-final/merge-review；未推送远端、发布或接入TanSpec。

## 2026-12-29：Maven 完整能力建设，配置阶段（实施中）

工作区为 scago-maven-completion，分支 feat/maven-analysis-completion，基线 7b8e629。总目标仍包括静态补强、settings/私有及本地仓库、显式 Maven 命令模式、真实项目及独立旧引擎验收；本节只记录已完成的配置阶段，不代表整个目标关闭。尚未合并、发布、接入 TanSpec 或替换旧引擎。

### 包边界和契约

- mavenrepo 负责受限 settings XML、层级合并、显式属性插值、镜像/认证/代理路由及只读本地 FS，不执行 profile 激活或发现主机。maven 的外部 profile 复用既有条件激活、默认抑制、按需属性和证据链；有效模型仍按场景隔离。新 mavenconfig.Prepare 负责配置来源、可选主机发现及资源装配；Session.Close 释放自己打开的本地根与 HTTP 空闲连接，不接管调用方的客户端和回调。依赖方向为 CLI/SDK → mavenconfig → maven/mavenrepo → inventory；maven 不反向依赖装配包。后续 mavenexec 负责显式命令模式，尚未实现。
- 已按用户确认升级 schema 1.5，拒绝 1.0–1.4 读取和重新发布，历史原始产物不转换、不删除。新增配置来源的层级/路径/原始 SHA256/是否发现、有效本地来源和解析模式；命令上下文先定义校验边界，不能据此声称已有命令解析。命令模式也必须执行属性保密及目标事实校验，不因跳过静态探索限制而绕过共同校验。静态策略为 scago-maven/v12。
- 配置依次 global → 显式 project → user → SDK 显式设置；项目 settings 不提供主机路径、代理和服务器凭据。SDK 显式本地 FS 优先于 settings 与发现来源，不能同时再指定另一显式目录。自动发现默认关闭；开启后才读取安装/用户 settings、默认本地仓库以及 settings 插值所需的主机变量，不据此把目标 JDK/OS 变成扫描主机事实。
- CLI 新增 maven-settings、maven-global-settings、maven-project-settings、maven-local-repository、maven-discover-host 和 maven-offline，只做参数转换，复用 SDK 装配。默认客户端关闭主机环境代理，使用显式 settings 代理；已有自定义 Fetch 保持调用方所有权。固定 Central ID 为 central，使 mirrorOf=central 正常匹配，外部 settings 激活仓库先于默认 Central，显式仓库仍最高优先。

### 根因与纠正

原来 POM/profile 仓库声明在继承与用户属性之前解析，变量地址可能被提前丢弃。现在先保留声明，parent 查找前解析已有属性，继承后统一完成并诊断真实未决项；未授权的项目仓库不触发无意义条件探索。settings 内部插值只使用显式系统/用户输入，不能引用自身 profile 属性；profile 属性仍可影响消费 POM 的依赖版本。

初稿曾放宽 Settings.Validate 接受未绑定服务器，既有凭据测试准确拦截，已撤销。现在区分未激活 settings 语法和运行时路由，实际选中仓库后绑定服务器，运行时仍拒绝无授权端点的凭据。设置文件凭据还约束 scheme/host/port，项目 settings/POM 的同名仓库不能扩大管理员凭据来源；支持 aliases/repositoryOrigins，非空且长度为零的来源集合明确拒绝发送，不能因合并空集合退化为无限制。新测试发现既有同源函数未归一化默认 80/443 端口，已复用统一的标准原点判断修正，跨主机和非默认端口仍拒绝。未知认证/传输节不冒充 HTTP Basic，停止发送部分凭据并保留 partial。

本地回调与显式本地仓库使用独立原始资源键：回调缺失、无效或身份不符时继续显式本地来源。基础 SNAPSHOT POM 缺失时读取本地 repository-ID metadata，复用既有无 classifier POM 的选择/身份验证；仅在选定 POM 接受后冻结元数据选择。流式本地读取复用累计字节读取器，回调返回值继续如实计入；本地与调用方版本名称目录统一计入读取和保留逻辑字节，成功复用不重复计量，不把目录名称直接当成完整依赖图。

### 阶段验证与剩余工作

配置阶段的 mavenrepo、mavenconfig、maven、inventory、cmd/scago 针对性测试通过；新增覆盖未知 OS 条件版本、默认抑制、来源读回、继承/用户仓库变量、私有镜像认证、凭据不输出、代理绕过、默认关闭发现、配置层级、项目凭据隔离及离线本地范围。后续又补充回调失败回退、本地时间戳 SNAPSHOT 及错误元数据保留已知声明。未运行全仓或 race，未承诺最终覆盖率。

中间配置候选在原 585 份冻结响应下，九项目 18 组全部 complete，缺失请求为零；图/候选及标准导出往返测试通过，OpenFeign 全未知仍为 182 候选、40 图。阶段产物位于外部 maven-completion-v12-config-public。该采集早于后续所有权/本地来源细化，最终候选仍须重新验收，不以此替代总目标验收。Maven 命令模式、新增真实公共项目、冻结旧引擎本轮独立采集及最终 SDK 消费方联验均未完成。

## 2026-12-30：配置边界复核与原生命令树映射（实施中）

仍在 feat/maven-analysis-completion 的独立工作区，基线未变。总目标及 schema 1.5 不缩减；本节不是命令模式交付或整体验收完成记录。

### 配置链路的根因与验证

- 复核发现项目 settings 的 profile 仓库已经隔离凭据来源，但镜像仍被 credentialOrigins 当作管理员声明。新建、覆盖及变量 ID 镜像三例先复现失败，再统一记录每条获胜路由的配置层级。路由选择与凭据授权分开：项目镜像继续可用，不能扩大管理员凭据的来源原点。显式 SDK 路由和管理员镜像仍按原契约授权。
- 初版路由归属使用私有内存映射；进一步在全新对象上 JSON 读回发现归属丢失。改为 SettingsDocument.RoutingSources，Clone、层级合并、插值、配置指纹和 SDK 快照共同保留。没有归属的混合项目来源保守处理，不能自动视为管理员来源。测试最初曾重用原对象做 Unmarshal，未发现私有字段丢失；已改成全新实例，避免同类假阳性。配置对象含运行时凭据，不能作为公开审计结果输出；公开结果仍只记录来源摘要。
- 新增真实 HTTP 联测：项目镜像成功返回组件 POM，但接收不到管理员密码。代理装配复制调用方 HTTP transport，保留其他设置、不接管原对象；不透明 RoundTripper 无法与显式代理组合时返回明确配置错误，不发生类型断言 panic，也不静默忽略代理。
- SDK 显式本地 FS 高于 settings 中的目录，且不受 Session.Close 关闭；两个显式本地来源同时提供仍拒绝。增加本地累计读取/保留逻辑字节的精确边界和截断回归，已知依赖与传递候选不因局部失败丢失。CLI 将配置装配纳入任务 context，取消不再等到依赖解析阶段才生效。

### 命令模式边界与已实现部分

新增 mavenexec 的职责为显式命令生命周期及原生输出映射，依赖方向为入口/装配 → mavenexec → maven/inventory，不让静态解析器依赖命令实现。当前只实现内部树读取和映射，还没有公开的命令执行入口、CLI 开关或真实 Maven 命令验收。后续 Resolve 入口与进程实现需继续完成。

树读取以固定 dependency plugin 3.9.0 的 JSON 协议为依据，处理 reactor 追加的独立对象，按 token 限制字节、深度与记录数。重复组件的不同路径、原生图、直接性、有效 scope、classifier 和 optional 独立保留。原生树没有 POM 路径和目标假设时，仅记录 producer-local 引用，不按 artifactId 猜模块路径；它报告的选定版本不冒充原始版本表达式，原始 scope/排除等未报告字段保持未知。后续模块来源与实际执行上下文仍需补齐，不能由此声称完整命令解析。

格式错误、输入读取失败、空输出、达到限制和重复键都形成明确覆盖诊断；后续模块失败不清除之前已确认树，重复版本字段不能任意挑一个版本。整体取消继续返回 context 错误。新增 maven.Artifact.PURL 复用静态图原有身份实现，静态图和原生映射都调用同一规则，未复制 type/classifier 的 PURL 转换。

协议参考为 Apache 的 [tree 参数](https://maven.apache.org/plugins-archives/maven-dependency-plugin-3.9.0/tree-mojo.html)及对应 [JSON visitor](https://github.com/apache/maven-dependency-plugin/blob/maven-dependency-plugin-3.9.0/src/main/java/org/apache/maven/plugins/dependency/tree/JsonDependencyNodeVisitor.java)。插件原生树与实际源码声明证据不是等价输入，完整状态仍需实际执行、模块选择及输出完整性共同证明。

### 兼容性待确认与阶段检查

Murphy 已使用的 processkit v0.2.4 具有子进程树生命周期管理，但其最低 Go 为 1.25.5；查询最早 v0.0.1 和 v0.1.9 也要求 1.25.5。scago 当前声明 Go 1.24，TanSpec 为 1.26.4、Murphy 为 1.25.5。按兼容性确认要求已向用户提供升级、拆独立模块、自行兼容实现或先调整上游四项选择，推荐升级后复用既有进程库；确认前没有改变 go.mod/go.sum，也没有退回仅终止父进程的临时实现。

相关七包 go test -mod=readonly ./mavenrepo ./mavenconfig ./mavenexec ./maven ./inventory ./sbom ./cmd/scago -count=1 -cover 通过，覆盖率依次 84.5%、79.7%、90.3%、93.6%、89.2%、90.0%、86.1%；同范围 go vet 通过。随后 CLI context 调整及取消回归再次通过，CLI 覆盖率为 85.1%。这些是针对性测试，不是全仓/race 或最终真实项目验收。SDK 消费方联验及最终候选验证继续进行，旧引擎源码保持各自工作区，不切换其 Maven 实现。

本阶段后续检查已完成：

- scripts/test_sdk_consumers.py 使用现有 opensca-sdk-contract、murphysec-sdk-contract 工作区联验，scago 的 inventory/sbom/npmsource/mavenrepo/mavenconfig/mavenexec/maven/CLI，OpenSCA 的 inventory/opensca/format/settings，以及 Murphy 的 inspector/sca/scan/pnpm 针对性测试及 go vet 均通过。生产依赖检查确认共享库不导入两个引擎。旧工作区的既有未提交修改保留，未由本任务改写。OpenSCA 与 Murphy 部分非核心包覆盖率分别低至 34.2% 和 25.3%，仅报告通过当前断言，不声称全包高覆盖或整体替代完成。
- AST 结构检查发现并整理配置发现、凭据绑定、XML 标量检查及已有 profile 属性注入的四层嵌套。profile 属性注入复用既有条件 gate，不增加第二套激活逻辑。31 份受影响生产源文件均低于 500 行、参数不超五项、控制嵌套不超三层，gofmt 检查通过。maven 为 45 个生产文件、inventory 为 30 个，超过数量预警线；前者仍内聚于 Maven 模型/图解析，后者为公共结果契约，配置/路由/命令生命周期已分别归属独立包，不为数量机械拆包。依赖检查保持 mavenconfig → maven/mavenrepo、mavenexec → maven/inventory/versionaudit，均无反向引用。
- 结构整理后再次运行 mavenrepo/mavenconfig/maven/CLI 的针对性测试与 go vet，通过；覆盖率依次为 84.6%、79.4%、93.6%、85.1%。没有为覆盖率数字新增镜像实现细节的测试。
- 再次使用原 585 份冻结响应执行九项目 18 组环境回归，全部 complete、缺失请求零；源码提交与清洁状态前后、候选/图归属、SDK JSON 读回及 CycloneDX 候选往返检查通过。OpenFeign 全未知仍为 182 候选、40 图、2048 节点、4276 关系。新阶段原始产物为外部 maven-completion-v12-config2-public，未覆盖早期产物。此记录验证当前静态/配置阶段，命令执行、新增真实项目及本轮冻结旧引擎差异验收仍未完成；Go 版本选择待用户确认。

### 新增真实项目与冻结旧引擎的独立验收

本阶段后续完成 Commons Text 1.12.0（2c2d0818b0540c59f055f5174db51d0574af46da）和 Maven Resolver 1.9.22（5550317b3b035bed4101caf7615ed1f9926263a9）两个公共源码项目。仍未执行项目构建。源码和所有扫描副本逐次核对原始字节及清洁状态；旧引擎使用 initial-20261228 的冻结二进制，未替换其 Maven 实现，也不以本轮 SDK 消费方工作区重建基线。

新增 TestPublicCompletionProjects 与原九项目共用执行、任务环境隔离、图归属、JSON 保存读回和 CycloneDX 候选保留断言；新增源码通过单独环境变量提供，不提高原九项目的运行前提。Commons Text 增加 JDK 条件版本与生产范围断言；Resolver 增加源码 reactor、scope、管理覆盖及真实实例依赖边断言。未知目标没有被替换为扫描主机环境。

初始采集允许读取显式公共 Central，并冻结首个成功/终态仓库响应。Resolver 首轮 recorder 出现 WinError 10053，属于客户端请求结束后服务器写回失败，不能据此推断解析差异或候选遗漏。为排除网络时序影响，随后将两个项目的已冻结资源合并为 176 份逐项 SHA256 校验的响应，再对三引擎进行无新增上游请求的隔离重放；缺失资源为零、所有引擎结果有效、原始源码和扫描副本均未变化。不依据首轮与热缓存耗时比较引擎性能，也没有新增结果比较器。

冻结重放的人工核对结果：

| 项目 | OpenSCA | Murphy | scago | 原因与边界 |
|---|---|---|---|---|
| Commons Text，JDK17/Linux/amd64 | 29 项，partial | 29 项，partial | 29 项，complete | 完整 PURL/版本逐项核对一致；旧引擎对文件激活保留覆盖缺口。当前 scago 保留图无关条件的解释诊断，不展开无实际依赖影响的分支。 |
| Maven Resolver，同上 | 67 项，partial | 66 项，partial | 66 项，complete | Murphy 与 scago 的 66 项完整 PURL/版本一致。OpenSCA 额外扫描 src/main/remote-repository 中的 a-1.0.pom、b-1.0.pom，形成版本未决的演示组件 org.apache.maven.resolver.demo.mresolver345:c；这是入口发现范围差异，不能当作 scago 对同一入口的遗漏。 |

Resolver 旧引擎的其余覆盖缺口涉及 netty-parent 的 graal 和 httpcomponents-parent 的 animal-sniffer 文件激活。已查阅冻结 POM 原文：前者只改测试/检查属性，后者提供 API 检查插件及其专用属性；它们在本样本的组件、版本、模块和仓库选择中没有实际影响。scago 仍保留未知激活及扩展说明，没有把所有未知 profile 一律视为已解决。源码目录的独立集成测试 pom.xml 仍按现有发现规则纳入，不通过排除整个测试目录制造数量一致。

新增公共验收四组均 complete：Commons Text 明确环境为 29 候选、1 图、30 节点、46 关系，全未知为 34 候选、2 图、59 节点、90 关系；Resolver 两种环境均为 66 候选、19 图、307 节点、468 关系。Commons Text 的两个分支分别保留 graalvm.version=22.0.0.2/22.3.5，原始版本表达式及条件跟随各自节点，生产范围只保留 commons-lang3@3.14.0。Resolver 的 19 个 POM 实际为主 reactor 18 个模块加一个独立集成测试入口；新增断言最初错误假定单入口，已依据源码及 Analysis 原始记录修正为两个入口，保留失败产物，未修改生产发现规则来迎合断言。

原始产物均位于外部 scago-acceptance-20261228/maven-completion-new-projects：首轮 *-capture、扩展条件的 *-targets、三引擎 *-frozen-replay，以及最后四组 completion-frozen-targets2 均保留。候选二进制 SHA256 为 7bc0f049057bf443ce46269ba010e96948c3d263c15ebd18eb0c3a38d742b397。旧引擎的原始 schema 1.0 不由新 schema 1.5 读取或重新标记。测试辅助函数调整后，原 585 份冻结响应的九项目 18 组也再次全部 complete，缺失请求为零，产物为 maven-completion-v12-config3-public。

本轮闭合新增静态公共项目、冻结旧引擎独立采集及人工差异解释；不代表全部 Maven 语义或总目标完成。命令执行、实际执行环境与模块来源，以及完整命令模式 CLI/SDK 验收仍待实施；最低 Go 版本/进程管理复用方案仍待用户确认。没有合并、推送、发布或进行 TanSpec 接入。

新增断言完成后，go test -mod=readonly ./cmd/scago -count=1 -cover 通过，覆盖率 85.1%；同包 go vet 及 git diff --check 通过。未运行全仓或 race。主工作区已由其他工作推进至 857a531，本任务的基线和分支未改变，没有覆盖主工作区内容；后续合并仍需用户确认并重新核查集成基线。

### 原生 dependency-plugin JSON 协议的实际产物验证

在最低 Go 版本方案等待确认期间，继续完成不依赖进程库选择的协议验证。显式使用既有 Maven 3.9.9、JDK 21 和固定 dependency-plugin 3.9.0，只执行审阅过的三项目合成 reactor；未在真实项目运行插件、构建或扩展。每次使用新目录、独立 HOME、显式 global/user settings 和验收专用仓库副本，清除主机 Maven/JVM 注入变量。这里的验收进程使用已有 Python 生命周期工具，不构成 mavenexec 的公开命令执行实现。

失败与纠正按顺序保留，未覆盖旧产物：

1. maven-completion-native-tree-3.9：冷取插件依赖以及不同仓库 ID 的缓存验证，在 300 秒后由验收工具终止。未生成树，合成源码字节未变化；不能当作空树成功或 scago 解析错误。
2. maven-completion-native-tree-3.9-retry1：复用冻结响应和显式旧验收缓存的 oracle 仓库 ID，Maven 明确报告 HEAD 返回 501。根因是 RepositoryCapture 只实现 GET，原生 Maven 检查已有工件时会发送 HEAD；调整 ID 本身不能解决这个协议缺口。
3. 新增测试先复现：HEAD/GET 两种顺序与 200/404/410 六种组合均因 501 失败；Windows ConnectionAbortedError 也复现未捕获。统一响应入口后，两种方法共用首个已接受的状态、正文长度和冻结字节，HEAD 不发正文；已接受记录不因客户端断开撤销，上游失败仍不冻结。没有在特定项目或 URL 上加例外。
4. maven-completion-native-tree-3.9-retry2：修复后原生 Maven 退出 0，生成三份连续 JSON 对象，合成源码未变化；成功阶段保存 282 份响应。插件 3.9.0 JAR 的 SHA256 为 39b0453989a6252baa5a5fdee8349b4df4100f671967ca8aec7cd6b8c273bba3。
5. maven-completion-native-tree-3.9-offline：复制已接受的专用缓存到新目录，显式 -o 离线复验退出 0，树仍为 2206 字节，SHA256 同为 78ea7f8be11c1dadc8b4a7b0a5b2965606c43887b72c2518dc8dbb4ee394f101。这个字节核查证明本合成输出复现，不据此声明完整命令上下文或任意项目可复现。

TestNativePluginTreeOracle 通过显式环境变量读取上述保留输出，复用真实 mavenexec 树映射、Result JSON 保存读回及 ForScope，不在日常测试隐式启动 Maven。验证三个独立图、三个项目、六项依赖组件、十个节点和七条实例边；左右模块分别保留 library@2/library@9，同一个 shared@3 在两个模块中保留独立实例，tests classifier、compile/runtime/test/provided scope 和 optional 不丢失。直接依赖与生产范围各为四项且具体 PURL 均有断言。

实际输出还澄清 optional 的含义：原生图在 optional 测试依赖的后代 test-leaf 上也报告 true，虽然该后代 POM 没有显式 optional。初版 oracle 断言误期望 false，已依据原生 JSON 修正；映射实现原本即保留报告值，没有改写生产行为迎合预期。同步修正合成树里的路径标志，并新增同一 shared 身份在 runtime/test 路径各自保留 false/true 的断言。原始声明 scope、版本表达式、排除和源码位置不由原生树填造；注释明确 optional 是报告的路径属性。

当前 mavenexec 仍只有内部树映射，尚无公开 Resolve、CLI 命令开关或实际执行上下文闭环；Go 版本方案待用户明确选择，go.mod/go.sum 未改变。主分支的 f6ba1de 已修复原生证据绑定顺序及来源归属，后续集成需纳入该既有修复，不在本分支复制第二套逻辑。未合并或发布。

本阶段最终针对性检查：带真实原生树的 go test -mod=readonly ./mavenexec -count=1 -cover -v 通过，覆盖率 90.3%，同包 go vet 通过；Python recorder 七项、扫描脚本八项测试通过。扫描契约矩阵补入 1.5，并固定断言旧引擎 1.0/scago 1.5，避免只枚举拒绝版本而漏测候选接受分支。git diff --check 通过。没有新增全仓或 race 测试，也没有重跑未受本次验收工具修复影响的静态生产解析器。


### 仓库布局与镜像选择规则复核

发现真实缺口：Repository 未保存 layout，Mirror 未保存 layout/mirrorOfLayouts，导致精确 ID 镜像即使布局不匹配也抢先被选中，并可能使用默认路径读取非默认布局。先通过 ReadSettings → Routes 的用例复现错误选择 legacy-only，再核查 Maven Resolver 1.9.22 源码，并直接运行本机 Maven 3.9.9 所含设置读取器/镜像选择器验证规则；未执行项目插件。原生设置中缺省镜像 layout=default、mirrorOfLayouts=default,legacy；显式空模式匹配全部，布局列表中的显式匹配/排除按原有顺序停止，内部空格不自动移除。

统一在 mavenrepo 保存布局并复用同一模式解释函数处理 ID/布局筛选，精确 ID 仍优先，但必须先满足布局条件。XML 字段只在读取边界裁剪标量前后空格，不能裁剪列表内部 token 改变含义。镜像可改变最终布局，静态能力检查因此在路由选择之后进行；去重键、资源缓存键和配置指纹包含布局。SettingsDocument 的插值、层级合并、SDK JSON 快照、完整结果上下文和原生 settings XML 均保留这些字段，没有引入第二套路由实现。策略改为 scago-maven/v13，仍属于已确认的 schema 1.5 开发契约。

静态元数据只支持 default 布局。所需的不支持布局在 POM/版本目录读取边界被拒绝，不调用自定义 Fetch 或发出错误的 HTTP 路径；已知声明候选不丢失。固定描述文件在后续有效仓库成功时恢复，不把中间失败冒充最终失败。范围选择合并多个仓库的目录，缺少一个布局可能隐藏更高匹配版本，因此保留已选候选并报告 mvn_repository_layout_unsupported/partial。未激活的仓库 profile 不因布局字段造成无关 partial。没有将非默认布局伪装成 blocked 镜像，也未声称实现 legacy 路径读取。

新增测试覆盖原生模式矩阵、默认/显式空 XML、ID/布局筛选次序、不同布局不合并路由、SDK JSON 和原生 XML 往返、属性插值、静态下载回调边界、描述文件回退、范围候选/覆盖缺口、激活 profile、结果读回与投影。实际 CLI 与 SDK 使用同一 settings，先列布局不匹配的精确镜像，仍选中正确认证镜像，并一致保存规则。配置指纹测试同时比较各配置变体，避免只与空基线比较而漏测布局变化。

本轮 go test -mod=readonly ./mavenrepo ./mavenconfig ./maven ./inventory ./mavenexec ./sbom ./cmd/scago -count=1 -cover 通过，覆盖率依次 86.3%、79.4%、93.8%、89.2%、90.3%、90.0%、85.1%；同范围 go vet 通过。随后补充的 CLI/SDK 与配置指纹测试也通过。AST 结构检查无大小、参数或控制嵌套告警。未运行全仓/race。主分支来源证据修复将同步到本开发分支后，再复验受影响链路和冻结公共项目；不据此提前关闭整个目标。

阶段改动已提交为 99afe34，随后将主分支 857a531 同步到本开发分支。集成沿用 f6ba1de 的原生证据绑定顺序、入边声明发现证据和节点证据修复，保留本分支的统一 Artifact.PURL 与 schema 1.5；未复制第二套实现，未改变主工作区。集成后上述七包针对性测试再通过，覆盖率分别为 inventory 89.2%、maven 93.8%、mavenrepo 86.3%、mavenconfig 79.4%、mavenexec 90.3%、sbom 90.0%、CLI 85.1%。没有将主分支既有 SDK 发布批准解释为本轮功能的合并或发布批准。

集成提交为 1baf931，随后完成本轮受影响链路验收：

- 原九项目 18 组使用原 585 份逐项 SHA256 核验的冻结响应，全部 complete，缺失请求为零；结果读回、图归属、范围投影及 CycloneDX 候选保留断言通过。OpenFeign 全未知为 182 候选、40 图、2048 节点、4276 关系。原始记录保存在外部 maven-completion-v13-layout-public，没有覆盖 v12 或更早产物。
- Commons Text/Resolver 新增四组使用原 176 份冻结响应，全部 complete，缺失请求为零；Text 明确/未知为 29/34 候选和 1/2 图，Resolver 两组均 66 候选、19 图。原始记录保存在 maven-completion-new-projects/completion-v13-layout。既有旧引擎独立产物和人工差异解释保留，不因本轮证据集成重建旧基线。
- 对 SHA256=78ea7f8be11c1dadc8b4a7b0a5b2965606c43887b72c2518dc8dbb4ee394f101 的真实原生树再运行 TestNativePluginTreeOracle，通过直接依赖、生产范围与保存读回断言；未重新启动 Maven 或项目插件。
- SDK 消费方联验重新通过 scago 八包、OpenSCA 四包、Murphy 四包针对性测试及 go vet，确认共享库没有反向导入两个引擎。对两个消费方工作区的 HEAD、未提交路径状态及每份既有修改原始 SHA256 作前后核对，完全一致；完整执行记录在 maven-completion-v13-sdk/execution.json。旧包覆盖率不足的范围仍如实保留，不声称等价替换所有旧引擎能力。
- 集成后七包 go vet 通过；相对 7b8e629 的 35 份受影响生产 Go 文件通过 AST 大小/参数/控制嵌套检查，git diff --check 通过。go.mod/go.sum 与基线完全相同。未执行全仓或 race 测试。

总目标继续保持实施中：公开命令执行入口、CLI 命令开关、实际执行上下文及模块来源闭环仍未完成。下一步仍等待已提出的最低 Go 版本/进程生命周期方案选择，推荐将最低版本升级至 1.25.5 后复用 processkit；确认前不修改模块版本或引入另一套执行器。没有合回主工作区、推送、发布、接入 TanSpec 或删除本工作区。


### Go 1.25.5 与公开 Maven 命令模式实施完成

用户明确选择升级最低 Go 至 1.25.5，复用 processkit v0.2.4。此前“等待版本选择/尚无公开命令入口”均为历史阶段状态；当前 go.mod/go.sum 已升级，新增公开 mavenexec.Resolve 与 CLI -maven-command。所有 SDK 使用方需要 Go 1.25.5 或更新版本。完整结果继续使用已批准的 schema 1.5，旧版拒绝读取、历史原始产物保留。

包边界与入口：

- mavenconfig.Prepare 继续是 SDK/CLI 的配置装配入口；显式配置优先，主机配置发现默认关闭。maven 静态解析不依赖命令包。
- maven.DiscoverWorkspace 从原 resolveWorkspace 提取单一结构发现与归属实现。命令模式复用它寻找独立入口，已归属未激活 profile 的模块不重新成为独立入口；实际 profile/继承/reactor 选择由 Maven 完成，不复制另一套激活逻辑。
- maven.ObserveTools 复用原 Wrapper 读取和组件用途逻辑，为原生结果添加原始源码中的工具证据，保留候选及显式排除能力，不混入静态依赖图。图限制按已存在结果计数，不重新分配整份上限。
- mavenexec 负责私有工作副本、固定命令协议、原生观察和结果映射；依赖 maven/inventory/mavenrepo 与 processkit。进程取消、超时及子进程清理由 processkit.ProcessRunner 执行，未维护第二套终止实现。公开 Options.Runner 支持调用方注入，资源所有权不转移。
- 原生上下文记录实际 Maven/JVM/OS、命令限制和配置摘要；拒绝静态目标环境及静态探索/模型上限。显式 properties/profiles 仍可传入。静态与原生结果独立，不自动回退、合并或伪造声明字段。

命令协议及资源边界：

显式 MavenHome/JavaExecutable 直接启动 Java Classworlds，避免 Windows .cmd 与 shell 转义差异。固定 help-plugin 3.5.1:effective-pom 与 dependency-plugin 3.9.0:tree，不执行生命周期构建目标，但项目扩展和插件仍会运行。环境在启动前按 processkit 平台规则归一化并快照，显式覆盖优先，清除 Maven/JVM 启动注入变量；完整被接受环境只参与摘要，不输出密钥。调用方应在运行期间保持进程环境稳定，不将私有目录视为代码沙箱。

源码和显式本地仓库复制到任务私有目录，保留普通源码及 VCS 文件和可执行标志；settings/输出目录由任务拥有，结束前清理。源码只读，调用方仓库不写入。.mvn/maven.config、.mvn/jvm.config 不隐式作为启动参数执行，存在时记录 partial；不支持的 settings 段同样明确记录。符号链接、非普通文件或读取失败不能被当作已完整复制。源摘要基于已接受文件路径及原始字节，不声称完整文件系统元数据可复现。

原生树采用每个真实 project.file 的新随机后缀绑定模块，effective POM 验证实际选中 reactor。缺失/重复/额外树、过滤、skip、模型无效、元数据缺失警告、日志截断、执行失败均不能标为 complete。独立入口失败不抹除成功入口，失败入口本身保留 failed。调用方取消返回 context 错误；命令自身超时保留已确认输出。文件读取失败与字节/图限制使用不同诊断，不把 I/O 故障解释为预算耗尽。

默认命令总执行超时十分钟，每入口树正文累计 64 MiB，深度最多 256，effective POM 最多 64 MiB；组件/节点/关系上限跨模块和入口累计，入口图优先。达到限制保留已确认前缀并报告 partial。MaxInt64 字节配置被拒绝，避免额外探测字节计算溢出。这些命令限制属于 MavenCommandContext，不冒充静态累计读取量或真实进程内存。

配置及凭据：

NativeXML 复用现有 settings 合并/归属/凭据授权，不将所有 profile 仓库无条件激活。外部 profile 的原始激活、属性、工件/插件仓库、策略、代理及 offline 保留。Maven 原生 server 只按 ID 发送凭据，不能直接传入带 Origins 约束的公共 ID；此类凭据投影到每任务不可预测的私有端点 ID，仅重写已授权 settings 仓库/镜像，并保持 mirrorOf 精确/排除/组合规则。项目 POM 复用管理员公共 ID 不能获取该凭据。显式运行时 ID-scoped server 继续执行调用方授权的 Maven 语义。托管仓库 profile 同样使用随机私有 ID，避免碰撞项目 profile。含密钥 XML 仅保存在任务私有文件中。

命令模式需要显式 AllowProjectRepositories；正常 Maven 会考虑 Super POM 仓库，-repo 在命令模式不是封锁所有其他仓库。需要统一路由时由任务显式提供 mirror。Go HTTP Fetch/Versions/Local 元数据回调不接管原生 Java 传输，本地输入通过仓库副本提供。

实际失败与纠正：

1. SDK 首次原生命令给 includes/excludes/scope 传空 -D 值，实际插件将依赖过滤为空，只留下项目根。删除这些空过滤参数，由 effective POM 检查是否存在项目级过滤；没有改成“零依赖也算成功”。原始失败产物保留。
2. 采集器曾用 os.CopyFS 保存私有 Maven 缓存；Java 在 Windows 创建的 aux 路径令 Go 文件系统读取失败，采集提前终止并掩盖原生命令结果。改为逐路径复制、保留采集诊断且不中止其余路径；原生命令状态与证据采集错误分开。第一次冻结重试缺少 xmlpull JAR 的根因是此前采集未完成，补充公共响应后才重放成功。没有以提高上限或忽略实际缺失解决。
3. 本地缓存路径不可读只表示缓存输入不完整，原生远端恢复成功时记录信息诊断；所需描述文件缺失警告仍造成 partial。没有宣称支持所有 Windows 保留名称缓存的纯离线读取。
4. effective plugin 的嵌套过滤 XML 原先用 string 解码会忽略嵌套结构；改用现有 maven.Field 的严格标量规则，新增回归。原生元数据警告及截断日志也独立检查，退出零不等于完整。
5. 原生 Wrapper 增补复用时，不能让静态 sourceOptions 为未知快照制造空摘要或改变原生 Origin；显式保留已有来源，错误归属拒绝处理，并用已有图资源计数约束新增工具。

验收（外部原始产物根目录 scago-acceptance-20261228，均未覆盖历史记录）：

- 七包定向 go test -mod=readonly ./mavenexec ./mavenconfig ./mavenrepo ./maven ./inventory ./sbom ./cmd/scago -count=1 -cover 全部通过，覆盖率依次 85.2%、79.4%、87.4%、93.8%、89.2%、90.0%、85.9%。包含私有副本清理、真实 processkit 辅助进程取消/超时、资源累计与截断前缀、条件模块归属、工具候选、环境摘要、凭据路由及 JSON 读回/范围投影断言。
- 使用 GOTOOLCHAIN=go1.25.5 确认实际 go version，并通过 mavenexec/mavenconfig/CLI 测试及七包 go vet；不是仅靠较新工具链接受 go.mod。
- 原九项目 18 组使用 585 份 SHA256 核验冻结响应，全部 complete，缺失请求零；OpenFeign 全未知仍为 182 候选、40 图、2048 节点、4276 关系。产物 maven-completion-command-static-public。
- Commons Text/Resolver 新增四组使用 176 份冻结响应，全部 complete、缺失请求零；既有冻结旧引擎独立产物与人工解释继续有效。产物 maven-completion-new-projects/completion-command-static。
- SDK 消费方 scago 八包、OpenSCA 四包、Murphy 四包定向测试及 vet 通过，两个消费工作区 HEAD/路径状态/已有修改原始 SHA256 前后相同。记录 maven-completion-command-sdk-consumers/execution.json。没有在旧引擎内替换实现或新建比较器。
- 实际 Maven 3.9.9/JDK21.0.3 合成三模块通过 SDK 与 CLI，保留 3 图、6 依赖组件、10 节点、7 关系；同配置两次 SDK 完整 JSON 字节相同，源码和输入仓库前后未变。最终记录 maven-completion-command-sdk/frozen-final2-execution.json，保留早期失败。分类器、scope、optional、不同模块版本及共享组件不同实例均有断言。
- 实际 CLI 执行固定 JUnit/Commons Lang 源码，均 complete；JUnit 候选3项（含 Wrapper）、常规依赖2项，Lang 候选20项。人工逐项核对完整 PURL/版本，与既有静态结果一致。原生结果保留实际 Windows/JDK21 上下文，静态对照环境不同，未声称所有路径、声明及上下文完全相同。
- 以上真实命令再次使用 64 份 SHA256 核验冻结响应回放，两项目 complete、缺失请求零，源码字节未变。产物 maven-completion-command-public 与 maven-completion-command-public-frozen。JUnit 固定 05fe2a64f59127c02135be22f416e91260d6ede6，Lang 固定 c8774fa74adbbbcd4e5f915ab6bc3aa10d877419；候选版本断言及保存读回/图归属通过。

验收边界：已实现两种独立解析入口及配置/结果闭环，不保证所有 Maven/JDK/插件版本或主机相关项目脚本等价。原生 JSON 未报告的原始版本表达式、排除及源码位置保持未知。未知扩展、受支持边界以外的输入或未穷尽静态条件仍按实际证据 partial。没有全仓/race、发布、TanSpec 接入、替换旧引擎或合回主工作区；后续合并需用户确认。

最终整理后，七包定向测试/覆盖率与 go vet 再次通过，受影响生产 Go 源码 AST 大小/参数/控制嵌套零告警，git diff --check 通过。最后的原生边界回归亦在实际 Go 1.25.5 通过。一次嵌套 PowerShell 设置 GOTOOLCHAIN 被外层展开，未切换工具链；改用 Python subprocess 的显式 env 后同时确认版本与测试退出码，不将前次命令成功当作最低版本验证。

### 标准 Maven 启动与工具回退修正

用户选择按 MurphySec 的思路实施：显式工具配置优先，未指定时使用标准 Maven 环境；显式无效配置不静默换工具。工作区为 feat/maven-analysis-completion，基线 d1466cc。本节替代前一阶段“直接 Java Classworlds、排除项目启动配置”的当前行为描述，历史实现与验收记录不删除。

根因与方案：

此前 mavenexec 直接运行 Java Classworlds，并在源码复制时排除 .mvn/maven.config、.mvn/jvm.config，绕过了标准 Maven 启动链。因此文件存在就报告覆盖缺口，属于实现兼容性缺口。现改为调用标准 bin/mvn 或 bin/mvn.cmd，两个配置文件原样复制并纳入输入摘要，由 Maven 自行处理，不另写 Maven 配置解析器，也不因文件存在而直接 partial。

新增 internal/mavenlaunch，只负责环境快照、工具定位及平台启动适配；mavenconfig 与 mavenexec 单向依赖此内部包。环境合并统一使用 processkit 的平台规则，过滤 Windows 驱动器伪变量，显式键和值先校验，避免含等号的键被环境解析器重新解释。配置层仅在 DiscoverHost 开启时发现主机 settings；命令侧发现工具不等于开启主机 settings／本地仓库发现。

MavenHome 可选：显式绝对目录有效时优先，显式无效立即返回配置错误；未指定时依次尝试有效 MAVEN_HOME、M2_HOME、PATH 绝对目录，忽略当前目录及相对 PATH。JavaExecutable 可选：显式路径须解析为常规 JDK bin/java（Windows 为 java.exe），可经符号链接取得 JAVA_HOME；不传时保留标准 Maven 的 JAVA_HOME／PATH 选择，不强迫任务传入 JDK 路径。

Windows 不能把 .cmd 直接交给 CreateProcess，也不能将完整 /c 命令交由 Go 的 C 参数转义。适配层使用系统 cmd、关闭 AutoRun 和延迟扩展，通过单次环境展开传递命令，按 Java 的 Windows 参数规则处理引号和反斜杠。无法表达的换行、NUL 或超过标准 cmd 长度限制的参数不会被静默截断。Unix 直接运行标准脚本，不引入第二套进程实现。进程、超时、取消和子进程清理仍全部由 processkit 执行。

任务继续指定私有 settings、global settings、仓库和输出位置，禁用主机 Maven RC。私有 HOME／USERPROFILE 与默认 JVM user.home 在启动时装配；user.home 使用 JVM 自身解析的 JAVA_TOOL_OPTIONS，避免 Unix 脚本对 MAVEN_OPTS 进行单词分割时把引号或含空格路径误传为参数。项目配置依旧具有原生 Maven/JVM 语义；私有副本不作为执行任意插件的安全沙箱。

完整结果仍使用已批准的开发中 schema 1.5，命令策略更新为 scago-maven-command/v2。command.executable 记录实际选中的 Maven 启动器，实际 Maven/JVM/OS 来自版本探测；平台 shell 与 Java 路径不冒充 Maven 启动器。静态结果与命令结果独立，失败不自动切换或混合静态图，已确认候选和覆盖诊断继续保留。

验证与实际纠正：

- 真实 Maven 3.9.9（发行包 SHA512 已核验）／Oracle JDK 21.0.3、Windows 11：SDK 合成项目得到 3 张模块图、2 个依赖组件；maven.config 的 profile、模块及版本属性，jvm.config 的属性激活以及默认 profile 抑制均符合预期。
- SDK 随后使用本次采集的私有仓库离线重放四组：环境 Maven/JDK、PATH Maven/Java、显式 JDK 覆盖无效环境 JAVA_HOME、任务 settings／global settings／仓库覆盖冲突的项目选项，全部 complete。特殊属性经过真实 Maven 插值写入 effective POM 后，与包含空格、引号、百分号、感叹号、反斜杠和 shell 元字符的原始值一致；结果 JSON 保存读回通过。
- 真实 CLI 不传 MavenHome／JavaExecutable，仅通过工具环境启动；两个项目配置文件共同决定项目 PURL pkg:maven/launcher.native/root@2。结果 complete，零依赖沿用既有空候选退出码 3，原始源码字节未变。没有为测试修改 CLI 退出码契约。
- Windows 真实 Java 参数回归通过；普通测试验证标准批处理中的实际子进程被 processkit 超时清理，既有 SDK 超时／取消保留候选与私有目录清理测试继续通过。
- 测试采集器曾用 Windows/Go 命令行分解器解释真实 Java 的双引号参数，造成采集判断失效。该分解器只适用于不含内嵌引号的简单假 Runner 数据；真实采集改为按协议调用顺序和任务拥有的 HOME 定位工作目录，不通过 Go 解析 Java 命令行。最初断言还误以为未在 POM 引用的 -D 用户属性会自动成为 effective POM 的 properties；改为在合成 POM 中显式引用该属性后验证实际插值，没有改动生产参数编码以迎合错误断言。
- 配置发现回归按 SettingsDocument.Offline 验证 settings 的真实契约，没有误要求其提前写入 Repository.Offline。工具环境校验的提取回归补齐了含等号键、空键、NUL 与 Windows 大小写别名冲突。
- 实际 Go 1.25.5 已运行 internal/mavenlaunch、mavenexec 定向测试及五包 go vet；Linux 对应测试二进制完成交叉编译，尚未进行 Unix 实机 Maven 启动验收。

本轮没有运行全仓或 race，没有修改两个旧引擎、接入 TanSpec、合并主分支或发布。TanSpec 与旧引擎继续复用公共结构和各自现有解析能力，Maven 能力完成本轮验收不代表整体多生态分析 SDK 已达到替换成熟度。

最终整理后，在实际 Go 1.25.5 运行 go test -mod=readonly ./internal/mavenlaunch ./mavenexec ./mavenconfig ./cmd/scago ./inventory -count=1 -cover 全部通过，覆盖率依次为 93.3%、85.0%、85.6%、85.9%、89.2%；同五包 go vet 通过。Linux 两个测试二进制交叉编译通过；生产 Go 文件 AST 结构检查零告警，依赖方向检查及 git diff --check 通过。选中的工具路径由私有 commandWorkspace 持有，不在公开 Options 中增加运行时状态字段。

### Maven 配置与命令模式收尾验收（2026-12-30）

在独立 worktree scago-maven-completion、feat/maven-analysis-completion 上从 88d3ab6 开始。保持共享结构与独立分析器边界，不接入 TanSpec 分析 SDK、不替换旧引擎、不发布或合并。

CI 与验收工具：
- 将旧 Go1.24/cache-only CI 改为 Go1.25.5／stable × Windows／Linux 的十个相关包定向测试与 vet，GOTOOLCHAIN=local 防止最低版本被自动升级掩盖。包并发设为2；不执行全仓或 race。
- 真实 Maven 验收由 workflow_dispatch.native_maven 显式开启，仅执行已经审查的合成项目；不会在普通 PR 中执行公共项目插件。CI 配置已本地解析，本轮没有推送或运行远端 Actions。
- scripts/prepare_maven.py 仅属开发验收，下载固定 Maven3.9.9、核验独立固定 SHA512，在新目录发布，拒绝覆盖。先验证 ZIP 路径、类型和展开量，再解压并设置 Unix 启动权限。Windows ZipInfo 会规范化反斜杠，安全检查必须使用 orig_filename；测试按原始 ZIP 字段构造该反例。下载流、摘要错误、路径逃逸、链接、展开量及缺失启动器均有独立测试。
- 共有采集环境曾错误接受 os.family，而 scago 类型化目标读取器没有此字段。首轮 candidate 失败不算有效解析；采集校验器现在提前拒绝 family，使用已有 name/arch/version 共有字段，不改变产品环境 DTO 或 schema。

跨平台真实启动：
- 使用实际 Go1.25.5、Maven3.9.9、Oracle JDK21.0.3，在 Windows 与 WSL Ubuntu 实际运行 SDK／CLI。Linux 工具归档通过官方 SHA256/SHA512 校验，放在任务目录，不修改全局工具安装。
- 两平台 SDK 均验证 maven.config 的属性／profile／模块、jvm.config 的自动激活、默认 profile 抑制、环境工具与 PATH 回退、显式 Java 优先、带空格的 Maven 与临时路径、任务 settings／仓库优先。CLI 不传工具参数也能通过环境启动，源码文件不变。Linux 同时通过既有真实 processkit 取消／超时及清理回归。
- Windows 首轮高并发测试中批处理参数测试在15秒内未启动完成；相同测试独立重放0.13秒通过。同一十包范围改为包并发2后通过，没有增大超时阈值或修改生产进程逻辑。保留首轮和最终日志，不能用单次环境失败推断参数编码有误。

审计结果闭环：
- 新增命令树混合场景：运行、测试、可选直接依赖共享间接组件和后代，分别落在两个模块中；完整、命令失败、模块树缺失、过滤输出四组均从 native tree 开始验证。
- 完整 scago-json 实际保存读回后字节契约不变；全量5候选、排除开发4、仅直接3、两者组合2。ForMatching 和 CycloneDX 导入后的完整 PURL／版本集合符合固定断言，partial 不因导出变成完整，投影不修改原结果。
- 公共命令测试扩展至 HttpCore 五模块，检查真实保存读回、模块归属、跨模块边界及关键仲裁版本。公网／冻结回放的最终结论在本节后续记录。

消费端：
- 临时 Go workspace 下，scago八包、OpenSCA四包、MurphySec四包的现有共享结构调用链测试与 vet 通过；未修改任何解析器、go.mod/go.sum 或加入仓库内 replace/go.work。
- 消费端 HEAD、模块文件及原有修改文件的原始 SHA256 前后相同。OpenSCA 的 Git 状态从一项 modified 变为 clean，但该文件原始摘要及 HEAD 未变；原始前后状态如实保留，未回写或恢复该文件，不声称 Git 状态完全相同。
- 旧消费包覆盖率仍存在低值（例如 OpenSCA format34.2%、Murphy pnpm23.9%），本轮不以共享结构联验通过冒充全包覆盖充分。

本轮原始证据：C:/ISEC/Deving/scago-acceptance-20261230/maven-closeout-gj2d8atr。包括工具摘要、Windows／Linux定向日志、原生启动日志、消费端前后快照及各项目独立采集。三项目源码固定提交和冻结旧 CLI 仍使用前述不可变基线；不覆盖历史产物，不新增比较器。最终采集与重放结果如下。

双树修复的实际根因与取舍：
- 真实 Maven 将全局提升为 compile 的共享组件放在最先出现的 test 父依赖下，并从实际选中树裁掉后续运行时重复路径。原导入器把显示树当作完整路径，导致全量4候选在 ExcludeDev 后仅剩1个，漏掉 shared 和 leaf；默认全量候选没有因此减少。
- 详细树可恢复重复路径，但也报告冲突淘汰版本。原生复现中 runtime-parent 请求 shared@2，实际选中 shared@1；因此不能直接导入 verbose 树作为候选。用户已确认采用实际选中树＋详细路径树。
- 每入口先执行 effective-pom 与非详细 tree，再单独执行详细 tree。两者共享私有工作区、配置、环境及总命令超时；树输入按每入口两份输出及所有模块累计字节，不提高原有默认值。命令策略升级 scago-maven-command/v3；不新增公共 DTO，开发中 schema1.5 不变。
- mavenexec 内部 inspection.go 负责两阶段执行，tree_inputs.go 负责有界读取，tree_pair.go 负责选中版本校验及 DAG 装配；依赖方向仍为 mavenexec → inventory／Maven 制品身份及现有基础能力，不在公共 inventory 中加入 Maven 仲裁规则。包内现有11个生产源文件，职责保持原生命令采集；结构核查无超500行、超5参数或超3层控制嵌套。
- 校验以模块内完整制品变体为边界，保留 type／classifier；不按 artifactId 或仅 GA 猜测。重复实例只有版本、有效 scope、optional 及图归属相同才共享后代。冲突入边连接到已确认的选中版本，淘汰版本后代不传播；以 package mediation 决策保留原生观察的原始／生效 PURL，两份树的位置和摘要均保留，不伪造 POM 版本表达式或源码行列。
- 完整、排除开发、仅直接及两者组合四种候选投影均核验实际选中树；图不兼容、目标变体不明、详细输出缺失／损坏／失败或达到资源限制时，保留选中树确认的版本、有效 scope、直接性及已证明的直接边。其余节点作为位置未知的观察保留并报告 partial，不用不完整路径删除已确认的运行时候选。
- 新增完整 Resolve 验收发现模块汇总函数原来没有复制 Decisions；单模块 DAG 内仲裁正确、汇总后却丢失证据。现已补齐传递，并以两模块冲突、保存读回、DeclarationResolutions 和范围／标准导出验证，不仅检查内部装配函数。
- 真实 SDK 与最终可执行 CLI 均验证4个全量候选投影为3个必要运行时候选、3条运行时关系，冲突版最终保留1条仲裁，shared@2 及其独有后代不进入候选。对应证据 native-shared-scope-*-final、scope-cli.json；原始失败、首次修复及后续重放目录全部保留。

真实公共项目与旧引擎人工核查：

| 项目／版本 | 固定源码提交 | 冻结 OpenSCA／Murphy 普通依赖 | scago 普通依赖 | 最终命令结果 |
| --- | --- | --- | --- | --- |
| JUnit4 4.13.2 | 05fe2a64f59127c02135be22f416e91260d6ede6 | 2／2，complete | 2 | complete；另保留 Maven Wrapper 0.2.3，完整候选3 |
| Commons Lang 3.14.0 | c8774fa74adbbbcd4e5f915ab6bc3aa10d877419 | 20／20，partial | 20 | complete；1模块、21节点、33关系 |
| HttpCore 5.2.4 | 8fd744d10241e723159c2030f6476fbe903e6ca9 | 22／22，partial | 22 | complete；5模块、79节点、118关系、1条仲裁 |

- direct-* 下的冻结旧 CLI 使用 initial-20261228 的不可变二进制、独立进程及 schema1.0；没有让旧引擎改调新解析器。逐个核对完整 PURL／版本和关键仲裁版本，普通依赖一致；JUnit 的新增项是可审计的 Wrapper 工具，具有独立用途标记，不冒充业务依赖。旧版 JSON 未交给1.5读取器或自动转换。
- 旧引擎 Commons Lang 的 partial 来自父 POM39／52／58 的 animal-sniffer 文件激活及父58的 `[9` JDK 条件；HttpCore 父13同有 animal-sniffer 文件激活。前者仅改变签名／构建插件，后者仅改变编译属性，没有改变这批项目的实际依赖。scago 按组件影响追踪消除无关分支，不忽略未知依赖条件，也没有提升探索上限。
- 不以节点／边数量相同证明图一致。原生单树丢弃重复路径时，Lang 仅20关系、HttpCore仅72关系；双树恢复为33／118。HttpCore 的 reactive-streams、slf4j 各有 compile／test 两种有效 scope 实例，故原生79节点与静态77节点有明确差异；JUnit 同样保留两种 scope 的 hamcrest-core，包含 Wrapper 后为5节点／4关系。原生还显式保留 HttpCore testing 模块 reactive-streams 1.0.3 → 1.0.4 的仲裁证据。
- 从三次独立仓库采集核验并冻结605份 HTTP200／404／410 响应，重复资源无字节冲突。最终 frozen-dualtree-final 中静态与命令三项目全部重放通过，未采集请求为0，不允许缺失资源转到公网。旧引擎共有目标是 JDK21／Windows；原生命令记录实际 Maven3.9.9／JDK21.0.3／Windows。静态公共回归另按其既有 JDK17／Linux 目标运行，结果独立保留，未把两种环境描述为同一执行。

实际失败及最终验证范围：
- 最初采集的 family 字段不兼容和慢速代理导致的超时不算通过。采集器改用受支持目标字段，验收进程采用可访问的直接仓库路由，生产默认端点／超时未改变；成功结果位于 direct-*，历史失败及中止的重试仍保留。
- Linux 本轮首次在线合成验收下载插件超时；保留 linux-dualtree-native.log。测试新增显式 SCAGO_MAVEN_LAUNCH_REPOSITORY，复制任务冻结种子并离线运行；没有发现或写入主机默认本地仓库。Windows 新测试首轮又暴露上述 Decisions 汇总缺失，失败日志和原生双树保留，修复后两平台均通过。
- Windows／Linux 实际 Go1.25.5 的十个相关包测试及 vet 通过；覆盖率分别为 cache82.2%、launch93.3%／87.7%、inventory89.2%、sbom90.0%、npmsource90.4%、maven93.8%、mavenrepo87.4%、mavenconfig85.6%、mavenexec87.2%、CLI85.9%／86.4%。后续新增双树字节／节点／关系限制回归，两平台 mavenexec 均为87.3%，mavenexec／CLI 测试与 vet 再次通过。
- Python27项测试通过；原生 SDK／CLI 在两平台验证配置读取、自动 profile、默认抑制、工具回退、空格路径、任务优先级及上述共享／冲突场景。Windows 使用真实批处理启动器，Linux 使用真实 mvn 脚本；平台专属 Windows 参数测试在 Linux 不运行，Linux 进程取消／超时由十包定向回归验证。
- 本轮执行三个公共项目及十个相关包，没有执行全仓／race，也没有重跑九项目18组全矩阵；历史矩阵证据保留。远端 CI 未运行，其他生态成熟度、发布、合并、TanSpec 分析 SDK 接入仍不在本轮验收结论内。

## 2026-12-30 — 九项目十八组重新冻结与审计链验收

在独立 worktree scago-maven-completion、feat/maven-analysis-completion、0450d80 上继续完成合并前验收。本轮只修改测试及实施记录，没有改变解析器、默认限制、公共 DTO、schema1.5 或 SDK 接入边界。

基线与获取过程：
- 历史585份响应及六个源码目录在原位置和已检查保留目录中均未找到。用户明确批准按测试固定提交重取源码、复用现存605份响应并补采后冻结。历史记录不删除；新快照不能证明与缺失历史快照逐字节相同。
- 九项目仍使用 public_sources_test.go／public_additional_test.go 中的原固定提交。前三个沿用保留源码，其余六个重新获取完整、干净的固定提交；不执行项目构建、扩展或 Git hooks。Git直连及HTTP1.1直连均失败，复用已有Git HTTP代理后成功；失败与成功记录分别保留，未修改全局代理。
- 对保留605份资源先核验SHA256及重复资源字节，再补采491份，形成1096份HTTP200响应。在线首轮有3次临时获取失败，Guava／OpenFeign明确环境如实partial；后续请求恢复后冻结。最终两轮服务器只返回冻结字节，未采集资源直接失败，无公网回退；缺失请求均为0。源码全部已跟踪文件的原始SHA256前后相同，Git状态保持干净。

验收链及失败根因：
- 新增 cmd/scago/public_audit_test.go，供真实公共项目与日常条件／限制回归共用：全量、生产、直接、直接生产四种范围分别包含／排除工具，共八种视图。每种实际保存读回scago-json，核验完整图、条件、声明、证据与覆盖；重复投影幂等，原结果不被修改。ForMatching与CycloneDX往返核验完整PURL、生态、命名空间、名称、版本，不只比较数量；生产partial不能变为完整断言。
- Commons Collections只有测试依赖，生产范围为空。首版新增断言错误地要求sbom.Parse无错误；既有契约对空任务返回ErrNoScannableComponent／ErrEmpty并保留文档。现仅在预期匹配候选确实为空时验收这两个确定状态，仍核对空候选和覆盖信息；未修改导入契约或添加虚假组件。新增日常真实CLI测试覆盖全测试依赖、空生产范围及覆盖未知partial。
- 原九项目附加语义测试的部分断言未随既有实现更新：f6ba1de已增加消费节点的声明／版本来源，不能再要求Evidence长度恰好1。统一检查首条消费模型引用的路径及SHA256与固定源码POM一致，继续要求依赖节点不是项目根，并保留后续声明证据，不借用发布POM。Guava、Gson、Netty和OpenFeign的消费路径均通过。
- 原OpenFeign附加用例仍固定两个场景、510节点、1068关系和两个Wrapper实例；v10/v11实施记录已明确Linux/amd64消除无关父属性探索，现为一个场景、255节点、534关系和一个Wrapper实例（排除工具后）。181项普通依赖身份不变，固定版本、native classifier、optional不传播、BOM与生产范围断言继续通过。没有为本轮更改生产探索逻辑。
- WSL验收脚本首轮在Windows到bash的参数传递中丢失变量，cp未执行成功，未进入测试；改为固定脚本编码传递后通过。原失败单独保留，不能记作解析器失败或重复重试原参数方式。

最终结果（目录入口，包含工具候选；明确目标／全未知各一组）：

| 项目 | 两组匹配候选 | 明确／未知图数 | 状态 |
| --- | --- | --- | --- |
| JUnit4 | 3／3 | 1／1 | complete／complete |
| Commons Lang | 20／20 | 1／1 | complete／complete |
| HttpCore | 22／22 | 5／5 | complete／complete |
| Guava | 103／103 | 14／14 | complete／complete |
| Gson | 58／58 | 112／112 | complete／complete |
| Jackson Databind | 30／30 | 4／4 | complete／complete |
| Commons Collections | 5／5 | 1／1 | complete／complete |
| Netty tcnative | 24／24 | 24／24 | complete／complete |
| Spring Cloud OpenFeign | 182／182 | 5／40 | complete／complete |

- 实际Go1.25.5下，TestPublicTargetEnvironmentProjects连续两轮均通过，18份完整Result及144种范围结果跨轮仅排除document.created_at后完全相同；两轮合计288次范围／标准往返。明确目标为JDK17、Linux/amd64、JVM64、Ubuntu22.04；全未知为{}，未用宿主事实替换。
- 同一冻结服务下，TestPublicSourceProjects与TestPublicAdditionalProjects的九个既有语义用例全部通过。单POM入口与目录入口有各自模块／组件角色边界，不能混用其数量作为等价证明。
- 独立编译的真实CLI对全未知Gson、OpenFeign均complete；显式限定Gson为1个完成场景时，仍保留58项已知组件、7图，scago-json及CycloneDX均报告partial，退出码1。未改变默认128次尝试／16完成场景，也未以候选相同证明未探索路径完整。
- Windows与WSL Ubuntu实际Go1.25.5的六包测试及vet通过：inventory89.2%、sbom90.0%、maven93.8%、mavenrepo87.4%、mavenconfig85.6%、CLI85.9%／86.4%。命令为go test -p=2 -mod=readonly ./inventory ./sbom ./maven ./mavenrepo ./mavenconfig ./cmd/scago -cover -count=1 -timeout=120s及同范围go vet。未执行全仓／race；生产包依赖与公开API未改变。

证据根目录：C:/ISEC/Deving/scago-acceptance-20261230/maven-premerge-qegqormo。sources-accepted.json固定源码；repository/manifest.json冻结摘要；evidence/capture*及原frozen-*保留首轮失败；frozen-accepted-1／2、semantic-accepted、frozen-execution-accepted.json和final-review.json记录最终验收；standalone-cli-accepted保留真实CLI。冻结manifest的SHA256为c60ccf237df437a0a74026dfeb4401e45849946c02ad9ac4353bfcb9cad858b9。

边界：本轮无解析逻辑变化，沿用上节三项目冻结旧引擎独立采集及人工差异解释，未重新采集九项目的全部旧引擎结果。没有新增比较器，也不据此承诺所有项目／生态可替代或漏洞匹配结果完全一致。未知扩展、动态模块、无法确定的版本及真正未穷尽的输入继续允许partial；静态default布局和原生未报告源码信息等既有边界不变。当前只准备合并交付；合并、推送、远端CI、发布和TanSpec分析SDK接入仍需后续决定。

## 2026-12-30 — 项目内 Maven 依赖输入与可迁移回归

在独立worktree scago-maven-completion、feat/maven-analysis-completion、357c239上实施。用户明确选择只保存必要依赖输入，不将完整源码或公共响应快照作为持续测试前提；历史冻结验收保留为历史证据。

实现与职责：
- 新增项目内Maven样本（现位于testdata/maven_projects）：九项目原固定提交中的41份POM及必要的.mvn配置、Wrapper、上游LICENSE／NOTICE，共66份上游文件，含manifest约0.8MB。保留目录及原始字节，不包含业务源码、完整Git检出、公共响应或结果日志。manifest.json记录来源、完整提交和逐文件SHA256；这是测试资产清单版本1，不改变结果schema1.5。.gitattributes关闭该目录换行转换，避免换平台后摘要失效。
- cmd/scago/public_fixtures_test.go统一测试输入定位与只读核验。默认使用项目内资产，公网测试需显式仓库选择；已有完整检出环境覆盖继续核验固定Git提交及清洁状态。分析前后校验资产文件集合和摘要，清单损坏不静默退回Git。
- 单POM、workspace、附加语义、十八组目标环境及三项目原生命令测试复用同一入口；保留原语义断言。日常新增摘要、缺失／篡改／额外文件及无Git迁移验证；实际CLI以真实JUnit POM／Wrapper和小型合成HTTP仓库验证候选、工具用途、八种范围／标准导出、保存读回。合成仓库不是公共响应快照。
- 原生命令需SCAGO_PUBLIC_MAVEN_COMMAND=1单独开启，也保留原显式完整检出覆盖；未指定证据目录时使用测试临时目录并清理。工具、settings及仓库继续显式装配，不增加生产默认发现行为。新增内容均为测试私有能力，没有新增生产包、公共API、模块依赖或解析逻辑。
- 仓库文本及三个Wrapper JAR展开内容均未发现用户指出的私有域名或相关品牌标记，无需替换。上游坐标、公共地址及许可证原义保留。

失败根因及处理：
- Maven Central实测HTTP429，首次在线验收部分结果如实partial，失败／中断产物保留。改为任务显式Aliyun公共镜像后通过，没有修改产品默认仓库、状态判定、探索额度或测试预期；没有新增冻结响应。
- Guava workspace仍有一个旧Evidence长度必须为1的断言。f6ba1de已有声明证据增强，其他语义测试上一轮已纠正，此入口尚遗漏；现复用源码POM实际SHA256断言，发布failureaccess则核验准确发布坐标，保留独立入口隔离，未删除新增有效证据。
- 原生命令首次采用旧种子离线运行，Commons Lang因缺少未固定版本的javancss-maven-plugin报告插件元数据而failed。同工具、配置及种子下，完整干净源码检出也出现同样失败，排除裁剪输入导致；显式公共镜像在线补齐后，原三项目均通过。未修改POM、写入虚假元数据或将此离线种子宣称为完整。
- 测试迁移初次编译发现删除Git代码后遗留未用import，清理后通过；未改动业务路径。

实际验收：
- 实际Go1.25.5、显式https://maven.aliyun.com/repository/central/、直接读取公共响应：TestPublicSourceProjects、TestPublicWorkspaceProjects、TestPublicAdditionalProjects和TestPublicTargetEnvironmentProjects一次执行全部通过。含九个项目语义用例、四个workspace用例及九项目×明确／全未知共18组，状态全部complete；目标和候选身份断言、完整JSON及八种范围／标准往返保留。候选规模与上一轮记录一致，没有用数量替代语义验收。
- 在不含.git、路径包含空格的新模块副本运行Windows及WSL Linux实际Go1.25.5六包测试与vet：go test -p=2 -mod=readonly ./inventory ./sbom ./maven ./mavenrepo ./mavenconfig ./cmd/scago -cover -count=1 -timeout=120s，以及相同范围go vet，全部通过。输入原始摘要不变。覆盖率依次89.2%、90.0%、93.8%、87.4%、85.6%、CLI85.9%／86.4%。新路径回归不需要原始上游检出或Git元数据；Go模块依赖仍须准备。
- 显式Maven3.9.9／JDK21.0.3、Windows命令模式，项目内JUnit、Commons Lang、HttpCore三项目通过，均complete，候选分别3／20／22；独立核验模块、关键完整PURL和版本。此结果不混入静态JDK17／Linux及未知目标矩阵。
- 已更新根README、Maven说明、脚本说明和样本README，给出日常离线、可选公网及可选原生命令入口。未执行全仓／race测试、远端CI或新一轮旧引擎采集；保留上一轮冻结旧引擎人工差异记录。

证据根目录为C:/ISEC/Deving/scago-acceptance-20261230/maven-input-fixtures-mirror-knh1fxyv，online.log／online-execution.json记录公网验收，evidence/online保留18组结果，windows-relocated*和linux-relocated*记录迁移验收，native-online*及public-command-*保存三项目命令结果，native-inspect保留同一缺失缓存下的裁剪输入／完整检出诊断。首次Central失败目录maven-input-fixtures-shz2vfko及native*离线失败记录另保留。

边界：公网响应可变化或限流，不承诺历史字节复现；需要稳定语义的日常测试继续使用受控仓库。依赖真实源码文件、动态生成模块或构建步骤的项目需另行提供输入和验收，不把这些裁剪样本当成可构建源码。其他两个额外公共项目的历史显式检出测试不在本次九项目迁移范围。未知扩展及真正未穷尽输入仍可partial；schema、默认限制、旧引擎独立性及多生态分析SDK接入边界均未改变。当前分支交付不含合并、推送、发布或TanSpec分析SDK接入。

## 2026-12-30 — 十一项目完整性与空仓库验收

在独立worktree scago-maven-completion、feat/maven-analysis-completion、21c5ffc上实施。范围为固定样本完整性回归、补充项目依赖输入迁移、默认关闭的公共CI、两平台空仓库命令验收及共享结构消费检查；没有改动生产解析器、公开API、schema1.5、默认仓库、限制或SDK接入边界。

问题与实现：
- 原public_target_test.go对明确目标要求complete，对未知目标允许complete或partial，因此已有完整解析可以退化而不触发验收失败。现对本批固定输入的两种目标均要求exitComplete和StatusComplete，失败时保留诊断、状态及输出；生产仍如实返回partial。缺失元数据／主动限制的部分覆盖继续由独立受控用例验证，不能修改状态以通过测试。
- Commons Text／Maven Resolver原测试只接受机器外部完整检出。按原固定提交从上游归档读取必要文件，不保存完整源码或归档；新增20份pom.xml和5份内嵌.pom及Commons Text许可证／NOTICE，共27份上游文件。项目资产累计11项目、61份pom.xml、5份.pom、93份上游文件（约0.9MB），逐文件SHA256和来源提交进入现有manifest，格式版本不变。五份内嵌仓库POM保留，确保入口排除断言不是因删除输入而通过。
- publicMavenSources共用显式仓库选择和覆盖目录逻辑；SCAGO_PUBLIC_MAVEN_COMPLETION_SOURCES仍可单独提供原固定完整检出，默认读取项目内样本。提交信息在publicCompletionProjects统一维护，日常摘要核验涵盖全部11项目；不在库中增加测试资产定位或公共格式转换。
- 首次获取脚本错误地假定上游根目录一定包含独立LICENSE。回查固定归档确认Maven Resolver没有该文件、POM头声明Apache2.0；修正获取前提，提供共用LICENSE-APACHE-2.0.txt，复制既有原文并明确是补充许可副本，不冒充上游文件。未改写POM字节或原始来源。新样本和三个Wrapper JAR检查未发现用户指出的私有域名／品牌标记。
- CI新增workflow_dispatch.public_maven，默认false；public_maven_repository默认Central，可显式提供匿名公共镜像。Go1.25.5、Windows／Linux执行22组及既有语义／workspace测试，空仓库参数直接失败，bash保留管道退出码，always上传结果和失败日志14天。此作业只做静态解析，原生CI仍单独选择且只运行审查过的合成项目。未触发远端CI。

实际验证：
- 实际Go1.25.5，显式Aliyun Central公共镜像、实时响应，无冻结服务：go test -p=2 -mod=readonly ./cmd/scago -run '^(TestPublicSourceProjects|TestPublicWorkspaceProjects|TestPublicAdditionalProjects|TestPublicTargetEnvironmentProjects|TestPublicCompletionProjects)$' -v -count=1 -timeout=45m，全部通过。22份保存结果均complete；每份八种审计视图、JSON读回及标准候选往返通过，另保留九个原语义和四个workspace用例。用例输入摘要前后不变。
- Commons Text明确／未知分别29／34项候选、1／2图，保留两个GraalVM条件版本、原始表达式及生产commons-lang3。Maven Resolver两组均66候选、19图，主入口18个POM及独立集成测试入口保留，Guice→Guava路径、runtime codec、provided及源码消费证据通过；内嵌.pom未成为项目入口。
- 日常11项目摘要、破坏输入、迁移CLI、条件版本及主动截断回归通过。Windows／Linux实际Go1.25.5的CLI包回归与vet通过，覆盖率85.9%／86.4%；Linux使用新路径且无.git。27项Python验收脚本测试通过；CI YAML解析与默认关闭、双平台、显式仓库、两矩阵入口、日志管道和always上传结构核查通过，不冒称已执行Actions。
- Windows及WSL Linux均以Maven3.9.9／JDK21.0.3、显式公共镜像、全新空任务仓库执行TestPublicCommandProjects。三项目六次均complete，JUnit／Commons Lang／HttpCore候选分别3／20／22；模块和关键版本断言通过。每项目由SDK复制空源仓库进入私有可写仓库，检查插件在线获取，不使用历史种子、冻结服务或主机默认Maven仓库；任务源仓库运行前后仍为空。Linux同时验证无Git路径后的日常CLI。
- 临时Go workspace运行scripts/test_sdk_consumers.py：scago八个相关包、OpenSCA四包、MurphySec四包测试及vet全部通过，依赖方向无反向引擎导入。两消费仓HEAD、Git状态和所有已有跟踪文件原始摘要前后完全相同，不写go.mod/go.sum、replace或仓库内go.work。旧包覆盖率仍有低值（如OpenSCA格式34.2%、Murphy pnpm25.3%），本轮不宣称全包覆盖充分，也没有让旧解析器调用新分析SDK。
- 共享八包覆盖率依次为inventory89.2%、sbom90.0%、npmsource90.4%、mavenrepo87.4%、mavenconfig85.6%、mavenexec87.3%、maven93.8%、CLI85.9%。全仓／race、重新采集旧引擎及远端CI均未执行。

原始证据：C:/ISEC/Deving/scago-acceptance-20261230/maven-corpus-completion-24ae75i3。provenance.json记录两提交，online.log／online-execution.json和evidence/online保存22组，native-cold-windows*／native-cold-linux*及public-command-*保存空仓库六次原生命令，consumers.log／consumers.json记录共享契约与消费仓只读核验。原失败前提和修正原因如上，不删除既有历史冻结记录。

交付边界：输入只保证依赖检查，不保证业务构建；网络限流及动态元数据变化仍会导致显式验收失败。真正未知扩展、无法确定版本或未穷尽路径仍允许partial；本轮只加强固定样本的回归保证，不宣称整体生态替代成熟。开发分支保留Go1.25.5最低要求和schema1.5拒绝旧版的已确认约定。合并、推送、发布、TanSpec分析SDK接入仍由用户后续决定。

## 2026-12-30 — 项目样本统一归入 testdata

按用户确认的方案1，将公共项目依赖样本统一迁至testdata/maven_projects，与已有maven_direct／maven_empty测试数据归类一致。测试定位入口、Git原始字节属性、README及TODO链接同步更新；清单内容与所有项目内部相对路径保持不变，旧空目录已移除。

移动前后96份文件的SHA256完全相同，其中93份上游输入继续通过来源清单校验。实际Go1.25.5下，go test -mod=readonly ./cmd/scago -count=1 -timeout=120s及同包go vet通过，包含11项目摘要、篡改／缺失校验和无Git换路径CLI回归；工作区检索无旧目录引用。本次为路径归类调整，不改解析逻辑、公共契约或已有测试预期，未重跑公网矩阵、原生命令、全仓或race测试。

## 2026-12-30 — P0–P3 远端验收与独立引擎核查

用户授权合并、推送并完成P0–P3。ea19395已快进合入main并推送。首次push运行52695872369失败于工作流语义校验，尚未启动任何作业；手动dispatch亦被HTTP422拒绝。根因是public_maven作业级env引用runner.temp，该位置不支持runner上下文；此前普通YAML结构检查未覆盖Actions表达式语义。

将证据目录配置移至实际测试step的env，保留同一runner临时目录、always上传与14天保留策略。未改测试断言、产品解析器或公开契约。Go1.25.5运行actionlint v1.7.7（关闭外部shellcheck／pyflakes）检查完整工作流通过；远端实跑和三引擎人工核查另据实际结果续记，不能以语法通过代替验收。

远端运行52696242813确认两平台公共11项目22组及原语义／workspace验收全部通过；Linux合成原生命令、最低／stable Go定向回归亦通过。Windows实际暴露三个问题，未通过重试掩盖：

- Go的EvalSymlinks将runner临时目录中的RUNNER~1还原为runneradmin。JavaHome和settings发现返回正确的真实路径，但两个测试用别名原字符串比较，属于断言前提错误。预期路径也显式解析符号链接／短路径，不改变产品工具选择或settings来源。
- Windows进程清理测试以零等待查询内核退出信号；TerminateJobObject是异步终止，作业无活跃进程和进程句柄最终signaled存在时序差。检查仍由processkit拥有取消和清理，测试改为最多3秒等待真实退出信号，且要求Run无清理错误；没有另写taskkill或第二套生命周期。43481f1的远端四组合回归均通过，Linux原生也通过，Windows原生仍失败，证明上述测试整改没有解决后者。
- 第二轮52697366187的合成项目保留原始probe，确认JDK stderr提示被合并为`Picked up _JAVA_OPTIONSApache Maven 3.9.9...`；真实Maven／Java正常、树和reactor齐全，但版本前缀被stderr或分流脱敏尾部打断，命令上下文缺失MavenVersion而误报partial。同一根因也可能打断缺失元数据警告，导致反向误报完整。未采用宽松匹配任意日志、忽略覆盖告警或增大超时的办法。

整改统一位于mavenexec的命令协议边界：runMaven为stdout／stderr各设置受限接收器（每路沿用processkit的1MiB捕获上限，超限继续排空并保持partial），运行时版本只从stdout解析，元数据警告分别检查两路。processkit原合并脱敏日志原样保留，取消／进程清理仍由原库负责；协议原文不进入公开结果。自定义Runner遵守原Invocation.Stdout／Stderr写入及返回前结束写入约定，测试Runner同步实现。没有新增公开字段、包依赖或格式版本。

六类日常业务回归覆盖启动提示交错、stderr不能提供运行时事实、版本前／版本后截断、两路缺失元数据警告；修复前五个初始场景全部失败，修复后通过。实际保存读回Result，确认已知library@2及partial状态不丢失。原混合间接依赖、双树仲裁、失败后范围投影／标准候选保留测试继续通过。新增actionlint固定版本检查到Linux最低Go作业，并记录提交前同一检查命令，补齐此前只有YAML检查的缺口。

### P2 同输入、独立进程的人工核查

直接使用testdata/maven_projects中的11个固定依赖输入，三方共有目标为JDK17／Linux／amd64，无新增JVM位数或Linux发行版事实。每个引擎使用独立源码副本、HOME、空Maven仓库及缓存，关闭构建，显式Aliyun Central公共镜像。复用既有run_target采集边界，未使用RepositoryCapture，未新增响应冻结或比较器。两旧CLI继续使用initial-20261228的原始二进制及摘要，不接入开发中的scago解析包；原始结果分别保留schema1.0与1.5，不重标版本。

| 项目 | OpenSCA组件／状态 | MurphySec组件／状态 | scago组件／状态 | 人工解释 |
|---|---|---|---|---|
| JUnit4 | 2／complete | 2／complete | 3／complete | 两个Hamcrest 1.3相同；新增有Wrapper配置证据的io.takari:maven-wrapper:0.2.3工具。 |
| Commons Lang | 20／partial | 20／partial | 20／complete | PURL／版本一致；旧引擎对commons-parent的animal-sniffer文件条件及jdk9-compiler仍保留缺口，scago区分构建配置与实际图影响。 |
| HttpCore | 22／partial | 22／partial | 22／complete | PURL／版本一致；conscrypt 2.5.2的h2直接optional compile和testing的test实例均在，reactive-streams最终1.0.4保留直接／传递路径及原始1.0.3声明。旧缺口来自父POM构建检查。 |
| Guava | 102／partial | 104／partial | 103／complete | scago为102项外部包加Wrapper3.2.0；failureaccess1.0.2、listenablefuture9999同时作为源码根及消费实例保存在图中，按既有项目根合同归于project_components。Murphy把二者列入外部组件；OpenSCA与scago的根分类接近。tests／gwt／sources限定符一致，跨独立入口不借用futures源码替代发布描述文件。 |
| Gson | 58／complete | 58／complete | 58／complete | 多模块的不同Guava／ASM／Auto Value版本均保留；scago有112个条件模块图。旧契约无显式Graph，Murphy重复实例表示更多，不能把节点数量当作漏依赖判断。 |
| Jackson Databind | 29／complete | 29／complete | 30／complete | 29项依赖身份一致；scago额外Wrapper3.2.0。Byte Buddy选中1.14.13与agent1.12.19、源码继承和4个条件图均保留。 |
| Commons Collections | 5／partial | 5／partial | 5／complete | 五项完整身份一致；旧缺口为animal-sniffer／japicmp构建检查文件条件。 |
| Netty tcnative | 24／partial | 23／partial | 24／complete | 23项依赖一致，netty-jni-util保留sources限定符；OpenSCA和scago另观察到Wrapper3.2.0。scago六模块／四文件条件场景共24图。 |
| Spring Cloud OpenFeign | 182／partial | 181／partial | 182／complete | 181项依赖身份一致；OpenSCA和scago有Wrapper3.2.0。linux-x86_64／osx-x86_64原生发布限定符、starter依赖和BOM选中版本保留；旧引擎仍为多项远程文件／环境条件partial。 |
| Commons Text | 29／partial | 29／partial | 29／complete | JDK17选中GraalVM22.3.5，生产只保留commons-lang3:3.14.0；旧缺口为构建检查／release文件条件。未知JDK另由公共22组验证两组条件版本，不能以本次共有环境代替。 |
| Maven Resolver | 67／partial | 66／partial | 66／complete | 66项身份一致；OpenSCA把嵌入远程仓库的.pom当作入口，额外生成无确定版本的演示组件c。scago保留19个pom.xml模块图、独立集成测试入口，Guice6→Guava33.1.0-jre、codec1.17.1 runtime及javax.inject provided证据完整。 |

此处组件数是原始各自外部组件列表，不是整图事实总数或漏洞数。Guava项目根匹配范围差异继续存在，既有ForMatching合同会排除源码根身份；记录差异而不暗改根策略，也不声称最终漏洞清单完全相同。图与scope采用各自产物和明确POM预期人工核对，没有将旧Graph缺失转换成新schema的已知归属。本批未确认新的静态解析器漏候选；确认的命令协议缺口按前文整改，不能据此承诺所有项目或整个生态已可替代。

### 最终验证和交付边界

- a47bf9d的实际[远端运行52698584972](https://github.com/winezer0/scago/actions/runs/52698584972)八个作业全部成功：Windows／Linux × Go1.25.5／stable（实际stable为1.27.5）的四组十包定向测试、vet、27项Python测试，两平台合成Maven3.9.9／JDK21启动，以及两平台公共静态验收。每平台各22份明确／全未知Result均complete，实际保存读回、四种范围×工具开关及CycloneDX候选往返通过；两平台共44组、352种审计视图。公共作业显式使用Aliyun Central，不将网络失败或partial当作通过。
- Windows原生SDK的环境工具、PATH、显式Java优先、含空格路径、任务settings优先，以及共享运行路径／冲突仲裁全部通过；CLI项目maven.config／jvm.config真实启动通过。Linux同一合成作业也通过；没有通过删除配置、静态回退或忽略未知把状态改为完整。
- 本地实际Go1.25.5，Windows分组运行internal/mavenlaunch、mavenconfig、mavenexec和cmd/scago四包测试；WSL Linux执行go test -p=2 -mod=readonly ./internal/mavenlaunch ./mavenconfig ./mavenexec ./cmd/scago -count=1 -cover -timeout=120s，两平台同范围vet通过。mavenexec87.8%，CLI Windows85.9%／Linux86.4%。actionlint v1.7.7通过；215个依赖包核查无反向导入旧引擎／TanSpec。新增生产文件41行，现有observation295行，职责仍为命令观察；依赖树解析、共享数据合同与静态解析没有改动。
- 初始及最终两轮三方采集合计66次独立执行有效。最终a47bf9d为干净源码构建、Go1.25.5，旧二进制摘要继续通过冻结manifest验证；两轮11项目的原始输入和所有副本摘要不变。未冻结公共响应，不能承诺跨时段的仓库字节复现或把热镜像耗时作性能结论。
- 输入文本与三个Wrapper JAR展开内容复查未发现用户指定的私有域名／品牌标记。没有修改上游固定依赖文件、许可证或原始摘要。

证据根目录为C:/ISEC/Deving/scago-acceptance-20261230/maven-p0-p3-fmjsvzeg：项目同名目录保留首轮33次采集，final-engines保留a47bf9d下33次最终原始清单、执行记录、输入摘要、候选及provenance；ci-logs保留已启动的失败作业原日志（首轮工作流语义失败无作业日志），ci-public-initial保留首轮两平台各22份通过的结果及范围导出。最终Actions的两平台public-maven产物另保存；上游操作记录与原始失败均不覆盖。项目内只保留持续测试输入及测试代码，不提交这些验收产物。

P0–P3按用户授权完成后合并、推送当前分支；不发布版本、不改变两个旧解析器，也不接入TanSpec分析SDK。Go1.25.5和schema1.5的已确认兼容边界、默认静态／显式原生及未知保持partial的原则不变。未执行全仓或race，未验收多生态整体替代或漏洞数据库匹配结果。

## 2026-12-30 — 实例角色匹配修复与P0–P3扩大验收

基线main为8f8649c，使用独立worktree scago-maven-audit-completeness／分支feat/maven-audit-completeness，开始时无未提交修改。用户确认修订方案：保留范围内非项目根依赖实例，不以模型来自源码或仓库决定审计资格。本批不新增来源字段，不升级schema1.5，不改两个旧解析器或TanSpec。此前建议来源三态并升级1.6的方案不实施：现有Node.Project足以表达本次角色选择；解析来源不能证明实际部署，也不能成为默认排除源码依赖的依据。

### 根因、方案及修复边界

Normalize的separateProjectFacts将同身份组件事实集中存入ProjectComponents，同时保留Project=false的消费实例；ForMatching却按项目身份全局排除，导致事实存在而候选缺失。最初新增的全量／生产／仅直接三项用例均失败，分别只剩2、2、0个候选。没有改解析版本或删除项目角色来规避。

ForMatching有实例图时进入inventory内部matchingOccurrences：按实例选择依赖身份，从两处事实存储恢复候选，直接性来自消费实例；源根保持展示位置并仅在视图中去版本，引用改为独立展示身份。仅Project=true节点引用新根身份，消费节点、边、声明、仲裁和条件沿用原始ID。声明按NodeID归属分开，诊断的根节点组件引用同步转换；重复处理和序列化回读仍可保持匹配资格。原始Result不变；先ForScope后ForMatching，已排除的消费实例不由同身份根复活。无实例图仍使用原包级兼容逻辑，不凭PURL创造消费证据。根去版本规则由同一私有函数负责，删除旧不可达图分支，未新增公开接口。

多版本源根补测再次失败，错误为duplicate component：版本1和2根展示去版本后具有相同ComponentID，但不同BOMRef导致根列表仍保留两条。最终对根展示事实使用既有组件合并规则，只合并去版本事实，两个源图和两组消费版本／路径继续独立；该回归在保存读回前校验全部引用。未采用任意版本、随机ID、删除根实例或放宽验证。

matching_occurrences.go为91行，model.go约250行。inventory原有生产文件已超过20，复核本次仍只涉及公共清单的角色投影，归一化、范围和标准投影复用既有模块；无需为文件计数再拆业务包。新增依赖仍只有原有packageurl，未反向依赖Maven、两个旧引擎或TanSpec。查询身份及完整结果事实存储不变；匹配视图的根展示引用改变是本次有意修复，消费方不能将Document.Components长度视为候选总数。

### 公共项目人工核查

公共响应实时读取显式Aliyun Central，无新冻结服务／比较器。最终11项目22组环境全部complete，检查每个匹配视图引用有效、JSON保存读回候选稳定及八种范围／工具组合的标准导出往返，共176份范围视图。恢复的身份来自原图中已有消费实例，不是新推测的版本：

| 项目 | 外部Components事实数 | 全量匹配候选数 | 恢复的项目身份 |
|---|---:|---:|---|
| Guava | 103 | 109 | jre／android的guava及guava-testlib共4项，failureaccess与listenablefuture共2项 |
| Gson | 58 | 59 | gson:2.11.0 |
| HttpCore | 22 | 25 | httpcore5、httpcore5-h2、httpcore5-reactive:5.2.4 |
| Netty tcnative | 24 | 25 | netty-tcnative-classes:2.0.65.Final |
| OpenFeign | 182 | 184 | core与starter:4.1.2 |
| Maven Resolver | 66 | 76 | api、spi、util、named-locks、impl、test-util、connector-basic、transport-file、transport-http、supplier:1.9.22 |

其余项目候选不因该根策略变化而新增。表中含原有Wrapper，属于候选数而非漏洞数；旧引擎上一轮原始结果和人工表保留，不把新的候选政策与旧版全局排除政策混称为完全一致。原有源码/reactor证据继续保留，本次没有宣称这些组件全部是外部二进制或同时部署。

### 原生命令及配置组合

TestPublicCommandProjects扩展复用项目内固定输入及既有版本/模块断言，新增Jackson Databind和Commons Collections，五项目均验证八种审计视图。原生Maven3.9.9由既有prepare_maven.py校验发行摘要后准备，使用显式JDK21.0.3／Windows11 amd64与公共镜像，每次任务独立临时仓库，不执行构建生命周期。最终五项目全部complete：JUnit4候选3，Commons Lang20，HttpCore25，Jackson30，Collections5；原生树未报告的声明表达式及源码坐标不补造。初轮新增Collections断言把EasyMock错误写为3.2，实际POM行453明确为4.0.2且原生结果相同；修正断言后重跑五项目通过，保留初轮失败。未更改解析器或上游输入来迁就断言。

新增两项目用原生命令实际报告的JDK21.0.3及OS(name=windows 11,arch=amd64,version=10.0)另行运行静态CLI，均complete。人工查看两方原始身份／版本及路径：Jackson的两个生产依赖core／annotations均2.17.2，Byte Buddy选中1.14.13、agent1.12.19，29项依赖加Wrapper；Collections为JUnit4.12、EasyMock4.0.2、Objenesis3.0.1、Commons Lang3.9和Hamcrest1.3五项，均为测试范围。静态保留条件图及声明证据，原生按实际环境返回单图；未将原生空源码位置伪造为静态证据。

TestSnapshotLocalMirrorProxyAudit新增四种端到端组合：离线本地完整；本地时间戳SNAPSHOT加认证镜像经HTTP代理获取传递POM；离线缺失传递描述；在线镜像缺失传递描述。检查真实目标路径与凭据、离线零网络请求、结果不泄露测试密码、JSON保存读回和生产投影后library:1-SNAPSHOT及leaf:2均保留；后两项如实partial。复用原有settings优先级／凭据来源／代理隔离测试，未新增配置字段。

公共SDK外部测试通过NewResult和WithOrigin发布Murphy/OpenSCA形态的双角色实例，验证保存读回后候选存在、未知覆盖保持partial、未提供的Maven上下文继续为空。它验证共享契约，不代表已切换消费仓依赖或完成实际TanSpec漏洞查询。

### 实际验证及交付

Windows和WSL Ubuntu均显式使用Go1.25.5，执行go test -p=2 -mod=readonly ./inventory ./sbom ./mavenconfig ./mavenrepo ./maven ./mavenexec ./cmd/scago -count=1 -cover -timeout=120s，同范围go vet通过。Windows最终覆盖率：inventory88.0%、sbom90.0%、mavenconfig85.6%、mavenrepo87.4%、maven93.8%、mavenexec87.8%、CLI85.9%。原项目brand及输入摘要规则沿用，未修改依赖输入／许可证。未执行全仓或race，本轮新命令样本只声明Windows实跑，未将Linux单元回归冒充新增样本的Linux原生执行。

Maven README记录能力／验收边界；下一生态沿既有方案优先npm锁文件图，再扩展pnpm／Yarn。npmsource目前只有来源身份与归档读取，不代表锁图已实现。具体版本范围在下一轮实施前确认，解析逻辑归生态包，公共事实继续复用inventory，不预建额外框架。发布、整体多生态SDK接入和漏洞数据库匹配仍未执行。

证据根目录C:/ISEC/Deving/scago-acceptance-20261230/maven-audit-o7d4m17g，保留public与public-final两轮22份结果和审计视图、native-tests.log初轮失败及native-final-tests.log五项目通过记录、各次public-command-*结果、same-target-static两项目原始结果以及Windows／Linux定向测试日志。测试输入及代码入库，日志和实时仓库产物留在外部。本批留在独立分支等待用户确认合并，不自动发布、推送或删除工作树。

## 2026-12-30 — schema 1.6 语义契约升级

继续在独立worktree scago-maven-audit-completeness／分支feat/maven-audit-completeness实施，基线beb3977。用户指出匹配语义已经改变，随后确认开始更新。此前仅以字段未变为由保留1.5的判断不充分：共享结果版本还承载按实例角色保留候选的保证。保留1.5无法区分旧结果是否具备该保证；自动转换版本号也无法补证。因此升级至1.6，拒绝旧版，不提供迁移，历史原始产物继续保留；本节取代上一节关于不升级schema的决定，不回写历史验收记录。

### 全链路变更及影响

- inventory.SchemaVersion为唯一Go版本来源，Document／Result共用1.6；SDK构造、CLI两种内部JSON及静态／原生命令结果沿用该常量。未新增字段、公开接口、依赖或业务包，也未修改解析策略及Go最低版本。
- 读取、重新发布和Result范围投影继续使用既有版本校验；补测1.0–1.5拒绝、外层1.5／内层1.6及反向组合、双层1.5，以及失败读取不覆盖原接收值。CLI实际写文件后直接检查外层及内层的1.6，再由正式读取器读回并核查未激活POM选择与覆盖状态。
- 核查发现普通sbom.MarshalCycloneDX会直接经Normalize投影，显式旧Document版本可能被覆盖为当前版。入口现先检查版本并返回inventory.ErrSchema，避免旧内部结果经标准导出被静默重新发布；Result标准导出已通过Result.Normalize校验，无需新增第二套投影。Go构造值省略版本仍可用，不把构造器当作旧JSON迁移接口。
- 采集脚本仅将scago契约升为1.6，冻结OpenSCA／MurphySec仍按1.0校验。三引擎与八种版本值（1.0至1.6及未知99）的测试检查有效／无效状态及原始JSON保持不变。manifest、采集报告和标准SBOM各有独立版本，不随内部schema变化。
- 第三方CycloneDX specVersion=1.5及其XML命名空间仍受支持；原有导入与候选测试通过，未将该版本误当作旧scago结果拒绝。公共消费方需固定包含1.6契约的scago版本，旧结果需重新分析；本轮没有修改TanSpec、MurphySec或OpenSCA的模块依赖，也不代表全生态分析SDK已接入。

### 验证及边界

升级常量前，新版本断言失败，双层1.5仍被原读取器接受，确认回归可以发现遗漏升级。升级后Windows及WSL Ubuntu均实际使用GOTOOLCHAIN=go1.25.5，执行go test -p=2 -mod=readonly ./inventory ./sbom ./mavenconfig ./mavenrepo ./maven ./mavenexec ./cmd/scago -count=1 -cover -timeout=120s，同范围go vet -p=2 -mod=readonly通过。Windows覆盖率分别为88.1%、90.1%、85.6%、87.4%、93.8%、87.8%、85.9%；Linux前六包相同，CLI86.4%。实例角色、范围、候选幂等及内部JSON／标准导出往返的既有回归随上述包执行通过。

python -B -m unittest discover -s scripts -p test_*.py共27项通过；gofmt与git diff --check通过。当前文档及采集版本引用同步核查；剩余1.5用于拒绝用例、历史说明、第三方CycloneDX或依赖版本，没有批量替换历史文件。未改动／删除testdata依赖输入或外部历史原始产物。

本轮没有重跑上一节公共11项目22组及Windows原生五项目的网络验收，也未新增冻结响应、比较器或远端Actions运行。未执行全仓／race。结构与解析策略未变，本轮验收聚焦版本边界、保存读回及候选语义回归；保留上一轮真实项目证据，不冒称已重新生成1.6公共验收产物。仍留在独立分支，待用户确认合并；不自动推送、发布或删除工作树。

## 2026-12-30 — P1真实原生复杂场景与两平台收尾

用户确认继续实施。在既有独立worktree scago-maven-audit-completeness／feat/maven-audit-completeness、基线ef3dc6e上补齐上一轮P1：真实BOM、classifier、profile及Linux原生命令验收。P0／P2／P3沿用前两节的实现和证据，没有重新宣称已完成其他生态或TanSpec分析SDK接入。

### 实际缺陷及整改方案

首轮Windows／Linux各九组中八组通过，只有OpenFeign命令结果partial，诊断为mvn_command_paths_unverified／mvn_command_tree_unexpected。通过既有oracleCommandRunner捕获实际选中树和详细树，确认不是仓库缺失或无效项目：core模块直接commons-io:2.16.1:test胜出，详细树另有commons-fileupload:1.5:compile→commons-io:2.11.0:compile路径。旧合并只替换版本，保留淘汰路径的compile作用域，生产候选从选中树112项变成合并树113项；既有完整性保护正确地拒绝确认该图，没有丢弃已知组件。

不采用忽略诊断、扩大探索限制、放宽候选校验或全局过滤commons-io的方案。整改在现有mavenexec双树合并边界内完成：

- 以选中树建立含classifier／type的完整身份到作用域及证据索引，作用域和路径共同约束审计资格。淘汰compile路径不能提升选中的test依赖；测试路径也不能提升选中版本。版本仲裁和淘汰版本后代剪枝沿用原规则。
- 选中树报告多个作用域时保留独立事实；详细路径能精确匹配时采用对应事实，只有单一选中作用域时才进行唯一校正。证据缺失或多值无法绑定继续partial，回退到已知选中候选及已证明直接边，不猜测路径。
- 按模块单独合并。starter／docs实际消费的commons-io:2.11.0:compile继续保留；不能因core直接使用2.16.1:test而全局删除旧版本。新增真实项目断言验证core生产视图排除2.16.1，而starter生产视图仍有2.11.0。
- 四种审计范围的双树一致性检查改用ForMatching候选入口，覆盖ProjectComponents内被消费的同身份实例；新增仅根身份被详细树错误当作依赖的拒绝回归。未新增跨引擎比较器。

首版索引要求每身份仅有一种作用域，既有TestCommandAuditPersistenceScopeAndExport的合法compile／test共享实例回归因此失败。回查选中树可报告多个路径事实后改为作用域集合，不修改或弱化原断言；此尝试不再作为兜底。新表驱动回归覆盖test胜出／同版本重复compile路径、runtime／provided／system、多作用域歧义partial，检查JSON读回、生产／直接范围及CycloneDX。原双树失败恢复、物理变体、资源边界及混合路径回归继续通过。

公开字段及schema1.6不变：本轮修复既有选中版本／作用域和partial保证，并未增加新的结果契约。命令解析策略升至scago-maven-command/v4以区分算法和指纹；静态策略不变。生产改动仅在mavenexec，不引入新业务包、依赖或另一套进程管理；tree_pair.go为337行，包内12份非测试Go文件，职责仍为命令采集及原生结果解释。

### 持续测试与真实验收

复用testdata/maven_projects原有固定提交依赖输入、清单及许可证，没有新增完整源码或公共响应快照。TestPublicCommandProjects扩展为七项目九组；每组先执行原生命令，再按实际报告的Java版本、OS name／arch／version、相同任务settings／profile独立执行静态CLI。未报告的位数、发行版、环境或文件事实保持未知。两模式共用明确POM预期，不做全量结果自动比较，不把同候选数量当成完整性证明。

| 项目／场景 | 原生与同目标静态候选数 | 关键验收 |
|---|---:|---|
| JUnit4 | 3 | 两个Hamcrest及Wrapper |
| Commons Lang | 20 | JUnit、JMH及发布版本源码消费实例 |
| HttpCore | 25 | 五模块、三个被消费项目身份及H2→core路径 |
| Jackson Databind | 30 | core／annotations2.17.2、Byte Buddy1.14.13、agent1.12.19及Wrapper |
| Commons Collections | 5 | JUnit4.12、EasyMock4.0.2及测试依赖 |
| Spring Cloud OpenFeign | 184 | 五模块、BOM、Feign13.2.1、Boot3.2.6、Netty原生classifier及共享传递路径 |
| Commons Text自动／显式激活java-11-up | 各29 | GraalVM22.3.5及js→regex |
| Commons Text显式关闭java-11-up | 28 | GraalVM22.0.0.2，激活分支版本不混入 |

两个平台均为Maven3.9.9／JDK21.0.3，Windows11／amd64／10.0及WSL Ubuntu Linux／amd64／6.18.33.2-microsoft-standard-wsl2。显式匿名Aliyun Central镜像、实时公共响应；完整矩阵未指定本地仓库，不读取主机默认settings／仓库。每平台九组原生加九组静态全部complete，共36份schema1.6完整结果及288份范围结果，分别保存读回并验证标准候选往返。命令仅执行检查目标，不运行项目构建生命周期；不承诺其他Maven／JDK或所有真实项目。

人工核查的差异：

- OpenFeign两种结果均182份外部组件存储、184个匹配候选、五图和535条关系；原生301节点、静态256节点。原生按作用域／optional及路径实例保留更多发生位置，静态按场景共享实例；节点数不同不能视为漏组件。feign-core13.2.1、Boot3.2.6、netty-resolver-dns-native-macos:osx-x86_64及netty-transport-native-epoll:linux-x86_64均按完整身份断言；core→autoconfigure→boot与starter→boot两条共享路径均存在。原生不补造原始版本表达式、排除声明或源码位置。
- Jackson原生一图、静态四图；后者仍对Guava发布POM中的两个JDK src.zip文件条件保留四种组合，未从扫描主机推断目标文件存在。两种结果均complete，关键选中版本断言通过；保留条件图差异，不直接混合原生与静态结果。
- Commons Text启用java-11-up后GraalVM系列由22.0.0.2变为22.3.5，后者发布闭包包含icu4j71.1，对应29／28候选差异。两模式均验证js→regex及生产范围只保留commons-lang3:3.14.0，测试profile差异不进入生产候选。
- HttpCore事实存储22项、匹配候选25项，差额为三个有消费实例的项目身份；OpenFeign存储182项到候选184项的差额为两个被消费项目身份，去工具后的外部存储181项与182项之差才是Wrapper。不能以Components长度代替候选数，不能将源码消费证据等同于实际部署。

实际命令（均显式GOTOOLCHAIN=go1.25.5）：

- 两平台：go test -p=1 -mod=readonly ./cmd/scago -run '^TestPublicCommandProjects$' -v -count=1 -timeout=45m。Windows585秒、Linux454秒通过；Linux同次还运行下述SDK采集。
- 最后作用域集合修订和真实生产范围断言后，两平台再定向执行go test -mod=readonly ./cmd/scago -run 'TestPublicCommandProjects/spring-cloud-openfeign$' -v -count=1 -timeout=12m，Windows121秒、Linux34秒通过。Windows完整矩阵在该修订前已通过；最终代码的全部受影响包及原失败项目再次通过，不将旧二进制当成最终代码复验。Linux该次定向运行显式复用首轮SDK捕获的只读任务仓库，未变更矩阵的公共仓库前提。
- Linux：go test -p=1 -mod=readonly ./mavenexec -run '^TestPublicOpenFeignCommandIntegration$' -v -count=1 -timeout=45m，实际SDK经mavenconfig.Prepare→mavenexec.Resolve→processkit完成原生采集，142秒通过；复用已有oracle采集器保留三次命令和双树，不维护另一套执行器。
- 两平台最终：go test -p=2 -mod=readonly ./mavenexec ./cmd/scago -count=1 -cover -timeout=120s，以及同范围go vet -mod=readonly，通过。mavenexec覆盖率87.7%，CLI为Windows85.9%／Linux86.4%。覆盖包含日常输入摘要、破坏输入、角色／范围／标准导出及命令失败保留；未执行全仓或race。

一次Linux启动脚本因嵌套shell的正则括号转义失败，未启动Go测试；改用subprocess参数数组经wsl --exec执行，保留错误日志，不将其记为解析器失败或有效验收。SDK工作区捕获仅为本次调试证据，不恢复冻结响应验收基线。

证据根目录C:/ISEC/Deving/scago-acceptance-20261230/maven-native-matrix-sdwmsf5l：windows-native-initial.log／linux-native-initial.log记录最初真实失败；linux/openfeign-sdk-2978164666保存根因双树；windows-native-final.log／linux-native-final.log及windows-final／linux-final保存矩阵结果。windows-openfeign-current.log／linux-openfeign-current.log保存最终代码复验；linux-final/openfeign-sdk-1656089883保存成功SDK双树；unit-windows-final.log／unit-linux-final.log保存最终包测试。历史原始产物和固定输入均不覆盖。

本轮完成P1补充范围并更新已有能力说明／TODO。合理的未知扩展、未定版本、动态模块及未穷尽分支仍允许partial；不能据本批验收宣称任意Maven项目均完整。没有修改TanSpec、MurphySec、OpenSCA或其模块引用，没有发布、远端CI、全生态SDK接入及漏洞数据库查询。本分支继续保留，合并／推送及工作树清理由用户后续决定。

## 2026-12-30 — P0–P2持续验收与交付检查

按用户确认范围，在原独立分支、基线7f09ae5上实施；整体分析SDK接入继续等待多生态成熟度。本轮不改解析器、公共字段、schema1.6、命令策略v4、Go最低版本或正式消费依赖。

P0根因是公共九场景只有本地主动入口，已有CI公共作业仅运行静态矩阵、原生作业仅运行合成项目。新增独立workflow_dispatch.public_native_maven，默认false，不扩大自动执行项目插件的范围；复用现有TestPublicCommandProjects及经过摘要验证的Maven准备脚本，不另建采集器或解析器。Go1.25.5、Temurin21、Windows／Linux；显式公共仓库通过ElementTree生成mirrorOf=*任务settings，避免将输入直接拼接为XML或shell代码。任务仓库保持私有，不读取主机默认配置。管道开启pipefail；always保留两模式完整结果、八范围及CycloneDX和日志14天，不上传仓库缓存。新作业未纳入SDK全工作区捕获，以免复制不必要的仓库元数据。

本地验证：actionlint v1.7.7对完整工作流语义检查通过；YAML检查确认手动开关、默认false、双平台、pipefail及always上传。提取工作流实际Python正文，在Windows／WSL Linux分别生成settings及新结果目录，检查URL的XML转义；使用这些settings及上一轮已验证的Maven3.9.9／JDK21.0.3，分别运行TestPublicCommandProjects/spring-cloud-openfeign，117秒／79秒通过。四份新完整结果及32份审计视图通过独立保存读回及标准候选往返。七项目九场景的完整两平台结果沿用上一节证据，本轮没有重新运行全部九组，也没有将局部复验冒充远端CI成功。远端Actions实跑须在后续授权推送后进行。

P1复用scripts/test_sdk_consumers.py，临时Go workspace显式组合当前scago、OpenSCA 51c6672、MurphySec 79bfc85，只运行共享契约及原SDK输出相关包；不修改go.mod／go.sum或解析器，不在仓库写go.work。Windows实际Go1.25.5下，scago八包、OpenSCA四包、MurphySec四包测试及vet全部通过，生产依赖无反向引擎导入。scago覆盖率：inventory88.1%、sbom90.1%、npmsource90.4%、mavenrepo87.4%、mavenconfig85.6%、mavenexec87.7%、maven93.8%、CLI85.9%。旧引擎低覆盖率如OpenSCA格式34.2%、Murphy pnpm25.3%如实保留，不据此次联验声称旧包覆盖充分。

P2更新当前README、Maven启动验收说明及TODO首页；将早期“不实现本地仓库／settings”与当前已完成能力区分，保留历史记录而不批量重写。公共数据结构与Maven能力独立于整体多生态分析SDK成熟度；正式依赖固定、发布、TanSpec接入继续暂缓。27项验收脚本回归及git diff --check通过，未执行全仓或race；依赖输入、许可证、旧引擎源码和历史原始产物保持不变。

证据位于C:/ISEC/Deving/scago-acceptance-20261230/maven-ci-closeout-gdycabm1，consumers.log和前后快照记录Windows联验，native-windows.log／native-linux.log及对应目录记录新settings实际启动。Linux首次联验在go list阶段因proxy.golang.org连接超时失败，尚未进入测试；只对后续进程指定GOPROXY=https://goproxy.cn,direct，不改Go全局配置、模块依赖或正式脚本，保留原失败日志consumers-linux.log。

Linux备用代理联验最终成功，八个scago包、两引擎各四包测试及vet全部通过，日志consumers-linux-mirror.log。scago覆盖率除CLI86.4%外与Windows相同；旧引擎各包覆盖率也与Windows相同。最后将两消费仓HEAD、Git状态和全部跟踪文件原始SHA256与Windows联验前比较，完全相同（consumers-final.json）。Go获取旧版本.mod仅用于工作区模块图装载，不代表测试采用旧scago代码；生产依赖核查及当前schema1.6契约断言通过。一次摘要检查命令因PowerShell内嵌引号失败，未运行检查；改为UTF-8编码脚本参数后成功，不将启动错误算作验收。后续重复多行检查使用该方式，避免再次混用嵌套引号。

交付检查已完成：本轮只修改CI及已有文档，功能与共享契约均保持既定边界。合并前需用户确认，推送及新作业远端执行未获本轮授权，因此尚未执行；不将本地验证写成远端通过。

## 2026-12-30 — 全仓验收与v0.1.10发布准备

用户明确授权全量测试、验收后合并推送及发布tag，并选择v0.1.10（未采用v0.2.0建议）。README明确该补丁号不表示旧JSON契约兼容：schema1.6、最低Go1.25.5及命令策略v4保持不变。消费仓正式依赖固定和整体多生态分析SDK接入未包含在此次发布中。

在33856e9上分别使用Windows及WSL Ubuntu、实际Go1.25.5、GOWORK=off运行go test -p=2 -mod=readonly ./... -count=1 -cover -json -timeout=10m，13个包全部通过，失败数0，包含子测试的通过数分别1980／1977。全仓go vet -mod=readonly ./...和27项Python脚本回归通过。覆盖率范围为Windows83.0%至100%、Linux82.2%至100%，具体逐包数值在原始JSONL中，不将包覆盖率平均值冒充总覆盖率。未运行race，用户本轮要求的是全量测试。

普通全仓运行不配置外部环境开关：公共在线矩阵、标准Maven实际启动、原生SDK捕获和历史树／effective-pom读取用例因此跳过；它们不是失败，也不能算作本次全量执行通过。Windows链接创建不可用的用例跳过，Linux对应测试已执行。前述章节保留真实项目和SDK的独立验收；合并推送后以新CI手动作业补跑公共静态、公共原生及合成启动，再据实际远端结果发布tag。

证据C:/ISEC/Deving/scago-acceptance-20261230/scago-release-full-k6k8tt11：windows-full.jsonl／linux-full.jsonl保留全部测试事件、覆盖率及跳过记录。此次只更新发布边界文档，不修改生产解析器或消费者模块配置；不重写旧原始产物。实际合并、远端作业及tag归属以Git／Actions记录为准，不能以准备记录代替已发布证明。

### 合并及远端验收结果

按本轮明确授权，将独立分支快进合入main并推送fe12e3c；常规推送CI 52716540614成功。随后实际执行[手动CI 52716553941](https://github.com/winezer0/scago/actions/runs/52716553941)，十个作业全部成功：Windows／Linux ×最低Go1.25.5／stable四组契约检查、两组合成Maven启动、两组公共静态矩阵、两组公共原生矩阵。使用显式匿名Aliyun Central路由，未扩大默认自动执行范围，也没有通过跳过公共作业作为发布验收。

下载并核对两平台产物：公共静态每平台22份完整结果与176份范围结果；公共原生及同目标静态每平台18份完整结果与144份范围结果。共80份完整结果、640份范围结果，全部为schema1.6和complete，既有版本／关键路径及CycloneDX往返断言通过。remote-acceptance.json保存远端作业及受测提交；remote-static-*／remote-native-*保存下载产物。不据此宣称未配置的历史oracle读取或SDK捕获在本次全仓命令中执行，也不宣称任意Maven输入必定complete。

发布目标v0.1.10使用附注tag，包含schema／Go兼容边界。远端验收后补充的本段与TODO仅为文档，生产解析及测试输入与受测fe12e3c一致；最终tag对象和main归属以Git远端查询为准。整体多生态分析SDK接入、消费仓正式版本更新及漏洞查询均未实施。

## 2026-12-30 — 当前正式引擎独立采集与 Maven 差异核查

本轮在独立 test/current-engine-maven-acceptance 工作区、e13ec49（已发布 v0.1.11）上实施，不修改 Go 解析器、schema1.6、命令策略或消费者依赖。历史 frozen CLI/schema1.0 继续由原入口读取；新 capture_current_engines.py 显式绑定当前三引擎 schema1.6，复用 run_scans.run_target 的隔离执行和原始产物校验。CaptureInput 仅增加可选 schema_versions，未指定时保持历史契约。采集入口不是比较器，captured 不表示正确性或等价。

输入来自项目内 testdata/maven_projects，依赖文件集合及摘要与 manifest 全量核对；每个引擎各用源码副本、私有 HOME/缓存。目标为共同支持的 JDK17/Linux/amd64，构建关闭，显式 Aliyun Central 实时公共仓库；不读取本机 Maven 仓库、不下载完整源码、不冻结响应，也不保证三次执行看到完全相同的上游字节。二进制来自已审查的正式 OpenSCA v3.1.32、MurphySec v3.22.26，版本及 SHA256 进入报告；scago 由当前源码构建并记录摘要。

三个项目共九次有效采集，逐个检查原始清单及诊断，结果如下：

| 项目 | OpenSCA 外部事实 | MurphySec 外部事实 | scago 外部事实 | 差异原因 |
|---|---:|---:|---:|---|
| JUnit4 | 2 | 2 | 3 | 两项 Hamcrest 1.3 身份一致；scago 额外保留 io.takari:maven-wrapper:0.2.3 工具 |
| HttpCore | 22 | 22 | 22 | 22项外部 PURL/版本一致；同身份源模块的消费实例另有三个匹配候选，不能按外部存储长度过滤 |
| OpenFeign | 182 | 181 | 182 | 181项普通依赖身份一致；OpenSCA/scago额外识别 org.apache.maven.wrapper:maven-wrapper:3.2.0 |

Wrapper 原因已核对 JAR 内容与原生入口：JUnit 的 Takari JAR 只有 pom.properties，OpenSCA 的归档 Java 路径只读取 pom.xml；OpenFeign 的 Apache JAR 同时包含 pom.xml 和 pom.properties，因而 OpenSCA 可识别。MurphySec 的目录模块发现不扫描该隐藏目录里的 JAR 组件。scago 使用专门的 Wrapper 观察器保留来源与工具用途。未据此将任一引擎的工具身份都假定为普通库，未修改两旧引擎实现。

覆盖状态差异同样保留：两旧引擎的 HttpCore/OpenFeign 为 partial，相关非中性诊断来自 animal-sniffer、asciidoc、CI、graal 等目标文件/环境激活条件；scago 此目标 complete，但仍保留图中性的未知条件诊断，或延迟到管理字段实际被消费时才展开。profiles.go、management_demand.go、extension_demand.go 的影响追踪决定是否影响覆盖，不能为消除差异而强行激活条件或忽略真实缺口。各引擎图实例与来源表达不同，不宣称路径图逐项等价。

独立于引擎采集，复用已有断言运行 TestPublicTargetEnvironmentProjects/{junit4,httpcore,spring-cloud-openfeign}，每项明确／全未知两个目标，共六份完整结果及48份范围视图通过。另运行 TestPublicCommandProjects 同三项目：实际 Maven3.9.9/JDK17.0.3/Windows11 与同目标静态各三份结果全部 complete，另外48份范围视图及标准候选往返通过；关键选中版本、BOM/classifier、共享路径、scope与项目消费角色沿用原断言，未降低预期。OpenFeign原生与静态均184匹配候选，包含工具和两个被消费项目身份；这不是整个生态的等价证明。

失败尝试如实保留：首次当前采集错误地给 OpenSCA 添加不存在的 -format，进程明确退出2；检查正式 CLI 与 cmd/format/save.go 后改用已有 .inventory.json 后缀，新增回归断言不传该参数。首次原生 Go 验收的证据父目录未创建，三个用例在启动 Maven 前失败；补齐显式证据根目录后仅重跑受影响原生选择，全部通过。该次静态选择独立通过；不把首次聚合失败记录改写为成功。没有通过修改产品解析或提高限制迎合验收。

Python 定向验证：当前采集4项、原回放8项、Maven capture7项均通过。旧冻结契约保持1.0，新采集拒绝1.0，合法partial保留，已有产物拒绝覆盖。新增 .gitignore 只忽略 Python __pycache__，不删除旧验收材料。更新 README/TODO 当前发布与职责摘要：正式共享契约模块已固定；整体分析 SDK 继续等待多生态成熟度，不能以仅 Maven 完成直接接入 TanSpec。未运行新的全仓/race或Linux矩阵，没有发布新tag。

证据根目录 C:/ISEC/Deving/sca-reproducible-ak_182dh：current-engines 保留首次失败，current-engines-r2 保存九次有效采集；scago-targeted.jsonl/public-static 保留六组静态及最初原生目录失败；scago-native-final.jsonl/public-native 保存最终三原生和三同目标静态。原始输入、许可证、历史 schema1.0 产物保持不变。本分支的合并、推送和清理由用户确认后执行。


## 2026-12-31：当前引擎采集分支全量验收收口

用户已授权完成验收、合并及必要的引擎发布。Windows、Go 1.25.5、GOWORK=off，当前分支 go test -json -mod=readonly -p=2 -count=1 -cover -timeout=15m ./... 通过：13 包、1980 项通过事件（含父测试）；Python scripts 全量 31 项通过；go vet ./... 和 go mod verify 通过。17 个原生、公网或平台条件用例在常规测试中跳过，完整清单保留在验收 summary；不将这些 skip 计为通过。已完成的公共/原生命令验收继续引用既有独立证据，本分支未修改 Go 解析逻辑，不重新混写历史冻结基线或制造重复公网采集。

证据 C:/ISEC/Deving/sca-release-closeout-p5xjfgak/scago。当前改动为验收脚本与说明补强，公共结果仍为 schema 1.6；本次合并不另发 scago tag，消费方继续固定 v0.1.11。不执行整体多生态分析 SDK 接入、生产服务替换或 race 测试。


## Current-engine release alignment (2026-12-31)

MurphySec v3.22.27 is tagged from the fully tested probe-diagnostics branch. Current-engine capture defaults and current integration documentation now name v3.22.27, while OpenSCA remains v3.1.32, scago remains v0.1.11/schema1.6, and explicit version overrides remain available. Historical v3.22.26 capture records, frozen baselines and their provenance are unchanged. No scago Go parser or public contract changes are introduced; this branch requires no new scago tag. Full Python regression is rerun for the capture default change; prior full Go/vet/module verification remains applicable to unchanged Go sources.

## 2026-12-31：Maven 与两原生引擎交付收尾

按用户“先完成 Maven 和 MurphySec／OpenSCA 收尾”的指示，暂停 npm 开发。在36e3675创建独立 docs/maven-delivery-closeout 工作区，仅更新现有 TODO 和本记录。根因是多轮交付完成后，首页仍写 MurphySec v3.22.26、引用旧章节，部分已发布／已合并事项仍标待办；不重写历史验收，也不据此修改解析器、公共结构或 schema。

核对远端 main、正式 tag 解引用及发布记录：OpenSCA v3.1.32=3c3885b169fa90c72710107d91b3add0b8ebc6e9，MurphySec v3.22.27=41060425b9e6a17322efe85ba69f808b5fa79bc1；scago v0.1.11=e13ec49eb58e1a422a70361c318a9f2c33a3ce3f，36e3675相较该 tag 的全部 Go 文件、go.mod／go.sum 没有变化。TanSpec main 80f75240 已从正式模块消费这三个版本，无 replace；scago 继续承担公共数据与工具库职责，未作为独立分析 SDK 接入。

四仓已完成的全量结果继续引用 C:/ISEC/Deving/sca-release-closeout-p5xjfgak 的逐仓 summary：scago 13包／1980项、OpenSCA 34包／1099项、MurphySec 73包／1145项、TanSpec 61包／4031项通过事件（含父／子测试）。对应 vet、模块校验及正式 SDK／CLI 六阶段58项验收均通过。保留各自提交、平台、skip 清单和 seeded／cold 边界；本轮文档修订不重跑未变的 Go 全仓，不宣称已执行 race 或所有可选集成测试。

此前三项目独立静态采集使用 MurphySec v3.22.26，因此本轮另以正式 v3.22.27 补采，旧记录不覆盖。Go1.25.5、GOWORK=off 构建36e3675的 scago CLI，调用 scripts/capture_current_engines.py；显式传入两正式 CLI、环境文件和 https://maven.aliyun.com/repository/central/。目标 JDK17／Linux／amd64，执行宿主为 Windows，build=off；目标信息不是读取扫描宿主而来。每次使用输入副本、私有 HOME／仓库和实时公共响应，不新增冻结服务或完整源码依赖。九次执行全部产出合法 schema1.6，输入摘要未变。

| 项目 | OpenSCA v3.1.32 外部事实 | MurphySec v3.22.27 外部事实 | scago 外部事实 | 人工核查 |
|---|---:|---:|---:|---|
| JUnit4 | 2 | 2 | 3 | 两项 Hamcrest 1.3 一致；scago另保留 Takari Wrapper 0.2.3 |
| HttpCore | 22 | 22 | 22 | 22项普通外部 PURL／版本一致；根／消费实例及图表示继续独立 |
| OpenFeign | 182 | 181 | 182 | 181项普通外部 PURL／版本一致；OpenSCA／scago另识别 Apache Wrapper 3.2.0 |

Wrapper 差异沿用原输入及实现证据：Takari JAR仅含 pom.properties，OpenSCA归档路径读取 pom.xml；Apache Wrapper同时提供两者；MurphySec目录发现不扫描该隐藏 JAR。临时分组查看普通依赖只是解释差异，没有从输出或漏洞候选中删除工具。全部外部事实都有具体版本，但这不证明任意项目均无缺失。

JUnit三引擎采集状态 complete；HttpCore和OpenFeign两旧引擎为 partial／退出1，scago为 complete／退出0。前者分别有2项和16项覆盖相关 profile 未知诊断，涉及 animal-sniffer、graal、include-jdk-misc、JDK及目标文件；scago按已有实际字段影响追踪处理图中性条件。原始事实与诊断均保留，不将合法 partial 当采集失败，也不将 captured 当等价证明。路径和实例数不同，不据身份相同宣称图或最终漏洞结果完全一致。

本轮产物 C:/ISEC/Deving/maven-delivery-closeout-a1xu0_66/current-engines，report.json记录版本、二进制 SHA256、输入摘要、九次执行参数／退出码和输出摘要；各执行保留原始清单和日志。可持续测试输入仍位于仓库 testdata/maven_projects，脚本复用既有项目清单校验。两旧引擎各自补记原生双树／探测诊断修复和正式交付状态；本轮不修改生产代码、不另发 tag、不升级 schema，不更新已安装 CLI 或运行服务。三个文档分支等待审阅合并。

本轮定向验证：python -X utf8 -m unittest discover -s scripts -p test_capture_current_engines.py -v，4项全部通过；三个收尾工作区 git diff --check、修改文件范围及 UTF-8 检查通过。另核对 scago v0.1.11→当前main、MurphySec全量受测954d912→当前main、TanSpec全量受测377a9d71→当前main 的全部 Go文件／go.mod／go.sum 均无差异，确认引用原全量结果的适用范围；没有把文档收尾称为一次新的 Go 全量验收。

## 2026-12-31 公共结果链路实施分支

完整 Result 的来源重绑定统一在 Result.WithOrigin，同时更新 Document 和 Result 层诊断引用；schema 1.6 字段不变。

仅本地四仓 Go workspace 联调；正式模块版本、发布和 GOWORK=off 验收尚未完成。

## 2026-12-31：sca 分支 Maven 生产编排与完整环境替换

本轮按用户确认在 scago／processkit 各自的 sca 独立工作区实施，基线分别为 646e5506085c1aef0551775591a9c266aa9b3d9b／72cc7b4632bef0827b5a119fc02408d3de6a28ea。原主工作区代码不变；能力差异表按明确要求同步到原 scago/TODO 路径。暂不合并、推送、发布，也不修改或对接 TanSpec。

原问题分为两层：scago 已有静态和原生领域能力，但缺少统一执行许可、尝试与选择记录、可复用的命令资源策略；processkit 只有继承加覆盖，无法让普通变量真正缺失。将变量置空会改变 Maven profile 的激活语义，因此采用用户确认的共享进程契约增强，没有在 scago 中另建进程管理。processkit Invocation.ReplaceEnvironment 默认 false，保留既有继承；开启时由完整 map 决定子环境，Linux／macOS guardian 使用同一策略。Unix 允许空环境。

复查 Go 的 Windows os/exec 发现，未提供 SYSTEMROOT 时会自动补入宿主值。仅设置非 nil 的 Env 仍不构成完整替换。用户选择 B：processkit 严格校验，scago 提供显式基础装配。共享 ValidateEnvironment 在 Windows 替换模式要求非空 SYSTEMROOT，并拒绝大小写重复键；启动及 scago 原生预检共同调用。普通变量的缺失／空值仍有区别，默认继承兼容行为不变。必需环境错误在执行前返回，不转换成原生失败或 auto 回退。

mavenexec.PrepareEnvironment(EnvironmentOptions) 只在调用方明确调用时装配。Windows 使用显式 SystemRoot 或 GetSystemWindowsDirectory 系统 API，生成 SYSTEMROOT／WINDIR／COMSPEC；批准的绝对工具目录排在系统命令目录前。Unix 不增加隐式 PATH。函数不读取宿主 PATH／SYSTEMROOT、HOME 或 Maven settings，不创建文件、不修改进程环境。命令工作区另建 HOME 和临时目录，设置 HOME／USERPROFILE、TEMP／TMP／TMPDIR 及 JVM user.home／java.io.tmpdir；结束后清理。现有选定工具和借用资源保持调用方所有，普通用户读写权限即可，不调用提权能力。可信项目仍可执行代码，私有目录不是安全沙箱。

新增 mavenanalysis 编排层及独立 scago-maven-analysis/1 报告，统一 static／native／auto、执行许可、配置装配和每次完整 Result；默认 static，旧低层 API／旧 CLI 原生开关保持兼容。auto 对不适用目标／许可／工具选择静态；只有执行失败且没有可用原生图、组件、声明时才回退。保留原生 partial、取消和配置错误，不拼接两模式图。统一静态入口保守读取单 POM 最近的每行一个 -P／-D；未建模 JVM／运行属性及其他输入保留覆盖缺口。领域 Maven 算法和 inventory schema1.6 不升级。

原生默认仍复制源码；显式 WorkDirectory 借用调用方独占的可丢弃源码，记录摘要及复核。可选持久仓库按租户／授权／策略、路由和凭据、环境及 HOME 等输入分区；无统一镜像时再按源码快照隔离。分区和借用源码使用内核排他文件锁，取消／失败释放，进程退出自动回收；不猜测 PID 或删除锁文件，不删除调用方源码／缓存。稳定私有随机凭据盐避免热缓存的仓库别名变化。复制量、耗时和配置摘要进入独立资源记录。容量淘汰由调用平台负责，未实现 overlay／reflink。

针对性验证：Windows／Linux 的 processrunner 包测试，以及 scago 的 mavenanalysis、mavenexec、mavenconfig、internal/mavenlaunch、cmd/scago 相关包测试通过；Windows 最低 Go1.25.5 相关包测试、相关 go vet 通过。真实子进程对比完整环境，验证普通变量缺失／空值、Windows 大小写和必需变量校验、默认继承兼容。scago 验证显式装配忽略伪造宿主 PATH／SYSTEMROOT、批准目录和显式配置优先、无共享可变 map、私有目录清理及错误不回退。

Windows／Linux 真实 Maven3.9.9／JDK21 合成项目冷／热验收通过：每平台冷镜像请求539次，热运行离线零请求，借用源码及持久仓库复制字节0；项目配置和 JVM 事实生效，宿主变量未激活 profile，源码未变，完整尝试报告可读回。真实 JVM 确认带空格／反斜杠证书路径、私有 user.home／java.io.tmpdir。Linux 以 UID1000 普通用户运行，无 sudo／提权；不据此声称已使用专门的 Windows 受限账户验收。Darwin/amd64 的 processrunner 与 mavenanalysis 交叉编译通过，未做 macOS 运行时验收。没有执行全仓、race、Maven4或公共项目全集，不将未配置的可选集成测试跳过计为执行通过。

调试尝试保留边界：默认 static 原先增加选择诊断导致旧 CLI 安静输出断言失败，已改为默认静态保持安静，编排原因仍在独立报告中；processkit worktree 下原生命周期夹具的相对路径失效，使用现有 PROCESSKIT_LIFECYCLE_FIXTURE 指向同一项目内夹具，没有跳过或降低断言；首次最低 Go 调用继承了不同版本 GOROOT，属于工具配置错误，明确匹配 Go1.25.5 的 GOROOT 后通过；严格环境复查发现 SYSTEMROOT 的 Go 自动补入后才引入用户确认的 B 方案，未以空值或继承例外掩盖问题。

processkit 新 API 尚未发布。scago/go.mod 保留正式 v0.2.4，使用忽略的本地 go.work 连接相邻 processkit-sca，提供 go.work.sca.example 供审阅复现；没有 replace。依赖正式发布、模块升级和 GOWORK=off 验收完成之前，这两个分支只能共同本地验收，不能作为可独立发布的 scago 模块交付。npm 锁文件图未实施，后续能力及多生态 SDK 接入另行确认。

## 2026-12-31：合并主分支与正式依赖收口

用户确认方案 A：processkit sca 合并 main 并发布 v0.3.0；scago 固定该正式版本，关闭 workspace 覆盖完成验收后合并并清理两仓本轮 sca 工作区及分支。未对接 TanSpec，未新增 scago tag。保留历史实施与验收边界；当前说明、能力对比原表及链接改为主工作区路径，移除 go.work.sca.example。

processkit Windows／Linux processrunner 测试、Windows vet 通过；首轮因 worktree 默认共享夹具路径不存在失败，显式配置既有夹具后通过。90b7c6d 的现有 CI 自动运行三平台测试／vet 及 Linux race，全部通过：https://github.com/winezer0/processkit/actions/runs/52973459499 。

scago 从正式 tag 下载 processkit v0.3.0，无 replace，GOWORK=off 下 Windows／Linux 的 mavenanalysis、mavenexec、mavenconfig、internal/mavenlaunch、cmd/scago 五包测试通过；Windows 相关 vet、全模块构建和 go mod verify 通过。Windows 测试含 482 项测试及子测试通过事件（另有五个包通过事件），14 项可选／平台用例跳过；不将跳过计为执行通过。Linux 未配置真实 Maven，可选集成用例跳过。

Windows Maven3.9.9／JDK21 真实冷／热及项目配置／CLI 启动、JVM 私有目录验收通过；冷镜像请求539次，热运行离线零请求，源码／仓库复制字节0。首轮误选 final-junit4/native/seed（181文件）导致缺少检查插件闭包、无依赖树；改用既有 frozen-dualtree-final/seed（605文件）后完整定向验收通过，未改生产代码、超时或断言。此处验证的是显式快照／本地镜像，不是新的公网冷仓库验收。未新增 scago 全仓测试或 race、Maven4及公共项目全集验收。

原主工作区同名未跟踪对比表及联调 go.work 已保存在 C:/ISEC/Deving/sca-merge-closeout-eqr45ul3；原对比表与 b283591 的提交内容相同。后续仅删除已合并、干净的本轮 worktree，再用 git branch -d 清理 sca，不删除验收产物、标签或其他仓库分支。

## 2026-12-31：sca-npm 独立分支的 v2／v3 静态锁图

基线 main 96e506ee04fa5d21c5fc5f0c6a46fb0d7b1ef955；工作区
C:/ISEC/Deving/worktrees/scago-npm，分支 sca-npm。按已确认 P0–P3 实施，
不改两个外部引擎，不对接 TanSpec，不合并／发布，不实现 v1／无锁／安装／pnpm／Yarn。

新包 npmlock 的职责是读取显式 fs.FS 快照及单一锁表，建立安装实例、声明和关系；
公开入口 Resolve(context.Context, fs.FS, Options) 返回完整 inventory.Result 与错误。
依赖方向 npmlock → inventory／npmsource／既有 semver，公共核心不反向导入新包，
go.mod／go.sum、schema 1.6 和 Maven／CLI 契约不变。没有复用带宿主目录读取的来源
Resolver，只复用其 npm 身份与来源判定，保持本轮锁快照边界。

v2／v3 以 packages 为准，不合并 v2 兼容树；按祖先安装路径查找，循环保留闭环边。
项目与 workspace 的消费角色分开，按 runtime／development 分别展开，不能用包级
dev 标志抹掉生产路径。optional 覆盖普通／开发声明但保留未传播记录，peer 仍独立核验；
缺失 optional／optional peer 不降低覆盖，必需项缺失则 partial，不补造安装结果。
override 只观察。冲突的推导 alias 不任取第一个真实名，身份保持未知。
未知项目根只作容器，不根据文件夹名制造 npm 可匹配身份。

读取不遍历目录、不读 .npmrc／node_modules 清单、不访问网络、不执行命令。
本地 importer 的清单可选，存在时做一致性和规则观察，不重新求值 workspace glob。
fs.FS 的符号链接约束由调用方所有，示例使用 os.Root.FS；不承诺任意自定义 FS 的
阻塞读取可由 context 强行中断。字节／包数／要求数及 JSON 深度限制统一在 Options／
读取／遍历链路；长链接按已解析后缀记忆化，避免递归及重复平方级遍历。

调试与修正：最初 matching 断言误把项目展示身份与消费组件共同计数，改为核验
ForMatching 的实际消费候选；匿名项目根不当作缺失第三方身份。共享核心会归并
同一对实例的关系，因此 optional 与 peer 保留在同一关系的两个 DeclarationIDs，
不以关系数量判定丢失声明。开发缺失依赖诊断原绑定项目节点，导致排除开发时仍保留；
改为给“尚无目标实例”的诊断标明声明作用域，已安装的身份／范围缺口仍绑定实际实例，
复用公共投影且未改 inventory。最终复查另核验 file: 声明与锁表规范目标一致；
无项目路径的记录保留未知作用域，不标为已确认 runtime。

三引擎独立采集使用各自模块编译外部 SDK 调用程序，build=off／offline，四组输入
为 v2、v3、lock-only、缺失 peer。保留全部原始输出，不以候选补齐旧引擎结果。
scago 与 MurphySec 均能发布合法 Result；scago 真实 alias 为 real@2.1.0，
MurphySec 为 legacyalias@2.1.0。OpenSCA 前三组映射后发布报 missing declaration，
只保留 unvalidated-document 作为排查产物，不能计为合法结果或绕过验证后返回；
其缺失 peer 小输入发布成功。复合图原始映射另有 workspace 清单的版本未知声明。
本轮没有定位该外部发布缺陷的全部根因，不扩大为跨仓修复。完整场景与差异解释
见 testdata/npm_projects/README.md，采集源码／产物 C:/ISEC/Deving/scago-npm-acceptance-m4c_22if。

定向验收 Windows Go1.25.5、Linux Go1.26.4（UID1000），GOWORK=off，
go test -mod=readonly ./npmlock ./inventory ./npmsource -count=1 -cover -json：
两平台各 364 项测试及子测试通过事件、零跳过，覆盖率94.2%／88.3%／90.4%；
相关 vet、Windows npmlock 构建通过。原差异表在既有 npm 行更新，并区分主分支
Maven 和本轮 npm 候选。不运行全仓、race、实际 npm 安装或公共项目全集。

### npm 限额事实保留与缺失项范围投影修正

用户复核发现两个实际缺陷：MaxRelations=1 时 build 在 drain 报错后提前返回，
尚未访问的锁记录及原始要求没有进入输出；缺失项诊断只标记 scope，DirectOnly
移除其声明 owner 后无法识别归属，仍把无关传递缺口计入 partial。修复前的 v2／v3
合成回归均能重现；原有“限额保留事实”测试仅检查 a，未证明 b／c 被保留。

采用分离解析事实与关系展开的方案，而非放大预算或补造根边。记录当前要求游标，
预算耗尽后停止目标查找和连边，保留已解析的有效锁身份、安装消费实例、未展开声明
及其 owner／原始表达式；标记未传播及 npm_lock_relation_limit。输入字节／锁记录
上限仍约束保留工作，取消仍停止后续处理。尚无核验路径的记录保持未知直接性／作用域。
已消耗预算的声明不重复，workspace 的来源根与消费角色继续分开。

缺失诊断改为绑定独立声明，不把项目 owner 当作缺失目标。inventory 依据既有 owner
语义同步投影独立声明的 scope 和路径；诊断同时有声明／节点引用时优先判断声明。
直接视图删除非项目已知依赖 owner 的要求，未知 owner／路径保守保留；根声明缺失
仍 partial，开发缺口随 ExcludeDev 消失。只修正公共投影行为，不新增 schema／公共
字段、不改变 Maven 解析逻辑或 go.mod／go.sum，不修改旧引擎或 TanSpec。

验收：Windows Go1.25.5、Linux Go1.26.4（UID1000），GOWORK=off，npmlock／
inventory／npmsource／sbom 分别 75／299／23／104 项测试及子测试通过事件，各平台
合计501项、零跳过；覆盖率分别94.1%／88.5%／90.4%／90.1%。相关 vet、npmlock／
CLI 构建通过。Maven／CLI 的 workspace 范围、Wrapper 范围、未解析声明、生产共享
后代和工具格式投影定向回归通过。新增检查覆盖限额前后正常图、孤立记录队列、
workspace 消费身份、必需／optional／peer 缺失、生产开发共享路径、八种范围、
WithOrigin 重绑定、两层诊断与 JSON 回读；原始 Result 不被视图修改。

用户真实项目由本机 Git 获取，干净快照 268c45a4761b6f1c4f8c7c2edf7c5295b5d1aa94，
221个跟踪文件、v3 锁表568条。原始输入及旧引擎采集仅留在独立验收目录，未提交源码、
清单或私有地址。两平台复验常规结果仍为510匹配候选、568实例、800关系、801声明，
与修复前的身份集合及安装路径关系完全一致；MaxRelations=1 仍保留上述全部身份和
声明，仅建立1关系且返回 ErrLimit／partial，修复前仅保留1候选。直接视图保持
complete、33候选／34实例／42关系；16个完整／限额范围 JSON 和两次来源重绑定通过。
真实项目完整结果原有范围未核验等覆盖缺口仍为 partial，不以修复消除合理告警。

调试记录：新增共享契约测试最初缺少 OriginalRef，WithOrigin 后实例身份碰撞；
补齐各实例原生引用后，另排除了夹具自身无路径实例产生的额外未知直接性告警，
并为两层诊断设置不同代码以避免公共去重。未修改生产身份规则或降低投影断言。
当前仍为 sca-npm 独立分支；不合并、推送、发布，不执行全仓／race 或 npm 安装。

### npm P0／P1：声明归属专项与持续快照验收

在1b08b84的干净 sca-npm 工作区继续用户已确认的P0／P1；不进入合并、v1或无锁能力。
核查并通过新增用例复现三处遗漏：清单一致性比较先应用optional优先级，导致被覆盖
原始要求变化漏报；共享安装目标同时直接／传递可达时，传递范围诊断因目标仍在而
残留；bundled覆盖缺口在读表阶段无实例归属，传递目标移除后仍残留。

声明读取分为原始要求与生效展开，清单比较使用原始要求；待来源摘要和项目节点建立
后再绑定清单观察，新增／改变／删除项均保留比较证据及声明scope。身份变化仍绑定
项目根，清单要求不改变锁表选中版本。inventory按显式Relation.DeclarationIDs定位
父边，范围内还有独立父边则保留声明；仅在被排除父边出现的声明／诊断／决策一起
移除。DirectOnly移除已知传递父边，未知路径／未定位父边仍保守保留。bundled诊断
与身份缺口一起在实例观察阶段绑定。末轮回读检查另复现旧DeclaredVersion摘要恢复
已移除声明的问题；父边／实例过滤同步重算摘要，复用既有合并摘要规则，空声明清空
摘要，不绕过JSON规范化或修改选中版本。公共API、schema1.6、go.mod／go.sum不变。

持续验收复用Go测试入口：加入retention、direct-missing、direct-range、shadowed-manifest四组合成
最小夹具，和既有lock-graph共同在v2／v3执行同一快照断言。外部快照显式使用
SCAGO_NPM_PROJECT_ROOT，可选相对入口SCAGO_NPM_PROJECT_LOCK；未配置则明确
跳过。验收不获取仓库、不安装依赖、不落盘报告、不将私有源码或原始清单写入公共
夹具。核验候选、安装角色、原始语法集合在预算前后不丢失，不把展开路径数量当作
原始声明数量；另核验重复解析、八范围、JSON、WithOrigin及原结果不被投影修改。

Windows Go1.25.5／Linux Go1.26.4（UID1000），GOWORK=off，显式提供既有真实项目
快照：npmlock107、inventory308、npmsource23、sbom104项测试及子测试通过事件，
各平台合计542、零失败／跳过。覆盖率分别94.9%／88.8%／90.4%／90.1%；相关vet和
npmlock／CLI构建通过。Maven／CLI的workspace、Wrapper、原始声明、共享后代及
工具格式范围定向回归通过。真实完整图保持510候选／568实例／800关系；限额1仍
保留510候选、1关系并partial；直接视图complete、33候选，关系42→33，差异是9条
直接组件间的传递父边被排除，完整图未改写。原有合理partial不被消除。

本轮验证的是四包及相关消费路径，未执行scago全仓／race、npm安装器或旧引擎新一轮
验收；旧引擎合成图发布异常仍单独保留。v1、无锁、pnpm、Yarn及TanSpec接入未实施。

### npm 合并前全仓验收与交付收口

受测源码32b4020；Windows Go1.25.5、Linux Go1.26.4（UID1000），GOWORK=off，
显式提供既有真实 npm 快照，go test -mod=readonly -p=2 ./... -count=1 -timeout=10m
分别15包／2138项、15包／2135项测试及子测试通过事件，零失败。两平台go vet、
go build ./...和go mod verify通过。Windows有19项skip，涵盖未配置的Maven外部输入、
真实JVM和链接权限；Linux同样未配置可选Maven原生命令／公网／oracle输入，不将skip
算作执行通过。本次没有运行race或npm安装。Linux首次Git预检不能识别Windows
worktree指针，显式指定其Git元数据目录后继续，未修改.git或源码来绕过测试。

独立基线回读复验通过：完整图partial、510候选／568实例／800关系／801声明，身份
集合及安装路径与旧快照一致；MaxRelations=1保持510候选和801声明、1关系且partial；
直接视图complete、33候选／34实例／33关系。16范围JSON及两次来源重绑定通过。
源码、真实项目及主工作区均干净；go.mod／go.sum相对main未变。

用户批准下一步方案后先收口已验收成果，后续增强在新的独立分支实施；不发布scago
tag，不接入TanSpec，不修改旧引擎。能力对比沿用原表，历史验收范围保留。

### npm P0 收口与 P1 版本要求分类、标准格式消费验收

按用户批准的优先级先完成P0：本地main快进到739db31，旧sca-npm分支和worktree
清理，私有验收输入保留；未推送或发布。清理首次因当前命令占用旧工作目录，Git已
注销工作区但剩空目录；切换目录后仅删除核实为空的目录，未使用强制／递归删除。
后续工作在新sca-npm-hardening分支，未改公共inventory、旧引擎或TanSpec。

P1根因是要求核验仅返回bool，支持的范围不满足与无法解析的表达式被同一诊断描述，
使用方无法直接区分。先用公共入口用例复现缺少分类；正常caret／tilde／OR／hyphen／
比较组合、0.x和预发布范围均已正确，无需再写semver或override求解器。复用原核验
逻辑返回明确失败原因，原diagnostic代码与声明／实例归属保持不变；Context增加原因、
原始要求和选中版本。分类包括版本不符、表达式不支持、版本未知、身份冲突和链接
目标未核验。未知保持partial，锁选中身份不变，同名override不是已生效证据。

复用既有快照验证器，新增requirement-checks最小输入，六组在v2／v3复验；完整与
限额结果的八种视图均调用既有CycloneDX Result编码及Parse回读，核验matching PURL
集合和partial生产者声明。标准格式不声称保存所有声明、路径和决策；完整Result
JSON、来源重绑定和原结果不变仍单独验证，没有在测试里重写转换器。

Windows Go1.25.5／Linux Go1.26.4（UID1000），GOWORK=off，显式真实快照：
npmlock137、inventory308、npmsource23、sbom104，合计各572项测试及子测试通过，
零失败／跳过；覆盖率95.2%／88.8%／90.4%／90.1%；相关vet、构建及模块校验通过。
真实项目仍510候选／568实例／800关系；18项要求缺口为17项版本不符、1项latest
不支持核验，完整仍partial；限额1仍510候选，直接视图complete、33候选／33关系。
本轮不重跑全仓／race或可选Maven外部验收，引用收口前全仓时明确受测源码范围。

下一项v1尚未实施：其顶层安装记录包含提升的传递包，不能当成根的直接声明；缺少
package.json时的输入和覆盖契约须先明确。保持现有v2／v3行为，暂不扩大到无锁、
安装、pnpm／Yarn、旧引擎问题修复或TanSpec接入。

### npm v1：按选择A保留lock-only事实

继续在sca-npm-hardening，基线865df8a干净，根目录无AGENTS文件和CodeGraph索引。
用户明确选择A：v1缺少package.json时不拒绝整个分析，保留安装记录与可验证关系，
直接性及作用域未知。v1的dependencies是物理嵌套，顶层包含提升传递包，不能当根
声明；requires缺少完整peer／optional信息，不能用dev或目标optional标志反推声明。

新增v1输入转换，按受限安装记录展开为既有安装表，requires进入唯一的祖先查找／
图构建器；不复制仲裁、身份、声明、范围或SBOM实现。根清单通过共用读取器读取
一次，根要求使用manifest来源；根身份仍优先锁头，清单不改选中版本。无清单、
坏清单保留锁事实并报告根覆盖未知，坏清单另返回错误；未知requires optional为nil。
v1实例的peer／optional元数据缺口单独归属到实例，仍partial；不是完整安装器恢复。
非法v1不能借输入中的packages注入第二套图。包、字节、JSON深度、取消及关系预算
复用既有边界；到达转换包限额时保留已经受限收集的事实，不承诺保留限额外记录。

项目内legacy夹具保存同一布局的v1／v3，测试内复用版本转换得到v2，覆盖提升、
嵌套多版本、循环、生产／开发共享路径；v1与v2／v3的候选及安装关系一致，因元数据
差异不强求complete状态一致。完整／关系限额的八范围、JSON、CycloneDX及来源重绑
复用现有快照验收；另验证alias、作用域包、坏记录／清单、显式子目录读取及包限额。
有清单v1合成图为5候选／7实例／8关系；无清单5候选／6实例／5关系，所有非项目
节点直接性／scope未知，无伪造根边。原v1拒绝用例改为真正非法的null依赖表。

最终Windows Go1.25.5／Linux Go1.26.4（UID1000），GOWORK=off，显式真实v3快照：
npmlock142、inventory308、npmsource23、sbom104，共各577项通过事件，零失败／跳过；
覆盖率95.1%／88.8%／90.4%／90.1%；相关vet、构建和模块校验通过。Maven／CLI
workspace、Wrapper、原始声明、共享后代和标准格式的受控定向回归通过。真实v3仍
510候选／568实例／800关系，限额仍510候选，直接视图complete、33候选／33关系，
范围缺口仍17项版本不符和1项latest未知。公共inventory、API、schema和模块依赖未改。

未跑全仓／race或真实Maven外部环境，未验真实v1或执行npm安装。无锁、pnpm／Yarn
及完整分析SDK仍未交付；本候选留在独立分支，不合并、推送、发布或接入TanSpec。

### 2027-01-01：真实v1来源与完整性专项收口

在sca-npm-hardening继续，基线a8948f9。已检查的本地输入只有用户项目的浅克隆v3，
没有可溯源的真实v1；用户选择A，允许本机Git获取公开项目固定历史提交，不扩大
私有项目历史读取。NodeGoat v1.3和Juice Shop v9.0.0未包含所需原始npm锁表，记录为
选源未命中，没有据此生成锁文件或将其算作解析失败／验收通过。

最终输入为公开应用示例ironhack-dev-squad-127/notes-express-file-upload，固定提交
84cc05d9c6aed0269a5b32804d95af30e9a853d4，2019-04-18，原有package-lock v1。
来源、Git blob及SHA256、复现命令在testdata/npm_projects/README.md维护；输入保留于
C:/ISEC/Deving/acceptance-artifacts/express-upload-v1-8yek32t_，未进入公共夹具。
Git工作副本干净；原始blob与Windows换行转换后的工作副本分别核对，不把换行差异
当作解析改写。不执行npm安装、项目脚本、归档下载或registry请求。

专项复用既有快照验证器、范围投影和SBOM入口。新增仅用于测试的原始事实核对：
独立遍历v1嵌套记录，逐个核验安装位置、已知具体版本和requires原文；不在测试中
另写祖先查找或版本仲裁器。外部入口识别v1后，另以只读FS隐藏根清单，再执行同一
完整／限额及八范围验收。默认legacy合成用例也调用原始事实核对，避免仅外部验收
启用时才覆盖。新增元数据诊断与保留实例对应、排除开发路径、已知空图及未知根空图
的覆盖断言；JSON回读不改变覆盖，未知不被误判complete。

实际输入552个安装位置、809项requires、454个包名／版本全部保留。带清单结果
partial、454候选／579实例／835关系；MaxRelations=1保留全部候选、安装事实和声明，
仅1关系且partial；直接视图partial、11候选／11关系。66个原始bundled记录对应66条
闭包未知诊断，另有578条按展开实例归属的v1元数据未知诊断；展开实例数不是原始
安装位置数，没有以重复路径数量替代原始事实核对。不存在要求核验失败诊断。

隐藏清单后partial、454候选／553实例／809关系，原始安装／requires仍全部保留；
根直接性及scope未知，没有根依赖边。DirectOnly保守保留全部454个未知路径候选及
809条关系，与有清单的11个已知直接候选不同；这是既有未知事实保留契约，不把
顶层提升记录当直接声明。本轮没有发现新的生产解析缺陷，不改解析器或公共结构。

Windows Go1.25.5／Linux Go1.26.4（UID1000），GOWORK=off，显式提供公开真实v1：
npmlock各147项测试及子测试通过事件，零失败／跳过，覆盖率94.9%，相关vet通过。
另用最终测试入口复验用户原始v3：partial、510候选／568实例／800关系；限额仍510
候选，直接视图complete、33候选／33关系。要求缺口仍17项版本不符、1项latest不支持。
测试输出保留诊断组计数；未生成新的报告文件，不变更真实快照或正式依赖。

能力差异沿用原表更新。已有全仓／四包结果仍只适用于其记载的源码阶段，本轮未执行
全仓／race、npm安装器、公共项目全集、两旧引擎新一轮对比或Maven外部验收；无锁、
pnpm／Yarn仍未实施。候选保留独立分支，不合并、推送、发布或对接TanSpec。

### 2027-01-01：sca-npm-hardening合并前审查与全仓验收

用户批准先审查候选、完成Windows／Linux全仓验收，再提交合并结论确认。本轮受测
源码244679d27466a6a314c8a4a37792f19c0c985220，目标main仍为739db318de1f536ef61d49cc685c18af29c82536，
main是候选祖先，可本地快进合并；主工作区原有领先origin/main的4个提交保持不动。
本轮不修改生产代码，不合并／清理，不推送、发布或对接TanSpec。

差异审查覆盖显式入口、JSON读取／限额、v1安装表转换、清单读取、祖先查找／连边、
版本要求核验、诊断归属、关系预算保留、范围投影、完整JSON及CycloneDX消费。v1只
转换输入，后续复用原图构建；分类复用原semver，未建立另一套安装器或版本求解器。
坏清单仍返回错误并保留锁事实；未知根、peer／optional及bundled闭包继续partial。
相对main的inventory、go.mod／go.sum无差异，schema1.6及调用入口签名不变。
审查未发现新的发布阻塞；已有无锁、pnpm／Yarn和整体SDK成熟度缺口继续保留。

GOWORK=off，显式启用用户真实v3快照，执行go test -mod=readonly -p=2 ./... -count=1
-json -timeout=10m：Windows Go1.25.5为15包／2178项，Linux Go1.26.4（UID1000）为
15包／2175项测试及子测试通过事件，零失败；包通过事件不重复计入测试数。
两平台go vet -mod=readonly -p=2 ./...、go build -mod=readonly -p=2 ./...、go mod verify
全部通过；Python unittest discover -s scripts -p test_*.py各31项通过。
Linux显式指定Windows worktree的Git元数据及源码目录，并复用现有模块缓存，GOPROXY=off，
未改.git、模块依赖或测试断言；没有通过临时workspace或replace替代正式模块。

Windows有19项skip，Linux有17项skip，不计为执行通过。两平台共有的未配置外部验收
包括cmd/scago的NativeCommandCLIIntegration、StandardMavenCLIStartupIntegration、
PublicAdditionalProjects、PublicCommandProjects、PublicCompletionProjects、PublicRepository、
PublicSourceProjects、PublicTargetEnvironmentProjects、PublicWorkspaceProjects、PublicRelocation；
mavenanalysis的UnifiedNativeProductionResources；mavenexec的NativeCommandIntegration、
NativeEffectivePOMOracle、ExplicitJVMOptionPaths、StandardMavenProjectConfigurationIntegration、
NativePluginTreeOracle、PublicOpenFeignCommandIntegration。以上名称均带Test前缀。
Windows另跳过internal/mavenlaunch的TestWindowsJavaArgumentsIntegration（未配置JDK），
以及cmd/scago的TestSourceLimitsAndLinkContainment（当前账户无符号链接创建权限）；
Linux相应文件系统边界测试已实际运行。未新增race、真实Maven／JVM或公网验收。

最终源码另在两平台复验公开真实v1，TestProjectSnapshotAcceptance通过：有清单454
候选／579实例／835关系，无清单454候选／553实例／809关系；552个安装位置和809项
requires均保留。MaxRelations=1仍保留全部候选和原始声明，八范围／JSON／CycloneDX
及来源重绑定通过；状态和66项bundled、578项v1元数据诊断与前轮一致。全仓中的
既有v3验收也通过。两份外部项目Git工作副本干净，主工作区未修改。

本轮只将审查及实际验收补入既有实施记录和能力表，不另生成报告。下一步推荐用户
确认后仅在本地快进合并，随后核对已合并、工作区干净及未跟踪内容，再清理本次
sca-npm-hardening工作区和分支；保留真实输入、验收目录及既有主分支提交。
发布／推送、安装器等价、旧引擎新一轮实测及TanSpec接入不包含在该合并建议中。

### 2027-01-01：用户确认A，本地合并与清理完成

合并前复查main 739db318与sca-npm-hardening d7449c21均干净，后者没有未跟踪或忽略文件；
main为候选祖先。按用户选择A，以git merge --ff-only本地快进main至d7449c21，未推送
或发布。随后核对提交已包含、工作区干净及解析后的绝对路径仅指向本次工作区，使用
git worktree remove移除C:/ISEC/Deving/worktrees/scago-npm-hardening，再用git branch -d
删除已合并分支，没有使用force或递归删除，也未处理其他分支／验收目录。

公开真实v1快照84cc05d9与用户真实v3快照268c45a4均保留在原验收目录，Git状态干净。
原主分支的4个本地提交保留。合并后同步README和原能力表的当前状态，本节记录收尾；
历史候选与验收记录不回写。仅文档发生变化，受测源码与244679d相同，复用此前两平台
全仓、vet、构建、模块校验、Python及真实v1／v3验收，不将文档检查称为新一轮测试。
未修改TanSpec、旧引擎或模块依赖，未更新已安装CLI或运行服务。

### 2027-01-01：分类历史推送与npm无锁P1候选

用户明确选择A推送三个已验收分类提交：a1f7f7a、ca3d49d、1bec240。本机Git正常
推送origin/main成功，远端96e506e→1bec240，不强制推送、不新增tag。此前重组历史
的最终文件树保持不变，旧历史备份分支保留；该推送不包含本轮后续候选。

P1基线1bec240，独立工作区C:/ISEC/Deving/worktrees/scago-npm-manifest，分支
sca-npm-manifest。根及涉及子目录未发现AGENTS规范或CodeGraph索引；遵守RTK规则。
无锁问题不是缺少版本求解器，而是清单语法不能当作已选中安装事实。采用独立显式
npmmanifest.Resolve(context.Context, fs.FS, Options)入口，返回现有inventory.Result，
不让npmlock.Resolve隐式回退，不用清单构造虚假的锁文件，不执行npm安装或源码脚本。

先通读显式读取、JSON校验、字段／声明解析、来源身份、连边与独立声明、诊断归属、
范围投影及SBOM消费链路。将npmlock既有读取／深度与重复键校验、字段模型、alias和
有序声明提取到internal/npmdata，两入口复用；锁入口继续保留自身预算累计和输入摘要。
Legacy字段仅用于内部v1转换，json忽略且由转换器赋值。公共inventory、schema1.6、
模块依赖、旧入口签名和CLI不变，依赖方向不反转。

P1仅读取指定清单，普通／开发／optional／peer四类原始要求绑定项目owner保存为独立
声明。alias分别保留声明名与版本无关的真实SubjectPURL；Optional反映清单声明，
optional优先级覆盖后原要求仍保留，override仅沿用既有规则观察。即使精确要求也不
建立依赖选中版本、安装节点或边；可读项目自身的身份独立保存为ProjectComponent。
未解析要求为partial，诊断随声明／范围投影；只剩已排除开发声明时生产视图可complete。
未探索workspace／bundled闭包另报覆盖缺口。没有依赖要求的有效空清单可complete。

输入复用16MiB和JSON深度64上限，默认200000项原始声明，选项只能调低。到达声明
预算后保留有界已处理声明，返回ErrLimit及partial，不能将其视作已完整读出所有声明；
取消在读前后和处理边界生效，自定义阻塞FS仍由调用方负责。只读显式fs.FS，不访问
.npmrc、锁文件、node_modules、归档或网络；真实FS的符号链接约束仍由os.Root.FS提供。

首轮测试复现两项验收假设错误，均未修改公共行为：空集合回读前后reflect.DeepEqual
有差异，但实际JSON字节一致，改为严格对比持久化JSON并继续Validate；现有SBOM读取器
对只有项目、无可匹配依赖的输入返回ErrNoScannableComponent，测试显式确认这一边界
并核验保留的生产者partial诊断，不制造依赖节点来使SBOM读取成功。完整声明审计仍
使用Result JSON，未宣称标准SBOM能无损保存所有独立声明。

最终Windows Go1.25.5／Linux Go1.26.4（UID1000），GOWORK=off，显式提供真实v3目录：
npmmanifest、npmlock、inventory、npmsource、sbom及internal/npmdata相关包共各593项
测试及子测试通过事件，零失败／跳过。npmmanifest覆盖率98.9%，npmlock95.7%；共享
工具自身没有独立测试文件，另以-coverpkg=./internal/npmdata对两个入口插桩，锁入口
验收覆盖共享工具92.1%、清单入口88.2%，不把默认包级0.0%误认为未被入口调用。
两平台相关vet、构建（含cmd/scago）和go mod verify通过，未引入replace或工作区覆盖。

真实v3项目清单33条原始要求全部保留，清单结果partial、0个依赖安装节点；其锁图仍
partial、510候选／568实例／800关系，限额1保留510候选，直接视图complete且33候选。
公开真实v1项目清单11条原始要求全部保留；锁入口另复验有清单454候选／579实例／
835关系、无清单454候选／553实例／809关系，552个安装位置和809项requires保留。
同一清单与锁表结果是不同观察契约，未据数量接近宣称已验证实际安装或两旧引擎等价。

本轮补齐P1，不实施node_modules读取、安装策略、pnpm／Yarn、旧引擎修改或TanSpec接入；
未运行全仓、race或Maven外部验收。候选保留独立分支，验收后待用户确认合并／清理。

### 2027-01-01：P1本地合并，停止安装目录方向

用户确认A后，复查main为P1候选祖先、两个工作区干净且候选无未跟踪／忽略输入，
以git merge --ff-only将main从1bec240快进至78e4e2b，随后安全移除P1工作区及
sca-npm-manifest分支。已有真实输入和历史备份分支保留，新增P1提交未推送。

P2随后在独立sca-npm-installed分支实验安装目录观察。用户指出Git克隆源码通常没有
node_modules，已有安装目录也可能与当前依赖文件不一致；另选择A停止此方向并保留
阶段成果。实验代码、测试及实际阶段验收保存为独立分支提交8ae2d1d，工作区干净，
未合并到main。没有通过删除代码或清理该分支丢弃成果；也不将其列为待交付能力。

当前源码扫描只以显式package.json和锁文件为主：npmlock读取package-lock v1／v2／v3
中的具体身份及依赖关系，不能证明磁盘实际安装；npmmanifest读取无锁清单的原始要求，
无法确定的选中版本保持未知，不制造安装图。不读取安装目录、不执行安装或生成锁文件。
pnpm／Yarn锁仍未实现，TanSpec独立分析SDK接入仍等待后续确认。本次在原能力表更新
无锁行及优化结论，没有新增对比表或将历史验收改写为当前全仓结果。

在main 78e4e2b的生产代码上重新定向验证：Windows Go1.25.5、Linux Go1.26.4（UID1000），
GOWORK=off，清单声明／空图／开发范围／读取预算、关系限额事实保留、缺失声明范围投影，
加上显式真实v3输入共各28项测试及子测试通过；真实v1清单与锁入口另各2项通过。
每平台合计30项通过，零失败／跳过。真实清单33／11条原始要求全部保留且依赖安装节点
为0；v3完整图仍510候选／568实例／800关系，限额1仍510候选，直接视图complete且33候选。
v1有清单454候选／579实例／835关系，无清单454候选／553实例／809关系，未知仍partial。
本次main仅修改文档，生产Go文件及go.mod／go.sum相对78e4e2b无差异，未运行全仓／race。
新增文档提交仍只在本地，不推送、不发布、不修改其他引擎或TanSpec。

### 2027-01-01：P0四提交推送，npm源码项目发现候选

用户选择A后，审查并正常推送0de606d、c3b2504、78e4e2b、9d2e6f3四个已合并提交，
origin/main从1bec240快进至9d2e6f3，不强制推送、不新增tag。后续新增提交仍先不推送。
本轮从干净main 9d2e6f3创建独立sca-npm-source及对应worktree，代码提交06d5e35；
暂停的sca-npm-installed 8ae2d1d及历史备份保持不变，不借用实验中的npmgraph重构。
根及涉及目录没有AGENTS.md／AGENTS.common.md或CodeGraph索引，命令使用RTK代理。

问题与选择：已有npmlock表达锁内workspace/link，npmmanifest仅读显式一份文件，
不能自行覆盖克隆源码中的多个项目。先只展开根workspace会漏掉未由根声明引用的
前后端项目。按用户要求只读核对OpenSCA 78c11d3的walk／javascript目录分组与
npmProjectRoot，以及MurphySec 9d48de5的递归inspector／祖先workspace过滤／根锁
importer读取：两者均有独立嵌套项目发现，无锁和成员选择策略不同。未修改或重跑
它们，不能以这次源码核对声称解析等价。用户明确选择调整后的A：在显式快照根内
有界发现，再区分独立项目与workspace成员；不读node_modules、不安装、不改CLI。

新增npmworkspace.Resolve(ctx, fs.FS, Options{Root: ...})仅负责发现与组合：
先发现候选并记录workspace声明owner，再逐项目复用npmlock或npmmanifest，最后
用现有inventory.Merge、WithOrigin、NewResult和Analysis发布。依赖单向，不另建
版本求解、锁图、声明转换或范围投影；schema1.6、go.mod／go.sum及CLI保持不变。
npmlock仅导出已有安装路径Context键常量，避免组合层复制隐含字段字符串；
npmmanifest给未探索字段诊断补上Context标识，组合层只解除已完成的workspace发现
缺口，bundled和未解析版本缺口不解除，单文件入口仍不发现其他输入。

发现使用有界分批ReadDirFile，跳过VCS和node_modules，逐段核验显式子根，不跟随
链接或读取特殊候选文件；普通嵌套目录不因未被workspace匹配就被排除。发现项、
输入个数、目录深度、总字节和workspace比较都有可调低的默认上限，模式另有长度／
段数限制及动态规划匹配。支持数组、packages对象和分段*／?／字符类／**；不支持
的模式或其他对象字段、零匹配明确partial，不通过近似匹配制造本地依赖边。
原始字节按发现白名单只读一次并缓存，读取或关闭失败也计费；原解析器继续负责
有界读、JSON重复键／深度校验与清理，未复制一套读取生命周期。

同目录选npm-shrinkwrap优先、再package-lock，没有npm锁才观察清单；坏锁明确失败，
同目录清单仍记录为其输入，不隐式替换成“成功的清单解析”。只有无执行错误的锁图
确实有对应项目importer，才避免成员清单重复解析。根锁缺失、失败或未包含成员时，
成员清单仍独立保留；缺失锁覆盖另报诊断。成员自己的锁仍独立解析，同一清单可有
父锁和自己的锁两种选择，Analysis分别保存，绝不跨入口串图。pnpm／Yarn候选即使
与npm锁共存也标记未支持，保留已解析npm事实，不宣称已确定包管理器或锁等价。
仅清单不能证明选中版本；源码发现也不读取HOME、.npmrc、安装树、归档或网络。

共享库存有图发布容量上限：组合按项目保守计数、原子接纳，超额项目failed并保存
路径／摘要和错误，已接纳项目不被抹掉。不声称发布被拒项目的超额候选图。
容量专项用现有NewResult建立一个合法满容量输入，再核验额外接纳不会使已成功图
消失或总结果失效；不是通过暗中截边绕过公共校验。

调试中直接改写聚合Document.Origin导致图的执行来源与外壳不一致，契约校验已拒绝；
最终复用WithOrigin同步重绑图、节点、关系、声明及两层诊断，而非放宽校验。来源键
使用组合分析器，Merge的项目路径键不会被误报为引擎ID。JSON回读按持久化字节核验，
不把nil／空集合的内存差别当作内容丢失，也不降低公共来源／引用校验。

验收：GOWORK=off、无replace，Windows Go1.25.5及Linux Go1.26.4（UID1000），执行
go test -mod=readonly -count=1 -json -cover -timeout=5m ./npmworkspace ./npmmanifest
./npmlock ./internal/npmdata ./inventory ./npmsource ./sbom，分别645／646项测试及
子测试通过，零失败；包通过事件不重复计入。最后增加容量专项后对npmworkspace全包
重新运行，两平台分别53／54项通过，覆盖率92.6%。Windows真实符号链接用例因创建
权限跳过1项，不计为通过；Linux以非root实际运行通过，模拟FS链接用例两平台均验。
其余相关包覆盖率：npmmanifest98.9%、npmlock95.7%、inventory88.8%、npmsource90.4%、
sbom90.1%。internal/npmdata没有独立测试文件，默认包级显示0.0%，通过原解析入口复用；
本轮不以默认包级数值宣称共享工具自身未被执行或达到未测的阈值。

两平台相关go vet、npmworkspace／npmmanifest／npmlock及cmd/scago构建、go mod verify
均通过。单锁入口行为与现有Maven CLI未变化；构建不替代真实命令运行。新能力覆盖
无根清单、多个独立入口、支持与未支持模式、锁成员及双重选择、坏锁／坏清单、其他
包管理器锁、发现／比较／字节限额、失败关闭计费、取消、路径与链接、独立图隔离、
Result来源重绑定／JSON回读以及八种范围投影。

复用testdata/npm_projects/lock-graph三文件夹具，与原锁入口的身份、实例、关系、
声明和八种范围状态一致；没有另复制一套锁图测试数据。已有真实v3 268c45a4和公开
真实v1 84cc05d9均显式传入，源码发现输入2项／独立项目1项，v3仍partial、510候选／
568实例／800关系，v1仍partial、454／579／835，两平台与单锁入口对齐。原锁／清单
真实v1专项也通过，原始552安装位置、809requires及11条根要求保留。输入保留在原
验收目录，不复制私有源码进公共夹具；不将单项目对照称为真实monorepo验收。

当前仅分类提交本地候选并更新原能力表、README及本记录；没有修改主分支、原引擎、
TanSpec或服务，没有新推送／tag／发布。未运行全仓、race、npm安装器等价、真实
monorepo或旧引擎新一轮采集；复杂workspace模式、pnpm／Yarn继续是明确边界。
等待后续确认再合并与清理本次工作区，原暂停实验及真实输入继续保留。

### 2027-01-01：方案 C，源码入口默认选择已有安装事实

用户重新核对两个旧引擎后选择方案C：源码发现默认读取已有node_modules，但同项目
优先npm锁，无锁且无安装目录时仍保留清单声明。不把此项等同于启用build，不执行
安装、脚本、网络或宿主配置发现；不修改Maven CLI、公共schema、模块依赖或TanSpec。
继续使用干净的sca-npm-source独立工作区，保留06d5e35／87af1a1源码发现成果。
main仍为9d2e6f3，原sca-npm-installed 8ae2d1d及历史备份保持不变，不新增推送或tag。

依据及方案取舍：OpenSCA 78c11d3的javascript/sca.go会在发现阶段收集实际安装清单，
解析时优先锁；npm.go的无锁路径从安装或已扫描的同名项目取得事实，否则保留未知
声明。MurphySec 9d48de5默认忽略node_modules，锁内祖先查找不等于磁盘读取，允许
build时才可能生成锁。此前OpenSCA清单／安装声明定向用例通过；本轮依据这些固定
源码核对，不修改或重新运行旧引擎，也不据此认定图等价。只加独立安装入口无法满足
默认源码扫描选择，直接把安装清单送入通用源码遍历又会误生成独立项目。因此复用
原安装观察器，由编排层选择来源并共用限额，不复制另一套npm图或安装器。

分类代码提交：3d76d7f将原锁图实现提取到internal/npmgraph，并复用原实验中的
npminstalled、安装读取及测试；保留npmlock API／错误值／ContextInstallPath和读取边界。
7acb86c接通npmworkspace默认来源选择。锁与安装共用身份、要求核验、祖先查找、
optional／peer、共享路径、循环、声明、诊断投影及已知事实保留；两适配器分别发布
来源证据，安装版本标记installed_manifest，不制造锁记录或把范围当成选中版本。

来源顺序为npm-shrinkwrap、package-lock、已有安装、清单。同目录坏锁明确失败，
不会用安装或清单伪装为成功；锁排除的安装目录记录InputExcluded及npm_lock_precedence，
不打开其内容。锁确实覆盖的成员仍按既有规则归入锁图；其他项目不被失败入口抹掉。
安装目录只作为一个候选根，不将包清单作为独立源码项目；没有根清单的安装树仍可
保留事实并报告未知范围。安装缺项／坏项保留声明或覆盖缺口，孤立安装不制造根边。
工作区发现不据此宣称安装完整，其他包管理器锁继续明确未支持。

复用中处理两个边界：fs.Sub可能丢失ReadLinkFS能力，因此子根装配显式保留Lstat／
ReadLink接口，链接目标仍相对选定快照；安装解析逐段拒绝绝对／越界目标，保留断链、
环及无法核验路径的缺口。原安装实验只在成功读取后扣字节，关闭失败可能绕过总量；
现在提取既有源码字节计量器到npmdata.BudgetFS，安装与源码均按实际读取计费。
源码文件仍受发现白名单约束；安装读取仅在安装适配器完成路径核验后使用共享缓存。
整次字节、目录项／路径检查预算不按项目重置，目录名称、链接文本也计费。原安装
适配器的独立限额仍有效；安装根摘要及聚合指纹涵盖目录、链接、清单和观察缺口。

验证过程：首轮来源优先级测试误用名称／要求与锁不一致的清单，原一致性校验正确
报告partial；改用相互一致、仅磁盘版本不同的控制输入，生产校验未放宽。聚合来源
继续复用WithOrigin，来源及引用校验不变。新增用例覆盖锁／安装版本冲突、坏锁不
回退且不读安装目录、正常安装、无安装清单、混合独立项目、无根／孤立事实、内部／
越界／断链／循环链接、子根接口、预算及失败关闭计费、取消、指纹变化、JSON、
来源重绑定、八种范围及CycloneDX候选／覆盖回读；受控原生目录与显式安装入口对照。

验收：GOWORK=off、无replace。Windows Go1.25.5与Linux Go1.26.4（UID1000）执行
go test -mod=readonly -p=2 -json -count=1，范围为npmworkspace、npminstalled、npmlock、
npmmanifest、internal/npmgraph、internal/npmdata、inventory、npmsource、sbom；有测试的
8包分别675／677项测试及子测试通过事件，零失败。internal/npmdata无独立测试文件，
通过真实解析入口执行；不把包装层100%或图包自身测试覆盖率当作整个共享核心覆盖率。
Windows的TestActualFilesystemSymlink、TestNativeRelativeLinks因权限跳过，Linux两项
均实际通过，Linux无测试用例跳过。最终补齐Open元数据检查的全局计量后，受影响四包
及vet再次通过，Windows229／Linux231项通过，跳过范围相同。

两平台上述相关包及cmd/scago的vet、构建、go mod verify均通过。显式真实v3源码
仍partial、510候选／568实例／800关系；公开固定真实v1另在两平台复验，3入口专项
均通过，源码仍partial、454／579／835。与单锁入口的身份、实例／关系／声明、八范围
状态及JSON／来源重绑定断言保持一致，没有把锁输入复验当作实际安装树验收。

原能力对比表就地更新既有workspace、源码发现、嵌套安装和无锁行，新增原表没有的
实际node_modules读取／来源选择一行；“是否需要优化”继续评价相对两引擎的功能缺口。
真实安装快照、真实monorepo及npm安装器等价仍未验证；未执行全仓、race或新增
Maven原生命令验收。候选只在本地提交，等待后续确认再合并／清理，不推送、不发布、
不接入TanSpec；默认读取只针对调用方提供的稳定快照，不代表磁盘安装与锁已同步。

### 2027-01-01：补齐真实安装树与真实monorepo定向验收

按用户授权，在原sca-npm-source独立工作区、17225c8基线上继续；保留已有五个候选
提交和原安装实验分支。复用本机现有输入，不下载、不安装、不执行项目脚本。
本轮只新增npmworkspace的两份真实输入持续测试，更新既有README、输入说明及原能力表；
生产解析器、公开API、inventory schema1.6、go.mod和go.sum均未改变，不改造或接入TanSpec。

安装样本为TanSpec web的已有node_modules，清单／锁来自干净依赖输入，固定Git提交
319767214572aa4f0ac2edae5c36796df4c46185；安装目录不受Git跟踪，不能仅凭提交复原。
monorepo为公开CodeGraph固定提交aedff9ab7515656b0dc7e21e500f0a28a6c68fe5。
详细来源、路径、文件和集合SHA256见testdata/npm_projects/README.md的真实输入节，
不把第三方输入或原始结果复制到公共夹具。原项目所有权和宿主配置不变。

首轮安装验收按安装器隐藏索引建立期望值，遇到实际docx未被索引记录而失败。
这不是生产解析器漏报：索引672条包含42条磁盘缺失，另有6个实际位置没有索引。
最终改为独立枚举普通／作用域／嵌套安装清单，以真实名称和版本核对每个物理位置，
索引只作旁证；增加最小测试固定索引双向漂移，未放宽生产身份或来源判断。
该oracle不复制要求解析、祖先查找或图构建规则；此真实样本是普通目录，真实链接
布局仍待其他样本，受控链接边界测试保留。

真实安装共636个物理位置、602个匹配身份，结果792实例／1828关系；MaxRelations=1
仍保留全部位置与身份，仅发布不超过1条关系并报告partial。正常结果也合理partial：
docx缺少可核验的importer路径，@tailwindcss/oxide-wasm32-wasi的bundled闭包未知。
101项optional_absent和12项非根override忽略为独立信息，不能当作必需依赖缺失数量。
默认来源选择通过只读FS隐藏根锁后与显式npminstalled逐项对照；原始视图继续验证
锁优先，并与显式npmlock对照，不删除锁、改写输入或触发安装。

真实monorepo共17份依赖输入，四个锁项目独立保留；ui由根workspace声明并由根锁覆盖，
不会重复成为独立清单入口。另8个仓库自带的夹具清单按既有发现规则保留，总入口12个，
不能计为8个真实业务子项目。结果750匹配身份／906实例／1598关系，workspace链接
node_modules/@colbymchenry/codegraph-ui的消费路径未知，保留partial，不制造根依赖边。
每个锁项目对照单锁公开入口，核验节点、边、声明及八范围语义，身份数量不替代图核对。
两真实入口均复用已有Result验证、JSON、来源重绑定，新增八范围SBOM候选／覆盖回读、
重复解析确定性和前后输入摘要检查。安装索引与实际目录不一致，不影响已知事实保留。

GOWORK=off、无replace，运行go test -mod=readonly -p=2 -json -count=1 -timeout=5m，
范围为npmworkspace、npminstalled、npmlock、npmmanifest、internal/npmgraph、internal/npmdata、
inventory、npmsource、sbom。Windows Go1.25.5／Linux Go1.26.4（UID1000），8个有测试的
包分别678／680项测试及子测试通过事件，零失败；npmdata经解析入口运行，无独立测试文件。
Windows两项TestActualFilesystemSymlink、TestNativeRelativeLinks因权限跳过，Linux实际
通过且零测试跳过；跳过不计为通过。两平台相关go vet、构建、go mod verify通过。
Linux显式复用现有模块缓存并关闭模块网络，未替换模块或引入临时Go workspace。
Linux读取相同的Windows真实安装目录，仅证明读取协议和解析一致性，不代表Linux
原生npm安装或平台二进制可用。既有真实v3结果仍510匹配身份／568实例／800关系。

本轮未执行全仓、race、安装器等价、复杂真实workspace glob／安装链接布局或旧引擎
新一轮差异采集；不据单一样本宣称覆盖所有安装方式。两个遗留输入专项已完成，
合理覆盖缺口保留在结果中。所有成果留在独立本地候选，未合并、推送、发布或接入TanSpec。

### 2027-01-01：npmworkspace 托管目录分析入口

在 sca-npm-source 独立工作区、6ad4945 基线上按用户确认的 A 方案实施。
原 npmworkspace 已集中发现项目、处理 workspace 归属及选择锁／安装／清单，
调用方缺少的是原生目录资源托管，而不是另一份解析器或来源策略。
参照 mavenanalysis 的资源所有权划分，增加 Analyze(ctx, directory, options)，
内部 os.OpenRoot、调用原 Resolve 并关闭资源；不另建 npmanalysis 包、配置层、
返回包装或执行模式。依赖方向及 inventory.Result／schema1.6 不变。
源码核对的 OpenSCA 78c11d3、MurphySec 9d48de5 均由顶层扫描入口管理目录和任务，
各自 npm 解析仍在领域实现中；此次仅借鉴层次划分，不复制安装或宿主发现行为。

新入口显式目录不能为空，仅 Analyze 的空 Options.Root 默认 "."；Resolve 仍要求
显式相对 Root，其余四个 FS 入口及限额不变。输入选项先验证，已取消调用不打开目录。
原生目录通过 os.Root.FS 保留链接核验能力，只有本入口打开的资源由本入口关闭。
打开失败保留底层错误身份；关闭失败与原解析错误合并，保留文档、原诊断及已知事实，
重新经公共 NewResult 发布 partial／failed，不伪装 complete。关闭错误通过私有
生命周期函数受控验证，不增加全局替换点。os.OpenRoot 限制访问边界但不会复制／
冻结磁盘，调用方仍须保持输入稳定，任意阻塞 I/O 不能由 context 强行中断。

来源顺序保持 npm-shrinkwrap > package-lock > 已有 node_modules > 清单声明；
优先锁损坏时不降级到低优先锁、安装或清单选中版本。当前同项目坏锁也不会额外
发布一份纯清单声明图，清单仍作为失败入口输入保留；这项既有边界未在本轮改变。
锁有效而清单漂移／损坏、未知 workspace、安装缺项等仍按原规则保留事实和缺口，
失败项目不抹掉其他项目结果。未增加安装、联网、命令、宿主配置或 CLI 行为。

新增来源选择矩阵、子根、空路径／目录打开失败、非法根和限额、取消及关闭成功／
失败组合测试，逐项与原 Resolve 完整结果对照，核验输入字节未改变。复用原夹具、
JSON／来源重绑定／八范围验证和 SBOM 核验，不引入第二套领域预期。
外部包 ExampleAnalyze 仅用公开 API 即可执行一行目录分析；受控原生安装目录的
有效／坏元数据及越界源码链接也与托管入口对照。真实安装样本原始锁视图与新入口
一致，安装路径另由原只读屏蔽锁视图验证，未将有锁实物错误描述为无锁目录。
真实 monorepo 新入口与原完整结果一致，全部输入前后摘要不变。

验收初轮的两项测试假设已纠正：JSON 解码后 nil／空切片不能作为原始 Go 结构
逐值相等的依据，改为复用既有规范 JSON 回读验证；无匹配候选的标准 SBOM 回读
按既有 ErrEmpty／ErrNoScannableComponent 核验，不能制造版本通过检查。
两次均属新增测试预期不符合已有契约，未调整生产解析／SBOM 语义。

最终使用 GOWORK=off、无 replace、GOPROXY=off，执行 go test -mod=readonly -p=2
-cover -json -count=1 -timeout=5m；范围为 npmworkspace、npminstalled、npmlock、
npmmanifest、internal/npmgraph、internal/npmdata、inventory、npmsource、sbom。
Windows Go1.25.5／Linux Go1.26.4，8个有测试包分别703／705项测试及子测试通过，
零失败；npmworkspace 两平台覆盖率91.9%。npmdata 无独立测试，随原解析入口运行；
不以共享核心自身测试文件覆盖率代表经所有解析入口执行的覆盖率。
Windows TestActualFilesystemSymlink、TestNativeRelativeLinks 因权限跳过，Linux
两项均实际通过，零用例跳过。Windows 首次最终输出未完整收集，补跑同范围成功；
该补跑不是修正功能失败。两平台上述相关包的 go vet、构建（含 cmd/scago）及
go mod verify 通过，未改变 go.mod／go.sum。

显式真实 v3 仍510匹配身份／568实例／800关系；真实安装636位置／602身份／
792实例／1828关系；monorepo 17输入／12入口／750身份／906实例／1598关系，
合理 partial 及原因均未改变。Linux 读取同一 Windows 安装树，不代表 Linux 原生
安装或平台二进制可用。旧真实 v1 专项未因薄入口再次运行，既有验收记录保留。
本轮未执行全仓、race、安装器等价、复杂真实链接布局或旧引擎新一轮结果采集。
原能力表就地更新源码发现及实际安装行；成果仅在独立本地分支分类提交，不合并、
推送、发布或对接 TanSpec，原实验工作区及已完成成果保留。

### 2027-01-01：坏锁项目独立保留清单声明

在原 sca-npm-source 独立分支、2e7c210 基线上继续。用户确认 A：坏锁入口仍 failed，
可读 package.json 作为独立声明入口，有事实的整体为 partial；不推断依赖选中版本，
不读取被锁排除的安装树，也不选择低优先锁。此项替代上一节“坏锁仅记录清单输入”
的历史边界，不改变原锁／安装／清单领域入口、inventory schema 或模块依赖。

根因为 resolveProjects 在锁失败后仍将同目录清单标记为已覆盖，随后跳过清单入口。
修改前的四组专项实际复现：语法坏锁、未支持版本、缺根 importer、坏 shrinkwrap
均为 failed、零声明；可读清单的五条原始声明未发布。现仅在锁结果 failed、原错误
非取消／限额且清单已成功解码时，复用 npmmanifest.Resolve 解析共享缓存，创建
failed_lock_manifest_declarations 声明入口。原锁错误及 failed 项目记录完整保留，
最终继续通过原 addProject、容量检查、Merge、来源重绑定及 NewResult 发布。
已有 partial 锁结果仍保留自身事实及声明，不重复产生声明入口；无效／缺失清单、
取消、截止或限额不触发该保留路径。未知锁版本报告失败而非猜测兼容性。

同一成员已有可用父锁覆盖而自己的锁失败时，保留父锁成员和独立声明两种选择。
addProject 改为追加自身选择，避免覆盖已存在的父锁归属；没有跨项目制造依赖边。
四类依赖的原始表达式、alias、optional 遮蔽声明、来源及归属复用清单契约。
依赖不产生匹配候选，项目自身声明的版本不等于依赖安装版本；空清单可保留项目事实，
原锁失败仍使整体 partial。仅坏锁、坏清单或清单读取失败继续 failed。

新增12项测试及子测试通过事件覆盖四类坏锁、四种中断错误、实际累计字节超限、
缺失／损坏／读取失败／空清单，以及父锁和成员坏锁同时存在。断言清单物理读取
只有一次、不打开安装及低优先锁、原错误可追踪、五条原始声明保留、八范围不能
隐藏锁失败；复用已有 JSON、来源重绑定、SBOM 回读。原目录托管测试同步新的
声明与整体状态预期，仍对照 Analyze／Resolve 完整结果，不放宽坏锁或版本断言。

最终 GOWORK=off、GOPROXY=off、无 replace，执行 go test -mod=readonly -p=2 -cover
-json -count=1 -timeout=5m；范围为 npmworkspace、npminstalled、npmlock、npmmanifest、
internal/npmgraph、internal/npmdata、inventory、npmsource、sbom。Windows Go1.25.5／
Linux Go1.26.4，8个有测试包分别715／717项测试及子测试通过，零失败；共享 npmdata
通过解析入口执行，无独立测试文件。npmworkspace 两平台覆盖率92.2%。Windows
TestActualFilesystemSymlink、TestNativeRelativeLinks 因权限跳过，Linux 均实际通过，
零用例跳过。相关 vet、构建（含原 cmd/scago）及 go mod verify 均通过。
最终补充父锁节点／关系／声明与显式单锁入口逐项对照，两平台该用例再次通过；
此后仅更新文档，没有改变已验收的生产代码。

显式真实 v3 仍510身份／568实例／800关系，真实安装仍636位置／602身份／792实例／
1828关系，真实 monorepo 仍17输入／12入口／750身份／906实例／1598关系，均保留
原 partial 原因，前后摘要未变。Linux 只读相同 Windows 安装树，不代表平台安装等价。
本轮未执行全仓、race、npm 安装器或旧引擎新一轮采集；未修改 TanSpec、CLI、领域包、
schema、go.mod 或 go.sum。原能力表就地更新坏锁声明保留能力；分类提交仅留在本地
独立分支，未合并、推送或发布，原实验分支与已有成果保持。

### 2027-01-01：外部消费契约与 npm 候选审查收口

在 sca-npm-source、9d9f13d 基线上实施已确认的 P0／P1，P2 本地合并及清理仍等待
用户确认。外部包示例改为先编码完整 inventory.Result，再处理独立的扫描错误；新增
正常、坏锁和混合项目消费测试，保存到输入快照外并回读，核验原错误身份、失败项目、
全部原始声明、已知组件、来源重绑定及八种范围。坏锁不产生依赖选中版本，正常项目
不被其他项目失败抹掉；没有增加公共 API、结果类型或另一套解析器。

候选相对 main 的原44文件差异覆盖源码发现、共享图、安装观察、托管目录入口及坏锁
声明保留。核查入口、读取预算、来源选择、项目归属、图聚合、诊断和消费链路；原锁
解析迁移的 legacy／manifest／packages／read／requirements 文件除包名外一致，共享图
安装分支以 installed 区分，原锁路径保留。inventory、schema、go.mod／go.sum、Maven
生产代码和 CLI 未改变。来源顺序仍为 shrinkwrap、package-lock、已有安装、纯声明；
坏锁不读取低优先来源，声明另行保留。审查未发现下面问题以外的新增阻塞，不据此
宣称所有 npm 布局均已覆盖。

审查在 Linux 原生 FIFO 上复现真实阻塞：node_modules/a/package.json 为 FIFO 时，
Analyze 的100ms context 到期仍未返回，外围2秒保护终止测试进程；正常目录及时返回。
根因为安装路径虽完成链接核验，最终目标没有在 Open 前检查类型。受控 FS 的九组
特殊类型及链接目标检查也在修复前复现了不安全 Open。用户确认 A 后统一修改既有
路径核验：用同一次、同一预算内的 Lstat 检查最终清单为普通文件，安装表及包路径为
目录；链接解析后检查最终目标。拒绝 FIFO、socket、设备等特殊输入，沿用覆盖诊断，
保留其他已知事实；不增加元数据读取次数、进程层、宿主发现或宽松回退。

新增受控 FS 回归覆盖特殊清单、根清单、根／嵌套安装表、错误目录类型及特殊链接目标；
Linux 测试创建真实 FIFO，使用禁止 Open 的包装保证回归本身不阻塞。另外以未包装的
原生目录运行两个公开入口（Analyze、npminstalled.Resolve），正常及六类 FIFO／链接
场景共14组均及时返回，实测每组约0.43至1.18ms；异常为 partial，其他已知组件保留，
结果契约校验通过。覆盖缺口不保证返回非空 error，仍须同时检查 Result.Status 和诊断。
测试进程的外围超时仅用于安全复现，不属于产品实现；所有临时输入已自动清理。

最终 GOWORK=off、GOPROXY=off、无 replace，执行 go test -mod=readonly -p=2 -cover
-json -count=1 -timeout=5m；范围为 npmworkspace、npminstalled、npmlock、npmmanifest、
internal/npmgraph、internal/npmdata、inventory、npmsource、sbom。Windows Go1.25.5／
Linux Go1.26.4，分别729／736项测试及子测试通过事件，零失败，包级通过不重复计数。
Windows TestActualFilesystemSymlink、TestNativeRelativeLinks 因权限跳过，Linux 均
实际通过且零跳过。npmworkspace 覆盖率92.8%，npminstalled／npmlock 均100.0%；共享
核心经公开入口运行，不以自身测试文件的默认覆盖率代表所有调用覆盖率。两平台相关
go vet、构建（含 cmd/scago）及 go mod verify 均通过。

两平台额外各40项受控 Maven／CLI 对照通过，零失败／跳过，覆盖静态默认、显式命令
选择、配置优先级、非法环境、范围、JSON 和文件回读；不是新一轮真实 Maven／JVM
或公网 oracle 验收。显式真实 v3 仍510身份／568实例／800关系；安装仍636位置／602
身份／792实例／1828关系；monorepo 仍17输入／12入口／750身份／906实例／1598关系。
上述输入摘要及合理 partial 原因不变；Linux 读取同一 Windows 安装树，不能当作 Linux
原生安装验收。未运行全仓、race、安装器等价、复杂真实链接布局或旧引擎新一轮采集。

本轮更新原能力表已有安装行及既有 README，不新增重复对比表。成果分类提交在本地
候选，尚未合并、推送或发布，不修改／接入 TanSpec。暂停的安装实验、历史备份和
已有真实输入保留；复杂样本、pnpm／Yarn 等后续范围不在本轮扩大。

### 2027-01-01：本地合并交付状态整理与后续输入核对

用户确认 A 后，main 从9d2e6f3本地快进至3dcca71，合并文件树与已验收候选一致。
合并前两工作区无跟踪、未跟踪或忽略内容；安全移除 sca-npm-source 工作区及分支，
原安装实验8ae2d1d、历史备份43a8ff8、真实输入及 origin/main 9d2e6f3保持不变。
这14个提交尚未推送或发布，不接入 TanSpec，合并本身未改变受测文件树或重跑测试。

后续按已确认规划整理P0：README、两个npm入口说明及原能力表同步本地已合并状态，
历史验收记录保留当时语义，避免覆盖原始验收边界。源码与安装能力均已在本地main，
不将其称为已经发布，也不把库调用能力当作TanSpec独立分析SDK已接入。

P1输入预核只读原有验收目录：既有monorepo根workspace仅ui，且无node_modules；
原Windows安装样本有界遍历25402个目录项，完整结束，未发现符号链接或重解析点，
未跟随链接、执行安装或改写原输入。因此原真实验收不能证明复杂glob及实际安装
链接布局已覆盖。新增来源与安装器制样方式影响验收范围，需用户确认后继续；不将
既有受控FS／FIFO测试改称复杂真实项目验收，不扩大到pnpm／Yarn。

本轮仅修改上述5份既有文档，未改生产代码、测试、公共契约或模块依赖。Windows
Go1.25.5、GOWORK=off／GOPROXY=off下，外部消费正常／坏锁／混合项目及可执行示例
共5项测试及子测试通过事件，零失败／跳过；git diff --check通过。未重复全量、race
或两平台既有验收。只读核对远端main仍为9d2e6f3，当前推送可正常快进，但尚未执行。
