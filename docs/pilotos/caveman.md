# Piloto de Caveman con logs de Gradle

En dos fallos inducidos de MyStore, los resúmenes conservaron la tarea y la causa. El log del test pasó de 11 517 a 38 tokens y el de compilación de 484 a 30. Apliqué manualmente en Codex las reglas de la skill `caveman` según permite el piloto de la [issue #29](https://github.com/adriarroyo08/MyStore/issues/29).

## Licencia y dependencias

- La revisión evaluada de Caveman es `c1b12c1771c2314a7f2ea0ec7d503f50e323f6c4`. Desde la versión 3.0.0, la skill, la CLI y el proxy se publican bajo Apache-2.0. Las versiones anteriores conservan sus licencias originales. La documentación identifica avisos de terceros y conserva el aviso MIT de las contribuciones anteriores. Caveman Cloud es un servicio comercial separado. [Licencias](https://github.com/JuliusBrussee/caveman/blob/c1b12c1771c2314a7f2ea0ec7d503f50e323f6c4/LICENSING.md) · [Avisos](https://github.com/JuliusBrussee/caveman/blob/c1b12c1771c2314a7f2ea0ec7d503f50e323f6c4/NOTICE)
- La skill de voz es un fichero de instrucciones Markdown. Aplicar sus reglas manualmente solo requiere un agente que lea el log y el texto de la skill. El piloto usó Python 3.12 y `tiktoken==0.12.0` en un entorno temporal para la medición. Gradle 9.8.2, JDK 25 y Android SDK 37 ya estaban disponibles en el PC. [Skill](https://github.com/JuliusBrussee/caveman/blob/c1b12c1771c2314a7f2ea0ec7d503f50e323f6c4/skills/caveman/SKILL.md)
- La CLI que envuelve agentes requiere Node.js 22.13 o posterior y binarios Go auxiliares. El instalador es otro paquete y declara Node.js 18 o posterior y una dependencia de `@caveman-ai/cli`. El piloto usó solo las reglas de voz, sin activar Claude Code, instalar la CLI, iniciar el proxy ni configurar Caveman Cloud. Los logs se capturaron en el worktree y contienen rutas locales. La documentación del proyecto describe la telemetría de la CLI y el envío al proveedor configurado de los archivos usados con `/caveman-compress`. [CLI](https://github.com/JuliusBrussee/caveman/blob/c1b12c1771c2314a7f2ea0ec7d503f50e323f6c4/packages/cli/package.json) · [Instalador](https://github.com/JuliusBrussee/caveman/blob/c1b12c1771c2314a7f2ea0ec7d503f50e323f6c4/package.json) · [Privacidad](https://github.com/JuliusBrussee/caveman/blob/c1b12c1771c2314a7f2ea0ec7d503f50e323f6c4/README.md#privacy)

## Reproducción

1. En un checkout limpio de MyStore en `3079b6f`, configura `ANDROID_HOME` para el SDK local y crea `.caveman-pilot/` en la raíz. Desde `android/`, ejecuta `.\gradlew.bat :core:testDebugUnitTest --console=plain --no-daemon` como control. En el piloto salió con código 0.
2. En `android/core/src/test/java/dev/mystore/core/SampleSizeTest.kt`, guarda una copia del archivo y cambia el esperado de `exactMultiple` de `4` a `5`. Desde `android/`, captura ambas salidas con el comando siguiente y restaura el archivo antes de continuar. `--info` hace visible el detalle de la aserción.

   ```powershell
   cmd /d /c ".\gradlew.bat :core:testDebugUnitTest --tests dev.mystore.core.SampleSizeTest.exactMultiple --console=plain --info > ..\.caveman-pilot\test.log 2>&1"
   ```

3. Crea temporalmente `android/core/src/main/java/dev/mystore/core/CavemanPilot.kt` con este contenido.

   ```kotlin
   package dev.mystore.core

   internal fun cavemanPilot() = cavemanPilotMissingSymbol()
   ```

   Desde `android/`, ejecuta el siguiente comando. Después elimina el archivo temporal y ejecuta `.\gradlew.bat --stop`.

   ```powershell
   cmd /d /c ".\gradlew.bat :core:compileDebugKotlin --console=plain > ..\.caveman-pilot\compile.log 2>&1"
   ```

4. Aplica la skill de voz al contenido de cada log. Da el diagnóstico primero, conserva el nombre exacto de la tarea, los identificadores y la línea decisiva del error, y omite el relleno. Para reproducir la medición de los resúmenes de este piloto, guarda los dos bloques de resultados como `test.summary.txt` y `compile.summary.txt` en `.caveman-pilot/`, en UTF-8 sin BOM y con salto de línea final.
5. Desde la raíz, crea un entorno virtual temporal. Usa este recuento en ambos pares con `o200k_base` de `tiktoken` 0.12.0. La lectura UTF-8 normaliza CRLF a LF. El recuento incluye todo el log capturado y el texto del resumen. Las rutas, los tiempos, los identificadores de ejecución y el estado de la caché pueden cambiar los totales al repetir el piloto.

   ```powershell
   python -m venv .caveman-pilot/venv
   $pilotPython = '.caveman-pilot/venv/Scripts/python.exe'
   $env:TIKTOKEN_CACHE_DIR = Join-Path (Get-Location) '.caveman-pilot/tiktoken-cache'
   & $pilotPython -m pip install --no-cache-dir tiktoken==0.12.0
   & $pilotPython -c "from pathlib import Path; import tiktoken; e = tiktoken.get_encoding('o200k_base'); p = Path('.caveman-pilot'); [print(name, len(e.encode_ordinary((p / name).read_text(encoding='utf-8')))) for name in ('test.log', 'test.summary.txt', 'compile.log', 'compile.summary.txt')]"
   ```

   Elimina `.caveman-pilot/` al terminar. El piloto guardó los originales completos durante la comparación y eliminó los archivos temporales al terminar.

## Resultados

| Fallo inducido | Código de salida | Original | Resumen | Reducción | Tarea conservada | Causa conservada |
| --- | ---: | ---: | ---: | ---: | --- | --- |
| Aserción JUnit con `--info` | 1 | 11 517 | 38 | 99,67 % | Sí, `:core:testDebugUnitTest` | Sí, esperaba 5 y obtuvo 4 en `SampleSizeTest.exactMultiple` |
| Referencia Kotlin sin resolver | 1 | 484 | 30 | 93,80 % | Sí, `:core:compileDebugKotlin` | Sí, falta `cavemanPilotMissingSymbol` |

Resumen del test:

```text
:core:testDebugUnitTest FAILED. SampleSizeTest > exactMultiple FAILED (SampleSizeTest.kt:16).
java.lang.AssertionError: expected:<5> but was:<4>
```

Resumen de compilación:

```text
:core:compileDebugKotlin FAILED (CavemanPilot.kt:3:31).
Unresolved reference 'cavemanPilotMissingSymbol'.
```

La reducción mide el tamaño del resumen frente al log completo. El agente leyó el original en ambos casos, por lo que las cifras reflejan el volumen que recibiría quien leyera solo el resumen. Este diseño carece de un control con un resumen conciso convencional y de una medida del coste de sesión.

## Recomendación

No integrar Caveman en MyStore ni en Orca por ahora. Los dos resúmenes conservaron el diagnóstico, pero la comparación deja por medir la ventaja de la skill frente a pedir un resumen breve y el efecto sobre los tokens de entrada. La página de la skill publica su propia comparación con un control conciso y sitúa la diferencia del modo normal dentro del ruido de esa prueba. [Evaluación de la skill](https://github.com/JuliusBrussee/caveman/blob/c1b12c1771c2314a7f2ea0ec7d503f50e323f6c4/skills/caveman/README.md)

La prueba del proxy en Orca queda fuera de este piloto. Estimación de medio día a un día para configurar un workspace aislado, comprobar el arranque y el tráfico con Codex y Antigravity, repetir los fallos con y sin proxy, verificar la recuperación íntegra del original y medir los tokens de entrada y salida. La estimación depende de la compatibilidad de los agentes y de si Orca permite inyectar la configuración por workspace.
