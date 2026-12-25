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

// #94 complete real-FreeCAD rehearsal. This harness is opt-in and requires the
// production parametron-freecad launcher plus a FreeCAD 1.1.4 host:
//
//	PARAMETRON_FREECAD_COMPLETE_REHEARSAL=1 \
//	PARAMETRON_FREECAD_RUNTIME=/path/to/bin/parametron-freecad \
//	PARAMETRON_FREECAD_REPO=/path/to/parametron-freecad \
//	go test ./cmd/parametron -run '^TestRealFreeCADCompleteRehearsal$' -count=1 -v
//
// Every scenario runs through the normal project-mode CLI path from fresh
// staged copies of committed real FreeCAD capture fixtures. It never
// substitutes a controlled runtime participant.
const (
	completeRehearsalGateEnv      = "PARAMETRON_FREECAD_COMPLETE_REHEARSAL"
	completeRehearsalRuntimeEnv   = "PARAMETRON_FREECAD_RUNTIME"
	completeRehearsalRepoEnv      = "PARAMETRON_FREECAD_REPO"
	completeRehearsalWorkspaceEnv = "PARAMETRON_FREECAD_COMPLETE_REHEARSAL_WORKSPACE"
	completeRehearsalReportEnv    = "PARAMETRON_FREECAD_COMPLETE_REHEARSAL_REPORT"
	completeRehearsalGateCommand  = "nix develop --command env PARAMETRON_FREECAD_COMPLETE_REHEARSAL=1 PARAMETRON_FREECAD_RUNTIME=<wrapper> PARAMETRON_FREECAD_REPO=<parametron-freecad> go test ./cmd/parametron -run '^TestRealFreeCADCompleteRehearsal$' -count=1 -v"
)

const (
	completeRehearsalCanonicalDSL = `dsl v1.0

profile CubeRehearsal {
  output_dir = "cube"
  metadata_enabled = true
}

use profile CubeRehearsal

product CubeBox {
  adapter      = "freecad"
  source_model = "cube_canonical_lifecycle_model"
  outputs      = ["none"]

  param variant: string = "large"

  let derivedLength = table_cell("cube_variants", variant, "boxLength")
  param boxLength: number = derivedLength
  param boxWidth: number = table_cell("cube_variants", variant, "boxWidth")
  param boxHeight: number = table_cell("cube_variants", variant, "boxHeight")
  param holeDia: number = table_cell("cube_variants", variant, "holeDia")
  param boxChamfer: number = table_cell("cube_variants", variant, "boxChamfer")

  let suppressFillet = boxHeight > 50
  target Body: action = unhide
  target Body001: action = unhide
  target Chamfer: action = unhide
  target Pad002: action = unhide
  target Fillet: action = suppressFillet ? suppress : keep
  target Pocket001: action = unsuppress
  target Body003: action = hide
  target Body002: action = delete
}
`

	completeRehearsalTargetDSL = `dsl v1.0

profile TargetIdentityRehearsal {
  output_dir = "targets"
}

use profile TargetIdentityRehearsal

product TargetIdentity {
  adapter      = "freecad"
  source_model = "metadata_coexistence_model"
  outputs      = ["none"]

  target Enclosure: action = hide
  target Pad: action = suppress
  target SacrificialMarker: action = delete
}
`
)

type completeRehearsalContext struct {
	t         *testing.T
	runtime   string
	repo      string
	repoRoot  string
	workspace string
	report    completeRehearsalReport
}

type completeRehearsalReport struct {
	SchemaVersion  string                        `json:"schemaVersion"`
	Status         string                        `json:"status"`
	Runtime        string                        `json:"runtime,omitempty"`
	FreeCADRepo    string                        `json:"freecadRepo,omitempty"`
	FreeCADVersion []string                      `json:"freecadVersion,omitempty"`
	Scenarios      []completeRehearsalScenario   `json:"scenarios"`
	Diagnostics    *completeRehearsalDiagnostics `json:"diagnostics,omitempty"`
}

type completeRehearsalScenario struct {
	Name       string         `json:"name"`
	Status     string         `json:"status"`
	EnginePath string         `json:"enginePath"`
	Facts      map[string]any `json:"facts,omitempty"`
}

type completeRehearsalDiagnostics struct {
	Message string `json:"message"`
}

type completeRehearsalCLIReport struct {
	Status   string                     `json:"status"`
	PlanHash string                     `json:"planHash"`
	Jobs     []completeRehearsalJob     `json:"jobs"`
	Error    *completeRehearsalCLIError `json:"error,omitempty"`
}

type completeRehearsalCLIError struct {
	Message        string `json:"message"`
	Classification string `json:"classification"`
	ProductID      string `json:"productId"`
	StepID         string `json:"stepId"`
	Boundary       string `json:"boundary"`
	Category       string `json:"category"`
	Code           string `json:"code"`
	Stage          string `json:"stage"`
	RetryCount     int    `json:"retryCount"`
	AttemptID      string `json:"attemptId"`
}

type completeRehearsalJob struct {
	JobID      string                  `json:"jobId"`
	ProductKey string                  `json:"productKey"`
	Steps      []completeRehearsalStep `json:"steps"`
}

type completeRehearsalStep struct {
	Index    int    `json:"index"`
	Type     string `json:"type"`
	Status   string `json:"status"`
	Attempts int    `json:"attempts"`
}

type completeRehearsalRun struct {
	runDir                  string
	runRoot                 string
	projectDir              string
	reportPath              string
	report                  completeRehearsalCLIReport
	attemptDir              string
	manifestPath            string
	verificationPath        string
	resultPath              string
	traversalRequestPath    string
	observedPath            string
	traversalPath           string
	integrityEvidencePath   string
	integrityRequestPath    string
	packageDir              string
	packageManifestPath     string
	productManifestPath     string
	csvPath                 string
	reportArtifactStorePath string
	metadataPath            string
}

func TestRealFreeCADCompleteRehearsal(t *testing.T) {
	if os.Getenv(completeRehearsalGateEnv) != "1" {
		t.Skipf("real FreeCAD complete rehearsal is opt-in; run: %s", completeRehearsalGateCommand)
	}
	runtime := os.Getenv(completeRehearsalRuntimeEnv)
	repo := os.Getenv(completeRehearsalRepoEnv)
	if runtime == "" || !filepath.IsAbs(runtime) {
		t.Fatalf("%s must be a canonical absolute launcher path", completeRehearsalRuntimeEnv)
	}
	if repo == "" || !filepath.IsAbs(repo) {
		t.Fatalf("%s must be a canonical absolute repository path", completeRehearsalRepoEnv)
	}
	if info, err := os.Stat(runtime); err != nil || info.Mode()&0o111 == 0 {
		t.Fatalf("launcher is not executable: %s", runtime)
	}
	if info, err := os.Stat(repo); err != nil || !info.IsDir() {
		t.Fatalf("FreeCAD repository is unavailable: %s", repo)
	}

	workspace := os.Getenv(completeRehearsalWorkspaceEnv)
	if workspace == "" {
		workspace = t.TempDir()
	}
	if err := os.MkdirAll(workspace, 0o755); err != nil {
		t.Fatal(err)
	}
	reportPath := os.Getenv(completeRehearsalReportEnv)
	if reportPath == "" {
		reportPath = filepath.Join(workspace, "complete-rehearsal-report.json")
	}

	c := &completeRehearsalContext{
		t:         t,
		runtime:   runtime,
		repo:      repo,
		repoRoot:  findRepoRoot(t),
		workspace: workspace,
		report: completeRehearsalReport{
			SchemaVersion: "1.0",
			Status:        "passed",
			Runtime:       runtime,
			FreeCADRepo:   repo,
			Scenarios:     []completeRehearsalScenario{},
		},
	}
	t.Cleanup(func() {
		if t.Failed() {
			c.report.Status = "failed"
			c.report.Diagnostics = &completeRehearsalDiagnostics{Message: "real FreeCAD complete rehearsal failed; see go test diagnostics"}
		}
		data, err := json.MarshalIndent(c.report, "", "  ")
		if err != nil {
			return
		}
		if writeErr := os.WriteFile(reportPath, append(data, '\n'), 0o644); writeErr != nil {
			t.Logf("write complete rehearsal report: %v", writeErr)
		}
	})

	c.validateFixtureSync()
	t.Setenv(completeRehearsalRuntimeEnv, runtime)

	version, host := c.smoke()
	c.report.FreeCADVersion = version
	c.require(host == "freecadcmd", "unexpected launcher host %q", host)

	c.record("canonical_lifecycle_complete", "normal-cli-project", c.canonicalLifecycleComplete())
	c.record("semantic_native_target_identity", "normal-cli-project", c.semanticNativeTargetIdentity())
	c.record("metadata_coexistence_complete", "normal-cli-project", c.metadataCoexistenceComplete())
	c.record("metadata_pre_runtime_validation", "normal-cli-project", c.metadataPreRuntimeValidation())
	c.record("metadata_real_freecad_failures", "normal-cli-project", c.metadataRuntimeFailures())
	c.record("drawing_capture_relationships", "normal-cli-project", c.drawingCaptureRelationships())
	c.record("failure_rehearsal_matrix", "normal-cli-project", c.failureRehearsalMatrix())
}

func (c *completeRehearsalContext) record(name, enginePath string, facts map[string]any) {
	c.t.Helper()
	c.report.Scenarios = append(c.report.Scenarios, completeRehearsalScenario{
		Name:       name,
		Status:     "passed",
		EnginePath: enginePath,
		Facts:      facts,
	})
}

func (c *completeRehearsalContext) require(condition bool, format string, args ...any) {
	c.t.Helper()
	if !condition {
		c.t.Fatalf(format, args...)
	}
}

func (c *completeRehearsalContext) smoke() ([]string, string) {
	c.t.Helper()
	completed := runEvidenceProofCommand(c.t, c.workspace, c.runtime, "smoke")
	var payload struct {
		Status         string   `json:"status"`
		Host           string   `json:"host"`
		FreeCADVersion []string `json:"freecadVersion"`
	}
	if err := json.Unmarshal([]byte(completed.stdout), &payload); err != nil {
		c.t.Fatalf("decode FreeCAD smoke: %v\n%s", err, completed.stdout)
	}
	c.require(payload.Status == "ok", "FreeCAD smoke status = %q", payload.Status)
	c.require(len(payload.FreeCADVersion) >= 3 &&
		payload.FreeCADVersion[0] == "1" &&
		payload.FreeCADVersion[1] == "1" &&
		payload.FreeCADVersion[2] == "4",
		"FreeCAD version = %v, want 1.1.4", payload.FreeCADVersion)
	return payload.FreeCADVersion, payload.Host
}

func (c *completeRehearsalContext) validateFixtureSync() {
	c.t.Helper()
	fixtures := []struct {
		name           string
		repoRelative   string
		engineRelative string
		files          []string
	}{
		{
			name:           "canonical-lifecycle",
			repoRelative:   "tests/fixtures/canonical_lifecycle",
			engineRelative: "canonical-lifecycle",
			files: []string{
				"cube.project.dsl",
				"input/cube.FCStd",
				"prm.cad.json",
				"prm.project.json",
				"prm.semantic-map.json",
				"tables/cube_variants.json",
			},
		},
		{
			name:           "metadata-coexistence",
			repoRelative:   "tests/fixtures/metadata_mutation",
			engineRelative: "metadata-coexistence",
			files: []string{
				"input/metadata-coexistence.FCStd",
				"metadata.project.dsl",
				"prm.cad.json",
				"prm.project.json",
				"prm.semantic-map.json",
			},
		},
	}
	for _, fixture := range fixtures {
		for _, rel := range fixture.files {
			repoPath := filepath.Join(c.repo, filepath.FromSlash(fixture.repoRelative), filepath.FromSlash(rel))
			enginePath := filepath.Join(c.repoRoot, "testdata", "projects", "freecad", "rehearsal", fixture.engineRelative, filepath.FromSlash(rel))
			repoData, err := os.ReadFile(repoPath)
			if err != nil {
				c.t.Fatalf("FreeCAD fixture unavailable: %s: %v", repoPath, err)
			}
			engineData, err := os.ReadFile(enginePath)
			if err != nil {
				c.t.Fatalf("Engine rehearsal fixture unavailable: %s: %v", enginePath, err)
			}
			if strings.HasSuffix(rel, ".FCStd") && !bytes.HasPrefix(repoData, []byte("PK")) {
				c.t.Fatalf("FreeCAD fixture %s is not a real FCStd archive; fetch Git LFS objects", repoPath)
			}
			if !bytes.Equal(repoData, engineData) {
				c.t.Fatalf("Engine fixture %s is out of sync with FreeCAD fixture %s", enginePath, repoPath)
			}
		}
	}
}

func (c *completeRehearsalContext) stageProject(dest, fixtureRelative, dslName, dsl string) string {
	c.t.Helper()
	fixture := filepath.Join(c.repoRoot, "testdata", "projects", "freecad", fixtureRelative)
	if err := os.MkdirAll(dest, 0o755); err != nil {
		c.t.Fatal(err)
	}
	copyEvidenceProofTree(c.t, fixture, dest)
	if dsl != "" {
		if err := os.WriteFile(filepath.Join(dest, dslName), []byte(dsl), 0o644); err != nil {
			c.t.Fatalf("write staged rehearsal DSL: %v", err)
		}
	}
	return dest
}

func (c *completeRehearsalContext) executeCLIRun(productKey, runDir, projectDir string, overrides []string) *completeRehearsalRun {
	c.t.Helper()
	if err := os.MkdirAll(runDir, 0o755); err != nil {
		c.t.Fatal(err)
	}
	args := []string{
		"--project", projectDir,
		"--out", filepath.Join(runDir, "out"),
	}
	for _, override := range overrides {
		args = append(args, "--set", override)
	}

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
	if runErr != nil {
		c.t.Fatalf("normal CLI project run failed: %v\nstdout:\n%s", runErr, stdout)
	}

	reportPath := completeRehearsalFindSingleFile(c.t, runDir, "prm.report.json", func(path string) bool {
		return !strings.Contains(filepath.ToSlash(path), "/parametron-record-package/")
	})
	report := completeRehearsalParseReport(c.t, reportPath)
	runRoot := filepath.Dir(reportPath)
	c.require(report.Status == "success", "run %s report status = %q", runDir, report.Status)
	c.require(strings.TrimSpace(report.PlanHash) != "", "run %s missing plan hash", runDir)
	c.require(len(report.Jobs) == 1, "run %s jobs = %d, want 1", runDir, len(report.Jobs))
	c.require(strings.TrimSpace(report.Jobs[0].JobID) != "", "run %s missing job id", runDir)
	runtimeStepFound := false
	for _, step := range report.Jobs[0].Steps {
		if step.Type == "RunCADRuntime" {
			runtimeStepFound = true
			c.require(step.Status == "success", "run %s runtime step status = %q", runDir, step.Status)
			c.require(step.Attempts == 1, "run %s runtime attempts = %d, want 1", runDir, step.Attempts)
		}
	}
	c.require(runtimeStepFound, "run %s report has no RunCADRuntime step", runDir)

	attemptDir := completeRehearsalFindAttemptDir(c.t, runRoot)
	run := &completeRehearsalRun{
		runDir:                  runDir,
		runRoot:                 runRoot,
		projectDir:              projectDir,
		reportPath:              reportPath,
		report:                  report,
		attemptDir:              attemptDir,
		manifestPath:            filepath.Join(attemptDir, "prm.export-manifest.json"),
		verificationPath:        filepath.Join(attemptDir, "prm.verification.json"),
		resultPath:              filepath.Join(attemptDir, "prm.result.json"),
		traversalRequestPath:    filepath.Join(attemptDir, "prm.reference-traversal-request.json"),
		observedPath:            filepath.Join(attemptDir, "outputs", "prm.observed.json"),
		traversalPath:           filepath.Join(attemptDir, "outputs", "prm.reference-traversal.json"),
		integrityEvidencePath:   filepath.Join(attemptDir, "outputs", "prm.integrity-evidence.json"),
		productManifestPath:     filepath.Join(runRoot, "products", productKey, "prm.export-manifest.json"),
		csvPath:                 filepath.Join(runRoot, "products", productKey, productKey+".csv"),
		reportArtifactStorePath: filepath.Join(runRoot, "prm.artifact-store-manifest.json"),
		metadataPath:            filepath.Join(runRoot, "prm.metadata.json"),
	}
	run.integrityRequestPath = completeRehearsalFindSingleFile(c.t, runRoot, "prm.integrity-request.json", nil)
	run.packageManifestPath = completeRehearsalFindSingleFile(c.t, runRoot, "prm.record-package.json", nil)
	run.packageDir = filepath.Dir(run.packageManifestPath)
	for _, path := range []string{
		run.manifestPath,
		run.verificationPath,
		run.resultPath,
		run.traversalRequestPath,
		run.observedPath,
		run.traversalPath,
		run.integrityEvidencePath,
		run.integrityRequestPath,
		run.packageManifestPath,
		run.productManifestPath,
		run.csvPath,
		run.reportArtifactStorePath,
		run.metadataPath,
	} {
		completeRehearsalRequireRegularFile(c.t, path)
	}
	completeRehearsalRequireCanonicalFilenames(c.t, runRoot)
	return run
}

func (c *completeRehearsalContext) canonicalLifecycleComplete() map[string]any {
	c.t.Helper()
	base := filepath.Join(c.workspace, "canonical-lifecycle")
	projectDir := filepath.Join(base, "project")
	c.stageProject(projectDir, "rehearsal/canonical-lifecycle", "cube.project.dsl", completeRehearsalCanonicalDSL)

	fixtureSource := filepath.Join(c.repoRoot, "testdata", "projects", "freecad", "rehearsal", "canonical-lifecycle", "input", "cube.FCStd")
	fixtureSourceHash := digestFile(c.t, fixtureSource)
	sourcePath := filepath.Join(projectDir, "input", "cube.FCStd")
	sourceHash := digestFile(c.t, sourcePath)
	c.require(sourceHash == fixtureSourceHash, "staged canonical source drifted from fixture")

	first := c.executeCLIRun("CubeBox", filepath.Join(base, "run-1"), projectDir, []string{"derivedLength=90"})
	c.requireCanonicalRun(first, sourceHash, projectDir)
	second := c.executeCLIRun("CubeBox", filepath.Join(base, "run-2"), projectDir, []string{"derivedLength=90"})
	c.requireCanonicalRun(second, sourceHash, projectDir)
	repeatability := c.requireRehearsalRepeatability(first, second)

	c.require(digestFile(c.t, sourcePath) == sourceHash, "staged project source changed during canonical rehearsal")
	c.require(digestFile(c.t, fixtureSource) == fixtureSourceHash, "committed canonical fixture source changed during rehearsal")

	return map[string]any{
		"fixture":                  "testdata/projects/freecad/rehearsal/canonical-lifecycle",
		"fixtureSourceSHA256":      fixtureSourceHash,
		"fixtureCaptureSHA256":     digestFile(c.t, filepath.Join(projectDir, "prm.cad.json")),
		"fixtureSemanticMapSHA256": digestFile(c.t, filepath.Join(projectDir, "prm.semantic-map.json")),
		"letOverride":              "derivedLength=90",
		"effectiveBoxLength":       90,
		"planHash":                 first.report.PlanHash,
		"jobID":                    first.report.Jobs[0].JobID,
		"attemptPath":              first.attemptDir,
		"recordPackage":            first.packageDir,
		"verificationOutcome":      "pass",
		"determinism":              repeatability,
	}
}

func (c *completeRehearsalContext) requireCanonicalRun(run *completeRehearsalRun, sourceHash, projectDir string) {
	c.t.Helper()
	stagedSource := filepath.Join(projectDir, "input", "cube.FCStd")
	attemptSource := filepath.Join(run.attemptDir, "source", "cube.FCStd")
	completeRehearsalRequireRegularFile(c.t, attemptSource)
	c.require(digestFile(c.t, stagedSource) == sourceHash, "staged source changed before assertion")
	c.require(digestFile(c.t, attemptSource) != sourceHash, "persisted working copy did not capture applied configuration")
	attemptSourceInfo, err := os.Stat(attemptSource)
	c.require(err == nil, "stat attempt source: %v", err)
	stagedSourceInfo, err := os.Stat(stagedSource)
	c.require(err == nil, "stat staged source: %v", err)
	c.require(!os.SameFile(attemptSourceInfo, stagedSourceInfo), "attempt source aliases project source")

	manifestRaw := readEvidenceProofFile(c.t, run.manifestPath)
	c.require(!bytes.Contains(manifestRaw, []byte("derivedLength")), "let binding leaked into runtime manifest")
	manifest := completeRehearsalReadJSONMap(c.t, run.manifestPath)
	c.requireStringField(manifest, "schemaVersion", "1.0", "manifest")
	c.requireStringField(manifest, "sourceDocument", "source/cube.FCStd", "manifest")
	c.require(len(completeRehearsalSliceField(c.t, manifest, "outputs", "manifest")) == 0, "manifest outputs must be empty")
	c.require(manifest["assemblyMutations"] == nil, "manifest must not contain assemblyMutations")
	assignments := completeRehearsalIndexObjects(c.t, completeRehearsalSliceField(c.t, manifest, "parameterAssignments", "manifest"), "target", "manifest.parameterAssignments")
	c.require(len(assignments) == 5, "parameter assignments = %d, want 5", len(assignments))
	for target, want := range map[string]float64{
		"VarSet.boxChamfer": 5,
		"VarSet.boxHeight":  60,
		"VarSet.boxLength":  90,
		"VarSet.boxWidth":   50,
		"VarSet.holeDia":    18,
	} {
		entry, ok := assignments[target]
		c.require(ok, "manifest missing parameter assignment %q", target)
		c.requireNumberField(entry, "value", want, "manifest parameter "+target)
		c.requireStringField(entry, "valueKind", "float", "manifest parameter "+target)
	}

	partMutations := completeRehearsalMapField(c.t, manifest, "partMutations", "manifest")
	suppression := completeRehearsalIndexObjects(c.t, completeRehearsalSliceField(c.t, partMutations, "suppression", "partMutations"), "object", "partMutations.suppression")
	c.require(len(suppression) == 2, "suppression mutations = %d, want 2", len(suppression))
	c.requireBoolField(suppression["Fillet"], "suppressed", true, "Fillet suppression")
	c.requireBoolField(suppression["Pocket001"], "suppressed", false, "Pocket001 suppression")
	visibility := completeRehearsalIndexObjects(c.t, completeRehearsalSliceField(c.t, partMutations, "visibility", "partMutations"), "object", "partMutations.visibility")
	c.require(len(visibility) == 5, "visibility mutations = %d, want 5", len(visibility))
	for name, want := range map[string]bool{"Body": true, "Body001": true, "Body003": false, "Chamfer": true, "Pad002": true} {
		c.requireBoolField(visibility[name], "visible", want, name+" visibility")
	}
	deletion := completeRehearsalIndexObjects(c.t, completeRehearsalSliceField(c.t, partMutations, "deletion", "partMutations"), "object", "partMutations.deletion")
	c.require(len(deletion) == 1 && deletion["Body002"] != nil, "deletion mutation must target Body002")

	verificationRaw := readEvidenceProofFile(c.t, run.verificationPath)
	c.require(!bytes.Contains(verificationRaw, []byte("derivedLength")), "let binding leaked into verification request")
	verification := completeRehearsalReadJSONMap(c.t, run.verificationPath)
	observe := completeRehearsalMapField(c.t, verification, "observe", "verification")
	c.requireBoolField(observe, "components", false, "observe.components")
	c.requireBoolField(observe, "parameters", true, "observe.parameters")
	c.requireBoolField(observe, "metadata", true, "observe.metadata")
	c.requireBoolField(observe, "references", true, "observe.references")
	c.requireBoolField(observe, "targetState", true, "observe.targetState")
	checks := completeRehearsalMapField(c.t, verification, "checks", "verification")
	c.requireBoolField(completeRehearsalMapField(c.t, checks, "parameters", "checks"), "enabled", true, "checks.parameters")
	expected := completeRehearsalMapField(c.t, verification, "expected", "verification")
	expectedParameters := completeRehearsalIndexObjects(c.t, completeRehearsalSliceField(c.t, expected, "parameters", "expected"), "name", "expected.parameters")
	c.require(len(expectedParameters) == 5, "expected parameters = %d, want 5", len(expectedParameters))
	for name, want := range map[string]float64{"boxLength": 90, "boxWidth": 50, "boxHeight": 60, "holeDia": 18, "boxChamfer": 5} {
		entry, ok := expectedParameters[name]
		c.require(ok, "expected parameter %q missing", name)
		c.requireNumberField(entry, "value", want, "expected parameter "+name)
		c.requireStringField(entry, "unit", "mm", "expected parameter "+name)
	}
	expectedMetadata := completeRehearsalIndexObjects(c.t, completeRehearsalSliceField(c.t, expected, "metadata", "expected"), "key", "expected.metadata")
	c.requireStringField(expectedMetadata["working_copy_sha256"], "value", sourceHash, "expected working-copy metadata")
	expectedReferences := completeRehearsalIndexObjects(c.t, completeRehearsalSliceField(c.t, expected, "references", "expected"), "kind", "expected.references")
	c.requireStringField(expectedReferences["working_copy_path"], "name", run.attemptDir, "expected working-copy reference")
	context := completeRehearsalMapField(c.t, verification, "observationContext", "verification")
	contextParameters := completeRehearsalIndexObjects(c.t, completeRehearsalSliceField(c.t, context, "parameters", "observationContext"), "name", "observationContext.parameters")
	for _, name := range []string{"boxLength", "boxWidth", "boxHeight", "holeDia", "boxChamfer"} {
		c.require(contextParameters[name] != nil, "observation context parameter %q missing", name)
	}

	result := completeRehearsalReadJSONMap(c.t, run.resultPath)
	c.requireStringField(result, "schemaVersion", "1.0", "result")
	c.requireStringField(result, "status", "succeeded", "result")
	c.require(len(completeRehearsalSliceField(c.t, result, "artifacts", "result")) == 0, "native-only result must not declare artifacts")

	csvBytes := readEvidenceProofFile(c.t, run.csvPath)
	c.require(string(csvBytes) == "variant,boxLength,boxWidth,boxHeight,holeDia,boxChamfer\nlarge,90,50,60,18,5\n",
		"unexpected canonical CSV after let override: %q", string(csvBytes))
	c.require(!bytes.Contains(csvBytes, []byte("derivedLength")), "let binding leaked into CSV")

	observedRaw := readEvidenceProofFile(c.t, run.observedPath)
	c.require(!bytes.Contains(observedRaw, []byte("derivedLength")), "let binding leaked into observed output")
	observed := completeRehearsalReadJSONMap(c.t, run.observedPath)
	c.requireStringField(observed, "schemaVersion", "1.0", "observed")
	workingCopy := completeRehearsalMapField(c.t, observed, "workingCopy", "observed")
	c.requireStringField(workingCopy, "path", run.attemptDir, "observed working copy")
	c.requireStringField(workingCopy, "sha256", sourceHash, "observed working copy")
	observation := completeRehearsalMapField(c.t, observed, "observation", "observed")
	observedParameters := completeRehearsalIndexObjects(c.t, completeRehearsalSliceField(c.t, observation, "parameters", "observation"), "name", "observation.parameters")
	c.require(len(observedParameters) == 5, "observed parameters = %d, want 5", len(observedParameters))
	for name, want := range map[string]float64{"boxLength": 90, "boxWidth": 50, "boxHeight": 60, "holeDia": 18, "boxChamfer": 5} {
		entry := observedParameters[name]
		c.require(entry != nil, "observed parameter %q missing", name)
		c.requireNumberField(entry, "value", want, "observed parameter "+name)
		c.requireStringField(entry, "valueKind", "number", "observed parameter "+name)
	}
	c.requireTargetState(observation)
	observedMetadata := completeRehearsalIndexObjects(c.t, completeRehearsalSliceField(c.t, observation, "metadata", "observation"), "key", "observation.metadata")
	c.requireStringField(observedMetadata["working_copy_sha256"], "value", sourceHash, "observed working-copy metadata")
	observedReferences := completeRehearsalIndexObjects(c.t, completeRehearsalSliceField(c.t, observation, "references", "observation"), "kind", "observation.references")
	c.requireStringField(observedReferences["working_copy_path"], "name", run.attemptDir, "observed working-copy reference")

	integrityRequest := completeRehearsalReadJSONMap(c.t, run.integrityRequestPath)
	requestResources := completeRehearsalSliceField(c.t, integrityRequest, "resources", "integrity request")
	c.require(len(requestResources) == 1, "integrity request resources = %d, want 1", len(requestResources))
	requestResource := completeRehearsalObject(c.t, requestResources[0], "integrity request resource")
	c.requireStringField(requestResource, "logicalId", "cube_canonical_lifecycle_model", "integrity request")
	c.requireStringField(requestResource, "materializedCoordinate", "source/cube.FCStd", "integrity request")
	c.requireStringField(requestResource, "baselineSha256", sourceHash, "integrity request")
	c.requireBoolField(requestResource, "expectsPersistedResult", true, "integrity request")

	integrityEvidence := completeRehearsalReadJSONMap(c.t, run.integrityEvidencePath)
	evidenceResources := completeRehearsalSliceField(c.t, integrityEvidence, "resources", "integrity evidence")
	c.require(len(evidenceResources) == 1, "integrity evidence resources = %d, want 1", len(evidenceResources))
	evidenceResource := completeRehearsalObject(c.t, evidenceResources[0], "integrity evidence resource")
	c.requireStringField(evidenceResource, "logicalId", "cube_canonical_lifecycle_model", "integrity evidence")
	c.requireStringField(evidenceResource, "baselineSha256", sourceHash, "integrity evidence")
	c.requireStringField(evidenceResource, "status", "observed", "integrity evidence")
	persistedResult := completeRehearsalMapField(c.t, evidenceResource, "persistedResult", "integrity evidence")
	c.requireStringField(persistedResult, "coordinate", "source/cube.FCStd", "integrity evidence")
	persistedHash := completeRehearsalStringField(c.t, persistedResult, "sha256", "integrity evidence")
	c.require(persistedHash != sourceHash, "persisted result digest must differ from source baseline")
	c.require(persistedHash == digestFile(c.t, attemptSource), "persisted result digest disagrees with attempt source bytes")

	traversal := completeRehearsalReadJSONMap(c.t, run.traversalPath)
	c.requireStringField(traversal, "schemaVersion", "1.0", "reference traversal")
	c.requireStringField(traversal, "status", "succeeded", "reference traversal")
	c.require(len(completeRehearsalSliceField(c.t, traversal, "edges", "reference traversal")) > 0, "reference traversal has no edges")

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
	completeRehearsalRequireObservationRecordParameter(c.t, run, "boxLength", "90")
}

func (c *completeRehearsalContext) requireTargetState(observation map[string]any) {
	c.t.Helper()
	targetState := completeRehearsalMapField(c.t, observation, "targetState", "observation")
	suppression := completeRehearsalIndexObjects(c.t, completeRehearsalSliceField(c.t, targetState, "suppression", "targetState"), "object", "targetState.suppression")
	c.requireBoolField(suppression["Fillet"], "value", true, "Fillet suppression")
	c.requireBoolField(suppression["Pocket001"], "value", false, "Pocket001 suppression")
	c.requireStringField(suppression["Fillet"], "status", "observed", "Fillet suppression")
	visibility := completeRehearsalIndexObjects(c.t, completeRehearsalSliceField(c.t, targetState, "visibility", "targetState"), "object", "targetState.visibility")
	for name, want := range map[string]bool{"Body": true, "Body001": true, "Body003": false, "Chamfer": true, "Pad002": true} {
		c.requireStringField(visibility[name], "status", "observed", name+" visibility")
		c.requireBoolField(visibility[name], "value", want, name+" visibility")
	}
	existence := completeRehearsalIndexObjects(c.t, completeRehearsalSliceField(c.t, targetState, "existence", "targetState"), "object", "targetState.existence")
	c.requireStringField(existence["Body002"], "status", "absent", "Body002 existence")
}

func (c *completeRehearsalContext) semanticNativeTargetIdentity() map[string]any {
	c.t.Helper()
	base := filepath.Join(c.workspace, "semantic-native-target-identity")
	projectDir := filepath.Join(base, "project")
	c.stageProject(projectDir, "rehearsal/metadata-coexistence", "metadata.project.dsl", completeRehearsalTargetDSL)
	fixtureSource := filepath.Join(c.repoRoot, "testdata", "projects", "freecad", "rehearsal", "metadata-coexistence", "input", "metadata-coexistence.FCStd")
	fixtureSourceHash := digestFile(c.t, fixtureSource)
	sourcePath := filepath.Join(projectDir, "input", "metadata-coexistence.FCStd")
	sourceHash := digestFile(c.t, sourcePath)
	c.require(sourceHash == fixtureSourceHash, "staged target-identity source drifted from fixture")

	run := c.executeCLIRun("TargetIdentity", filepath.Join(base, "run-1"), projectDir, nil)
	attemptSource := filepath.Join(run.attemptDir, "source", "metadata-coexistence.FCStd")
	completeRehearsalRequireRegularFile(c.t, attemptSource)
	c.require(digestFile(c.t, sourcePath) == sourceHash, "project source changed during target-identity rehearsal")
	c.require(digestFile(c.t, attemptSource) != sourceHash, "persisted target-identity working copy did not change")

	for _, path := range []string{run.manifestPath, run.verificationPath, run.observedPath, run.traversalRequestPath} {
		data := readEvidenceProofFile(c.t, path)
		for _, semantic := range []string{"Enclosure", "SacrificialMarker"} {
			c.require(!bytes.Contains(data, []byte(semantic)),
				"semantic target name %q leaked into runtime file %s", semantic, filepath.Base(path))
		}
	}

	manifest := completeRehearsalReadJSONMap(c.t, run.manifestPath)
	c.requireStringField(manifest, "schemaVersion", "1.0", "target manifest")
	c.requireStringField(manifest, "sourceDocument", "source/metadata-coexistence.FCStd", "target manifest")
	c.require(len(completeRehearsalSliceField(c.t, manifest, "parameterAssignments", "target manifest")) == 0,
		"target-identity manifest must not contain parameter assignments")
	c.require(len(completeRehearsalSliceField(c.t, manifest, "outputs", "target manifest")) == 0,
		"target-identity manifest must not contain outputs")
	partMutations := completeRehearsalMapField(c.t, manifest, "partMutations", "target manifest")
	suppression := completeRehearsalIndexObjects(c.t, completeRehearsalSliceField(c.t, partMutations, "suppression", "target manifest"), "object", "partMutations.suppression")
	c.require(len(suppression) == 1, "target suppression mutations = %d, want 1", len(suppression))
	c.requireBoolField(suppression["Pad"], "suppressed", true, "Pad suppression")
	visibility := completeRehearsalIndexObjects(c.t, completeRehearsalSliceField(c.t, partMutations, "visibility", "target manifest"), "object", "partMutations.visibility")
	c.require(len(visibility) == 1, "target visibility mutations = %d, want 1", len(visibility))
	c.requireBoolField(visibility["MetadataBody"], "visible", false, "MetadataBody visibility")
	deletion := completeRehearsalIndexObjects(c.t, completeRehearsalSliceField(c.t, partMutations, "deletion", "target manifest"), "object", "partMutations.deletion")
	c.require(len(deletion) == 1 && deletion["DeletionMarker"] != nil, "deletion mutation must target native DeletionMarker")

	verification := completeRehearsalReadJSONMap(c.t, run.verificationPath)
	expected := completeRehearsalMapField(c.t, verification, "expected", "target verification")
	expectedMetadata := completeRehearsalIndexObjects(c.t, completeRehearsalSliceField(c.t, expected, "metadata", "target expected"), "key", "target expected.metadata")
	c.requireStringField(expectedMetadata["working_copy_sha256"], "value", sourceHash, "target expected working-copy metadata")
	context := completeRehearsalMapField(c.t, verification, "observationContext", "target verification")
	targetState := completeRehearsalMapField(c.t, context, "targetState", "target observationContext")
	targetStateSuppression := completeRehearsalIndexObjects(c.t, completeRehearsalSliceField(c.t, targetState, "suppression", "target targetState"), "object", "target targetState.suppression")
	c.require(targetStateSuppression["Pad"] != nil && len(targetStateSuppression) == 1, "target request suppression mismatch")
	targetStateVisibility := completeRehearsalIndexObjects(c.t, completeRehearsalSliceField(c.t, targetState, "visibility", "target targetState"), "object", "target targetState.visibility")
	c.require(targetStateVisibility["MetadataBody"] != nil && len(targetStateVisibility) == 1, "target request visibility mismatch")
	targetStateExistence := completeRehearsalIndexObjects(c.t, completeRehearsalSliceField(c.t, targetState, "existence", "target targetState"), "object", "target targetState.existence")
	c.require(targetStateExistence["DeletionMarker"] != nil && len(targetStateExistence) == 1, "target request existence mismatch")

	observed := completeRehearsalReadJSONMap(c.t, run.observedPath)
	observation := completeRehearsalMapField(c.t, observed, "observation", "target observed")
	observedTargetState := completeRehearsalMapField(c.t, observation, "targetState", "target observation")
	observedSuppression := completeRehearsalIndexObjects(c.t, completeRehearsalSliceField(c.t, observedTargetState, "suppression", "target observation"), "object", "target observation.suppression")
	c.requireBoolField(observedSuppression["Pad"], "value", true, "Pad observed suppression")
	observedVisibility := completeRehearsalIndexObjects(c.t, completeRehearsalSliceField(c.t, observedTargetState, "visibility", "target observation"), "object", "target observation.visibility")
	c.requireBoolField(observedVisibility["MetadataBody"], "value", false, "MetadataBody observed visibility")
	observedExistence := completeRehearsalIndexObjects(c.t, completeRehearsalSliceField(c.t, observedTargetState, "existence", "target observation"), "object", "target observation.existence")
	c.requireStringField(observedExistence["DeletionMarker"], "status", "absent", "DeletionMarker observed existence")
	observedMetadata := completeRehearsalIndexObjects(c.t, completeRehearsalSliceField(c.t, observation, "metadata", "target observation"), "key", "target observation.metadata")
	c.requireStringField(observedMetadata["working_copy_sha256"], "value", sourceHash, "target observed working-copy metadata")

	integrityEvidence := completeRehearsalReadJSONMap(c.t, run.integrityEvidencePath)
	evidenceResources := completeRehearsalSliceField(c.t, integrityEvidence, "resources", "target integrity evidence")
	c.require(len(evidenceResources) == 1, "target integrity evidence resources = %d, want 1", len(evidenceResources))
	evidenceResource := completeRehearsalObject(c.t, evidenceResources[0], "target integrity resource")
	c.requireStringField(evidenceResource, "logicalId", "metadata_coexistence_model", "target integrity evidence")
	c.requireStringField(evidenceResource, "baselineSha256", sourceHash, "target integrity evidence")
	persistedResult := completeRehearsalMapField(c.t, evidenceResource, "persistedResult", "target integrity evidence")
	persistedHash := completeRehearsalStringField(c.t, persistedResult, "sha256", "target integrity evidence")
	c.require(persistedHash == digestFile(c.t, attemptSource), "target persisted digest disagrees with attempt source")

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
		"metadata": "pass", "parameters": "skipped", "references": "pass", "target_state": "pass",
	})

	c.require(digestFile(c.t, sourcePath) == sourceHash, "target staged source changed during rehearsal")
	c.require(digestFile(c.t, fixtureSource) == fixtureSourceHash, "target fixture source changed during rehearsal")

	return map[string]any{
		"fixture":                  "testdata/projects/freecad/rehearsal/metadata-coexistence",
		"fixtureSourceSHA256":      fixtureSourceHash,
		"fixtureCaptureSHA256":     digestFile(c.t, filepath.Join(projectDir, "prm.cad.json")),
		"fixtureSemanticMapSHA256": digestFile(c.t, filepath.Join(projectDir, "prm.semantic-map.json")),
		"semanticTargets":          []string{"Enclosure", "SacrificialMarker"},
		"nativeTargets":            []string{"MetadataBody", "DeletionMarker"},
		"planHash":                 run.report.PlanHash,
		"jobID":                    run.report.Jobs[0].JobID,
		"attemptPath":              run.attemptDir,
		"recordPackage":            run.packageDir,
		"verificationOutcome":      "pass",
	}
}

func (c *completeRehearsalContext) requireRehearsalRepeatability(first, second *completeRehearsalRun) map[string]any {
	c.t.Helper()
	c.require(first.report.PlanHash == second.report.PlanHash, "plan hash changed between equivalent runs")
	c.require(first.report.Jobs[0].JobID == second.report.Jobs[0].JobID, "job id changed between equivalent runs")
	for _, pair := range []struct {
		name   string
		first  string
		second string
	}{
		{"runtime manifest", first.manifestPath, second.manifestPath},
		{"product manifest", first.productManifestPath, second.productManifestPath},
		{"runtime result", first.resultPath, second.resultPath},
		{"CSV", first.csvPath, second.csvPath},
	} {
		left := readEvidenceProofFile(c.t, pair.first)
		right := readEvidenceProofFile(c.t, pair.second)
		c.require(bytes.Equal(left, right), "%s bytes changed between equivalent runs", pair.name)
	}
	replacements := map[string]string{
		first.attemptDir:  "<attempt>",
		second.attemptDir: "<attempt>",
	}
	leftVerification := completeRehearsalNormalizedJSON(c.t, first.verificationPath, replacements, nil)
	rightVerification := completeRehearsalNormalizedJSON(c.t, second.verificationPath, replacements, nil)
	c.require(bytes.Equal(leftVerification, rightVerification), "verification request semantics changed between equivalent runs")
	leftObserved := completeRehearsalNormalizedJSON(c.t, first.observedPath, replacements, nil)
	rightObserved := completeRehearsalNormalizedJSON(c.t, second.observedPath, replacements, nil)
	c.require(bytes.Equal(leftObserved, rightObserved), "observed semantics changed between equivalent runs")

	firstPackage := completeRehearsalReadJSONMap(c.t, first.packageManifestPath)
	secondPackage := completeRehearsalReadJSONMap(c.t, second.packageManifestPath)
	for _, key := range []string{"schemaVersion", "packageKey", "layoutVersion"} {
		c.requireStringField(firstPackage, key, completeRehearsalStringField(c.t, secondPackage, key, "second package"), "first package")
	}
	firstRawPaths := completeRehearsalRawEvidencePaths(c.t, firstPackage)
	secondRawPaths := completeRehearsalRawEvidencePaths(c.t, secondPackage)
	c.require(strings.Join(firstRawPaths, "\n") == strings.Join(secondRawPaths, "\n"), "record package raw evidence layout changed between equivalent runs")
	firstRecords := completeRehearsalPackageRecordEntries(c.t, firstPackage)
	secondRecords := completeRehearsalPackageRecordEntries(c.t, secondPackage)
	leftByFamily := map[string][]completeRehearsalRecordEntry{}
	rightByFamily := map[string][]completeRehearsalRecordEntry{}
	for _, entry := range firstRecords {
		leftByFamily[entry.family] = append(leftByFamily[entry.family], entry)
	}
	for _, entry := range secondRecords {
		rightByFamily[entry.family] = append(rightByFamily[entry.family], entry)
	}
	c.require(len(leftByFamily) == len(rightByFamily), "record package family set changed between equivalent runs")
	varyingFamilies := []string{}
	seenVarying := map[string]bool{}
	operationalDigests := completeRehearsalOperationalDigests(c.t, first, second)
	for family, leftEntries := range leftByFamily {
		rightEntries, ok := rightByFamily[family]
		c.require(ok, "record package missing family %q in second run", family)
		c.require(len(leftEntries) == len(rightEntries), "%s record count changed between equivalent runs", family)
		leftNorm := make([][]byte, 0, len(leftEntries))
		rightNorm := make([][]byte, 0, len(rightEntries))
		identityVaries := false
		for index := range leftEntries {
			leftEntry, rightEntry := leftEntries[index], rightEntries[index]
			leftPath := filepath.Join(first.packageDir, filepath.FromSlash(leftEntry.contractPath))
			rightPath := filepath.Join(second.packageDir, filepath.FromSlash(rightEntry.contractPath))
			completeRehearsalRequireRegularFile(c.t, leftPath)
			completeRehearsalRequireRegularFile(c.t, rightPath)
			if leftEntry.identityID != rightEntry.identityID {
				identityVaries = true
			} else {
				c.require(bytes.Equal(readEvidenceProofFile(c.t, leftPath), readEvidenceProofFile(c.t, rightPath)),
					"%s record bytes changed under equal identity", family)
			}
			leftNorm = append(leftNorm, completeRehearsalNormalizedRecord(c.t, leftPath, replacements, operationalDigests))
			rightNorm = append(rightNorm, completeRehearsalNormalizedRecord(c.t, rightPath, replacements, operationalDigests))
		}
		if family == "artifact" {
			// Persisted FCStd archive bytes are not deterministic, so artifact
			// record identities and their package order can vary while the
			// normalized artifact semantics stay stable.
			sort.Slice(leftNorm, func(i, j int) bool { return bytes.Compare(leftNorm[i], leftNorm[j]) < 0 })
			sort.Slice(rightNorm, func(i, j int) bool { return bytes.Compare(rightNorm[i], rightNorm[j]) < 0 })
		}
		for index := range leftNorm {
			c.require(bytes.Equal(leftNorm[index], rightNorm[index]), "%s record semantics changed beyond operational evidence", family)
		}
		if identityVaries && !seenVarying[family] {
			seenVarying[family] = true
			varyingFamilies = append(varyingFamilies, family)
		}
	}
	sort.Strings(varyingFamilies)
	for _, contractPath := range []string{
		"raw/observed/prm.observed.json",
		"raw/verification/prm.verification.json",
		"raw/runtime/prm.result.json",
		"raw/runtime/prm.reference-traversal.json",
		"raw/runtime/prm.integrity-evidence.json",
	} {
		left := completeRehearsalNormalizedJSON(c.t, filepath.Join(first.packageDir, filepath.FromSlash(contractPath)), replacements, operationalDigests)
		right := completeRehearsalNormalizedJSON(c.t, filepath.Join(second.packageDir, filepath.FromSlash(contractPath)), replacements, operationalDigests)
		c.require(bytes.Equal(left, right), "raw evidence %s changed beyond attempt root and persisted-result variance", contractPath)
	}
	return map[string]any{
		"planHashEqual":                         true,
		"jobIDEqual":                            true,
		"runtimeManifestBytesEqual":             true,
		"productManifestBytesEqual":             true,
		"resultBytesEqual":                      true,
		"csvBytesEqual":                         true,
		"verificationRequestStable":             true,
		"observedSemanticsStable":               true,
		"recordPackageLayoutStable":             true,
		"recordPackageIdentityVarianceFamilies": varyingFamilies,
	}
}

func completeRehearsalFindSingleFile(t *testing.T, root, name string, filter func(string) bool) string {
	t.Helper()
	var matches []string
	err := filepath.Walk(root, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if info.IsDir() || info.Name() != name {
			return nil
		}
		if filter != nil && !filter(path) {
			return nil
		}
		matches = append(matches, path)
		return nil
	})
	if err != nil {
		t.Fatalf("walk %s: %v", root, err)
	}
	sort.Strings(matches)
	if len(matches) != 1 {
		t.Fatalf("expected exactly one %s beneath %s, found %v", name, root, matches)
	}
	return matches[0]
}

func completeRehearsalFindAttemptDir(t *testing.T, runRoot string) string {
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
		if filepath.Base(filepath.Dir(dir)) == "_working" && strings.Contains(filepath.Base(dir), "-attempt-") {
			dirs = append(dirs, dir)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walk attempts beneath %s: %v", runRoot, err)
	}
	sort.Strings(dirs)
	if len(dirs) != 1 {
		t.Fatalf("expected exactly one Engine attempt beneath %s, found %v", runRoot, dirs)
	}
	return dirs[0]
}

func completeRehearsalParseReport(t *testing.T, path string) completeRehearsalCLIReport {
	t.Helper()
	var report completeRehearsalCLIReport
	data := readEvidenceProofFile(t, path)
	if err := json.Unmarshal(data, &report); err != nil {
		t.Fatalf("decode report %s: %v", path, err)
	}
	return report
}

func completeRehearsalRequireRegularFile(t *testing.T, path string) {
	t.Helper()
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() {
		t.Fatalf("required regular file missing: %s (err=%v)", path, err)
	}
}

func completeRehearsalRequireCanonicalFilenames(t *testing.T, root string) {
	t.Helper()
	err := filepath.Walk(root, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if info.IsDir() || !strings.HasSuffix(info.Name(), ".json") {
			return nil
		}
		if !strings.HasPrefix(info.Name(), "prm.") {
			return fmt.Errorf("non-canonical JSON filename %s beneath %s", info.Name(), path)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func completeRehearsalReadJSONMap(t *testing.T, path string) map[string]any {
	t.Helper()
	data := readEvidenceProofFile(t, path)
	var object map[string]any
	if err := json.Unmarshal(data, &object); err != nil {
		t.Fatalf("decode JSON %s: %v", path, err)
	}
	return object
}

func completeRehearsalObject(t *testing.T, value any, label string) map[string]any {
	t.Helper()
	object, ok := value.(map[string]any)
	if !ok {
		t.Fatalf("%s must be a JSON object, got %T", label, value)
	}
	return object
}

func completeRehearsalMapField(t *testing.T, object map[string]any, key, label string) map[string]any {
	t.Helper()
	value, ok := object[key]
	if !ok {
		t.Fatalf("%s.%s is required", label, key)
	}
	return completeRehearsalObject(t, value, label+"."+key)
}

func completeRehearsalSliceField(t *testing.T, object map[string]any, key, label string) []any {
	t.Helper()
	value, ok := object[key]
	if !ok {
		t.Fatalf("%s.%s is required", label, key)
	}
	items, ok := value.([]any)
	if !ok {
		t.Fatalf("%s.%s must be an array, got %T", label, key, value)
	}
	return items
}

func completeRehearsalStringField(t *testing.T, object map[string]any, key, label string) string {
	t.Helper()
	value, ok := object[key]
	if !ok {
		t.Fatalf("%s.%s is required", label, key)
	}
	text, ok := value.(string)
	if !ok {
		t.Fatalf("%s.%s must be a string, got %T", label, key, value)
	}
	return text
}

func completeRehearsalRequireStringField(t *testing.T, object map[string]any, key, want, label string) {
	t.Helper()
	got := completeRehearsalStringField(t, object, key, label)
	if got != want {
		t.Fatalf("%s.%s = %q, want %q", label, key, got, want)
	}
}

func completeRehearsalRequireBoolField(t *testing.T, object map[string]any, key string, want bool, label string) {
	t.Helper()
	value, ok := object[key]
	if !ok {
		t.Fatalf("%s.%s is required", label, key)
	}
	got, ok := value.(bool)
	if !ok {
		t.Fatalf("%s.%s must be a bool, got %T", label, key, value)
	}
	if got != want {
		t.Fatalf("%s.%s = %v, want %v", label, key, got, want)
	}
}

func completeRehearsalRequireNumberField(t *testing.T, object map[string]any, key string, want float64, label string) {
	t.Helper()
	value, ok := object[key]
	if !ok {
		t.Fatalf("%s.%s is required", label, key)
	}
	got, ok := value.(float64)
	if !ok {
		t.Fatalf("%s.%s must be a number, got %T", label, key, value)
	}
	if got != want {
		t.Fatalf("%s.%s = %v, want %v", label, key, got, want)
	}
}

func completeRehearsalIndexObjects(t *testing.T, items []any, keyField, label string) map[string]map[string]any {
	t.Helper()
	out := make(map[string]map[string]any, len(items))
	for index, item := range items {
		object := completeRehearsalObject(t, item, fmt.Sprintf("%s[%d]", label, index))
		key := completeRehearsalStringField(t, object, keyField, fmt.Sprintf("%s[%d]", label, index))
		if _, duplicate := out[key]; duplicate {
			t.Fatalf("%s has duplicate %s %q", label, keyField, key)
		}
		out[key] = object
	}
	return out
}

type completeRehearsalRecordEntry struct {
	family       string
	contractPath string
	recordKey    string
	identityID   string
}

func completeRehearsalPackageRecordEntries(t *testing.T, packageManifest map[string]any) []completeRehearsalRecordEntry {
	t.Helper()
	records := completeRehearsalSliceField(t, packageManifest, "records", "record package")
	entries := make([]completeRehearsalRecordEntry, 0, len(records))
	for index, item := range records {
		entry := completeRehearsalObject(t, item, fmt.Sprintf("record package records[%d]", index))
		entries = append(entries, completeRehearsalRecordEntry{
			family:       completeRehearsalStringField(t, entry, "family", "record package entry"),
			contractPath: completeRehearsalStringField(t, entry, "contractPath", "record package entry"),
			recordKey:    completeRehearsalStringField(t, entry, "recordKey", "record package entry"),
			identityID:   completeRehearsalStringField(t, entry, "identityId", "record package entry"),
		})
	}
	return entries
}

func completeRehearsalRawEvidencePaths(t *testing.T, packageManifest map[string]any) []string {
	t.Helper()
	rawEntries := completeRehearsalSliceField(t, packageManifest, "rawEvidence", "record package")
	paths := make([]string, 0, len(rawEntries))
	for index, item := range rawEntries {
		entry := completeRehearsalObject(t, item, fmt.Sprintf("record package rawEvidence[%d]", index))
		paths = append(paths, completeRehearsalStringField(t, entry, "contractPath", "record package rawEvidence"))
	}
	return paths
}

func completeRehearsalRequirePackageStructure(t *testing.T, run *completeRehearsalRun, packageManifest map[string]any, expectedRawPaths []string) {
	t.Helper()
	completeRehearsalRequireStringField(t, packageManifest, "schemaVersion", "1.0", "record package")
	completeRehearsalRequireStringField(t, packageManifest, "layoutVersion", "1.0", "record package")
	entries := completeRehearsalPackageRecordEntries(t, packageManifest)
	families := map[string]int{}
	for _, entry := range entries {
		families[entry.family]++
		completeRehearsalRequireRegularFile(t, filepath.Join(run.packageDir, filepath.FromSlash(entry.contractPath)))
	}
	c := newRehearsalAssert(t)
	for _, family := range []string{"execution", "artifact", "observation", "reference", "verification"} {
		c.require(families[family] > 0, "record package missing family %q: %v", family, families)
	}
	c.require(families["failure"] == 0, "record package must not contain failure record: %v", families)
	rawPaths := completeRehearsalRawEvidencePaths(t, packageManifest)
	sortedExpected := append([]string(nil), expectedRawPaths...)
	sort.Strings(sortedExpected)
	sortedGot := append([]string(nil), rawPaths...)
	sort.Strings(sortedGot)
	c.require(strings.Join(sortedGot, "\n") == strings.Join(sortedExpected, "\n"),
		"record package raw evidence paths = %v, want %v", sortedGot, sortedExpected)
}

type rehearsalAssert struct {
	t *testing.T
}

func newRehearsalAssert(t *testing.T) *rehearsalAssert {
	return &rehearsalAssert{t: t}
}

func (a *rehearsalAssert) require(condition bool, format string, args ...any) {
	a.t.Helper()
	if !condition {
		a.t.Fatalf(format, args...)
	}
}

func completeRehearsalRequireRawPreservation(t *testing.T, run *completeRehearsalRun, mapping map[string]string) {
	t.Helper()
	for contractPath, sourcePath := range mapping {
		packaged := filepath.Join(run.packageDir, filepath.FromSlash(contractPath))
		completeRehearsalRequireRegularFile(t, packaged)
		packagedBytes := readEvidenceProofFile(t, packaged)
		sourceBytes := readEvidenceProofFile(t, sourcePath)
		if !bytes.Equal(packagedBytes, sourceBytes) {
			t.Fatalf("packaged raw evidence %s is not byte-identical to %s", contractPath, sourcePath)
		}
	}
}

func completeRehearsalRequireVerificationRecord(t *testing.T, run *completeRehearsalRun, wantCategories map[string]string) {
	t.Helper()
	recordPath := filepath.Join(run.packageDir, "records", "prm.verification-record.json")
	record := completeRehearsalReadJSONMap(t, recordPath)
	verification := completeRehearsalMapField(t, record, "verification", "verification record")
	completeRehearsalRequireStringField(t, verification, "outcome", "pass", "verification record")
	categories := completeRehearsalIndexObjects(t, completeRehearsalSliceField(t, verification, "categories", "verification record"), "category", "verification categories")
	for category, want := range wantCategories {
		entry := categories[category]
		if entry == nil {
			t.Fatalf("verification record missing category %q", category)
		}
		completeRehearsalRequireStringField(t, entry, "outcome", want, "verification category "+category)
	}
	completeRehearsalRequireStringField(t, categories["components"], "outcome", "skipped", "verification category components")
}

func completeRehearsalRequireObservationRecordParameter(t *testing.T, run *completeRehearsalRun, name, raw string) {
	t.Helper()
	recordPath := filepath.Join(run.packageDir, "records", "prm.observation-record.json")
	record := completeRehearsalReadJSONMap(t, recordPath)
	observation := completeRehearsalMapField(t, record, "observation", "observation record")
	facts := completeRehearsalSliceField(t, observation, "facts", "observation record")
	var matched map[string]any
	for _, item := range facts {
		fact := completeRehearsalObject(t, item, "observation fact")
		if completeRehearsalStringField(t, fact, "kind", "observation fact") != "parameter" {
			continue
		}
		if completeRehearsalStringField(t, fact, "key", "observation fact") == name {
			if matched != nil {
				t.Fatalf("observation record has duplicate parameter fact %q", name)
			}
			matched = fact
		}
	}
	if matched == nil {
		t.Fatalf("observation record missing parameter fact %q", name)
	}
	value := completeRehearsalMapField(t, matched, "value", "observation fact")
	completeRehearsalRequireStringField(t, value, "kind", "number", "observation parameter fact")
	completeRehearsalRequireStringField(t, value, "raw", raw, "observation parameter fact")
}

func completeRehearsalNormalizedJSON(t *testing.T, path string, replacements map[string]string, digests map[string]struct{}) []byte {
	t.Helper()
	data := readEvidenceProofFile(t, path)
	var value any
	if err := json.Unmarshal(data, &value); err != nil {
		t.Fatalf("decode JSON %s: %v", path, err)
	}
	normalized := completeRehearsalNormalizeValue(value, replacements, digests, false)
	out, err := json.Marshal(normalized)
	if err != nil {
		t.Fatalf("marshal normalized JSON %s: %v", path, err)
	}
	return out
}

func completeRehearsalNormalizedRecord(t *testing.T, path string, replacements map[string]string, digests map[string]struct{}) []byte {
	t.Helper()
	data := readEvidenceProofFile(t, path)
	var value any
	if err := json.Unmarshal(data, &value); err != nil {
		t.Fatalf("decode record %s: %v", path, err)
	}
	normalized := completeRehearsalNormalizeValue(value, replacements, digests, true)
	out, err := json.Marshal(normalized)
	if err != nil {
		t.Fatalf("marshal normalized record %s: %v", path, err)
	}
	return out
}

func completeRehearsalNormalizeValue(value any, replacements map[string]string, digests map[string]struct{}, maskIdentity bool) any {
	switch typed := value.(type) {
	case map[string]any:
		out := make(map[string]any, len(typed))
		for key, child := range typed {
			if maskIdentity && key == "identity" {
				if identity, ok := child.(map[string]any); ok {
					copied := make(map[string]any, len(identity))
					for identityKey, identityValue := range identity {
						if identityKey == "ID" {
							copied[identityKey] = "<identity>"
						} else {
							copied[identityKey] = identityValue
						}
					}
					out[key] = copied
					continue
				}
			}
			if maskIdentity && key == "recordKey" {
				if _, ok := child.(string); ok {
					out[key] = "<recordKey>"
					continue
				}
			}
			out[key] = completeRehearsalNormalizeValue(child, replacements, digests, maskIdentity)
		}
		return out
	case []any:
		out := make([]any, len(typed))
		for index, child := range typed {
			out[index] = completeRehearsalNormalizeValue(child, replacements, digests, maskIdentity)
		}
		return out
	case string:
		normalized := typed
		for old, replacement := range replacements {
			normalized = strings.ReplaceAll(normalized, old, replacement)
		}
		if digests != nil {
			if _, ok := digests[normalized]; ok {
				return "<digest>"
			}
		}
		return normalized
	default:
		return value
	}
}

func completeRehearsalOperationalDigests(t *testing.T, runs ...*completeRehearsalRun) map[string]struct{} {
	t.Helper()
	digests := map[string]struct{}{}
	for _, run := range runs {
		manifest := completeRehearsalReadJSONMap(t, run.packageManifestPath)
		for _, contractPath := range completeRehearsalRawEvidencePaths(t, manifest) {
			digests[digestFile(t, filepath.Join(run.packageDir, filepath.FromSlash(contractPath)))] = struct{}{}
		}
		integrityEvidence := completeRehearsalReadJSONMap(t, run.integrityEvidencePath)
		for _, item := range completeRehearsalSliceField(t, integrityEvidence, "resources", "integrity evidence") {
			resource := completeRehearsalObject(t, item, "integrity evidence resource")
			persisted := completeRehearsalMapField(t, resource, "persistedResult", "integrity evidence resource")
			digests[completeRehearsalStringField(t, persisted, "sha256", "persisted result")] = struct{}{}
		}
	}
	return digests
}

// Keep helper names referenced by assertions readable at call sites.
func (c *completeRehearsalContext) requireStringField(object map[string]any, key, want, label string) {
	c.t.Helper()
	completeRehearsalRequireStringField(c.t, object, key, want, label)
}

func (c *completeRehearsalContext) requireBoolField(object map[string]any, key string, want bool, label string) {
	c.t.Helper()
	completeRehearsalRequireBoolField(c.t, object, key, want, label)
}

func (c *completeRehearsalContext) requireNumberField(object map[string]any, key string, want float64, label string) {
	c.t.Helper()
	completeRehearsalRequireNumberField(c.t, object, key, want, label)
}
