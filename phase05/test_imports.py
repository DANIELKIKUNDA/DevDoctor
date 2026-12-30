import tempfile
import unittest
from pathlib import Path
from imports import MAX_BYTES, audit


class Pilot(unittest.TestCase):
    def setUp(self):
        temp = tempfile.TemporaryDirectory()
        self.addCleanup(temp.cleanup)
        self.root = Path(temp.name)

    def sample(self, name, source):
        path = self.root / name
        path.write_bytes(source if isinstance(source, bytes) else source.encode())
        return path

    def check(self, name, source, expected, targets=()):
        report = audit([self.sample(name, source)], "infra")
        self.assertEqual(report["exit"], expected, report)
        self.assertEqual([i["target"] for i in report["files"][0]["imports"]], list(targets))
        return report

    def test_qualified_names(self):
        self.check("X.java", "class X { app.infra.Db d; }", 14)
        self.check("X.php", r"<?php new \App\Infra\Db();", 14)
        self.check("X.cs", "class X { App.Infra.Db d; }", 14)

    def test_clean_members(self):
        self.check("X.java", "class X {int x,amount; void m(X f){this.x=f.amount;System.out.println(this.x);}}", 0)
        self.check("X.cs", "class X {int x,amount; void M(X f){this.x=f.amount;System.Console.WriteLine(this.x);}}", 0)

    def test_java_static(self):
        r = self.check("X.java", "package org;\nimport static org.infra.Db.*;", 10, ["org.infra.Db.*"])
        self.assertEqual(r["files"][0]["imports"][0]["line"], 2)

    def test_java_comment(self):
        self.check("X.java", '/*import infra.X;*/ class X {String s = "import infra.Z;";}', 0)

    def test_java_boundary(self):
        self.check("X.java", "import org.infrared.X;", 0, ["org.infrared.X"])

    def test_php_group(self):
        self.check("X.php", r"<?php use App\Infra\{Db as D, Sub\Fee};", 10,
                   [r"App\Infra\Db", r"App\Infra\Sub\Fee"])

    def test_php_multi(self):
        self.check("X.php", r"<?php use A\B, Infra\Repo as R;", 10, [r"A\B", r"Infra\Repo"])

    def test_php_include(self):
        self.check("X.php", "<?php require_once $file;", 14)

    def test_php_text(self):
        self.check("X.php", "use Infra;", 14)

    def test_php_alias(self):
        self.check("X.php", r"<?php use App\Domain as Infra;", 0, [r"App\Domain"])

    def test_cs_global(self):
        self.check("X.cs", "global using D = global::Org.Infra.Db;", 10, ["Org.Infra.Db"])

    def test_cs_static(self):
        self.check("X.cs", "namespace A { using static App.Infra.Db; }", 10, ["App.Infra.Db"])

    def test_cs_comment(self):
        self.check("X.cs", "// using Infra;\nusing System;", 0, ["System"])

    def test_dart_conditional(self):
        self.check("X.dart", "import 'a.dart' if (dart.library.io) 'package:app/infra/io.dart';",
                   10, ["a.dart", "package:app/infra/io.dart"])

    def test_dart_parts(self):
        self.check("X.dart", "export 'x.dart'; part 'infra/data.dart';", 10, ["x.dart", "infra/data.dart"])

    def test_dart_comment(self):
        self.check("X.dart", "// import 'infra/x';\nimport 'dart:async';", 0, ["dart:async"])

    def test_syntax(self):
        self.check("X.java", "class X {", 14)

    def test_empty(self):
        self.check("X.cs", "", 14)

    def test_invalid_utf8(self):
        self.check("X.java", b"\xff", 14)

    def test_oversize(self):
        self.check("X.dart", b"x" * (MAX_BYTES + 1), 14)

    def test_mixed(self):
        bad = self.sample("X.java", "import infra.Db;")
        other = self.sample("View.vue", "abc")
        r = audit([bad, other], "infra")
        self.assertEqual((r["exit"], r["incomplete"], r["violations"]), (10, True, 1))

    def test_link(self):
        link = self.root / "Link.cs"
        try:
            link.symlink_to(self.sample("Base.cs", "using Infra;"))
        except OSError:
            self.skipTest("symlinks unavailable")
        self.assertEqual(audit([link], "infra")["exit"], 14)

    def test_regression(self):
        for name, good, bad in [
            ("X.java", "import app.Domain;", "import app.Infra;"),
            ("X.php", r"<?php use App\Domain;", r"<?php use App\Infra;"),
            ("X.cs", "using Domain;", "using Infra;"),
            ("X.dart", "import 'domain/a.dart';", "import 'infra/a.dart';"),
        ]:
            with self.subTest(name):
                for source, expected in [(good, 0), (bad, 10), (good, 0), (bad, 10)]:
                    p = self.sample(name, source)
                    self.assertEqual(audit([p], "infra")["exit"], expected)
                    self.assertEqual(p.read_text(), source)


if __name__ == "__main__":
    unittest.main()
