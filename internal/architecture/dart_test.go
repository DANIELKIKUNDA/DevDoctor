package architecture

import (
	"context"
	"github.com/DANIELKIKUNDA/DevDoctor/internal/config"
	"os"
	"path/filepath"
	"testing"
)

func TestDartTrial(t *testing.T) {
	if !dartEnabled() {
		t.Skip("set DEVDOCTOR_DART_PYTHON")
	}
	root := t.TempDir()
	put := func(p, s string) {
		t.Helper()
		file := filepath.Join(root, p)
		if err := os.MkdirAll(filepath.Dir(file), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(s), 0600); err != nil {
			t.Fatal(err)
		}
	}
	put("pubspec.yaml", "name: school\n")
	put("lib/infra/store.dart", "class Store {}")
	put("lib/domain/fee.dart", "class Fee {}")
	policy := config.ArchitecturePolicy{RequireCoverage: true, Groups: map[string]config.ArchitectureGroup{"domain": {Paths: []string{"lib/domain/*.dart"}}, "infra": {Paths: []string{"lib/infra/*.dart"}}}, Rules: map[string]config.ArchitectureRule{"domain": {Deny: []string{"infra"}, DenyCycles: true}}}
	for _, tc := range []struct {
		name, src, code string
		local, platform int
	}{
		{"relative", "import '../infra/store.dart';", "ARCH_DEPENDENCY_FORBIDDEN", 1, 0},
		{"correct", "import 'fee.dart';", "", 1, 0},
		{"package", "import 'package:school/infra/store.dart';", "ARCH_DEPENDENCY_FORBIDDEN", 1, 0},
		{"export", "export '../infra/store.dart';", "ARCH_DEPENDENCY_FORBIDDEN", 1, 0},
		{"part", "part '../infra/store.dart';", "ARCH_DEPENDENCY_FORBIDDEN", 1, 0},
		{"conditional", "import 'fee.dart' if (dart.library.io) '../infra/store.dart';", "ARCH_DEPENDENCY_FORBIDDEN", 2, 0},
		{"sdk", "import 'dart:async'; import 'dart:math';", "", 0, 2},
		{"sdk_unknown", "import 'dart:fake';", "ARCH_DART_INCOMPLETE", 0, 0},
		{"third_party", "import 'package:flutter/widgets.dart';", "ARCH_DART_INCOMPLETE", 0, 0},
		{"wrong_package", "import 'package:other/infra/store.dart';", "ARCH_DART_INCOMPLETE", 0, 0},
		{"outside", "import '../../../store.dart';", "ARCH_DART_INCOMPLETE", 0, 0},
		{"missing", "export 'missing.dart';", "ARCH_DART_INCOMPLETE", 0, 0},
		{"syntax", "class Bad {", "ARCH_DART_INCOMPLETE", 0, 0},
		{"string", "const demo = \"import '../infra/store.dart';\";", "", 0, 0},
		{"comment", "// import '../infra/store.dart';", "", 0, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			put("lib/domain/receipt.dart", "// example\n"+tc.src+"\nclass Receipt {}")
			r, ev, err := TrialWithEvidence(context.Background(), root, policy)
			if err != nil || ev.Files[dartAdapter.id] != 3 || ev.Local != tc.local || ev.Platform != tc.platform {
				t.Fatal(err, ev, r.Findings)
			}
			if tc.code == "" {
				if r.Violations != 0 || r.Inventory.LimitedFiles != 0 {
					t.Fatal(r.Findings)
				}
				return
			}
			if r.Violations != 1 || r.Findings[0].Code != tc.code {
				t.Fatal(r.Findings)
			}
			if tc.code == "ARCH_DEPENDENCY_FORBIDDEN" && r.Findings[0].Line != 2 {
				t.Fatal(r.Findings)
			}
			if tc.code == "ARCH_DART_INCOMPLETE" && r.Inventory.LimitedFiles != 1 {
				t.Fatal(r.Inventory)
			}
		})
	}
	t.Setenv("DEVDOCTOR_DART_PYTHON", "")
	var inv SourceInventory
	if inv.CountStudioSource("f.dart") || inv.UnsupportedFiles != 1 {
		t.Fatal("default changed")
	}
}
