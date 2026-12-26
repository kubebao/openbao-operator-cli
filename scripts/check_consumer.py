"""Verify the standalone client's module identity and test real kubectl forwarding."""

import json
from pathlib import Path
import shutil
import subprocess
import sys

from check_terminal import check_terminal

CLIENT = "github.com/kubebao/openbao-operator-client"


def go(*args):
    return json.loads(subprocess.check_output(["go", *args]))


def check_client(binary):
    if go("env", "-json", "GOWORK")["GOWORK"] not in ("", "off"):
        raise ValueError("Disable the Go workspace with GOWORK=off")
    spec = go("mod", "edit", "-json")
    if spec.get("Replace"):
        raise ValueError("Standalone builds must not use module replacements")
    versions = [r["Version"] for r in spec["Require"] if r["Path"] == CLIENT and not r.get("Indirect")]
    if len(versions) != 1:
        raise ValueError("Expected a direct client requirement in go.mod")
    version, = versions
    selected = go("list", "-mod=readonly", "-m", "-json", CLIENT)
    if selected.get("Replace") or selected["Version"] != version:
        raise ValueError("The selected client differs from go.mod")
    sums = Path("go.sum").read_text(encoding="utf-8").splitlines()
    for suffix, key in (("", "Sum"), ("/go.mod", "GoModSum")):
        if not selected.get(key) or f"{CLIENT} {version}{suffix} {selected[key]}" not in sums:
            raise ValueError(f"Missing or incorrect client {key} in go.sum")

    build = go("version", "-m", "-json", binary)
    if build["Path"] != spec["Module"]["Path"] + "/cmd/kubebao":
        raise ValueError("Expected a kubebao executable")
    if any(dep.get("Replace") for dep in build["Deps"]):
        raise ValueError("The binary contains a module replacement")
    linked = [(d["Version"], d.get("Sum")) for d in build["Deps"] if d["Path"] == CLIENT]
    if linked != [(version, selected["Sum"])]:
        raise ValueError("The linked client differs from the standalone module")
    print(f"Verified {CLIENT} {version} {selected['Sum']} go.mod {selected['GoModSum']}")


if __name__ == "__main__":
    executable = Path(sys.argv[1]).resolve(strict=True)
    check_client(executable)
    kubectl = shutil.which("kubectl")
    if not kubectl:
        sys.exit("Install kubectl on PATH to check plugin forwarding")
    check_terminal(executable, Path(kubectl).absolute())
