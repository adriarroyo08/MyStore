---
name: revisar-cambios
description: Revisar cambios en MyStore identificando módulos afectados (Go server, Kotlin Android) y ejecutando las pruebas correspondientes.
---

# Revisar cambios en MyStore (`revisar-cambios`)

Esta skill homogeneiza las revisiones de código en MyStore para Claude Code, Codex y Antigravity. Inspecciona el diff del repositorio o worktree, clasifica qué módulos han cambiado y ejecuta exclusivamente las pruebas necesarias según lo estipulado en `AGENTS.md`.

## 1. Módulos y reglas de comprobación

| Módulo | Criterio de activación | Verificación ejecutada |
|---|---|---|
| **Servidor (Go)** | Cambios en `server/*.go`, `server/go.mod`, `server/go.sum`, `server/web/*` | `cd server && go vet ./... && go test ./...` |
| **Android (Kotlin)** | Cambios en `android/core/`, `android/mobile/`, `android/wear/`, `build.gradle.kts` | `cd android && ./gradlew :core:testDebugUnitTest assembleDebug` (`gradlew.bat` en Windows) |
| **Docker** | Cambios en `server/Dockerfile`, `docker-compose.yml`, dependencias del servidor | Señala verificación `docker build -t mystore ./server` (ejecutable con flag `--docker`) |
| **GitHub Action** | Modificación en `action.yml` | Alerta de seguridad: `action.yml` no debe modificarse sin encargo explícito |
| **Docs / Config** | Cambios exclusivos en `docs/`, `*.md`, `.claude/`, `.agents/`, `.codex/` | No requiere pruebas pesadas de compilación |

## 2. Ejecución

Desde la raíz del repositorio, ejecuta:

```bash
# Revisión estándar de la rama o cambios locales contra master:
bash .claude/skills/revisar-cambios/revisar.sh

# O invocando Python directamente (funciona igual en Windows y Linux):
python .claude/skills/revisar-cambios/revisar.py
```

### Opciones habituales

- `--dry-run`: Detecta los módulos afectados y muestra los comandos requeridos sin lanzar las pruebas.
- `--base <ref>`: Compara contra una rama o commit específico (ej: `origin/master`, `HEAD~1`).
- `--staged`: Evalúa únicamente los cambios en el índice (`staged`).
- `--worktree`: Evalúa únicamente las diferencias del working tree contra HEAD.
- `--files ruta1,ruta2`: Evalúa una lista explícita de ficheros.
- `--docker`: Ejecuta también la compilación de la imagen Docker si el módulo de infraestructura está afectado.
- `--json`: Emite el resultado completo en JSON estructurado para herramientas o agentes.
- `--output <archivo.md>`: Guarda el informe generado en un archivo markdown.

## 3. Verificaciones de reglas del repositorio

El analizador revisa automáticamente:
- **`action.yml` protegido**: Advierte si se tocó la acción compartida.
- **Sin secretos ni rutas personales**: Busca tokens, claves privadas y rutas locales (`C:\Users\`, `/home/...`).
- **Tests para lógica nueva**: Comprueba si se añadieron archivos de código sin sus correspondientes pruebas unitarias (`*_test.go` en servidor o pruebas en `android/core`).

## 4. Adjuntar resultados a la revisión

El script imprime un informe en formato Markdown con el veredicto (`APROBADO`, `REVISIÓN CON OBSERVACIONES` o `RECHAZADO`). El agente revisor debe pegar o adjuntar este informe directamente en el comentario de revisión de la PR.
