# Testing Strategy

Parametron Engine uses a layered, contract-driven testing strategy to guarantee
deterministic behavior across authoring, planning, execution, verification, and
record packaging.

## Core Testing Philosophy

- **Deterministic identity**: Equivalent complete contract inputs must yield
  byte-identical plans, hashes, canonical JSON, and normalized records. Native
  reference relationship keys and ordering remain stable across equivalent
  accepted relationships, including relocation and evidence reordering.
  `ReferenceRecord.Identity` remains evidence-sensitive under the shared
  `DeriveIdentity` contract: differing exact raw evidence digests can change
  record identity and bytes even when relationship keys are identical. Endpoint
  operational paths and runtime-reported working-copy digests are excluded from
  reference identity while remaining present in normalized records and raw
  evidence; accepted contract-relative native traversal coordinates remain
  identity material.
- **Contract boundary isolation**: Package boundaries (such as verification,
  record mapping, and runtime capability) are tested with unit suites using typed
  models rather than live subprocesses.
- **Fail-closed verification**: Inconsistent states, contradictory evidence, or
  malformed outputs fail deterministically with typed error classifications.
- **Controlled simulation**: Complex process lifecycles (retries, timeouts,
  process failures, and signal handling) are validated using deterministic fake
  runtimes without external CAD dependencies.
- **Complete Engine-owned contract-package proof**: Permanent tests start from
  supported CLI/project input and traverse the normal production path through an
  actual external runtime process, Engine verification, and package emission.
- **Opt-in live integration**: Real FreeCAD tests are opt-in and gated behind
  environment flags to keep default testing fast and dependency-free.

## Architectural Test Layers

```text
+-------------------------------------------------------------+
| CLI & HTTP API Integration                                  |
| (Harness routing, HTTP lifecycle, concurrency, -race)       |
+-------------------------------------------------------------+
| Engine Execution & Orchestration                            |
| (Job splitting, handoff packages, scheduler, executor)      |
+-------------------------------------------------------------+
| Verification & Normalized Records                           |
| (Contract derivation, observed comparison, record mapping)  |
+-------------------------------------------------------------+
| CAD Runtime & Adapter Contracts                             |
| (Attempt isolation, manifest projection, evidence intake)   |
+-------------------------------------------------------------+
| Authoring & Planning Core                                   |
| (Lexer, Pratt parser, AST validation, IR, plan generation)  |
+-------------------------------------------------------------+
```

### 1. Authoring and Planning

- **DSL Lexer & Parser (`internal/authoring/dsl`)**: Validates syntax, Pratt
  parselet dispatch, operator precedence, string interpolation, target-action
  and target-metadata declarations, optional metadata settings-block
  normalization, and diagnostic reporting.
- **Semantic Validation (`internal/authoring/dsl`)**: Enforces strict type
  checking, identifier resolution, enum literal constraints, profile setting
  rules, scalar target-metadata expression validation, and deterministic
  rejection of non-empty metadata settings.
- **Intermediate Representation & Planning (`internal/authoring/ir`, `internal/authoring/planner`)**:
  Validates AST-to-IR conversion, IR-to-plan generation, dependency resolution,
  topological ordering, and roundtrip codegen.
- **Capture-backed Target Identity (`internal/engine/semantic`, `internal/engine/semanticmap`, `internal/authoring/planner`)**:
  Uses the shared `internal/engine/semantic/testdata/native-target/prm.cad.json`
  fixture with distinct semantic Name, stable ID, DisplayName, and native
  selector. Tests cover internal native-reference retention and JSON exclusion,
  exact semantic lookup without native aliases, shared native routing across
  executable target actions, deterministic missing/invalid mapping rejection,
  exact selector preservation, Component linkage, and independent destinations.
  Planner tests prove equivalent plan JSON and hashes, identity changes for used
  native mappings, identity independence from DisplayName and unused mappings,
  ordering by projected runtime objects, and `keep` without a native mapping.
- **Target-Scoped Metadata Resolution (`internal/engine/semantic`, `internal/engine/semanticmap`)**:
  Resolves exact semantic targets and exact captured metadata ownership,
  validates writable and observable capability, maps captured `valueType` plus
  native type to `string`, `boolean`, `number`, or `integer`, resolves native
  owner and property identity, and rejects unsupported or invalid cases
  deterministically. Resolved-value validation requires exact integral finite
  numbers for integer metadata.
- **Target-Scoped Metadata Planning (`internal/authoring/planner`)**: Lowers
  resolved DSL target metadata into native runtime metadata mutations carrying
  only `object`, `property`, `value`, and `valueKind`. Tests cover component and
  Feature routing to Part and Assembly buckets, `let`/`param`/constant/
  `table_cell`/ternary value evaluation, type/kind/writability/observability
  rejection, duplicate semantic and native conflict detection, canonical
  ordering independent of authoring order, and plan identity sensitivity to
  value, key, and target while remaining independent of display labels. The
  retired implicit `param` → `set_property` path is proven to emit no metadata
  mutation, and numeric parameter assignments and target actions coexist with
  metadata intent.
- **DSL Regression Gate (`testdata/dsl/stress.dsl`)**: Comprehensive regression
  suite exercising language features, math functions, conditionals, and manifest
  generation.

### 2. CAD Runtime and Adapter Contracts

- **Declared Resource Contracts (`internal/shared/projectmap`, `internal/engine/projectinput`, `internal/engine/resourcebinding`)**:
  Pure mapping/binding tests cover case-sensitive project-scoped model identity,
  canonical coordinates, aliases, deterministic inventory and failure ordering,
  conflict rejection, and copy-safe selection. Filesystem resolution and capture
  tests separately prove relocated-root binding equivalence and validation of
  unused, standalone, and zero-reference declarations, including source symlink
  containment. Relocation proof concerns the resource join, not global plan,
  job, cache, attempt, or normalized record identity.
- **Attempt Management (`internal/engine/cadruntime`)**: Validates attempt
  identity derivation, isolated layout creation (`_working/<attemptID>/`),
  atomic source model preparation, and pre-invocation output cleaning.
- **Declared Resource Staging (`internal/engine/adapter/freecad`, `internal/engine/cadruntime`)**:
  Filesystem tests prove bounded multi-resource materialization with distinct
  canonical attempt-relative coordinates, primary-source placement compatibility,
  source preservation, and retry isolation. Unsafe sources, destinations,
  ancestors, and reserved-file conflicts fail preflight in the tested cases
  before source staging or runtime invocation. Computed inventory has no
  completed materialized coordinates; prepared inventory does. Atomic staging
  is per file, not a transaction over the inventory, and containment checks do
  not establish protection against concurrent adversarial filesystem mutation.
- **Manifest & Request Materialization (`internal/engine/cadruntime`, `internal/engine/verification`, `internal/engine/adapter/freecad`)**:
  Ensures pure, deterministic projection of execution manifests, verification
  requests (`prm.verification.json`) including optional request-scoped target-state
  observation contracts (`suppression`, `visibility`, `existence`) derived from
  canonical mutation intent, reference traversal requests
  (`prm.reference-traversal-request.json`), and Engine-authored integrity
  requests (`prm.integrity-request.json`) composed from verified materialized
  baselines, published at the attempt-scoped path under the run's integrity
  root, and delivered only through the `PARAMETRON_RUNTIME_INTEGRITY_REQUEST`
  environment variable. Validates deterministic canonical
  serialization (`destination` then `object`) and schema 1.0 preservation.
  Capture-backed native-target tests carry `Body01` through the runtime manifest,
  observation request, in-memory expected state, and controlled returned evidence
  using exact `(destination, object)` correlation.
- **FreeCAD Runtime Metadata Manifest (`internal/engine/adapter/freecad`)**:
  Projects resolved native metadata mutations into the canonical schema-1.0
  `metadata` family under `partMutations` / `assemblyMutations`. Tests prove exact
  `object`, `property`, `value`, and `valueKind` projection for string, boolean,
  number, and integer values; metadata-only sections, empty-family omission, and
  planner-order preservation; and pre-write rejection of empty, whitespace-
  surrounded, or NUL selectors, unsupported or mismatched kinds, non-finite or
  non-integral numbers, and duplicate native object/property pairs. A real planner
  pipeline test proves the semantic target name differs from the native object
  selector while only the native selector reaches the runtime manifest.
- **Target-Scoped Metadata Verification (`internal/engine/verification`, `internal/engine/cadruntime`, `internal/authoring/planner`)**:
  Derives `prm.verification.json` expected metadata from authored mutation
  intent. Each expectation keeps the semantic metadata ID separate from the
  exact native owner/property identity used by the runtime manifest, and carries
  the typed value and value kind. Tests cover string, boolean, number, and
  integer expectations; pass and deterministic failure paths for missing
  observation, value mismatch, value-kind mismatch, owner/key mismatch, and
  observed values inconsistent with their declared kind; duplicate semantic and
  native expectation rejection; canonical serialization; and compatibility with
  the existing working-copy digest expectation.
- **Evidence Intake Validation (`internal/engine/cadruntime`, `internal/engine/observed`)**:
  Validates raw `prm.result.json` loading, strict artifact containment checks,
  `prm.observed.json` working copy fingerprint correlation, strict target-state
  evidence parsing and canonical serialization preserving distinct boolean evidence states (`observed`, `target_missing`, `unavailable`) and existence evidence states (`exists`, `absent`, `unavailable`) independently from mutation intent, `prm.reference-traversal.json` intake, and
  `prm.integrity-evidence.json` intake validated strictly against the
  Engine-authored integrity request: malformed digests, duplicate or unordered
  resources, evidence for unrequested coordinates, and non-observed primary
  resources are rejected, while non-observed statuses are accepted for
  secondary resources.

### 3. Verification and Normalized Records

- **Engine Verification (`internal/engine/verification`)**: Tests in-memory
  comparison of verification contracts against observed CAD state across
  parameters, metadata, references, components, and target state. Target-state
  coverage derives expected suppression, visibility, and absence state from
  canonical mutation intent; compares actual evidence using exact target
  identity; and verifies typed mismatch, missing-target, unavailable-evidence,
  and omitted-evidence classifications. It also proves malformed evidence is
  rejected before semantic comparison, requested mutation values cannot replace
  observations, and deterministic verification ordering selects the same first
  failure for equivalent inputs.
- **Record Contracts (`internal/engine/recordcontract`)**: Validates schema
  versioning, provenance structures, and identity derivation across execution,
  artifact, observation, reference, failure, and verification record families,
  including normalized target-state observation facts and target-state
  verification category and failure vocabulary within those existing families.
  Reference identity tests prove that legacy endpoint operational paths and
  runtime-reported digests do not participate in identity while remaining in the
  normalized record, and that native contract-relative fallback coordinates
  remain identity material.
- **Record Mapping (`internal/engine/recordmap`)**: Tests mapping from operational
  reports, metadata, artifacts, typed observed state, traversals, Engine
  verification results, and generic CAD runtime failure outcomes to normalized
  record structures. Target-state tests cover deterministic observation and
  verification mapping within the existing record families, stable record
  identity, and verification provenance linking the raw verification request and
  observed evidence. Observed-reference tests prove relocation and
  working-copy-digest invariance for reference identity, retention of that
  material on endpoints, semantic-reference sensitivity, and legacy duplicate
  rejection. CAD failure tests prove that runtime-specific
  interpretation occurs before the adapter-neutral `MapCADRuntimeFailure`
  boundary and that exact raw result bytes supply digest provenance. Current
  FreeCAD vocabulary maps validation failures to `validation / validation`,
  adapter availability and native observation/traversal failures to
  `adapter / adapter`, artifact export failures to `export / export`, and
  ordinary or otherwise-valid unknown failures to `runtime / runtime`. Optional
  raw-evidence path overrides keep each outcome's normalized evidence associated
  with its own package path.
- **Normalized Observed Metadata Records (`internal/engine/recordcontract`, `internal/engine/recordmap`, `internal/engine/recordemit`)**:
  Proves observed metadata flows into the existing observation record without a
  second authoritative store. Normalized metadata facts preserve the semantic
  metadata ID (`subject.id`) separately from the native owner
  (`subject.ownerId`) and native property (`subject.name`/`key`), plus the typed
  value and kind. Tests cover canonical `ownerId` serialization, owner-tied
  ordering determinism, mapping order independence, and byte-exact raw
  `prm.observed.json` preservation alongside the normalized observation record
  and record package. Record schema remains `1.0`.
- **Record Package Writer & Emission (`internal/engine/recordpackage`, `internal/engine/recordemit`)**:
  Verifies normal-run emission, deterministic package generation, manifest
  indexing, and raw evidence preservation under `raw/`. Artifact tests cover
  zero, one, and multiple records at the identity-addressed
  `records/artifacts/<identityId>/prm.artifact-record.json` path. Outcome-scoped
  emission tests cover plural observation, reference, and verification records
  at `records/outcomes/<outcomeKey>/`, plural raw evidence under
  `raw/outcomes/<outcomeKey>/`, deterministic ordering, duplicate rejection, and
  configured-result separation across distinct attempts. CAD evidence tests prove
  observation, verification, and target-state emission from typed Engine
  material; preserve exact source bytes; and reject run-root guessing. Failure
  tests cover terminal failed-outcome correlation, runtime-native precedence,
  report-derived fallback, verification-failure separation, exact-byte digest
  provenance, and deterministic repeated output. Single-outcome packages retain
  their established paths.

### 4. Scheduler, Executor, and Cache

- **Job & Handoff Packaging (`internal/engine/job`, `internal/engine/handoff`)**:
  Tests multi-product plan splitting, deterministic job IDs, and handoff package
  reconstruction.
- **Scheduler & Executor (`internal/engine/scheduler`, `internal/engine/executor`)**:
  Validates worker pool concurrency, step execution dispatch, retry state
  machines, timeout enforcement, and context cancellation. Resource-context
  tests verify scheduler snapshots, defensive copies, per-product selection,
  and complete inventory propagation into executor orchestration requests
  independently of serialized planner and handoff payloads.
- **Layered Cache (`internal/engine/cache`)**: Tests geometry, artifact, and
  metadata cache key derivation, table fingerprint sensitivity, and cache hit/skip
  logic.

### 5. HTTP API and CLI Harness

- **HTTP API (`internal/engine/api`, `cmd/parametron-engine`)**: Tests `POST /job`
  canonicalization, idempotency, submission store persistence, job lifecycle
  polling (`GET /job/{id}`), and artifact endpoints.
- **CLI Commands (`cmd/parametron`)**: Validates `validate`, `simulate`, `sweep`,
  `snapshot`, and `diff` subcommands using mock and fake execution layers.

### 6. Controlled Simulation and Integration Proof

- **Fake Runtime Proof (`scripts/cad_runtime_integration_proof.py --mode fake`)**:
  Executes end-to-end multi-attempt retry sequences, timeout handling, and
  verification failure scenarios using a deterministic mock CAD runtime.
- **Verification Boundary (`internal/engine/cadruntime`)**: Uses a fake external
  capability to prove target-state verification results and typed failures cross
  the runtime boundary as Engine verification outcomes rather than CAD-native
  runtime failures. This suite does not exercise real FreeCAD target-state
  mutation or observation.
- **Engine-owned FreeCAD Runtime Contract Package
  (`cmd/parametron/freecad_runtime_contract_package_test.go`)**: Starts above
  the runtime-contract layer with supported CLI/project input, then exercises
  planning, handoff, attempt preparation, the actual external `runtimecap`
  process boundary, canonical controlled raw evidence, Engine evidence intake
  and expected-versus-observed verification, outcome consumption, and normal
  package emission. The active mutation and observation contracts remain schema
  `1.0`, with canonical `prm.export-manifest.json`, `prm.verification.json`,
  `prm.result.json`, and `prm.observed.json` files exercised at the process
  boundary. The repository-controlled runtime participant supplies independent
  observations; it does not perform Engine verification or normalization.
  Coverage includes all supported target actions, typed verification and
  evidence failures, runtime-native failure separation, normalized record and
  raw-evidence emission, and repeatable Engine-owned identity and serialization
  surfaces. The companion `cmd/parametron/native_target_contract_test.go` reuses
  the separated capture fixture for `suppress` and `hide`, proving `Body01`
  propagation into runtime requests, returned evidence, and normalized package
  facts. This permanent proof covers the normal CLI path, not HTTP API
  target-mutation submission, and does not claim real FreeCAD-native mutation or
  observation.
- **Target-Scoped Metadata End-to-End Rehearsal (`cmd/parametron/metadata_end_to_end_test.go`)**:
  Drives captured target metadata from DSL authoring with omitted and empty
  metadata settings blocks through planning, the schema-1.0 native metadata
  manifest, the controlled external runtime, Engine expected-versus-observed
  metadata verification, and normalized record-package emission. The fixture
  deliberately separates semantic target names (`Bracket`, `Assembly`,
  `Chamfer`) from native owners (`Body01`, `Assembly01`, `Chamfer01`), and
  covers string, integer, number, and boolean metadata alongside suppression,
  hide, and delete actions plus a numeric parameter assignment. A companion
  authoring-order permutation test proves the metadata manifest family,
  expected metadata, and target-state request are order-independent. Engine
  verification intent now survives the scheduler's handoff package clone, so
  expected parameter and metadata observations reach the runtime request on the
  normal CLI path. This proof uses controlled evidence; real FreeCAD-native
  metadata mutation, observation, verification, and representative metadata
  failures are established by the opt-in complete rehearsal
  (`cmd/parametron/complete_metadata_rehearsal_test.go`).
- **Declared Resources on the Normal CLI Path (`cmd/parametron/declared_resources_test.go`)**:
  Reuses the controlled contract-package runtime participant to prove the
  project-input, CLI, scheduler, executor, orchestration, attempt, and outcome
  resource join. Success and retried runtime failure retain the complete
  inventory and completed materialized coordinates; multiple products retain
  distinct selections. Declared inventory does not depend on traversal edges
  or automatically produce reference records. This Engine proof does not
  establish FreeCAD-native recursive dependency discovery or native link
  rebinding. Resource-qualified normalization is proved separately by the
  reference mapping, contract, emission, and controlled CLI suites below.
- **Resource-qualified Reference Proof (`internal/engine/recordmap`, `internal/engine/recordcontract`, `internal/engine/recordemit`, `cmd/parametron/reference_structure_test.go`)**:
  Permanent tests cover completed finite-inventory joins, selected prepared
  source correlation, source aliases, same-name objects in different resources,
  independent property/mechanism discrimination, deterministic duplicate and
  conflict handling, native resolution, explicit unqualified targets, and
  complete/incomplete/unavailable empty traversal records. The controlled CLI
  participant returns raw evidence through the normal outcome-scoped path;
  Engine preserves exact bytes and SHA-256 provenance, with stable relationship
  keys but evidence-sensitive record identity across relocated/reordered inputs.
  A separate multi-outcome suite proves that every eligible verified outcome
  retains its own observation, reference, occurrence, fact, integrity, and raw
  evidence without arbitrary selection. These are Engine contract proofs, not
  real FreeCAD execution or proof of occurrence identity, quantities, recursive
  discovery, or automatic external mapping population.
- **Coordinated Engineering-Observation Closure
  (`cmd/parametron/coordinated_closure_rehearsal_test.go`)**: Drives two
  products over primary, aliased, and zero-reference declared resources through
  planning, attempt preparation, the controlled external runtime boundary,
  occurrence/fact sidecars, reference traversal, integrity request/evidence,
  Engine verification, and outcome-scoped package emission. Proves cross-resource
  references, declared/undeclared/unsupported targets, complete quantity rollup,
  nested fact context, unit-bearing and unavailable facts, locked source/baseline/
  result provenance, no cross-outcome aggregation, repeat-run normalized
  determinism, unsupported-version rejection, and surface isolation when
  occurrence scope is incomplete. This is the #45 closure rehearsal; it does not
  execute real FreeCAD.
- **Opt-in Real FreeCAD Integration (`scripts/cad_runtime_integration_proof.py --mode real`)**:
  Executes live CAD mutation, recompute, export, and verification against
  `parametron-freecad` and FreeCAD binaries.
- **Opt-in Real FreeCAD Evidence Acceptance
  (`cmd/parametron/real_evidence_proof_test.go`,
  `scripts/cad_runtime_integration_proof.py --mode evidence-real`)**: Requires
  a real FreeCAD 1.1.4 host and the production `parametron-freecad` launcher.
  Engine authors every occurrence, fact, and integrity request through typed
  contracts, then consumes the returned evidence through strict decoding,
  declared-resource joins, quantity rollup, normalized package emission, and
  independent persisted-result hashing. Covers complete and incomplete
  occurrence scopes, explicit unsupported/unresolved/auxiliary states, scalar
  facts, required fact failure, baseline mismatch, relocation, repeated runs,
  and multi-outcome evidence. It documents the cross-repository external-link
  layout blocker rather than substituting a fake runtime. See
  [Real FreeCAD Evidence Acceptance Proof](real-evidence-proof.md).
- **Opt-in Real FreeCAD Complete Rehearsal
  (`cmd/parametron/complete_rehearsal_test.go`,
  `complete_metadata_rehearsal_test.go`,
  `complete_drawing_rehearsal_test.go`,
  `complete_failure_rehearsal_test.go`,
  `scripts/cad_runtime_integration_proof.py --mode complete-real`)**:
  Requires a real FreeCAD 1.1.4 host and the production
  `parametron-freecad` launcher. Runs staged copies of committed real capture
  fixtures through the normal project-mode CLI path and proves canonical
  lifecycle/`let` overrides/target actions, semantic-vs-native target identity,
  metadata mutation/observation/verification and pre-runtime/real failures,
  drawing capture semantic relationships without leakage, an eight-boundary
  failure matrix with real unsafe-delete and document-open failures, exact raw
  evidence preservation, record-package emission, and repeated-run determinism.
  The dedicated wrapper builds and smoke-checks the production wrapper and
  validates the structured report before embedding it under
  `realCompleteRehearsal`. See
  [Complete Real FreeCAD Rehearsal](complete-rehearsal.md).

## Canonical Verification Commands

```bash
# Run all unit and package tests
go test ./...

# Run static analysis
go vet ./...

# Run targeted package tests
go test ./internal/authoring/dsl/...
go test ./internal/engine/semantic/... ./internal/engine/semanticmap/... ./internal/authoring/planner/...
go test ./internal/engine/verification/...
go test ./internal/engine/observed/...
go test ./internal/engine/cadruntime/...
go test ./internal/engine/recordcontract/...
go test ./internal/engine/recordmap/...
go test ./cmd/parametron/... -run 'TestContractPackage_'

# Run with race detector
go test -race ./internal/engine/cache/... ./internal/engine/api/...
```

## Related Documents

- [Local Development](local-development.md) — Build setup, environment configuration, and proof scripts.
- [Real FreeCAD Evidence Acceptance Proof](real-evidence-proof.md) — Occurrence, fact, and integrity real-host proof.
- [Complete Real FreeCAD Rehearsal](complete-rehearsal.md) — Complete rehearsal procedure, fixtures, failure matrix, and non-claims.
- [Test Matrix](../test-matrix.md) — Public test coverage matrix by package and feature area.
- [Extension Guide](extension-guide.md) — Testing guidance when adding features or adapters.
