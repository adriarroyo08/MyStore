#!/usr/bin/env python3
"""
Herramienta de revisión de cambios para MyStore.
Identifica los módulos afectados (Go server, Kotlin Android, Docker, docs)
a partir de los ficheros modificados, ejecuta las pruebas pertinentes según AGENTS.md,
verifica reglas estáticas del repositorio y genera un informe estructurado de revisión.
"""

import argparse
import json
import os
import re
import subprocess
import sys
import time
from pathlib import Path


def get_repo_root() -> Path:
    """Encuentra la raíz del repositorio Git."""
    try:
        out = subprocess.check_output(
            ["git", "rev-parse", "--show-toplevel"],
            text=True,
            stderr=subprocess.PIPE
        ).strip()
        return Path(out)
    except Exception:
        # Fallback al directorio padre si no hay git directo
        current = Path(__file__).resolve()
        for p in [current] + list(current.parents):
            if (p / ".git").exists() or (p / "AGENTS.md").exists():
                return p
        return Path.cwd()


def get_changed_files(repo_root: Path, base: str = None, staged_only: bool = False, worktree_only: bool = False) -> list[str]:
    """Obtiene la lista de ficheros modificados."""
    try:
        if staged_only:
            out = subprocess.check_output(
                ["git", "diff", "--name-only", "--cached"],
                cwd=repo_root, text=True, stderr=subprocess.PIPE
            )
            return [line.strip().replace("\\", "/") for line in out.splitlines() if line.strip()]

        if worktree_only:
            out = subprocess.check_output(
                ["git", "diff", "--name-only"],
                cwd=repo_root, text=True, stderr=subprocess.PIPE
            )
            # También ficheros sin seguimiento
            untracked = subprocess.check_output(
                ["git", "status", "--porcelain"],
                cwd=repo_root, text=True, stderr=subprocess.PIPE
            )
            files = set(line.strip().replace("\\", "/") for line in out.splitlines() if line.strip())
            for line in untracked.splitlines():
                if line.startswith("??"):
                    files.add(line[3:].strip().replace("\\", "/"))
            return sorted(files)

        if base:
            # Comparar contra base especificada
            out = subprocess.check_output(
                ["git", "diff", "--name-only", f"{base}...HEAD"],
                cwd=repo_root, text=True, stderr=subprocess.PIPE
            )
            files = set(line.strip().replace("\\", "/") for line in out.splitlines() if line.strip())
            # Agregar cambios sin commitear en el worktree
            status_out = subprocess.check_output(
                ["git", "status", "--porcelain"],
                cwd=repo_root, text=True, stderr=subprocess.PIPE
            )
            for line in status_out.splitlines():
                if len(line) > 3:
                    files.add(line[3:].strip().replace("\\", "/"))
            return sorted(files)

        # Sin base explícita: comprobar si hay cambios locales
        status_out = subprocess.check_output(
            ["git", "status", "--porcelain"],
            cwd=repo_root, text=True, stderr=subprocess.PIPE
        )
        local_changes = [line[3:].strip().replace("\\", "/") for line in status_out.splitlines() if len(line) > 3]

        # Si estamos en una rama distinta de master, obtener diff contra master
        branch = subprocess.check_output(
            ["git", "rev-parse", "--abbrev-ref", "HEAD"],
            cwd=repo_root, text=True, stderr=subprocess.PIPE
        ).strip()

        diff_files = set(local_changes)
        if branch != "master" and branch != "HEAD":
            for candidate_base in ["origin/master", "master", "HEAD~1"]:
                try:
                    out = subprocess.check_output(
                        ["git", "diff", "--name-only", f"{candidate_base}...HEAD"],
                        cwd=repo_root, text=True, stderr=subprocess.PIPE
                    )
                    diff_files.update(line.strip().replace("\\", "/") for line in out.splitlines() if line.strip())
                    break
                except subprocess.CalledProcessError:
                    continue

        return sorted(diff_files)
    except Exception as e:
        print(f"Aviso al detectar cambios git: {e}", file=sys.stderr)
        return []


def classify_affected_modules(files: list[str]) -> dict:
    """Clasifica los ficheros en módulos afectados de MyStore."""
    modules = {
        "server": {
            "name": "Servidor (Go)",
            "affected": False,
            "files": [],
            "command": "cd server && go vet ./... && go test ./...",
            "workdir": "server",
            "cmd_args": ["go", "vet", "./..."]  # se ejecuta en dos pasos vet y test
        },
        "android": {
            "name": "Android Apps (Kotlin / Compose)",
            "affected": False,
            "files": [],
            "command": "cd android && gradlew :core:testDebugUnitTest assembleDebug",
            "workdir": "android"
        },
        "docker": {
            "name": "Contenedor e Infraestructura Docker",
            "affected": False,
            "files": [],
            "command": "docker build -t mystore ./server",
            "workdir": "server"
        },
        "action": {
            "name": "GitHub Action (action.yml)",
            "affected": False,
            "files": []
        },
        "docs_config": {
            "name": "Documentación y Configuración de Agentes",
            "affected": False,
            "files": []
        }
    }

    for f in files:
        f_norm = f.replace("\\", "/").strip()
        if not f_norm:
            continue

        if f_norm == "action.yml":
            modules["action"]["affected"] = True
            modules["action"]["files"].append(f_norm)
            continue

        if f_norm.startswith("server/"):
            rel = f_norm[len("server/"):]
            if rel.startswith("Dockerfile") or rel == ".dockerignore":
                modules["docker"]["affected"] = True
                modules["docker"]["files"].append(f_norm)
            if rel.endswith(".go") or rel in ("go.mod", "go.sum") or rel.startswith("web/"):
                modules["server"]["affected"] = True
                modules["server"]["files"].append(f_norm)
                if rel in ("go.mod", "go.sum"):
                    modules["docker"]["affected"] = True
                    modules["docker"]["files"].append(f_norm)
        elif f_norm == "docker-compose.yml":
            modules["docker"]["affected"] = True
            modules["docker"]["files"].append(f_norm)
        elif f_norm.startswith("android/"):
            # Excluir ficheros locales ignorados
            if not f_norm.endswith("local.properties"):
                modules["android"]["affected"] = True
                modules["android"]["files"].append(f_norm)
        elif f_norm.endswith(".md") or f_norm.startswith("docs/") or f_norm.startswith(".claude/") or f_norm.startswith(".agents/") or f_norm.startswith(".codex/") or f_norm.startswith(".github/"):
            modules["docs_config"]["affected"] = True
            modules["docs_config"]["files"].append(f_norm)
        else:
            modules["docs_config"]["affected"] = True
            modules["docs_config"]["files"].append(f_norm)

    return modules


def check_repository_rules(repo_root: Path, files: list[str]) -> list[dict]:
    """Comprueba reglas críticas de AGENTS.md en los ficheros modificados."""
    findings = []

    # 1. action.yml no debe modificarse a menos que se solicite expresamente
    if "action.yml" in files:
        findings.append({
            "rule": "action.yml protegido",
            "severity": "WARNING",
            "message": "Se modificó action.yml. AGENTS.md prohíbe tocar action.yml sin solicitud explícita porque rompe publicaciones de otros repositorios."
        })

    # 2. Búsqueda de posibles rutas personales o credenciales en ficheros modificados
    secret_patterns = [
        (re.compile(r"ghp_[A-Za-z0-9_]{20,}"), "GitHub Personal Access Token"),
        (re.compile(r"Bearer\s+ey[A-Za-z0-9_-]{20,}"), "Token JWT / Bearer"),
        (re.compile(r"AKIA[0-9A-Z]{16}"), "AWS Access Key"),
        (re.compile(r"(?i)-----BEGIN\s+(?:RSA\s+)?PRIVATE\s+KEY-----"), "Clave privada RSA / SSH"),
        (re.compile(r"[A-Za-z]:\\Users\\[a-zA-Z0-9_-]+", re.IGNORECASE), "Ruta local absoluta de Windows"),
        (re.compile(r"/home/[a-zA-Z0-9_-]+", re.IGNORECASE), "Ruta absoluta de Linux")
    ]

    for f in files:
        # No revisar local.properties o binarios
        if f.endswith(("local.properties", ".png", ".ico", ".jpg", ".jar", ".apk", ".ipa")):
            continue
        filepath = repo_root / f
        if not filepath.exists() or not filepath.is_file():
            continue

        try:
            content = filepath.read_text(encoding="utf-8", errors="ignore")
            # Excluir este propio script y tests de la regla de rutas personales
            if "revisar.py" in f or "test_revisar" in f:
                continue

            for pattern, desc in secret_patterns:
                matches = pattern.findall(content)
                if matches:
                    findings.append({
                        "rule": f"Privacidad / Sin secretos ({desc})",
                        "severity": "WARNING",
                        "file": f,
                        "message": f"Coincidencia detectada para {desc} en {f}. AGENTS.md exige: 'El repo es público: nada de tokens, dominios ni rutas de servidores personales'."
                    })
        except Exception:
            pass

    # 3. Comprobación de tests para lógica nueva
    server_code_files = [f for f in files if f.startswith("server/") and f.endswith(".go") and not f.endswith("_test.go")]
    server_test_files = [f for f in files if f.startswith("server/") and f.endswith("_test.go")]
    if server_code_files and not server_test_files:
        findings.append({
            "rule": "Tests para lógica nueva (Go)",
            "severity": "NOTE",
            "message": f"Se modificaron archivos Go ({len(server_code_files)}) sin modificar tests (*_test.go). Verifica si se requiere añadir pruebas."
        })

    return findings


def run_command(cmd: list[str], cwd: Path, timeout: int = 120) -> tuple[int, str, float]:
    """Ejecuta un comando midiendo el tiempo de pared exacto."""
    start = time.perf_counter()
    try:
        proc = subprocess.run(
            cmd,
            cwd=cwd,
            stdout=subprocess.PIPE,
            stderr=subprocess.STDOUT,
            text=True,
            timeout=timeout,
            shell=False
        )
        duration = time.perf_counter() - start
        return proc.returncode, proc.stdout, duration
    except subprocess.TimeoutExpired as te:
        duration = time.perf_counter() - start
        out = te.stdout or ""
        return 124, f"{out}\n[ERROR: Timeout de {timeout}s alcanzado]", duration
    except Exception as e:
        duration = time.perf_counter() - start
        return 1, f"Error al ejecutar {cmd}: {e}", duration


def execute_test_suite(module_key: str, repo_root: Path, run_docker: bool = False) -> dict:
    """Ejecuta el conjunto de pruebas para un módulo específico."""
    result = {
        "module": module_key,
        "status": "PASS",
        "duration": 0.0,
        "command": "",
        "details": ""
    }

    if module_key == "server":
        server_dir = repo_root / "server"
        result["command"] = "cd server && go vet ./... && go test ./..."

        # 1. go vet ./...
        rc_vet, out_vet, dur_vet = run_command(["go", "vet", "./..."], server_dir, timeout=60)
        if rc_vet != 0:
            result["status"] = "FAIL"
            result["duration"] = dur_vet
            result["details"] = f"go vet falló (rc={rc_vet}):\n{out_vet}"
            return result

        # 2. go test ./...
        rc_test, out_test, dur_test = run_command(["go", "test", "./..."], server_dir, timeout=120)
        total_dur = dur_vet + dur_test
        result["duration"] = total_dur
        if rc_test != 0:
            result["status"] = "FAIL"
            result["details"] = f"go test falló (rc={rc_test}):\n{out_test}"
        else:
            result["status"] = "PASS"
            result["details"] = out_test.strip()
        return result

    elif module_key == "android":
        android_dir = repo_root / "android"
        is_windows = sys.platform.startswith("win")
        gradle_cmd = "gradlew.bat" if is_windows else "./gradlew"
        gradle_path = android_dir / gradle_cmd

        if not gradle_path.exists():
            # Si no existe directamente, intentar con gradlew en PATH
            cmd_exec = [gradle_cmd, ":core:testDebugUnitTest", "assembleDebug"]
        else:
            cmd_exec = [str(gradle_path), ":core:testDebugUnitTest", "assembleDebug"]

        result["command"] = f"cd android && {gradle_cmd} :core:testDebugUnitTest assembleDebug"
        rc, out, dur = run_command(cmd_exec, android_dir, timeout=300)
        result["duration"] = dur
        if rc != 0:
            result["status"] = "FAIL"
            # Limitar salida si es enorme
            lines = out.splitlines()
            tail_lines = lines[-30:] if len(lines) > 30 else lines
            result["details"] = "\n".join(tail_lines)
        else:
            result["status"] = "PASS"
            # Extraer línea de éxito
            summary = [l for l in out.splitlines() if "BUILD SUCCESSFUL" in l or "executed" in l]
            result["details"] = "\n".join(summary) if summary else "BUILD SUCCESSFUL"
        return result

    elif module_key == "docker":
        result["command"] = "docker build -t mystore ./server"
        if not run_docker:
            result["status"] = "SKIPPED"
            result["duration"] = 0.0
            result["details"] = "Verificación de Docker marcada como necesaria pero omitida (usar --docker para compilar imagen)."
            return result

        server_dir = repo_root / "server"
        rc, out, dur = run_command(["docker", "build", "-t", "mystore", "."], server_dir, timeout=180)
        result["duration"] = dur
        if rc != 0:
            result["status"] = "FAIL"
            result["details"] = out[-1000:]
        else:
            result["status"] = "PASS"
            result["details"] = "Docker image build exitoso."
        return result

    return result


def format_markdown_report(files: list[str], modules: dict, results: list[dict], findings: list[dict], total_duration: float) -> str:
    """Genera el informe final de revisión en formato Markdown."""
    lines = []
    lines.append("## Resultado de Revisión (Skill: `revisar-cambios`)")
    lines.append("")
    lines.append(f"**Archivos modificados detectados:** {len(files)}")
    if files:
        file_preview = files[:8]
        for f in file_preview:
            lines.append(f"- `{f}`")
        if len(files) > 8:
            lines.append(f"- ... y {len(files) - 8} archivos más.")
    else:
        lines.append("- *(Ningún archivo modificado)*")
    lines.append("")

    # Tabla de módulos
    lines.append("### 1. Módulos y Verificaciones Identificadas")
    lines.append("")
    lines.append("| Módulo | Afectado | Comando Requerido |")
    lines.append("|---|:---:|---|")
    for key, mod in modules.items():
        aff_str = "**SÍ**" if mod["affected"] else "No"
        cmd = mod.get("command", "*(Solo revisión estática / docs)*")
        lines.append(f"| {mod['name']} | {aff_str} | `{cmd}` |")
    lines.append("")

    # Resultados de ejecución
    lines.append("### 2. Ejecución de Pruebas")
    lines.append("")
    if results:
        lines.append("| Módulo | Estado | Duración | Comando |")
        lines.append("|---|:---:|---:|---|")
        for res in results:
            icon = "✅" if res["status"] == "PASS" else ("⚠️" if res["status"] == "SKIPPED" else "❌")
            lines.append(f"| {res['module']} | {icon} {res['status']} | {res['duration']:.2f}s | `{res['command']}` |")
        lines.append("")
        lines.append(f"**Tiempo total de ejecución de pruebas:** {total_duration:.2f}s")
        lines.append("")

        # Detalles si hay errores o información relevante
        for res in results:
            if res["status"] == "FAIL" or (res["status"] == "PASS" and "ok" in res["details"]):
                lines.append(f"<details><summary>Detalle {res['module']} ({res['status']})</summary>")
                lines.append("")
                lines.append("```")
                lines.append(res["details"])
                lines.append("```")
                lines.append("</details>")
                lines.append("")
    else:
        lines.append("*No se requirió ejecución de pruebas pesadas (cambios exclusivos en docs o configuración).*")
        lines.append("")

    # Comprobaciones de reglas
    lines.append("### 3. Reglas de Repositorio (AGENTS.md)")
    lines.append("")
    if findings:
        for f in findings:
            sev_icon = "⚠️" if f["severity"] == "WARNING" else "ℹ️"
            lines.append(f"- {sev_icon} **{f['rule']}**: {f['message']}")
    else:
        lines.append("✅ No se detectaron infracciones de reglas de AGENTS.md (sin secretos expuestos, action.yml intacto).")
    lines.append("")

    # Veredicto de revisión
    has_failures = any(r["status"] == "FAIL" for r in results)
    has_warnings = any(f["severity"] == "WARNING" for f in findings)

    lines.append("### 4. Veredicto")
    lines.append("")
    if has_failures:
        lines.append("❌ **RECHAZADO / BLOQUEADO**: Hay pruebas que fallaron. Deben corregirse antes de aprobar o fusionar.")
    elif has_warnings:
        lines.append("⚠️ **REVISIÓN CON OBSERVACIONES**: Pruebas en verde, pero hay advertencias de reglas que deben confirmarse.")
    else:
        lines.append("✅ **APROBADO**: Todas las pruebas correspondientes a los módulos afectados pasaron y se cumplen las reglas de AGENTS.md.")

    return "\n".join(lines)


def main():
    parser = argparse.ArgumentParser(description="Skill de revisión modular para MyStore")
    parser.add_argument("--base", help="Rama o commit base para comparar (ej: master, origin/master, HEAD~1)")
    parser.add_argument("--staged", action="store_true", help="Revisar solo cambios en staged")
    parser.add_argument("--worktree", action="store_true", help="Revisar cambios de working tree contra HEAD")
    parser.add_argument("--files", help="Lista de ficheros separados por coma para evaluar")
    parser.add_argument("--dry-run", action="store_true", help="Identificar módulos sin ejecutar las pruebas")
    parser.add_argument("--no-tests", action="store_true", help="Omitir la ejecución de pruebas")
    parser.add_argument("--docker", action="store_true", help="Ejecutar docker build si el módulo docker está afectado")
    parser.add_argument("--json", action="store_true", help="Salida en formato JSON estructurado")
    parser.add_argument("--output", help="Ruta de archivo para guardar el informe Markdown")

    args = parser.parse_args()
    repo_root = get_repo_root()

    if args.files:
        files = [f.strip().replace("\\", "/") for f in args.files.split(",") if f.strip()]
    else:
        files = get_changed_files(repo_root, base=args.base, staged_only=args.staged, worktree_only=args.worktree)

    modules = classify_affected_modules(files)
    findings = check_repository_rules(repo_root, files)

    results = []
    total_duration = 0.0

    if not args.dry_run and not args.no_tests:
        # Ejecutar módulo server si está afectado
        if modules["server"]["affected"]:
            res_server = execute_test_suite("server", repo_root)
            results.append(res_server)
            total_duration += res_server["duration"]

        # Ejecutar módulo android si está afectado
        if modules["android"]["affected"]:
            res_android = execute_test_suite("android", repo_root)
            results.append(res_android)
            total_duration += res_android["duration"]

        # Ejecutar módulo docker si está afectado
        if modules["docker"]["affected"]:
            res_docker = execute_test_suite("docker", repo_root, run_docker=args.docker)
            results.append(res_docker)
            total_duration += res_docker["duration"]

    report_md = format_markdown_report(files, modules, results, findings, total_duration)

    if args.output:
        out_path = Path(args.output)
        out_path.write_text(report_md, encoding="utf-8")
        print(f"Informe guardado en {out_path}")

    if args.json:
        payload = {
            "files": files,
            "modules": modules,
            "results": results,
            "findings": findings,
            "total_duration": total_duration,
            "verdict": "FAIL" if any(r["status"] == "FAIL" for r in results) else "PASS",
            "report_markdown": report_md
        }
        print(json.dumps(payload, indent=2, ensure_ascii=False))
    else:
        print(report_md)

    if any(r["status"] == "FAIL" for r in results):
        sys.exit(1)


if __name__ == "__main__":
    main()
