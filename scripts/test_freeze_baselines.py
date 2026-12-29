import json
from pathlib import Path
import tempfile
import unittest
from unittest.mock import patch

import freeze_baselines as freeze


class FreezeTests(unittest.TestCase):
    def test_workspace_is_disabled(self):
        with patch.dict("os.environ", {"GOWORK": "candidate.work", "GOFLAGS": "-mod=mod"}):
            env = freeze.isolated_environment()
        self.assertEqual(env["GOWORK"], "off")
        self.assertEqual(env["GOFLAGS"], "")

    def test_source_guards(self):
        scenarios = [
            ("revision", ["wrong"], "revision mismatch"),
            ("dirty", ["expected", " M go.mod"], "not clean"),
            ("replacement", ["expected", "", '{"Path":"dependency","Replace":{"Dir":"candidate"}}'], "replacement"),
        ]
        with tempfile.TemporaryDirectory() as root:
            for name, replies, message in scenarios:
                with self.subTest(name=name), patch.object(freeze, "run", side_effect=replies):
                    with self.assertRaisesRegex(ValueError, message):
                        freeze.inspect_source(root, "expected", {})

    def test_clean_source_with_multiple_modules(self):
        modules = '{"Path":"root","Main":true}\n{"Path":"dependency","Version":"v1.0.0"}'
        with tempfile.TemporaryDirectory() as root:
            with patch.object(freeze, "run", side_effect=["expected", "", modules]):
                self.assertEqual(freeze.inspect_source(root, "expected", {}), Path(root).resolve())

    def test_existing_bundle_is_never_overwritten(self):
        with tempfile.TemporaryDirectory() as root:
            marker = Path(root) / "marker"
            marker.write_text("original", encoding="utf-8")
            with self.assertRaisesRegex(ValueError, "already exists"):
                freeze.freeze({}, root)
            self.assertEqual(marker.read_text(encoding="utf-8"), "original")

    def test_bundle_is_published_only_after_success(self):
        for fail in [False, True]:
            with self.subTest(fail=fail), tempfile.TemporaryDirectory() as temporary:
                root = Path(temporary)
                (root / "go.mod").write_text("module fixture\n", encoding="utf-8")
                (root / "go.sum").write_text("fixture\n", encoding="utf-8")
                output = root / "bundle"

                def fake_run(command, source, env):
                    if command[1] == "env":
                        return '{"GOOS":"windows","GOARCH":"amd64","GOVERSION":"go-fixture"}'
                    if fail:
                        raise OSError("build failed")
                    Path(command[5]).write_bytes(b"baseline-binary")
                    return ""

                with patch.object(freeze, "inspect_source", return_value=root), patch.object(freeze, "run", side_effect=fake_run):
                    if fail:
                        with self.assertRaises(OSError):
                            freeze.freeze(dict.fromkeys(freeze.BASELINES, root), output)
                        self.assertFalse(output.exists())
                    else:
                        freeze.freeze(dict.fromkeys(freeze.BASELINES, root), output)
                        manifest = json.loads((output / "manifest.json").read_text(encoding="utf-8"))
                        self.assertEqual(manifest["schema_version"], 1)
                        self.assertEqual([x["name"] for x in manifest["baselines"]], list(freeze.BASELINES))
                        for record in manifest["baselines"]:
                            self.assertEqual(record["sha256"], freeze.digest(output / record["binary"]))
                    self.assertFalse(list(root.glob(".baseline-*")))


if __name__ == "__main__":
    unittest.main()
