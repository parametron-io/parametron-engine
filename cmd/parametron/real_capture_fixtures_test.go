package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"parametron/internal/engine/cad"
)

// #93 Engine acceptance: verbatim real FreeCAD capture projects synchronized
// from parametron-freecad are ingested through normal project-mode validation
// and semantic projection without structural repair.

var syncedRealCaptureFixtures = []struct {
	name          string
	project       string
	expectedFiles []string
}{
	{
		name:    "canonical-lifecycle",
		project: "rehearsal/canonical-lifecycle",
		expectedFiles: []string{
			"cube.project.dsl",
			"input/cube.FCStd",
			"prm.cad.json",
			"prm.project.json",
			"prm.semantic-map.json",
			"tables/cube_variants.json",
		},
	},
	{
		name:    "metadata-coexistence",
		project: "rehearsal/metadata-coexistence",
		expectedFiles: []string{
			"input/metadata-coexistence.FCStd",
			"metadata.project.dsl",
			"prm.cad.json",
			"prm.project.json",
			"prm.semantic-map.json",
		},
	},
}

func TestValidateProjectAcceptsSyncedRealFreeCADCaptureFixtures(t *testing.T) {
	fixtureRoot := filepath.Join(findRepoRoot(t), "testdata", "projects", "freecad")

	for _, scenario := range syncedRealCaptureFixtures {
		scenario := scenario
		t.Run(scenario.name, func(t *testing.T) {
			projectDir := filepath.Join(fixtureRoot, scenario.project)
			for _, entryPath := range projectEntrypoints(projectDir) {
				entryPath := entryPath
				t.Run(filepath.Base(entryPath), func(t *testing.T) {
					var firstOutput string
					for run := 0; run < 2; run++ {
						stdout, err := executeHarnessCommand(t, []string{"validate", "--project", entryPath})
						if err != nil {
							t.Fatalf("validate --project failed on run %d: %v", run, err)
						}
						if !strings.Contains(stdout, "Validation succeeded") {
							t.Fatalf("unexpected validate output on run %d: %q", run, stdout)
						}
						if run == 0 {
							firstOutput = stdout
							continue
						}
						if stdout != firstOutput {
							t.Fatalf("validate output differed between repeated runs\nfirst:  %q\nsecond: %q", firstOutput, stdout)
						}
					}
				})
			}
		})
	}
}

func TestSyncedRealFreeCADCaptureFixturesMatchSourceFingerprints(t *testing.T) {
	fixtureRoot := filepath.Join(findRepoRoot(t), "testdata", "projects", "freecad")

	for _, scenario := range syncedRealCaptureFixtures {
		scenario := scenario
		t.Run(scenario.name, func(t *testing.T) {
			projectDir := filepath.Join(fixtureRoot, scenario.project)
			contract, err := cad.Load(filepath.Join(projectDir, "prm.cad.json"))
			if err != nil {
				t.Fatalf("cad.Load returned error: %v", err)
			}
			sourcePath := filepath.Join(projectDir, filepath.FromSlash(contract.SourceDocument.Path))
			data, err := os.ReadFile(sourcePath)
			if err != nil {
				t.Fatalf("read source document %q: %v", sourcePath, err)
			}
			if len(data) < 2 || !bytes.Equal(data[:2], []byte("PK")) {
				t.Fatalf("%s is not a real FCStd archive; fetch Git LFS fixtures with git lfs pull", sourcePath)
			}
			sum := sha256.Sum256(data)
			want := "sha256:" + hex.EncodeToString(sum[:])
			if contract.SourceDocument.Fingerprint != want {
				t.Fatalf("capture source fingerprint %q does not match source bytes %q", contract.SourceDocument.Fingerprint, want)
			}
		})
	}
}

func TestSyncedRealFreeCADCaptureFixturesUseCanonicalContractFiles(t *testing.T) {
	fixtureRoot := filepath.Join(findRepoRoot(t), "testdata", "projects", "freecad")

	for _, scenario := range syncedRealCaptureFixtures {
		scenario := scenario
		t.Run(scenario.name, func(t *testing.T) {
			projectDir := filepath.Join(fixtureRoot, scenario.project)
			var got []string
			if err := filepath.Walk(projectDir, func(path string, info os.FileInfo, err error) error {
				if err != nil {
					return err
				}
				if info.IsDir() {
					return nil
				}
				rel, err := filepath.Rel(projectDir, path)
				if err != nil {
					return err
				}
				got = append(got, filepath.ToSlash(rel))
				return nil
			}); err != nil {
				t.Fatalf("walk fixture %q: %v", projectDir, err)
			}
			slices.Sort(got)
			want := append([]string(nil), scenario.expectedFiles...)
			slices.Sort(want)
			if !slices.Equal(got, want) {
				t.Fatalf("unexpected fixture files\ngot:  %v\nwant: %v", got, want)
			}
			for _, rel := range got {
				if strings.HasSuffix(rel, ".json") && !strings.Contains(rel, "/") && !strings.HasPrefix(rel, "prm.") {
					t.Fatalf("project-root JSON %q is outside the canonical prm.* contract namespace", rel)
				}
			}
		})
	}
}

func TestSyncedRealFreeCADCaptureFixturesDocumentProvenance(t *testing.T) {
	rehearsalRoot := filepath.Join(findRepoRoot(t), "testdata", "projects", "freecad", "rehearsal")
	readmeBytes, err := os.ReadFile(filepath.Join(rehearsalRoot, "README.md"))
	if err != nil {
		t.Fatalf("read rehearsal fixture README: %v", err)
	}
	readme := string(readmeBytes)

	for _, scenario := range syncedRealCaptureFixtures {
		projectDir := filepath.Join(rehearsalRoot, filepath.Base(scenario.project))
		err := filepath.Walk(projectDir, func(path string, info os.FileInfo, err error) error {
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
			sum := sha256.Sum256(data)
			digest := hex.EncodeToString(sum[:])
			if !strings.Contains(readme, digest) {
				return fmt.Errorf("README.md does not record SHA-256 %s for %s", digest, filepath.Base(path))
			}
			return nil
		})
		if err != nil {
			t.Fatalf("%s fixture provenance: %v", scenario.name, err)
		}
	}
}
