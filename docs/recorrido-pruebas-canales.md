# Recorrido de prueba: de CI a la instalación por canal

Guía de verificación de punta a punta para publicar APKs con [la acción de MyStore](../action.yml), comprobar las notas de versión en los canales `stable` y `beta`, verificar la instalación y la siguiente actualización en móvil y Wear OS, y limpiar el estado local al terminar.

Todos los ejemplos usan nombres de paquete, URLs y tokens ficticios (`tienda.ejemplo.test`, `com.ejemplo.prueba`). No copies credenciales reales ni modifiques los workflows existentes del repositorio para hacer pruebas.

Los ejemplos fijan `adriarroyo08/mystore@v1.1.0`, la versión que incorpora el
input opcional `channel`. Si se omite, la acción publica en `stable`; con
`channel: beta`, publica una beta sin sustituir la estable.

---

## 1. Contraste de campos con `action.yml`

Antes de preparar una prueba desde CI, conviene contrastar cada campo con la definición real de [`action.yml`](../action.yml):

| Concepto | Campo en `action.yml` | Obligatorio | Valor por defecto | Cómo llega al servidor |
|---|---|---|---|---|
| URL de la tienda | `store-url` | Sí | — | Se pasa a `curl` como destino `${STORE_URL%/}/api/apps` (usa `${{ secrets.MYSTORE_URL }}`). |
| Token de subida | `token` | Sí | — | Cabecera `Authorization: Bearer $TOKEN` (usa `${{ secrets.MYSTORE_TOKEN }}`). |
| Fichero APK | `apk` | Sí | — | Patrón glob que debe coincidir con **exactamente un** fichero (`-F "apk=@$apk"`). |
| Notas de versión | `notes` | No | `""` | Se envía por entrada estándar (`-F "notes=<-" <<< "$NOTES"`), por lo que admite texto multilínea o valores que empiecen por `@` sin que `curl` los interprete como ruta (comprobado en [`.github/workflows/ci.yml`](../.github/workflows/ci.yml)). |
| Canal | `channel` | No | `stable` | Campo multipart `channel`. [El servidor](../server/api.go) solo admite `""`, `stable` o `beta` (otro valor devuelve HTTP `400`). |
| Firma opcional | `keystore-base64`, `keystore-password`, `key-alias`, `key-password` | No | `""`, `android`, `androiddebugkey`, `""` | Si `keystore-base64` no está vacío, refirma la APK con `apksigner` antes de subirla. |
| **Versión** (`versionCode`, `versionName`) | *(sin input propio)* | — | — | **No existe un campo `version` en `action.yml`.** [`ParseAPK`](../server/apk.go) extrae `versionCode` y `versionName` directamente del `AndroidManifest.xml` de la APK (y clasifica `-phone` o `-watch` según `<uses-feature android:name="android.hardware.type.watch">`). |

Reglas clave del servidor ([`store.go`](../server/store.go)) que afectan al recorrido:

- La primera publicación de una app debe ir al canal `stable`. Subir a `beta` sin una estable previa devuelve `404`.
- El `versionCode` debe ser **estrictamente mayor** que el publicado en ese canal (y en `beta`, mayor también que el de la estable vigente); si no, devuelve `409`.
- Todas las subidas de una misma app (`-phone` o `-watch`) deben compartir el certificado de firma SHA-256; si cambia, devuelve `409`.
- Si una app tiene versión de móvil y de reloj, se ejecuta un paso de la acción por cada APK porque `apk` exige un único fichero.

---

## 2. Ejemplos ficticios desde CI (sin editar workflows reales)

En proyectos que compilan con Gradle (como [`android/mobile/build.gradle.kts`](../android/mobile/build.gradle.kts) y [`android/wear/build.gradle.kts`](../android/wear/build.gradle.kts)), la versión se fija al compilar la APK (por ejemplo con `-PversionCode` y `-PversionName`) y después se pasa a la acción junto con `channel` y `notes`.

### Paso A: publicación inicial en canal `stable` (`1.0.0`, `versionCode` 1)

```yaml
# Ejemplo ficticio para un repositorio consumidor; no editar los workflows de MyStore.
- name: Compilar APKs estables v1.0.0
  run: ./gradlew assembleRelease -PversionCode=1 -PversionName=1.0.0

- name: Publicar APK móvil en canal estable
  uses: adriarroyo08/mystore@v1.1.0
  with:
    store-url: ${{ secrets.MYSTORE_URL }}     # p. ej. https://tienda.ejemplo.test
    token: ${{ secrets.MYSTORE_TOKEN }}
    apk: mobile/build/outputs/apk/release/*.apk
    channel: stable
    notes: |
      Versión inicial estable 1.0.0 (compilación 1).
      - Pantalla principal y ajustes básicos.

- name: Publicar APK Wear OS en canal estable
  uses: adriarroyo08/mystore@v1.1.0
  with:
    store-url: ${{ secrets.MYSTORE_URL }}
    token: ${{ secrets.MYSTORE_TOKEN }}
    apk: wear/build/outputs/apk/release/*.apk
    channel: stable
    notes: |
      Versión inicial estable 1.0.0 para reloj.
```

**Resultado esperado en el servidor:** se crean `com.ejemplo.prueba-phone` y `com.ejemplo.prueba-watch` con `versionCode: 1`, `versionName: "1.0.0"`, `notes` con el texto enviado y sin objeto `beta`.

### Paso B: publicación de prueba en canal `beta` (`1.1.0-beta.1`, `versionCode` 2)

```yaml
# Ejemplo ficticio: sube la beta sin sustituir a la versión estable.
- name: Compilar APKs beta v1.1.0-beta.1
  run: ./gradlew assembleRelease -PversionCode=2 -PversionName=1.1.0-beta.1

- name: Publicar APK móvil en canal beta
  uses: adriarroyo08/mystore@v1.1.0
  with:
    store-url: ${{ secrets.MYSTORE_URL }}
    token: ${{ secrets.MYSTORE_TOKEN }}
    apk: mobile/build/outputs/apk/release/*.apk
    channel: beta
    notes: ${{ github.event.release.body }}  # p. ej. "- Nuevo selector de tema (beta 1)."

- name: Publicar APK Wear OS en canal beta
  uses: adriarroyo08/mystore@v1.1.0
  with:
    store-url: ${{ secrets.MYSTORE_URL }}
    token: ${{ secrets.MYSTORE_TOKEN }}
    apk: wear/build/outputs/apk/release/*.apk
    channel: beta
    notes: "Beta 1.1.0-beta.1 en reloj: ajuste de márgenes en pantalla redonda."
```

**Resultado esperado en el servidor:** en `GET /api/apps`, la versión estable sigue siendo `1.0.0` (`versionCode: 1`) y aparece el bloque `beta` con `versionCode: 2`, `versionName: "1.1.0-beta.1"`, sus propias `notes` y `apkUrl` apuntando a `/api/apps/<id>/beta/apk`. En el panel web se muestran ambas versiones bajo **Novedades**.

### Paso C: siguiente actualización o promoción

Antes de continuar, completa los pasos 1 y 2 de las secciones 3.1 y 3.2 en ambos dispositivos. Después elige **una** de estas alternativas para las dos APKs. Firma las nuevas compilaciones con la misma clave que antes.

1. **Nueva beta:** repite el paso B con `channel: beta`, `-PversionCode=3 -PversionName=1.1.0-beta.2` y nuevas notas. Sustituye la beta 2 y mantiene la estable 1.
2. **Nueva estable:** repite el paso A con `channel: stable`, `-PversionCode=3 -PversionName=1.1.0` y nuevas notas. La estable 3 supera a la beta 2 y el servidor retira la beta.
3. **Promoción de la beta del paso B:** usa **Editar → Publicar como estable** o `POST /api/apps/{id}/beta/promote` para cada app. [`PromoteBeta`](../server/store.go) reutiliza la APK y sus notas. La estable pasa a ser `1.1.0-beta.1` (`versionCode` 2) y desaparece el bloque `beta`.

En las dos últimas alternativas, el servidor conserva la estable 1 en `versions` (por defecto, hasta tres versiones anteriores).

### Prueba local opcional del servidor

Desde la raíz del repositorio, crea un contenedor con un volumen anónimo para los datos. Este ejemplo solo escucha en el PC. Para probar con dispositivos, usa una tienda de pruebas accesible desde ambos.

```bash
docker build -t mystore-prueba ./server
docker run -d --rm --name mystore-prueba -p 127.0.0.1:8080:8080 -e MYSTORE_TOKEN=token-prueba-local mystore-prueba
```

El [ejemplo de curl del README](../README.md#L149-L153) envía `apk` y `notes` y omite `channel`, por lo que publica en estable. Para reproducir los pasos A y B, ejecuta este ejemplo por cada APK firmada y cambia el fichero, las notas y el canal (`-F channel=beta` para el paso B).

```bash
curl -H "Authorization: Bearer token-prueba-local" -F apk=@app-release.apk -F notes="Versión inicial" -F channel=stable http://127.0.0.1:8080/api/apps
```

---

## 3. Comprobación de instalación y actualización en móvil y reloj

### Requisitos previos en los dispositivos

- **Móvil:** app MyStore instalada y conectada a la URL del servidor de pruebas; permiso de **Instalar apps desconocidas** concedido para MyStore (`REQUEST_INSTALL_PACKAGES`). Si quieres probar avisos en segundo plano (cada 6 horas mediante `UpdateWorker`), concede también el permiso de notificaciones en Android 13+.
- **Reloj (Wear OS):** app MyStore instalada (la primera vez por Wi-Fi con `adb pair` y `adb connect`, como indica [`README.md`](../README.md#L169-L184)), conectada a la misma tienda y con permiso de **Instalar apps desconocidas** aceptado en el reloj.
- **Consistencia:** no tener instalada previamente `com.ejemplo.prueba` con una firma distinta ni con un `versionCode` superior al que vas a probar.

### 3.1. En el móvil ([`SetupScreen.kt`](../android/mobile/src/main/java/dev/mystore/mobile/SetupScreen.kt), [`DetailScreen.kt`](../android/mobile/src/main/java/dev/mystore/mobile/DetailScreen.kt))

1. **Instalación inicial en canal estable (tras el Paso A y el Paso B):**
   - Abre MyStore → icono de **Ajustes** → comprueba que **Recibir betas** está **desactivado**.
   - Vuelve a la lista y desliza hacia abajo para recargar.
   - **Resultado esperado:** ves la app en su versión estable (`1.0.0`). Al abrir su ficha, en **Novedades** aparece `Versión 1.0.0` con las notas estables (no las de la beta). Pulsa **Instalar**, confirma en el diálogo del sistema (`PackageInstaller`) y espera a que el botón cambie a **Abrir** (y aparezca **Desinstalar**).
2. **Activación del canal beta e instalación de la beta:**
   - Ve a **Ajustes → Actualizaciones** y activa **Recibir betas** (`changeBeta(true)` recarga la lista al instante).
   - **Resultado esperado:** [`parseApps`](../android/core/src/main/java/dev/mystore/core/Models.kt#L49-L79) sustituye la versión mostrada por la beta (`1.1.0-beta.1`; si `versionName` no incluyera `"beta"`, la app añade el sufijo `" beta"`), mueve la `1.0.0` a **Versiones anteriores**, actualiza **Novedades** con las notas de la beta y muestra **Actualizar** (también en el filtro **Actualizaciones** y en la tarjeta **Actualizaciones disponibles**).
   - Pulsa **Actualizar** y acepta la instalación.
   - **Resultado esperado:** se instala `versionCode` 2 encima de `1` sin perder datos; el botón vuelve a **Abrir** y en **Información → Versión** figura `1.1.0-beta.1 (2)`.
3. **Actualización o promoción (paso C):**
   - Tras publicar el Paso C, recarga la lista en el móvil.
   - **Resultado esperado (si el Paso C fue `beta`):** solo los dispositivos con **Recibir betas** activado ven la actualización (`Nueva versión 1.1.0-beta.2` en la fila, badge en **Actualizaciones** y nuevas notas en **Novedades**). Quien mantiene **Recibir betas** desactivado sigue viendo `1.0.0` al día.
   - **Resultado esperado (nueva estable 3):** la ven tanto quienes estaban en estable (pasan de `1` a `3`) como quienes estaban en beta (pasan de `2` a `3`), con las notas de `1.1.0` y con `1.0.0` conservada en **Versiones anteriores**.
   - En ambas subidas, si se ofrece **Actualizar**, pulsa y confirma. La app queda en `versionCode` 3 y el botón muestra **Abrir**.
   - **Promoción:** quien tenga la estable 1 puede actualizar a `1.1.0-beta.1` (2) incluso con las betas desactivadas. Quien ya instaló la beta 2 ve **Abrir** sin otra actualización.

### 3.2. En el reloj Wear OS ([`WearScreens.kt`](../android/wear/src/main/java/dev/mystore/wear/WearScreens.kt))

1. **Instalación inicial en canal estable (tras el Paso A y el Paso B):**
   - Abre MyStore en el reloj, entra en **Ajustes** y verifica que **Recibir betas** está **desactivado**.
   - Vuelve a la lista principal (`ListScreen`).
   - **Resultado esperado:** la app aparece en la lista por su nombre (sin el número de versión ni indicador de actualización); al entrar en la ficha se muestra `v1.0.0` y **Novedades** presenta `Versión 1.0.0` con las notas estables. Pulsa **Instalar**, confirma cuando Wear OS lo solicite y comprueba que el botón pasa a **Abrir**. (Si el reloj y el móvil están emparejados, también puedes enviarla desde la ficha del móvil con **Instalar en el reloj**).
2. **Activación del canal beta e instalación de la beta:**
   - En el reloj, ve a **Ajustes** y activa el interruptor **Recibir betas** (`Versiones de prueba`).
   - Vuelve a la lista.
   - **Resultado esperado:** la fila muestra `● Actualizar` en verde; la ficha presenta `v1.1.0-beta.1`, las notas beta en **Novedades** y `v1.0.0` en **Versiones anteriores** con el subtítulo `Instalada`.
   - Pulsa **Actualizar** y confirma.
   - **Resultado esperado:** se instala `versionCode` 2 y el botón vuelve a **Abrir**. Ahora la entrada de `v1.0.0` indica `Desinstala para volver`.
3. **Actualización o promoción (paso C):**
   - Tras el paso C, deja MyStore en segundo plano y vuelve a abrirla para recargar la lista (`onResume`). Cambiar **Recibir betas** también recarga la lista. Deslizar desde **Ajustes** solo vuelve a la lista.
   - **Resultado esperado:** si el Paso C fue `beta`, aparece `● Actualizar` solo si **Recibir betas** está activo; si subiste la estable 3, aparece para ambos canales. Al entrar en la ficha, **Novedades** refleja el texto del Paso C, y tras pulsar **Actualizar** la app queda en `versionCode` 3 con el botón **Abrir**.
   - **Promoción:** con la versión 1 instalada aparece `● Actualizar` en ambos canales para instalar la 2. Con la beta 2 ya instalada, la ficha muestra **Abrir**.

> **Nota sobre volver a la versión estable:** Android no permite instalar un `versionCode` inferior encima de uno superior (`Desinstala la app para volver a esta versión` en móvil / `Desinstala para volver` en reloj). Si la estable sigue siendo `1.0.0`, para regresar a ella tras probar la beta 2, desinstala la app primero, desactiva **Recibir betas** en **Ajustes** e instala de nuevo la versión estable.

---

## 4. Limpieza local al terminar las pruebas

Ejecuta estos pasos para no dejar APKs de prueba, caché ni configuración temporal en los dispositivos o en tu equipo:

1. **En móvil y reloj:**
   - En MyStore, entra en la ficha de la app de prueba y pulsa **Desinstalar** (o desde terminal con ADB: `adb uninstall com.ejemplo.prueba`).
   - Entra en **Ajustes** y desactiva **Recibir betas** si el dispositivo no va a quedarse en el canal beta.
   - En **Ajustes → Almacenamiento** (en móvil) o en **Ajustes → Borrar APKs guardadas** (en reloj), limpia la caché local de APKs descargadas (`files/apks/`).
   - Si apuntaste la app a un servidor local temporal, vuelve a guardar la URL de tu tienda en **Ajustes → Tienda**.
2. **En la conexión ADB (si usaste depuración inalámbrica con el reloj):**
   ```bash
   adb disconnect
   ```
3. **En el servidor de pruebas:**
   - Si usaste un servidor existente de pruebas y quieres retirar la app o solo la beta ficticia:
     ```bash
     # Retirar solo la beta (sustituye <id> por p. ej. com.ejemplo.prueba-phone o -watch)
     curl -X DELETE -H "Authorization: Bearer $MYSTORE_TOKEN" \
       https://tienda.ejemplo.test/api/apps/<id>/beta

     # O borrar toda la app de prueba
     curl -X DELETE -H "Authorization: Bearer $MYSTORE_TOKEN" \
       https://tienda.ejemplo.test/api/apps/<id>
     ```
   - Si creaste el contenedor de la sección 2, páralo. Docker lo elimina junto con su volumen anónimo gracias a `--rm`.
     ```bash
     docker stop mystore-prueba
     ```

---

## Fuentes externas

- GitHub Docs, *Using secrets in GitHub Actions*: <https://docs.github.com/en/actions/how-tos/write-workflows/choose-what-workflows-do/use-secrets> (consultada el 2026-12-13).
- GitHub Docs, *Contexts* (`github.event.release.body`, `secrets`): <https://docs.github.com/en/actions/reference/workflows-and-actions/contexts> (consultada el 2026-12-13).
- Android Developers, *Version your app* (`versionCode` y `versionName`): <https://developer.android.com/studio/publish/versioning> (consultada el 2026-12-13).
- Android Developers, *PackageInstaller*: <https://developer.android.com/reference/android/content/pm/PackageInstaller> (consultada el 2026-12-13).
- Android Developers, *Manifest.permission (`REQUEST_INSTALL_PACKAGES`)*: <https://developer.android.com/reference/android/Manifest.permission#REQUEST_INSTALL_PACKAGES> (consultada el 2026-12-13).
- Android Developers, *Debug a Wear OS app* (`adb pair` y `adb connect` por Wi-Fi): <https://developer.android.com/training/wearables/get-started/debugging> (consultada el 2026-12-13).
