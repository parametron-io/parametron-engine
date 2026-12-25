# Complete Real FreeCAD Rehearsal

This document owns the repository-local, reproducible procedure and evidence
contract for the complete Engine → FreeCAD execution rehearsal. It covers the
supported normal project-mode path from committed real FreeCAD capture fixtures
through the production `parametron-freecad` launcher, real FreeCAD 1.1.4,
Engine verification, and normal record-package emission.

The rehearsal is opt-in. Ordinary `go test ./...` and default proof-script
behavior remain free of real FreeCAD requirements.

## Ownership

Engine owns DSL authoring, validation, semantic/native resolution, deterministic
planning, runtime contracts, expected-versus-observed verification, failure
classification, normalized records, and package emission. FreeCAD owns native
document mutation, recompute, save/export, native observation, and raw runtime
evidence emission behind Engine contracts.

The rehearsal never substitutes a controlled in-process runtime for the
production launcher and never moves Engine verification decisions into FreeCAD.

## Prerequisites

- Run inside the Engine Nix environment, which provides Go and FreeCAD 1.1.4.
- Have the sibling `parametron-freecad` checkout with Git LFS fixtures fetched
  (`git lfs pull`).
- Build the production wrapper from the FreeCAD flake:

```bash
nix build --no-link --print-out-paths \
  /path/to/parametron-freecad#parametron-freecad
```

The printed store path contains `bin/parametron-freecad`.

## Canonical commands

Run the dedicated complete-real wrapper from `parametron-engine`:

```bash
nix develop --command python3 scripts/cad_runtime_integration_proof.py \
  --mode complete-real \
  --freecad-repo /path/to/parametron-freecad \
  --workspace /tmp/parametron-complete-rehearsal \
  --report /tmp/parametron-complete-rehearsal/proof-report.json
```

`--mode complete-real` requires an explicit `--freecad-repo`. It builds the
production wrapper, requires a `smoke` payload with host `freecadcmd` and
FreeCAD `1.1.4`, invokes the Go harness shown below, removes stale Engine
reports, and validates the resulting report before embedding it under
`realCompleteRehearsal` in the wrapper report. Missing prerequisites, build or
smoke failures, Go test failures, missing/malformed/failed reports, stale
reports, and determinism or provenance mismatches fail with diagnostics.

Run the Go harness directly with the production wrapper already built:

```bash
nix develop --command env \
  PARAMETRON_FREECAD_COMPLETE_REHEARSAL=1 \
  PARAMETRON_FREECAD_RUNTIME=/nix/store/.../bin/parametron-freecad \
  PARAMETRON_FREECAD_REPO=/path/to/parametron-freecad \
  PARAMETRON_FREECAD_COMPLETE_REHEARSAL_WORKSPACE=/tmp/parametron-complete-rehearsal \
  PARAMETRON_FREECAD_COMPLETE_REHEARSAL_REPORT=/tmp/parametron-complete-rehearsal/complete-rehearsal-report.json \
  go test ./cmd/parametron -run '^TestRealFreeCADCompleteRehearsal$' -count=1 -v
```

The harness writes `complete-rehearsal-report.json` with `schemaVersion: "1.0"`,
`status: "passed"` only when every scenario passed, runtime/repository/FreeCAD
provenance, and one entry per scenario with `status`, `enginePath`, and
normalized `facts`. Wrapper unit coverage and opt-in real wrapper coverage:

```bash
nix develop --command python3 -m unittest scripts.tests.test_cad_runtime_integration_proof -v

nix develop --command env PARAMETRON_RUN_FREECAD_INTEGRATION=1 \
  python3 -m unittest scripts.tests.test_cad_runtime_complete_real_proof -v
```

## Scenarios

All scenarios use fresh staged copies of committed real capture fixtures and the
normal `--project`/`--set` CLI path.

| Scenario | What it proves |
|:---------|:---------------|
| `canonical_lifecycle_complete` | `let` override changes exported parameter values and expected/observed verification while remaining absent from runtime parameter and exported `let` surfaces; all supported target actions (`suppress`, `unsuppress`, `hide`, `unhide`, `delete`, `keep`) execute through the real launcher; verification passes; repeated-run determinism holds. |
| `semantic_native_target_identity` | Semantic target names (`Enclosure`, `SacrificialMarker`) remain distinct from native owners (`MetadataBody`, `DeletionMarker`) through authoring, mutation, observation, verification, and normalized records. |
| `metadata_coexistence_complete` | Real target-scoped metadata mutation, post-mutation observation, and verification for string, boolean, number, and integer values coexist with parameter assignment and target actions; semantic metadata IDs remain distinct from native owner/property identity in normalized records. |
| `metadata_pre_runtime_validation` | Nine deterministic pre-runtime rejections: missing metadata, duplicate declaration, string-vs-number mismatch, fractional integer, captured native kind mismatch, non-writable capability, non-observable capability, duplicate native owner/property conflict, and invalid native identity. |
| `metadata_real_freecad_failures` | Real FreeCAD rejects a missing native property, unsupported `App::PropertyLength` metadata type, and read-only property write at stage `metadata`; source bytes stay unchanged and no properties are created. |
| `drawing_capture_relationships` | Zero, single-sheet, multi-sheet, and multiple-drawing real captures are accepted repeatedly; semantic drawing projections are byte-stable and capture-order independent; sheets stay ordered; embedded drawing topology is represented without paths; semantic `drw.*`/`sht.*` identities stay distinct from native page selectors and never leak into runtime, reference, integrity, or record-package surfaces. |
| `failure_rehearsal_matrix` | Eight failure boundaries map to permanent tests or rehearsal cases; pre-runtime invalid DSL and unresolved target fail before execution; real unsafe Sketch deletion fails at stage `deletion`; corrupt document open fails at stage `document_open`; all real failures protect source/attempt bytes and emit typed failure records with raw-result provenance. |

## Fixture provenance

Engine fixture copies under `testdata/projects/freecad/` are verbatim copies of
committed `parametron-freecad` fixtures. The rehearsal verifies byte-level
synchronization before consuming them and asserts committed sources stay
unchanged during execution.

| Engine fixture | FreeCAD provenance | Logical model | Source fingerprint (SHA-256) |
|:---------------|:-------------------|:--------------|:-----------------------------|
| `testdata/projects/freecad/rehearsal/canonical-lifecycle` | `tests/fixtures/canonical_lifecycle` | `cube_canonical_lifecycle_model` | `9376277c131ac3f361f05412b3a6b455f8574eabf99f1e02d1fa75d3fca82250` |
| `testdata/projects/freecad/rehearsal/metadata-coexistence` | `tests/fixtures/metadata_mutation` | `metadata_coexistence_model` | `b6a09b7f7092db0efb594026e8e6dc3eb5fff49fa78582851e2961e0e15910c0` |
| `testdata/projects/freecad/drawings/single-sheet` | `tests/fixtures/capture_drawings` (`single-page.FCStd`) | `drawing_single_sheet_model` | `a4a0a30895121eafbd53db28ab2cabaf7fbabe3d0c8c06a490b3d30222513306` |
| `testdata/projects/freecad/drawings/multi-sheet` | `tests/fixtures/capture_drawings` (`multiple-pages.FCStd`) | `drawing_multi_sheet_model` | `b8807f20ac6ac936e23a801a84f424afa9847faf20611ce4557c0ee988b1772c` |
| `testdata/projects/freecad/drawings/multiple-drawings` | `tests/fixtures/capture_drawings` (`multiple-pages.FCStd`) | `drawing_multiple_drawings_model` | `b8807f20ac6ac936e23a801a84f424afa9847faf20611ce4557c0ee988b1772c` |

The zero-drawing case uses the committed `rehearsal/canonical-lifecycle`
capture, whose `entities.drawings` is `[]`.

These inputs are governed by [fixture governance](fixture-governance.md):
regenerate or repair capture fixtures only in their owning repository and copy
them verbatim into Engine. Do not hand-edit generated capture or semantic-map
files in Engine to satisfy a test.

## Failure rehearsal matrix

The complete rehearsal validates eight failure boundaries and maps each row to
permanent tests or opt-in rehearsal cases. Every row asserts source protection
and no false success; failure packages retain only the structured failure
contract and exact raw report/result evidence.

| Boundary | Primary evidence |
|:---------|:-----------------|
| Invalid authoring or semantic input | Pre-runtime invalid DSL and metadata pre-runtime cases; break matrix and project validation tests. |
| Malformed runtime contract | Focused `cadruntime` and contract-package tests reject malformed contracts/evidence before native mutation. Engine authors the runtime contract. |
| Unresolved or invalid target | Pre-runtime unresolved target and invalid native identity; planner/semantic-map/native-target tests. |
| Unsafe target mutation | Real `unsafe_target_deletion` rehearsal: deleting a Sketch with live Body/Pad dependents fails at stage `deletion`; failure record class/stage is `runtime`; source and attempt bytes stay unchanged. |
| Metadata key/type/capability and native metadata failure | Nine pre-runtime metadata validations plus three real FreeCAD failures (missing property, unsupported type, read-only write) with source protection. |
| Document open/recompute/persistence failure | Real `document_open_failure` rehearsal on corrupted source fails at stage `document_open`; failure record class/stage is `adapter`; focused Engine and FreeCAD lifecycle tests cover recompute/persistence contracts. |
| Observation/reference evidence failure | Focused intake/verification/record tests and existing real evidence proof failure scenarios; missing or malformed evidence fails closed before semantic verification. |
| Runtime result/evidence consumption failure | Real failed runtime results are consumed into typed failure records with exact raw-result provenance; no observation or verification records are emitted for failed attempts. |

Unsafe deletion and document-open failures include `attemptID`, `attemptPath`,
`recordPackage`, and message assertions in the report. Both retain the exact
`raw/prm.report.json` and `raw/runtime/prm.result.json` bytes and expose failure
evidence digest provenance.

## Determinism and provenance guarantees

The report validator requires:

- `schemaVersion`, `status`, runtime path, FreeCAD repository path, and FreeCAD
  version provenance (`1.1.4`);
- the required seven scenarios in order, each with `status: "passed"` and
  `enginePath: "normal-cli-project"`;
- fixture source/capture/semantic-map SHA-256 digests, plan and job IDs, attempt
  path, record package path, and verification outcome for each positive scenario;
- canonical and metadata determinism: equal plan hash, job ID, result bytes,
  runtime manifest bytes, product manifest bytes, CSV bytes, observed semantics,
  verification request, and record-package layout between repeated runs;
- drawing semantic projection stability, capture-order independence, embedded
  topology, native-selector exclusion from semantic JSON, and semantic/native
  identity separation;
- failure-matrix row count, required boundary keys, source-protection and
  no-false-success flags, pre-runtime case flags, and real-failure stage/class
  expectations.

Engine-owned identities and normalized records are stable for equivalent
inputs. Operational paths, timestamps, and raw `.FCStd` archive bytes are not
claimed byte-identical across runs; persisted-result digests are checked against
each run's actual attempt source instead.

## Final phase closure audit

The phase closure audit verifies this rehearsed foundation without adding new
behavior during closure:

- full Engine unit/package tests, `go vet`, and wrapper unit tests pass;
- two complete-real wrapper runs from fresh clean workspaces pass report
  validation, required scenario checks, fixture/source hash checks, determinism
  assertions, and canonical contract filename inventories;
- repeated runs in each workspace preserve Engine-owned deterministic surfaces;
  plan/job identities may differ across relocated workspaces under the
  documented operational-path non-claim, so cross-workspace comparison uses
  normalized semantic/provenance surfaces rather than raw report bytes;
- failure artifacts preserve source and attempt bytes, emit no observation or
  verification records for failed attempts, and retain exact raw report/result
  provenance with typed stage/class values;
- output trees contain only canonical `prm.*.json` contract names with no
  deprecated, dual-read, or transitional compatibility path;
- Markdown links and code fences pass across Engine, FreeCAD, and
  `parametron-docs`, and synchronized documentation retains the explicit
  non-claims and documented blockers.

Discoveries that require behavior changes are returned to their owning task
rather than fixed in a closure audit. Phase `#27` is closed only after every
exit criterion is verified, all synchronized documentation PRs are merged, and
the user approves closure.

## Non-claims and supported boundaries

- Persisted `.FCStd` archive bytes are not byte-deterministic and are not
  compared for equality across runs.
- Drawing capture proves the FreeCAD-emitted `embedded` topology only.
  Separate-resource drawing topology, drawing layout automation, and PDF/STEP
  or other derived export semantics remain unsupported or deferred.
- Raw native reference traversal may reference native TechDraw objects; semantic
  drawing relationships (`drw.*`/`sht.*`) are asserted absent from runtime
  contracts, normalized reference records, integrity evidence, and record
  packages.
- Malformed runtime contracts and malformed observation/reference evidence are
  proven at focused Engine/adapter boundaries; they are not exercised as real
  FreeCAD failures.
- Document-open and unsafe-deletion failures are representative real failures;
  this rehearsal does not claim exhaustive real-native failure conformance.
- The documented FreeCAD executor external-link layout blocker from the
  [evidence acceptance proof](real-evidence-proof.md) remains unchanged.
