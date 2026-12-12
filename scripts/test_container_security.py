"""Exercise real tar inventory and vulnerability policy failure modes."""

import copy
import hashlib
import importlib.util
import io
import json
import os
import pathlib
import shutil
import struct
import subprocess
import tarfile
import tempfile
import unittest

spec = importlib.util.spec_from_file_location("container_security", pathlib.Path(__file__).with_name("container-security-check.py"))
security = importlib.util.module_from_spec(spec)
spec.loader.exec_module(security)


def elf(segment_type=1, bits=64, endian="<"):
    data = bytearray(128)
    data[:7] = b"\x7fELF" + bytes([2 if bits == 64 else 1, 1 if endian == "<" else 2, 1])
    struct.pack_into(endian + ("Q" if bits == 64 else "I"), data, 32 if bits == 64 else 28, 64)
    struct.pack_into(endian + "HH", data, 54 if bits == 64 else 42, 56 if bits == 64 else 32, 1)
    struct.pack_into(endian + "I", data, 64, segment_type)
    return bytes(data)


class InventoryTests(unittest.TestCase):
    def setUp(self):
        self.config = {
            "User": "10001:10001", "Cmd": ["/app/sovereign-api"],
            "Healthcheck": {"Test": ["CMD", "/app/sovereign-api", "healthcheck"]},
        }
        self.files = {
            "app/sovereign-api": elf(),
            "etc/ssl/certs/ca-certificates.crt": b"-----BEGIN CERTIFICATE-----\ntest",
            "usr/share/zoneinfo/Etc/UTC": b"TZif2",
        }

    def check(self, extra=None):
        buffer = io.BytesIO()
        with tarfile.open(fileobj=buffer, mode="w") as archive:
            for name, data in self.files.items():
                info = tarfile.TarInfo(name)
                info.size = len(data)
                info.mode = 0o755 if name == "app/sovereign-api" else 0o644
                archive.addfile(info, io.BytesIO(data))
            tmp = tarfile.TarInfo("tmp")
            tmp.type = tarfile.DIRTYPE
            tmp.mode = 0o1777
            archive.addfile(tmp)
            if extra is not None:
                for member in extra if isinstance(extra, list) else [extra]:
                    archive.addfile(member)
        buffer.seek(0)
        with tarfile.open(fileobj=buffer) as archive:
            return security.check_inventory(self.config, archive)

    def test_minimal_static_runtime_passes(self):
        self.assertEqual(self.check()["status"], "passed")

    def test_root_and_shell_healthchecks_fail(self):
        for config in ({"User": "root"}, {"Healthcheck": {"Test": ["CMD-SHELL", "wget localhost"]}}):
            with self.subTest(config=config):
                saved = copy.deepcopy(self.config)
                self.config.update(config)
                with self.assertRaises(ValueError):
                    self.check()
                self.config = saved

    def test_reported_components_and_package_database_fail(self):
        for name in ("usr/bin/wget", "bin/busybox", "bin/busybox-binsh", "usr/bin/ssl_client",
                     "lib/libz.so.1", "bin/sh", "lib/apk/db/installed"):
            with self.subTest(name=name):
                self.files[name] = b"present"
                with self.assertRaises(ValueError):
                    self.check()
                del self.files[name]

    def test_dynamic_binary_and_dynamic_library_fail_for_all_elf_formats(self):
        for bits in (32, 64):
            for endian in ("<", ">"):
                for segment in (2, 3):
                    with self.subTest(bits=bits, endian=endian, segment=segment):
                        self.files["app/sovereign-api"] = elf(segment, bits, endian)
                        with self.assertRaisesRegex(ValueError, "Dynamic ELF"):
                            self.check()

    def test_extra_static_executable_fails(self):
        self.files["usr/bin/extra"] = elf()
        with self.assertRaisesRegex(ValueError, "Expected only"):
            self.check()

    def test_missing_runtime_data_fails(self):
        for name in ("etc/ssl/certs/ca-certificates.crt", "usr/share/zoneinfo/Etc/UTC"):
            with self.subTest(name=name):
                data = self.files.pop(name)
                with self.assertRaisesRegex(ValueError, "Required runtime data"):
                    self.check()
                self.files[name] = data

    def test_timezone_symlinks_and_hardlinks_resolve_inside_archive(self):
        name = "usr/share/zoneinfo/Etc/UTC"
        data = self.files.pop(name)
        self.files["usr/share/zoneinfo/UTC"] = data
        for kind, target in ((tarfile.LNKTYPE, "usr/share/zoneinfo/UTC"),
                             (tarfile.SYMTYPE, "../UTC"),
                             (tarfile.SYMTYPE, "/usr/share/zoneinfo/UTC")):
            with self.subTest(kind=kind, target=target):
                link = tarfile.TarInfo(name)
                link.type = kind
                link.linkname = target
                self.assertEqual(self.check(link)["status"], "passed")

    def test_chained_timezone_links_validate_target_contents(self):
        name = "usr/share/zoneinfo/Etc/UTC"
        data = self.files.pop(name)
        self.files["usr/share/zoneinfo/Zulu"] = data
        links = []
        for source, target, kind in ((name, "../UTC", tarfile.SYMTYPE),
                                     ("usr/share/zoneinfo/UTC", "usr/share/zoneinfo/Zulu", tarfile.LNKTYPE)):
            link = tarfile.TarInfo(source)
            link.type = kind
            link.linkname = target
            links.append(link)
        self.assertEqual(self.check(links)["status"], "passed")
        self.files["usr/share/zoneinfo/Zulu"] = b"invalid timezone data"
        with self.assertRaisesRegex(ValueError, "Required runtime data is invalid"):
            self.check(links)

    def test_timezone_link_escape_cycle_and_missing_target_fail(self):
        name = "usr/share/zoneinfo/Etc/UTC"
        self.files.pop(name)
        for target, message in (("../../../../../etc/passwd", "escapes archive root"),
                                ("UTC", "link cycle"),
                                ("../Missing", "Required runtime data is missing")):
            with self.subTest(target=target):
                link = tarfile.TarInfo(name)
                link.type = tarfile.SYMTYPE
                link.linkname = target
                with self.assertRaisesRegex(ValueError, message):
                    self.check(link)

    def test_tmp_permissions_remain_required(self):
        tmp = tarfile.TarInfo("tmp")
        tmp.type = tarfile.DIRTYPE
        tmp.mode = 0o755
        # Test the permission check with a single temporary-directory member.
        buffer = io.BytesIO()
        with tarfile.open(fileobj=buffer, mode="w") as archive:
            for name, data in self.files.items():
                info = tarfile.TarInfo(name)
                info.size = len(data)
                info.mode = 0o755
                archive.addfile(info, io.BytesIO(data))
            archive.addfile(tmp)
        buffer.seek(0)
        with tarfile.open(fileobj=buffer) as archive:
            with self.assertRaisesRegex(ValueError, "sticky world-writable"):
                security.check_inventory(self.config, archive)

    def test_renamed_symlink_to_busybox_fails(self):
        link = tarfile.TarInfo("bin/probe")
        link.type = tarfile.SYMTYPE
        link.linkname = "/bin/busybox"
        with self.assertRaisesRegex(ValueError, "symlink target"):
            self.check(link)

    def test_malformed_elf_fails(self):
        for value in (b"\x7fELF", elf()[:64]):
            with self.subTest(size=len(value)):
                self.files["app/sovereign-api"] = value
                with self.assertRaisesRegex(ValueError, "Truncated ELF"):
                    self.check()


class DatabaseInventoryTests(unittest.TestCase):
    def check(self, omit=None, corrupt=None, mode=0o644, **override):
        config = {"Entrypoint": ["bash", "/opt/sc-db/entrypoint.sh"], "Cmd": ["postgres"],
                  "Healthcheck": {"Test": ["CMD", "bash", "/opt/sc-db/check.sh"]}, **override}
        buf = io.BytesIO()
        with tarfile.open(fileobj=buf, mode="w") as archive:
            for name in ("entrypoint.sh", "check.sh", "reconcile.sh"):
                if name == omit:
                    continue
                src = pathlib.Path(__file__).resolve().parents[1] / "docker/db" / name
                content = b"stale" if name == corrupt else src.read_bytes()
                info = tarfile.TarInfo("opt/sc-db/" + name)
                info.size, info.mode = len(content), mode
                archive.addfile(info, io.BytesIO(content))
        buf.seek(0)
        with tarfile.open(fileobj=buf) as archive:
            return security.check_database_inventory(config, archive)

    def test_database_requires_release_scripts_and_native_defaults(self):
        self.assertEqual(len(self.check()["scripts"]), 3)
        for bad in ({"omit": "entrypoint.sh"}, {"omit": "check.sh"}, {"omit": "reconcile.sh"},
                    {"corrupt": "reconcile.sh"}, {"mode": 0o666}, {"Entrypoint": []},
                    {"Healthcheck": {}}, {"Cmd": ["other"]}):
            with self.subTest(bad=bad), self.assertRaises(ValueError):
                self.check(**bad)


class SavedConfigTests(unittest.TestCase):
    config = b'{"architecture":"amd64","os":"linux"}\n'
    digest = hashlib.sha256(config).hexdigest()

    def check(self, files):
        data = io.BytesIO()
        with tarfile.open(fileobj=data, mode="w") as archive:
            for name, content in files.items():
                info = tarfile.TarInfo(name)
                info.size = len(content)
                archive.addfile(info, io.BytesIO(content))
        data.seek(0)
        with tarfile.open(fileobj=data) as archive:
            return security.saved_config_digest(archive)

    def test_docker_save_hashes_raw_config_in_both_layouts(self):
        for name in (self.digest + ".json", "blobs/sha256/" + self.digest):
            with self.subTest(name=name):
                manifest = json.dumps([{"Config": name}]).encode()
                self.assertEqual(self.check({"manifest.json": manifest, name: self.config}), "sha256:" + self.digest)
                with self.assertRaisesRegex(ValueError, "digest mismatch"):
                    self.check({"manifest.json": manifest, name: self.config.rstrip()})

    def test_oci_index_verifies_manifest_and_configuration(self):
        manifest = json.dumps({"config": {"digest": "sha256:" + self.digest}}).encode()
        digest = hashlib.sha256(manifest).hexdigest()
        files = {"index.json": json.dumps({"manifests": [{"digest": "sha256:" + digest}]}).encode(),
                 "blobs/sha256/" + digest: manifest, "blobs/sha256/" + self.digest: self.config}
        self.assertEqual(self.check(files), "sha256:" + self.digest)
        for name in ("blobs/sha256/" + digest, "blobs/sha256/" + self.digest):
            with self.subTest(name=name), self.assertRaisesRegex(ValueError, "digest mismatch"):
                self.check({**files, name: b"{}"})

    def test_ambiguous_or_invalid_metadata_fails(self):
        for manifest in ([], [{}, {}], [{"Config": "../outside"}], [{"Config": self.digest + ".json"}]):
            with self.subTest(manifest=manifest), self.assertRaises(ValueError):
                self.check({"manifest.json": json.dumps(manifest).encode()})


class VulnerabilityTests(unittest.TestCase):
    def report(self, vulnerabilities):
        return {"SchemaVersion": 2, "ArtifactType": "container_image", "ArtifactName": "test:latest",
                "Results": [{"Type": "gobinary", "Target": "app/sovereign-api", "Vulnerabilities": vulnerabilities}]}

    def test_database_requires_os_scan_with_the_same_rejection_policy(self):
        report = self.report([])
        with self.assertRaises(ValueError):
            security.check_vulnerabilities(report, database=True)
        report["Results"][0]["Type"] = "alpine"
        self.assertEqual(security.check_vulnerabilities(report, database=True)["status"], "passed")
        with self.assertRaises(ValueError):
            security.check_vulnerabilities(report)
        report["Results"][0]["Vulnerabilities"] = [{"VulnerabilityID": "test", "Severity": "HIGH"}]
        with self.assertRaises(ValueError):
            security.check_vulnerabilities(report, database=True)

    def test_clean_go_scan_passes(self):
        self.assertEqual(security.check_vulnerabilities(self.report([]))["status"], "passed")

    def test_every_reported_cve_blocks_even_without_fix_or_severity(self):
        for cve in security.REPORTED_CVES:
            with self.subTest(cve=cve):
                with self.assertRaisesRegex(ValueError, cve):
                    security.check_vulnerabilities(self.report([{"VulnerabilityID": cve, "Severity": "MEDIUM"}]))

    def test_general_high_and_critical_findings_block_even_without_fix(self):
        for severity in ("HIGH", "CRITICAL"):
            with self.subTest(severity=severity):
                with self.assertRaisesRegex(ValueError, "CVE-2099-0001"):
                    security.check_vulnerabilities(self.report([{"VulnerabilityID": "CVE-2099-0001", "Severity": severity}]))

    def test_unrelated_medium_does_not_expand_release_policy(self):
        self.assertEqual(security.check_vulnerabilities(self.report([
            {"VulnerabilityID": "CVE-2099-0001", "Severity": "MEDIUM"},
        ]))["status"], "passed")

    def test_missing_analysis_and_wrong_schema_fail_closed(self):
        for report in ({}, {"SchemaVersion": 2, "ArtifactType": "container_image", "Results": []},
                       {"SchemaVersion": 2, "ArtifactType": "filesystem", "Results": [{"Type": "gobinary"}]}):
            with self.subTest(report=report):
                with self.assertRaises(ValueError):
                    security.check_vulnerabilities(report)


@unittest.skipUnless(shutil.which("jq"), "The publication workflow requires jq")
class PublicationWorkflowTests(unittest.TestCase):
    config_digest = "sha256:" + "a" * 64
    manifest_id = "sha256:" + "b" * 64
    docker_manifest = "application/vnd.docker.distribution.manifest.v2+json"
    oci_manifest = "application/vnd.oci.image.manifest.v1+json"

    def run_publication(self, local_id=None, remote_id=None, registry_digest=None, classic=False,
                        media_type=oci_manifest, changed_tag=None, missing_config=False,
                        existing=None, event="push", probe_error=None, kind="combined"):
        repo = pathlib.Path(__file__).resolve().parents[1]
        workflow = (repo / ".github/workflows/publish-ghcr.yml").read_text()
        prefix = "db-" if kind == "database" else ""
        script = repo / "scripts/publish-image.sh"
        self.assertIn(f"run: bash scripts/publish-image.sh {kind}", workflow)
        validated_id = self.config_digest if classic else self.manifest_id
        manifest = json.dumps({"schemaVersion": 2, "mediaType": media_type,
                               "config": {"digest": remote_id or self.config_digest},
                               "layers": [{"digest": "sha256:" + "e" * 64}]})
        expected_digest = "sha256:" + hashlib.sha256(manifest.encode()).hexdigest()
        with tempfile.TemporaryDirectory(prefix="sc-publication-test-") as directory:
            root = pathlib.Path(directory)
            evidence = root / "container-security"
            evidence.mkdir()
            inventory = {"image_id": validated_id}
            if not missing_config:
                inventory["config_digest"] = self.config_digest
            (evidence / f"{kind}-inventory.json").write_text(json.dumps(inventory))
            (root / "docker-calls").touch()
            docker = root / "docker"
            docker.write_text("""#!/usr/bin/env python3
import json
import os
import sys
args = sys.argv[1:]
with open(os.environ["MOCK_DOCKER_LOG"], "a") as log:
    log.write(json.dumps(args) + "\\n")
if args[:2] == ["image", "inspect"]:
    print(os.environ["MOCK_LOCAL_ID"])
elif args[:3] == ["buildx", "imagetools", "inspect"]:
    if args[-1] == "--raw":
        sys.stdout.write(os.environ["MOCK_MANIFEST"])
    else:
        if args[3] in {os.environ["IMAGE"] + ":" + t for t in ("01.06.06", "sha-abc123", "db-01.06.06", "db-sha-abc123")}:
            tag = args[3].split(":")[-1]
            created = [json.loads(line) for line in open(os.environ["MOCK_DOCKER_LOG"])]
            if not any("create" in a and args[3] in a for a in created):
                if os.environ["MOCK_PROBE_ERROR"]:
                    sys.exit(os.environ["MOCK_PROBE_ERROR"])
                existing = json.loads(os.environ["MOCK_EXISTING"])
                if tag not in existing:
                    sys.exit("ERROR: " + args[3] + ": not found")
                print(json.dumps({"digest": existing[tag]}))
                sys.exit(0)
        digest = os.environ["MOCK_REGISTRY_DIGEST"]
        if args[3] == os.environ["MOCK_CHANGED_TAG"]:
            digest = "sha256:" + "d" * 64
        print(json.dumps({"digest": digest}))
elif args[0] == "push":
    # Docker quiet mode prints the image reference, not the manifest digest.
    print(args[-1])
elif args[:3] != ["buildx", "imagetools", "create"]:
    sys.exit("Unexpected Docker command: " + repr(args))
""")
            docker.chmod(0o755)
            env = os.environ.copy()
            env.update({
                "PATH": str(root) + os.pathsep + env["PATH"],
                "IMAGE": "ghcr.io/example/sovereign-conquest",
                "VERSION": "01.06.06", "SHORT_SHA": "abc123",
                "GITHUB_RUN_ID": "1234", "GITHUB_RUN_ATTEMPT": "2", "GITHUB_EVENT_NAME": event,
                "MOCK_EXISTING": json.dumps(existing or {}), "MOCK_PROBE_ERROR": probe_error or "",
                "GITHUB_OUTPUT": str(root / "github-output"),
                "MOCK_DOCKER_LOG": str(root / "docker-calls"),
                "MOCK_LOCAL_ID": local_id or validated_id,
                "MOCK_MANIFEST": manifest,
                "MOCK_CHANGED_TAG": changed_tag or "",
                "MOCK_REGISTRY_DIGEST": registry_digest or expected_digest,
            })
            process = subprocess.run(["bash", str(script), kind], cwd=root, env=env, text=True, capture_output=True)
            calls = [json.loads(line) for line in (root / "docker-calls").read_text().splitlines()]
            outputs = (root / "github-output").read_text() if (root / "github-output").exists() else ""
            published = (evidence / f"{prefix}published-digest.txt").read_text() if (evidence / f"{prefix}published-digest.txt").exists() else ""
            return process, calls, outputs, published

    def test_push_reference_output_is_ignored_and_registry_digest_is_published(self):
        image = "ghcr.io/example/sovereign-conquest"
        for classic, kind in ((True, self.docker_manifest), (False, self.oci_manifest)):
            with self.subTest(classic=classic):
                process, calls, outputs, published = self.run_publication(classic=classic, media_type=kind)
                self.assertEqual(process.returncode, 0, process.stderr)
                raw_index = next(index for index, call in enumerate(calls) if call[-1] == "--raw")
                ref = calls[raw_index][3]
                self.assertTrue(ref.startswith(image + "@sha256:"))
                self.assertEqual(outputs, f"digest={ref.split('@')[1]}\n")
                self.assertEqual(published, ref + "\n")
                self.assertEqual([call[-1] for call in calls if call[0] == "push"], [image + ":sha-abc123-1234-2"])
                for offset, tag in ((3, "sha-abc123"), (5, "01.06.06"), (7, "main")):
                    self.assertEqual(calls[raw_index + offset], [
                        "buildx", "imagetools", "create", "--prefer-index=false", "--tag", image + ":" + tag, ref])
                    self.assertEqual(calls[raw_index + offset + 1][:4], [
                        "buildx", "imagetools", "inspect", image + ":" + tag])

    def test_db_release_aliases_use_only_the_database_namespace(self):
        image = "ghcr.io/example/sovereign-conquest:"
        process, calls, outputs, published = self.run_publication(kind="database")
        self.assertEqual(process.returncode, 0, process.stderr)
        self.assertEqual([c[-1] for c in calls if c[0] == "push"], [image + "db-sha-abc123-1234-2"])
        self.assertEqual([c[-2] for c in calls if "create" in c],
                         [image + tag for tag in ("db-sha-abc123", "db-01.06.06", "db-main")])
        self.assertEqual(outputs, "digest=" + published.split("@")[1])
        process, calls, _, _ = self.run_publication(kind="database", event="schedule")
        self.assertEqual(process.returncode, 0, process.stderr)
        self.assertEqual([c[-2] for c in calls if "create" in c], [image + "db-main"])
        process, calls, _, _ = self.run_publication(kind="database", existing={"db-01.06.06": self.manifest_id})
        self.assertNotEqual(process.returncode, 0)
        self.assertFalse(any("create" in c for c in calls))

    def test_immutable_aliases_survive_refresh_and_rebuild(self):
        old = "sha256:" + "d" * 64
        for event, existing in (("push", {"01.06.06": old, "sha-abc123": old}), ("schedule", {})):
            process, calls, _, _ = self.run_publication(event=event, existing=existing)
            self.assertEqual(process.returncode, 0, process.stderr)
            self.assertEqual([call[-2] for call in calls if "create" in call],
                             ["ghcr.io/example/sovereign-conquest:main"])

    def test_conflicts_and_inconclusive_probes_never_move_tags(self):
        old = "sha256:" + "e" * 64
        for args in ({"existing": {"01.06.06": old}}, {"existing": {"sha-abc123": old}},
                     {"existing": {"01.06.06": "invalid"}}, {"probe_error": "ERROR: denied"}):
            process, calls, _, _ = self.run_publication(**args)
            self.assertNotEqual(process.returncode, 0)
            self.assertFalse(any("create" in call for call in calls))

    def test_registry_configuration_mismatch_blocks_release_aliases(self):
        # Matching the Docker 29 local image ID alone must never satisfy this check.
        process, calls, outputs, published = self.run_publication(remote_id=self.manifest_id)
        self.assertNotEqual(process.returncode, 0)
        self.assertIn("does not match", process.stderr)
        self.assertEqual([call[-1] for call in calls if call[0] == "push"],
                         ["ghcr.io/example/sovereign-conquest:sha-abc123-1234-2"])
        self.assertFalse(any("create" in call for call in calls))
        self.assertEqual(outputs + published, "")

    def test_invalid_registry_digest_blocks_release_aliases(self):
        for digest in ("not-a-digest", "sha256:1234", "ghcr.io/example/image:tag", "sha256:" + "c" * 64):
            with self.subTest(digest=digest):
                process, calls, outputs, published = self.run_publication(registry_digest=digest)
                self.assertNotEqual(process.returncode, 0)
                self.assertEqual([call[-1] for call in calls if call[0] == "push"],
                                 ["ghcr.io/example/sovereign-conquest:sha-abc123-1234-2"])
                self.assertFalse(any("create" in call for call in calls))
                self.assertEqual(outputs + published, "")

    def test_changed_local_image_blocks_every_push(self):
        process, calls, outputs, published = self.run_publication(local_id="sha256:" + "d" * 64)
        self.assertNotEqual(process.returncode, 0)
        self.assertFalse(any(call[0] in {"tag", "push"} or "create" in call for call in calls))
        self.assertEqual(outputs + published, "")

    def test_missing_configuration_blocks_every_push(self):
        process, calls, outputs, published = self.run_publication(missing_config=True)
        self.assertNotEqual(process.returncode, 0)
        self.assertFalse(calls)
        self.assertEqual(outputs + published, "")

    def test_index_instead_of_single_manifest_blocks_promotion(self):
        process, calls, outputs, published = self.run_publication(media_type="application/vnd.oci.image.index.v1+json")
        self.assertNotEqual(process.returncode, 0)
        self.assertFalse(any("create" in call for call in calls))
        self.assertEqual(outputs + published, "")

    def test_tag_mismatch_stops_before_next_tag_or_attestation(self):
        for tag, count in (("sha-abc123", 1), ("01.06.06", 2), ("main", 3)):
            with self.subTest(tag=tag):
                process, calls, outputs, published = self.run_publication(
                    changed_tag="ghcr.io/example/sovereign-conquest:" + tag)
                self.assertNotEqual(process.returncode, 0)
                self.assertIn("does not match", process.stderr)
                self.assertEqual(sum("create" in call for call in calls), count)
                self.assertEqual(outputs + published, "")


if __name__ == "__main__":
    unittest.main()
