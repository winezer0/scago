"""Verify native SDK adapters against an unpublished scago checkout."""

import argparse
import json
import os
from pathlib import Path
import re
import subprocess
import tempfile


CONSUMERS = (
    ("scago", "github.com/winezer0/scago", ("./inventory", "./sbom", "./npmsource", "./mavenrepo", "./mavenconfig", "./mavenexec", "./maven", "./cmd/scago")),
    ("opensca", "github.com/winezer0/opensca/v3", ("./opensca/inventory", "./opensca", "./cmd/format", "./opensca/settings")),
    ("murphysec", "github.com/winezer0/murphysec/v3", ("./inspector", "./sca", "./cmd/murphy/internal/scan", "./module/pnpm")),
)


def module_info(root, expected):
    """Validate module identity and obtain its declared minimum Go version."""
    text = (root / "go.mod").read_text(encoding="utf-8")
    module = re.search(r"^module\s+(\S+)\s*$", text, re.MULTILINE)
    version = re.search(r"^go\s+(\d+\.\d+(?:\.\d+)?)\s*$", text, re.MULTILINE)
    if module is None or module.group(1) != expected or version is None:
        raise ValueError(f"unexpected module or Go directive: {root}")
    return version.group(1)


def workspace_text(directory, roots, versions):
    """Use relative module paths, including on Windows; quote spaces safely."""
    version = max(versions, key=lambda value: tuple(int(part) for part in value.split(".")))
    paths = []
    for root in roots:
        try:
            path = Path(os.path.relpath(root, directory)).as_posix()
        except ValueError:  # Different Windows drives require an absolute path.
            path = str(root)
        paths.append(" " + json.dumps(path, ensure_ascii=False))
    return "go " + version + "\n\nuse (\n" + "\n".join(paths) + "\n)\n"


def verify(roots):
    """Run each consumer's own assertions; never compute engine equivalence."""
    versions = [module_info(root, item[1]) for root, item in zip(roots, CONSUMERS)]
    with tempfile.TemporaryDirectory(prefix="scago-sdk-") as temporary:
        directory = Path(temporary)
        workspace = directory / "go.work"
        workspace.write_text(workspace_text(directory, roots, versions), encoding="utf-8")
        env = dict(os.environ, GOWORK=str(workspace))
        dependencies = subprocess.check_output(("go", "list", "-mod=readonly", "-deps", *CONSUMERS[0][2]), cwd=roots[0], env=env, text=True).splitlines()
        for _, forbidden, _ in CONSUMERS[1:]:
            if any(path == forbidden or path.startswith(forbidden + "/") for path in dependencies):
                raise ValueError("shared core imports a native engine: " + forbidden)
        print("scago: production dependency direction verified", flush=True)
        for root, (name, _, packages) in zip(roots, CONSUMERS):
            for command in (("go", "test", "-mod=readonly", "-count=1", "-cover", "-timeout=120s", *packages),
                            ("go", "vet", "-mod=readonly", *packages)):
                print(name + ": " + " ".join(command), flush=True)
                subprocess.run(command, cwd=root, env=env, check=True)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--opensca-root", required=True, type=Path)
    parser.add_argument("--murphysec-root", required=True, type=Path)
    args = parser.parse_args()
    roots = (Path(__file__).resolve().parents[1], args.opensca_root.resolve(), args.murphysec_root.resolve())
    verify(roots)


if __name__ == "__main__":
    main()
