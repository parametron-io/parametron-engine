#!/usr/bin/env python3
"""Permanent opt-in coverage for the complete real-FreeCAD rehearsal wrapper
driven by scripts/cad_runtime_integration_proof.py --mode complete-real.

This module is skipped by default because it builds the sibling
parametron-freecad launcher and runs real FreeCAD 1.1.4. To run it for real:

    nix develop --command env PARAMETRON_RUN_FREECAD_INTEGRATION=1 \
      python3 -m unittest scripts.tests.test_cad_runtime_complete_real_proof -v

A skip is only acceptable for ordinary default-suite runs; the explicit
command above must not skip.
"""

import functools
import json
import os
import subprocess
import sys
import tempfile
import unittest
from pathlib import Path

REPO_ROOT = Path(__file__).resolve().parents[2]
HARNESS = REPO_ROOT / "scripts" / "cad_runtime_integration_proof.py"
FREECAD_REPO = REPO_ROOT.parent / "parametron-freecad"
REQUIRED_ENV = "PARAMETRON_RUN_FREECAD_INTEGRATION"
REQUIRED_COMMAND = (
    "nix develop --command env PARAMETRON_RUN_FREECAD_INTEGRATION=1 "
    "python3 -m unittest scripts.tests.test_cad_runtime_complete_real_proof -v"
)

SCENARIO_ORDER = [
    "canonical_lifecycle_complete",
    "semantic_native_target_identity",
    "metadata_coexistence_complete",
    "metadata_pre_runtime_validation",
    "metadata_real_freecad_failures",
    "drawing_capture_relationships",
    "failure_rehearsal_matrix",
]
DETERMINISM_FLAGS = (
    "planHashEqual",
    "jobIDEqual",
    "resultBytesEqual",
    "runtimeManifestBytesEqual",
    "productManifestBytesEqual",
    "csvBytesEqual",
    "observedSemanticsStable",
    "verificationRequestStable",
    "recordPackageLayoutStable",
)


@functools.lru_cache(maxsize=1)
def single_complete_real_run():
    workspace = Path(tempfile.mkdtemp(prefix="parametron-complete-real-proof-"))
    report_path = workspace / "proof-report.json"
    result = subprocess.run(
        [
            sys.executable,
            str(HARNESS),
            "--mode",
            "complete-real",
            "--freecad-repo",
            str(FREECAD_REPO),
            "--workspace",
            str(workspace),
            "--report",
            str(report_path),
            "--keep-workspace",
        ],
        cwd=REPO_ROOT,
        capture_output=True,
        text=True,
        timeout=2400,
    )
    report = None
    if report_path.exists():
        report = json.loads(report_path.read_text(encoding="utf-8"))
    return {
        "workspace": workspace,
        "report_path": report_path,
        "report": report,
        "result": result,
    }


def require_passed(test):
    run = single_complete_real_run()
    ok = (
        run["result"].returncode == 0
        and run["report"] is not None
        and run["report"].get("status") == "passed"
        and run["report"].get("realCompleteRehearsal") is not None
    )
    if not ok:
        test.fail(
            "the shared `--mode complete-real` harness run did not pass; a "
            "skip is not permitted for this explicit real-integration gate.\n"
            f"returncode={run['result'].returncode}\n"
            f"stdout(tail)={run['result'].stdout[-4000:]}\n"
            f"stderr(tail)={run['result'].stderr[-4000:]}"
        )
    return run


def scenario(engine_report, name):
    for item in engine_report["scenarios"]:
        if item["name"] == name:
            return item
    raise AssertionError(
        f"scenario {name!r} not present: {[s['name'] for s in engine_report['scenarios']]}"
    )


def assert_determinism(test, facts):
    for flag in DETERMINISM_FLAGS:
        test.assertIs(facts["determinism"][flag], True, f"{flag} must be true")


@unittest.skipUnless(
    os.environ.get(REQUIRED_ENV) == "1",
    f"real FreeCAD integration is opt-in; run: {REQUIRED_COMMAND}",
)
class RealFreeCADCompleteRehearsalProofTests(unittest.TestCase):
    def test_wrapper_summary_and_embedded_engine_report(self):
        run = require_passed(self)
        report = run["report"]
        summary = report["realCompleteRehearsal"]
        self.assertEqual(summary["launcher"], "parametron-freecad")
        self.assertEqual(summary["host"], "freecadcmd")
        self.assertEqual(summary["freecadVersion"][:3], ["1", "1", "4"])
        self.assertEqual(summary["goTestExit"], 0)
        self.assertTrue(summary["determinismVerified"])
        self.assertTrue(summary["provenanceVerified"])
        self.assertEqual(summary["scenarioNames"], SCENARIO_ORDER)
        self.assertEqual(
            summary["scenarioStatuses"],
            {name: "passed" for name in SCENARIO_ORDER},
        )
        self.assertTrue(Path(summary["runtime"]).is_file())
        self.assertTrue(Path(summary["reportPath"]).is_file())
        self.assertEqual(
            json.loads(Path(summary["reportPath"]).read_text(encoding="utf-8")),
            summary["engineReport"],
        )
        self.assertEqual(summary["engineReport"]["status"], "passed")

    def test_all_required_scenarios_are_present_and_passed(self):
        engine_report = require_passed(self)["report"]["realCompleteRehearsal"]["engineReport"]
        self.assertEqual(
            [item["name"] for item in engine_report["scenarios"]], SCENARIO_ORDER
        )
        for item in engine_report["scenarios"]:
            self.assertEqual(item["status"], "passed")
            self.assertEqual(item["enginePath"], "normal-cli-project")

    def test_canonical_lifecycle_and_native_target_identity(self):
        engine_report = require_passed(self)["report"]["realCompleteRehearsal"]["engineReport"]
        canonical = scenario(engine_report, "canonical_lifecycle_complete")["facts"]
        self.assertEqual(canonical["letOverride"], "derivedLength=90")
        self.assertEqual(canonical["effectiveBoxLength"], 90)
        self.assertEqual(canonical["verificationOutcome"], "pass")
        assert_determinism(self, canonical)
        target = scenario(engine_report, "semantic_native_target_identity")["facts"]
        self.assertEqual(target["semanticTargets"], ["Enclosure", "SacrificialMarker"])
        self.assertEqual(target["nativeTargets"], ["MetadataBody", "DeletionMarker"])
        self.assertEqual(target["verificationOutcome"], "pass")

    def test_metadata_coexistence_and_failure_cases(self):
        engine_report = require_passed(self)["report"]["realCompleteRehearsal"]["engineReport"]
        metadata = scenario(engine_report, "metadata_coexistence_complete")["facts"]
        self.assertEqual(metadata["metadataEntryCount"], 6)
        self.assertEqual(sorted(metadata["valueKinds"]), ["boolean", "integer", "number", "string"])
        self.assertEqual(len(metadata["semanticMetadataIDs"]), 6)
        self.assertEqual(metadata["nativeOwnerID"], "MetadataBody")
        self.assertEqual(metadata["verificationOutcome"], "pass")
        assert_determinism(self, metadata)
        pre_runtime = scenario(engine_report, "metadata_pre_runtime_validation")["facts"]
        self.assertEqual(pre_runtime["cases"], 9)
        for case in (
            "missing_metadata", "duplicate_metadata_declaration", "dsl_value_type_mismatch",
            "dsl_integer_fractional", "captured_native_kind_mismatch", "non_writable_capability",
            "non_observable_capability", "duplicate_native_owner_property", "invalid_native_identity",
        ):
            self.assertTrue(pre_runtime[case])
        failures = scenario(engine_report, "metadata_real_freecad_failures")["facts"]
        self.assertEqual(failures["cases"], 3)
        for case in ("missing_native_property", "unsupported_native_property_type", "read_only_native_property"):
            self.assertEqual(failures[case]["stage"], "metadata")
            self.assertTrue(failures[case]["sourceProtected"])

    def test_drawing_capture_relationships_and_no_leak(self):
        engine_report = require_passed(self)["report"]["realCompleteRehearsal"]["engineReport"]
        drawings = scenario(engine_report, "drawing_capture_relationships")["facts"]
        self.assertTrue(drawings["fixtureSyncVerified"])
        self.assertTrue(drawings["sourceNonDestructive"])
        self.assertTrue(drawings["drawingRelationshipsLeakFree"])
        self.assertEqual(
            set(drawings["projects"]),
            {"zero-drawings", "single-sheet", "multi-sheet", "multiple-drawings"},
        )
        expected_counts = {
            "zero-drawings": 0, "single-sheet": 1, "multi-sheet": 1, "multiple-drawings": 2,
        }
        for name, count in expected_counts.items():
            project = drawings["projects"][name]
            self.assertTrue(project["sourceProtected"])
            self.assertTrue(project["drawingLeakFree"])
            self.assertEqual(project["validationRepeats"], 2)
            projection = project["semanticProjection"]
            self.assertEqual(projection["drawingCount"], count)
            self.assertEqual(len(projection["semanticDrawingIDs"]), count)
            self.assertIs(projection["embeddedTopology"], count > 0)
            self.assertTrue(projection["semanticProjectionStable"])
            self.assertTrue(projection["captureOrderIndependent"])
            self.assertTrue(projection["nativeIdentityExcludedJSON"])
            self.assertTrue(projection["nativeSemanticIdentitySplit"])
        assert_determinism(self, drawings["projects"]["multiple-drawings"])

    def test_failure_rehearsal_matrix_and_real_failures(self):
        engine_report = require_passed(self)["report"]["realCompleteRehearsal"]["engineReport"]
        matrix = scenario(engine_report, "failure_rehearsal_matrix")["facts"]
        self.assertEqual(matrix["rowCount"], 8)
        self.assertTrue(matrix["sourceProtection"])
        self.assertTrue(matrix["noFalseSuccess"])
        self.assertTrue(matrix["partialEvidenceClosed"])
        self.assertEqual(len(matrix["rows"]), 8)
        for boundary, row in matrix["rows"].items():
            self.assertEqual(row["status"], "passed", boundary)
            self.assertTrue(row["sourceProtected"], boundary)
            self.assertTrue(row["noFalseSuccess"], boundary)
            self.assertTrue(row["permanentTests"], boundary)
        for name in ("invalid_dsl_syntax", "unresolved_target"):
            case = matrix["preRuntimeFailures"][name]
            self.assertTrue(case["failedBeforeRuntime"])
            self.assertTrue(case["sourceProtected"])
            self.assertTrue(case["noRuntimeAttempt"])
        real_failures = matrix["realFreeCADFailures"]
        self.assertEqual(real_failures["unsafe_target_deletion"]["stage"], "deletion")
        self.assertEqual(real_failures["unsafe_target_deletion"]["failureClass"], "runtime")
        self.assertEqual(real_failures["unsafe_target_deletion"]["failureStage"], "runtime")
        self.assertEqual(real_failures["document_open_failure"]["stage"], "document_open")
        self.assertEqual(real_failures["document_open_failure"]["failureClass"], "adapter")
        self.assertEqual(real_failures["document_open_failure"]["failureStage"], "adapter")
        for name, case in real_failures.items():
            self.assertTrue(case["sourceProtected"], name)
            self.assertTrue(case["noFalseSuccess"], name)
            self.assertTrue(case["partialEvidence"], name)
            self.assertIn("messageContains", case)

    def test_required_shas_failure_matrix_rows(self):
        engine_report = require_passed(self)["report"]["realCompleteRehearsal"]["engineReport"]
        matrix = scenario(engine_report, "failure_rehearsal_matrix")["facts"]
        self.assertEqual(
            set(matrix["rows"]),
            {
                "invalid_authoring_or_semantic_input",
                "invalid_or_malformed_runtime_contract",
                "unresolved_or_invalid_target",
                "unsafe_target_mutation",
                "metadata_key_type_capability_and_native_metadata_failure",
                "document_open_recompute_persistence_failure",
                "observation_reference_evidence_failure",
                "runtime_result_evidence_consumption_failure",
            },
        )


if __name__ == "__main__":
    unittest.main()
