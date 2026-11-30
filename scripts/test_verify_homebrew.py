"""Exercise the formula harness against modern and legacy Homebrew loaders."""

import os
from pathlib import Path
import shutil
import subprocess
import tempfile
import unittest


FORMULARY = r'''
require "pathname"
require "fileutils"

class FixtureFormula
  attr_accessor :build
  def options
    []
  end
  def fetch
    @fetched = true
  end
  def install
    raise "formula was not fetched" unless @fetched
    (prefix/"bin/kubebao").write("fixture executable")
  end
  def test
    raise "formula was not installed" unless (prefix/"bin/kubebao").read == "fixture executable"
  end
end

module Formulary
  def self.factory(path)
    puts "legacy factory"
    raise "factory no longer accepts paths" unless ENV.fetch("FIXTURE_LOADER") == "legacy"
    FixtureFormula.new
  end

  unless ENV.fetch("FIXTURE_LOADER") == "legacy"
    def self.from_tap_path(path)
      puts "registered tap loader"
      raise "registered tap rejected" if ENV.fetch("FIXTURE_LOADER") == "reject"
      raise "expected an existing tap formula" unless path.is_a?(Pathname) && path.file? && path.to_s.include?("/Taps/")
      FixtureFormula.new
    end
  end
end

def Pathname.activate_extensions!
end
'''


@unittest.skipUnless(shutil.which("ruby"), "Ruby is required for the Homebrew loader contract tests")
class HomebrewLoaderTests(unittest.TestCase):
    def run_harness(self, loader):
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            library = root / "library"
            (library / "extend").mkdir(parents=True)
            (library / "formulary.rb").write_text(FORMULARY)
            (library / "extend/ENV.rb").write_text(
                "def ENV.activate_extensions!(**options); end\n"
                "def ENV.prepend_path(name, value); end\n"
            )
            (library / "build_options.rb").write_text(
                "class Options; end\nclass BuildOptions; def initialize(*args); end; end\n"
            )
            formula = root / "Taps/fixture-owner/homebrew-fixture/Formula/kubebao.rb"
            formula.parent.mkdir(parents=True)
            formula.write_text("# Existing registered fixture formula\n")
            source = root / "source"
            source.mkdir()
            return subprocess.run(
                [shutil.which("ruby"), "-I", str(library),
                 str(Path(__file__).with_name("verify_homebrew.rb")), str(formula),
                 str(source), str(root / "prefix"), str(root / "test"), str(root / "go/bin")],
                env={**os.environ, "FIXTURE_LOADER": loader}, text=True, capture_output=True,
                timeout=10,
            )

    def test_modern_loader_builds_and_tests_the_registered_formula(self):
        result = self.run_harness("modern")
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertIn("registered tap loader", result.stdout)
        self.assertNotIn("legacy factory", result.stdout)
        self.assertIn("Generated Homebrew formula build and functional tests passed", result.stdout)

    def test_legacy_homebrew_keeps_its_existing_loader(self):
        result = self.run_harness("legacy")
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertIn("legacy factory", result.stdout)
        self.assertIn("Generated Homebrew formula build and functional tests passed", result.stdout)

    def test_modern_rejection_does_not_fall_back_to_the_legacy_loader(self):
        result = self.run_harness("reject")
        self.assertNotEqual(result.returncode, 0)
        self.assertIn("registered tap rejected", result.stderr)
        self.assertNotIn("legacy factory", result.stdout)


if __name__ == "__main__":
    unittest.main()
