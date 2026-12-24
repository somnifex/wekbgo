import unittest

from docreader.parser.base_parser import BaseParser
from docreader.parser.registry import ParserEngineRegistry


class ParserEngineSelectionTests(unittest.TestCase):
    def setUp(self):
        self.registry = ParserEngineRegistry()
        self.registry.register("builtin", {"md": BaseParser})
        self.registry.register("specific", {})

    def test_explicit_unknown_engine_does_not_silently_use_builtin(self):
        with self.assertRaisesRegex(ValueError, "Unknown parser engine 'removed'"):
            self.registry.get_parser_class("removed", "md")

    def test_empty_engine_keeps_builtin_selection(self):
        self.assertIs(self.registry.get_parser_class("", "md"), BaseParser)

    def test_registered_engine_keeps_file_type_fallback(self):
        self.assertIs(
            self.registry.get_parser_class("specific", "md"), BaseParser
        )
