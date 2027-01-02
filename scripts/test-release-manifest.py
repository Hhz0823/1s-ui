#!/usr/bin/env python3
"""Offline release checks. Android SDK calls are exercised separately with the real APK."""
import argparse
import importlib.util
import io
import json
from pathlib import Path
import tarfile
import tempfile
import unittest
from unittest.mock import patch

spec = importlib.util.spec_from_file_location("manifest", Path(__file__).with_name("verify-release-manifest.py"))
manifest = importlib.util.module_from_spec(spec)
spec.loader.exec_module(manifest)


def make_valid_ipk(version, target, prefix="./"):
    def make_tgz(items):
        buf = io.BytesIO()
        with tarfile.open(fileobj=buf, mode="w:gz") as tf:
            for name, payload in items:
                info = tarfile.TarInfo(prefix + name)
                info.size = len(payload)
                tf.addfile(info, io.BytesIO(payload))
        return buf.getvalue()

    control = f"Package: s-ui-lite\nVersion: {version}-1\nArchitecture: {target}\n".encode()
    ctrl_tgz = make_tgz([("control", control)])
    data_tgz = make_tgz([("usr/bin/sui", b"ELF"), ("etc/init.d/s-ui-lite", b"#!/bin/sh\n")])
    return make_tgz([
        ("debian-binary", b"2.0\n"),
        ("control.tar.gz", ctrl_tgz),
        ("data.tar.gz", data_tgz),
    ])


class ReleaseTest(unittest.TestCase):
    def setUp(self):
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        self.root = Path(tmp.name)
        self.assets = self.root / "assets"
        self.assets.mkdir()
        self.args = argparse.Namespace(version="v1.9.1", assets_dir=self.assets, manifest=self.assets / "SHA256SUMS",
                                       release_json=None, android_signed="true", allow_partial_preview=False,
                                       defer_android=False, repo_root=None)

    def populate(self, version="1.9.1", partial=False):
        self.args.version = "v" + version
        self.args.allow_partial_preview = partial
        core, platforms, bundle = manifest.expected_files(version)
        names = core if partial else core | platforms | {bundle}
        self.assertEqual(len(names), 40 if partial else 64)
        for name in names:
            if name.startswith(f"s-ui-lite_{version}-1_") and name.endswith(".ipk"):
                target = name[len(f"s-ui-lite_{version}-1_"):-len(".ipk")]
                (self.assets / name).write_bytes(make_valid_ipk(version, target))
            else:
                (self.assets / name).write_bytes(name.encode())
        self.write_manifest()

    def write_manifest(self):
        files = sorted(p for p in self.assets.iterdir() if p.name != "SHA256SUMS")
        self.args.manifest.write_text("".join(f"{manifest.sha256(p)}  {p.name}\n" for p in files))

    def reject(self, reason):
        with self.assertRaisesRegex(ValueError, reason):
            manifest.verify(self.args)

    def test_complete(self):
        self.populate()
        with patch.object(manifest, "verify_apk") as verify:
            self.assertEqual(manifest.verify(self.args), 64)
            verify.assert_called_once_with(self.assets / "1s-ui-monitor-android.apk", "1.9.1")
        self.args.android_signed = "false"
        self.reject("release signing")
        self.args.allow_partial_preview = True
        self.reject("only for new previews")

    def test_missing_even_if_omitted_from_checksums(self):
        self.populate()
        full = self.args.manifest.read_text()
        for name in ("1s-ui-monitor-android.apk", "s-ui-lite_1.9.1-1_x86_64.ipk", "1s-ui-linux-arm64.run",
                     "s-ui-agent-monitor-linux-s390x.tar.gz", "1s-ui-1.9.1-full.zip", "s-ui-frontend.tar.gz"):
            with self.subTest(name=name):
                self.args.manifest.write_text("".join(line for line in full.splitlines(True) if name not in line))
                self.reject("Missing assets")

    def test_partial_preview(self):
        self.populate("1.9.1-preview.3", partial=True)
        self.assertEqual(manifest.verify(self.args), 40)
        self.args.allow_partial_preview = False
        self.reject("Missing assets")
        self.args.allow_partial_preview = True
        (self.assets / "1s-ui-1.9.1-preview.3-full.zip").touch()
        self.reject("Unlisted")
        (self.assets / "1s-ui-1.9.1-preview.3-full.zip").write_bytes(b"partial")
        self.write_manifest()
        self.reject("Incomplete preview")

    def test_untrusted_files(self):
        self.populate("1.9.1-preview.3")
        original = self.args.manifest.read_text()
        for name, reason in (("../sui", "Malformed"), ("deploy.sh", "Duplicate"),
                             ("1s-ui-monitor-android.apk", "Unexpected"), ("1s-ui-desktop-1.9.1-macos-universal.zip", "Unexpected")):
            self.args.manifest.write_text(original + "0" * 64 + "  " + name + "\n")
            self.reject(reason)
        self.args.manifest.write_text(original)
        file = self.assets / "deploy.sh"
        file.write_bytes(b"other")
        self.reject("Checksum mismatch")
        file.unlink()
        file.symlink_to(self.args.manifest)
        self.reject("linked file")

    def upload(self):
        assets = [dict(name=p.name, state="uploaded", size=p.stat().st_size, digest="sha256:" + manifest.sha256(p))
                  for p in self.assets.iterdir()]
        self.args.release_json = self.root / "release.json"
        self.args.assets_dir = None

        self.save(assets)
        return assets

    def save(self, entries):
        self.args.release_json.write_text(json.dumps(dict(tag_name=self.args.version, assets=entries)))

    def test_existing_uploads(self):
        self.populate()
        assets = self.upload()
        with patch.object(manifest, "verify_apk"):
            self.assertEqual(manifest.verify(self.args), 64)
        self.save(assets[:-1])
        self.reject("Uploaded files")
        self.save(assets + assets[:1])
        self.reject("Duplicate")
        assets[0]["digest"] = "sha256:" + "0" * 64
        self.save(assets)
        self.reject("Uploaded files")

    def deferred(self):
        self.populate()
        self.apk = self.assets / "1s-ui-monitor-android.apk"
        self.full = self.assets / "1s-ui-1.9.1-full.zip"
        self.offline = self.assets / "1s-ui-1.9.1-offline-no-android.zip"
        self.apk.unlink()
        self.full.unlink()
        self.offline.write_bytes(b"offline")
        self.write_manifest()
        self.args.defer_android = True
        self.args.android_signed = "false"

    def test_deferred(self):
        self.deferred()
        self.assertEqual(manifest.verify(self.args), 63)
        self.args.defer_android = False
        self.reject("Missing assets")
        self.args.defer_android = True
        for version in ("v1.9.2", "v1.9.1-preview.4"):
            self.args.version = version
            self.reject("only for v1.9.1")
        self.args.version = "v1.9.1"
        for extra in (self.apk, self.full, self.assets / "extra"):
            extra.write_bytes(b"extra")
            self.write_manifest()
            self.reject("Unexpected assets")
            extra.unlink()
        self.write_manifest()
        self.offline.write_bytes(b"changed")
        self.reject("Checksum mismatch")
        self.offline.unlink()
        self.write_manifest()
        self.reject("Missing assets")

    def test_deferred_upload_and_android_completion(self):
        self.deferred()
        entries = self.upload()
        self.assertEqual(manifest.verify(self.args), 63)
        for name in (self.offline.name, "SHA256SUMS"):
            self.save([dict(e, digest="sha256:" + "0" * 64) if e["name"] == name else e for e in entries])
            self.reject("Uploaded files")
        for extra in (self.apk, self.full):
            extra.write_bytes(b"extra")
            self.write_manifest()
            self.upload()
            self.args.defer_android = True
            self.reject("Unexpected assets")
            self.args.defer_android = False
            self.reject("Missing assets")
            extra.unlink()
        self.apk.write_bytes(b"apk")
        self.full.write_bytes(b"full")
        self.write_manifest()
        entries = self.upload()
        with patch.object(manifest, "verify_apk") as verify:
            self.assertEqual(manifest.verify(self.args), 65)
            verify.assert_called_once_with(self.apk, "1.9.1")
        self.save([dict(e, digest="sha256:" + "0" * 64) if e["name"] == self.offline.name else e for e in entries])
        self.reject("Uploaded files")

    def test_ipk_format_rejects_ar_and_malformed(self):
        self.populate()
        ipk = self.assets / "s-ui-lite_1.9.1-1_aarch64_cortex-a53.ipk"
        # Old ar-format IPK must be rejected.
        ipk.write_bytes(b"!<arch>\ndebian-binary   0           0     0     100644  4         `\n2.0\n")
        self.write_manifest()
        with patch.object(manifest, "verify_apk"):
            self.reject("Unsupported ar-format IPK")

        # Mismatched architecture in control metadata must be rejected.
        ipk.write_bytes(make_valid_ipk("1.9.1", "x86_64"))
        self.write_manifest()
        with patch.object(manifest, "verify_apk"):
            self.reject("Wrong IPK Architecture")

        # Mismatched version in control metadata must be rejected.
        ipk.write_bytes(make_valid_ipk("1.9.0", "aarch64_cortex-a53"))
        self.write_manifest()
        with patch.object(manifest, "verify_apk"):
            self.reject("Wrong IPK Version")

        # Valid gzip tar IPK without ./ prefix also passes.
        ipk.write_bytes(make_valid_ipk("1.9.1", "aarch64_cortex-a53", prefix=""))
        self.write_manifest()
        with patch.object(manifest, "verify_apk"):
            self.assertEqual(manifest.verify(self.args), 64)

    def test_apk_identity_and_signing(self):
        apk = self.assets / "1s-ui-monitor-android.apk"
        with patch("subprocess.check_output", return_value="Signer #1 certificate DN: CN=Android Debug"):
            with self.assertRaisesRegex(ValueError, "Debug-signed"):
                manifest.verify_apk(apk, "1.9.1")
        with patch("subprocess.check_output", side_effect=["OK", "package: name='com.onesui.monitor.preview' versionName='1.9.1'"]):
            with self.assertRaisesRegex(ValueError, "Wrong Android package"):
                manifest.verify_apk(apk, "1.9.1")


if __name__ == "__main__":
    unittest.main()
