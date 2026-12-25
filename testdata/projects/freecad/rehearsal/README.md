# Real FreeCAD rehearsal capture fixtures

These project fixtures are verbatim snapshots of real FreeCAD capture projects
and sources from the sibling `parametron-freecad` repository. They are
consumed by explicit Engine capture-ingestion and semantic-projection tests.

`*.FCStd` files are tracked through Git LFS. Fetch the objects with
`git lfs pull` before running tests; a pointer file is not a usable CAD source
and fails the source-fingerprint and ZIP checks in the acceptance tests.

## `canonical-lifecycle`

Source: `parametron-freecad` `tests/fixtures/canonical_lifecycle` (semantic
map refreshed by `parametron-io/parametron-freecad#99`).

Copied verbatim:

- `input/cube.FCStd` — source document
  - SHA-256 `9376277c131ac3f361f05412b3a6b455f8574eabf99f1e02d1fa75d3fca82250`
  - matches `prm.cad.json` `sourceDocument.fingerprint`
- `prm.cad.json` — captured `canonical_lifecycle` contract
  - SHA-256 `f7741c3141040bf3d9fa0cd89ccda0f9e7585097b9bfd9e3dcbdca65e61f488a`
- `prm.semantic-map.json` — captured semantic map
  - SHA-256 `222c5d7dc89e95dbf533aa93e77e8dc71523c0ae3b30c0ef181330e394aab4f1`
- `cube.project.dsl` — project DSL
  - SHA-256 `edfb6c88436ec09938f7124facba79c4980699bf9b3012ec96ad7fbece914638`
- `prm.project.json` — project mapping
  - SHA-256 `7abf55a68162c8615715232d39a45a1ba75aefbc70a4999e1992d1303b31e9a5`
- `tables/cube_variants.json` — table data
  - SHA-256 `d24c09ea9646a5754c81afb37b34f6ad5505efd5bc360335918cb336a614258d`

The FreeCAD-owned probe script from the source fixture is intentionally not
copied into Engine.

## `metadata-coexistence`

Source: `parametron-freecad` `tests/fixtures/metadata_mutation`.

Copied verbatim:

- `input/metadata-coexistence.FCStd` — source document
  - SHA-256 `b6a09b7f7092db0efb594026e8e6dc3eb5fff49fa78582851e2961e0e15910c0`
  - matches `prm.cad.json` `sourceDocument.fingerprint`
- `prm.cad.json` — captured metadata coexistence contract
  - SHA-256 `4bb5a459ee2690e9da20620e58e9bb7db772a093f79bdfb3af55ec21b12156d3`
- `prm.semantic-map.json` — captured semantic map
  - SHA-256 `893bfef59b0a996a97d47503223c7128b63a13702ced9051e6db18025a501406`
- `metadata.project.dsl` — project DSL
  - SHA-256 `d60510d76a390cef1032485913914697ec46fcb2fd766e62fc9f6dadb1a03c49`
- `prm.project.json` — project mapping
  - SHA-256 `908e8b2930ec330123f47ff138ae379fc533b9f178a0e3495df93370b9bbc102`

The sibling fixture's `metadata-source.FCStd` (not declared by
`prm.project.json`) and its pre-generated Engine contracts
(`prm.export-manifest.json`, `prm.verification.json`) are intentionally not
copied; Engine authors those runtime contracts during normal execution.

## `cube`

The older `cube/` fixture remains for existing rehearsal, drawing-boundary, and
manual-capture tests. It is not a substitute for the verbatim real FreeCAD
capture fixtures above.
