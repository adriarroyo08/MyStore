# Piloto de transferencia de APK con NectarLink

## Alcance

Medir si NectarLink simplifica el envío de una APK de prueba desde Windows al móvil y comprobar si desde allí se puede publicar en un catálogo de pruebas de MyStore. Usar una APK sin datos reales y un catálogo con un token de pruebas. Para comprobar también la distribución al reloj, usar una APK de Wear OS.

## Procedimiento

1. Instala los clientes de Windows y Android de [NectarLink v0.1.6](https://github.com/thtbee/nectarlink/releases/tag/v0.1.6). Empareja los dispositivos por QR en la misma red local. Usa el nivel **Standard** y habilita **Files** para el dispositivo emparejado. Según la [guía de transferencia](https://github.com/thtbee/nectarlink/blob/v0.1.6/docs/guide/files-and-transfers.md), el envío y la recepción de archivos funcionan sin permisos especiales de almacenamiento en Android.
2. En el PC, calcula el SHA-256 de la APK con `Get-FileHash -Algorithm SHA256 <archivo.apk>` y envíala desde **Send files**. Comprueba que llega a `Download/Nectarlink` y compara el SHA-256 con el original. Con ADB disponible puedes copiar el archivo recibido al PC con `adb -s <serial> pull /sdcard/Download/Nectarlink/<archivo.apk>` a una carpeta distinta y calcular allí el segundo hash.
3. En Android, abre **Compartir** para la APK recibida y registra si aparece MyStore. Si aparece, comprueba si el flujo permite subir la APK y confirma que la versión figura en el catálogo de pruebas. Guarda capturas de la recepción y del selector de compartir.
4. Si MyStore no aparece, abre la web de administración del catálogo de pruebas en el navegador del móvil e intenta seleccionar la APK desde **Descargas**. Si la publicación funciona, confirma la versión en el catálogo. Para una APK de Wear OS, abre su ficha en MyStore y comprueba la instalación con **Instalar en el reloj**. Anota qué pasos funcionaron y compáralos con publicar directamente desde el PC.

## Resultados

- La release consultada ofrece instalador de Windows y APK de Android. La guía describe el envío de archivos a `Download/Nectarlink`. La entrega de una APK y la coincidencia del hash siguen pendientes porque ADB no detectó el POCO y el intento de reconexión no encontró el dispositivo.
- El [manifiesto de MyStore móvil](../android/mobile/src/main/AndroidManifest.xml) solo declara el filtro de inicio. El cliente móvil no ofrece una entrada de publicación por **Compartir**. Quedan pendientes la comprobación visual del selector y la prueba de publicación desde el navegador del móvil.
- Si el selector web abre la carpeta de recepción, el piloto puede usar la publicación existente sin añadir dependencias a MyStore. Una importación nativa requeriría una entrada para elegir el archivo y un flujo de publicación autenticado. La issue estima uno o dos días adicionales para implementación y pruebas.
- La [licencia de NectarLink](https://github.com/thtbee/nectarlink/blob/v0.1.6/LICENSE) distingue entre GPL-3.0-or-later con permiso adicional para las apps y la CLI, MPL-2.0 para las bibliotecas principales, y CC-BY-4.0 para documentación y especificación. El piloto utiliza los clientes como herramientas externas y no incorpora su código.

Se recomienda mantener NectarLink como herramienta externa en evaluación. La decisión de integrarlo depende de comprobar la transferencia, la publicación desde el móvil y si ese recorrido ahorra pasos frente al flujo habitual.
