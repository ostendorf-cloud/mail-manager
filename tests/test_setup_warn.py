# SPDX-License-Identifier: Elastic-2.0
"""Tests of scripts/setup_warn.py."""

import sys
import unittest
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent.parent / "scripts"))

import setup_warn  # noqa: E402


class Warning(unittest.TestCase):
    def test_true_gives_no_warning(self):
        self.assertIsNone(setup_warn.warning_for("true"))
        self.assertIsNone(setup_warn.warning_for("True"))

    def test_anything_else_gives_the_warning(self):
        for value in ("", "false", "1"):
            self.assertEqual(setup_warn.warning_for(value), setup_warn.WARNING)

    def test_an_argument_is_wrong_usage(self):
        self.assertEqual(setup_warn.main(["x"]), 2)


if __name__ == "__main__":
    unittest.main()
