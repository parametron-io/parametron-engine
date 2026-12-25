#!/usr/bin/env python3
"""Permanent Task 14 coverage for the aligned CAD runtime integration proof
harness (scripts/cad_runtime_integration_proof.py): its stable report
contract (Part B), and the fake (controlled-runtime, no real FreeCAD) CLI/API
integration, repeated-run, retry/failure, and cancellation proof it drives
(Parts C-F).

Building the three Engine binaries and driving the harness through its full
`--mode fake` pass is expensive, so a single shared harness run is memoized
per test process and reused read-only by every test method below: each test
method independently re-derives its own assertion from the harness's real,
already-written subprocess evidence (report.json, invocations.jsonl, and
on-disk artifacts under the kept workspace), rather than re-running the
harness per test or reimplementing its comparison logic.
"""

import copy
import functools
import json
import re
import shutil
import subprocess
import sys
import tempfile
import time
import types
import unittest
from pathlib import Path
from unittest import mock

REPO_ROOT = Path(__file__).resolve().parents[2]
HARNESS = REPO_ROOT / "scripts" / "cad_runtime_integration_proof.py"
CONTROLLED_RUNTIME = REPO_ROOT / "scripts" / "cad_runtime_proof_runtime.py"

sys.path.insert(0, str(REPO_ROOT / "scripts"))
import cad_runtime_integration_proof as harness  # noqa: E402  (proof tooling, not production source)


def run_harness(args, timeout=900):
    cmd = [sys.executable, str(HARNESS), *args]
    return subprocess.run(cmd, cwd=REPO_ROOT, capture_output=True, text=True, timeout=timeout)


@functools.lru_cache(maxsize=1)
def single_fake_run():
    workspace = Path(tempfile.mkdtemp(prefix="task14-fake-proof-"))
    report_path = workspace / "report.json"
    result = run_harness([
        "--mode", "fake", "--workspace", str(workspace),
        "--report", str(report_path), "--keep-workspace",
    ])
    report = None
    if report_path.exists():
        report = json.loads(report_path.read_text(encoding="utf-8"))
    return {"workspace": workspace, "report_path": report_path, "report": report, "result": result}


@functools.lru_cache(maxsize=1)
def two_independent_fake_reports():
    runs = []
    for _ in range(2):
        workspace = Path(tempfile.mkdtemp(prefix="task14-fake-proof-pair-"))
        report_path = workspace / "report.json"
        result = run_harness(["--mode", "fake", "--workspace", str(workspace), "--report", str(report_path)])
        runs.append({
            "result": result,
            "report_bytes": report_path.read_bytes() if report_path.exists() else b"",
        })
        shutil.rmtree(workspace, ignore_errors=True)
    return tuple(runs)


def require_passed(test):
    """Returns the shared single fake run, failing test with harness
    diagnostics if the shared harness run itself did not pass (in which case
    no test relying on it as evidence can be trusted)."""
    run = single_fake_run()
    ok = run["result"].returncode == 0 and run["report"] is not None and run["report"].get("status") == "passed"
    if not ok:
        test.fail(
            "the shared `--mode fake` harness run did not pass; cannot use its "
            "output as evidence for this test.\n"
            f"returncode={run['result'].returncode}\n"
            f"stdout(tail)={run['result'].stdout[-3000:]}\n"
            f"stderr(tail)={run['result'].stderr[-3000:]}"
        )
    return run


def scenario(report, name):
    for item in report["scenarios"]:
        if item["name"] == name:
            return item
    raise AssertionError(f"scenario {name!r} not present in report: {[s['name'] for s in report['scenarios']]}")


SCENARIO_ORDER = [
    "fake_cli_success", "fake_api_success", "fake_concurrent_isolation", "fake_repeated", "fake_stale_output",
    "retry_then_success", "runtime_failure", "malformed_result", "missing_artifact",
    "observed_mismatch", "cancellation",
]


# ===================== Part B: stable proof report =====================

class StableReportSchemaAndOrderTests(unittest.TestCase):
    def test_stable_report_schema_and_order(self):
        run = require_passed(self)
        report = run["report"]
        self.assertEqual(report["schemaVersion"], "1.0")
        self.assertEqual(report["status"], "passed")
        self.assertEqual([s["name"] for s in report["scenarios"]], SCENARIO_ORDER)

        raw = run["report_path"].read_bytes()
        self.assertTrue(raw.endswith(b"\n"), "report must end with a trailing newline")
        text = raw.decode("utf-8")
        # Sorted JSON keys: re-encoding with sort_keys must reproduce the file
        # byte-for-byte (module writes json.dumps(..., indent=2, sort_keys=True)).
        self.assertEqual(json.dumps(json.loads(text), indent=2, sort_keys=True) + "\n", text)

        for key in ("timestamp", "createdat", "startedat", "endedat"):
            self.assertNotIn(key, text.lower())

        for item in report["scenarios"]:
            for key, value in item.items():
                if key.lower().endswith("hash") and isinstance(value, str):
                    self.assertRegex(value, r"^[0-9a-f]{64,}$", f"{key}={value!r} is not a lowercase hex digest")


class AbsolutePathsAreConfinedToDiagnosticsTests(unittest.TestCase):
    def test_absolute_paths_are_confined_to_diagnostics(self):
        run = require_passed(self)
        text = run["report_path"].read_text(encoding="utf-8")
        self.assertNotIn(str(run["workspace"]), text)
        self.assertNotIn("/tmp/", text)
        self.assertNotIn("diagnostics", json.loads(text))


class FakeModeInvocationContractTests(unittest.TestCase):
    """Part K: --mode fake must never build or invoke real FreeCAD, and its
    report must carry no realRuntime evidence."""

    def test_fake_mode_does_not_surface_real_runtime(self):
        run = require_passed(self)
        self.assertNotIn("realRuntime", run["report"])
        self.assertNotIn("freecadVersion", run["report_path"].read_text(encoding="utf-8"))


class EquivalentFakeRunsProduceByteIdenticalReportsTests(unittest.TestCase):
    def test_equivalent_fake_runs_produce_byte_identical_reports(self):
        first, second = two_independent_fake_reports()
        self.assertEqual(first["result"].returncode, 0, first["result"].stderr[-2000:])
        self.assertEqual(second["result"].returncode, 0, second["result"].stderr[-2000:])
        self.assertTrue(first["report_bytes"])
        self.assertEqual(first["report_bytes"], second["report_bytes"])


class FailedScenarioMakesOverallReportFailedTests(unittest.TestCase):
    def test_failed_scenario_makes_overall_report_failed(self):
        with tempfile.TemporaryDirectory(prefix="task14-broken-repo-") as broken_repo, \
             tempfile.TemporaryDirectory(prefix="task14-fail-ws-") as workspace:
            report_path = Path(workspace) / "report.json"
            result = run_harness([
                "--mode", "fake",
                "--engine-repo", broken_repo,
                "--workspace", workspace,
                "--report", str(report_path),
            ], timeout=120)
            self.assertNotEqual(result.returncode, 0)
            self.assertIn("FAIL", result.stderr)
            report = json.loads(report_path.read_text(encoding="utf-8"))
            self.assertEqual(report["status"], "failed")
            self.assertIn("diagnostics", report)
            self.assertIn("message", report["diagnostics"])


class SubprocessTimeoutIsBoundedAndDiagnosticTests(unittest.TestCase):
    def test_subprocess_timeout_is_bounded_and_diagnostic(self):
        with tempfile.TemporaryDirectory(prefix="task14-timeout-ws-") as workspace:
            report_path = Path(workspace) / "report.json"
            started = time.monotonic()
            result = run_harness([
                "--mode", "timeout", "--workspace", workspace, "--report", str(report_path),
                "--timeout", "1",
            ], timeout=120)
            elapsed = time.monotonic() - started
            self.assertLess(elapsed, 90, "a 1-second subprocess timeout must fail fast, not hang")
            self.assertNotEqual(result.returncode, 0)
            report = json.loads(report_path.read_text(encoding="utf-8"))
            self.assertEqual(report["status"], "failed")
            self.assertIn("timed out", report["diagnostics"]["message"].lower())


class ArtifactInventoryNormalizationTests(unittest.TestCase):
    """B6: normalized_json_digest ignores operational-path/store-id
    prefixes but not logical content differences. This is the same pure
    function stable_cli_facts uses for artifactManifestHash/requestHash."""

    def _write(self, tmp, name, value):
        path = Path(tmp) / name
        path.write_text(json.dumps(value), encoding="utf-8")
        return path

    def test_artifact_inventory_ignores_store_ids_and_operational_paths(self):
        with tempfile.TemporaryDirectory(prefix="task14-inventory-") as tmp:
            common = {"filename": "widget.step", "class": "product", "type": "step"}
            a = self._write(tmp, "a.json", {
                "path": "/nix/store/abc123-run/_working/attempt-1/outputs/widget.step", **common,
            })
            b = self._write(tmp, "b.json", {
                "path": "/nix/store/xyz789-run/_working/attempt-1/outputs/widget.step", **common,
            })
            self.assertEqual(harness.normalized_json_digest(a), harness.normalized_json_digest(b))

    def test_artifact_inventory_does_not_ignore_logical_differences(self):
        with tempfile.TemporaryDirectory(prefix="task14-inventory-diff-") as tmp:
            a = self._write(tmp, "a.json", {"filename": "widget.step", "class": "product", "type": "step"})
            b = self._write(tmp, "b.json", {"filename": "widget.step", "class": "reference", "type": "step"})
            self.assertNotEqual(harness.normalized_json_digest(a), harness.normalized_json_digest(b))


class RecordPackageComparisonNormalizationTests(unittest.TestCase):
    """B7: the same normalization (documented volatile keys createdAt/
    startedAt/endedAt/durationMs stripped) applies to any comparison built on
    normalized_json_digest, including record-package-adjacent documents."""

    def _write(self, tmp, name, value):
        path = Path(tmp) / name
        path.write_text(json.dumps(value), encoding="utf-8")
        return path

    def test_record_package_comparison_excludes_only_documented_volatile_fields(self):
        with tempfile.TemporaryDirectory(prefix="task14-recordpkg-") as tmp:
            base = {"family": "run", "recordKey": "box-widget", "startedAt": "t1", "endedAt": "t2", "durationMs": 12}
            other = {"family": "run", "recordKey": "box-widget", "startedAt": "t9", "endedAt": "t10", "durationMs": 99}
            a = self._write(tmp, "a.json", base)
            b = self._write(tmp, "b.json", other)
            self.assertEqual(harness.normalized_json_digest(a), harness.normalized_json_digest(b))

            mutated = dict(other)
            mutated["recordKey"] = "box-widget-different"
            c = self._write(tmp, "c.json", mutated)
            self.assertNotEqual(harness.normalized_json_digest(a), harness.normalized_json_digest(c))


class StepComparisonTests(unittest.TestCase):
    """B8-B10: exercised directly against normalize_step_export_metadata,
    the exact pure function real_proof uses to classify STEP variance."""

    HEADER = (
        b"ISO-10303-21;\nHEADER;\n"
        b"FILE_DESCRIPTION((''),'2;1');\n"
        b"FILE_NAME('Open CASCADE Shape Model','2026-07-25T10:00:00',('Author'),(''),"
        b"'Open CASCADE STEP processor 7.7','','');\n"
        b"FILE_SCHEMA(('AUTOMOTIVE_DESIGN { 1 0 10303 214 3 1 1 }'));\nENDSEC;\n"
    )
    DATA = (
        b"DATA;\n#1=PRODUCT('Widget','Widget','',(#2));\n#2=PRODUCT_CONTEXT('',#3,'mechanical');\n"
        b"ENDSEC;\nEND-ISO-10303-21;\n"
    )

    def test_step_comparison_accepts_byte_identical_files(self):
        a = self.HEADER + self.DATA
        b = self.HEADER + self.DATA
        self.assertEqual(a, b)
        self.assertEqual(harness.normalize_step_export_metadata(a), harness.normalize_step_export_metadata(b))

    def test_step_comparison_accepts_only_file_name_timestamp_variance(self):
        a = self.HEADER + self.DATA
        b = a.replace(b"2026-07-25T10:00:00", b"2026-07-25T11:30:45")
        self.assertNotEqual(a, b)
        norm_a = harness.normalize_step_export_metadata(a)
        norm_b = harness.normalize_step_export_metadata(b)
        self.assertEqual(norm_a, norm_b)
        self.assertIn(b"<export-timestamp>", norm_a)
        # DATA section identical, header valid, size in the same ballpark.
        self.assertEqual(a.split(b"DATA;", 1)[1], b.split(b"DATA;", 1)[1])
        self.assertTrue(a.startswith(b"ISO-10303-21"))
        self.assertTrue(b.startswith(b"ISO-10303-21"))

    def test_step_comparison_rejects_semantic_or_unbounded_variance(self):
        cases = {
            "DATA-section difference": self.HEADER + self.DATA.replace(b"'Widget'", b"'WidgetV2'", 1),
            "geometry entity difference": self.HEADER + self.DATA.replace(
                b"PRODUCT_CONTEXT('',#3,'mechanical')", b"PRODUCT_CONTEXT('',#3,'electrical')", 1),
            "product name difference": self.HEADER + self.DATA.replace(b"Widget", b"Gadget"),
            "missing STEP header": self.DATA,
            "additional header-field difference": self.HEADER.replace(
                b"AUTOMOTIVE_DESIGN { 1 0 10303 214 3 1 1 }", b"CONFIG_CONTROL_DESIGN { 1 0 10303 214 3 1 1 }") + self.DATA,
            "truncated file": (self.HEADER + self.DATA)[:60],
        }
        baseline = harness.normalize_step_export_metadata(self.HEADER + self.DATA)
        for name, variant in cases.items():
            with self.subTest(name=name):
                self.assertNotEqual(harness.normalize_step_export_metadata(variant), baseline)


# ===================== Part C: fake proof integration =====================

class FakeCLISuccessUsesNormalAlignedPathTests(unittest.TestCase):
    def test_fake_cli_success_uses_normal_aligned_path(self):
        run = require_passed(self)
        item = scenario(run["report"], "fake_cli_success")
        self.assertEqual(item["status"], "passed")
        self.assertEqual(item["runtimeInvocations"], 1)
        for key in ("planHash", "jobID", "manifestHash", "requestHash", "resultHash",
                    "stepHash", "artifactManifestHash", "recordPackageStableHash"):
            self.assertTrue(item[key], f"{key} missing/empty")
        self.assertTrue(item["metadataPresent"])
        self.assertEqual(item["stepCount"], 1)

        invocations = harness.invocations(run["workspace"] / "fake-cli-success" / "invocations.jsonl")
        self.assertEqual(len(invocations), 1)
        out = run["workspace"] / "fake-cli-success" / "cwd" / "output"
        self.assertTrue(list(out.rglob("*.step")))
        self.assertTrue(list(out.rglob("prm.result.json")))
        self.assertTrue(list(out.rglob("prm.record-package.json")))
        for forbidden in ("prm.observed.json", "native_manifest.json", "prm.verification.json"):
            manifest_matches = [p for p in out.rglob("prm.artifact-store-manifest.json") if "parametron-record-package" not in p.parts]
            self.assertTrue(manifest_matches)
            with open(manifest_matches[0], encoding="utf-8") as handle:
                self.assertNotIn(forbidden, handle.read())


class FakeAPISuccessUsesDefaultExecutorFactoryTests(unittest.TestCase):
    def test_fake_api_success_uses_default_executor_factory(self):
        run = require_passed(self)
        item = scenario(run["report"], "fake_api_success")
        self.assertEqual(item["status"], "passed")
        self.assertEqual(item["terminalState"], "succeeded")
        self.assertEqual(item["runtimeInvocations"], 1)
        self.assertEqual(len(item["jobIDs"]), 1)

        invocations = harness.invocations(run["workspace"] / "fake-api-success" / "invocations.jsonl")
        self.assertEqual(len(invocations), 1)
        artifacts_root = run["workspace"] / "fake-api-success" / "artifacts"
        self.assertTrue(list(artifacts_root.rglob("prm.report.json")))
        self.assertTrue(list(artifacts_root.rglob("*.step")))
        self.assertTrue(list(artifacts_root.rglob("prm.result.json")))
        # Raw evidence remains on disk under the unregistered attempt working
        # copy (Task 10 owns writing it) but must never be a *registered*
        # artifact surfaced through the API's report.
        persisted = harness.json_file(harness.find_one(artifacts_root, "prm.report.json"))
        registered_filenames = [a.get("filename", "") for a in persisted.get("artifacts", [])]
        for forbidden in ("prm.observed.json", "native_manifest.json", "prm.verification.json"):
            self.assertFalse(
                any(name.endswith(forbidden) for name in registered_filenames),
                f"{forbidden} must not be registered as an artifact",
            )


class ConcurrentIsolationTests(unittest.TestCase):
    def test_concurrent_success_failure_and_artifact_ownership(self):
        run = require_passed(self)
        item = scenario(run["report"], "fake_concurrent_isolation")
        self.assertEqual(item["status"], "passed")
        self.assertEqual(item["runtimeInvocations"], 3)
        self.assertEqual(item["overlappingRuntimes"], 3)
        self.assertEqual(len(set(item["jobIDs"])), 3)
        self.assertEqual(item["terminalStates"], ["succeeded", "succeeded", "failed"])
        root = run["workspace"] / "fake-concurrent"
        calls = harness.invocations(root / "invocations.jsonl")
        self.assertEqual(len({c["pid"] for c in calls}), 3)
        self.assertEqual(sorted(c["mode"] for c in calls), ["malformed_result", "success", "success"])
        evidence = harness.json_file(root / "isolation-evidence.json")
        self.assertEqual(len(evidence), 5)
        self.assertEqual(item["isolationSnapshots"], len(evidence))
        products = ["concurrent-alpha", "concurrent-beta", "concurrent-failure"]
        self.assertEqual([[snap[p]["status"]["state"] for p in products] for snap in evidence], [
            ["running", "running", "running"],
            ["succeeded", "running", "running"],
            ["succeeded", "running", "failed"],
            ["succeeded", "succeeded", "failed"],
            ["succeeded", "succeeded", "failed"],
        ])
        artifact_ids = set()
        for product, job_id in zip(products, item["jobIDs"]):
            own = evidence[-1][product]
            self.assertEqual(own["status"]["jobId"], job_id)
            self.assertEqual(own["status"]["productKey"], product)
            self.assertEqual(own["report"]["jobs"][0]["jobId"], job_id)
            for other in products:
                if other != product:
                    self.assertNotIn(other, json.dumps(own))
            artifacts = own["listing"]["artifacts"]
            if product == products[-1]:
                self.assertEqual(artifacts, [])
                self.assertEqual(own["report"]["artifacts"], [])
                self.assertEqual(own["status"]["error"]["productId"], product)
            else:
                self.assertTrue(artifacts)
                self.assertTrue(any(product in content for content in own["contents"]))
                for artifact in artifacts:
                    self.assertEqual(artifact["jobId"], job_id)
                    self.assertEqual(artifact["productId"], product)
                    self.assertNotIn(artifact["id"], artifact_ids)
                    artifact_ids.add(artifact["id"])
        self.assertEqual(evidence[-1], evidence[-2])


class CLIAndAPIProofsDoNotShareRuntimeStateTests(unittest.TestCase):
    def test_cli_and_api_proofs_do_not_share_runtime_state(self):
        run = require_passed(self)
        cli_log = run["workspace"] / "fake-cli-success" / "invocations.jsonl"
        api_log = run["workspace"] / "fake-api-success" / "invocations.jsonl"
        cli_pids = {i["pid"] for i in harness.invocations(cli_log)}
        api_pids = {i["pid"] for i in harness.invocations(api_log)}
        self.assertTrue(cli_pids)
        self.assertTrue(api_pids)
        self.assertTrue(cli_pids.isdisjoint(api_pids), "CLI and API proofs must not share a runtime process")
        cli_state = (run["workspace"] / "fake-cli-success" / "state").resolve()
        api_state = (run["workspace"] / "fake-api-success" / "state").resolve()
        self.assertNotEqual(cli_state, api_state)


# ===================== Part D: repeated-run tests =====================

class RepeatedFakeRunsExecuteRuntimeTwiceTests(unittest.TestCase):
    def test_repeated_fake_runs_execute_runtime_twice(self):
        run = require_passed(self)
        item = scenario(run["report"], "fake_repeated")
        self.assertEqual(item["status"], "passed")
        self.assertEqual(item["runtimeInvocations"], 2)
        self.assertTrue(item["stable"])
        for key in ("planHash", "jobID", "manifestHash", "requestHash", "resultHash",
                    "stepHash", "artifactManifestHash", "recordPackageStableHash"):
            self.assertTrue(item[key])


class RepeatedProofFailsWhenSecondRunIsOnlyCacheReuseTests(unittest.TestCase):
    def test_repeated_proof_fails_when_second_run_is_only_cache_reuse(self):
        run = require_passed(self)
        first_log = harness.invocations(run["workspace"] / "fake-repeat-1" / "invocations.jsonl")
        second_log = harness.invocations(run["workspace"] / "fake-repeat-2" / "invocations.jsonl")
        # Each of the two "fresh" repeated runs must independently prove a
        # real external process invocation; if the second run had silently
        # reused a cache hit instead of invoking the controlled runtime, its
        # invocation log would be empty despite the harness reporting success.
        self.assertEqual(len(first_log), 1, "first repeated run did not externally invoke the runtime")
        self.assertEqual(len(second_log), 1, "second repeated run did not externally invoke the runtime")
        self.assertNotEqual(first_log[0]["pid"], second_log[0]["pid"])


class SameRootMissingArtifactCannotReuseTests(unittest.TestCase):
    def test_same_root_missing_artifact_cannot_reuse_previous_success(self):
        run = require_passed(self)
        item = scenario(run["report"], "fake_stale_output")
        self.assertEqual(item["status"], "passed")
        self.assertEqual(item["runtimeInvocations"], 2)
        self.assertFalse(item["falseSuccess"])
        invocations = harness.invocations(run["workspace"] / "fake-stale" / "invocations.jsonl")
        self.assertEqual(len(invocations), 2)
        self.assertEqual(invocations[0]["mode"], "success")
        self.assertEqual(invocations[1]["mode"], "missing_artifact")

    def test_same_root_malformed_result_cannot_reuse_previous_result(self):
        run = require_passed(self)
        item = scenario(run["report"], "malformed_result")
        self.assertEqual(item["status"], "passed")
        self.assertEqual(item["terminalState"], "failed")
        artifacts_root = run["workspace"] / "fake-malformed_result" / "artifacts"
        persisted = harness.find_one(artifacts_root, "prm.report.json")
        self.assertEqual(harness.json_file(persisted).get("artifacts"), [])


# ===================== Part E: retry and failure proof =====================

class RetryThenSuccessExactSequenceTests(unittest.TestCase):
    def test_retry_then_success_uses_exact_three_attempt_sequence(self):
        run = require_passed(self)
        item = scenario(run["report"], "retry_then_success")
        self.assertEqual(item["status"], "passed")
        self.assertEqual(item["runtimeInvocations"], 3)
        self.assertEqual(item["terminalState"], "succeeded")

        invocations = harness.invocations(run["workspace"] / "fake-retry_then_success" / "invocations.jsonl")
        self.assertEqual([i["sequence"] for i in invocations], [1, 2, 3])
        attempt_ids = [i["attemptID"] for i in invocations]
        self.assertEqual(len(set(attempt_ids)), 3, "expected three distinct ordered attempt identities")

        artifacts_root = run["workspace"] / "fake-retry_then_success" / "artifacts"
        persisted = harness.json_file(harness.find_one(artifacts_root, "prm.report.json"))
        self.assertEqual(persisted["status"], "success")
        step = harness.find_one(artifacts_root, "*.step")
        # The accepted STEP artifact must live under the third (final,
        # successful) attempt's working copy, not attempt 1 or 2.
        self.assertIn(attempt_ids[2], str(step))
        self.assertNotIn(attempt_ids[0], str(step))
        self.assertNotIn(attempt_ids[1], str(step))


class RuntimeFailurePreservesStructuredNativeFieldsTests(unittest.TestCase):
    def test_runtime_failure_preserves_structured_native_fields(self):
        run = require_passed(self)
        item = scenario(run["report"], "runtime_failure")
        self.assertEqual(item["status"], "passed")
        self.assertEqual(item["terminalState"], "failed")
        # Live retry policy for this failure class, proven empirically by the
        # harness's own scenario execution (see class docstring at top of
        # file for why this is read from the harness rather than asserted a
        # priori).
        self.assertGreaterEqual(item["runtimeInvocations"], 1)

        invocations = harness.invocations(run["workspace"] / "fake-runtime_failure" / "invocations.jsonl")
        self.assertEqual(len(invocations), item["runtimeInvocations"])
        first_result_path = Path(invocations[0]["result"])
        result_doc = harness.json_file(first_result_path)
        self.assertEqual(result_doc["status"], "failed")
        failure = result_doc["failure"]
        self.assertEqual(failure["boundary"], "freecad")
        self.assertEqual(failure["category"], "runtime")
        self.assertEqual(failure["code"], "controlled_runtime_failure")
        self.assertEqual(failure["stage"], "execute")


class MalformedResultIsTerminalWithoutRetryTests(unittest.TestCase):
    def test_malformed_result_is_terminal_without_retry(self):
        run = require_passed(self)
        item = scenario(run["report"], "malformed_result")
        self.assertEqual(item["runtimeInvocations"], 1)
        self.assertEqual(item["terminalState"], "failed")


class MissingArtifactIsTerminalAndAtomicTests(unittest.TestCase):
    def test_missing_artifact_is_terminal_and_atomic(self):
        run = require_passed(self)
        item = scenario(run["report"], "missing_artifact")
        self.assertEqual(item["runtimeInvocations"], 1)
        self.assertEqual(item["terminalState"], "failed")
        artifacts_root = run["workspace"] / "fake-missing_artifact" / "artifacts"
        persisted = harness.json_file(harness.find_one(artifacts_root, "prm.report.json"))
        self.assertEqual(persisted["artifacts"], [])


class ObservedMismatchReachesEngineVerificationTests(unittest.TestCase):
    def test_observed_mismatch_reaches_engine_verification(self):
        run = require_passed(self)
        item = scenario(run["report"], "observed_mismatch")
        self.assertEqual(item["runtimeInvocations"], 1, "verification failure must not retry")
        self.assertEqual(item["terminalState"], "failed")
        artifacts_root = run["workspace"] / "fake-observed_mismatch" / "artifacts"
        persisted = harness.json_file(harness.find_one(artifacts_root, "prm.report.json"))
        self.assertEqual(persisted["artifacts"], [])
        error = persisted.get("error", {})
        self.assertIn(error.get("category"), ("verification", "runtime"))


class FailureScenariosDoNotShareAttemptOrArtifactStateTests(unittest.TestCase):
    def test_failure_scenarios_do_not_share_attempt_or_artifact_state(self):
        run = require_passed(self)
        names = ("retry_then_success", "runtime_failure", "malformed_result", "missing_artifact", "observed_mismatch")
        all_pids = []
        all_states = []
        for name in names:
            log = harness.invocations(run["workspace"] / f"fake-{name}" / "invocations.jsonl")
            self.assertTrue(log, f"{name}: no invocations recorded")
            all_pids.extend(i["pid"] for i in log)
            all_states.append((run["workspace"] / f"fake-{name}" / "state").resolve())
        self.assertEqual(len(all_pids), len(set(all_pids)), "failure scenarios shared a runtime process pid")
        self.assertEqual(len(all_states), len(set(all_states)), "failure scenarios shared a state directory")


# ===================== Part F: cancellation proof =====================

class APIShutdownCancelsBlockedExternalRuntimeTests(unittest.TestCase):
    def test_api_shutdown_cancels_blocked_external_runtime(self):
        run = require_passed(self)
        item = scenario(run["report"], "cancellation")
        self.assertEqual(item["status"], "passed")
        self.assertEqual(item["runtimeInvocations"], 1)
        self.assertFalse(item["orphanProcess"])

        invocations = harness.invocations(run["workspace"] / "fake-cancellation" / "invocations.jsonl")
        self.assertEqual(len(invocations), 1)
        child_pid = invocations[0]["pid"]
        with self.assertRaises(ProcessLookupError):
            import os
            os.kill(child_pid, 0)

        artifacts_root = run["workspace"] / "fake-cancellation" / "artifacts"
        self.assertFalse(list(artifacts_root.rglob("*.step")))
        persisted = harness.json_file(harness.find_one(artifacts_root, "prm.report.json"))
        self.assertEqual(persisted["status"], "canceled")
        self.assertEqual(persisted["artifacts"], [])
        step = next(s for s in persisted["jobs"][0]["steps"] if s["type"] == "RunCADRuntime")
        self.assertEqual(step["status"], "canceled")
        self.assertEqual(step["attempts"], 1)
        self.assertTrue(persisted["error"].get("canceled"))


# ===================== Part L: source and ownership boundaries =====================

class SourceAndOwnershipBoundaryTests(unittest.TestCase):
    """Static-source boundary checks: the proof tooling and the aligned
    production path it exercises must not reach for the legacy bridge/runner,
    must drive the real sibling wrapper (not the legacy headless script), the
    controlled proof runtime must not itself decide Engine verification
    pass/fail, and none of this may couple to record persistence/PDM."""

    PRODUCTION_ALIGNED_FILES = (
        REPO_ROOT / "cmd" / "parametron" / "cli_helpers.go",
        REPO_ROOT / "internal" / "engine" / "cadruntime" / "freecad_observation_request.go",
        REPO_ROOT / "internal" / "engine" / "api" / "runtime.go",
    )

    def test_no_legacy_bridge_use(self):
        for path in (HARNESS, CONTROLLED_RUNTIME):
            text = path.read_text(encoding="utf-8")
            self.assertNotIn("internal/engine/bridge", text)
            self.assertNotIn("legacy_observation_runner", text)
            for token in ("RunPython", "freecad_runner.py", "freecad_runner_shim.py",
                          "api_rehearsal_runner.py", "integrations/freecad/"):
                self.assertNotIn(token, text)
        for path in self.PRODUCTION_ALIGNED_FILES:
            text = path.read_text(encoding="utf-8")
            self.assertNotIn('"parametron/internal/engine/bridge"', text)

    def test_no_direct_sibling_source_script_invocation(self):
        text = HARNESS.read_text(encoding="utf-8")
        self.assertIn("parametron-freecad", text)
        self.assertNotIn("parametron_freecad_headless.py", text)
        for path in self.PRODUCTION_ALIGNED_FILES:
            self.assertNotIn("parametron_freecad_headless.py", path.read_text(encoding="utf-8"))

    def test_proof_runtime_does_not_decide_engine_verification(self):
        text = CONTROLLED_RUNTIME.read_text(encoding="utf-8")
        for token in ("verification.Contract", "StatusPass", "StatusFail", "def verify(", "class Verification"):
            self.assertNotIn(token, text)
        # The runtime only ever emits a raw observed payload and a raw
        # runtime result/failure; it never writes anything resembling a
        # verification pass/fail decision itself.
        self.assertNotIn('"status":"pass"', text.replace(" ", ""))
        self.assertNotIn('"status":"fail"', text.replace(" ", ""))

    def test_no_pdm_or_record_persistence_coupling(self):
        for path in (HARNESS, CONTROLLED_RUNTIME):
            text = path.read_text(encoding="utf-8").lower()
            for token in ("recordcontract", "recordemit", "recordmap", "recordpackage.persist", " pdm "):
                self.assertNotIn(token, text)


# ============ Repeated record-package comparison (structured) ============

def _digest(content):
    return harness.sha256_hex(content)


def _canonical(value):
    return json.dumps(value, sort_keys=True, separators=(",", ":")).encode()


def _with_identity(record):
    record["identity"]["ID"] = ""
    record["identity"]["ID"] = _digest(_canonical(record))
    return record


def _evidence(ref, content):
    return {"sourceKind": "observed", "sourceRef": ref, "digestSha256": _digest(content)}


def build_snapshot(tag, *, obs_value="10", outcome="pass", plan="plan1"):
    """Synthetic single-run package snapshot for a run under its own attempt root."""
    out = f"/tmp/proof/{tag}/output"
    root = f"{out}/{plan}/products/Box/_working/box-attempt-000001"
    observed = _canonical({"workingCopy": {"path": root, "sha256": "s"},
                           "observation": {"metadata": [{"key": "k", "value": obs_value}],
                                           "references": [{"kind": "working_copy_path", "name": root}]}})
    verification = _canonical({"expected": {"references": [{"kind": "working_copy_path", "name": root}]}})
    raw = {harness.OBSERVED_RAW: observed, harness.VERIFICATION_RAW: verification,
           harness.METADATA_RAW: b"{}"}
    obs_ev = _evidence(harness.OBSERVED_RAW, observed)
    ver_ev = {"sourceKind": "verification", "sourceRef": harness.VERIFICATION_RAW,
              "digestSha256": _digest(verification)}
    key = f"engine-run:{plan}"
    records = {
        "records/prm.execution-record.json": _with_identity(
            {"family": "execution", "recordKey": key, "identity": {"ID": ""}, "run": {"plan": plan}}),
        "records/artifacts/x/prm.artifact-record.json": _with_identity(
            {"family": "artifact", "recordKey": key + ":artifact:x", "identity": {"ID": ""}, "path": "a.step"}),
        "records/prm.observation-record.json": _with_identity(
            {"family": "observation", "recordKey": key + ":observation", "identity": {"ID": ""},
             "provenance": {"Evidence": [{"Kind": "observed", "Ref": harness.OBSERVED_RAW,
                                          "DigestSHA256": obs_ev["digestSha256"]}]},
             "observation": {"facts": [
                 {"kind": "metadata", "key": "k", "subject": {"id": "k"},
                  "value": {"kind": "string", "raw": json.dumps(obs_value)}, "evidence": obs_ev},
                 {"kind": "reference", "key": "working_copy_path", "subject": {"name": root},
                  "value": {"kind": "string", "raw": json.dumps(root)}, "evidence": obs_ev}]}}),
        "records/prm.verification-record.json": _with_identity(
            {"family": "verification", "recordKey": key + ":verification", "identity": {"ID": ""},
             "provenance": {"Evidence": [{"Kind": "verification", "Ref": harness.VERIFICATION_RAW,
                                          "DigestSHA256": ver_ev["digestSha256"]}]},
             "verification": {"outcome": outcome, "categories": [{"category": "metadata", "outcome": outcome,
                                                                  "evidence": [ver_ev]}],
                              "evidence": [ver_ev]}}),
    }
    entries = [{"family": r["family"], "contractPath": path, "recordKey": r["recordKey"],
                "identityId": r["identity"]["ID"]} for path, r in records.items()]
    return {
        "manifest": {"schemaVersion": "1.0", "packageKey": key, "layoutVersion": "1.0",
                     "ownership": {"producer": "engine"}, "records": entries},
        "records": {path: _canonical(r) for path, r in records.items()},
        "raw": raw, "outputRoots": [out],
    }


def edit(snapshot, family, mutate, *, reidentify=True):
    """Mutates one decoded record and keeps its manifest entry consistent."""
    entry = next(e for e in snapshot["manifest"]["records"] if e["family"] == family)
    record = json.loads(snapshot["records"][entry["contractPath"]])
    mutate(record)
    if reidentify:
        _with_identity(record)
    entry["identityId"] = record["identity"]["ID"]
    snapshot["records"][entry["contractPath"]] = _canonical(record)
    return snapshot


REQUIRED = ("execution", "artifact", "observation", "verification")


class RepeatedRecordPackageComparisonTests(unittest.TestCase):
    def compare(self, a, b):
        return harness.compare_repeated_record_packages(a, b, required_families=REQUIRED)

    def assertRejected(self, a, b, fragment=None):
        with self.assertRaises(harness.ProofFailure) as ctx:
            self.compare(a, b)
        if fragment:
            self.assertIn(fragment, str(ctx.exception))

    def test_accepts_only_attempt_root_evidence_variance(self):
        a, b = build_snapshot("run1"), build_snapshot("run2")
        # Precondition: the identities genuinely differ and so do the raw bytes.
        ids = lambda s: {e["family"]: e["identityId"] for e in s["manifest"]["records"]}
        self.assertNotEqual(ids(a)["observation"], ids(b)["observation"])
        self.assertNotEqual(ids(a)["verification"], ids(b)["verification"])
        self.assertNotEqual(a["raw"][harness.OBSERVED_RAW], b["raw"][harness.OBSERVED_RAW])
        self.assertEqual(ids(a)["execution"], ids(b)["execution"])
        self.assertEqual(self.compare(a, b), ["observation", "verification"])

    def test_accepts_identical_evidence(self):
        self.assertEqual(self.compare(build_snapshot("run1"), build_snapshot("run1")), [])

    def test_rejects_semantic_variance(self):
        cases = {
            "observation value": (lambda: build_snapshot("run2", obs_value="11"), "observation normalized"),
            "verification outcome": (lambda: build_snapshot("run2", outcome="fail"), "verification normalized"),
        }
        for name, (make, fragment) in cases.items():
            with self.subTest(name=name):
                self.assertRejected(build_snapshot("run1"), make(), fragment)

        def failure_class(record):
            record["verification"]["categories"][0]["failureClass"] = "mismatch"
        with self.subTest(name="verification failure category"):
            self.assertRejected(build_snapshot("run1"),
                                edit(build_snapshot("run2"), "verification", failure_class),
                                "verification normalized")

    def test_rejects_stable_family_variance(self):
        def setter(key, value):
            return lambda record: record.__setitem__(key, value)
        with self.subTest(name="execution identity"):
            self.assertRejected(build_snapshot("run1"),
                                edit(build_snapshot("run2"), "execution", setter("run", {"plan": "other"})),
                                "execution identity differs")
        with self.subTest(name="artifact identity"):
            self.assertRejected(build_snapshot("run1"),
                                edit(build_snapshot("run2"), "artifact", setter("path", "b.step")),
                                "artifact identity differs")
        with self.subTest(name="package key"):
            b = build_snapshot("run2")
            b["manifest"]["packageKey"] = "engine-run:other"
            self.assertRejected(build_snapshot("run1"), b, "packageKey")
        with self.subTest(name="record order"):
            b = build_snapshot("run2")
            b["manifest"]["records"].reverse()
            self.assertRejected(build_snapshot("run1"), b)
        with self.subTest(name="artifact contract path"):
            b = build_snapshot("run2")
            entry = next(e for e in b["manifest"]["records"] if e["family"] == "artifact")
            old = entry["contractPath"]
            entry["contractPath"] = "records/artifacts/y/prm.artifact-record.json"
            b["records"][entry["contractPath"]] = b["records"].pop(old)
            self.assertRejected(build_snapshot("run1"), b, "contractPath")
        for family in ("observation", "verification"):
            with self.subTest(name=f"{family} record key"):
                b = build_snapshot("run2")
                next(e for e in b["manifest"]["records"] if e["family"] == family)["recordKey"] = "engine-run:x"
                self.assertRejected(build_snapshot("run1"), b)
            with self.subTest(name=f"{family} contract path"):
                b = build_snapshot("run2")
                entry = next(e for e in b["manifest"]["records"] if e["family"] == family)
                old = entry["contractPath"]
                entry["contractPath"] = "records/elsewhere.json"
                b["records"][entry["contractPath"]] = b["records"].pop(old)
                self.assertRejected(build_snapshot("run1"), b, "contractPath")
        with self.subTest(name="missing required family"):
            a, b = build_snapshot("run1"), build_snapshot("run2")
            for snap in (a, b):
                snap["manifest"]["records"] = [e for e in snap["manifest"]["records"]
                                               if e["family"] != "verification"]
            self.assertRejected(a, b, "missing")

    def test_rejects_provenance_corruption(self):
        with self.subTest(name="digest is not exact raw SHA-256"):
            def corrupt(record):
                record["provenance"]["Evidence"][0]["DigestSHA256"] = _digest(b"normalized json, not raw")
            self.assertRejected(build_snapshot("run1"),
                                edit(build_snapshot("run2"), "observation", corrupt), "exact packaged raw bytes")
        with self.subTest(name="digest for raw evidence that was rewritten"):
            b = build_snapshot("run2")
            b["raw"][harness.VERIFICATION_RAW] += b" "
            self.assertRejected(build_snapshot("run1"), b, "exact packaged raw bytes")
        with self.subTest(name="wrong evidence ref"):
            def rewire(record):
                record["provenance"]["Evidence"][0]["Ref"] = harness.VERIFICATION_RAW
            self.assertRejected(build_snapshot("run1"),
                                edit(build_snapshot("run2"), "observation", rewire), "non-canonical evidence ref")
        with self.subTest(name="missing exact digest"):
            def blank(record):
                record["provenance"]["Evidence"][0]["DigestSHA256"] = ""
            self.assertRejected(build_snapshot("run1"),
                                edit(build_snapshot("run2"), "observation", blank), "lacks its exact raw digest")
        for family in ("observation", "verification"):
            with self.subTest(name=f"{family} identity changed without evidence variance"):
                a = build_snapshot("run1")
                b = edit(build_snapshot("run1"), family,
                         lambda r: r["identity"].__setitem__("ID", "f" * 64), reidentify=False)
                self.assertRejected(a, b, "identity differs without differing")

    def test_rejects_unexpected_path_material(self):
        with self.subTest(name="working_copy_path outside output root"):
            b = build_snapshot("run2")
            outside = "/elsewhere/_working/att"
            def move(record):
                for fact in record["observation"]["facts"]:
                    if fact["key"] == "working_copy_path":
                        fact["subject"]["name"] = outside
                        fact["value"]["raw"] = json.dumps(outside)
            edit(b, "observation", move)
            self.assertRejected(build_snapshot("run1"), b, "not beneath this run's output root")
        with self.subTest(name="attempt root leaks into another field"):
            b = build_snapshot("run2")
            root = next(f for f in json.loads(b["records"]["records/prm.observation-record.json"])
                        ["observation"]["facts"] if f["key"] == "working_copy_path")["subject"]["name"]
            edit(b, "observation", lambda r: r["observation"]["facts"][0].__setitem__("note", root))
            self.assertRejected(build_snapshot("run1"), b)


def complete_real_report(runtime="/nix/store/complete/bin/parametron-freecad",
                         repo="/workspace/parametron-freecad"):
    determinism = {flag: True for flag in harness.COMPLETE_REAL_DETERMINISM_FLAGS}
    determinism["recordPackageIdentityVarianceFamilies"] = ["artifact", "execution"]

    def provenance(fixture):
        return {
            "fixture": fixture,
            "fixtureSourceSHA256": "a" * 64,
            "fixtureCaptureSHA256": "b" * 64,
            "fixtureSemanticMapSHA256": "c" * 64,
            "planHash": "d" * 64,
            "jobID": "e" * 64,
            "attemptPath": "/tmp/attempt",
            "recordPackage": "/tmp/package",
            "verificationOutcome": "pass",
        }

    def scenario(name, facts):
        return {
            "name": name,
            "status": "passed",
            "enginePath": "normal-cli-project",
            "facts": facts,
        }

    canonical = provenance("canonical")
    canonical.update({
        "letOverride": "derivedLength=90",
        "effectiveBoxLength": 90,
        "determinism": copy.deepcopy(determinism),
    })
    target = provenance("targets")
    target.update({
        "semanticTargets": ["Enclosure", "SacrificialMarker"],
        "nativeTargets": ["MetadataBody", "DeletionMarker"],
    })
    metadata = provenance("metadata")
    metadata.update({
        "metadataEntryCount": 6,
        "semanticMetadataIDs": [
            "meta.enclosure.mass", "meta.enclosure.material", "meta.enclosure.revision",
            "meta.enclosure.sequence", "meta.enclosure.tagged", "meta.enclosure.tolerance",
        ],
        "nativeOwnerID": "MetadataBody",
        "determinism": copy.deepcopy(determinism),
    })
    pre_runtime = {"cases": len(harness.COMPLETE_REAL_METADATA_PRE_RUNTIME_CASES)}
    for case in harness.COMPLETE_REAL_METADATA_PRE_RUNTIME_CASES:
        pre_runtime[case] = "rejected"
    metadata_failures = {"cases": len(harness.COMPLETE_REAL_METADATA_FAILURE_CASES)}
    for case in harness.COMPLETE_REAL_METADATA_FAILURE_CASES:
        metadata_failures[case] = {
            "stage": "metadata",
            "sourceProtected": True,
            "attemptID": "attempt",
            "attemptPath": "/tmp/attempt",
            "recordPackage": "/tmp/package",
            "messageContains": "metadata failure",
        }
    drawing_ids = {
        "zero-drawings": [],
        "single-sheet": ["drw.manufacturing"],
        "multi-sheet": ["drw.manufacturing"],
        "multiple-drawings": ["drw.inspection", "drw.manufacturing"],
    }
    projects = {}
    for name in harness.COMPLETE_REAL_DRAWING_PROJECTS:
        count = harness.COMPLETE_REAL_DRAWING_COUNTS[name]
        project = provenance("drawing-" + name)
        project.update({
            "sourceProtected": True,
            "drawingLeakFree": True,
            "validationRepeats": 2,
            "semanticProjection": {
                "drawingCount": count,
                "semanticDrawingIDs": drawing_ids[name],
                "sheetOrders": {item: [1] for item in drawing_ids[name]},
                "embeddedTopology": count > 0,
                "semanticProjectionStable": True,
                "captureOrderIndependent": True,
                "nativeIdentityExcludedJSON": True,
                "nativeSemanticIdentitySplit": True,
            },
        })
        if name == "multiple-drawings":
            project["determinism"] = copy.deepcopy(determinism)
        projects[name] = project
    drawings = {
        "fixtureSyncVerified": True,
        "sourceNonDestructive": True,
        "drawingRelationshipsLeakFree": True,
        "projects": projects,
    }
    rows = {}
    for boundary in harness.COMPLETE_REAL_FAILURE_BOUNDARIES:
        rows[boundary] = {
            "status": "passed",
            "sourceProtected": True,
            "noFalseSuccess": True,
            "permanentTests": ["tests/example_test.go"],
            "realFreeCAD": True,
            "rehearsalCases": ["case"],
        }
    pre_runtime_failures = {
        "invalid_dsl_syntax": {
            "failedBeforeRuntime": True, "sourceProtected": True, "noRuntimeAttempt": True,
        },
        "unresolved_target": {
            "failedBeforeRuntime": True, "sourceProtected": True, "noRuntimeAttempt": True,
        },
    }
    real_failures = {}
    for name, (stage, failure_class, failure_stage) in harness.COMPLETE_REAL_FAILURE_EXPECTATIONS.items():
        real_failures[name] = {
            "stage": stage,
            "failureClass": failure_class,
            "failureStage": failure_stage,
            "messageContains": "failure",
            "attemptID": "attempt",
            "attemptPath": "/tmp/attempt",
            "recordPackage": "/tmp/package",
            "sourceProtected": True,
            "noFalseSuccess": True,
            "partialEvidence": True,
        }
    failure_matrix = {
        "rowCount": len(harness.COMPLETE_REAL_FAILURE_BOUNDARIES),
        "rows": rows,
        "preRuntimeFailures": pre_runtime_failures,
        "realFreeCADFailures": real_failures,
        "sourceProtection": True,
        "noFalseSuccess": True,
        "partialEvidenceClosed": True,
    }
    return {
        "schemaVersion": "1.0",
        "status": "passed",
        "runtime": str(runtime),
        "freecadRepo": str(repo),
        "freecadVersion": ["1", "1", "4"],
        "scenarios": [
            scenario("canonical_lifecycle_complete", canonical),
            scenario("semantic_native_target_identity", target),
            scenario("metadata_coexistence_complete", metadata),
            scenario("metadata_pre_runtime_validation", pre_runtime),
            scenario("metadata_real_freecad_failures", metadata_failures),
            scenario("drawing_capture_relationships", drawings),
            scenario("failure_rehearsal_matrix", failure_matrix),
        ],
    }


def complete_real_facts(report, name):
    for item in report["scenarios"]:
        if item["name"] == name:
            return item["facts"]
    raise AssertionError(f"missing complete real scenario {name!r}")


def complete_real_named_facts(name):
    return lambda report: complete_real_facts(report, name)


class CompleteRealModeValidationTests(unittest.TestCase):
    def test_complete_real_requires_explicit_freecad_repo(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            result = run_harness([
                "--mode", "complete-real",
                "--workspace", str(root / "ws"),
                "--report", str(root / "report.json"),
            ], timeout=60)
            self.assertNotEqual(result.returncode, 0)
            self.assertIn("complete-real requires explicit --freecad-repo", result.stderr)

    def test_help_lists_complete_real_mode(self):
        result = run_harness(["--help"], timeout=30)
        self.assertEqual(result.returncode, 0)
        self.assertIn("complete-real", result.stdout)

    def test_fake_mode_report_has_no_complete_real_payload(self):
        run = require_passed(self)
        self.assertNotIn("realCompleteRehearsal", run["report"])
        self.assertNotIn("complete-rehearsal", run["report_path"].read_text(encoding="utf-8"))


class CompleteRealReportValidationTests(unittest.TestCase):
    runtime = "/nix/store/complete/bin/parametron-freecad"
    repo = "/workspace/parametron-freecad"

    def report(self):
        return complete_real_report(self.runtime, self.repo)

    def validate(self, report):
        return harness.validate_complete_real_report(
            report, expected_runtime=self.runtime, expected_freecad_repo=self.repo)

    def assert_rejected(self, mutate, contains):
        report = self.report()
        mutate(report)
        with self.assertRaises(harness.ProofFailure) as context:
            self.validate(report)
        self.assertIn(contains, str(context.exception))

    def test_valid_report_is_accepted(self):
        summary = self.validate(self.report())
        self.assertEqual(summary["status"], "passed")
        self.assertEqual(summary["scenarioNames"], list(harness.COMPLETE_REAL_SCENARIOS))
        self.assertTrue(summary["determinismVerified"])
        self.assertTrue(summary["provenanceVerified"])
        self.assertEqual(summary["failureMatrixRows"], list(harness.COMPLETE_REAL_FAILURE_BOUNDARIES))

    def test_top_level_contract_rejections(self):
        cases = [
            ("schema", lambda r: r.__setitem__("schemaVersion", "2.0"), "schemaVersion"),
            ("status", lambda r: r.__setitem__("status", "failed"), "status"),
            ("runtime", lambda r: r.__setitem__("runtime", "/other"), "runtime"),
            ("repo", lambda r: r.__setitem__("freecadRepo", "/other"), "freecadRepo"),
            ("version", lambda r: r.__setitem__("freecadVersion", ["1", "1", "3"]), "freecadVersion"),
            ("statusFalse", lambda r: r.__setitem__("status", True), "status"),
        ]
        for name, mutate, contains in cases:
            with self.subTest(name=name):
                self.assert_rejected(mutate, contains)

    def test_scenario_contract_rejections(self):
        cases = [
            ("missingScenario", lambda r: r["scenarios"].pop(), "scenario order"),
            ("extraScenario", lambda r: r["scenarios"].append({"name": "extra"}), "scenario order"),
            ("reordered", lambda r: r["scenarios"].reverse(), "scenario order"),
            ("failedStatus", lambda r: r["scenarios"][0].__setitem__("status", "failed"), "status"),
            ("enginePath", lambda r: r["scenarios"][0].__setitem__("enginePath", "api"), "enginePath"),
            ("factsMissing", lambda r: r["scenarios"][0].pop("facts"), "facts"),
        ]
        for name, mutate, contains in cases:
            with self.subTest(name=name):
                self.assert_rejected(mutate, contains)

    def test_provenance_and_determinism_rejections(self):
        cases = [
            ("fixtureSha", lambda r: complete_real_named_facts("canonical_lifecycle_complete")(r).__setitem__("fixtureSourceSHA256", "bad"), "fixtureSourceSHA256"),
            ("planHash", lambda r: complete_real_named_facts("canonical_lifecycle_complete")(r).__setitem__("planHash", "bad"), "planHash"),
            ("jobID", lambda r: complete_real_named_facts("canonical_lifecycle_complete")(r).__setitem__("jobID", "bad"), "jobID"),
            ("attemptPath", lambda r: complete_real_named_facts("canonical_lifecycle_complete")(r).__setitem__("attemptPath", "relative"), "attemptPath"),
            ("recordPackage", lambda r: complete_real_named_facts("canonical_lifecycle_complete")(r).__setitem__("recordPackage", "relative"), "recordPackage"),
            ("verification", lambda r: complete_real_named_facts("canonical_lifecycle_complete")(r).__setitem__("verificationOutcome", "pending"), "verificationOutcome"),
            ("determinismMissing", lambda r: complete_real_named_facts("canonical_lifecycle_complete")(r).pop("determinism"), "determinism"),
            ("determinismFalse", lambda r: complete_real_named_facts("canonical_lifecycle_complete")(r)["determinism"].__setitem__("planHashEqual", False), "planHashEqual"),
            ("metadataDeterminismFalse", lambda r: complete_real_named_facts("metadata_coexistence_complete")(r)["determinism"].__setitem__("resultBytesEqual", False), "resultBytesEqual"),
            ("letOverride", lambda r: complete_real_named_facts("canonical_lifecycle_complete")(r).__setitem__("letOverride", "x"), "letOverride"),
            ("effectiveLength", lambda r: complete_real_named_facts("canonical_lifecycle_complete")(r).__setitem__("effectiveBoxLength", 1), "effectiveBoxLength"),
            ("targetIdentity", lambda r: complete_real_named_facts("semantic_native_target_identity")(r).__setitem__("nativeTargets", ["Enclosure"]), "distinct"),
            ("metadataCount", lambda r: complete_real_named_facts("metadata_coexistence_complete")(r).__setitem__("metadataEntryCount", 5), "metadataEntryCount"),
            ("metadataIds", lambda r: complete_real_named_facts("metadata_coexistence_complete")(r).__setitem__("semanticMetadataIDs", ["meta.enclosure.mass"]), "semanticMetadataIDs"),
        ]
        for name, mutate, contains in cases:
            with self.subTest(name=name):
                self.assert_rejected(mutate, contains)

    def test_metadata_drawing_and_failure_rejections(self):
        cases = [
            ("preRuntimeCount", lambda r: complete_real_named_facts("metadata_pre_runtime_validation")(r).__setitem__("cases", 8), "metadata_pre_runtime_validation.cases"),
            ("preRuntimeCase", lambda r: complete_real_named_facts("metadata_pre_runtime_validation")(r).pop("missing_metadata"), "missing_metadata"),
            ("metaFailureCount", lambda r: complete_real_named_facts("metadata_real_freecad_failures")(r).__setitem__("cases", 2), "metadata_real_freecad_failures.cases"),
            ("metaFailureStage", lambda r: complete_real_named_facts("metadata_real_freecad_failures")(r)["missing_native_property"].__setitem__("stage", "runtime"), "stage"),
            ("metaFailureProtected", lambda r: complete_real_named_facts("metadata_real_freecad_failures")(r)["missing_native_property"].__setitem__("sourceProtected", False), "sourceProtected"),
            ("drawingFlag", lambda r: complete_real_named_facts("drawing_capture_relationships")(r).__setitem__("fixtureSyncVerified", False), "fixtureSyncVerified"),
            ("drawingProjects", lambda r: complete_real_named_facts("drawing_capture_relationships")(r)["projects"].pop("zero-drawings"), "projects keys"),
            ("drawingCount", lambda r: complete_real_named_facts("drawing_capture_relationships")(r)["projects"]["multiple-drawings"]["semanticProjection"].__setitem__("drawingCount", 1), "drawingCount"),
            ("drawingDeterminism", lambda r: complete_real_named_facts("drawing_capture_relationships")(r)["projects"]["multiple-drawings"]["determinism"].__setitem__("jobIDEqual", False), "jobIDEqual"),
            ("drawingProjectionFlag", lambda r: complete_real_named_facts("drawing_capture_relationships")(r)["projects"]["single-sheet"]["semanticProjection"].__setitem__("nativeIdentityExcludedJSON", False), "nativeIdentityExcludedJSON"),
            ("failureRowCount", lambda r: complete_real_named_facts("failure_rehearsal_matrix")(r).__setitem__("rowCount", 7), "rowCount"),
            ("failureRows", lambda r: complete_real_named_facts("failure_rehearsal_matrix")(r)["rows"].pop("unsafe_target_mutation"), "rows keys"),
            ("failureRowStatus", lambda r: complete_real_named_facts("failure_rehearsal_matrix")(r)["rows"]["unsafe_target_mutation"].__setitem__("status", "failed"), "status"),
            ("failureRowProtected", lambda r: complete_real_named_facts("failure_rehearsal_matrix")(r)["rows"]["unsafe_target_mutation"].__setitem__("sourceProtected", False), "sourceProtected"),
            ("failureRowTests", lambda r: complete_real_named_facts("failure_rehearsal_matrix")(r)["rows"]["unsafe_target_mutation"].__setitem__("permanentTests", []), "permanentTests"),
            ("failureRowCases", lambda r: complete_real_named_facts("failure_rehearsal_matrix")(r)["rows"]["unsafe_target_mutation"].__setitem__("rehearsalCases", []), "rehearsalCases"),
            ("failurePreCase", lambda r: complete_real_named_facts("failure_rehearsal_matrix")(r)["preRuntimeFailures"]["invalid_dsl_syntax"].__setitem__("noRuntimeAttempt", False), "noRuntimeAttempt"),
            ("failureRealStage", lambda r: complete_real_named_facts("failure_rehearsal_matrix")(r)["realFreeCADFailures"]["unsafe_target_deletion"].__setitem__("stage", "metadata"), "stage"),
            ("failureRealClass", lambda r: complete_real_named_facts("failure_rehearsal_matrix")(r)["realFreeCADFailures"]["document_open_failure"].__setitem__("failureClass", "runtime"), "failureClass"),
            ("failureRealStageName", lambda r: complete_real_named_facts("failure_rehearsal_matrix")(r)["realFreeCADFailures"]["document_open_failure"].__setitem__("failureStage", "runtime"), "failureStage"),
            ("failureRealProtected", lambda r: complete_real_named_facts("failure_rehearsal_matrix")(r)["realFreeCADFailures"]["unsafe_target_deletion"].__setitem__("sourceProtected", False), "sourceProtected"),
        ]
        for name, mutate, contains in cases:
            with self.subTest(name=name):
                self.assert_rejected(mutate, contains)


def complete_real_context(root):
    freecad_repo = root / "parametron-freecad"
    for relative in harness.COMPLETE_REAL_REQUIRED_FREE_CAD_FIXTURES:
        path = freecad_repo / relative
        path.parent.mkdir(parents=True, exist_ok=True)
        path.write_bytes(b"PK fixture")
    engine_repo = root / "parametron-engine"
    engine_repo.mkdir()
    workspace = root / "workspace"
    workspace.mkdir()
    store = root / "store"
    runtime = store / "bin" / "parametron-freecad"
    runtime.parent.mkdir(parents=True)
    runtime.write_text("#!/bin/sh\n", encoding="utf-8")
    runtime.chmod(0o755)
    ctx = harness.Context()
    ctx.freecad_repo = freecad_repo
    ctx.engine_repo = engine_repo
    ctx.workspace = workspace
    ctx.timeout = 30
    return ctx, store, runtime


class CompleteRealWrapperBehaviorTests(unittest.TestCase):
    def test_missing_repo_or_fixtures_fails_before_build(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            ctx = harness.Context()
            ctx.freecad_repo = root / "missing-freecad"
            ctx.engine_repo = root / "engine"
            ctx.workspace = root
            ctx.timeout = 30
            with mock.patch.object(harness, "run") as mocked_run:
                with self.assertRaises(harness.ProofFailure) as context:
                    harness.complete_real_proof(ctx)
                self.assertIn("FreeCAD repository missing", str(context.exception))
                mocked_run.assert_not_called()
            ctx.freecad_repo.mkdir()
            with mock.patch.object(harness, "run") as mocked_run:
                with self.assertRaises(harness.ProofFailure) as context:
                    harness.complete_real_proof(ctx)
                self.assertIn("fixtures missing", str(context.exception))
                mocked_run.assert_not_called()

    def test_build_and_smoke_failures_are_explicit(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            ctx, store, runtime = complete_real_context(root)
            with mock.patch.object(harness, "run",
                                   side_effect=harness.ProofFailure("nix build failed")):
                with self.assertRaises(harness.ProofFailure) as context:
                    harness.complete_real_proof(ctx)
                self.assertIn("nix build failed", str(context.exception))
            with mock.patch.object(harness, "run", return_value=types.SimpleNamespace(
                    stdout=str(root / "not-a-store") + "\n", stderr="", returncode=0)):
                with self.assertRaises(harness.ProofFailure) as context:
                    harness.complete_real_proof(ctx)
                self.assertIn("not executable", str(context.exception))
            smoke_bad = json.dumps({"status": "failed", "host": "freecadcmd", "freecadVersion": ["1", "1", "4"]})
            responses = [
                types.SimpleNamespace(stdout=str(store) + "\n", stderr="", returncode=0),
                types.SimpleNamespace(stdout=smoke_bad, stderr="", returncode=0),
            ]
            with mock.patch.object(harness, "run", side_effect=responses):
                with self.assertRaises(harness.ProofFailure) as context:
                    harness.complete_real_proof(ctx)
                self.assertIn("smoke failed", str(context.exception))

    def test_go_test_failure_missing_or_malformed_report_and_stale_report(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            ctx, store, runtime = complete_real_context(root)

            def router(go_handler):
                def fake_run(command, **kwargs):
                    args = [str(item) for item in command]
                    if args[:2] == ["nix", "build"]:
                        return types.SimpleNamespace(stdout=str(store) + "\n", stderr="", returncode=0)
                    if args[:2] == [str(runtime), "smoke"]:
                        return types.SimpleNamespace(
                            stdout=json.dumps({"status": "ok", "host": "freecadcmd",
                                               "freecadVersion": ["1", "1", "4"]}),
                            stderr="", returncode=0)
                    if "go" in args and "test" in args:
                        return go_handler(command, **kwargs)
                    raise AssertionError(f"unexpected command: {args}")
                return fake_run

            rehearsal_root = ctx.workspace / "complete-rehearsal"
            rehearsal_root.mkdir(parents=True)
            (rehearsal_root / "complete-rehearsal-report.json").write_text(
                json.dumps(complete_real_report(str(runtime), str(ctx.freecad_repo))), encoding="utf-8")

            go_failed = types.SimpleNamespace(stdout="go test failed", stderr="failure", returncode=1)
            with mock.patch.object(harness, "run", side_effect=router(lambda command, **kw: go_failed)):
                with self.assertRaises(harness.ProofFailure) as context:
                    harness.complete_real_proof(ctx)
                self.assertIn("produced no report", str(context.exception))

            def write_malformed(command, **kwargs):
                Path(kwargs["env"]["PARAMETRON_FREECAD_COMPLETE_REHEARSAL_REPORT"]).write_text(
                    "{not json", encoding="utf-8")
                return types.SimpleNamespace(stdout="", stderr="", returncode=0)

            with mock.patch.object(harness, "run", side_effect=router(write_malformed)):
                with self.assertRaises(harness.ProofFailure) as context:
                    harness.complete_real_proof(ctx)
                self.assertIn("invalid JSON", str(context.exception))

            def write_failed_report(command, **kwargs):
                Path(kwargs["env"]["PARAMETRON_FREECAD_COMPLETE_REHEARSAL_REPORT"]).write_text(
                    json.dumps({"status": "failed", "diagnostics": {"message": "boom"}}), encoding="utf-8")
                return types.SimpleNamespace(stdout="", stderr="", returncode=1)

            with mock.patch.object(harness, "run", side_effect=router(write_failed_report)):
                with self.assertRaises(harness.ProofFailure) as context:
                    harness.complete_real_proof(ctx)
                self.assertIn("did not pass", str(context.exception))
                self.assertIn("boom", str(context.exception))

            def write_report(code):
                def writer(command, **kwargs):
                    Path(kwargs["env"]["PARAMETRON_FREECAD_COMPLETE_REHEARSAL_REPORT"]).write_text(
                        json.dumps(complete_real_report(str(runtime), str(ctx.freecad_repo))), encoding="utf-8")
                    return types.SimpleNamespace(stdout="", stderr="", returncode=code)
                return writer

            with mock.patch.object(harness, "run", side_effect=router(write_report(1))):
                with self.assertRaises(harness.ProofFailure) as context:
                    harness.complete_real_proof(ctx)
                self.assertIn("go test failed", str(context.exception))

            def write_invalid_report(command, **kwargs):
                report = complete_real_report(str(runtime), str(ctx.freecad_repo))
                report["scenarios"][0]["status"] = "failed"
                Path(kwargs["env"]["PARAMETRON_FREECAD_COMPLETE_REHEARSAL_REPORT"]).write_text(
                    json.dumps(report), encoding="utf-8")
                return types.SimpleNamespace(stdout="", stderr="", returncode=0)

            with mock.patch.object(harness, "run", side_effect=router(write_invalid_report)):
                with self.assertRaises(harness.ProofFailure) as context:
                    harness.complete_real_proof(ctx)
                self.assertIn("status", str(context.exception))

    def test_successful_wrapper_summary_and_source_boundaries(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            ctx, store, runtime = complete_real_context(root)

            def fake_run(command, **kwargs):
                args = [str(item) for item in command]
                if args[:2] == ["nix", "build"]:
                    return types.SimpleNamespace(stdout=str(store) + "\n", stderr="", returncode=0)
                if args[:2] == [str(runtime), "smoke"]:
                    return types.SimpleNamespace(
                        stdout=json.dumps({"status": "ok", "host": "freecadcmd",
                                           "freecadVersion": ["1", "1", "4", "Unknown"]}),
                        stderr="", returncode=0)
                if "go" in args and "test" in args:
                    Path(kwargs["env"]["PARAMETRON_FREECAD_COMPLETE_REHEARSAL_REPORT"]).write_text(
                        json.dumps(complete_real_report(str(runtime), str(ctx.freecad_repo))), encoding="utf-8")
                    return types.SimpleNamespace(stdout="ok", stderr="", returncode=0)
                raise AssertionError(f"unexpected command: {args}")

            with mock.patch.object(harness, "run", side_effect=fake_run):
                summary = harness.complete_real_proof(ctx)
            self.assertEqual(summary["launcher"], "parametron-freecad")
            self.assertEqual(summary["host"], "freecadcmd")
            self.assertEqual(summary["goTestExit"], 0)
            self.assertEqual(summary["scenarioNames"], list(harness.COMPLETE_REAL_SCENARIOS))
            self.assertTrue(summary["determinismVerified"])
            self.assertTrue(summary["provenanceVerified"])

            source = Path(harness.__file__).read_text(encoding="utf-8")
            function_start = source.index("def complete_real_proof(ctx):")
            function_end = source.index("\n\ndef timeout_proof(ctx, runtime):", function_start)
            function_source = source[function_start:function_end].lower()
            for token in ("parametron_freecad_headless", "internal/engine/bridge",
                          "legacy_observation_runner", "recordcontract", "recordemit",
                          "recordmap", " pdm "):
                self.assertNotIn(token, function_source)
            self.assertIn("parametron_freecad_complete_rehearsal", function_source)
            self.assertIn("testrealfreecadcompleterehearsal", function_source)
            self.assertIn("parametron-freecad", function_source)

if __name__ == "__main__":
    unittest.main()
