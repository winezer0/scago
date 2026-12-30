"""Prepare a pinned, verified Maven distribution in a new task-owned directory."""

import argparse
import hashlib
from pathlib import Path, PurePosixPath
import stat
import tempfile
from urllib.request import urlopen
import zipfile


MAVEN_VERSION = "3.9.9"
DISTRIBUTION = "apache-maven-" + MAVEN_VERSION
ARCHIVE_URL = ("https://repo.maven.apache.org/maven2/org/apache/maven/apache-maven/"
               + MAVEN_VERSION + "/" + DISTRIBUTION + "-bin.zip")
ARCHIVE_SHA512 = ("8beac8d11ef208f1e2a8df0682b9448a9a363d2ad13ca74af43705549e72e74c9"
                  "378823bf689287801cbbfc2f6ea9596201d19ccacfdfb682ee8a2ff4c4418ba")
MAX_ARCHIVE_BYTES = 64 << 20
MAX_EXPANDED_BYTES = 256 << 20
DOWNLOAD_TIMEOUT = 30
INVALID_DESTINATION = "Maven output must be a new task-owned directory"
INVALID_ARCHIVE = "Maven distribution checksum or archive contents are invalid"
DOWNLOAD_FAILED = "Maven distribution download failed"


def download_archive(destination):
    """Read only the pinned anonymous distribution, with bounded streamed I/O."""
    with urlopen(ARCHIVE_URL, timeout=DOWNLOAD_TIMEOUT) as response:
        with Path(destination).open("xb") as output:
            remaining = MAX_ARCHIVE_BYTES
            while chunk := response.read(min(65536, remaining + 1)):
                if len(chunk) > remaining:
                    raise ValueError(DOWNLOAD_FAILED)
                output.write(chunk)
                remaining -= len(chunk)


def archive_entries(archive):
    """Reject escape paths, links, special entries and excessive expanded data."""
    entries = archive.infolist()
    if sum(entry.file_size for entry in entries) > MAX_EXPANDED_BYTES:
        raise ValueError(INVALID_ARCHIVE)
    for entry in entries:
        name = entry.orig_filename  # ZipInfo normalizes Windows separators.
        path = PurePosixPath(name)
        mode = stat.S_IFMT(entry.external_attr >> 16)
        if (not path.parts or path.parts[0] != DISTRIBUTION or path.is_absolute()
                or ".." in path.parts or "\\" in name or ":" in name or "\x00" in name
                or mode not in {0, stat.S_IFREG, stat.S_IFDIR}):
            raise ValueError(INVALID_ARCHIVE)
    return entries


def install_archive(filename, output, expected_sha512=ARCHIVE_SHA512):
    """Validate before extracting; never reuse an existing destination.

    expected_sha512 is injectable for isolated synthetic archive tests. The CLI
    always uses the independently pinned release digest above.
    """
    filename, output = Path(filename), Path(output).absolute()
    if output.exists() or output.is_symlink():
        raise ValueError(INVALID_DESTINATION)
    if filename.stat().st_size > MAX_ARCHIVE_BYTES:
        raise ValueError(INVALID_ARCHIVE)
    with filename.open("rb") as source:
        actual = hashlib.file_digest(source, "sha512").hexdigest()
    if actual != expected_sha512:
        raise ValueError(INVALID_ARCHIVE)
    output.parent.mkdir(parents=True, exist_ok=True)
    with tempfile.TemporaryDirectory(prefix=".maven-stage-", dir=output.parent) as temporary:
        staging = Path(temporary)
        with zipfile.ZipFile(filename) as archive:
            archive_entries(archive)
            archive.extractall(staging)
        installation = staging / DISTRIBUTION
        for name in ("mvn", "mvn.cmd"):
            launcher = installation / "bin" / name
            if not launcher.is_file():
                raise ValueError(INVALID_ARCHIVE)
        (installation / "bin" / "mvn").chmod(0o700)
        if output.exists():
            raise ValueError(INVALID_DESTINATION)
        staging.rename(output)
    return output / DISTRIBUTION


def prepare(output):
    """Download into an owned temporary directory, verify, then publish once."""
    output = Path(output).absolute()
    if output.exists() or output.is_symlink():
        raise ValueError(INVALID_DESTINATION)
    output.parent.mkdir(parents=True, exist_ok=True)
    with tempfile.TemporaryDirectory(prefix=".maven-download-", dir=output.parent) as temporary:
        filename = Path(temporary) / (DISTRIBUTION + "-bin.zip")
        download_archive(filename)
        return install_archive(filename, output)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--output", required=True, type=Path)
    args = parser.parse_args()
    print(prepare(args.output))


if __name__ == "__main__":
    main()
