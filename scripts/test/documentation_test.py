#!/usr/bin/env python3
# Purpose: Verify documentation checks distinguish broken references from examples and external links.
# Pattern: Temporary repository contract tests.
# Usage: python3 -B -m unittest discover -s scripts/test -p '*_test.py' -v.
# Related: scripts/test/documentation.py, docs/development.md.
import tempfile
from pathlib import Path
import unittest

import documentation


class DocumentationTests(unittest.TestCase):
    def inspect(self, files):
        with tempfile.TemporaryDirectory(prefix="meca-documentation-") as directory:
            root = Path(directory)
            for name, body in files.items():
                target = root / name
                target.parent.mkdir(parents=True, exist_ok=True)
                target.write_text(body, encoding="utf-8")
            return documentation.check_documents(root, files)

    def test_resolves_documents_and_skips_examples_and_remote_urls(self):
        _, _, errors = self.inspect({
            "docs/README.md": "[start](guide.md#usage) [web](https://example.org)\n"
                              "```md\n[example](missing.md)\n```\n",
            "docs/guide.md": "# Usage\n[back](README.md)\n",
        })
        self.assertEqual(errors, [])

    def test_reports_broken_links_and_repository_escapes(self):
        _, _, errors = self.inspect({
            "README.md": "![image](missing.svg)\n[anchor](guide.md#gone)\n"
                         "[outside](../private.md)\n[case](Guide.md)\n",
            "guide.md": "# Present\n",
        })
        self.assertEqual(len(errors), 4)


if __name__ == "__main__":
    unittest.main()
