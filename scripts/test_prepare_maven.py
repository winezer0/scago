import hashlib
import io
import os
from pathlib import Path
import stat
import tempfile
import unittest
from unittest.mock import patch
import zipfile

import prepare_maven as prepare


class MavenPreparationTests(unittest.TestCase):
    def test_download_stream_bound_and_existing_file(self):
        for payload, limit, accepted in [(b"abc", 3, True), (b"abcd", 3, False)]:
            with self.subTest(payload=payload), tempfile.TemporaryDirectory() as temporary:
                output = Path(temporary) / "archive.zip"
                with patch.object(prepare, "MAX_ARCHIVE_BYTES", limit):
                    with patch.object(prepare, "urlopen", return_value=io.BytesIO(payload)) as request:
                        if accepted:
                            prepare.download_archive(output)
                            self.assertEqual(output.read_bytes(), payload)
                        else:
                            with self.assertRaisesRegex(ValueError, prepare.DOWNLOAD_FAILED):
                                prepare.download_archive(output)
                        request.assert_called_once_with(prepare.ARCHIVE_URL, timeout=prepare.DOWNLOAD_TIMEOUT)
                output.write_bytes(b"owned")
                with patch.object(prepare, "urlopen", return_value=io.BytesIO(b"new")):
                    with self.assertRaises(FileExistsError):
                        prepare.download_archive(output)
                self.assertEqual(output.read_bytes(), b"owned")

    def archive(self, directory, extras=()):
        path = Path(directory) / "maven.zip"
        with zipfile.ZipFile(path, "w") as archive:
            archive.writestr(prepare.DISTRIBUTION + "/bin/mvn", "#!/bin/sh\n")
            archive.writestr(prepare.DISTRIBUTION + "/bin/mvn.cmd", "@echo off\r\n")
            for name, content in extras:
                if isinstance(name, str):
                    entry = zipfile.ZipInfo()
                    entry.filename = name
                    name = entry
                archive.writestr(name, content)
        return path, hashlib.sha512(path.read_bytes()).hexdigest()

    def test_install_and_existing_output_is_not_overwritten(self):
        with tempfile.TemporaryDirectory() as temporary:
            archive, digest = self.archive(temporary)
            output = Path(temporary) / "tools"
            installed = prepare.install_archive(archive, output, digest)
            self.assertEqual(installed, output / prepare.DISTRIBUTION)
            self.assertEqual((installed / "bin/mvn").read_text(), "#!/bin/sh\n")
            if os.name != "nt":
                self.assertTrue((installed / "bin/mvn").stat().st_mode & stat.S_IXUSR)
            with self.assertRaisesRegex(ValueError, prepare.INVALID_DESTINATION):
                prepare.install_archive(archive, output, digest)
            self.assertEqual((installed / "bin/mvn").read_text(), "#!/bin/sh\n")
            self.assertEqual(hashlib.sha512(archive.read_bytes()).hexdigest(), digest)

    def test_checksum_failure_does_not_publish_output(self):
        with tempfile.TemporaryDirectory() as temporary:
            archive, _ = self.archive(temporary)
            output = Path(temporary) / "tools"
            with self.assertRaisesRegex(ValueError, prepare.INVALID_ARCHIVE):
                prepare.install_archive(archive, output, "wrong-digest")
            self.assertFalse(output.exists())

    def test_rejects_paths_and_links_before_extracting(self):
        names = ["../escape", "/escape", prepare.DISTRIBUTION + "/../escape",
                 prepare.DISTRIBUTION + "/bin\\escape", prepare.DISTRIBUTION + "/C:escape"]
        link = zipfile.ZipInfo(prepare.DISTRIBUTION + "/link")
        link.create_system = 3
        link.external_attr = (stat.S_IFLNK | 0o777) << 16
        names.append(link)
        for name in names:
            with self.subTest(name=str(name)), tempfile.TemporaryDirectory() as temporary:
                archive, digest = self.archive(temporary, [(name, "target")])
                output = Path(temporary) / "tools"
                with self.assertRaisesRegex(ValueError, prepare.INVALID_ARCHIVE):
                    prepare.install_archive(archive, output, digest)
                self.assertFalse(output.exists())
                self.assertFalse((Path(temporary) / "escape").exists())

    def test_expansion_bound_and_missing_launcher(self):
        with tempfile.TemporaryDirectory() as temporary:
            archive, digest = self.archive(temporary)
            output = Path(temporary) / "tools"
            with patch.object(prepare, "MAX_EXPANDED_BYTES", 1):
                with self.assertRaisesRegex(ValueError, prepare.INVALID_ARCHIVE):
                    prepare.install_archive(archive, output, digest)
            self.assertFalse(output.exists())
            with zipfile.ZipFile(archive, "w") as fixture:
                fixture.writestr(prepare.DISTRIBUTION + "/README", "fixture")
            digest = hashlib.sha512(archive.read_bytes()).hexdigest()
            with self.assertRaisesRegex(ValueError, prepare.INVALID_ARCHIVE):
                prepare.install_archive(archive, output, digest)
            self.assertFalse(output.exists())


if __name__ == "__main__":
    unittest.main()
