#!/usr/bin/env python3
"""
Herramienta de revisión de cambios para MyStore.
Identifica los módulos afectados (Go server, Kotlin Android, Docker, docs)
a partir de los ficheros modificados, ejecuta las pruebas pertinentes según AGENTS.md,
verifica reglas estáticas del repositorio y genera un informe estructurado de revisión.
"""

import argparse
import json
import re
import subprocess
import sys
import tempfile
import time
from pathlib import Path, PurePosixPath, PureWindowsPath


def git_output(repo_root: Path, *args: str) -> str:
    return subprocess.check_output(
        ["git", *args], cwd=repo_root, stderr=subprocess.PIPE,
        encoding="utf-8", errors="replace"
    )


def get_repo_root() -> Path:
    """Encuentra la raíz del repositorio Git."""
    return Path(git_output(Path.cwd(), "rev-parse", "--show-toplevel").rstrip("\n"))


def get_changed_files(repo_root: Path, base: str = None, staged_only: bool = False, worktree_only: bool = False) -> list[str]:
    """Obtiene ambas rutas de cada renombrado como alta y baja independientes."""
    diff = ("diff", "--name-only", "--no-renames", "-z")
    if staged_only:
        return sorted(filter(None, git_output(repo_root, *diff, "--cached").split("\0")))

    status = git_output(repo_root, "status", "--porcelain", "--untracked-files=all", "--no-renames", "-z")
    entries = [entry for entry in status.split("\0") if entry]
    if worktree_only:
        files = {entry[3:] for entry in entries if entry.startswith("??")}
        files.update(filter(None, git_output(repo_root, *diff).split("\0")))
        return sorted(files)

    files = {entry[3:] for entry in entries}
    if base is None:
        branch = git_output(repo_root, "rev-parse", "--abbrev-ref", "HEAD").strip()
        if branch != "master":
            candidates = ("origin/master", "master")
            if branch != "HEAD":
                candidates += ("HEAD~1",)
            for candidate in candidates:
                check = subprocess.run(
                    ["git", "rev-parse", "--verify", "--quiet", f"{candidate}^{{commit}}"],
                    cwd=repo_root, capture_output=True, encoding="utf-8", errors="replace"
                )
                if check.returncode == 0:
                    base = candidate
                    break
                if check.returncode != 1:
                    check.check_returncode()
            if branch == "HEAD" and base is None:
                raise ValueError("HEAD desacoplado sin origin/master ni master. Indica una base con --base.")

    if base is not None:
        files.update(filter(None, git_output(repo_root, *diff, "--end-of-options", f"{base}...HEAD", "--").split("\0")))
    return sorted(files)


def classify_affected_modules(files: list[str]) -> dict:
    """Clasifica los ficheros en módulos afectados de MyStore."""
    modules = {
        "server": {
            "name": "Servidor (Go)",
            "affected": False,
            "files": [],
            "command": "cd server && go vet ./... && go test ./...",
            "workdir": "server"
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
        "workflows": {
            "name": "Flujos de GitHub Actions",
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
        f_norm = f.replace("\\", "/")
        if not f_norm:
            continue

        if f_norm == "action.yml":
            modules["action"]["affected"] = True
            modules["action"]["files"].append(f_norm)
            continue

        if f_norm.startswith("server/"):
            rel = f_norm[len("server/"):]
            modules["server"]["affected"] = True
            modules["server"]["files"].append(f_norm)
            if rel.startswith("Dockerfile") or rel in (".dockerignore", "go.mod", "go.sum"):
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
        elif f_norm.startswith(".github/workflows/"):
            modules["workflows"]["affected"] = True
            modules["workflows"]["files"].append(f_norm)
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

    if any(f.startswith(".github/workflows/") for f in files):
        findings.append({
            "rule": "Flujos de GitHub Actions",
            "severity": "WARNING",
            "message": "Revisa los flujos modificados y confirma su ejecución en CI."
        })

    # 2. Búsqueda de posibles rutas personales o credenciales en ficheros modificados
    secret_patterns = [
        (re.compile(r"\b(?:ghp_|github_pat_)[A-Za-z0-9_]{20,}"), "GitHub Personal Access Token"),
        (re.compile(r"\beyJ[A-Za-z0-9_-]+\.[A-Za-z0-9_-]+\.[A-Za-z0-9_-]+"), "Token JWT / Bearer"),
        (re.compile(r"AKIA[0-9A-Z]{16}"), "AWS Access Key"),
        (re.compile(r"(?i)-----BEGIN\s+(?:RSA\s+)?PRIVATE\s+KEY-----"), "Clave privada RSA / SSH"),
        (re.compile(r"[A-Za-z]:[\\/]Users[\\/][a-zA-Z0-9_-]+", re.IGNORECASE), "Ruta local absoluta de Windows"),
        (re.compile(r"""(?:^|[\s"'(`])(?:[A-Za-z_]\w*=)?/home/[a-zA-Z0-9_-]+""", re.IGNORECASE), "Ruta absoluta de Linux")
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
            for pattern, desc in secret_patterns:
                if pattern.search(content):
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
        # Un fichero permite recuperar la salida parcial sin esperar el cierre
        # de una tubería heredada por los procesos hijos.
        with tempfile.TemporaryFile(mode="w+", encoding="utf-8", errors="replace") as output:
            with subprocess.Popen(cmd, cwd=cwd, stdout=output, stderr=subprocess.STDOUT) as proc:
                try:
                    returncode = proc.wait(timeout=timeout)
                    timeout_message = ""
                except subprocess.TimeoutExpired:
                    if sys.platform == "win32":
                        subprocess.run(
                            ["taskkill", "/T", "/F", "/PID", str(proc.pid)],
                            stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL, check=False
                        )
                    proc.kill()
                    proc.wait()
                    returncode = 124
                    timeout_message = f"\n[ERROR: Timeout de {timeout}s alcanzado]"
            duration = time.perf_counter() - start
            output.seek(0)
            return returncode, output.read() + timeout_message, duration
    except Exception as e:
        duration = time.perf_counter() - start
        return 1, f"Error al ejecutar {cmd}: {e}", duration


def execute_test_suite(module_key: str, repo_root: Path, run_docker: bool = False, timeout: int | None = None) -> dict:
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
        rc_vet, out_vet, dur_vet = run_command(["go", "vet", "./..."], server_dir, timeout=timeout or 180)
        if rc_vet != 0:
            result["status"] = "FAIL"
            result["duration"] = dur_vet
            result["details"] = f"go vet falló (rc={rc_vet}):\n{out_vet}"
            return result

        # 2. go test ./...
        rc_test, out_test, dur_test = run_command(["go", "test", "./..."], server_dir, timeout=timeout or 300)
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
        rc, out, dur = run_command(cmd_exec, android_dir, timeout=timeout or 1200)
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
        rc, out, dur = run_command(["docker", "build", "-t", "mystore", "."], server_dir, timeout=timeout or 600)
        result["duration"] = dur
        if rc != 0:
            result["status"] = "FAIL"
            result["details"] = out[-1000:]
        else:
            result["status"] = "PASS"
            result["details"] = "Docker image build exitoso."
        return result

    return result


def review_verdict(modules: dict, results: list[dict], findings: list[dict]) -> str:
    if any(result["status"] == "FAIL" for result in results):
        return "FAIL"
    required = {key for key, module in modules.items() if module["affected"] and "command" in module}
    passed = {result["module"] for result in results if result["status"] == "PASS"}
    if required - passed or any(result["status"] == "SKIPPED" for result in results):
        return "INCOMPLETE"
    if any(finding["severity"] == "WARNING" for finding in findings):
        return "OBSERVATIONS"
    return "PASS" if passed else "STATIC_ONLY"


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
        lines.append("")
        lines.append("No hay cambios que revisar.")
        return "\n".join(lines)
    lines.append("")

    # Tabla de módulos
    lines.append("### 1. Módulos y Verificaciones Identificadas")
    lines.append("")
    lines.append("| Módulo | Afectado | Comando Requerido |")
    lines.append("|---|:---:|---|")
    for mod in modules.values():
        aff_str = "**SÍ**" if mod["affected"] else "No"
        cmd = mod.get("command", "Solo revisión estática")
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
            if res["status"] != "PASS" or "ok" in res["details"]:
                lines.append(f"<details><summary>Detalle {res['module']} ({res['status']})</summary>")
                lines.append("")
                lines.append("```")
                lines.append(res["details"])
                lines.append("```")
                lines.append("</details>")
                lines.append("")
    else:
        lines.append("*No se ejecutaron pruebas.*")
        lines.append("")

    # Comprobaciones de reglas
    lines.append("### 3. Reglas de Repositorio (AGENTS.md)")
    lines.append("")
    if findings:
        for f in findings:
            sev_icon = "⚠️" if f["severity"] == "WARNING" else "ℹ️"
            lines.append(f"- {sev_icon} **{f['rule']}**: {f['message']}")
    else:
        lines.append("✅ Las comprobaciones estáticas no emitieron avisos.")
    lines.append("")

    # Veredicto de revisión
    verdict = review_verdict(modules, results, findings)

    lines.append("### 4. Veredicto")
    lines.append("")
    if verdict == "FAIL":
        lines.append("❌ **RECHAZADO / BLOQUEADO**: Hay pruebas que fallaron. Deben corregirse antes de aprobar o fusionar.")
    elif verdict == "INCOMPLETE":
        lines.append("⚠️ **REVISIÓN INCOMPLETA**: Quedan verificaciones requeridas sin ejecutar.")
    elif verdict == "OBSERVATIONS":
        lines.append("⚠️ **REVISIÓN CON OBSERVACIONES**: Hay advertencias de reglas que deben revisarse.")
    elif verdict == "STATIC_ONLY":
        lines.append("✅ **REVISIÓN ESTÁTICA COMPLETADA**: Los cambios detectados no requieren pruebas de los módulos.")
    else:
        lines.append("✅ **APROBADO**: Pasaron todas las pruebas correspondientes a los módulos afectados.")

    return "\n".join(lines)


def main():
    for stream in (sys.stdout, sys.stderr):
        stream.reconfigure(encoding="utf-8", errors="replace")
    parser = argparse.ArgumentParser(description="Skill de revisión modular para MyStore")
    scope = parser.add_mutually_exclusive_group()
    scope.add_argument("--base", help="Rama o commit base para comparar (ej: master, origin/master, HEAD~1)")
    scope.add_argument("--staged", action="store_true", help="Revisar solo cambios en staged")
    scope.add_argument("--worktree", action="store_true", help="Revisar cambios sin preparar y ficheros sin seguimiento")
    scope.add_argument("--files", help="Lista de rutas relativas a la raíz del repositorio, separadas por coma")
    parser.add_argument("--dry-run", action="store_true", help="Identificar módulos sin ejecutar las pruebas")
    parser.add_argument("--no-tests", action="store_true", help="Omitir la ejecución de pruebas")
    parser.add_argument("--docker", action="store_true", help="Ejecutar docker build si el módulo docker está afectado")
    parser.add_argument("--timeout", type=int, help="Límite en segundos para cada comando de pruebas")
    parser.add_argument("--json", action="store_true", help="Salida en formato JSON estructurado")
    parser.add_argument("--output", help="Ruta de archivo para guardar el informe Markdown")

    args = parser.parse_args()
    if args.timeout is not None and args.timeout <= 0:
        parser.error("--timeout debe ser mayor que cero")

    try:
        repo_root = get_repo_root()
        if args.files is not None:
            files = []
            for item in args.files.split(","):
                if not item.strip():
                    continue
                path = PurePosixPath(item.strip().replace("\\", "/"))
                if path.is_absolute() or PureWindowsPath(path).drive or ".." in path.parts or not path.parts:
                    parser.error("--files requiere rutas de archivos relativas a la raíz del repositorio")
                files.append(path.as_posix())
        else:
            files = get_changed_files(repo_root, base=args.base, staged_only=args.staged, worktree_only=args.worktree)
    except subprocess.CalledProcessError as error:
        parser.exit(1, f"Error de git al detectar cambios ({' '.join(error.cmd)}): {error.stderr.strip()}\n")
    except OSError as error:
        parser.exit(1, f"No se pudo ejecutar git al detectar cambios: {error}\n")
    except ValueError as error:
        parser.exit(1, f"{error}\n")

    modules = classify_affected_modules(files)
    findings = check_repository_rules(repo_root, files)
    results = []
    for key, module in modules.items():
        if not module["affected"] or "command" not in module:
            continue
        if args.dry_run or args.no_tests:
            option = "--dry-run" if args.dry_run else "--no-tests"
            results.append({
                "module": key, "status": "SKIPPED", "duration": 0.0,
                "command": module["command"], "details": f"Verificación omitida por {option}."
            })
        else:
            results.append(execute_test_suite(key, repo_root, run_docker=args.docker, timeout=args.timeout))
    total_duration = sum((result["duration"] for result in results), 0.0)

    report_md = format_markdown_report(files, modules, results, findings, total_duration)

    if args.output:
        out_path = Path(args.output)
        out_path.write_text(report_md, encoding="utf-8")
        print(f"Informe guardado en {out_path}", file=sys.stderr)

    if args.json:
        payload = {
            "files": files,
            "modules": modules,
            "results": results,
            "findings": findings,
            "total_duration": total_duration,
            "verdict": review_verdict(modules, results, findings) if files else "NO_CHANGES",
            "report_markdown": report_md
        }
        print(json.dumps(payload, indent=2, ensure_ascii=False))
    else:
        print(report_md)

    if any(r["status"] == "FAIL" for r in results):
        sys.exit(1)


if __name__ == "__main__":
    main()
