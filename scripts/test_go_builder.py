"""Regression coverage for coordinated Docker and GitHub Actions upgrades."""

import tempfile
import unittest
from pathlib import Path

from go_builder import ROOT, builder_version


class GoBuilderTests(unittest.TestCase):
    def check_builders(self, first, second, database=None):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            (root / "server").mkdir()
            (root / "docker/db").mkdir(parents=True)
            for path, tag in (("Dockerfile", first), ("server/Dockerfile", second),
                              ("docker/db/Dockerfile", database or first)):
                (root / path).write_text(f"FROM golang:{tag} AS build\nFROM scratch\n")
            return builder_version(root)

    def test_aligned_patches_can_advance(self):
        for version in ("1.27.5", "1.27.10"):
            image = version + "-alpine3.24"
            self.assertEqual(self.check_builders(image, image), version)

    def test_one_sided_updates_fail(self):
        for tag in ("1.27.6-alpine3.24", "1.27.5-alpine3.25"):
            with self.subTest(tag=tag), self.assertRaises(ValueError):
                self.check_builders("1.27.5-alpine3.24", tag)
            with self.subTest(database=tag), self.assertRaises(ValueError):
                self.check_builders("1.27.5-alpine3.24", "1.27.5-alpine3.24", tag)

    def test_older_or_floating_builders_fail(self):
        for tag in ("1.27.1-alpine3.24", "1.27.4-alpine3.24", "1.27-alpine", "latest"):
            with self.subTest(tag=tag), self.assertRaises(ValueError):
                self.check_builders(tag, tag)

    def test_both_workflows_install_the_validated_version(self):
        builder_version(ROOT)
        for name in ("ci.yml", "build-validation.yml"):
            workflow = (ROOT / ".github/workflows" / name).read_text()
            with self.subTest(workflow=name):
                self.assertIn('id: builder\n        run: python3 scripts/go_builder.py >> "$GITHUB_OUTPUT"', workflow)
                self.assertEqual(workflow.count("go-version:"), 1)
                self.assertIn("go-version: ${{ steps.builder.outputs.version }}", workflow)
