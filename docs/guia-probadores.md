# Guía de instalación y actualización para probadores

Esta guía está pensada para quien solo va a **instalar y probar** una app distribuida con MyStore en un móvil Android y, opcionalmente, en un reloj Wear OS, sin compilar código ni administrar el servidor.

Todas las direcciones y nombres de este documento son ejemplos ficticios (`https://tienda.ejemplo.test`, `com.ejemplo.app`, `mystore-wear.apk`). Sustitúyelos por la URL y el APK que te hayan facilitado.

> **Aviso sobre privacidad del canal beta:** activar el canal beta **no hace privadas las descargas**. En MyStore, cualquiera que conozca la URL de la tienda puede ver el catálogo y descargar tanto la versión estable como la beta. Si necesitas restringir el acceso a las betas, la tienda entera debe estar protegida (por ejemplo, mediante VPN o un control de acceso delante del servidor).

## Requisitos

- La **URL de la tienda** (por ejemplo, `https://tienda.ejemplo.test`). No hace falta usuario ni token para ver ni descargar apps.
- **Móvil:** Android 11 (API 30) o superior (`minSdk = 30`).
- **Reloj (opcional):** Wear OS 3 (Android 11, API 30) o superior (`minSdk = 30`).
- **Solo para la primera instalación en el reloj:** un ordenador conectado a la misma red Wi-Fi que el reloj con **Android Debug Bridge (`adb`) versión 30.0.0 o superior** (incluido en [Android SDK Platform-Tools](https://developer.android.com/studio/releases/platform-tools)) y el **APK ya compilado** de MyStore para reloj (por ejemplo, `mystore-wear.apk`).

---

## 1. Instalar MyStore en el móvil

1. Abre la URL de la tienda (`https://tienda.ejemplo.test`) en el navegador del móvil.
2. Localiza **MyStore** con la etiqueta `móvil` y pulsa **Descargar**.
3. Abre la APK descargada. Si Android lo pide, concede el permiso de **instalar apps desconocidas** al navegador (Android gestiona este permiso por app desde Android 8.0; ver [`REQUEST_INSTALL_PACKAGES`](https://developer.android.com/reference/android/Manifest.permission#REQUEST_INSTALL_PACKAGES) y [`ACTION_MANAGE_UNKNOWN_APP_SOURCES`](https://developer.android.com/reference/android/provider/Settings#ACTION_MANAGE_UNKNOWN_APP_SOURCES)).
4. Abre **MyStore**. En la pantalla **Conecta tu tienda**, escribe la dirección en el campo **URL de la tienda** (si omites `http://` o `https://`, la app añade `https://` automáticamente) y pulsa **Conectar**.
5. Si tienes Android 13 o superior, la app te pedirá permiso de notificaciones una sola vez para avisarte cuando haya actualizaciones.

Para instalar una app desde el catálogo:

1. Búscala en la lista o con el campo **Buscar en tu tienda** y entra en su ficha.
2. Pulsa **Instalar**. La primera vez, MyStore te llevará a los ajustes del sistema para permitirle **instalar apps desconocidas**; actívalo, vuelve atrás y pulsa **Instalar** de nuevo.
3. Confirma la instalación en el diálogo del sistema. Cuando termine, el botón cambiará a **Abrir**.

A partir de entonces, la propia app **MyStore** también aparecerá en la lista para actualizarse como las demás.

### Si la app ya está instalada desde otro sitio (conflicto de firma)

Android solo actualiza una app si la nueva APK está firmada con la misma clave (o con una cuya [rotación de clave](https://source.android.com/docs/security/features/apksigning/v3) declare la anterior) que la instalada ([*Sign your app*](https://developer.android.com/studio/publish/app-signing)). Una app instalada desde **Google Play** (también desde una beta cerrada) u otra fuente, o compilada en local, puede estar firmada con otra clave que la que publica MyStore. En ese caso la instalación falla en el móvil o en el reloj con el aviso:

> Conflicto con la app ya instalada (normalmente, otra firma). Desinstálala antes de instalar esta.

Para resolverlo, **desinstala la app** (ver [Desinstalar](#6-desinstalar)) y vuelve a instalarla desde MyStore. **Desinstalar borra sus datos locales**: antes, guarda o sincroniza lo que quieras conservar.

---

## 2. Primera instalación en el reloj (Wear OS)

El reloj no incluye navegador para descargar APKs, así que la **primera** instalación de MyStore se hace una sola vez por Wi-Fi con `adb`. Las siguientes actualizaciones (y las apps que instales después) se gestionan directamente desde el reloj.

> **Nota sobre la depuración:** en Wear OS 3 y posteriores ya no se admite la depuración por Bluetooth; usa depuración inalámbrica por Wi-Fi ([Android Developers, *Debug a Wear OS app*](https://developer.android.com/training/wearables/get-started/debugging)).

### 2.1. Conseguir el APK ya compilado

Necesitas el fichero `.apk` ya compilado de MyStore para reloj (no hace falta compilar el proyecto ni buscar en carpetas `build/outputs`):

- Puedes descargarlo en el ordenador desde `https://tienda.ejemplo.test`, buscando **MyStore** con la etiqueta `reloj` y pulsando **Descargar**.
- O bien usar el fichero `.apk` ya compilado que te haya entregado quien mantiene la tienda (por ejemplo, `mystore-wear.apk`).

Comprueba la versión de `adb` instalada en el ordenador (debe ser 30.0.0 o superior):

```bash
adb version
```

### 2.2. Activar opciones de desarrollador y depuración inalámbrica

Según la documentación oficial ([*Debug Wear OS over Wi-Fi*](https://developer.android.com/training/wearables/get-started/debug-wifi) y [*Configure on-device developer options*](https://developer.android.com/studio/debug/dev-options#enable)):

1. En el reloj, activa las **Opciones de desarrollador** (si aún están ocultas, consulta [Tropiezos habituales](#25-tropiezos-habituales)).
2. Ve a **Ajustes → Opciones de desarrollador**.
3. Activa **Depuración ADB**.
4. Activa **Depuración inalámbrica**. Cuando aparezca el aviso de confirmación, pulsa **Permitir** o **Permitir siempre en esta red**.

### 2.3. Vincular e instalar (una sola vez)

Asegúrate de que el reloj y el ordenador estén conectados a la **misma red Wi-Fi**.

1. En el reloj, ve a **Ajustes → Opciones de desarrollador → Depuración inalámbrica → Vincular dispositivo nuevo**.
2. Deja esa pantalla abierta en el reloj: mostrará un **código de vinculación Wi-Fi**, una **dirección IP** y un **puerto de vinculación**.
3. En la terminal del ordenador, vincula el reloj con ese puerto de vinculación:

   ```bash
   adb pair <ip>:<puerto-de-vinculación>
   ```

   Cuando te lo pida, escribe el código de vinculación que muestra el reloj. Si funciona, verás `Successfully paired to <ip>:<puerto-de-vinculación>`.

4. Vuelve a la pantalla principal de **Depuración inalámbrica** en el reloj (fuera de **Vincular dispositivo nuevo**) y anota la **dirección IP** y el **puerto de conexión**. Este puerto suele ser distinto al de vinculación.
5. Conecta e instala el APK ya compilado:

   ```bash
   adb connect <ip>:<puerto-de-conexión>
   adb devices
   adb install mystore-wear.apk
   ```

   Si `adb devices` muestra más de un dispositivo (por ejemplo, el móvil y el reloj), indica el reloj explícitamente con `-s`:

   ```bash
   adb -s <ip>:<puerto-de-conexión> install mystore-wear.apk
   ```

6. Cuando termine la instalación, cierra la conexión temporal si ya no necesitas `adb`:

   ```bash
   adb disconnect
   ```

   Desactiva también **Depuración inalámbrica** en el reloj cuando acabes si no la usas habitualmente.

### 2.4. Primer arranque en el reloj

1. Abre **MyStore** en el reloj.
2. En la pantalla **Conectar**, escribe la URL de la tienda (por ejemplo, `https://tienda.ejemplo.test`) en el campo de texto y pulsa la flecha de enviar del teclado o el botón **Conectar**.
3. Para instalar una app, tócala en la lista y pulsa **Instalar**. La primera vez, Wear OS te pedirá permitir **instalar apps desconocidas** para MyStore; acéptalo y vuelve a pulsar **Instalar**.
4. Si tienes el móvil y el reloj emparejados con MyStore instalado en ambos (con el mismo identificador de paquete y la misma firma), desde la ficha de una app en el móvil también aparecerá el botón **Instalar en el reloj** cuando exista versión de reloj.

### 2.5. Tropiezos habituales

#### Opciones de desarrollador ocultas

En Android 4.2 y posteriores, **Opciones de desarrollador** no aparece por defecto. Para mostrarla, toca **7 veces** el **Número de compilación** hasta ver el mensaje de que ya eres desarrollador ([*Configure on-device developer options*](https://developer.android.com/studio/debug/dev-options#enable)):

- **Google Pixel Watch:** **Ajustes → Sistema → Acerca de → Versiones → Número de compilación**.
- **Otros relojes Wear OS (por ejemplo, Samsung Galaxy Watch):** el nombre y la ruta de los menús pueden variar según el fabricante (por ejemplo, bajo **Acerca del reloj → Información de software**). Busca el número de compilación o versión de software y tócalo 7 veces.
- Vuelve atrás en **Ajustes** y encontrarás **Opciones de desarrollador**.

#### Código de vinculación caducado o rechazado

- El código y el puerto de vinculación cambian cada vez que cierras el aviso o se bloquea la pantalla. Entra de nuevo en **Vincular dispositivo nuevo**, **mantén esa pantalla abierta** en el reloj y ejecuta `adb pair <ip>:<puerto-de-vinculación>` con el puerto e IP actuales.
- No confundas el **puerto de vinculación** (el que aparece dentro de **Vincular dispositivo nuevo**) con el **puerto de conexión** (el que aparece en la pantalla anterior de **Depuración inalámbrica**): el primero es solo para `adb pair` y el segundo para `adb connect` ([*Debug Wear OS over Wi-Fi*](https://developer.android.com/training/wearables/get-started/debug-wifi)).
- Si sigue fallando, desactiva y vuelve a activar **Depuración inalámbrica** en el reloj, y reinicia el servidor ADB en el ordenador:

  ```bash
  adb kill-server
  adb start-server
  ```

#### El reloj está en otra red Wi-Fi (o la red bloquea conexiones entre dispositivos)

- Comprueba que el reloj **y** el ordenador están en la **misma red Wi-Fi**. Ten en cuenta que muchos relojes se desconectan de Wi-Fi al ahorrar batería o usan el enlace del móvil si no están activos en esa pantalla.
- En redes de empresa, universidad, hotel o redes de invitados suele estar activo el **aislamiento de clientes / puntos de acceso** (*access point isolation*), que impide que el ordenador vea al reloj aunque compartan nombre de red. La solución oficial recomendada es conectar ambos dispositivos a un **punto de acceso móvil (hotspot)** temporal ([*Debug Wear OS over Wi-Fi*](https://developer.android.com/training/wearables/get-started/debug-wifi)).
- Si no sabes si la red permite el descubrimiento automático por mDNS (que usa `adb` para detectar dispositivos inalámbricos), puedes comprobarlo con `adb mdns track-services --proto-text` ([*Android Debug Bridge (adb)*](https://developer.android.com/tools/adb)).

---

## 3. Activar «Recibir betas»

Una **beta** es una versión de prueba más reciente que la estable, que no la sustituye. Quien no active el ajuste seguirá viendo solo la versión estable.

Recuerda que **el canal beta no es privado**: cualquiera con la URL de la tienda puede descargar la beta.

### En el móvil

1. En la pantalla principal de MyStore, toca el icono de **Ajustes** (arriba a la derecha).
2. En el grupo **Actualizaciones**, activa el interruptor **Recibir betas** (*Versiones de prueba de las apps que las tengan*).
3. La lista se recarga al instante. Si una app tiene beta publicada, verás su versión beta en la ficha (si el nombre de versión no contiene la palabra `"beta"`, la app añade el sufijo ` beta`) y la versión estable pasa al apartado **Versiones anteriores** con el texto `Estable · Versión <versionName>`.

### En el reloj

1. Desplázate hasta el final de la lista de MyStore y pulsa **Ajustes**.
2. Activa el interruptor **Recibir betas** (subtítulo **Versiones de prueba**).
3. La lista se recarga al instante. Desliza hacia la derecha (o pulsa atrás) para volver a la lista y verás la versión beta marcada con `● Actualizar` en verde si es más reciente que la instalada. En la ficha, la estable vigente aparece bajo **Versiones anteriores** como `Estable · v<versionName>`.

---

## 4. Actualizar apps

MyStore comprueba actualizaciones en segundo plano cada **6 horas** si tiene conexión y muestra una notificación con el título **Actualizaciones disponibles** cuando hay alguna nueva (si concediste el permiso de notificaciones). También recarga el catálogo cada vez que vuelves a abrir la app.

### En el móvil

- **Manual:** desliza hacia abajo en la lista para recargar. Puedes pulsar el filtro **Actualizaciones** o usar la tarjeta **Actualizaciones disponibles → Actualizar todo** para actualizar varias a la vez. En cada app o en su ficha pulsa **Actualizar** y confirma en el diálogo del sistema.
- **Automática (opcional):** en **Ajustes → Actualizaciones**, activa **Actualizar automáticamente**. Cuando el móvil esté cargando y con Wi-Fi, las apps instaladas desde MyStore se actualizarán solas.

### En el reloj

- **Manual:** sal de MyStore y vuelve a abrirla para recargar la lista. Las apps con actualización muestran `● Actualizar` en verde. Si hay más de una pendiente, aparece el botón **Actualizar todas** arriba en la lista. También puedes entrar en la ficha y pulsar **Actualizar**.
- **Automática (opcional):** en **Ajustes**, activa **Actualizar solas** (subtítulo **Cargando y con WiFi**).

---

## 5. Volver a la versión estable

Android **no permite instalar una versión con un `versionCode` inferior** encima de una superior (es una protección del sistema contra *downgrades*; ver [*Version your app*](https://developer.android.com/studio/publish/versioning)).

Si ya instalaste una beta y quieres volver a la versión estable (más antigua):

1. Desactiva **Recibir betas**:
   - **Móvil:** **Ajustes → Actualizaciones → Recibir betas** (desactivar).
   - **Reloj:** **Ajustes → Recibir betas** (desactivar).
2. **Desinstala primero la app de prueba** (consulta la sección 6). Ten en cuenta que desinstalar borra los datos locales que la app no sincronice en la nube.
   - Si intentas ir a **Versiones anteriores** sin desinstalar antes, verás el aviso `Desinstala la app para volver a esta versión` (móvil) o `Desinstala para volver` (reloj) y el botón quedará deshabilitado.
3. Vuelve a la lista de MyStore (ya sin betas), abre la ficha de la app y pulsa **Instalar** para bajar de nuevo la versión estable.

Si al instalar aparece un aviso de conflicto con la app ya instalada, consulta [Si la app ya está instalada desde otro sitio](#si-la-app-ya-está-instalada-desde-otro-sitio-conflicto-de-firma).

Si la versión beta se promociona a estable más adelante (o se publica una estable con un `versionCode` mayor), podrás actualizar normalmente sin desinstalar.

---

## 6. Desinstalar

### Una app instalada desde MyStore

- **Desde MyStore en el móvil:** abre la ficha de la app y pulsa **Desinstalar**. Confirma en el diálogo del sistema.
- **Desde MyStore en el reloj:** abre la ficha de la app y pulsa **Desinstalar**. Confirma en el diálogo del sistema.
- **Desde los ajustes del sistema** (si prefieres hacerlo fuera de MyStore): abre **Ajustes → Aplicaciones → <nombre de la app> → Desinstalar**.

### Limpiar APKs descargadas (caché local)

MyStore guarda en el dispositivo la última APK descargada de cada app para reinstalarla sin volver a bajarla. Para liberar espacio:

- **Móvil:** **Ajustes → Almacenamiento → Borrar APKs guardadas**.
- **Reloj:** **Ajustes → Borrar APKs guardadas**.

### Desinstalar la propia app MyStore

El botón **Desinstalar** no aparece en la ficha de la propia app MyStore. Para quitarla:

- **Móvil o reloj:** ve a **Ajustes → Aplicaciones → MyStore → Desinstalar** (la ruta exacta puede variar según el fabricante).
- **Alternativa por `adb`** (útil si ya estás conectado al reloj):

  ```bash
  adb uninstall dev.mystore
  ```

---

## Fuentes oficiales de Android

- Android Developers, *Debug a Wear OS app*: <https://developer.android.com/training/wearables/get-started/debugging> (consultada el 2026-12-27).
- Android Developers, *Debug Wear OS over Wi-Fi*: <https://developer.android.com/training/wearables/get-started/debug-wifi> (consultada el 2026-12-27).
- Android Developers, *Configure on-device developer options*: <https://developer.android.com/studio/debug/dev-options#enable> (consultada el 2026-12-27).
- Android Developers, *Android Debug Bridge (adb)*: <https://developer.android.com/tools/adb> (consultada el 2026-12-27).
- Android Developers, *SDK Platform Tools release notes*: <https://developer.android.com/studio/releases/platform-tools> (consultada el 2026-12-27).
- Android Developers, *Sign your app*: <https://developer.android.com/studio/publish/app-signing> (consultada el 2026-12-30).
- Android Open Source Project, *APK signature scheme v3*: <https://source.android.com/docs/security/features/apksigning/v3> (consultada el 2026-12-30).
- Android Developers, *Version your app*: <https://developer.android.com/studio/publish/versioning> (consultada el 2026-12-27).
- Android Developers, *Manifest.permission (`REQUEST_INSTALL_PACKAGES`)*: <https://developer.android.com/reference/android/Manifest.permission#REQUEST_INSTALL_PACKAGES> (consultada el 2026-12-27).
- Android Developers, *Settings (`ACTION_MANAGE_UNKNOWN_APP_SOURCES`)*: <https://developer.android.com/reference/android/provider/Settings#ACTION_MANAGE_UNKNOWN_APP_SOURCES> (consultada el 2026-12-27).
