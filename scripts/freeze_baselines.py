"""Build immutable CLI baselines without using the candidate Go workspace."""

import argparse
import hashlib
import json
import os
from pathlib import Path
import subprocess
import sys
import tempfile


BASELINES = {
    "opensca": "9700b232afe41ad22131ae6df6fc81069d66d0b6",
    "murphysec": "beabd55cf62d2e55bbcd67b021bc7ce775e7dbd1",
}
MANIFEST_VERSION = 1


def run(args, root, env):
    """Run without a shell; failed commands never produce a valid manifest."""
    return subprocess.run(
        args, cwd=root, env=env, check=True, text=True,
        encoding="utf-8", capture_output=True,
    ).stdout.strip()


def isolated_environment():
    env = os.environ.copy()
    env.update(GOWORK="off", GOFLAGS="")
    return env


def inspect_source(root, revision, env):
    root = Path(root).resolve(strict=True)
    actual = run(["git", "rev-parse", "HEAD"], root, env)
    if actual != revision:
        raise ValueError(f"baseline revision mismatch: {root}")
    if run(["git", "status", "--porcelain", "--untracked-files=all"], root, env):
        raise ValueError(f"baseline source is not clean: {root}")
    modules = run(["go", "list", "-mod=readonly", "-m", "-json", "all"], root, env)
    decoder = json.JSONDecoder()
    remaining = modules.lstrip()
    while remaining:
        module, end = decoder.raw_decode(remaining)
        if module.get("Replace"):
            raise ValueError(f"baseline contains module replacement: {module['Path']}")
        remaining = remaining[end:].lstrip()
    return root


def digest(path):
    return hashlib.sha256(Path(path).read_bytes()).hexdigest()


def freeze(roots, output):
    """Publish a new directory only after every baseline builds successfully."""
    output = Path(output).resolve()
    if output.exists():
        raise ValueError("baseline output already exists; choose a new directory")
    env = isolated_environment()
    sources = {
        name: inspect_source(roots[name], revision, env)
        for name, revision in BASELINES.items()
    }
    output.parent.mkdir(parents=True, exist_ok=True)
    with tempfile.TemporaryDirectory(prefix=".baseline-", dir=output.parent) as staging:
        staging = Path(staging)
        records = []
        for name, root in sources.items():
            platform = json.loads(run(["go", "env", "-json", "GOOS", "GOARCH", "GOVERSION"], root, env))
            filename = name + (".exe" if platform["GOOS"] == "windows" else "")
            binary = staging / filename
            command = ["go", "build", "-mod=readonly", "-trimpath", "-o", str(binary), "."]
            run(command, root, env)
            # Reject source edits made while a build was in progress.
            inspect_source(root, BASELINES[name], env)
            records.append({
                "name": name, "revision": BASELINES[name], "platform": platform,
                "binary": filename, "sha256": digest(binary),
                "go_mod_sha256": digest(root / "go.mod"),
                "go_sum_sha256": digest(root / "go.sum"),
                "build_flags": ["-mod=readonly", "-trimpath"], "gowork": "off",
            })
        manifest = {"schema_version": MANIFEST_VERSION, "baselines": records}
        (staging / "manifest.json").write_text(
            json.dumps(manifest, ensure_ascii=False, indent=2) + "\n", encoding="utf-8",
        )
        # Destination must remain absent; never overwrite a frozen baseline.
        staging.rename(output)
    return output


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--opensca-root", required=True, type=Path)
    parser.add_argument("--murphysec-root", required=True, type=Path)
    parser.add_argument("--output", required=True, type=Path)
    args = parser.parse_args()
    try:
        result = freeze({"opensca": args.opensca_root, "murphysec": args.murphysec_root}, args.output)
    except (OSError, ValueError, subprocess.CalledProcessError) as error:
        # Do not echo command output which could contain repository credentials.
        print(f"baseline freeze failed: {type(error).__name__}", file=sys.stderr)
        return 1
    print(f"baseline bundle created: {result}")
    return 0


if __name__ == "__main__":
    sys.exit(main())
