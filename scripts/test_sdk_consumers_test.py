import json
from pathlib import Path
import tempfile
import unittest

import test_sdk_consumers as sdk


class SDKWorkspaceTests(unittest.TestCase):
    def test_module_identity_and_go_directive(self):
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            for body, valid in (("module example.org/sdk\n\ngo 1.25.5\n", True),
                                ("module example.org/other\n\ngo 1.25.5\n", False),
                                ("module example.org/sdk\n", False)):
                with self.subTest(body=body):
                    (root / "go.mod").write_text(body, encoding="utf-8")
                    if valid:
                        self.assertEqual(sdk.module_info(root, "example.org/sdk"), "1.25.5")
                    else:
                        with self.assertRaises(ValueError):
                            sdk.module_info(root, "example.org/sdk")

    def test_workspace_quotes_paths_and_selects_highest_go_version(self):
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            text = sdk.workspace_text(root / "workspace", [root / "with spaces", root / "library"], ["1.9", "1.25.5"])
            self.assertEqual(text.splitlines()[0], "go 1.25.5")
            self.assertEqual([json.loads(line.strip()) for line in text.splitlines()[3:-1]], ["../with spaces", "../library"])


if __name__ == "__main__":
    unittest.main()
