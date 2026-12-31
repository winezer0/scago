"""Capture current reviewed engines independently using repository-owned Maven inputs."""

import argparse
import json
from pathlib import Path
import re
import subprocess
import sys

from maven_capture import ReplayOptions, read_environment, validate_repository
from run_scans import CaptureInput, STATUS_INVALID, digest, run_target, snapshot, write_json

ROOT = Path(__file__).resolve().parents[1]
FIXTURES = ROOT / "testdata/maven_projects"
SCHEMA = "1.6"
VERSIONS = {"opensca": "v3.1.32", "murphysec": "v3.22.27"}
DEFAULT_PROJECTS = ("junit4", "httpcore", "spring-cloud-openfeign")


def checked_fixture(name):
    """Validate original dependency inputs and return their source provenance."""
    manifest = json.loads((FIXTURES / "manifest.json").read_text(encoding="utf-8"))
    projects = {item["name"]: item for item in manifest["projects"]}
    if name not in projects:
        raise ValueError("project is not in the dependency fixture manifest")
    project = projects[name]
    source = FIXTURES / name
    actual = snapshot(source)
    files = {item[0]: item[2] for item in actual["files"]}
    if files != project["files"]:
        raise ValueError("dependency fixture bytes or file set changed")
    return source, actual, project


def checked_engines(args):
    records, binaries = {}, {}
    for name in ("opensca", "murphysec", "scago"):
        binary = getattr(args, name).resolve(strict=True)
        command = [str(binary), "-version" if name == "opensca" else "--version"]
        record = {"sha256": digest(binary), "path": str(binary)}
        if name != "scago":
            expected = getattr(args, name + "_version")
            result = subprocess.run(command, capture_output=True, text=True, encoding="utf-8",
                                    errors="replace", check=True, timeout=60)
            tokens = re.findall(r"(?<![\w.])v?\d+\.\d+\.\d+(?:[-+][\w.-]+)?(?![\w.])", result.stdout)
            if expected not in ["v" + token.removeprefix("v") for token in tokens]:
                raise ValueError("reviewed engine version does not match the selected release")
            record["version"] = expected
        records[name], binaries[name] = record, binary
    return records, binaries


def capture(args):
    output = args.output.resolve()
    if output.is_relative_to(ROOT) or ROOT.is_relative_to(output):
        raise ValueError("capture output must be outside the source worktree")
    output.mkdir(parents=True, mode=0o700)
    report = {"schema_version": 1, "mode": "current_engine_capture", "status": "running",
              "network_policy": "live_public_repository", "build_policy": "off", "projects": []}
    try:
        repository = validate_repository(args.repository)
        environment = read_environment(args.environment)
        report["environment"], report["repository"] = environment, repository
        report["engines"], binaries = checked_engines(args)
        for name in args.project or DEFAULT_PROJECTS:
            source, initial, provenance = checked_fixture(name)
            destination = output / name
            destination.mkdir()
            entry = {"name": name, "origin": provenance["origin"], "commit": provenance["commit"],
                     "source_sha256": initial["sha256"], "executions": []}
            report["projects"].append(entry)
            options = ReplayOptions(args.timeout, repository, environment)
            request = CaptureInput(source, destination, initial, options, dict.fromkeys(binaries, SCHEMA))
            for engine, binary in binaries.items():
                result = run_target(engine, binary, request)
                entry["executions"].append(result)
                if result["status"] == STATUS_INVALID:
                    raise ValueError("engine execution or raw inventory is invalid")
            if snapshot(source) != initial:
                raise ValueError("original dependency fixture was modified")
        report["status"] = "captured"
    except Exception as error:
        report.update(status="failed", error_type=type(error).__name__)
        raise
    finally:
        write_json(output / "report.json", report)
    return report


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    for name in ("opensca", "murphysec", "scago", "environment", "output"):
        parser.add_argument("--" + name, type=Path, required=True)
    for name, version in VERSIONS.items():
        parser.add_argument("--" + name + "-version", default=version)
    parser.add_argument("--repository", required=True, help="anonymous live public Maven endpoint")
    parser.add_argument("--project", action="append", help="manifest project name; repeat to select")
    parser.add_argument("--timeout", type=int, default=600)
    args = parser.parse_args()
    if not 1 <= args.timeout <= 3600:
        parser.error("timeout must be between 1 and 3600 seconds")
    try:
        report = capture(args)
    except (OSError, ValueError, subprocess.SubprocessError) as error:
        print("Current engine capture failed: " + type(error).__name__, file=sys.stderr)
        return 2
    print("Independent captures: " + report["status"] + "; inspect raw results before assessing equivalence")
    return 0


if __name__ == "__main__":
    sys.exit(main())
