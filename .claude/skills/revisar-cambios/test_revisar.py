#!/usr/bin/env python3
"""
Pruebas unitarias para la skill de revisión modular (revisar.py).
Verifica la clasificación de módulos, reglas de repositorio y formato del informe.
"""

import json
import os
import subprocess
import sys
import tempfile
import unittest
from pathlib import Path
from unittest.mock import patch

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
        self.assertTrue(modules["server"]["affected"])
        self.assertFalse(modules["android"]["affected"])

    def test_classify_server_testdata(self):
        modules = revisar.classify_affected_modules(["server/testdata/sample.apk"])
        self.assertTrue(modules["server"]["affected"])
        self.assertFalse(modules["docs_config"]["affected"])

    def test_classify_workflow(self):
        files = [".github/workflows/ci.yml"]
        modules = revisar.classify_affected_modules(files)
        self.assertTrue(modules["workflows"]["affected"])
        self.assertFalse(modules["docs_config"]["affected"])
        findings = revisar.check_repository_rules(SCRIPT_DIR.parents[2], files)
        self.assertEqual(revisar.review_verdict(modules, [], findings), "OBSERVATIONS")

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
        findings = revisar.check_repository_rules(SCRIPT_DIR.parents[2], ["action.yml"])
        action_warnings = [f for f in findings if f["rule"] == "action.yml protegido"]
        self.assertEqual(len(action_warnings), 1)
        self.assertEqual(action_warnings[0]["severity"], "WARNING")

    def test_rules_server_code_without_tests(self):
        findings = revisar.check_repository_rules(SCRIPT_DIR.parents[2], ["server/nuevo.go"])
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

    def test_docker_skipped_after_server_passes(self):
        files = ["server/Dockerfile"]
        modules = revisar.classify_affected_modules(files)
        with patch.object(revisar, "run_command", return_value=(0, "ok", 1.0)):
            results = [revisar.execute_test_suite(key, Path.cwd()) for key in ("server", "docker")]
        self.assertEqual([res["status"] for res in results], ["PASS", "SKIPPED"])
        self.assertEqual(revisar.review_verdict(modules, results, []), "INCOMPLETE")
        report = revisar.format_markdown_report(files, modules, results, [], 2.0)
        self.assertIn("REVISIÓN INCOMPLETA", report)
        self.assertNotIn("APROBADO", report)

    def test_gradle_timeout_default_and_override(self):
        for override, expected in ((None, 1200), (42, 42)):
            with self.subTest(override=override), patch.object(
                revisar, "run_command", return_value=(0, "BUILD SUCCESSFUL", 1.0)
            ) as run:
                revisar.execute_test_suite("android", Path.cwd(), timeout=override)
                self.assertEqual(run.call_args.kwargs["timeout"], expected)

    def run_cli(self, *args, cwd=None):
        cmd = [
            sys.executable,
            str(SCRIPT_DIR / "revisar.py"),
            *args,
        ]
        env = os.environ.copy()
        env.pop("PYTHONUTF8", None)
        env["PYTHONIOENCODING"] = "cp1252"
        return subprocess.run(cmd, cwd=cwd, env=env, capture_output=True, encoding="utf-8")

    def test_cli_execution_dry_run_json(self):
        for flag in ("--dry-run", "--no-tests"):
            with self.subTest(flag=flag):
                result = self.run_cli("--files", "server/api.go,android/mobile/MainActivity.kt", flag, "--json")
                self.assertEqual(result.returncode, 0, result.stderr)
                data = json.loads(result.stdout)
                self.assertEqual(len(data["files"]), 2)
                self.assertTrue(data["modules"]["server"]["affected"])
                self.assertTrue(data["modules"]["android"]["affected"])
                self.assertEqual([item["status"] for item in data["results"]], ["SKIPPED", "SKIPPED"])
                self.assertEqual(data["verdict"], "INCOMPLETE")
                self.assertNotIn("APROBADO", data["report_markdown"])
                self.assertNotIn("cambios exclusivos", data["report_markdown"])

    def test_markdown_encoded_as_utf8(self):
        result = self.run_cli("--files", "docs/cambio.md")
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertIn("✅ **REVISIÓN ESTÁTICA COMPLETADA**", result.stdout)

    def test_cli_invalid_base_fails(self):
        result = self.run_cli("--base", "no-existe", "--json")
        self.assertNotEqual(result.returncode, 0)
        self.assertIn("Error de git", result.stderr)
        self.assertIn("no-existe", result.stderr)
        self.assertEqual(result.stdout, "")


class TestGitChanges(unittest.TestCase):
    def setUp(self):
        temp = tempfile.TemporaryDirectory()
        self.addCleanup(temp.cleanup)
        self.root = Path(temp.name)
        self.git("init", "--initial-branch=master")
        self.git("config", "user.name", "Tests")
        self.git("config", "user.email", "tests@example.com")
        (self.root / "origen.md").write_text("contenido\n", encoding="utf-8")
        self.git("add", "origen.md")
        self.git("commit", "-m", "Inicial")

    def git(self, *args):
        revisar.git_output(self.root, *args)

    def test_get_changed_files_invalid_base(self):
        with self.assertRaises(subprocess.CalledProcessError):
            revisar.get_changed_files(self.root, base="no-existe")

    def test_untracked_files_are_classified_and_scanned(self):
        path = "server/nuevo/lógica.go"
        new_file = self.root / path
        new_file.parent.mkdir(parents=True)
        new_file.write_text("ghp_" + "A" * 36, encoding="utf-8")
        for options in ({}, {"base": "HEAD"}, {"worktree_only": True}):
            with self.subTest(options=options):
                files = revisar.get_changed_files(self.root, **options)
                self.assertEqual(files, [path])
                self.assertTrue(revisar.classify_affected_modules(files)["server"]["affected"])
                findings = revisar.check_repository_rules(self.root, files)
                self.assertTrue(any("GitHub Personal Access Token" in f["rule"] for f in findings))

    def test_rename_checks_both_paths(self):
        target = "server/testdata/destino nuevo.md"
        (self.root / target).parent.mkdir(parents=True)
        self.git("mv", "origen.md", target)
        expected = ["origen.md", target]
        for options in ({}, {"staged_only": True}):
            self.assertEqual(revisar.get_changed_files(self.root, **options), expected)
        self.git("commit", "-m", "Renombrado")
        files = revisar.get_changed_files(self.root, base="HEAD~1")
        self.assertEqual(files, expected)
        self.assertEqual(revisar.classify_affected_modules(files)["server"]["files"], [target])

    def test_secret_patterns_and_url(self):
        samples = {
            "win.md": "C:/Users/" + "sample/project",
            "linux.md": "path=/home/" + "sample/project",
            "url.md": "https://example.com/home/sample\nhttps://example.com?next=/home/sample",
            "pat.md": "github_pat_" + "A" * 36,
            "jwt.md": ".".join(("eyJhbGciOiJIUzI1NiJ9", "eyJzdWIiOiIxIn0", "signature")),
        }
        for name, content in samples.items():
            (self.root / name).write_text(content, encoding="utf-8")
        findings = revisar.check_repository_rules(self.root, list(samples))
        self.assertEqual({f["file"] for f in findings}, set(samples) - {"url.md"})


if __name__ == "__main__":
    unittest.main()
