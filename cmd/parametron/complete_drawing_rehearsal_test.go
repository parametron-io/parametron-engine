package main

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"testing"

	"parametron/internal/engine/cad"
	"parametron/internal/engine/semantic"
)

const completeRehearsalDrawingZeroDSL = `dsl v1.0

profile DrawingZeroRehearsal {
  output_dir = "drawings-zero"
}

use profile DrawingZeroRehearsal

product DrawingZero {
  adapter      = "freecad"
  source_model = "cube_canonical_lifecycle_model"
  outputs      = ["none"]
}
`

type completeRehearsalExpectedDrawing struct {
	id           string
	name         string
	componentIDs []string
	sheets       []completeRehearsalExpectedDrawingSheet
}

type completeRehearsalExpectedDrawingSheet struct {
	id        string
	name      string
	order     int
	nativeRef string
}

type completeRehearsalDrawingCase struct {
	name           string
	fixture        string
	dslName        string
	dsl            string
	productKey     string
	sourceName     string
	modelLogicalID string
	expected       []completeRehearsalExpectedDrawing
}

func (c *completeRehearsalContext) drawingCaptureRelationships() map[string]any {
	c.t.Helper()
	c.validateDrawingFixtureSync()

	cases := []completeRehearsalDrawingCase{
		{
			name:           "zero-drawings",
			fixture:        "rehearsal/canonical-lifecycle",
			dslName:        "cube.project.dsl",
			dsl:            completeRehearsalDrawingZeroDSL,
			productKey:     "DrawingZero",
			sourceName:     "cube.FCStd",
			modelLogicalID: "cube_canonical_lifecycle_model",
		},
		{
			name:           "single-sheet",
			fixture:        "drawings/single-sheet",
			productKey:     "DrawingCaptureModel",
			sourceName:     "model.FCStd",
			modelLogicalID: "drawing_single_sheet_model",
			expected: []completeRehearsalExpectedDrawing{
				{
					id:           "drw.manufacturing",
					name:         "Manufacturing",
					componentIDs: []string{"cmp.body"},
					sheets: []completeRehearsalExpectedDrawingSheet{
						{id: "sht.manufacturing.assembly", name: "assembly", order: 1, nativeRef: "Page"},
					},
				},
			},
		},
		{
			name:           "multi-sheet",
			fixture:        "drawings/multi-sheet",
			productKey:     "DrawingCaptureModel",
			sourceName:     "model.FCStd",
			modelLogicalID: "drawing_multi_sheet_model",
			expected: []completeRehearsalExpectedDrawing{
				{
					id:           "drw.manufacturing",
					name:         "Manufacturing",
					componentIDs: []string{"cmp.body", "cmp.body2"},
					sheets: []completeRehearsalExpectedDrawingSheet{
						{id: "sht.manufacturing.assembly", name: "assembly", order: 1, nativeRef: "PageA"},
						{id: "sht.manufacturing.detail", name: "detail", order: 2, nativeRef: "PageB"},
					},
				},
			},
		},
		{
			name:           "multiple-drawings",
			fixture:        "drawings/multiple-drawings",
			productKey:     "DrawingCaptureModel",
			sourceName:     "model.FCStd",
			modelLogicalID: "drawing_multiple_drawings_model",
			expected: []completeRehearsalExpectedDrawing{
				{
					id:           "drw.inspection",
					name:         "Inspection",
					componentIDs: []string{"cmp.body2"},
					sheets: []completeRehearsalExpectedDrawingSheet{
						{id: "sht.inspection.detail", name: "detail", order: 1, nativeRef: "PageB"},
					},
				},
				{
					id:           "drw.manufacturing",
					name:         "Manufacturing",
					componentIDs: []string{"cmp.body"},
					sheets: []completeRehearsalExpectedDrawingSheet{
						{id: "sht.manufacturing.assembly", name: "assembly", order: 1, nativeRef: "PageA"},
					},
				},
			},
		},
	}

	projects := map[string]any{}
	for _, tc := range cases {
		tc := tc
		base := filepath.Join(c.workspace, "drawing-capture-relationships", tc.name)
		projectDir := filepath.Join(base, "project")
		c.stageProject(projectDir, tc.fixture, tc.dslName, tc.dsl)
		fixtureSource := filepath.Join(c.repoRoot, "testdata", "projects", "freecad", tc.fixture, "input", tc.sourceName)
		fixtureSourceHash := digestFile(c.t, fixtureSource)
		sourcePath := filepath.Join(projectDir, "input", tc.sourceName)
		sourceHash := digestFile(c.t, sourcePath)
		c.require(sourceHash == fixtureSourceHash, "%s staged source drifted from fixture", tc.name)

		capture := completeRehearsalReadJSONMap(c.t, filepath.Join(projectDir, "prm.cad.json"))
		sourceDocument := completeRehearsalMapField(c.t, capture, "sourceDocument", tc.name+" capture")
		completeRehearsalRequireStringField(c.t, sourceDocument, "logicalId", tc.modelLogicalID, tc.name+" capture")
		completeRehearsalRequireStringField(c.t, sourceDocument, "path", "input/"+tc.sourceName, tc.name+" capture")
		completeRehearsalRequireStringField(c.t, sourceDocument, "fingerprint", "sha256:"+sourceHash, tc.name+" capture")

		c.validateProjectTwice(projectDir)
		projection := c.requireDrawingSemanticProjection(projectDir, tc)

		run := c.executeCLIRun(tc.productKey, filepath.Join(base, "run-1"), projectDir, nil)
		c.requireDrawingRun(run, tc, sourceHash, projectDir)
		c.require(digestFile(c.t, sourcePath) == sourceHash, "%s staged project source changed", tc.name)
		c.require(digestFile(c.t, fixtureSource) == fixtureSourceHash, "%s committed fixture source changed", tc.name)

		projectFacts := map[string]any{
			"fixture":                  "testdata/projects/freecad/" + tc.fixture,
			"fixtureSourceSHA256":      fixtureSourceHash,
			"fixtureCaptureSHA256":     digestFile(c.t, filepath.Join(projectDir, "prm.cad.json")),
			"fixtureSemanticMapSHA256": digestFile(c.t, filepath.Join(projectDir, "prm.semantic-map.json")),
			"validationRepeats":        2,
			"semanticProjection":       projection,
			"planHash":                 run.report.PlanHash,
			"jobID":                    run.report.Jobs[0].JobID,
			"attemptPath":              run.attemptDir,
			"recordPackage":            run.packageDir,
			"verificationOutcome":      "pass",
			"sourceProtected":          true,
			"drawingLeakFree":          true,
		}
		if tc.name == "multiple-drawings" {
			second := c.executeCLIRun(tc.productKey, filepath.Join(base, "run-2"), projectDir, nil)
			c.requireDrawingRun(second, tc, sourceHash, projectDir)
			projectFacts["determinism"] = c.requireRehearsalRepeatability(run, second)
		}
		projects[tc.name] = projectFacts
	}

	return map[string]any{
		"fixtureSyncVerified":          true,
		"sourceNonDestructive":         true,
		"drawingRelationshipsLeakFree": true,
		"projects":                     projects,
	}
}

func (c *completeRehearsalContext) validateDrawingFixtureSync() {
	c.t.Helper()
	type syncCase struct {
		name           string
		engineRelative string
		repoRelative   string
		files          []string
		sourceRelative string
	}
	cases := []syncCase{
		{
			name:           "single-sheet",
			engineRelative: "drawings/single-sheet",
			repoRelative:   "tests/fixtures/capture_drawings/single-sheet",
			files:          []string{"drawing-single-sheet.project.dsl", "prm.cad.json", "prm.project.json", "prm.semantic-map.json"},
			sourceRelative: "tests/fixtures/capture_drawings/single-page.FCStd",
		},
		{
			name:           "multi-sheet",
			engineRelative: "drawings/multi-sheet",
			repoRelative:   "tests/fixtures/capture_drawings/multi-sheet",
			files:          []string{"drawing-multi-sheet.project.dsl", "prm.cad.json", "prm.project.json", "prm.semantic-map.json"},
			sourceRelative: "tests/fixtures/capture_drawings/multiple-pages.FCStd",
		},
		{
			name:           "multiple-drawings",
			engineRelative: "drawings/multiple-drawings",
			repoRelative:   "tests/fixtures/capture_drawings/multiple-drawings",
			files:          []string{"drawing-multiple-drawings.project.dsl", "prm.cad.json", "prm.project.json", "prm.semantic-map.json"},
			sourceRelative: "tests/fixtures/capture_drawings/multiple-pages.FCStd",
		},
	}
	for _, tc := range cases {
		for _, rel := range tc.files {
			repoPath := filepath.Join(c.repo, filepath.FromSlash(tc.repoRelative), rel)
			enginePath := filepath.Join(c.repoRoot, "testdata", "projects", "freecad", filepath.FromSlash(tc.engineRelative), rel)
			repoData, err := os.ReadFile(repoPath)
			if err != nil {
				c.t.Fatalf("FreeCAD drawing fixture unavailable: %s: %v", repoPath, err)
			}
			engineData, err := os.ReadFile(enginePath)
			if err != nil {
				c.t.Fatalf("Engine drawing fixture unavailable: %s: %v", enginePath, err)
			}
			if !bytes.Equal(repoData, engineData) {
				c.t.Fatalf("Engine drawing fixture %s is out of sync with FreeCAD fixture %s", enginePath, repoPath)
			}
		}
		repoSource := filepath.Join(c.repo, filepath.FromSlash(tc.sourceRelative))
		engineSource := filepath.Join(c.repoRoot, "testdata", "projects", "freecad", filepath.FromSlash(tc.engineRelative), "input", "model.FCStd")
		repoData, err := os.ReadFile(repoSource)
		if err != nil {
			c.t.Fatalf("FreeCAD drawing source unavailable: %s: %v", repoSource, err)
		}
		engineData, err := os.ReadFile(engineSource)
		if err != nil {
			c.t.Fatalf("Engine drawing source unavailable: %s: %v", engineSource, err)
		}
		if !bytes.HasPrefix(repoData, []byte("PK")) {
			c.t.Fatalf("FreeCAD drawing source %s is not a real FCStd archive", repoSource)
		}
		if !bytes.Equal(repoData, engineData) {
			c.t.Fatalf("Engine drawing source %s is out of sync with FreeCAD source %s", engineSource, repoSource)
		}
	}
}

func (c *completeRehearsalContext) validateProjectTwice(projectDir string) {
	c.t.Helper()
	for run := 0; run < 2; run++ {
		stdout, err := executeHarnessCommand(c.t, []string{"validate", "--project", projectDir})
		c.require(err == nil, "drawing project validation run %d failed: %v", run+1, err)
		c.require(strings.Contains(stdout, "Validation succeeded"), "drawing project validation run %d output = %q", run+1, stdout)
	}
}

func (c *completeRehearsalContext) requireDrawingSemanticProjection(projectDir string, tc completeRehearsalDrawingCase) map[string]any {
	c.t.Helper()
	path := filepath.Join(projectDir, "prm.cad.json")
	contract, err := cad.Load(path)
	if err != nil {
		c.t.Fatalf("%s cad.Load: %v", tc.name, err)
	}
	firstModel, err := semantic.BuildFromCapture(contract)
	if err != nil {
		c.t.Fatalf("%s BuildFromCapture: %v", tc.name, err)
	}
	if err := semantic.Validate(firstModel); err != nil {
		c.t.Fatalf("%s semantic Validate: %v", tc.name, err)
	}
	firstJSON, err := semantic.CanonicalJSON(firstModel)
	if err != nil {
		c.t.Fatalf("%s CanonicalJSON: %v", tc.name, err)
	}
	repeatedModel, err := semantic.BuildFromCapture(contract)
	if err != nil {
		c.t.Fatalf("%s repeated BuildFromCapture: %v", tc.name, err)
	}
	repeatedJSON, err := semantic.CanonicalJSON(repeatedModel)
	if err != nil {
		c.t.Fatalf("%s repeated CanonicalJSON: %v", tc.name, err)
	}
	c.require(bytes.Equal(firstJSON, repeatedJSON), "%s semantic projection is not byte-stable across repeated builds", tc.name)

	reordered, err := cad.Load(path)
	if err != nil {
		c.t.Fatalf("%s reordered cad.Load: %v", tc.name, err)
	}
	slices.Reverse(reordered.Entities.Drawings)
	for index := range reordered.Entities.Drawings {
		slices.Reverse(reordered.Entities.Drawings[index].ComponentIDs)
		slices.Reverse(reordered.Entities.Drawings[index].Sheets)
	}
	reorderedModel, err := semantic.BuildFromCapture(reordered)
	if err != nil {
		c.t.Fatalf("%s reordered BuildFromCapture: %v", tc.name, err)
	}
	reorderedJSON, err := semantic.CanonicalJSON(reorderedModel)
	if err != nil {
		c.t.Fatalf("%s reordered CanonicalJSON: %v", tc.name, err)
	}
	c.require(bytes.Equal(firstJSON, reorderedJSON), "%s semantic projection depends on capture drawing/sheet/component ordering", tc.name)
	c.require(!bytes.Contains(firstJSON, []byte(`"nativeRef"`)), "%s semantic JSON leaked nativeRef field", tc.name)
	c.require(!bytes.Contains(firstJSON, []byte(`"PageA"`)) && !bytes.Contains(firstJSON, []byte(`"PageB"`)),
		"%s semantic JSON leaked native page selector", tc.name)
	if len(tc.expected) == 0 {
		c.require(len(firstModel.Drawings) == 0, "%s expected zero drawings, got %d", tc.name, len(firstModel.Drawings))
		c.require(bytes.Contains(firstJSON, []byte(`"drawings":[]`)), "%s zero drawings did not serialize as []", tc.name)
	}

	byID := make(map[string]semantic.Drawing, len(firstModel.Drawings))
	for _, drawing := range firstModel.Drawings {
		byID[drawing.ID] = drawing
	}
	c.require(len(firstModel.Drawings) == len(tc.expected), "%s drawings = %d, want %d", tc.name, len(firstModel.Drawings), len(tc.expected))
	drawingIDs := make([]string, 0, len(firstModel.Drawings))
	nativeSelectors := map[string]struct{}{}
	sheetOrders := map[string][]int{}
	for _, want := range tc.expected {
		drawing, ok := byID[want.id]
		c.require(ok, "%s missing semantic drawing %q", tc.name, want.id)
		c.require(drawing.Name == want.name, "%s drawing %q name = %q, want %q", tc.name, want.id, drawing.Name, want.name)
		c.require(drawing.Resource.Topology == "embedded", "%s drawing %q topology = %q, want embedded", tc.name, want.id, drawing.Resource.Topology)
		c.require(drawing.Resource.Path == "", "%s embedded drawing %q must not declare resource path", tc.name, want.id)
		wantComponents := append([]string(nil), want.componentIDs...)
		gotComponents := append([]string(nil), drawing.ComponentIDs...)
		slices.Sort(wantComponents)
		slices.Sort(gotComponents)
		c.require(slices.Equal(gotComponents, wantComponents), "%s drawing %q components = %v, want %v", tc.name, want.id, gotComponents, wantComponents)
		c.require(len(drawing.Sheets) == len(want.sheets), "%s drawing %q sheets = %d, want %d", tc.name, want.id, len(drawing.Sheets), len(want.sheets))
		var orders []int
		for index, wantSheet := range want.sheets {
			sheet := drawing.Sheets[index]
			c.require(sheet.ID == wantSheet.id, "%s drawing %q sheet[%d] id = %q, want %q", tc.name, want.id, index, sheet.ID, wantSheet.id)
			c.require(sheet.Name == wantSheet.name, "%s drawing %q sheet %q name = %q, want %q", tc.name, want.id, sheet.ID, sheet.Name, wantSheet.name)
			c.require(sheet.Order == wantSheet.order, "%s drawing %q sheet %q order = %d, want %d", tc.name, want.id, sheet.ID, sheet.Order, wantSheet.order)
			c.require(sheet.NativeType == "TechDraw::DrawPage", "%s drawing %q sheet %q native type = %q", tc.name, want.id, sheet.ID, sheet.NativeType)
			c.require(sheet.NativeRef == wantSheet.nativeRef, "%s drawing %q sheet %q internal native selector = %q, want %q", tc.name, want.id, sheet.ID, sheet.NativeRef, wantSheet.nativeRef)
			c.require(drawing.ID != sheet.NativeRef, "%s semantic drawing ID %q equals native sheet selector", tc.name, drawing.ID)
			nativeSelectors[sheet.NativeRef] = struct{}{}
			orders = append(orders, sheet.Order)
		}
		for i := 1; i < len(orders); i++ {
			c.require(orders[i-1] < orders[i], "%s drawing %q sheet orders are not strictly increasing: %v", tc.name, want.id, orders)
		}
		if len(want.componentIDs) > 0 {
			matches := firstModel.DrawingsForComponent(want.componentIDs[0])
			found := false
			for _, match := range matches {
				if match.ID == want.id {
					found = true
					break
				}
			}
			c.require(found, "%s DrawingsForComponent(%q) did not return %q", tc.name, want.componentIDs[0], want.id)
		}
		drawingIDs = append(drawingIDs, drawing.ID)
		sheetOrders[drawing.ID] = orders
	}
	sort.Strings(drawingIDs)
	for _, drawingID := range drawingIDs {
		_, conflict := nativeSelectors[drawingID]
		c.require(!conflict, "%s semantic drawing ID %q collides with a native worksheet selector", tc.name, drawingID)
	}

	return map[string]any{
		"drawingCount":                len(firstModel.Drawings),
		"semanticDrawingIDs":          drawingIDs,
		"sheetOrders":                 sheetOrders,
		"embeddedTopology":            len(tc.expected) > 0,
		"semanticProjectionStable":    true,
		"captureOrderIndependent":     true,
		"nativeIdentityExcludedJSON":  true,
		"nativeSemanticIdentitySplit": true,
	}
}

func (c *completeRehearsalContext) requireDrawingRun(run *completeRehearsalRun, tc completeRehearsalDrawingCase, sourceHash, projectDir string) {
	c.t.Helper()
	stagedSource := filepath.Join(projectDir, "input", tc.sourceName)
	attemptSource := filepath.Join(run.attemptDir, "source", tc.sourceName)
	completeRehearsalRequireRegularFile(c.t, attemptSource)
	c.require(digestFile(c.t, stagedSource) == sourceHash, "%s staged drawing source changed before assertion", tc.name)
	attemptSourceInfo, err := os.Stat(attemptSource)
	c.require(err == nil, "%s stat attempt source: %v", tc.name, err)
	stagedSourceInfo, err := os.Stat(stagedSource)
	c.require(err == nil, "%s stat staged source: %v", tc.name, err)
	c.require(!os.SameFile(attemptSourceInfo, stagedSourceInfo), "%s attempt source aliases project source", tc.name)

	manifestRaw := readEvidenceProofFile(c.t, run.manifestPath)
	completeRehearsalRequireNoDrawingTokens(c.t, manifestRaw, tc.name+" manifest")
	manifest := completeRehearsalReadJSONMap(c.t, run.manifestPath)
	c.requireStringField(manifest, "schemaVersion", "1.0", tc.name+" manifest")
	c.requireStringField(manifest, "sourceDocument", "source/"+tc.sourceName, tc.name+" manifest")
	c.require(len(completeRehearsalSliceField(c.t, manifest, "parameterAssignments", tc.name+" manifest")) == 0, "%s manifest has parameter assignments", tc.name)
	c.require(len(completeRehearsalSliceField(c.t, manifest, "outputs", tc.name+" manifest")) == 0, "%s manifest has outputs", tc.name)
	c.require(manifest["partMutations"] == nil && manifest["assemblyMutations"] == nil, "%s manifest has unexpected mutations", tc.name)

	verificationRaw := readEvidenceProofFile(c.t, run.verificationPath)
	completeRehearsalRequireNoDrawingTokens(c.t, verificationRaw, tc.name+" verification request")
	verification := completeRehearsalReadJSONMap(c.t, run.verificationPath)
	observe := completeRehearsalMapField(c.t, verification, "observe", tc.name+" verification")
	c.requireBoolField(observe, "components", false, tc.name+" observe.components")
	c.requireBoolField(observe, "parameters", false, tc.name+" observe.parameters")
	c.requireBoolField(observe, "metadata", true, tc.name+" observe.metadata")
	c.requireBoolField(observe, "references", true, tc.name+" observe.references")
	expected := completeRehearsalMapField(c.t, verification, "expected", tc.name+" verification")
	c.require(len(completeRehearsalSliceField(c.t, expected, "parameters", tc.name+" expected")) == 0, "%s expected parameters not empty", tc.name)
	c.require(len(completeRehearsalSliceField(c.t, expected, "components", tc.name+" expected")) == 0, "%s expected components not empty", tc.name)
	expectedMetadata := completeRehearsalIndexObjects(c.t, completeRehearsalSliceField(c.t, expected, "metadata", tc.name+" expected"), "key", tc.name+" expected.metadata")
	c.requireStringField(expectedMetadata["working_copy_sha256"], "value", sourceHash, tc.name+" expected working-copy metadata")
	expectedReferences := completeRehearsalIndexObjects(c.t, completeRehearsalSliceField(c.t, expected, "references", tc.name+" expected"), "kind", tc.name+" expected.references")
	c.requireStringField(expectedReferences["working_copy_path"], "name", run.attemptDir, tc.name+" expected working-copy reference")

	observedRaw := readEvidenceProofFile(c.t, run.observedPath)
	completeRehearsalRequireNoDrawingTokens(c.t, observedRaw, tc.name+" observed")
	observed := completeRehearsalReadJSONMap(c.t, run.observedPath)
	c.requireStringField(observed, "schemaVersion", "1.0", tc.name+" observed")
	workingCopy := completeRehearsalMapField(c.t, observed, "workingCopy", tc.name+" observed")
	c.requireStringField(workingCopy, "path", run.attemptDir, tc.name+" observed working copy")
	c.requireStringField(workingCopy, "sha256", sourceHash, tc.name+" observed working copy")
	observation := completeRehearsalMapField(c.t, observed, "observation", tc.name+" observed")
	if _, hasDrawings := observation["drawings"]; hasDrawings {
		c.t.Fatalf("%s observed output unexpectedly carries drawings", tc.name)
	}
	observedMetadata := completeRehearsalIndexObjects(c.t, completeRehearsalSliceField(c.t, observation, "metadata", tc.name+" observed"), "key", tc.name+" observed.metadata")
	c.requireStringField(observedMetadata["working_copy_sha256"], "value", sourceHash, tc.name+" observed working-copy metadata")
	observedReferences := completeRehearsalIndexObjects(c.t, completeRehearsalSliceField(c.t, observation, "references", tc.name+" observed"), "kind", tc.name+" observed.references")
	c.requireStringField(observedReferences["working_copy_path"], "name", run.attemptDir, tc.name+" observed working-copy reference")

	traversalRaw := readEvidenceProofFile(c.t, run.traversalPath)
	completeRehearsalRequireNoDrawingTokens(c.t, traversalRaw, tc.name+" reference traversal")
	traversal := completeRehearsalReadJSONMap(c.t, run.traversalPath)
	c.requireStringField(traversal, "schemaVersion", "1.0", tc.name+" reference traversal")
	c.requireStringField(traversal, "status", "succeeded", tc.name+" reference traversal")
	c.require(len(completeRehearsalSliceField(c.t, traversal, "edges", tc.name+" reference traversal")) > 0, "%s reference traversal has no edges", tc.name)

	integrityRequestRaw := readEvidenceProofFile(c.t, run.integrityRequestPath)
	completeRehearsalRequireNoDrawingTokens(c.t, integrityRequestRaw, tc.name+" integrity request")
	integrityRequest := completeRehearsalReadJSONMap(c.t, run.integrityRequestPath)
	requestResources := completeRehearsalSliceField(c.t, integrityRequest, "resources", tc.name+" integrity request")
	c.require(len(requestResources) == 1, "%s integrity request resources = %d, want 1", tc.name, len(requestResources))
	requestResource := completeRehearsalObject(c.t, requestResources[0], tc.name+" integrity resource")
	c.requireStringField(requestResource, "logicalId", tc.modelLogicalID, tc.name+" integrity request")
	c.requireStringField(requestResource, "kind", "model", tc.name+" integrity request")
	c.requireStringField(requestResource, "materializedCoordinate", "source/"+tc.sourceName, tc.name+" integrity request")
	c.requireStringField(requestResource, "baselineSha256", sourceHash, tc.name+" integrity request")
	c.requireBoolField(requestResource, "expectsPersistedResult", true, tc.name+" integrity request")

	integrityEvidenceRaw := readEvidenceProofFile(c.t, run.integrityEvidencePath)
	completeRehearsalRequireNoDrawingTokens(c.t, integrityEvidenceRaw, tc.name+" integrity evidence")
	integrityEvidence := completeRehearsalReadJSONMap(c.t, run.integrityEvidencePath)
	evidenceResources := completeRehearsalSliceField(c.t, integrityEvidence, "resources", tc.name+" integrity evidence")
	c.require(len(evidenceResources) == 1, "%s integrity evidence resources = %d, want 1", tc.name, len(evidenceResources))
	evidenceResource := completeRehearsalObject(c.t, evidenceResources[0], tc.name+" integrity evidence")
	c.requireStringField(evidenceResource, "logicalId", tc.modelLogicalID, tc.name+" integrity evidence")
	c.requireStringField(evidenceResource, "baselineSha256", sourceHash, tc.name+" integrity evidence")
	c.requireStringField(evidenceResource, "status", "observed", tc.name+" integrity evidence")
	persistedResult := completeRehearsalMapField(c.t, evidenceResource, "persistedResult", tc.name+" integrity evidence")
	c.requireStringField(persistedResult, "coordinate", "source/"+tc.sourceName, tc.name+" integrity evidence")
	c.requireStringField(persistedResult, "sha256", digestFile(c.t, attemptSource), tc.name+" integrity evidence")

	result := completeRehearsalReadJSONMap(c.t, run.resultPath)
	c.requireStringField(result, "status", "succeeded", tc.name+" runtime result")
	c.require(len(completeRehearsalSliceField(c.t, result, "artifacts", tc.name+" result")) == 0, "%s native-only result declared artifacts", tc.name)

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
		"metadata": "pass", "parameters": "skipped", "references": "pass",
	})
	completeRehearsalRequireNoDrawingTokensInTree(c.t, run.packageDir, tc.name+" record package")
	completeRehearsalRequireNoDrawingTokensInTree(c.t, filepath.Join(run.packageDir, "records"), tc.name+" records")

	referenceRecord := completeRehearsalReadJSONMap(c.t, filepath.Join(run.packageDir, "records", "prm.reference-record.json"))
	reference := completeRehearsalMapField(c.t, referenceRecord, "reference", tc.name+" reference record")
	c.requireStringField(reference, "status", "succeeded", tc.name+" reference record")
	for _, item := range completeRehearsalSliceField(c.t, reference, "edges", tc.name+" reference record") {
		edge := completeRehearsalObject(c.t, item, tc.name+" reference edge")
		kind := completeRehearsalStringField(c.t, edge, "kind", tc.name+" reference edge")
		c.require(kind != "drawing" && kind != "technical_drawing", "%s reference record emitted drawing relationship kind %q", tc.name, kind)
	}
}

func completeRehearsalRequireNoDrawingTokens(t *testing.T, data []byte, label string) {
	t.Helper()
	for _, token := range []string{"drw.", "sht."} {
		if bytes.Contains(data, []byte(token)) {
			t.Fatalf("%s leaks semantic drawing/sheet identity %q", label, token)
		}
	}
}

func completeRehearsalRequireNoDrawingTokensInTree(t *testing.T, root, label string) {
	t.Helper()
	err := filepath.Walk(root, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if info.IsDir() {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		for _, token := range []string{"drw.", "sht."} {
			if bytes.Contains(data, []byte(token)) {
				return fmt.Errorf("%s leaks semantic drawing/sheet identity %q in %s", label, token, filepath.Base(path))
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
