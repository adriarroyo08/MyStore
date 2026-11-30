---
name: revisar-cambios
description: Revisar cambios en MyStore identificando módulos afectados (Go server, Kotlin Android) y ejecutando las pruebas correspondientes.
---

# Revisar cambios en MyStore (`revisar-cambios`)

Esta skill homogeneiza las revisiones de código en MyStore para Claude Code, Codex y Antigravity. Inspecciona el diff del repositorio o worktree, clasifica qué módulos han cambiado y ejecuta exclusivamente las pruebas necesarias según lo estipulado en `AGENTS.md`.

## 1. Módulos y reglas de comprobación

| Módulo | Criterio de activación | Verificación ejecutada |
|---|---|---|
| **Servidor (Go)** | Cualquier fichero bajo `server/`, incluido `server/testdata/` | `cd server && go vet ./... && go test ./...` |
| **Android (Kotlin)** | Cambios bajo `android/`, salvo `local.properties` | `cd android && ./gradlew :core:testDebugUnitTest assembleDebug` (`gradlew.bat` en Windows) |
| **Docker** | Cambios en el Dockerfile o `.dockerignore` del servidor, `docker-compose.yml`, dependencias del servidor | Señala verificación `docker build -t mystore ./server` (ejecutable con flag `--docker`) |
| **GitHub Action** | Modificación en `action.yml` | Alerta de seguridad: `action.yml` no debe modificarse sin encargo explícito |
| **Flujos de CI** | Cambios bajo `.github/workflows/` | Avisa para revisar los flujos y confirmar su ejecución en CI |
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
- `--no-tests`: Omite la ejecución de pruebas y conserva la revisión estática.
- `--base <ref>`: Compara contra una rama o commit específico (ej: `origin/master`, `HEAD~1`).
- `--staged`: Evalúa únicamente los cambios en el índice (`staged`).
- `--worktree`: Evalúa los cambios sin preparar y los ficheros sin seguimiento.
- `--files ruta1,ruta2`: Evalúa rutas de archivos relativas a la raíz del repositorio. Admite el prefijo `./` y separadores de Windows.
- `--docker`: Ejecuta también la compilación de la imagen Docker si el módulo de infraestructura está afectado.
- `--timeout <segundos>`: Cambia el límite por comando. Los valores predeterminados son 180 s para `go vet`, 300 s para `go test`, 1200 s para Gradle y 600 s para Docker.
- `--json`: Emite el resultado completo en JSON estructurado para herramientas o agentes.
- `--output <archivo.md>`: Guarda el informe generado en un archivo markdown.

## 3. Verificaciones de reglas del repositorio

El analizador revisa automáticamente:
- **`action.yml` protegido**: Advierte si se tocó la acción compartida.
- **Sin secretos ni rutas personales**: Busca tokens, claves privadas y rutas locales (`C:\Users\`, `/home/...`).
- **Tests para lógica nueva en Go**: Avisa si cambian ficheros Go del servidor sin cambios en `*_test.go`. Revisa manualmente si los cambios de lógica Kotlin incluyen pruebas en `android/core`.

## 4. Adjuntar resultados a la revisión

El script imprime un informe en Markdown. El veredicto indica si pasaron todas las pruebas requeridas, hubo fallos, quedaron verificaciones sin ejecutar, hay advertencias pendientes o bastó la revisión estática. Con cero archivos, el informe indica que no hay cambios que revisar (`NO_CHANGES` en JSON). Con HEAD desacoplado, la comparación usa `origin/master` o `master`. Si ambas referencias faltan, se requiere `--base`. Git y las pruebas fallidas producen un código de salida distinto de cero. Para detectar pruebas omitidas con `--json`, consulta el veredicto `INCOMPLETE` y los resultados `SKIPPED`. El agente revisor debe pegar o adjuntar el informe en el comentario de revisión de la PR.
