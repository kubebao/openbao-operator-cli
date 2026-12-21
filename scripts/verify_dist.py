"""Verify distribution contents and exercise the archive for the current host."""

import argparse
import hashlib
import json
import os
from pathlib import Path, PurePosixPath
import platform
import re
import shutil
import subprocess
import tarfile
import tempfile

PLATFORMS = ("linux_amd64", "linux_arm64", "darwin_amd64", "darwin_arm64")
COMPLETION_HELPER = "kubectl_complete-kubebao"
ARCHIVE_ENTRIES = {"kubebao", COMPLETION_HELPER, "LICENSE", "THIRD_PARTY_LICENSES"}


def read_checksums(directory):
    checksums = {}
    for line in (directory / "checksums.txt").read_text(encoding="utf-8").splitlines():
        match = re.fullmatch(r"([0-9a-f]{64})  ([A-Za-z0-9_.+-]+)", line)
        if not match or match[2] in checksums:
            raise ValueError("Invalid or duplicate checksum entry.")
        digest, name = match.groups()
        path = directory / name
        if path.is_symlink() or not path.is_file() or hashlib.sha256(path.read_bytes()).hexdigest() != digest:
            raise ValueError(f"Checksum mismatch or unsafe artifact: {name}")
        checksums[name] = digest
    return checksums


def completion_helper():
    """Return the repository copy of the kubectl completion helper that every archive must ship unchanged."""
    return (Path(__file__).resolve().parent.parent / "packaging/kubectl" / COMPLETION_HELPER).read_bytes()


def read_archive(path, member_name="kubebao"):
    with tarfile.open(path, "r:gz") as archive:
        members = archive.getmembers()
        if {member.name for member in members} != ARCHIVE_ENTRIES or len(members) != len(ARCHIVE_ENTRIES):
            raise ValueError(f"Unexpected archive entries: {path.name}")
        if any(not member.isfile() or member.size > 128 * 1024 * 1024 for member in members):
            raise ValueError(f"Unsafe archive member: {path.name}")
        for name in ("kubebao", COMPLETION_HELPER):
            if not archive.getmember(name).mode & 0o111:
                raise ValueError(f"{name} is not executable: {path.name}")
        if archive.extractfile(COMPLETION_HELPER).read() != completion_helper():
            raise ValueError(f"Completion helper differs from packaging/kubectl: {path.name}")
        return archive.extractfile(member_name).read()


def read_source(path, version, commit):
    if path.stat().st_size > 64 * 1024 * 1024:
        raise ValueError("Source archive exceeds the compressed size limit.")
    prefix = f"kubebao_{version}_source/"
    with tarfile.open(path, "r:gz") as archive:
        if archive.pax_headers.get("comment") != commit:
            raise ValueError("Source archive does not identify the build commit.")
        names = set()
        size = 0
        for member in archive:
            parts = PurePosixPath(member.name).parts
            if (member.name.startswith("/") or ".." in parts or
                    not (member.name == prefix[:-1] or member.name.startswith(prefix)) or
                    not (member.isdir() or member.isfile()) or member.name in names):
                raise ValueError("Unsafe or duplicate source archive entry.")
            names.add(member.name)
            size += member.size
            if len(names) > 4096 or size > 128 * 1024 * 1024:
                raise ValueError("Source archive exceeds its entry or expanded size limit.")
        required = {"go.mod", "go.sum", "LICENSE", "THIRD_PARTY_LICENSES", "cmd/kubebao/main.go",
                    f"packaging/kubectl/{COMPLETION_HELPER}"}
        if not {prefix + name for name in required}.issubset(names):
            raise ValueError("Source archive is missing build inputs or license notices.")
        if any(prefix + name in names for name in (".env", "go.work", "go.work.sum", ".git")):
            raise ValueError("Source archive includes local development state.")
        return archive.extractfile(prefix + "go.mod").read().decode("utf-8")


def read_release_info(directory, metadata, expected_kind=None, expected_signing=None):
    info = json.loads((directory / "release-info.json").read_text(encoding="utf-8"))
    if (info.get("schemaVersion") != "v1" or info.get("kind") not in ("snapshot", "release") or
            info.get("appleSigning") not in ("none", "developer-id-notarized") or
            info.get("version") != metadata["version"] or info.get("commit") != metadata["commit"] or
            info.get("sourceArchive") != f"kubebao_{metadata['version']}_source.tar.gz"):
        raise ValueError("Invalid distribution identity or signing metadata.")
    if info["kind"] == "snapshot" and info["appleSigning"] != "none":
        raise ValueError("Snapshot metadata must not claim Apple signing.")
    if expected_kind is not None and info["kind"] != expected_kind:
        raise ValueError("Distribution kind does not match the requested build.")
    if expected_signing is not None and info["appleSigning"] != expected_signing:
        raise ValueError("Apple signing mode does not match the requested build.")
    return info


def verify(directory, expected_kind=None, expected_signing=None):
    metadata = json.loads((directory / "metadata.json").read_text(encoding="utf-8"))
    version = metadata["version"]
    checksums = read_checksums(directory)
    read_release_info(directory, metadata, expected_kind, expected_signing)
    expected = {f"kubebao_{version}_{target}.{suffix}" for target in PLATFORMS for suffix in ("tar.gz", "spdx.json")}
    source = f"kubebao_{version}_source.tar.gz"
    expected |= {source, "release-info.json"}
    staged = (directory / "kubebao.yaml").is_file()
    if staged:
        expected |= {"metadata.json", "kubebao.yaml", "kubebao.rb"}
    if set(checksums) != expected:
        raise ValueError("Unexpected distribution checksum entries.")
    krew = (directory / ("kubebao.yaml" if staged else "krew/kubebao.yaml")).read_text(encoding="utf-8")
    formula = (directory / ("kubebao.rb" if staged else "homebrew/Formula/kubebao.rb")).read_text(encoding="utf-8")
    if f"version: v{version}\n" not in krew or f'version "{version}"' not in formula:
        raise ValueError("Package version does not match the build version.")
    read_source(directory / source, version, metadata["commit"])
    source_url = f'https://github.com/kubebao/openbao-operator-cli/releases/download/v{version}/{source}'
    if (f'url "{source_url}"' not in formula or f'sha256 "{checksums[source]}"' not in formula or
            f'internal/buildinfo.Commit={metadata["commit"]}' not in formula or
            'class Kubebao < Formula' not in formula or 'depends_on "go" => :build' not in formula or
            'system "go", "build"' not in formula or '"./cmd/kubebao"' not in formula or
            '.tar.gz' not in formula or 'cask "' in formula or 'com.apple.quarantine' in formula):
        raise ValueError("Homebrew formula does not build the verified source archive.")
    if 'generate_completions_from_executable(bin/"kubebao", shell_parameter_format: :cobra)' not in formula:
        raise ValueError("Homebrew formula does not install shell completions.")
    if ('bin.install_symlink "kubebao" => "kubectl-kubebao"' not in formula or
            f'bin.install "packaging/kubectl/{COMPLETION_HELPER}"' not in formula):
        raise ValueError("Homebrew formula does not install the kubectl plugin and its completion helper.")
    if f"store/kubebao/v{version}/{COMPLETION_HELPER}" not in krew:
        raise ValueError("Krew manifest does not explain how to enable plugin completion.")
    for target in PLATFORMS:
        name = f"kubebao_{version}_{target}.tar.gz"
        binary = read_archive(directory / name)
        url = f"https://github.com/kubebao/openbao-operator-cli/releases/download/v{version}/{name}"
        if url not in krew or checksums[name] not in krew:
            raise ValueError(f"Package metadata does not reference the archive: {name}")
        sbom = json.loads((directory / f"kubebao_{version}_{target}.spdx.json").read_text(encoding="utf-8"))
        names = {package["name"] for package in sbom.get("packages", [])}
        if sbom.get("spdxVersion") != "SPDX-2.3" or "github.com/kubebao/openbao-operator-client" not in names:
            raise ValueError(f"SBOM is missing linked dependencies: {target}")
        binary_digest = hashlib.sha256(binary).hexdigest()
        digests = {checksum["checksumValue"] for file in sbom.get("files", [])
                   for checksum in file.get("checksums", []) if checksum["algorithm"] == "SHA256"}
        if binary_digest not in digests:
            raise ValueError(f"SBOM does not describe the archived executable: {target}")
    return metadata


def source_smoke(directory, metadata):
    source = directory / f"kubebao_{metadata['version']}_source.tar.gz"
    read_source(source, metadata["version"], metadata["commit"])
    with tempfile.TemporaryDirectory(prefix="kubebao-source-") as scratch:
        with tarfile.open(source, "r:gz") as archive:
            archive.extractall(scratch, filter="data")
        root = Path(scratch) / f"kubebao_{metadata['version']}_source"
        binary = Path(scratch) / "kubebao"
        goroot = subprocess.check_output(["go", "env", "GOROOT"], text=True).strip()
        go = str(Path(goroot) / "bin/go")
        env = {**os.environ, "GOWORK": "off", "CGO_ENABLED": "0", "GOTOOLCHAIN": "local", "KUBECONFIG": f"{scratch}/absent"}
        buildinfo = "github.com/kubebao/openbao-operator-cli/internal/buildinfo"
        ldflags = f"-s -w -X {buildinfo}.Version=v{metadata['version']} -X {buildinfo}.Commit={metadata['commit']}"
        subprocess.run([go, "mod", "download"], cwd=root, env=env, check=True)
        env["GOPROXY"] = "off"
        subprocess.run([go, "build", "-mod=readonly", "-trimpath", "-ldflags", ldflags,
                        "-o", str(binary), "./cmd/kubebao"], cwd=root, env=env, check=True)
        result = subprocess.run([str(binary), "version", "--output", "json"], env=env, capture_output=True, text=True, check=True)
        info = json.loads(result.stdout)
        if result.stderr or info["version"] != f"v{metadata['version']}" or info["commit"] != metadata["commit"]:
            raise ValueError("Source build does not report the expected version and commit.")
        for path in (["cluster", "doctor"], ["config", "check"]):
            subprocess.run([str(binary), *path, "--help"], env=env, check=True, stdout=subprocess.DEVNULL)
    print("Built and exercised the checksummed source archive without Apple credentials.")


def smoke(directory, metadata, require_kubectl=False, check_krew=False):
    goos = platform.system().lower()
    goarch = {"aarch64": "arm64", "arm64": "arm64", "x86_64": "amd64"}[platform.machine()]
    target = f"{goos}_{goarch}"
    binary = read_archive(directory / f"kubebao_{metadata['version']}_{target}.tar.gz")
    with tempfile.TemporaryDirectory(prefix="kubebao-dist-") as scratch:
        executable = Path(scratch) / "kubebao"
        executable.write_bytes(binary)
        executable.chmod(0o755)
        plugin = Path(scratch) / "kubectl-kubebao"
        plugin.symlink_to(executable)
        helper = Path(scratch) / COMPLETION_HELPER
        helper.write_bytes(read_archive(directory / f"kubebao_{metadata['version']}_{target}.tar.gz", COMPLETION_HELPER))
        helper.chmod(0o755)
        env = {**os.environ, "PATH": f"{scratch}{os.pathsep}{os.environ['PATH']}", "KUBECONFIG": f"{scratch}/absent"}
        commands = ([str(executable)], [str(plugin)])
        if check_krew:
            krew_root = Path(scratch) / "krew"
            env["KREW_ROOT"] = str(krew_root)
            env["PATH"] = f"{krew_root / 'bin'}{os.pathsep}{env['PATH']}"
            manifest = directory / ("kubebao.yaml" if (directory / "kubebao.yaml").is_file() else "krew/kubebao.yaml")
            archive = directory / f"kubebao_{metadata['version']}_{target}.tar.gz"
            subprocess.run([str(Path(__file__).with_name("release-tool.sh").resolve()), "krew", "install",
                            "--manifest", str(manifest.resolve()), "--archive", str(archive.resolve())],
                           env=env, stdin=subprocess.DEVNULL, check=True)
            commands += ([str(krew_root / "bin/kubectl-kubebao")],)
        kubectl = shutil.which("kubectl")
        if require_kubectl and not kubectl:
            raise ValueError("kubectl is required for plugin qualification.")
        if kubectl:
            commands += ([kubectl, "kubebao"],)
        for command in commands:
            result = subprocess.run(command + ["version", "--output", "json"], env=env, capture_output=True, text=True, check=True)
            version = json.loads(result.stdout)
            if result.stderr or any(version[key] != value for key, value in {
                "version": f"v{metadata['version']}", "commit": metadata["commit"], "os": goos, "arch": goarch,
            }.items()):
                raise ValueError("Archive version output does not match build metadata.")
            invocation = "kubectl kubebao" if command != commands[0] else "kubebao"
            for path in (["cluster", "doctor"], ["config", "check"], ["config", "adoption", "compare"]):
                result = subprocess.run([*command, *path, "--help"], env=env, capture_output=True, text=True, check=True)
                if result.stderr or f"{invocation} {' '.join(path)}" not in result.stdout:
                    raise ValueError("Invocation help does not match the executable name.")
        completion_smoke(helper, env)
        if check_krew:
            completion_smoke(krew_root / f"store/kubebao/v{metadata['version']}/{COMPLETION_HELPER}", env)
        invalid = subprocess.run([str(plugin), "unknown-command"], env=env, capture_output=True, text=True, check=False)
        if invalid.returncode != 1 or invalid.stdout or "Error:" not in invalid.stderr:
            raise ValueError("Plugin error output or exit code is incorrect.")
    print(f"Verified archive execution on {target}; kubectl plugin exercised: {bool(kubectl)}.")


def completion_smoke(helper, env):
    """kubectl runs the helper with the words to complete; it must reach kubectl-kubebao on PATH."""
    for path, want in ((["cluster", "maintenance"], {"enable", "disable"}), (["config", "list"], {"policies", "connections"})):
        result = subprocess.run([str(helper), *path, ""], env=env, capture_output=True, text=True, check=True)
        lines = result.stdout.splitlines()
        # Cobra reports the directive on stderr for debugging. Shells discard it.
        if "Error" in result.stderr or not want.issubset({line.split("\t")[0] for line in lines}) or lines[-1] != ":4":
            raise ValueError(f"Completion helper did not complete {' '.join(path)}: {helper}")


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("directory", type=Path)
    parser.add_argument("--smoke", action="store_true")
    parser.add_argument("--require-kubectl", action="store_true")
    parser.add_argument("--krew", action="store_true", help="Install the manifest and local archive into a temporary Krew root")
    parser.add_argument("--source-build", action="store_true", help="Build and exercise the checksummed source archive")
    parser.add_argument("--expect-signing", choices=("none", "developer-id-notarized"))
    parser.add_argument("--expect-kind", choices=("snapshot", "release"))
    args = parser.parse_args()
    metadata = verify(args.directory, args.expect_kind, args.expect_signing)
    if args.smoke or args.require_kubectl:
        smoke(args.directory, metadata, args.require_kubectl, args.krew)
    if args.source_build:
        source_smoke(args.directory, metadata)
    print("Verified binary and source archives, four SPDX SBOMs, signing metadata, checksums, and packages.")


if __name__ == "__main__":
    main()
