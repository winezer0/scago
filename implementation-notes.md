# Implementation notes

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
