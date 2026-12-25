# Parametron Engine Agent Guide

Cross-repository boundaries, commit messages, phase definitions, and workflow
rules are owned by the `parametron-ecosystem` skill and the canonical
[parametron-docs](https://github.com/parametron-io/parametron-docs) repository.
Read them before cross-repository work. This file covers only
repository-local `parametron-engine` rules.

## Repository scope

`parametron-engine` owns Parametron DSL parsing, validation, semantic analysis,
IR and deterministic planning, execution contracts, scheduling and caching,
runtime orchestration, adapter-neutral CAD contracts, verification decisions,
normalized records, local record packages, raw evidence preservation, and the
CLI foundation. Engine is a one-shot CLI executor, not a persistent service or
HTTP server.

Engine decides what engineering work should happen and how returned evidence is
interpreted. It does not own CAD-native document mutation, recompute, save,
export, application-specific observation, or other FreeCAD internals; those
responsibilities belong to `parametron-freecad`.

Before changing behavior, inspect the relevant source, tests, and permanent
documentation. Do not describe unsupported behavior as implemented.

## Repository boundaries

Keep Engine independent from CAD implementation details:

```text
Engine
  adapter/runtime contract
        |
        v
external runtime
        |
        v
parametron-freecad
```

Ownership rules:

* `internal/engine/adapter` contains generic Engine adapter contracts.
* `internal/engine/adapter/freecad` contains FreeCAD-specific Engine contract
  adaptation only.
* `internal/engine/cadruntime` owns Engine-side CAD runtime orchestration.
* `internal/engine/runtimecap` owns the external runtime capability boundary.
* `parametron-freecad` owns actual FreeCAD API interaction and native CAD
  execution.
* Engine owns verification and normalized interpretation of returned evidence.

Do not introduce FreeCAD Python implementation, document mutation, recompute,
save, export, FreeCAD executable discovery, or native observation logic into
Engine.

Respect package direction: generic packages must not depend on their
runtime-specific implementations merely for convenience.

Do not delete architectural foundations merely because they currently have few
or no production callers. Engine-owned authoring and IR boundaries may
intentionally exist ahead of broader integration.

Canonical descriptions of this boundary live in
[parametron-docs](https://github.com/parametron-io/parametron-docs/blob/main/docs/architecture/repo-boundaries.md),
including the
[system overview](https://github.com/parametron-io/parametron-docs/blob/main/docs/engine/architecture/system-overview.md)
and
[adapter architecture](https://github.com/parametron-io/parametron-docs/blob/main/docs/engine/adapters/README.md).

## Local environment and verification

The repository provides `flake.nix` with a default devShell containing Go,
Python, and FreeCAD. When a `flake.nix` / Nix devShell is available in the local
environment, run tests and builds inside it for determinism:

```bash
nix develop --command go test ./...
nix develop --command go vet ./...
nix develop --command go test ./internal/engine/recordmap/...
```

The underlying project-native commands remain the canonical verification
interface:

```bash
go test ./...
go vet ./...
go test ./internal/engine/recordmap/...
```

Run the narrowest relevant package tests while iterating, then the broader
suite before closure when the change can affect shared behavior.

Real external-runtime integration tests may be opt-in. Do not make real FreeCAD
availability a requirement for the default unit-test suite unless a task
explicitly changes that policy.

Failure behavior is part of the contract: invalid inputs should fail
deterministically, at the correct ownership boundary, with stable
classification where the repository defines one. Never claim determinism
without repeatable evidence.

See [testing strategy](docs/development/testing-strategy.md) for architectural
test layers and the full verification command set, and
[local development](docs/development/local-development.md) for environment
setup and proof scripts.

## Determinism

Determinism is a core Engine property.

When changing planning, identities, manifests, records, packages, cache keys, or
normalization behavior:

* inspect canonical ordering rules
* preserve deterministic serialization where defined
* consider repeated equivalent runs
* verify stable identity surfaces
* avoid dependence on map iteration order, filesystem discovery order, or other
  incidental runtime ordering

Raw runtime evidence may intentionally preserve operational timestamps, paths,
or other run-specific material. Do not confuse raw-evidence byte equality with
Engine-owned normalized determinism.

## Naming

Use explicit, descriptive names and established Parametron terminology. Prefer
clarity over brevity. Do not introduce synonyms when a canonical term already
exists.

In this repository:

* `authoring` means DSL, semantic analysis, IR, and planning inputs
* `execution` means Engine-controlled execution and orchestration
* `runtime` means an external capability invoked behind Engine contracts
* `observation` means runtime state returned as evidence
* `verification` means Engine-owned expected-versus-observed decisions
* `validation` means syntax, semantic, schema, or contract checking
* `adapter` means the Engine boundary adapting generic execution intent to a
  runtime-specific contract
* `raw evidence` means preserved runtime or operational evidence that has not
  become an Engine-normalized record
* `record` means an Engine-owned normalized representation
* `reference traversal` means the FreeCAD-owned runtime process or capability
  that discovers CAD references and emits traversal evidence
* `raw traversal evidence` means serialized raw evidence produced by reference
  traversal, currently `prm.reference-traversal.json`
* `reference record` means Engine-owned normalized reference information
  derived from accepted evidence

Do not use raw runtime evidence and normalized records interchangeably.

Use lowercase hyphenated names for multi-word documentation files. Versioned
JSON contracts should follow established repository naming and schema
conventions (`prm.<semantic-name>.json` for active Parametron-owned contracts);
do not invent parallel formats casually.

## Records and evidence

Engine owns normalized record contracts and package interpretation.

When changing record emission:

* preserve record-family ownership
* preserve deterministic identity and normalization
* preserve raw evidence rather than silently replacing it with normalized data
* keep raw and normalized package paths distinct
* do not move runtime-native semantics into normalized records without an
  explicit contract decision

Existing mapper support does not automatically imply that the same record family
is emitted by every normal-run path. Inspect actual emission wiring before
claiming support.

See the canonical
[record contracts](https://github.com/parametron-io/parametron-docs/blob/main/docs/engine/reference/record-contracts.md)
documentation in `parametron-docs` for record family definitions and package
layout.

## Compatibility and legacy surfaces

Do not preserve or expand compatibility behavior merely because tests exist for
it. First determine whether the behavior is part of the current public contract.
Likewise, do not remove an architectural boundary merely because it has few
callers.

When encountering apparently legacy code: identify current callers, inspect
tests and current documentation, determine whether the behavior is contractual,
transitional, or dead, and report ambiguity before deleting or redesigning it.
Do not reintroduce retired execution models, bridges, shims, or embedded runtime
implementations without an explicit task requiring them.

## Documentation

Public documentation describes the current implemented Engine. When source,
tests, and documentation disagree, investigate the discrepancy instead of
choosing whichever version is convenient.

Start from [the documentation map](docs/development/docs-map.md) to locate the
canonical document for a subsystem before writing new prose. For adding DSL
syntax, step types, or CAD adapters, see the
[extension guide](docs/development/extension-guide.md). Documentation commands
stay project-native; when running them locally in a Nix devShell, invoke the
underlying `go` / `python3` commands through `nix develop --command ...`.

## Agent behavior

Keep changes narrow. Do not modify unrelated files or silently expand scope.
Treat source and tests as authoritative evidence for implemented behavior, and
permanent documentation as the public contract surface. If they disagree,
investigate and report the inconsistency instead of guessing.

Do not infer that unused code is obsolete solely from caller count. Preserve
backward compatibility and versioned contracts when they are current public
contracts unless the task explicitly requires a breaking change. Do not invent
future architecture, product behavior, or roadmap commitments to fill gaps in
the current implementation.

Before finishing: review the complete diff, confirm changed paths match the
requested scope, and run relevant focused validation and broader validation when
warranted.
