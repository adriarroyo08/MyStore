#!/usr/bin/env bash
# Wrapper para la skill de revisión modular de MyStore.
# Detecta módulos afectados (Go server, Kotlin android, Docker, docs)
# y ejecuta las comprobaciones pertinentes según AGENTS.md.
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
PYTHON_CMD="python3"
if ! command -v python3 >/dev/null 2>&1; then
  PYTHON_CMD="python"
fi

exec "$PYTHON_CMD" "$SCRIPT_DIR/revisar.py" "$@"
