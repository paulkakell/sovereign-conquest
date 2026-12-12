"""Ensure network errors fail closed without requesting public DNS or relaxing sums."""
import os
from pathlib import Path
import subprocess
import tempfile
import unittest


class BuildPolicyTests(unittest.TestCase):
    def failed_build(self, **overrides):
        with tempfile.TemporaryDirectory() as d:
            root = Path(d)
            cmd = root / "go"
            cmd.write_text('#!/bin/sh\necho "$*" >> calls\necho "sum.golang.org: temporary failure in name resolution private-token" >&2\nexit 1\n')
            cmd.chmod(0o700)
            env = dict(PATH=d + os.pathsep + os.environ["PATH"], **overrides)
            script = Path(__file__).resolve().parents[1] / "server/scripts/build_api.sh"
            result = subprocess.run(["sh", str(script)], env=env, cwd=root, text=True,
                                    stdout=subprocess.PIPE, stderr=subprocess.STDOUT, timeout=5, check=False)
            self.assertNotEqual(result.returncode, 0)
            self.assertNotIn("private-token", result.stdout)
            return (root / "calls").read_text() if (root / "calls").exists() else ""

    def test_checksum_outage_fails_closed(self):
        self.assertEqual(self.failed_build(GOPROXY="https://private-token@invalid"), "mod download\n")

    def test_disabled_network_verification_fails_before_download(self):
        self.assertEqual(self.failed_build(GOSUMDB="off"), "")

    def test_missing_vendor_tree_never_falls_back_to_network(self):
        self.assertEqual(self.failed_build(SC_USE_VENDOR="1"), "")
