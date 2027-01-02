#!/usr/bin/env python3
"""Check a complete release on disk or a previously uploaded GitHub release."""
import argparse
import hashlib
import io
import json
import os
from pathlib import Path
import re
import shutil
import subprocess
import sys
import tarfile
import zlib

DEFERRED_VERSION = "1.9.1"
DEFERRED_BUNDLE = f"1s-ui-{DEFERRED_VERSION}-offline-no-android.zip"
LINUX_ARCHS = ("amd64", "arm64", "386", "armv5", "armv6", "armv7", "s390x")
OPENWRT_TARGETS = (
    "x86_64", "aarch64_generic", "aarch64_cortex-a53", "aarch64_cortex-a72",
    "arm_cortex-a7_neon-vfpv4", "arm_cortex-a9", "arm_cortex-a15_neon-vfpv4",
    "mips_24kc", "mipsel_24kc", "mipsel_74kc", "riscv64_generic",
)


def check(condition, message):
    if not condition:
        raise ValueError(message)


def apk_name(version):
    suffix = "-preview" if "-preview." in version else ""
    return f"1s-ui-monitor-android{suffix}.apk"


def expected_files(version):
    core = {"deploy.sh", "s-ui-frontend.tar.gz", f"1s-ui-{version}-source.zip",
            f"1s-ui-desktop-{version}-macos-arm64.zip", f"1s-ui-desktop-{version}-windows-x64.zip"}
    for arch in LINUX_ARCHS:
        core.update({f"1s-ui-linux-{arch}.run", f"s-ui-linux-{arch}.tar.gz", f"s-ui-linux-{arch}.tar.xz",
                     f"s-ui-agent-linux-{arch}.tar.gz", f"s-ui-agent-monitor-linux-{arch}.tar.gz"})
    platforms = {apk_name(version)}
    for target in OPENWRT_TARGETS:
        platforms.update({f"s-ui-lite_{version}-1_{target}.ipk", f"s-ui-openwrt-{target}.tar.gz"})
    return core, platforms, f"1s-ui-{version}-full.zip"


def sha256(path):
    check(not path.is_symlink() and path.is_file() and path.stat().st_size, f"Missing, empty or linked file: {path}")
    digest = hashlib.sha256()
    with path.open("rb") as stream:
        for block in iter(lambda: stream.read(1024 * 1024), b""):
            digest.update(block)
    return digest.hexdigest()


def read_manifest(path):
    check(not path.is_symlink() and path.is_file() and path.stat().st_size <= 1024 * 1024, "Invalid SHA256SUMS")
    files = {}
    for n, line in enumerate(path.read_text(encoding="utf-8").splitlines(), 1):
        match = re.fullmatch(r"([0-9a-f]{64}) [ *]([a-zA-Z0-9][a-zA-Z0-9._-]*)", line)
        check(match, f"Malformed SHA256SUMS line {n}")
        digest, name = match.groups()
        check(name not in files and name != "SHA256SUMS", f"Duplicate or recursive entry: {name}")
        files[name] = digest
    return files


def android_tool(name):
    sdk = os.getenv("ANDROID_HOME") or os.getenv("ANDROID_SDK_ROOT")
    if sdk:
        for tool in sorted((Path(sdk) / "build-tools").glob(f"*/{name}"), reverse=True):
            if os.access(tool, os.X_OK):
                return str(tool)
    return shutil.which(name) or name


def _norm_tar_name(name):
    while name.startswith("./"):
        name = name[2:]
    return name.rstrip("/")


def verify_ipk(path, version, target):
    with path.open("rb") as stream:
        magic = stream.read(8)
    check(not magic.startswith(b"!<arch>\n"), f"Unsupported ar-format IPK (expected OpenWrt gzip tar): {path.name}")
    check(magic.startswith(b"\x1f\x8b"), f"Invalid IPK gzip header: {path.name}")
    try:
        with tarfile.open(path, "r:gz") as outer:
            members = {}
            for member in outer.getmembers():
                if member.name in (".", "./") and member.isdir():
                    continue
                norm = _norm_tar_name(member.name)
                check(
                    norm and not member.name.startswith("/") and ".." not in Path(norm).parts and member.isfile(),
                    f"Unexpected IPK entry {member.name} in {path.name}",
                )
                check(norm not in members, f"Duplicate IPK entry {norm} in {path.name}")
                members[norm] = member
            check(
                set(members) == {"debian-binary", "control.tar.gz", "data.tar.gz"},
                f"Unexpected IPK members {sorted(members)} in {path.name}",
            )
            check(outer.extractfile(members["debian-binary"]).read() == b"2.0\n", f"Invalid debian-binary in {path.name}")

            control_bytes = outer.extractfile(members["control.tar.gz"]).read()
            with tarfile.open(fileobj=io.BytesIO(control_bytes), mode="r:gz") as ctrl_tar:
                control_text = None
                for member in ctrl_tar.getmembers():
                    if member.name in (".", "./") and member.isdir():
                        continue
                    norm = _norm_tar_name(member.name)
                    check(not member.name.startswith("/") and ".." not in Path(norm).parts,
                          f"Unsafe control.tar.gz entry {member.name} in {path.name}")
                    if norm == "control" and member.isfile():
                        control_text = ctrl_tar.extractfile(member).read().decode("utf-8")
                check(control_text is not None, f"Missing control metadata in {path.name}")
                fields = {}
                for line in control_text.splitlines():
                    if ":" in line and not line.startswith((" ", "\t")):
                        k, v = line.split(":", 1)
                        fields[k.strip()] = v.strip()
                check(fields.get("Package") == "s-ui-lite", f"Wrong IPK Package in {path.name}")
                check(fields.get("Version") == f"{version}-1", f"Wrong IPK Version in {path.name}")
                check(fields.get("Architecture") == target, f"Wrong IPK Architecture in {path.name}")

            data_bytes = outer.extractfile(members["data.tar.gz"]).read()
            with tarfile.open(fileobj=io.BytesIO(data_bytes), mode="r:gz") as data_tar:
                data_files = {}
                for member in data_tar.getmembers():
                    if member.name in (".", "./") and member.isdir():
                        continue
                    norm = _norm_tar_name(member.name)
                    check(not member.name.startswith("/") and ".." not in Path(norm).parts,
                          f"Unsafe data.tar.gz entry {member.name} in {path.name}")
                    if member.isfile():
                        data_files[norm] = member.size
                check(data_files.get("usr/bin/sui", 0) > 0, f"Missing or empty usr/bin/sui in {path.name}")
                check(data_files.get("etc/init.d/s-ui-lite", 0) > 0, f"Missing or empty etc/init.d/s-ui-lite in {path.name}")
    except (tarfile.TarError, EOFError, OSError, zlib.error, UnicodeDecodeError) as exc:
        raise ValueError(f"Malformed OpenWrt IPK {path.name}: {exc}") from exc


def verify_apk(path, version):
    # Use the Android SDK to verify the actual signature, not just ZIP metadata.
    info = subprocess.check_output([android_tool("apksigner"), "verify", "--print-certs", path], text=True)
    app = "com.onesui.monitor"
    if "-preview." in version:
        app += ".preview"
    else:
        check("CN=Android Debug" not in info, "Debug-signed APK in stable release")
    data = subprocess.check_output([android_tool("aapt"), "dump", "badging", path], text=True)
    package = next((line for line in data.splitlines() if line.startswith("package: ")), "")
    check(f"name='{app}'" in package and f"versionName='{version}'" in package, "Wrong Android package or version")


def verify(args):
    version = args.version.removeprefix("v")
    check(re.fullmatch(r"[0-9]+\.[0-9]+\.[0-9]+(?:Q[1-9][0-9]?|-preview\.[1-9][0-9]?)?", version),
          "Invalid tag")
    preview = "-preview." in version
    check(not args.allow_partial_preview or preview and args.assets_dir, "Partial builds are only for new previews")
    check(not args.defer_android or version == DEFERRED_VERSION, "Android deferral is only for v1.9.1")
    if args.repo_root:
        root = args.repo_root
        backend = (root / "backend/config/version").read_text().strip()
        frontend = json.loads((root / "frontend/package.json").read_text())["version"]
        check(backend == frontend == version, "Tag, panel and frontend versions differ")

    files = read_manifest(args.manifest)
    core, platforms, bundle = expected_files(version)
    apk = apk_name(version)
    allowed = core | platforms | {bundle}
    if args.defer_android:
        allowed = (allowed - {apk, bundle}) | {DEFERRED_BUNDLE}
    elif args.release_json and version == DEFERRED_VERSION and DEFERRED_BUNDLE in files:
        # After Android ships, the original four-platform ZIP may remain listed.
        allowed.add(DEFERRED_BUNDLE)
    required = allowed
    if args.allow_partial_preview and platforms - files.keys():
        check(bundle not in files, "Incomplete preview cannot include a full ZIP")
        required = core
    check(not (required - files.keys()), f"Missing assets: {sorted(required - files.keys())}")
    unexpected = files.keys() - allowed
    check(not unexpected, f"Unexpected assets: {sorted(unexpected)}")

    if args.release_json:
        release = json.loads(args.release_json.read_text())
        check(release["tag_name"] == f"v{version}", "Wrong release tag")
        uploaded = {}
        for asset in release["assets"]:
            name = asset["name"]
            check(name not in uploaded and asset["state"] == "uploaded" and asset["size"] > 0,
                  f"Duplicate, empty or unfinished upload: {name}")
            uploaded[name] = asset.get("digest")
        expected = dict(files, SHA256SUMS=sha256(args.manifest))
        check(uploaded == {k: f"sha256:{v}" for k, v in expected.items()}, "Uploaded files or digests differ")
        directory = args.manifest.parent
    else:
        directory = args.assets_dir
        check({p.name for p in directory.iterdir()} == files.keys() | {"SHA256SUMS"}, "Unlisted or missing asset")
        check(args.manifest.resolve() == (directory / "SHA256SUMS").resolve(), "Wrong manifest location")
        for name, digest in files.items():
            check(sha256(directory / name) == digest, f"Checksum mismatch: {name}")
        for target in OPENWRT_TARGETS:
            ipk = f"s-ui-lite_{version}-1_{target}.ipk"
            if ipk in files:
                verify_ipk(directory / ipk, version, target)
        if not args.defer_android:
            check(preview or args.android_signed == "true", "Stable release requires release signing")

    if apk in files:
        if args.release_json:
            check(sha256(directory / apk) == files[apk], "Uploaded APK digest mismatch")
        verify_apk(directory / apk, version)
    return len(files)


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__, allow_abbrev=False)
    parser.add_argument("--version", required=True)
    parser.add_argument("--manifest", type=Path)
    parser.add_argument("--repo-root", type=Path)
    parser.add_argument("--android-signed", choices=("true", "false"))
    parser.add_argument("--defer-android", action="store_true", help="Verify the v1.9.1 four-platform release only")
    parser.add_argument("--allow-partial-preview", action="store_true")
    mode = parser.add_mutually_exclusive_group(required=True)
    mode.add_argument("--assets-dir", type=Path)
    mode.add_argument("--release-json", type=Path)
    mode.add_argument("--bundle-ready", type=Path)
    args = parser.parse_args()
    if args.bundle_ready:
        if args.defer_android:
            parser.error("--defer-android requires --assets-dir or --release-json")
        _, platforms, _ = expected_files(args.version.removeprefix("v"))
        missing = platforms - {p.name for p in args.bundle_ready.iterdir() if p.is_file()}
        if missing:
            sys.exit(f"Missing optional preview platforms: {sorted(missing)}")
        sys.exit(0)
    if not args.manifest:
        parser.error("a manifest is required for verification")
    try:
        print(f"{args.version}: verified {verify(args)} release assets")
    except (ValueError, KeyError, TypeError, OSError, subprocess.CalledProcessError) as exc:
        sys.exit(f"Release verification failed: {exc}")
