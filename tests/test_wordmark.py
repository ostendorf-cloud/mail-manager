# SPDX-License-Identifier: Elastic-2.0
"""Tests of the wordmark generator."""

import sys
import tempfile
import unittest
from pathlib import Path
from xml.etree import ElementTree

ROOT = Path(__file__).resolve().parent.parent
sys.path.insert(0, str(ROOT / "scripts"))

import wordmark  # noqa: E402

SVG = "{http://www.w3.org/2000/svg}"


class WordmarkTest(unittest.TestCase):
    def test_is_valid_xml_with_fixed_height_and_name(self):
        root = ElementTree.fromstring(wordmark.wordmark("windkraft", "#00656e"))
        self.assertEqual(root.get("height"), str(wordmark.HEIGHT))
        self.assertEqual(root.get("aria-label"), "windkraft")
        self.assertEqual(root.find(f"{SVG}text").text, "windkraft")

    def test_uses_the_accent_color(self):
        text = ElementTree.fromstring(wordmark.wordmark("ui", "#5ecbcb")).find(f"{SVG}text")
        self.assertEqual(text.get("fill"), "#5ecbcb")

    def test_width_grows_with_the_name(self):
        short = int(ElementTree.fromstring(wordmark.wordmark("ui", "#00656e")).get("width"))
        long = int(ElementTree.fromstring(wordmark.wordmark("windkraft", "#00656e")).get("width"))
        self.assertGreater(long, short)

    def test_escapes_the_name(self):
        root = ElementTree.fromstring(wordmark.wordmark('a<b&"c', "#00656e"))
        self.assertEqual(root.find(f"{SVG}text").text, 'a<b&"c')

    def test_rejects_a_bad_color_and_an_empty_name(self):
        with self.assertRaises(ValueError):
            wordmark.wordmark("ui", "teal")
        with self.assertRaises(ValueError):
            wordmark.wordmark(" ", "#00656e")

    def test_writes_both_files(self):
        with tempfile.TemporaryDirectory() as directory:
            files = wordmark.write("ui", Path(directory) / "assets")
            self.assertEqual([file.name for file in files], ["wordmark.svg", "wordmark-dark.svg"])
            light = ElementTree.parse(files[0]).getroot().find(f"{SVG}text").get("fill")
            dark = ElementTree.parse(files[1]).getroot().find(f"{SVG}text").get("fill")
            self.assertEqual((light, dark), (wordmark.ACCENT, wordmark.ACCENT_DARK))

    def test_main_reports_an_error(self):
        self.assertEqual(wordmark.main(["wordmark", "ui", "--accent", "red"]), 1)


if __name__ == "__main__":
    unittest.main()
