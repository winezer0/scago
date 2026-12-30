"""Keep current-engine captures separate from immutable historical baselines."""

import json
from pathlib import Path
import tempfile
from types import SimpleNamespace
import unittest
from unittest.mock import patch

import capture_current_engines as current
import run_scans as replay
from maven_capture import ReplayOptions


class CurrentEngineCaptureTests(unittest.TestCase):
    def test_manifest_fixture_and_unknown_project(self):
        source, initial, provenance = current.checked_fixture("junit4")
        self.assertTrue((source / "pom.xml").is_file())
        self.assertEqual(len(provenance["commit"]), 40)
        self.assertGreater(len(initial["files"]), 1)
        with self.assertRaises(ValueError):
            current.checked_fixture("../outside")

    def test_current_schema_is_explicit_and_does_not_change_frozen_contract(self):
        self.assertEqual(replay.INVENTORY_SCHEMAS["opensca"], "1.0")
        for schema in ("1.0", "1.6"):
            with self.subTest(schema=schema), tempfile.TemporaryDirectory() as temporary:
                root = Path(temporary)
                source = root / "source"
                source.mkdir()
                (source / "pom.xml").write_text("<project/>")
                binary = root / "reviewed.exe"
                binary.write_bytes(b"reviewed")
                output = root / "output"
                output.mkdir()
                request = replay.CaptureInput(source, output, replay.snapshot(source), ReplayOptions(), {"opensca": "1.6"})

                def execute(command, workspace, env, timeout):
                    self.assertNotIn("-format", command)
                    self.assertTrue(command[command.index("-out") + 1].endswith(".inventory.json"))
                    replay.write_json(workspace / replay.INVENTORY_NAME,
                                      {"format": "scago-inventory-json", "schema_version": schema,
                                       "components": [{"name": "known", "version": "1"}]})
                    return {"exit_code": 0, "failure_reason": "", "elapsed_seconds": 0}

                with patch.object(replay, "run_process", side_effect=execute):
                    result = replay.run_target("opensca", binary, request)
                self.assertEqual(result["status"], replay.STATUS_COMPLETE if schema == "1.6" else replay.STATUS_INVALID)

    def test_live_capture_does_not_create_response_freeze(self):
        with tempfile.TemporaryDirectory() as temporary:
            root = Path(temporary)
            args = SimpleNamespace(output=root / "new", repository="https://public.example/repo",
                                   environment=root / "environment.json", project=["junit4"], timeout=60)
            args.environment.write_text('{"jdk":"17","os":{"name":"Linux","arch":"amd64"}}')
            expected = {"status": "partial", "components": 1}
            with patch.object(current, "checked_engines", return_value=({"opensca": {}}, {"opensca": root / "cli"})), \
                    patch.object(current, "run_target", return_value=expected):
                report = current.capture(args)
            self.assertEqual(report["status"], "captured")
            self.assertEqual(report["projects"][0]["executions"][0]["status"], "partial")
            self.assertEqual(report["network_policy"], "live_public_repository")
            self.assertFalse((args.output / "metadata").exists())
            self.assertNotIn("equivalent", json.dumps(report))

    def test_existing_output_is_preserved(self):
        with tempfile.TemporaryDirectory() as temporary:
            with self.assertRaises(FileExistsError):
                current.capture(SimpleNamespace(output=Path(temporary)))


if __name__ == "__main__":
    unittest.main()
