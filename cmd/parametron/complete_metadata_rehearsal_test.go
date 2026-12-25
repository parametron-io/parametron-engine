package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

func (c *completeRehearsalContext) metadataCoexistenceComplete() map[string]any {
	c.t.Helper()
	base := filepath.Join(c.workspace, "metadata-coexistence")
	projectDir := filepath.Join(base, "project")
	c.stageProject(projectDir, "rehearsal/metadata-coexistence", "metadata.project.dsl", "")

	fixtureSource := filepath.Join(c.repoRoot, "testdata", "projects", "freecad", "rehearsal", "metadata-coexistence", "input", "metadata-coexistence.FCStd")
	fixtureSourceHash := digestFile(c.t, fixtureSource)
	sourcePath := filepath.Join(projectDir, "input", "metadata-coexistence.FCStd")
	sourceHash := digestFile(c.t, sourcePath)
	c.require(sourceHash == fixtureSourceHash, "staged metadata source drifted from fixture")

	first := c.executeCLIRun("MetadataCoexistence", filepath.Join(base, "run-1"), projectDir, nil)
	c.requireMetadataCoexistenceRun(first, sourceHash, projectDir)
	second := c.executeCLIRun("MetadataCoexistence", filepath.Join(base, "run-2"), projectDir, nil)
	c.requireMetadataCoexistenceRun(second, sourceHash, projectDir)
	repeatability := c.requireRehearsalRepeatability(first, second)

	c.require(digestFile(c.t, sourcePath) == sourceHash, "staged metadata source changed during rehearsal")
	c.require(digestFile(c.t, fixtureSource) == fixtureSourceHash, "committed metadata fixture source changed during rehearsal")

	return map[string]any{
		"fixture":                  "testdata/projects/freecad/rehearsal/metadata-coexistence",
		"fixtureSourceSHA256":      fixtureSourceHash,
		"fixtureCaptureSHA256":     digestFile(c.t, filepath.Join(projectDir, "prm.cad.json")),
		"fixtureSemanticMapSHA256": digestFile(c.t, filepath.Join(projectDir, "prm.semantic-map.json")),
		"metadataEntryCount":       6,
		"valueKinds":               []string{"string", "boolean", "number", "integer"},
		"semanticMetadataIDs": []string{
			"meta.enclosure.mass",
			"meta.enclosure.material",
			"meta.enclosure.revision",
			"meta.enclosure.sequence",
			"meta.enclosure.tagged",
			"meta.enclosure.tolerance",
		},
		"nativeOwnerID":           "MetadataBody",
		"parameterCoexistence":    "Parameters.pilotValue=12.5",
		"targetActionCoexistence": []string{"Pad:suppress", "MetadataBody:hide", "DeletionMarker:delete"},
		"planHash":                first.report.PlanHash,
		"jobID":                   first.report.Jobs[0].JobID,
		"attemptPath":             first.attemptDir,
		"recordPackage":           first.packageDir,
		"verificationOutcome":     "pass",
		"determinism":             repeatability,
	}
}

func (c *completeRehearsalContext) requireMetadataCoexistenceRun(run *completeRehearsalRun, sourceHash, projectDir string) {
	c.t.Helper()
	stagedSource := filepath.Join(projectDir, "input", "metadata-coexistence.FCStd")
	attemptSource := filepath.Join(run.attemptDir, "source", "metadata-coexistence.FCStd")
	completeRehearsalRequireRegularFile(c.t, attemptSource)
	c.require(digestFile(c.t, stagedSource) == sourceHash, "staged metadata source changed before assertion")
	c.require(digestFile(c.t, attemptSource) != sourceHash, "persisted metadata working copy did not change")

	manifestRaw := readEvidenceProofFile(c.t, run.manifestPath)
	for _, forbidden := range []string{"Enclosure", "SacrificialMarker", "meta.enclosure"} {
		c.require(!bytes.Contains(manifestRaw, []byte(forbidden)), "semantic metadata identity %q leaked into runtime manifest", forbidden)
	}
	manifest := completeRehearsalReadJSONMap(c.t, run.manifestPath)
	c.requireStringField(manifest, "schemaVersion", "1.0", "metadata manifest")
	c.requireStringField(manifest, "sourceDocument", "source/metadata-coexistence.FCStd", "metadata manifest")
	c.require(len(completeRehearsalSliceField(c.t, manifest, "outputs", "metadata manifest")) == 0, "metadata manifest outputs must be empty")
	c.require(manifest["assemblyMutations"] == nil, "metadata manifest must not contain assemblyMutations")

	assignments := completeRehearsalIndexObjects(c.t, completeRehearsalSliceField(c.t, manifest, "parameterAssignments", "metadata manifest"), "target", "metadata parameterAssignments")
	c.require(len(assignments) == 1, "metadata parameter assignments = %d, want 1", len(assignments))
	pilot := assignments["Parameters.pilotValue"]
	c.require(pilot != nil, "metadata manifest missing pilotValue parameter assignment")
	c.requireNumberField(pilot, "value", 12.5, "metadata pilotValue")
	c.requireStringField(pilot, "valueKind", "float", "metadata pilotValue")

	partMutations := completeRehearsalMapField(c.t, manifest, "partMutations", "metadata manifest")
	metadataEntries := completeRehearsalIndexObjects(c.t, completeRehearsalSliceField(c.t, partMutations, "metadata", "metadata manifest"), "property", "metadata manifest mutations")
	c.require(len(metadataEntries) == 6, "metadata property index = %d, want 6 unique properties", len(metadataEntries))
	c.requireMetadataManifestValue(metadataEntries, "mass", "MetadataBody", 12.5, "number")
	c.requireMetadataManifestValue(metadataEntries, "material", "MetadataBody", "S235JR", "string")
	c.requireMetadataManifestValue(metadataEntries, "revision", "MetadataBody", 7.0, "integer")
	c.requireMetadataManifestValue(metadataEntries, "sequence", "MetadataBody", 20.0, "integer")
	c.requireMetadataManifestValue(metadataEntries, "tagged", "MetadataBody", true, "boolean")
	c.requireMetadataManifestValue(metadataEntries, "tolerance", "MetadataBody", 0.75, "number")
	metadataMutations := completeRehearsalSliceField(c.t, partMutations, "metadata", "metadata manifest")
	c.require(len(metadataMutations) == 6, "metadata mutations = %d, want 6", len(metadataMutations))
	for _, item := range metadataMutations {
		entry := completeRehearsalObject(c.t, item, "metadata mutation")
		c.requireStringField(entry, "object", "MetadataBody", "metadata mutation")
	}

	suppression := completeRehearsalIndexObjects(c.t, completeRehearsalSliceField(c.t, partMutations, "suppression", "metadata manifest"), "object", "metadata suppression")
	c.require(len(suppression) == 1, "metadata suppression mutations = %d, want 1", len(suppression))
	c.requireBoolField(suppression["Pad"], "suppressed", true, "Pad suppression")
	visibility := completeRehearsalIndexObjects(c.t, completeRehearsalSliceField(c.t, partMutations, "visibility", "metadata manifest"), "object", "metadata visibility")
	c.require(len(visibility) == 1, "metadata visibility mutations = %d, want 1", len(visibility))
	c.requireBoolField(visibility["MetadataBody"], "visible", false, "MetadataBody visibility")
	deletion := completeRehearsalIndexObjects(c.t, completeRehearsalSliceField(c.t, partMutations, "deletion", "metadata manifest"), "object", "metadata deletion")
	c.require(len(deletion) == 1 && deletion["DeletionMarker"] != nil, "metadata deletion must target native DeletionMarker")

	verification := completeRehearsalReadJSONMap(c.t, run.verificationPath)
	observe := completeRehearsalMapField(c.t, verification, "observe", "metadata verification")
	for _, key := range []string{"parameters", "metadata", "references", "targetState"} {
		c.requireBoolField(observe, key, true, "metadata observe."+key)
	}
	expected := completeRehearsalMapField(c.t, verification, "expected", "metadata verification")
	expectedParameters := completeRehearsalIndexObjects(c.t, completeRehearsalSliceField(c.t, expected, "parameters", "metadata expected"), "name", "metadata expected parameters")
	c.requireNumberField(expectedParameters["pilotValue"], "value", 12.5, "metadata expected pilotValue")
	expectedMetadata := completeRehearsalSliceField(c.t, expected, "metadata", "metadata expected")
	c.require(len(expectedMetadata) == 7, "expected metadata entries = %d, want 7", len(expectedMetadata))
	expectedMetadataByID, expectedWorkingCopy := completeRehearsalMetadataExpectationMap(c.t, expectedMetadata)
	c.requireStringField(expectedWorkingCopy, "key", "working_copy_sha256", "expected working copy metadata")
	c.requireStringField(expectedWorkingCopy, "value", sourceHash, "expected working copy metadata")
	expectedMetadataSpec := completeRehearsalMetadataSpecs()
	for id, want := range expectedMetadataSpec {
		entry := expectedMetadataByID[id]
		c.require(entry != nil, "expected metadata %q missing", id)
		c.requireStringField(entry, "key", want.key, "expected metadata "+id)
		c.requireStringField(entry, "ownerId", "MetadataBody", "expected metadata "+id)
		c.requireStringField(entry, "valueKind", want.kind, "expected metadata "+id)
		c.requireMetadataValue(entry, want.value, "expected metadata "+id)
	}
	expectedReferences := completeRehearsalIndexObjects(c.t, completeRehearsalSliceField(c.t, expected, "references", "metadata expected"), "kind", "metadata expected references")
	c.requireStringField(expectedReferences["working_copy_path"], "name", run.attemptDir, "metadata expected reference")

	observed := completeRehearsalReadJSONMap(c.t, run.observedPath)
	c.requireStringField(observed, "schemaVersion", "1.0", "metadata observed")
	workingCopy := completeRehearsalMapField(c.t, observed, "workingCopy", "metadata observed")
	c.requireStringField(workingCopy, "path", run.attemptDir, "metadata observed working copy")
	c.requireStringField(workingCopy, "sha256", sourceHash, "metadata observed working copy")
	observation := completeRehearsalMapField(c.t, observed, "observation", "metadata observed")
	observedRaw := readEvidenceProofFile(c.t, run.observedPath)
	for _, forbidden := range []string{"Enclosure", "SacrificialMarker"} {
		c.require(!bytes.Contains(observedRaw, []byte(forbidden)), "semantic target name %q leaked into observed output", forbidden)
	}
	for _, id := range []string{"meta.enclosure.mass", "meta.enclosure.material", "meta.enclosure.revision", "meta.enclosure.sequence", "meta.enclosure.tagged", "meta.enclosure.tolerance"} {
		c.require(bytes.Contains(observedRaw, []byte(id)), "semantic metadata identity %q missing from observed output", id)
	}
	observedMetadata := completeRehearsalIndexObjects(c.t, completeRehearsalSliceField(c.t, observation, "metadata", "metadata observation"), "id", "metadata observation metadata")
	c.require(len(observedMetadata) == 7, "observed metadata entries = %d, want 7", len(observedMetadata))
	for id, want := range expectedMetadataSpec {
		entry := observedMetadata[id]
		c.require(entry != nil, "observed metadata %q missing", id)
		c.requireStringField(entry, "key", want.key, "observed metadata "+id)
		c.requireStringField(entry, "ownerId", "MetadataBody", "observed metadata "+id)
		c.requireStringField(entry, "valueKind", want.kind, "observed metadata "+id)
		c.requireMetadataValue(entry, want.value, "observed metadata "+id)
	}
	c.requireStringField(observedMetadata["working_copy_sha256"], "value", sourceHash, "observed working-copy metadata")
	observedParameters := completeRehearsalIndexObjects(c.t, completeRehearsalSliceField(c.t, observation, "parameters", "metadata observation"), "name", "metadata observed parameters")
	c.requireNumberField(observedParameters["pilotValue"], "value", 12.5, "metadata observed pilotValue")
	observedTargetState := completeRehearsalMapField(c.t, observation, "targetState", "metadata observation")
	targetVisibility := completeRehearsalIndexObjects(c.t, completeRehearsalSliceField(c.t, observedTargetState, "visibility", "metadata targetState"), "object", "metadata targetState visibility")
	c.requireBoolField(targetVisibility["MetadataBody"], "value", false, "MetadataBody observed visibility")
	targetSuppression := completeRehearsalIndexObjects(c.t, completeRehearsalSliceField(c.t, observedTargetState, "suppression", "metadata targetState"), "object", "metadata targetState suppression")
	c.requireBoolField(targetSuppression["Pad"], "value", true, "Pad observed suppression")
	targetExistence := completeRehearsalIndexObjects(c.t, completeRehearsalSliceField(c.t, observedTargetState, "existence", "metadata targetState"), "object", "metadata targetState existence")
	c.requireStringField(targetExistence["DeletionMarker"], "status", "absent", "DeletionMarker observed existence")

	integrityEvidence := completeRehearsalReadJSONMap(c.t, run.integrityEvidencePath)
	evidenceResources := completeRehearsalSliceField(c.t, integrityEvidence, "resources", "metadata integrity evidence")
	c.require(len(evidenceResources) == 1, "metadata integrity evidence resources = %d, want 1", len(evidenceResources))
	evidenceResource := completeRehearsalObject(c.t, evidenceResources[0], "metadata integrity resource")
	c.requireStringField(evidenceResource, "logicalId", "metadata_coexistence_model", "metadata integrity evidence")
	c.requireStringField(evidenceResource, "baselineSha256", sourceHash, "metadata integrity evidence")
	c.requireStringField(evidenceResource, "status", "observed", "metadata integrity evidence")
	persistedResult := completeRehearsalMapField(c.t, evidenceResource, "persistedResult", "metadata integrity evidence")
	c.requireStringField(persistedResult, "coordinate", "source/metadata-coexistence.FCStd", "metadata integrity evidence")
	persistedHash := completeRehearsalStringField(c.t, persistedResult, "sha256", "metadata integrity evidence")
	c.require(persistedHash != sourceHash, "metadata persisted result digest must differ from source baseline")
	c.require(persistedHash == digestFile(c.t, attemptSource), "metadata persisted result digest disagrees with attempt source bytes")

	traversal := completeRehearsalReadJSONMap(c.t, run.traversalPath)
	c.requireStringField(traversal, "status", "succeeded", "metadata reference traversal")
	c.require(len(completeRehearsalSliceField(c.t, traversal, "edges", "metadata reference traversal")) > 0, "metadata reference traversal has no edges")

	packageManifest := completeRehearsalReadJSONMap(c.t, run.packageManifestPath)
	completeRehearsalRequirePackageStructure(c.t, run, packageManifest, []string{
		"raw/prm.report.json",
		"raw/prm.metadata.json",
		"raw/artifact-store/prm.artifact-store-manifest.json",
		"raw/observed/prm.observed.json",
		"raw/verification/prm.verification.json",
		"raw/runtime/prm.result.json",
		"raw/runtime/prm.reference-traversal.json",
		"raw/runtime/prm.integrity-evidence.json",
	})
	completeRehearsalRequireRawPreservation(c.t, run, map[string]string{
		"raw/observed/prm.observed.json":                      run.observedPath,
		"raw/verification/prm.verification.json":              run.verificationPath,
		"raw/runtime/prm.result.json":                         run.resultPath,
		"raw/runtime/prm.reference-traversal.json":            run.traversalPath,
		"raw/runtime/prm.integrity-evidence.json":             run.integrityEvidencePath,
		"raw/prm.report.json":                                 run.reportPath,
		"raw/prm.metadata.json":                               run.metadataPath,
		"raw/artifact-store/prm.artifact-store-manifest.json": run.reportArtifactStorePath,
	})
	completeRehearsalRequireVerificationRecord(c.t, run, map[string]string{
		"metadata": "pass", "parameters": "pass", "references": "pass", "target_state": "pass",
	})
	completeRehearsalRequireObservationRecordMetadata(c.t, run, sourceHash)

	csvBytes := readEvidenceProofFile(c.t, run.csvPath)
	c.require(string(csvBytes) == "pilotValue\n12.5\n", "unexpected metadata CSV: %q", string(csvBytes))
}

func (c *completeRehearsalContext) requireMetadataManifestValue(entries map[string]map[string]any, property, owner string, wantValue any, wantKind string) {
	c.t.Helper()
	entry := entries[property]
	c.require(entry != nil, "metadata manifest missing property %q", property)
	c.requireStringField(entry, "object", owner, "metadata manifest "+property)
	c.requireStringField(entry, "valueKind", wantKind, "metadata manifest "+property)
	c.requireMetadataValue(entry, wantValue, "metadata manifest "+property)
}

func (c *completeRehearsalContext) requireMetadataValue(entry map[string]any, wantValue any, label string) {
	c.t.Helper()
	switch typed := wantValue.(type) {
	case float64:
		c.requireNumberField(entry, "value", typed, label)
	case string:
		c.requireStringField(entry, "value", typed, label)
	case bool:
		c.requireBoolField(entry, "value", typed, label)
	default:
		c.t.Fatalf("%s unsupported metadata expectation type %T", label, wantValue)
	}
}

type metadataSpec struct {
	key   string
	kind  string
	value any
}

func completeRehearsalMetadataSpecs() map[string]metadataSpec {
	return map[string]metadataSpec{
		"meta.enclosure.mass":      {key: "mass", kind: "number", value: 12.5},
		"meta.enclosure.material":  {key: "material", kind: "string", value: "S235JR"},
		"meta.enclosure.revision":  {key: "revision", kind: "integer", value: 7.0},
		"meta.enclosure.sequence":  {key: "sequence", kind: "integer", value: 20.0},
		"meta.enclosure.tagged":    {key: "tagged", kind: "boolean", value: true},
		"meta.enclosure.tolerance": {key: "tolerance", kind: "number", value: 0.75},
	}
}

func completeRehearsalMetadataExpectationMap(t *testing.T, entries []any) (map[string]map[string]any, map[string]any) {
	t.Helper()
	byID := map[string]map[string]any{}
	var workingCopy map[string]any
	for index, item := range entries {
		entry := completeRehearsalObject(t, item, fmt.Sprintf("metadata expectation[%d]", index))
		key := completeRehearsalStringField(t, entry, "key", "metadata expectation")
		id, _ := entry["id"].(string)
		if id == "" && key == "working_copy_sha256" {
			workingCopy = entry
			continue
		}
		if id == "" {
			t.Fatalf("metadata expectation[%d] has neither id nor working-copy key", index)
		}
		if _, duplicate := byID[id]; duplicate {
			t.Fatalf("metadata expectation id %q duplicated", id)
		}
		byID[id] = entry
	}
	if workingCopy == nil {
		t.Fatal("metadata expectation missing working_copy_sha256 entry")
	}
	return byID, workingCopy
}

func completeRehearsalRequireObservationRecordMetadata(t *testing.T, run *completeRehearsalRun, sourceHash string) {
	t.Helper()
	recordPath := filepath.Join(run.packageDir, "records", "prm.observation-record.json")
	record := completeRehearsalReadJSONMap(t, recordPath)
	observation := completeRehearsalMapField(t, record, "observation", "metadata observation record")
	facts := completeRehearsalSliceField(t, observation, "facts", "metadata observation record")
	want := map[string]metadataSpec{
		"meta.enclosure.mass":      {key: "mass", kind: "number", value: "12.5"},
		"meta.enclosure.material":  {key: "material", kind: "string", value: `"S235JR"`},
		"meta.enclosure.revision":  {key: "revision", kind: "integer", value: "7"},
		"meta.enclosure.sequence":  {key: "sequence", kind: "integer", value: "20"},
		"meta.enclosure.tagged":    {key: "tagged", kind: "boolean", value: "true"},
		"meta.enclosure.tolerance": {key: "tolerance", kind: "number", value: "0.75"},
	}
	seen := map[string]bool{}
	seenWorkingCopy := false
	observedDigest := digestFile(t, filepath.Join(run.packageDir, "raw", "observed", "prm.observed.json"))
	for _, item := range facts {
		fact := completeRehearsalObject(t, item, "metadata observation fact")
		if completeRehearsalStringField(t, fact, "kind", "metadata observation fact") != "metadata" {
			continue
		}
		subject := completeRehearsalMapField(t, fact, "subject", "metadata observation fact")
		id := completeRehearsalStringField(t, subject, "id", "metadata observation fact subject")
		value := completeRehearsalMapField(t, fact, "value", "metadata observation fact")
		evidence := completeRehearsalMapField(t, fact, "evidence", "metadata observation fact")
		if id == "working_copy_sha256" {
			seenWorkingCopy = true
			completeRehearsalRequireStringField(t, subject, "ownerId", "workingCopy", "working copy metadata fact")
			completeRehearsalRequireStringField(t, value, "raw", fmt.Sprintf("%q", sourceHash), "working copy metadata fact")
			completeRehearsalRequireStringField(t, evidence, "sourceRef", "raw/observed/prm.observed.json", "working copy metadata fact")
			completeRehearsalRequireStringField(t, evidence, "digestSha256", observedDigest, "working copy metadata fact")
			continue
		}
		spec, ok := want[id]
		if !ok {
			t.Fatalf("unexpected metadata observation record fact %q", id)
		}
		seen[id] = true
		completeRehearsalRequireStringField(t, subject, "name", spec.key, "metadata fact "+id)
		completeRehearsalRequireStringField(t, subject, "ownerId", "MetadataBody", "metadata fact "+id)
		if id == completeRehearsalStringField(t, subject, "ownerId", "metadata fact "+id) {
			t.Fatalf("metadata fact %q collapsed semantic metadata ID into native owner", id)
		}
		completeRehearsalRequireStringField(t, fact, "key", spec.key, "metadata fact "+id)
		completeRehearsalRequireStringField(t, value, "kind", spec.kind, "metadata fact "+id)
		completeRehearsalRequireStringField(t, value, "raw", spec.value.(string), "metadata fact "+id)
		completeRehearsalRequireStringField(t, evidence, "sourceRef", "raw/observed/prm.observed.json", "metadata fact "+id)
		completeRehearsalRequireStringField(t, evidence, "digestSha256", observedDigest, "metadata fact "+id)
	}
	if !seenWorkingCopy {
		t.Fatal("metadata observation record missing working_copy_sha256 fact")
	}
	for id := range want {
		if !seen[id] {
			t.Fatalf("metadata observation record missing fact %q", id)
		}
	}
}

func (c *completeRehearsalContext) metadataPreRuntimeValidation() map[string]any {
	c.t.Helper()
	type validationCase struct {
		name              string
		dslBody           string
		wantErr           string
		mutateCapture     func(map[string]any)
		mutateSemanticMap func(map[string]any)
	}
	cases := []validationCase{
		{
			name:    "missing_metadata",
			dslBody: "  target Enclosure:\n    metadata supplier = \"ACME\"",
			wantErr: "does not resolve to captured metadata",
		},
		{
			name:    "duplicate_metadata_declaration",
			dslBody: "  target Enclosure:\n    metadata material = \"A\"\n    metadata material = \"B\"",
			wantErr: "duplicate metadata declaration",
		},
		{
			name:    "dsl_value_type_mismatch",
			dslBody: "  target Enclosure:\n    metadata mass = \"heavy\"",
			wantErr: `metadata value kind "number" requires a number`,
		},
		{
			name:    "dsl_integer_fractional",
			dslBody: "  target Enclosure:\n    metadata revision = 1.5",
			wantErr: `metadata value kind "integer" requires an exact integral number`,
		},
		{
			name:          "captured_native_kind_mismatch",
			dslBody:       "  target Enclosure:\n    metadata mismatched_kind = \"abc\"",
			wantErr:       `valueType "string" is incompatible with native value kind "integer"`,
			mutateCapture: func(contract map[string]any) { completeRehearsalAddMismatchedKindMetadata(c.t, contract) },
		},
		{
			name:    "non_writable_capability",
			dslBody: "  target Enclosure:\n    metadata material = \"X\"",
			wantErr: "is not writable",
			mutateCapture: func(contract map[string]any) {
				completeRehearsalMutateMetadataEntry(c.t, contract, "meta.enclosure.material", func(entry map[string]any) {
					entry["writable"] = false
				})
			},
		},
		{
			name:    "non_observable_capability",
			dslBody: "  target Enclosure:\n    metadata material = \"X\"",
			wantErr: "is not observable",
			mutateCapture: func(contract map[string]any) {
				completeRehearsalMutateMetadataEntry(c.t, contract, "meta.enclosure.material", func(entry map[string]any) {
					entry["observable"] = false
				})
			},
		},
		{
			name:    "duplicate_native_owner_property",
			dslBody: "  target Enclosure:\n    metadata material = \"A\"\n  target EnclosureAlias:\n    metadata material = \"B\"",
			wantErr: "on native property 'MetadataBody.material'",
			mutateCapture: func(contract map[string]any) {
				completeRehearsalAddAliasComponent(c.t, contract)
			},
		},
		{
			name:    "invalid_native_identity",
			dslBody: "  target Enclosure:\n    metadata material = \"X\"",
			wantErr: "missing native target mapping for part",
			mutateCapture: func(contract map[string]any) {
				completeRehearsalMutateComponentIdentity(c.t, contract, "cmp.enclosure", func(identity map[string]any) {
					delete(identity, "nativeRef")
				})
			},
		},
	}

	facts := map[string]any{"cases": len(cases)}
	for _, tc := range cases {
		projectDir := filepath.Join(c.workspace, "metadata-pre-runtime-validation", tc.name, "project")
		c.stageProject(projectDir, "rehearsal/metadata-coexistence", "metadata.project.dsl", completeRehearsalMetadataValidationDSL(tc.dslBody))
		if tc.mutateCapture != nil {
			completeRehearsalMutateProjectJSON(c.t, filepath.Join(projectDir, "prm.cad.json"), tc.mutateCapture)
		}
		if tc.mutateSemanticMap != nil {
			completeRehearsalMutateProjectJSON(c.t, filepath.Join(projectDir, "prm.semantic-map.json"), tc.mutateSemanticMap)
		}
		sourcePath := filepath.Join(projectDir, "input", "metadata-coexistence.FCStd")
		sourceHash := digestFile(c.t, sourcePath)
		_, err := executeHarnessCommand(c.t, []string{"validate", "--project", projectDir})
		c.require(err != nil, "pre-runtime validation case %s unexpectedly passed", tc.name)
		c.require(strings.Contains(err.Error(), tc.wantErr), "pre-runtime validation %s error = %v, want substring %q", tc.name, err, tc.wantErr)
		c.require(digestFile(c.t, sourcePath) == sourceHash, "pre-runtime validation %s modified staged source", tc.name)
		facts[tc.name] = tc.wantErr
	}
	return facts
}

func (c *completeRehearsalContext) metadataRuntimeFailures() map[string]any {
	c.t.Helper()
	type failureCase struct {
		name              string
		dslBody           string
		wantMessage       string
		mutateCapture     func(map[string]any)
		mutateSemanticMap func(map[string]any)
	}
	cases := []failureCase{
		{
			name:        "missing_native_property",
			dslBody:     "  target Enclosure:\n    metadata supplier = \"ACME\"",
			wantMessage: "exact native property was not found",
			mutateCapture: func(contract map[string]any) {
				completeRehearsalAddMetadataEntry(c.t, contract, completeRehearsalMetadataEntrySpec{
					id: "meta.enclosure.supplier", ownerKind: "component", ownerId: "cmp.enclosure",
					componentId: "cmp.enclosure", key: "supplier", displayName: "Supplier",
					cadType: "App::PropertyString", valueType: "string", currentValue: "",
				})
			},
		},
		{
			name:        "unsupported_native_property_type",
			dslBody:     "  target Enclosure:\n    metadata measured_length = 15",
			wantMessage: "unsupported native property type 'App::PropertyLength'",
			mutateCapture: func(contract map[string]any) {
				completeRehearsalAddMetadataEntry(c.t, contract, completeRehearsalMetadataEntrySpec{
					id: "meta.enclosure.measuredLength", ownerKind: "component", ownerId: "cmp.enclosure",
					componentId: "cmp.enclosure", key: "measured_length", displayName: "Measured Length",
					cadType: "App::PropertyLength", valueType: "number", currentValue: 12.5,
				})
			},
			mutateSemanticMap: func(contract map[string]any) {
				captureToSemantic := completeRehearsalMapField(c.t, contract, "captureToSemantic", "semantic map")
				metadataMapping := completeRehearsalSliceField(c.t, captureToSemantic, "metadata", "semantic map captureToSemantic")
				c.require(len(metadataMapping) > 0, "semantic map metadata mapping missing")
				entry := completeRehearsalObject(c.t, metadataMapping[0], "semantic map metadata mapping")
				nativeKinds := completeRehearsalMapField(c.t, entry, "nativeValueKinds", "semantic map metadata mapping")
				nativeKinds["App::PropertyLength"] = "number"
			},
		},
		{
			name:        "read_only_native_property",
			dslBody:     "  target ProfileSketch:\n    metadata AttacherType = \"FlatFace\"",
			wantMessage: "native property is not writable",
			mutateCapture: func(contract map[string]any) {
				completeRehearsalAddProfileSketchFeature(c.t, contract)
				completeRehearsalAddMetadataEntry(c.t, contract, completeRehearsalMetadataEntrySpec{
					id: "meta.enclosure.profileSketch.attacherType", ownerKind: "feature",
					ownerId: "fea.enclosure.profileSketch", componentId: "cmp.enclosure",
					key: "AttacherType", displayName: "Attacher Type", cadType: "App::PropertyString",
					valueType: "string", currentValue: "FlatFace",
				})
			},
		},
	}

	facts := map[string]any{"cases": len(cases)}
	for _, tc := range cases {
		projectDir := filepath.Join(c.workspace, "metadata-runtime-failures", tc.name, "project")
		c.stageProject(projectDir, "rehearsal/metadata-coexistence", "metadata.project.dsl", completeRehearsalMetadataValidationDSL(tc.dslBody))
		if tc.mutateCapture != nil {
			completeRehearsalMutateProjectJSON(c.t, filepath.Join(projectDir, "prm.cad.json"), tc.mutateCapture)
		}
		if tc.mutateSemanticMap != nil {
			completeRehearsalMutateProjectJSON(c.t, filepath.Join(projectDir, "prm.semantic-map.json"), tc.mutateSemanticMap)
		}
		sourcePath := filepath.Join(projectDir, "input", "metadata-coexistence.FCStd")
		sourceHash := digestFile(c.t, sourcePath)
		runDir := filepath.Join(c.workspace, "metadata-runtime-failures", tc.name, "run-1")
		run := c.executeFailedCLIRun("MetadataCoexistence", runDir, projectDir)
		c.requireMetadataFailureRun(run, tc.name, tc.wantMessage, sourceHash, sourcePath, projectDir)
		facts[tc.name] = map[string]any{
			"stage":           "metadata",
			"messageContains": tc.wantMessage,
			"attemptID":       run.report.Error.AttemptID,
			"attemptPath":     run.attemptDir,
			"sourceProtected": true,
			"recordPackage":   run.packageDir,
		}
	}
	return facts
}

func completeRehearsalMetadataValidationDSL(body string) string {
	return `dsl v1.0

profile MetadataValidation {
  output_dir = "validation"
  metadata_enabled = true
}

use profile MetadataValidation

product MetadataCoexistence {
  adapter      = "freecad"
  source_model = "metadata_coexistence_model"
  outputs      = ["none"]

` + body + `
}
`
}

type completeRehearsalFailureRun struct {
	runDir              string
	runRoot             string
	projectDir          string
	reportPath          string
	report              completeRehearsalCLIReport
	attemptDir          string
	manifestPath        string
	resultPath          string
	packageDir          string
	packageManifestPath string
	failureRecordPath   string
}

func (c *completeRehearsalContext) executeFailedCLIRun(productKey, runDir, projectDir string) *completeRehearsalFailureRun {
	c.t.Helper()
	if err := os.MkdirAll(runDir, 0o755); err != nil {
		c.t.Fatal(err)
	}
	args := []string{"--project", projectDir, "--out", filepath.Join(runDir, "out")}
	originalDir, err := os.Getwd()
	if err != nil {
		c.t.Fatalf("get working directory: %v", err)
	}
	if err := os.Chdir(runDir); err != nil {
		c.t.Fatalf("change working directory to %s: %v", runDir, err)
	}
	var stdout string
	var runErr error
	func() {
		defer func() {
			if restoreErr := os.Chdir(originalDir); restoreErr != nil {
				c.t.Fatalf("restore working directory: %v", restoreErr)
			}
		}()
		stdout, runErr = executeHarnessCommand(c.t, args)
	}()
	c.require(runErr != nil, "failing metadata rehearsal unexpectedly succeeded\nstdout:\n%s", stdout)

	reportPath := completeRehearsalFindSingleFile(c.t, runDir, "prm.report.json", func(path string) bool {
		return !strings.Contains(filepath.ToSlash(path), "/parametron-record-package/")
	})
	report := completeRehearsalParseReport(c.t, reportPath)
	c.require(report.Status == "failed", "failed metadata run report status = %q", report.Status)
	c.require(report.Error != nil, "failed metadata run report is missing error summary")
	runRoot := filepath.Dir(reportPath)
	attemptDir := completeRehearsalFindAttemptDirByID(c.t, runRoot, report.Error.AttemptID)
	packageManifestPath := completeRehearsalFindSingleFile(c.t, runRoot, "prm.record-package.json", nil)
	packageDir := filepath.Dir(packageManifestPath)
	run := &completeRehearsalFailureRun{
		runDir:              runDir,
		runRoot:             runRoot,
		projectDir:          projectDir,
		reportPath:          reportPath,
		report:              report,
		attemptDir:          attemptDir,
		manifestPath:        filepath.Join(attemptDir, "prm.export-manifest.json"),
		resultPath:          filepath.Join(attemptDir, "prm.result.json"),
		packageDir:          packageDir,
		packageManifestPath: packageManifestPath,
		failureRecordPath:   filepath.Join(packageDir, "records", "prm.failure-record.json"),
	}
	for _, path := range []string{run.manifestPath, run.resultPath, run.packageManifestPath, run.failureRecordPath} {
		completeRehearsalRequireRegularFile(c.t, path)
	}
	return run
}

func completeRehearsalFindAttemptDirByID(t *testing.T, runRoot, attemptID string) string {
	t.Helper()
	var dirs []string
	err := filepath.Walk(runRoot, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if info.IsDir() || info.Name() != "prm.export-manifest.json" {
			return nil
		}
		dir := filepath.Dir(path)
		if filepath.Base(filepath.Dir(dir)) == "_working" && filepath.Base(dir) == attemptID {
			dirs = append(dirs, dir)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walk failed attempts beneath %s: %v", runRoot, err)
	}
	sort.Strings(dirs)
	if len(dirs) != 1 {
		t.Fatalf("expected exactly one attempt directory %q beneath %s, found %v", attemptID, runRoot, dirs)
	}
	return dirs[0]
}

func (c *completeRehearsalContext) requireMetadataFailureRun(run *completeRehearsalFailureRun, name, wantMessage, sourceHash, sourcePath, projectDir string) {
	c.t.Helper()
	errSummary := run.report.Error
	c.require(errSummary != nil, "%s failure report missing error", name)
	c.requireString(errSummary.Classification, "runtime_failure", name+" report error classification")
	c.requireString(errSummary.Category, "execution", name+" report error category")
	c.requireString(errSummary.Code, "runtime_failure", name+" report error code")
	c.requireString(errSummary.Stage, "metadata", name+" report error stage")
	c.requireString(errSummary.Boundary, "execution_entrypoint", name+" report error boundary")
	c.requireString(errSummary.ProductID, "MetadataCoexistence", name+" report error product")
	c.require(strings.Contains(errSummary.Message, wantMessage), "%s report error message = %q, want %q", name, errSummary.Message, wantMessage)
	c.require(digestFile(c.t, sourcePath) == sourceHash, "%s modified staged project source", name)

	attemptSource := filepath.Join(run.attemptDir, "source", "metadata-coexistence.FCStd")
	completeRehearsalRequireRegularFile(c.t, attemptSource)
	attemptSourceInfo, err := os.Stat(attemptSource)
	c.require(err == nil, "%s stat attempt source: %v", name, err)
	stagedSourceInfo, err := os.Stat(sourcePath)
	c.require(err == nil, "%s stat staged source: %v", name, err)
	c.require(!os.SameFile(attemptSourceInfo, stagedSourceInfo), "%s attempt source aliases project source", name)
	c.require(digestFile(c.t, attemptSource) == sourceHash, "%s attempt source changed despite metadata failure", name)
	c.require(!evidenceFileExists(filepath.Join(run.attemptDir, "outputs", "prm.observed.json")), "%s failure emitted observed evidence", name)

	result := completeRehearsalReadJSONMap(c.t, run.resultPath)
	c.requireStringField(result, "status", "failed", name+" runtime result")
	failure := completeRehearsalMapField(c.t, result, "failure", name+" runtime result")
	c.requireStringField(failure, "stage", "metadata", name+" runtime failure")
	c.requireStringField(failure, "boundary", "execution_entrypoint", name+" runtime failure")
	c.requireStringField(failure, "category", "execution", name+" runtime failure")
	c.requireStringField(failure, "code", "runtime_failure", name+" runtime failure")
	c.require(strings.Contains(completeRehearsalStringField(c.t, failure, "message", name+" runtime failure"), wantMessage),
		"%s runtime failure message %q does not contain %q", name, completeRehearsalStringField(c.t, failure, "message", name+" runtime failure"), wantMessage)

	packageManifest := completeRehearsalReadJSONMap(c.t, run.packageManifestPath)
	entries := completeRehearsalPackageRecordEntries(c.t, packageManifest)
	families := map[string]int{}
	for _, entry := range entries {
		families[entry.family]++
		completeRehearsalRequireRegularFile(c.t, filepath.Join(run.packageDir, filepath.FromSlash(entry.contractPath)))
	}
	c.require(families["failure"] == 1, "%s failure record count = %d, want 1", name, families["failure"])
	c.require(families["observation"] == 0 && families["verification"] == 0, "%s failure package leaked observation/verification records: %v", name, families)
	rawPaths := completeRehearsalRawEvidencePaths(c.t, packageManifest)
	sort.Strings(rawPaths)
	wantRaw := []string{"raw/prm.report.json", "raw/runtime/prm.result.json"}
	c.require(strings.Join(rawPaths, "\n") == strings.Join(wantRaw, "\n"), "%s failure raw paths = %v, want %v", name, rawPaths, wantRaw)
	completeRehearsalRequireRawPreservation(c.t, &completeRehearsalRun{
		packageDir: run.packageDir,
		reportPath: run.reportPath,
		resultPath: run.resultPath,
	}, map[string]string{
		"raw/prm.report.json":         run.reportPath,
		"raw/runtime/prm.result.json": run.resultPath,
	})

	failureRecord := completeRehearsalReadJSONMap(c.t, run.failureRecordPath)
	c.requireStringField(failureRecord, "family", "failure", name+" failure record")
	failurePayload := completeRehearsalMapField(c.t, failureRecord, "failure", name+" failure record")
	c.requireStringField(failurePayload, "class", "runtime", name+" failure record")
	c.requireStringField(failurePayload, "code", "runtime_failure", name+" failure record")
	c.requireStringField(failurePayload, "stage", "runtime", name+" failure record")
	c.require(strings.Contains(completeRehearsalStringField(c.t, failurePayload, "message", name+" failure record"), wantMessage),
		"%s failure record message does not contain %q", name, wantMessage)
	evidenceItems := completeRehearsalSliceField(c.t, failurePayload, "evidence", name+" failure record")
	c.require(len(evidenceItems) == 1, "%s failure record evidence = %d, want 1", name, len(evidenceItems))
	evidence := completeRehearsalObject(c.t, evidenceItems[0], name+" failure evidence")
	c.requireStringField(evidence, "sourceRef", "raw/runtime/prm.result.json", name+" failure evidence")
	c.requireStringField(evidence, "digestSha256", digestFile(c.t, run.resultPath), name+" failure evidence")
	c.require(digestFile(c.t, filepath.Join(projectDir, "input", "metadata-coexistence.FCStd")) == sourceHash, "%s staged source changed after failure", name)
}

func (c *completeRehearsalContext) requireString(got, want, label string) {
	c.t.Helper()
	if got != want {
		c.t.Fatalf("%s = %q, want %q", label, got, want)
	}
}

func completeRehearsalMutateProjectJSON(t *testing.T, path string, mutate func(map[string]any)) {
	t.Helper()
	data := readEvidenceProofFile(t, path)
	var object map[string]any
	if err := json.Unmarshal(data, &object); err != nil {
		t.Fatalf("decode %s: %v", path, err)
	}
	mutate(object)
	out, err := json.MarshalIndent(object, "", "  ")
	if err != nil {
		t.Fatalf("encode %s: %v", path, err)
	}
	if err := os.WriteFile(path, append(out, '\n'), 0o644); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

func completeRehearsalMetadataEntries(t *testing.T, contract map[string]any) []any {
	t.Helper()
	entities := completeRehearsalMapField(t, contract, "entities", "capture")
	return completeRehearsalSliceField(t, entities, "metadata", "capture entities")
}

func completeRehearsalMutateMetadataEntry(t *testing.T, contract map[string]any, id string, mutate func(map[string]any)) {
	t.Helper()
	for _, item := range completeRehearsalMetadataEntries(t, contract) {
		entry := completeRehearsalObject(t, item, "capture metadata entry")
		if completeRehearsalStringField(t, entry, "id", "capture metadata entry") == id {
			mutate(entry)
			return
		}
	}
	t.Fatalf("capture metadata entry %q not found", id)
}

type completeRehearsalMetadataEntrySpec struct {
	id           string
	ownerKind    string
	ownerId      string
	componentId  string
	key          string
	displayName  string
	cadType      string
	valueType    string
	currentValue any
}

func completeRehearsalAddMetadataEntry(t *testing.T, contract map[string]any, spec completeRehearsalMetadataEntrySpec) {
	t.Helper()
	entries := completeRehearsalMetadataEntries(t, contract)
	if len(entries) == 0 {
		t.Fatal("capture has no metadata template entry")
	}
	template := completeRehearsalCloneJSONObject(t, completeRehearsalObject(t, entries[0], "capture metadata template"))
	template["id"] = spec.id
	template["ownerKind"] = spec.ownerKind
	template["ownerId"] = spec.ownerId
	template["componentId"] = spec.componentId
	template["key"] = spec.key
	template["displayName"] = spec.displayName
	template["cadType"] = spec.cadType
	template["valueType"] = spec.valueType
	template["currentValue"] = spec.currentValue
	template["observable"] = true
	template["writable"] = true
	entities := completeRehearsalMapField(t, contract, "entities", "capture")
	entities["metadata"] = append(entries, template)
}

func completeRehearsalAddMismatchedKindMetadata(t *testing.T, contract map[string]any) {
	t.Helper()
	completeRehearsalAddMetadataEntry(t, contract, completeRehearsalMetadataEntrySpec{
		id: "meta.enclosure.mismatch", ownerKind: "component", ownerId: "cmp.enclosure",
		componentId: "cmp.enclosure", key: "mismatched_kind", displayName: "Mismatched Kind",
		cadType: "App::PropertyInteger", valueType: "string", currentValue: "abc",
	})
}

func completeRehearsalAddAliasComponent(t *testing.T, contract map[string]any) {
	t.Helper()
	entities := completeRehearsalMapField(t, contract, "entities", "capture")
	components := completeRehearsalSliceField(t, entities, "components", "capture entities")
	var enclosure map[string]any
	for _, item := range components {
		component := completeRehearsalObject(t, item, "capture component")
		if completeRehearsalStringField(t, component, "id", "capture component") == "cmp.enclosure" {
			enclosure = component
			break
		}
	}
	c := newRehearsalAssert(t)
	c.require(enclosure != nil, "capture enclosure component missing")
	alias := completeRehearsalCloneJSONObject(t, enclosure)
	alias["id"] = "cmp.enclosureAlias"
	alias["name"] = "EnclosureAlias"
	alias["displayName"] = "Enclosure Alias"
	identity := completeRehearsalMapField(t, alias, "identitySource", "alias component")
	identity["path"] = "cmp.root/MetadataBodyAlias"
	identity["nativeRef"] = "MetadataBody"
	entities["components"] = append(components, alias)

	structure := completeRehearsalMapField(t, contract, "structure", "capture")
	nodes := completeRehearsalSliceField(t, structure, "nodes", "capture structure")
	rootFound := false
	for _, item := range nodes {
		node := completeRehearsalObject(t, item, "capture structure node")
		if completeRehearsalStringField(t, node, "componentId", "capture structure node") == "cmp.root" {
			children := completeRehearsalSliceField(t, node, "children", "capture structure root")
			node["children"] = append(children, "cmp.enclosureAlias")
			rootFound = true
		}
	}
	c.require(rootFound, "capture structure root node missing")
	structure["nodes"] = append(nodes, map[string]any{
		"componentId":       "cmp.enclosureAlias",
		"parentComponentId": "cmp.root",
		"children":          []any{},
	})

	metadataEntries := completeRehearsalMetadataEntries(t, contract)
	var material map[string]any
	for _, item := range metadataEntries {
		entry := completeRehearsalObject(t, item, "capture metadata entry")
		if completeRehearsalStringField(t, entry, "id", "capture metadata entry") == "meta.enclosure.material" {
			material = entry
			break
		}
	}
	c.require(material != nil, "capture material metadata missing")
	aliasMetadata := completeRehearsalCloneJSONObject(t, material)
	aliasMetadata["id"] = "meta.enclosureAlias.material"
	aliasMetadata["ownerId"] = "cmp.enclosureAlias"
	aliasMetadata["componentId"] = "cmp.enclosureAlias"
	entities["metadata"] = append(metadataEntries, aliasMetadata)
}

func completeRehearsalMutateComponentIdentity(t *testing.T, contract map[string]any, componentID string, mutate func(map[string]any)) {
	t.Helper()
	entities := completeRehearsalMapField(t, contract, "entities", "capture")
	for _, item := range completeRehearsalSliceField(t, entities, "components", "capture entities") {
		component := completeRehearsalObject(t, item, "capture component")
		if completeRehearsalStringField(t, component, "id", "capture component") == componentID {
			mutate(completeRehearsalMapField(t, component, "identitySource", "capture component"))
			return
		}
	}
	t.Fatalf("capture component %q not found", componentID)
}

func completeRehearsalAddProfileSketchFeature(t *testing.T, contract map[string]any) {
	t.Helper()
	entities := completeRehearsalMapField(t, contract, "entities", "capture")
	features := completeRehearsalSliceField(t, entities, "features", "capture entities")
	c := newRehearsalAssert(t)
	c.require(len(features) > 0, "capture has no feature template entry")
	feature := completeRehearsalCloneJSONObject(t, completeRehearsalObject(t, features[0], "capture feature template"))
	feature["id"] = "fea.enclosure.profileSketch"
	feature["componentId"] = "cmp.enclosure"
	feature["name"] = "ProfileSketch"
	feature["displayName"] = "Profile Sketch"
	feature["cadType"] = "Sketcher::SketchObject"
	feature["identitySource"] = map[string]any{
		"kind":           "owner_scoped_key",
		"ownerScopedKey": "ProfileSketch",
		"nativeRef":      "ProfileSketch",
	}
	feature["targetability"] = map[string]any{
		"suppress": false, "unsuppress": false, "hide": false, "unhide": false, "delete": false,
	}
	entities["features"] = append(features, feature)
}

func completeRehearsalCloneJSONObject(t *testing.T, object map[string]any) map[string]any {
	t.Helper()
	data, err := json.Marshal(object)
	if err != nil {
		t.Fatalf("clone JSON object: %v", err)
	}
	var cloned map[string]any
	if err := json.Unmarshal(data, &cloned); err != nil {
		t.Fatalf("clone JSON object: %v", err)
	}
	return cloned
}
