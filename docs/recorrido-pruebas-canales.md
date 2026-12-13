# Recorrido de prueba: de CI a la instalación por canal

Guía de verificación de punta a punta para publicar APKs con [la acción de MyStore](../action.yml), comprobar las notas de versión en los canales `stable` y `beta`, verificar la instalación y la siguiente actualización en móvil y Wear OS, y limpiar el estado local al terminar.

Todos los ejemplos usan nombres de paquete, URLs y tokens ficticios (`tienda.ejemplo.test`, `com.ejemplo.prueba`). No copies credenciales reales ni modifiques los workflows existentes del repositorio para hacer pruebas.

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
  uses: adriarroyo08/mystore@v1
  with:
    store-url: ${{ secrets.MYSTORE_URL }}     # p. ej. https://tienda.ejemplo.test
    token: ${{ secrets.MYSTORE_TOKEN }}
    apk: mobile/build/outputs/apk/release/*.apk
    channel: stable
    notes: |
      Versión inicial estable 1.0.0 (compilación 1).
      - Pantalla principal y ajustes básicos.

- name: Publicar APK Wear OS en canal estable
  uses: adriarroyo08/mystore@v1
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
  uses: adriarroyo08/mystore@v1
  with:
    store-url: ${{ secrets.MYSTORE_URL }}
    token: ${{ secrets.MYSTORE_TOKEN }}
    apk: mobile/build/outputs/apk/release/*.apk
    channel: beta
    notes: ${{ github.event.release.body }}  # p. ej. "- Nuevo selector de tema (beta 1)."

- name: Publicar APK Wear OS en canal beta
  uses: adriarroyo08/mystore@v1
  with:
    store-url: ${{ secrets.MYSTORE_URL }}
    token: ${{ secrets.MYSTORE_TOKEN }}
    apk: wear/build/outputs/apk/release/*.apk
    channel: beta
    notes: "Beta 1.1.0-beta.1 en reloj: ajuste de márgenes en pantalla redonda."
```

**Resultado esperado en el servidor:** en `GET /api/apps`, la versión estable sigue siendo `1.0.0` (`versionCode: 1`) y aparece el bloque `beta` con `versionCode: 2`, `versionName: "1.1.0-beta.1"`, sus propias `notes` y `apkUrl` apuntando a `/api/apps/<id>/beta/apk`. En el panel web se muestran ambas versiones bajo **Novedades**.

### Paso C: siguiente actualización (`versionCode` 3)

Para probar la siguiente actualización se pueden ensayar dos caminos con `versionCode: 3` (firmado con la misma clave):

1. **Nueva beta (`channel: beta`, `versionName: 1.1.0-beta.2`):** repite el paso B con `-PversionCode=3 -PversionName=1.1.0-beta.2` y nuevas notas (p. ej. `"Beta 2: corrección de cierre al girar."`). Sustituye la beta anterior (`versionCode` 2) y mantiene intacta la estable (`versionCode` 1).
2. **Promoción o nueva estable (`channel: stable`, `versionName: 1.1.0`):** sube con `channel: stable` y `-PversionCode=3 -PversionName=1.1.0` (o usa **Editar → Publicar como estable** en la web / `POST /api/apps/{id}/beta/promote` para promocionar la beta vigente). Al publicar una estable con `versionCode` igual o superior al de la beta, el servidor retira la beta vigente y mueve la estable anterior a `versions` (hasta 3 versiones previas).

> Si necesitas comprobar el comportamiento localmente sin tocar workflows de GitHub, puedes levantar un servidor temporal en Docker con datos efímeros (`MYSTORE_TOKEN=token-prueba-local`) y subir las APKs compiladas con `curl` usando exactamente los mismos campos (`apk`, `channel`, `notes`), como se describe en [`README.md`](../README.md#L149-L153).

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
3. **Siguiente actualización (`versionCode` 3, Paso C):**
   - Tras publicar el Paso C, recarga la lista en el móvil (o espera la ejecución periódica de `UpdateWorker`).
   - **Resultado esperado (si el Paso C fue `beta`):** solo los dispositivos con **Recibir betas** activado ven la actualización (`Nueva versión 1.1.0-beta.2` en la fila, badge en **Actualizaciones** y nuevas notas en **Novedades**). Quien mantiene **Recibir betas** desactivado sigue viendo `1.0.0` al día.
   - **Resultado esperado (si el Paso C fue `stable`):** la ven tanto quienes estaban en estable (pasan de `1` a `3`) como quienes estaban en beta (pasan de `2` a `3`), con las notas de `1.1.0` y con `1.0.0` conservada en **Versiones anteriores**.
   - Al pulsar **Actualizar** y confirmar, la app queda en `versionCode` 3 y el botón muestra **Abrir**.

### 3.2. En el reloj Wear OS ([`WearScreens.kt`](../android/wear/src/main/java/dev/mystore/wear/WearScreens.kt))

1. **Instalación inicial en canal estable (tras el Paso A y el Paso B):**
   - Abre MyStore en el reloj, entra en **Ajustes** y verifica que **Recibir betas** está **desactivado**.
   - Vuelve a la lista principal (`ListScreen`).
   - **Resultado esperado:** la app aparece con su versión estable `v1.0.0`; al entrar en la ficha, **Novedades** muestra las notas de `1.0.0`. Pulsa **Instalar**, confirma cuando Wear OS lo solicite y comprueba que el botón pasa a **Abrir**. (Si el reloj y el móvil están emparejados, también puedes enviarla desde la ficha del móvil con **Instalar en el reloj**).
2. **Activación del canal beta e instalación de la beta:**
   - En el reloj, ve a **Ajustes** y activa el interruptor **Recibir betas** (`Versiones de prueba`).
   - Vuelve a la lista.
   - **Resultado esperado:** la fila muestra `● Actualizar` en verde; la ficha presenta `v1.1.0-beta.1`, las notas beta en **Novedades** y `v1.0.0` en **Versiones anteriores** con el subtítulo `Desinstala para volver`.
   - Pulsa **Actualizar** y confirma.
   - **Resultado esperado:** se instala `versionCode` 2 y el botón vuelve a **Abrir**.
3. **Siguiente actualización (`versionCode` 3, Paso C):**
   - Vuelve a abrir MyStore en el reloj tras publicar el Paso C (o desliza desde **Ajustes** / reabre la app para refrescar la lista).
   - **Resultado esperado:** si el Paso C fue `beta`, aparece `● Actualizar` solo si **Recibir betas** está activo; si fue `stable`, aparece para ambos canales. Al entrar en la ficha, **Novedades** refleja el texto del Paso C, y tras pulsar **Actualizar** la app queda en `versionCode` 3 con el botón **Abrir**.

> **Nota sobre volver a la versión estable:** Android no permite instalar un `versionCode` inferior encima de uno superior (`Desinstala la app para volver a esta versión` en móvil / `Desinstala para volver` en reloj). Para regresar a `1.0.0` tras probar una beta `2`, desinstala la app primero, desactiva **Recibir betas** en **Ajustes** e instala de nuevo la versión estable.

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
   - Si levantaste un contenedor Docker local efímero para la prueba, páralo y elimina sus datos temporales:
     ```bash
     docker rm -f mystore-prueba
     rm -rf ./tmp-mystore-data
     ```

---

## Fuentes externas

- GitHub Docs, *Using secrets in GitHub Actions*: <https://docs.github.com/en/actions/how-tos/write-workflows/choose-what-workflows-do/use-secrets> (consultada el 2026-12-13).
- GitHub Docs, *Contexts* (`github.event.release.body`, `secrets`): <https://docs.github.com/en/actions/reference/workflows-and-actions/contexts> (consultada el 2026-12-13).
- Android Developers, *Version your app* (`versionCode` y `versionName`): <https://developer.android.com/studio/publish/versioning> (consultada el 2026-12-13).
- Android Developers, *PackageInstaller*: <https://developer.android.com/reference/android/content/pm/PackageInstaller> (consultada el 2026-12-13).
- Android Developers, *Manifest.permission (`REQUEST_INSTALL_PACKAGES`)*: <https://developer.android.com/reference/android/Manifest.permission#REQUEST_INSTALL_PACKAGES> (consultada el 2026-12-13).
- Android Developers, *Debug a Wear OS app* (`adb pair` y `adb connect` por Wi-Fi): <https://developer.android.com/training/wearables/get-started/debugging> (consultada el 2026-12-13).
