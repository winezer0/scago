import json
import io
from contextlib import redirect_stdout, redirect_stderr
import os
from pathlib import Path
import sys
import tempfile
import unittest
from unittest.mock import patch

import run_scans as replay


def bundle(root):
    records = []
    for name, revision in replay.BASELINES.items():
        binary = root / (name + ".exe")
        binary.write_bytes(name.encode())
        records.append({"name": name, "revision": revision, "binary": binary.name,
                        "sha256": replay.digest(binary)})
    replay.write_json(root / "manifest.json", {"schema_version": 1, "baselines": records})


class ReplayTests(unittest.TestCase):
    def test_bundle_integrity_and_names(self):
        with tempfile.TemporaryDirectory() as temporary:
            root = Path(temporary)
            bundle(root)
            self.assertEqual(set(replay.baseline_binaries(root)), set(replay.BASELINES))
            (root / "opensca.exe").write_bytes(b"changed")
            with self.assertRaisesRegex(ValueError, "checksum"):
                replay.baseline_binaries(root)
            with self.assertRaisesRegex(ValueError, "filename"):
                replay.checked_binary(root, {"binary": "../outside"})

    def test_snapshot_is_stable_and_detects_content_changes(self):
        with tempfile.TemporaryDirectory() as temporary:
            root = Path(temporary)
            (root / "pom.xml").write_text("<project/>", encoding="utf-8")
            (root / ".git").mkdir()
            (root / ".git" / "ignored").write_text("state", encoding="utf-8")
            first = replay.snapshot(root)
            self.assertEqual(first, replay.snapshot(root))
            self.assertEqual([r[0] for r in first["files"]], ["pom.xml"])
            (root / "pom.xml").write_text("<project />", encoding="utf-8")
            self.assertNotEqual(first["sha256"], replay.snapshot(root)["sha256"])
            with patch.object(replay, "MAX_FILE_BYTES", 1):
                with self.assertRaisesRegex(ValueError, "budget"):
                    replay.snapshot(root)

    def test_process_timeout_and_log_budget_are_not_empty_success(self):
        cases = [
            ("success", "print('finished')", 10, ""),
            ("timeout", "import time; time.sleep(30)", 0.2, "timeout"),
            ("logs", "print('x'*4096, flush=True)", 10, "log_budget"),
        ]
        for name, code, timeout, reason in cases:
            with self.subTest(name=name), tempfile.TemporaryDirectory() as temporary:
                with patch.object(replay, "MAX_LOG_BYTES", 1024):
                    result = replay.run_process([sys.executable, "-B", "-c", code], Path(temporary), os.environ.copy(), timeout)
                self.assertEqual(result["failure_reason"], reason)
                self.assertLessEqual((Path(temporary) / "process.log").stat().st_size, 1024)
                if reason:
                    self.assertEqual(replay.outcome(result["exit_code"], 0, reason), replay.STATUS_INVALID)

    def test_outcomes_preserve_usable_partial_and_reject_failed_artifacts(self):
        cases = [(0, 1, "complete"), (1, 1, "partial"), (3, 0, "empty"),
                 (2, 1, "invalid"), (1, 0, "invalid"), (0, 0, "invalid"), (3, 1, "invalid")]
        for code, count, expected in cases:
            with self.subTest(code=code, count=count):
                self.assertEqual(replay.outcome(code, count, ""), expected)

    def test_missing_artifact_and_source_modification_invalidate_execution(self):
        for modify in [False, True]:
            with self.subTest(modify=modify), tempfile.TemporaryDirectory() as temporary:
                root = Path(temporary)
                source = root / "original"
                source.mkdir()
                (source / "pom.xml").write_text("<project/>", encoding="utf-8")
                binary = root / "candidate"
                binary.write_bytes(b"binary")

                def fake_run(command, workspace, env, timeout):
                    self.assertEqual(env["USERPROFILE"], str(workspace / "home"))
                    if modify:
                        (workspace / "source" / "pom.xml").write_text("modified", encoding="utf-8")
                        replay.write_json(workspace / replay.INVENTORY_NAME, {"format": "scago-inventory-json", "schema_version": "1.0", "components": [{}]})
                    return {"exit_code": 0, "failure_reason": ""}

                with patch.object(replay, "run_process", side_effect=fake_run):
                    result = replay.run_target("scago", binary, replay.CaptureInput(source, root, replay.snapshot(source), replay.ReplayOptions(timeout=1)))
                self.assertEqual(result["status"], replay.STATUS_INVALID)
                self.assertEqual(result["failure_reason"], "source_modified" if modify else "missing_or_invalid_inventory")
                self.assertEqual((source / "pom.xml").read_text(encoding="utf-8"), "<project/>")

    def test_capture_preserves_raw_artifacts_and_independent_statuses(self):
        with tempfile.TemporaryDirectory() as temporary:
            root = Path(temporary)
            frozen = root / "frozen"
            frozen.mkdir()
            bundle(frozen)
            source = root / "source"
            source.mkdir()
            (source / "pom.xml").write_text("<project/>", encoding="utf-8")
            candidate = root / "candidate.exe"
            candidate.write_bytes(b"candidate")

            def fake_scan(command, workspace, env, timeout):
                count, code = (0, 3) if workspace.name == "murphysec" else (1, 1)
                (workspace / "process.log").write_text("native log", encoding="utf-8")
                replay.write_json(workspace / replay.INVENTORY_NAME,
                                  {"format": "scago-inventory-json", "schema_version": replay.INVENTORY_SCHEMAS[workspace.name],
                                   "components": [{}] * count})
                return {"exit_code": code, "failure_reason": ""}

            for binary, mode in [(None, replay.MODE_BASELINE), (candidate, replay.MODE_CANDIDATE)]:
                with self.subTest(mode=mode):
                    output = root / mode
                    with patch.object(replay, "run_process", side_effect=fake_scan) as process:
                        report = replay.replay(frozen, source, output, binary)
                    self.assertEqual(report["schema_version"], 2)
                    self.assertEqual(report["mode"], mode)
                    self.assertTrue(report["original_source_unchanged"])
                    names = ["opensca", "murphysec"] + (["scago"] if binary else [])
                    self.assertEqual(process.call_count, len(names))
                    self.assertEqual([x["name"] for x in report["executions"]], names)
                    self.assertEqual([x["status"] for x in report["executions"]],
                                     ["partial", "empty"] + (["partial"] if binary else []))
                    self.assertEqual(json.loads((output / "report.json").read_text(encoding="utf-8")), report)
                    self.assertEqual(sorted(p.name for p in output.iterdir()), sorted(names + ["input.json", "report.json"]))
                    for name in names:
                        saved = json.loads((output / name / "execution.json").read_text(encoding="utf-8"))
                        self.assertTrue(saved["source_unchanged"])
                        self.assertEqual(saved["inventory_sha256"], replay.digest(output / name / replay.INVENTORY_NAME))
                        self.assertEqual(saved["inventory_schema_version"], replay.INVENTORY_SCHEMAS[name])
                        self.assertEqual((output / name / "process.log").read_text(encoding="utf-8"), "native log")
                    with self.assertRaisesRegex(ValueError, "new output"):
                        replay.replay(frozen, source, output, binary)

    def test_wire_schema_is_bound_to_each_engine(self):
        self.assertEqual(replay.INVENTORY_SCHEMAS, {"opensca": "1.0", "murphysec": "1.0", "scago": "1.6"})
        for name, expected in replay.INVENTORY_SCHEMAS.items():
            for schema in ["1.0", "1.1", "1.2", "1.3", "1.4", "1.5", "1.6", "99"]:
                with self.subTest(name=name, schema=schema), tempfile.TemporaryDirectory() as temporary:
                    root = Path(temporary)
                    source = root / "original"
                    source.mkdir()
                    (source / "pom.xml").write_text("<project/>", encoding="utf-8")
                    binary = root / "binary"
                    binary.write_bytes(b"binary")
                    raw = {"format": "scago-inventory-json", "schema_version": schema, "components": [{}]}

                    def fake_scan(command, workspace, env, timeout):
                        replay.write_json(workspace / replay.INVENTORY_NAME, raw)
                        return {"exit_code": 0, "failure_reason": ""}

                    with patch.object(replay, "run_process", side_effect=fake_scan):
                        result = replay.run_target(name, binary, replay.CaptureInput(source, root, replay.snapshot(source), replay.ReplayOptions()))
                    self.assertEqual(result["status"], replay.STATUS_COMPLETE if schema == expected else replay.STATUS_INVALID)
                    self.assertEqual(json.loads((root / name / replay.INVENTORY_NAME).read_text(encoding="utf-8")), raw)

    def test_cli_exit_only_reports_capture_validity(self):
        for status, unchanged, expected in [("complete", True, 0), ("partial", True, 0),
                                            ("empty", True, 0), ("invalid", True, 2),
                                            ("partial", False, 2)]:
            with self.subTest(status=status, unchanged=unchanged):
                report = {"mode": replay.MODE_CANDIDATE, "executions": [{"status": status}],
                          "original_source_unchanged": unchanged}
                stdout = io.StringIO()
                with patch.object(replay, "replay", return_value=report), redirect_stdout(stdout):
                    code = replay.main(["--baseline-bundle", "bundle", "--source", "source", "--output", "out"])
                self.assertEqual(code, expected)
                self.assertEqual(json.loads(stdout.getvalue())["executions"], report["executions"])
        with patch.object(replay, "replay", side_effect=OSError("launch")), redirect_stderr(io.StringIO()):
            self.assertEqual(replay.main(["--baseline-bundle", "bundle", "--source", "source", "--output", "out"]), 2)


if __name__ == "__main__":
    unittest.main()
