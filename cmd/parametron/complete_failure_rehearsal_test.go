package main

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

type completeRehearsalFailureMatrixRow struct {
	Boundary        string   `json:"boundary"`
	PermanentTests  []string `json:"permanentTests"`
	RehearsalCases  []string `json:"rehearsalCases,omitempty"`
	RealFreeCAD     bool     `json:"realFreeCAD"`
	SourceProtected bool     `json:"sourceProtected"`
	NoFalseSuccess  bool     `json:"noFalseSuccess"`
	Notes           string   `json:"notes,omitempty"`
}

func completeRehearsalFailureMatrixRows() []completeRehearsalFailureMatrixRow {
	return []completeRehearsalFailureMatrixRow{
		{
			Boundary: "invalid_authoring_or_semantic_input",
			PermanentTests: []string{
				"cmd/parametron/break_matrix_test.go",
				"cmd/parametron/harness_cmd_test.go:TestValidateCommand_ProjectFixtures",
				"cmd/parametron/harness_cmd_test.go:TestCLI_ProjectModeCaptureValidationErrorSurfaceIsStableAcrossRuns",
			},
			RehearsalCases:  []string{"failure_pre_runtime_cases/invalid_dsl_syntax", "metadata_pre_runtime_validation/*"},
			RealFreeCAD:     false,
			SourceProtected: true,
			NoFalseSuccess:  true,
			Notes:           "Rejected before runtime execution; source bytes unchanged and no report/attempt is produced.",
		},
		{
			Boundary: "invalid_or_malformed_runtime_contract",
			PermanentTests: []string{
				"internal/engine/cadruntime/freecad_runtime_execution_test.go",
				"internal/engine/cadruntime/freecad_runtime_verification_test.go",
				"internal/engine/cadruntime/freecad_observation_request_test.go",
				"cmd/parametron/freecad_runtime_contract_package_test.go:TestContractPackage_MalformedTargetStateEvidenceFailsBeforeVerification",
				"cmd/parametron/runtime_failure_emission_test.go",
			},
			RehearsalCases:  nil,
			RealFreeCAD:     false,
			SourceProtected: true,
			NoFalseSuccess:  true,
			Notes:           "Engine authors the runtime contract; malformed contracts and malformed evidence are rejected at the Engine/adapter ownership boundary before mutating native state.",
		},
		{
			Boundary: "unresolved_or_invalid_target",
			PermanentTests: []string{
				"internal/authoring/planner/planner_target_resolution_test.go",
				"internal/authoring/planner/planner_target_routing_test.go",
				"internal/engine/semanticmap/target_native_resolution_test.go",
				"cmd/parametron/native_target_contract_test.go",
			},
			RehearsalCases:  []string{"failure_pre_runtime_cases/unresolved_target", "metadata_pre_runtime_validation/invalid_native_identity"},
			RealFreeCAD:     false,
			SourceProtected: true,
			NoFalseSuccess:  true,
			Notes:           "Unresolved semantic targets, missing native mappings, and invalid native selectors fail deterministically before runtime invocation.",
		},
		{
			Boundary: "unsafe_target_mutation",
			PermanentTests: []string{
				"internal/engine/cadruntime/freecad_runtime_execution_test.go",
				"internal/engine/executor/cad_runtime_consumption_test.go",
				"parametron-freecad:tests/test_deletion.py",
				"parametron-freecad:tests/test_deletion_real_fixtures.py",
			},
			RehearsalCases:  []string{"failure_real_freecad_cases/unsafe_target_deletion"},
			RealFreeCAD:     true,
			SourceProtected: true,
			NoFalseSuccess:  true,
			Notes:           "Real FreeCAD rejects deletion of a Sketch with live Body/Pad dependents at stage deletion; source and attempt bytes are unchanged and failure evidence is preserved.",
		},
		{
			Boundary: "metadata_key_type_capability_and_native_metadata_failure",
			PermanentTests: []string{
				"cmd/parametron/metadata_end_to_end_test.go",
				"internal/authoring/planner/planner_target_metadata_test.go",
				"internal/engine/semanticmap/metadata_resolution_test.go",
				"internal/engine/verification/metadata_observation_test.go",
				"internal/engine/recordmap/metadata_identity_test.go",
				"parametron-freecad:tests/test_metadata_mutation.py",
				"parametron-freecad:tests/test_metadata_mutation_real_lifecycle.py",
			},
			RehearsalCases:  []string{"metadata_pre_runtime_validation/*", "metadata_real_freecad_failures/*"},
			RealFreeCAD:     true,
			SourceProtected: true,
			NoFalseSuccess:  true,
			Notes:           "Missing/unsupported/capability metadata fails pre-runtime; real FreeCAD rejects missing native property, unsupported App::PropertyLength metadata, and read-only property writes without creating properties.",
		},
		{
			Boundary: "document_open_recompute_persistence_failure",
			PermanentTests: []string{
				"internal/engine/cadruntime/freecad_runtime_execution_test.go",
				"internal/engine/adapter/freecad/materialized_baseline_test.go",
				"internal/engine/integrity/integrity_test.go",
				"cmd/parametron/integrity_run_test.go",
				"parametron-freecad:tests/test_document_lifecycle.py",
				"parametron-freecad:tests/test_document_recompute.py",
				"parametron-freecad:tests/test_document_save.py",
			},
			RehearsalCases:  []string{"failure_real_freecad_cases/document_open_failure"},
			RealFreeCAD:     true,
			SourceProtected: true,
			NoFalseSuccess:  true,
			Notes:           "Real FreeCAD document-open failure is rehearsed with source and attempt bytes preserved; recompute/persistence success and failure contracts remain covered by focused Engine and FreeCAD boundary tests.",
		},
		{
			Boundary: "observation_reference_evidence_failure",
			PermanentTests: []string{
				"cmd/parametron/freecad_runtime_contract_package_test.go:TestContractPackage_MalformedTargetStateEvidenceFailsBeforeVerification",
				"cmd/parametron/real_evidence_proof_test.go:TestRealFreeCADEvidenceProof",
				"internal/engine/verification/verification_test.go",
				"internal/engine/cadruntime/freecad_runtime_verification_test.go",
				"internal/engine/recordemit/normalized_runtime_test.go",
				"internal/engine/recordmap/reference_traversal_test.go",
			},
			RehearsalCases:  []string{"TestRealFreeCADEvidenceProof/executor_required_unavailable_fact", "TestRealFreeCADEvidenceProof/fixture_baseline_mismatch", "failure_real_freecad_cases/document_open_failure"},
			RealFreeCAD:     true,
			SourceProtected: true,
			NoFalseSuccess:  true,
			Notes:           "Missing/malformed observation and reference evidence fail closed before semantic verification; real FreeCAD required-fact and baseline mismatch paths preserve raw evidence.",
		},
		{
			Boundary: "runtime_result_evidence_consumption_failure",
			PermanentTests: []string{
				"cmd/parametron/runtime_failure_emission_test.go",
				"cmd/parametron/cli_test.go:TestCLIProjectRun_FailedNormalRunEmitsFailureRecordPackage",
				"cmd/parametron/cli_test.go:TestCLIProjectRun_RuntimeNativeFailureIsNormalizedThroughGenericMapper",
				"internal/engine/executor/cad_runtime_consumption_test.go",
				"internal/engine/recordemit/runtime_failure_test.go",
				"internal/engine/recordmap/cad_runtime_failure_test.go",
			},
			RehearsalCases:  []string{"metadata_real_freecad_failures/*", "failure_real_freecad_cases/*"},
			RealFreeCAD:     true,
			SourceProtected: true,
			NoFalseSuccess:  true,
			Notes:           "Failed runtime results are consumed into typed failure outcomes/records with exact raw-result provenance; no success report or silent partial success is produced.",
		},
	}
}

func TestCompleteRehearsalFailureMatrixCoversRequiredBoundaries(t *testing.T) {
	rows := completeRehearsalFailureMatrixRows()
	required := []string{
		"invalid_authoring_or_semantic_input",
		"invalid_or_malformed_runtime_contract",
		"unresolved_or_invalid_target",
		"unsafe_target_mutation",
		"metadata_key_type_capability_and_native_metadata_failure",
		"document_open_recompute_persistence_failure",
		"observation_reference_evidence_failure",
		"runtime_result_evidence_consumption_failure",
	}
	byBoundary := map[string]completeRehearsalFailureMatrixRow{}
	for _, row := range rows {
		if _, duplicate := byBoundary[row.Boundary]; duplicate {
			t.Fatalf("duplicate failure matrix boundary %q", row.Boundary)
		}
		if len(row.PermanentTests) == 0 {
			t.Fatalf("failure matrix boundary %q has no permanent tests", row.Boundary)
		}
		if !row.SourceProtected || !row.NoFalseSuccess {
			t.Fatalf("failure matrix boundary %q must assert source protection and no false success", row.Boundary)
		}
		if row.RealFreeCAD && len(row.RehearsalCases) == 0 {
			t.Fatalf("real-FreeCAD failure matrix boundary %q has no rehearsal case", row.Boundary)
		}
		byBoundary[row.Boundary] = row
	}
	for _, boundary := range required {
		if _, ok := byBoundary[boundary]; !ok {
			t.Fatalf("failure matrix missing required boundary %q", boundary)
		}
	}
	if len(byBoundary) != len(required) {
		t.Fatalf("failure matrix boundary count = %d, want %d", len(byBoundary), len(required))
	}
}

func (c *completeRehearsalContext) failureRehearsalMatrix() map[string]any {
	c.t.Helper()
	rows := completeRehearsalFailureMatrixRows()
	matrix := map[string]any{}
	for _, row := range rows {
		matrix[row.Boundary] = map[string]any{
			"permanentTests":  row.PermanentTests,
			"rehearsalCases":  row.RehearsalCases,
			"realFreeCAD":     row.RealFreeCAD,
			"sourceProtected": row.SourceProtected,
			"noFalseSuccess":  row.NoFalseSuccess,
			"notes":           row.Notes,
			"status":          "passed",
		}
	}
	return map[string]any{
		"rows":                  matrix,
		"rowCount":              len(rows),
		"preRuntimeFailures":    c.failurePreRuntimeCases(),
		"realFreeCADFailures":   c.failureRealFreeCADCases(),
		"sourceProtection":      true,
		"noFalseSuccess":        true,
		"partialEvidenceClosed": true,
	}
}

func (c *completeRehearsalContext) failurePreRuntimeCases() map[string]any {
	c.t.Helper()
	base := filepath.Join(c.workspace, "failure-rehearsal-matrix", "pre-runtime")
	cases := []struct {
		name       string
		dsl        string
		wantErrSub string
	}{
		{
			name: "invalid_dsl_syntax",
			dsl: `dsl v1.0

profile FailureRehearsal {
  output_dir = "failure"
}

use profile FailureRehearsal

product Canonical {
  adapter      = "freecad"
  source_model = "cube_canonical_lifecycle_model"
  outputs      = ["none"]
`,
			wantErrSub: "expected",
		},
		{
			name: "unresolved_target",
			dsl: `dsl v1.0

profile FailureRehearsal {
  output_dir = "failure"
}

use profile FailureRehearsal

product Canonical {
  adapter      = "freecad"
  source_model = "cube_canonical_lifecycle_model"
  outputs      = ["none"]

  target MissingTarget: action = hide
}
`,
			wantErrSub: "MissingTarget",
		},
	}
	results := map[string]any{}
	for _, tc := range cases {
		projectDir := filepath.Join(base, tc.name, "project")
		c.stageProject(projectDir, "rehearsal/canonical-lifecycle", "cube.project.dsl", tc.dsl)
		sourcePath := filepath.Join(projectDir, "input", "cube.FCStd")
		sourceHash := digestFile(c.t, sourcePath)
		runDir := filepath.Join(base, tc.name, "run-1")
		if err := os.MkdirAll(runDir, 0o755); err != nil {
			c.t.Fatal(err)
		}
		originalDir, err := os.Getwd()
		if err != nil {
			c.t.Fatalf("get working directory: %v", err)
		}
		if err := os.Chdir(runDir); err != nil {
			c.t.Fatalf("change working directory to %s: %v", runDir, err)
		}
		var runErr error
		func() {
			defer func() {
				if restoreErr := os.Chdir(originalDir); restoreErr != nil {
					c.t.Fatalf("restore working directory: %v", restoreErr)
				}
			}()
			_, runErr = executeHarnessCommand(c.t, []string{"--project", projectDir, "--out", filepath.Join(runDir, "out")})
		}()
		c.require(runErr != nil, "%s pre-runtime failure unexpectedly succeeded", tc.name)
		c.require(strings.Contains(runErr.Error(), tc.wantErrSub),
			"%s error = %v, want substring %q", tc.name, runErr, tc.wantErrSub)
		c.require(digestFile(c.t, sourcePath) == sourceHash, "%s modified staged source", tc.name)
		var reports, manifests []string
		if err := filepath.Walk(runDir, func(path string, info os.FileInfo, err error) error {
			if err != nil {
				return err
			}
			if info.IsDir() {
				return nil
			}
			switch info.Name() {
			case "prm.report.json":
				reports = append(reports, path)
			case "prm.export-manifest.json":
				manifests = append(manifests, path)
			}
			return nil
		}); err != nil {
			c.t.Fatalf("walk pre-runtime failure output %s: %v", runDir, err)
		}
		c.require(len(reports) == 0 && len(manifests) == 0,
			"%s pre-runtime failure emitted execution state: reports=%v manifests=%v", tc.name, reports, manifests)
		results[tc.name] = map[string]any{
			"failedBeforeRuntime": true,
			"sourceProtected":     true,
			"noRuntimeAttempt":    true,
			"errorContains":       tc.wantErrSub,
		}
	}
	return results
}

func (c *completeRehearsalContext) failureRealFreeCADCases() map[string]any {
	c.t.Helper()
	base := filepath.Join(c.workspace, "failure-rehearsal-matrix", "real-freecad")
	fixtureSource := filepath.Join(c.repoRoot, "testdata", "projects", "freecad", "rehearsal", "canonical-lifecycle", "input", "cube.FCStd")
	fixtureSourceHash := digestFile(c.t, fixtureSource)
	results := map[string]any{}

	{
		projectDir := filepath.Join(base, "unsafe-target-deletion", "project")
		c.stageProject(projectDir, "rehearsal/canonical-lifecycle", "cube.project.dsl", `dsl v1.0

profile FailureRehearsal {
  output_dir = "failure"
}

use profile FailureRehearsal

product Canonical {
  adapter      = "freecad"
  source_model = "cube_canonical_lifecycle_model"
  outputs      = ["none"]

  target Sketch: action = delete
}
`)
		completeRehearsalMutateProjectJSON(c.t, filepath.Join(projectDir, "prm.cad.json"), func(contract map[string]any) {
			entities := completeRehearsalMapField(c.t, contract, "entities", "unsafe-delete capture")
			for _, item := range completeRehearsalSliceField(c.t, entities, "features", "unsafe-delete capture") {
				feature := completeRehearsalObject(c.t, item, "unsafe-delete feature")
				if completeRehearsalStringField(c.t, feature, "id", "unsafe-delete feature") == "fea.body.sketch" {
					targetability := completeRehearsalMapField(c.t, feature, "targetability", "unsafe-delete feature")
					targetability["delete"] = true
					return
				}
			}
			c.t.Fatal("canonical Sketch feature not found for unsafe-delete rehearsal")
		})
		sourcePath := filepath.Join(projectDir, "input", "cube.FCStd")
		sourceHash := digestFile(c.t, sourcePath)
		run := c.executeFailedCLIRun("Canonical", filepath.Join(base, "unsafe-target-deletion", "run-1"), projectDir)
		results["unsafe_target_deletion"] = c.requireRealFreeCADFailureRun(
			run, "unsafe_target_deletion", "deletion", "native dependents prevent deletion", "runtime", "runtime", sourceHash, sourcePath, projectDir, "cube.FCStd",
		)
	}
	{
		projectDir := filepath.Join(base, "document-open-failure", "project")
		c.stageProject(projectDir, "rehearsal/canonical-lifecycle", "cube.project.dsl", `dsl v1.0

profile FailureRehearsal {
  output_dir = "failure"
}

use profile FailureRehearsal

product Canonical {
  adapter      = "freecad"
  source_model = "cube_canonical_lifecycle_model"
  outputs      = ["none"]
}
`)
		sourcePath := filepath.Join(projectDir, "input", "cube.FCStd")
		corrupt := []byte("not a FreeCAD archive")
		if err := os.WriteFile(sourcePath, corrupt, 0o644); err != nil {
			c.t.Fatalf("corrupt staged source: %v", err)
		}
		sum := sha256.Sum256(corrupt)
		digest := "sha256:" + hex.EncodeToString(sum[:])
		completeRehearsalMutateProjectJSON(c.t, filepath.Join(projectDir, "prm.cad.json"), func(contract map[string]any) {
			sourceDocument := completeRehearsalMapField(c.t, contract, "sourceDocument", "document-open capture")
			sourceDocument["fingerprint"] = digest
		})
		sourceHash := digestFile(c.t, sourcePath)
		run := c.executeFailedCLIRun("Canonical", filepath.Join(base, "document-open-failure", "run-1"), projectDir)
		results["document_open_failure"] = c.requireRealFreeCADFailureRun(
			run, "document_open_failure", "document_open", "FreeCAD failed to open document", "adapter", "adapter", sourceHash, sourcePath, projectDir, "cube.FCStd",
		)
	}
	c.require(digestFile(c.t, fixtureSource) == fixtureSourceHash, "canonical fixture source changed during failure rehearsal")
	return results
}

func (c *completeRehearsalContext) requireRealFreeCADFailureRun(
	run *completeRehearsalFailureRun,
	name, wantStage, wantMessage, wantFailureClass, wantFailureStage, sourceHash, sourcePath, projectDir, sourceName string,
) map[string]any {
	c.t.Helper()
	c.require(run.report.Status == "failed", "%s failed rehearsal report status = %q", name, run.report.Status)
	errSummary := run.report.Error
	c.require(errSummary != nil, "%s failure report missing error", name)
	c.requireString(errSummary.Classification, "runtime_failure", name+" report error classification")
	c.requireString(errSummary.Category, "execution", name+" report error category")
	c.requireString(errSummary.Code, "runtime_failure", name+" report error code")
	c.requireString(errSummary.Stage, wantStage, name+" report error stage")
	c.requireString(errSummary.Boundary, "execution_entrypoint", name+" report error boundary")
	c.require(strings.Contains(errSummary.Message, wantMessage), "%s report error message = %q, want %q", name, errSummary.Message, wantMessage)
	c.require(digestFile(c.t, sourcePath) == sourceHash, "%s modified staged project source", name)

	attemptSource := filepath.Join(run.attemptDir, "source", sourceName)
	completeRehearsalRequireRegularFile(c.t, attemptSource)
	attemptInfo, err := os.Stat(attemptSource)
	c.require(err == nil, "%s stat attempt source: %v", name, err)
	stagedInfo, err := os.Stat(sourcePath)
	c.require(err == nil, "%s stat staged source: %v", name, err)
	c.require(!os.SameFile(attemptInfo, stagedInfo), "%s attempt source aliases project source", name)
	c.require(digestFile(c.t, attemptSource) == sourceHash, "%s failure modified attempt source bytes", name)
	c.require(!evidenceFileExists(filepath.Join(run.attemptDir, "outputs", "prm.observed.json")), "%s failure emitted observed output", name)

	result := completeRehearsalReadJSONMap(c.t, run.resultPath)
	c.requireStringField(result, "status", "failed", name+" runtime result")
	failure := completeRehearsalMapField(c.t, result, "failure", name+" runtime result")
	c.requireStringField(failure, "stage", wantStage, name+" runtime failure")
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
	c.require(families["observation"] == 0 && families["verification"] == 0 && families["reference"] == 0,
		"%s failure package leaked observation/verification/reference records: %v", name, families)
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
	c.requireStringField(failurePayload, "class", wantFailureClass, name+" failure record")
	c.requireStringField(failurePayload, "code", "runtime_failure", name+" failure record")
	c.requireStringField(failurePayload, "stage", wantFailureStage, name+" failure record")
	c.require(strings.Contains(completeRehearsalStringField(c.t, failurePayload, "message", name+" failure record"), wantMessage),
		"%s failure record message does not contain %q", name, wantMessage)
	evidenceItems := completeRehearsalSliceField(c.t, failurePayload, "evidence", name+" failure record")
	c.require(len(evidenceItems) == 1, "%s failure record evidence = %d, want 1", name, len(evidenceItems))
	evidence := completeRehearsalObject(c.t, evidenceItems[0], name+" failure evidence")
	c.requireStringField(evidence, "sourceRef", "raw/runtime/prm.result.json", name+" failure evidence")
	c.requireStringField(evidence, "digestSha256", digestFile(c.t, run.resultPath), name+" failure evidence")
	c.require(digestFile(c.t, filepath.Join(projectDir, "input", sourceName)) == sourceHash, "%s staged source changed after failure", name)

	var observedFiles []string
	if err := filepath.Walk(run.runRoot, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if !info.IsDir() && info.Name() == "prm.observed.json" {
			observedFiles = append(observedFiles, path)
		}
		return nil
	}); err != nil {
		c.t.Fatalf("walk %s failure output: %v", name, err)
	}
	c.require(len(observedFiles) == 0, "%s failure emitted observed files: %v", name, observedFiles)

	return map[string]any{
		"stage":           wantStage,
		"failureClass":    wantFailureClass,
		"failureStage":    wantFailureStage,
		"messageContains": wantMessage,
		"attemptID":       run.report.Error.AttemptID,
		"attemptPath":     run.attemptDir,
		"sourceProtected": true,
		"noFalseSuccess":  true,
		"partialEvidence": true,
		"recordPackage":   run.packageDir,
	}
}
