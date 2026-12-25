package semantic

import (
	"bytes"
	"path/filepath"
	"slices"
	"testing"

	"parametron/internal/engine/cad"
)

// #93 Engine acceptance: real FreeCAD capture projects synchronized from
// parametron-freecad project deterministically into the semantic model.

func TestSyncedRealFreeCADCaptureFixturesProjectDeterministically(t *testing.T) {
	cases := []struct {
		name           string
		project        string
		logicalID      string
		components     int
		features       int
		parameters     []string
		metadata       map[string]metadataExpectation
		drawings       int
		excludedString []string
	}{
		{
			name:           "canonical-lifecycle",
			project:        "rehearsal/canonical-lifecycle",
			logicalID:      "cube_canonical_lifecycle_model",
			components:     5,
			features:       9,
			parameters:     []string{"boxLength", "boxWidth", "boxHeight", "holeDia", "boxChamfer"},
			drawings:       0,
			excludedString: []string{"nativeRef", "NativeRef", "identitySource"},
		},
		{
			name:       "metadata-coexistence",
			project:    "rehearsal/metadata-coexistence",
			logicalID:  "metadata_coexistence_model",
			components: 3,
			features:   1,
			parameters: []string{"pilotValue"},
			metadata: map[string]metadataExpectation{
				"meta.enclosure.material":  {key: "material", valueType: "string", nativeType: "App::PropertyString"},
				"meta.enclosure.tagged":    {key: "tagged", valueType: "boolean", nativeType: "App::PropertyBool"},
				"meta.enclosure.mass":      {key: "mass", valueType: "number", nativeType: "App::PropertyFloat"},
				"meta.enclosure.revision":  {key: "revision", valueType: "number", nativeType: "App::PropertyInteger"},
				"meta.enclosure.tolerance": {key: "tolerance", valueType: "number", nativeType: "App::PropertyFloatConstraint"},
				"meta.enclosure.sequence":  {key: "sequence", valueType: "number", nativeType: "App::PropertyIntegerConstraint"},
			},
			drawings: 0,
			excludedString: []string{
				"MetadataBody", "DeletionMarker", "nativeRef", "NativeRef", "identitySource",
			},
		},
	}

	for _, tc := range cases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join("..", "..", "..", "testdata", "projects", "freecad", tc.project, "prm.cad.json")
			contract, err := cad.Load(path)
			if err != nil {
				t.Fatalf("cad.Load returned error: %v", err)
			}

			firstModel, err := BuildFromCapture(contract)
			if err != nil {
				t.Fatalf("BuildFromCapture(first) returned error: %v", err)
			}
			if err := Validate(firstModel); err != nil {
				t.Fatalf("Validate returned error: %v", err)
			}
			secondModel, err := BuildFromCapture(contract)
			if err != nil {
				t.Fatalf("BuildFromCapture(second) returned error: %v", err)
			}
			first, err := CanonicalJSON(firstModel)
			if err != nil {
				t.Fatalf("CanonicalJSON(first) returned error: %v", err)
			}
			second, err := CanonicalJSON(secondModel)
			if err != nil {
				t.Fatalf("CanonicalJSON(second) returned error: %v", err)
			}
			if !bytes.Equal(first, second) {
				t.Fatalf("repeated projection was not byte-stable\nfirst:  %s\nsecond: %s", first, second)
			}

			if firstModel.SourceDocumentLogicalID != tc.logicalID {
				t.Fatalf("sourceDocumentLogicalId = %q, want %q", firstModel.SourceDocumentLogicalID, tc.logicalID)
			}
			if len(firstModel.Components) != tc.components {
				t.Fatalf("components = %d, want %d", len(firstModel.Components), tc.components)
			}
			if len(firstModel.Features) != tc.features {
				t.Fatalf("features = %d, want %d", len(firstModel.Features), tc.features)
			}
			if len(firstModel.ParameterGroups) != 1 {
				t.Fatalf("parameter groups = %d, want 1", len(firstModel.ParameterGroups))
			}
			parameterNames := make([]string, 0, len(firstModel.Parameters))
			for _, parameter := range firstModel.Parameters {
				parameterNames = append(parameterNames, parameter.Name)
			}
			slices.Sort(parameterNames)
			wantParameters := append([]string(nil), tc.parameters...)
			slices.Sort(wantParameters)
			if !slices.Equal(parameterNames, wantParameters) {
				t.Fatalf("parameters = %v, want %v", parameterNames, wantParameters)
			}
			if len(firstModel.Drawings) != tc.drawings {
				t.Fatalf("drawings = %d, want %d", len(firstModel.Drawings), tc.drawings)
			}

			metadataByID := make(map[string]Metadata, len(firstModel.Metadata))
			for _, entry := range firstModel.Metadata {
				metadataByID[entry.ID] = entry
			}
			if len(metadataByID) != len(tc.metadata) {
				t.Fatalf("metadata = %d, want %d", len(metadataByID), len(tc.metadata))
			}
			for id, want := range tc.metadata {
				got, ok := metadataByID[id]
				if !ok {
					t.Fatalf("missing metadata %q in %#v", id, firstModel.Metadata)
				}
				if got.Key != want.key || got.ValueType != want.valueType || got.NativeType != want.nativeType {
					t.Fatalf("metadata %q = (key=%q valueType=%q nativeType=%q), want %+v", id, got.Key, got.ValueType, got.NativeType, want)
				}
				if got.OwnerID != "cmp.enclosure" || got.ComponentID != "cmp.enclosure" {
					t.Fatalf("metadata %q owner = (%q, %q), want cmp.enclosure", id, got.OwnerID, got.ComponentID)
				}
				if !got.Observable || !got.Writable {
					t.Fatalf("metadata %q capability = observable:%v writable:%v, want both true", id, got.Observable, got.Writable)
				}
			}

			for _, excluded := range tc.excludedString {
				if bytes.Contains(first, []byte(excluded)) {
					t.Fatalf("internal native mapping leaked into semantic JSON: %s", excluded)
				}
			}

			reordered, err := cad.Load(path)
			if err != nil {
				t.Fatalf("cad.Load(reordered) returned error: %v", err)
			}
			slices.Reverse(reordered.Entities.Components)
			slices.Reverse(reordered.Entities.Features)
			slices.Reverse(reordered.Entities.ParameterGroups)
			slices.Reverse(reordered.Entities.Parameters)
			slices.Reverse(reordered.Entities.Metadata)
			reorderedModel, err := BuildFromCapture(reordered)
			if err != nil {
				t.Fatalf("BuildFromCapture(reordered) returned error: %v", err)
			}
			reorderedJSON, err := CanonicalJSON(reorderedModel)
			if err != nil {
				t.Fatalf("CanonicalJSON(reordered) returned error: %v", err)
			}
			if !bytes.Equal(first, reorderedJSON) {
				t.Fatalf("projection depended on capture ordering\nfirst:     %s\nreordered: %s", first, reorderedJSON)
			}
		})
	}
}

type metadataExpectation struct {
	key        string
	valueType  string
	nativeType string
}
