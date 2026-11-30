# Piloto de Skill de Revisión Modular para MyStore

- **Fecha:** 30 de noviembre de 2026
- **Issue relacionada:** [#26](https://github.com/adriarroyo08/MyStore/issues/26) (Propuesta de Radar basada en [affaan-m/ECC](https://github.com/affaan-m/ECC))
- **Objetivo:** Evaluar e implementar una skill de revisión (`revisar-cambios`) que identifique de forma determinista los módulos afectados por un cambio, ejecute las pruebas correspondientes (Go o Kotlin) y adjunte un informe estructurado a la revisión, homogeneizando el flujo entre Claude Code, Codex y Antigravity.

---

## 1. Contexto y Motivación

En MyStore conviven dos stacks diferenciados:
- Servidor Go (`server/`): verificado con `go vet ./... && go test ./...`.
- Aplicaciones Android y Wear OS en Kotlin + Compose (`android/`): verificadas con `gradlew :core:testDebugUnitTest assembleDebug`.
- Infraestructura Docker (`server/Dockerfile`, `docker-compose.yml`).

Hasta ahora, en el flujo manual habitual:
1. El revisor (Claude Code o Codex) debía inspeccionar manualmente el diff y deducir qué conjunto de comandos ejecutar según `AGENTS.md`.
2. El revisor decidía qué suites ejecutar. El piloto no midió ese flujo manual.
3. No existía verificación estática automatizada de las reglas críticas de `AGENTS.md` (como la protección de `action.yml`, la ausencia de rutas personales o credenciales y la exigencia de tests para nueva lógica).
4. El formato de informe de revisión difería significativamente entre agentes.

El piloto evalúa adaptar la filosofía modular de Everything Claude Code (ECC) mediante una skill local confinada al repositorio (`revisar-cambios`), ejecutable tanto por Claude Code (`.claude/skills/`) como por Codex / Antigravity (`.agents/skills/`).

---

## 2. Implementación del Piloto

Se ha estructurado la solución con:
1. **Analizador y ejecutor modular (`.claude/skills/revisar-cambios/revisar.py`):**
   - Detección precisa de módulos a partir de `git diff` o listas explícitas de ficheros:
     - `server/`: Go server (`go vet ./... && go test ./...`).
     - `android/`: Kotlin apps (`gradlew :core:testDebugUnitTest assembleDebug`).
     - `Dockerfile` / `docker-compose.yml`: infraestructura Docker (`docker build -t mystore ./server`).
     - `action.yml`: regla de protección estricta.
     - `docs/` / `*.md` / configs: revisión estática sin compilación innecesaria.
   - Medición precisa de tiempos de ejecución por suite y global.
   - Auditoría estática de reglas de `AGENTS.md`:
     - Advertencia ante modificaciones en `action.yml`.
     - Detección de patrones de secretos (tokens JWT, GitHub PAT, claves SSH) y rutas personales locales (`C:\Users\`, `/home/`).
     - Aviso ante adición o modificación de lógica Go sin tests unitarios asociados.
   - Informe Markdown y salida JSON que distinguen pruebas aprobadas, fallidas y omitidas, y revisiones estáticas.
   - Soporte para salida `--json`, modo `--dry-run`, `--no-tests` y comparación contra ramas base (`--base`).
2. **Wrapper Bash (`.claude/skills/revisar-cambios/revisar.sh`):**
   - Interfaz CLI estándar que delega en Python sin dependencias externas.
3. **Puntos de entrada de agentes:**
   - Claude Code: `.claude/skills/revisar-cambios/SKILL.md`
   - Codex / Antigravity: `.agents/skills/revisar-cambios/SKILL.md`
4. **Batería de pruebas unitarias automatizadas (`test_revisar.py`):**
   - Pruebas de clasificación, detección de cambios Git, reglas del repositorio, codificación de salida y veredictos.

---

## 3. Resultados del piloto

En la primera versión no se hicieron ejecuciones del mismo cambio con Claude Code y Codex ni se cronometró el flujo manual. Durante la revisión de la PR se hizo una ejecución con Codex en Windows y Python 3.13. No se hicieron ejecuciones con Claude Code ni con el flujo manual equivalente. Queda pendiente comparar la cobertura de las comprobaciones y el tiempo total de revisión.

Codex obtuvo los dos archivos del cambio real de [la PR #17](https://github.com/adriarroyo08/MyStore/pull/17) con `git diff --name-only c3349de^ c3349de` y los pasó mediante `--files`. La revisión leyó y probó el contenido del checkout actual de la PR #27.

| Archivos | Módulo detectado | Comprobaciones ejecutadas | Tiempo de las comprobaciones |
|---|---|---|---:|
| `server/api.go`, `server/api_test.go` | Servidor | `go vet ./...` y `go test ./...` pasaron. Go reutilizó resultados de pruebas de su caché. El análisis estático no emitió avisos. | 48,28 s |

El informe dio `APROBADO`. El tiempo corresponde a los comandos Go y no incluye el tiempo de revisión del agente.

---

## 4. Análisis de Viabilidad y Seguridad

1. **Compatibilidad y Dependencias:**
   - No requiere instalar dependencias adicionales ni paquetes de terceros (utiliza exclusivamente la biblioteca estándar de Python 3 y herramientas nativas del entorno: git, go, gradle, bash).
   - La suite de regresión se verificó en Windows con Python 3.13 sin `PYTHONUTF8`. La skill contempla `gradlew.bat` en Windows y `./gradlew` en Unix.
2. **Licencia:**
   - La propuesta de referencia ([affaan-m/ECC](https://github.com/affaan-m/ECC)) utiliza licencia MIT, plenamente compatible con la licencia MIT de MyStore.
3. **Permisos y Seguridad de Datos:**
   - Opera estrictamente en modo local y solo lectura sobre el diff del árbol Git. No realiza peticiones de red externas, no requiere API keys ni tokens.
4. **Aislamiento de Memoria y Worktrees:**
   - A diferencia de configuraciones globales de ECC en el home del usuario que pueden mezclar estado entre proyectos, esta implementación queda totalmente aislada dentro de las carpetas `.claude/skills/` y `.agents/skills/` de MyStore, garantizando aislamiento estricto por repositorio y worktree de Orca.

---

## 5. Cómo Reproducir el Piloto

1. Ejecutar las pruebas unitarias del analizador:
   ```bash
   python .claude/skills/revisar-cambios/test_revisar.py
   ```
2. Reproducir la selección de archivos del cambio de servidor usado en el piloto:
   ```bash
   python .claude/skills/revisar-cambios/revisar.py --files "server/api.go,server/api_test.go"
   ```
3. Ejecutar la revisión sobre los cambios del worktree actual:
   ```bash
   bash .claude/skills/revisar-cambios/revisar.sh --worktree
   ```

---

## 6. Recomendación y Esfuerzo Restante

Mantener la skill como piloto. La ejecución con Codex confirma la selección de la suite Go para el cambio probado. Antes de recomendar su integración definitiva queda ejecutar ese mismo alcance con Claude Code y medir el flujo manual. La comparación debe registrar las comprobaciones que cubrió cada ejecución, el estado de las cachés y el tiempo total. El esfuerzo de esas ejecuciones queda por medir.
