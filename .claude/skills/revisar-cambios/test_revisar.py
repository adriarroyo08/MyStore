#!/usr/bin/env python3
"""
Pruebas unitarias para la skill de revisión modular (revisar.py).
Verifica la clasificación de módulos, reglas de repositorio y formato del informe.
"""

import json
import subprocess
import sys
import unittest
from pathlib import Path

# Importar funciones de revisar.py
SCRIPT_DIR = Path(__file__).resolve().parent
sys.path.insert(0, str(SCRIPT_DIR))
import revisar


class TestRevisarModulos(unittest.TestCase):

    def test_classify_server_go(self):
        files = ["server/api.go", "server/store.go"]
        modules = revisar.classify_affected_modules(files)
        self.assertTrue(modules["server"]["affected"])
        self.assertFalse(modules["android"]["affected"])
        self.assertFalse(modules["docker"]["affected"])
        self.assertFalse(modules["action"]["affected"])
        self.assertIn("server/api.go", modules["server"]["files"])

    def test_classify_server_deps_affects_docker(self):
        files = ["server/go.mod", "server/go.sum"]
        modules = revisar.classify_affected_modules(files)
        self.assertTrue(modules["server"]["affected"])
        self.assertTrue(modules["docker"]["affected"])
        self.assertFalse(modules["android"]["affected"])

    def test_classify_dockerfile(self):
        files = ["server/Dockerfile", "docker-compose.yml"]
        modules = revisar.classify_affected_modules(files)
        self.assertTrue(modules["docker"]["affected"])
        self.assertFalse(modules["server"]["affected"])
        self.assertFalse(modules["android"]["affected"])

    def test_classify_android_kotlin(self):
        files = [
            "android/core/src/main/java/StoreClient.kt",
            "android/mobile/build.gradle.kts"
        ]
        modules = revisar.classify_affected_modules(files)
        self.assertTrue(modules["android"]["affected"])
        self.assertFalse(modules["server"]["affected"])
        self.assertFalse(modules["docker"]["affected"])

    def test_classify_action_yml(self):
        files = ["action.yml"]
        modules = revisar.classify_affected_modules(files)
        self.assertTrue(modules["action"]["affected"])
        self.assertFalse(modules["server"]["affected"])
        self.assertFalse(modules["android"]["affected"])

    def test_classify_docs_only(self):
        files = ["README.md", "docs/publicar-accion.md", ".claude/skills/test/SKILL.md"]
        modules = revisar.classify_affected_modules(files)
        self.assertTrue(modules["docs_config"]["affected"])
        self.assertFalse(modules["server"]["affected"])
        self.assertFalse(modules["android"]["affected"])
        self.assertFalse(modules["docker"]["affected"])

    def test_classify_mixed_modules(self):
        files = [
            "server/api.go",
            "android/core/src/main/java/Model.kt",
            "docs/superpowers/plans/plan.md"
        ]
        modules = revisar.classify_affected_modules(files)
        self.assertTrue(modules["server"]["affected"])
        self.assertTrue(modules["android"]["affected"])
        self.assertTrue(modules["docs_config"]["affected"])
        self.assertFalse(modules["docker"]["affected"])

    def test_rules_action_yml_warning(self):
        findings = revisar.check_repository_rules(SCRIPT_DIR.parents[1], ["action.yml"])
        action_warnings = [f for f in findings if f["rule"] == "action.yml protegido"]
        self.assertEqual(len(action_warnings), 1)
        self.assertEqual(action_warnings[0]["severity"], "WARNING")

    def test_rules_server_code_without_tests(self):
        findings = revisar.check_repository_rules(SCRIPT_DIR.parents[1], ["server/nuevo.go"])
        test_notes = [f for f in findings if "Tests para lógica nueva" in f["rule"]]
        self.assertEqual(len(test_notes), 1)
        self.assertEqual(test_notes[0]["severity"], "NOTE")

    def test_markdown_report_formatting(self):
        files = ["server/api.go"]
        modules = revisar.classify_affected_modules(files)
        results = [{
            "module": "server",
            "status": "PASS",
            "duration": 4.52,
            "command": "cd server && go vet ./... && go test ./...",
            "details": "ok github.com/adriarroyo08/mystore/server 4.52s"
        }]
        findings = []
        md = revisar.format_markdown_report(files, modules, results, findings, 4.52)
        self.assertIn("## Resultado de Revisión (Skill: `revisar-cambios`)", md)
        self.assertIn("Servidor (Go)", md)
        self.assertIn("PASS", md)
        self.assertIn("APROBADO", md)

    def test_cli_execution_dry_run_json(self):
        cmd = [
            sys.executable,
            str(SCRIPT_DIR / "revisar.py"),
            "--files", "server/api.go,android/mobile/MainActivity.kt",
            "--dry-run",
            "--json"
        ]
        out = subprocess.check_output(cmd, text=True)
        data = json.loads(out)
        self.assertEqual(len(data["files"]), 2)
        self.assertTrue(data["modules"]["server"]["affected"])
        self.assertTrue(data["modules"]["android"]["affected"])
        self.assertEqual(data["verdict"], "PASS")


if __name__ == "__main__":
    unittest.main()
