"""Capture independent CLI outputs offline or over a recorded Maven repository."""

import argparse
import hashlib
import json
import os
from pathlib import Path
import shutil
import signal
import subprocess
import sys
import threading
import time
from dataclasses import dataclass, replace

from freeze_baselines import BASELINES, MANIFEST_VERSION, digest
from maven_capture import ONLINE_VERSION, ReplayOptions, RepositoryCapture, read_environment, validate_environment, validate_repository, write_target_configuration


MAX_FILE_BYTES = 64 << 20
MAX_SNAPSHOT_BYTES = 512 << 20
MAX_FILES = 50000
MAX_LOG_BYTES = 8 << 20
INVENTORY_NAME = "result.inventory.json"
# Frozen scanners retain their original wire contract; the candidate is checked
# independently. Never relabel or deserialize old artifacts with candidate rules.
INVENTORY_SCHEMAS = {"opensca": "1.0", "murphysec": "1.0", "scago": "1.6"}
RUN_VERSION = 2
MODE_BASELINE = "baseline_capture"
MODE_CANDIDATE = "candidate_capture"
STATUS_COMPLETE = "complete"
STATUS_PARTIAL = "partial"
STATUS_EMPTY = "empty"
STATUS_INVALID = "invalid"


def write_json(path, value):
    Path(path).write_text(json.dumps(value, ensure_ascii=False, indent=2) + "\n", encoding="utf-8")


def checked_binary(bundle, record):
    filename = record["binary"]
    if not filename or Path(filename).name != filename or "/" in filename or "\\" in filename:
        raise ValueError("baseline binary must be a filename inside the bundle")
    binary = (bundle / filename).resolve(strict=True)
    if binary.parent != bundle or digest(binary) != record["sha256"]:
        raise ValueError("baseline binary checksum or containment mismatch")
    return binary


def baseline_binaries(bundle):
    bundle = Path(bundle).resolve(strict=True)
    path = bundle / "manifest.json"
    if path.stat().st_size > 1 << 20:
        raise ValueError("baseline manifest exceeds byte budget")
    manifest = json.loads(path.read_text(encoding="utf-8"))
    if manifest["schema_version"] != MANIFEST_VERSION:
        raise ValueError("unsupported baseline manifest")
    result = {}
    for record in manifest["baselines"]:
        name = record["name"]
        if name not in BASELINES or name in result or record["revision"] != BASELINES[name]:
            raise ValueError("baseline names or revisions do not match the frozen set")
        result[name] = checked_binary(bundle, record)
    if set(result) != set(BASELINES):
        raise ValueError("baseline bundle is incomplete")
    return result


def snapshot(root):
    """Hash source bytes and relative names; never follow links or traverse .git."""
    root = Path(root).resolve(strict=True)
    records, total = [], 0
    for folder, directories, files in os.walk(root, followlinks=False):
        for name in sorted(directories + files):
            item = Path(folder) / name
            if item.is_symlink() or (hasattr(item, "is_junction") and item.is_junction()):
                raise ValueError("source links are not supported by this replay boundary")
        directories[:] = sorted(name for name in directories if name != ".git")
        for name in sorted(files):
            path = Path(folder) / name
            if not path.is_file():
                raise ValueError("source contains a non-regular file")
            size = path.stat().st_size
            total += size
            if size > MAX_FILE_BYTES or total > MAX_SNAPSHOT_BYTES or len(records) >= MAX_FILES:
                raise ValueError("source snapshot exceeds budget")
            records.append([path.relative_to(root).as_posix(), size, digest(path)])
    records.sort()
    encoded = json.dumps(records, separators=(",", ":")).encode("utf-8")
    return {"sha256": hashlib.sha256(encoded).hexdigest(), "files": records, "excluded_directories": [".git"]}


def terminate_tree(process):
    if os.name == "nt":
        subprocess.run(["taskkill", "/PID", str(process.pid), "/T", "/F"],
                       stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL, check=False)
    else:
        try:
            os.killpg(process.pid, signal.SIGKILL)
        except ProcessLookupError:
            pass
    if process.poll() is None:
        process.kill()


def run_process(command, cwd, env, timeout):
    """Bound combined logs and duration; preserve a distinct failure reason."""
    started = time.monotonic()
    options = {"creationflags": subprocess.CREATE_NEW_PROCESS_GROUP} if os.name == "nt" else {"start_new_session": True}
    overflow = threading.Event()
    log_failure = threading.Event()
    with (cwd / "process.log").open("wb") as log:
        process = subprocess.Popen(command, cwd=cwd, env=env, stdout=subprocess.PIPE,
                                   stderr=subprocess.STDOUT, **options)

        def drain():
            try:
                remaining = MAX_LOG_BYTES
                while True:
                    chunk = process.stdout.read1(65536)
                    if not chunk:
                        return
                    log.write(chunk[:remaining])
                    remaining -= min(remaining, len(chunk))
                    if remaining == 0:
                        overflow.set()
                        terminate_tree(process)
                        return
            except (OSError, ValueError):
                log_failure.set()
                terminate_tree(process)

        reader = threading.Thread(target=drain, daemon=True)
        reader.start()
        reason = ""
        try:
            process.wait(timeout=timeout)
        except subprocess.TimeoutExpired:
            reason = "timeout"
            terminate_tree(process)
            process.wait(timeout=10)
        reader.join(timeout=10)
        if reader.is_alive():
            reason = "unclosed_process_output"
            terminate_tree(process)
            reader.join(timeout=10)
        if overflow.is_set():
            reason = "log_budget"
        if log_failure.is_set():
            reason = "log_io_failure"
        if not reader.is_alive():
            process.stdout.close()
    return {"exit_code": process.returncode, "failure_reason": reason,
            "elapsed_seconds": round(time.monotonic() - started, 3)}


def outcome(exit_code, components, failure_reason):
    if failure_reason:
        return STATUS_INVALID
    if exit_code == 0 and components > 0:
        return STATUS_COMPLETE
    if exit_code == 1 and components > 0:
        return STATUS_PARTIAL
    if exit_code == 3 and components == 0:
        return STATUS_EMPTY
    return STATUS_INVALID


def command_for(name, binary, source, workspace, options=None):
    options = options or ReplayOptions()
    online = bool(options.repository)
    environment, settings = write_target_configuration(workspace, options) if online else (None, None)
    output = workspace / INVENTORY_NAME
    if name == "opensca":
        config = workspace / "config.json"
        cfg = {"optional": {"dev": True, "ui": False, "progress": False, "build": "off"}}
        if online:
            cfg["java"] = dict(options.environment, settings=str(settings), global_settings=str(settings))
            cfg["repo"] = {"maven": [{"id": "capture", "url": options.repository}]}
        write_json(config, cfg)
        command = [str(binary), "-config", str(config), "-path", str(source), "-out", str(output),
                "-log", str(workspace / "native.log"), "-cache-dir", str(workspace / "cache"),
                "-maven-repo", str(workspace / "home" / ".m2" / "repository"),
                "-build", "off", "-deps-only", "-input-type", "project"]
        return command if online else command + ["-offline"]
    if name == "murphysec":
        command = [str(binary), "sbom", str(source), "--out", str(output), "--format", "scago-inventory-json",
                "--build=off", "--skip-skills", "--no-log-file"]
        return command + (["--maven-settings", str(settings), "--maven-environment", str(environment)] if online else ["--offline"])
    command = [str(binary), "-path", str(source), "-out", str(output)]
    return command + ["-repo", options.repository, "-maven-environment", str(environment)] if online else command


@dataclass(frozen=True)
class CaptureInput:
    source: Path
    output: Path
    initial: dict
    options: ReplayOptions
    schema_versions: dict | None = None


def run_target(name, binary, capture):
    source, output, initial, options = capture.source, capture.output, capture.initial, capture.options
    workspace = output / name
    workspace.mkdir()
    copied = workspace / "source"
    shutil.copytree(source, copied, ignore=shutil.ignore_patterns(".git"))
    if snapshot(copied) != initial:
        raise ValueError("source changed while preparing replay")
    home = workspace / "home"
    home.mkdir()
    env = os.environ.copy()
    env.update(HOME=str(home), USERPROFILE=str(home), GOWORK="off", GOFLAGS="")
    command = command_for(name, binary, copied, workspace, options)
    binary_digest = digest(binary)
    try:
        result = run_process(command, workspace, env, options.timeout)
    except OSError:
        result = {"exit_code": None, "failure_reason": "launch_failed", "elapsed_seconds": 0}
    result.update(name=name, binary_sha256=binary_digest, arguments=command[1:],
                  source_unchanged=snapshot(copied) == initial)
    if digest(binary) != binary_digest:
        result["failure_reason"] = "binary_modified"
    artifact = workspace / INVENTORY_NAME
    try:
        if artifact.stat().st_size > MAX_FILE_BYTES:
            raise ValueError("inventory exceeds byte budget")
        document = json.loads(artifact.read_text(encoding="utf-8"))
        expected_schema = INVENTORY_SCHEMAS[name] if capture.schema_versions is None else capture.schema_versions[name]
        if document.get("format") != "scago-inventory-json" or document.get("schema_version") != expected_schema:
            raise ValueError("unsupported inventory")
        count = len(document["components"])
        result["inventory_sha256"] = digest(artifact)
        result["inventory_schema_version"] = document["schema_version"]
    except (OSError, ValueError, KeyError, TypeError, AttributeError):
        count = 0
        result["failure_reason"] = result["failure_reason"] or "missing_or_invalid_inventory"
    if not result["source_unchanged"]:
        result["failure_reason"] = "source_modified"
    result["status"] = outcome(result["exit_code"], count, result["failure_reason"])
    if result["status"] == STATUS_INVALID and not result["failure_reason"]:
        result["failure_reason"] = "exit_outcome_mismatch"
    result["components"] = count
    write_json(workspace / "execution.json", result)
    return result


def replay(bundle, source, output, candidate=None, options=None):
    options = options or ReplayOptions()
    if options.timeout <= 0:
        raise ValueError("timeout must be positive")
    if bool(options.repository) != (options.environment is not None):
        raise ValueError("online capture requires repository and target environment together")
    if options.repository:
        validate_repository(options.repository)
        options = replace(options, environment=validate_environment(options.environment))
    source, output = Path(source).resolve(strict=True), Path(output).resolve()
    if not source.is_dir() or output.exists() or output.is_relative_to(source):
        raise ValueError("replay requires a source directory and a new output outside it")
    binaries = baseline_binaries(bundle)
    if candidate:
        binaries["scago"] = Path(candidate).resolve(strict=True)
    initial = snapshot(source)
    output.mkdir(parents=True, mode=0o700)
    write_json(output / "input.json", initial)
    report = {"schema_version": ONLINE_VERSION if options.repository else RUN_VERSION, "mode": MODE_CANDIDATE if candidate else MODE_BASELINE,
              "network_policy": "recorded_public_repository" if options.repository else "offline", "build_policy": "off", "executions": []}
    def capture_targets(policy):
        capture = CaptureInput(source, output, initial, policy)
        for name, binary in binaries.items():
            report["executions"].append(run_target(name, binary, capture))
    if options.repository:
        report["repository"], report["maven_environment"] = options.repository, options.environment
        with RepositoryCapture(options.repository, output / "metadata") as repository:
            capture_targets(replace(options, repository=repository.address))
        report["metadata_manifest_sha256"] = digest(output / "metadata" / "manifest.json")
    else:
        capture_targets(options)
    report["original_source_unchanged"] = snapshot(source) == initial
    write_json(output / "report.json", report)
    return report


def main(argv=None):
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--baseline-bundle", required=True, type=Path)
    parser.add_argument("--source", required=True, type=Path)
    parser.add_argument("--output", required=True, type=Path)
    parser.add_argument("--candidate", type=Path)
    parser.add_argument("--timeout", type=float, default=60)
    parser.add_argument("--repository", help="explicit anonymous public Maven repository; enables recorded online capture")
    parser.add_argument("--maven-environment", type=Path, help="explicit target JDK/OS/profiles/properties for all engines")
    args = parser.parse_args(argv)
    if args.timeout <= 0:
        parser.error("timeout must be positive")
    try:
        if bool(args.repository) != bool(args.maven_environment):
            raise ValueError("repository and Maven environment must be supplied together")
        options = ReplayOptions(args.timeout, args.repository or "", read_environment(args.maven_environment) if args.maven_environment else None)
        report = replay(args.baseline_bundle, args.source, args.output, args.candidate, options)
    except (OSError, ValueError, KeyError, TypeError, subprocess.SubprocessError) as error:
        print(f"replay failed: {type(error).__name__}; inspect preserved run artifacts", file=sys.stderr)
        return 2
    print(json.dumps({"mode": report["mode"], "executions": report["executions"],
                      "source_unchanged": report["original_source_unchanged"]}))
    if not report["original_source_unchanged"] or any(r["status"] == STATUS_INVALID for r in report["executions"]):
        return 2
    return 0


if __name__ == "__main__":
    sys.exit(main())
