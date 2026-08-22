# Pendientes de compatibilidad de códecs y modo de procesamiento

**Estado:** mitigación e integración local implementadas en las Fases 1 y 2; la
matriz completa de entradas sigue pendiente.

**Fecha del hallazgo:** 22 de agosto de 2026.

## 1. Decisión nueva: procesamiento en cliente o en servidor

MediaFlow debería poder arrancar en uno de estos dos modos:

- **Cliente:** FFmpeg WASM ejecuta en el navegador los recortes exactos,
  conversiones, filtros y quemado de subtítulos. El servidor se limita a
  analizar URLs, descargar mediante `yt-dlp` y servir los artefactos sin
  recodificarlos.
- **Servidor:** FFmpeg nativo ejecuta el procesamiento. Este modo es útil cuando
  MediaFlow corre en un ordenador potente y evita las limitaciones de códecs,
  memoria y rendimiento de WebAssembly.

Nombre provisional de la variable de entorno:

```dotenv
MEDIAFLOW_PROCESSING_MODE=client
# o
MEDIAFLOW_PROCESSING_MODE=server
```

El nombre definitivo se decidirá al implementar la configuración. El modo debe
llegar al frontend como configuración pública renderizada por el servidor, para
que la selección de formatos, las subidas, los mensajes y la exportación sigan
la misma política.

No se debe mezclar silenciosamente ambos comportamientos. Si más adelante se
añade un modo `auto`, deberá informar al usuario cuando una operación cambie del
navegador al servidor.

Implementado el 22 de agosto de 2026: el nombre definitivo es
`MEDIAFLOW_PROCESSING_MODE`, el valor predeterminado es `server` y cualquier
valor distinto de `client|server` impide arrancar. El modo se renderiza en el
documento y los endpoints nativos con recodificación rechazan peticiones en
modo cliente en vez de actuar como fallback.

## 2. Incidente confirmado: entrada AV1 incompatible con el núcleo WASM actual

Archivo que reveló el problema:

- Contenedor: MP4.
- Duración: `00:37:27.48`.
- Vídeo: AV1 Main, 1920×1080, 29,97 FPS.
- Audio: AAC LC.

El núcleo incluido actualmente es FFmpeg 5.1.4 compilado para WebAssembly. Su
configuración no incluye `libdav1d` ni `libaom`. El decodificador AV1 interno de
esa versión intenta usar aceleración por hardware, pero FFmpeg WASM no puede
acceder al decodificador AV1 del navegador. El resultado es:

```text
Your platform doesn't support hardware accelerated AV1 decoding.
Failed to get pixel format.
Missing Sequence Header.
```

FFmpeg continuó leyendo prácticamente todos los paquetes del vídeo antes de
fallar. Los aproximadamente 67.350 mensajes repetidos coinciden con los
aproximadamente 67.350 fotogramas de un vídeo de 2.247 segundos a 29,97 FPS.

El fallo no está causado por el SRT, libass, la fuente, AAC ni el número de
hilos. Quemar subtítulos simplemente hizo visible la incompatibilidad porque
esa operación obliga a:

```text
decodificar AV1 → generar imágenes → dibujar subtítulos → codificar la salida
```

También fallará cualquier otra operación que necesite decodificar el vídeo:

- Recorte exacto con recodificación.
- Cambio de códec.
- Quemado de subtítulos.
- Escalado, filtros, rotación o extracción de fotogramas.

Un recorte rápido con `-c copy` podría funcionar porque no decodifica la pista,
pero no debe considerarse suficiente: permitiría entrar al área de trabajo con
un archivo que fallaría más tarde al elegir otra exportación.

Referencias:

- Núcleo y bibliotecas oficiales: <https://github.com/ffmpegwasm/ffmpeg.wasm/blob/main/Dockerfile>
- Incidencia AV1 equivalente: <https://github.com/ffmpegwasm/ffmpeg.wasm/issues/814>
- Decodificación AV1 mediante dav1d: <https://github.com/FFmpeg/FFmpeg/blob/master/doc/decoders.texi>

## 3. Comportamiento requerido para medios obtenidos por URL

Cuando `MEDIAFLOW_PROCESSING_MODE=client`:

1. Normalizar los valores de códec que devuelve `yt-dlp`. Como mínimo,
   `av01...` y `av1` deben identificarse como la familia `av1`; `avc1...` como
   H.264; `hev1...`/`hvc1...` como H.265; y `vp09...` como VP9.
2. Excluir AV1 antes de ordenar por calidad o seleccionar automáticamente un
   formato.
3. Elegir la mayor calidad **compatible con el motor cliente**, no la mayor
   calidad absoluta publicada por la plataforma.
4. Validar también la pista de audio y el contenedor de la combinación final.
5. Si no existe ninguna combinación compatible, no descargar el vídeo y mostrar
   una explicación clara.
6. Guardar en el manifiesto de la sesión los códecs normalizados realmente
   elegidos para volver a validarlos antes de exportar.

Cuando `MEDIAFLOW_PROCESSING_MODE=server`, AV1 no debe excluirse por esta regla.
La disponibilidad real dependerá del FFmpeg nativo instalado en el servidor y
deberá comprobarse al arrancar o antes de procesar.

La respuesta de formatos del backend debería exponer datos normalizados, no
obligar al frontend a deducirlos repetidamente a partir de cadenas de `yt-dlp`.
Ejemplo conceptual:

```json
{
  "videoCodec": "h264",
  "audioCodec": "aac",
  "container": "mp4",
  "clientProcessable": true,
  "incompatibilityReason": null
}
```

Implementado parcialmente en la Fase 1: el backend normaliza las familias,
elimina AV1 antes de ordenar y crear opciones, expone los códecs normalizados en
el HTML parcial y comunica cuántas variantes se descartaron. Persistir esos
datos en el futuro manifiesto remoto corresponde a las fases 3 y 4.

## 4. Comportamiento para archivos locales — Implementado en la Fase 2

En modo cliente, un archivo subido debe validarse **antes** de abrir el área de
trabajo. Si contiene AV1 con el núcleo actual, se debe detener el flujo y
mostrar un mensaje parecido a:

> Este vídeo utiliza AV1. El motor de procesamiento de este navegador no puede
> decodificarlo. Convierte el archivo a H.264 o inicia MediaFlow en modo de
> procesamiento en servidor.

No basta con comprobar si el elemento HTML `<video>` puede reproducirlo. Chrome,
Safari o Firefox podrían reproducir AV1 mediante sus propios decodificadores,
pero eso no significa que FFmpeg WASM pueda procesarlo.

La Fase 2 analiza firmas de códec en la cabecera y cola del contenedor MP4/WebM,
completa duración y dimensiones con el elemento multimedia y aplica la política
central antes de abrir P3. AV1 se rechaza con `unsupported_input_codec` aunque
el navegador sea capaz de reproducirlo por su cuenta.

El `File` y su URL de objeto permanecen en una sesión privada de la pestaña. El
frontend no llama a `/api/upload` y ese endpoint responde
`client_upload_not_allowed` en modo cliente para impedir filtraciones por un
cliente antiguo o una regresión. El modo servidor mantiene la subida con
`ffprobe`. Sigue pendiente sustituir la inspección por un parser completo o
`ffprobe` WASM si aparecen contenedores donde las firmas no basten.

## 5. No convertir esta regla en un `if AV1` disperso

AV1 es la primera incompatibilidad confirmada, pero puede no ser la única. Debe
existir una política central de capacidades, compartida por:

- Selección automática de formatos remotos.
- Modal de formatos/calidad.
- Validación de archivos locales.
- Pantalla de trabajo.
- Exportación.

Modelo conceptual:

```text
ProcessingCapabilities
├── mode: client | server
├── acceptedInputVideoCodecs
├── acceptedInputAudioCodecs
├── acceptedContainers
├── availableOutputVideoCodecs
├── availableOutputAudioCodecs
└── supportedOperationsByCodec
```

En modo servidor, las capacidades deberían proceder del FFmpeg instalado. En
modo cliente, deberían corresponder exactamente a la versión de los núcleos
WASM distribuidos con MediaFlow.

## 6. Matriz pendiente de validar

No asumir compatibilidad por el mero hecho de que una biblioteca aparezca en
la configuración. Hay que probar la **decodificación de entrada**, que es
distinta de haber probado un codificador de salida.

| Códec de vídeo de entrada | Estado actual | Pruebas pendientes |
|---|---|---|
| H.264/AVC | Compatible en las pruebas actuales | Vídeo largo, mono y multihilo |
| AV1 | Incompatible confirmado | Solo volver a probar si cambia el núcleo WASM |
| H.265/HEVC | Sin confirmar como entrada | Recodificar y quemar subtítulos |
| VP8 | Sin confirmar como entrada | Recodificar y quemar subtítulos |
| VP9 | Sin confirmar como entrada | Recodificar y quemar subtítulos |
| MPEG-2, MPEG-4 Part 2, ProRes y otros | Sin confirmar | Crear muestras mínimas y clasificar |

También se debe construir una matriz equivalente para audio: AAC, MP3, Opus,
Vorbis, FLAC, PCM y cualquier pista habitual que pueda entregar `yt-dlp` o un
archivo local.

Cada muestra debe probar como mínimo:

1. Lectura de metadatos.
2. Recorte rápido sin recodificar.
3. Recorte exacto con recodificación.
4. Quemado de subtítulos.
5. Conversión de audio.
6. Núcleo monohilo y multihilo.
7. Archivo corto y archivo largo.

## 7. Registro y protección ante errores masivos

Independientemente de añadir compatibilidad, el frontend no debería acumular
decenas de miles de líneas iguales. La Fase 1 ya agrupa repeticiones, limita las
líneas entregadas a la UI, conserva una cola diagnóstica y traduce AV1 y falta
de memoria a errores estables. Queda pendiente:

- Mantener siempre el comando, el primer error distinto y las últimas líneas.
- Cancelar pronto cuando la sonda detecte un códec no procesable, sin recorrer
  todo el archivo.

## 8. Criterios de aceptación futuros

- AV1 nunca se selecciona ni descarga automáticamente en modo cliente.
- El mismo AV1 sí puede seleccionarse en modo servidor si el FFmpeg nativo
  declara un decodificador válido.
- Un archivo AV1 local se rechaza antes del área de trabajo en modo cliente.
- El usuario recibe un mensaje accionable, no el log interno de FFmpeg.
- La mejor calidad se calcula únicamente dentro de los formatos compatibles.
- La validación se repite antes de exportar para evitar inconsistencias.
- Las capacidades están centralizadas y cubiertas por pruebas con muestras
  reales de cada familia de códec.

## 9. Solución manual para continuar las pruebas actuales

El vídeo del incidente ya contiene audio AAC, por lo que basta con recodificar
la pista AV1 a H.264 y copiar el audio sin pérdidas adicionales:

```bash
ffmpeg -i openai.mp4 \
  -map 0:v:0 -map '0:a:0?' \
  -c:v libx264 -preset veryfast -crf 23 -pix_fmt yuv420p \
  -c:a copy \
  -movflags +faststart \
  openai-h264.mp4
```

La salida esperada para la pista de vídeo es H.264/AVC (`avc1`) con píxeles
`yuv420p`. Se puede comprobar antes de subirla a MediaFlow:

```bash
ffprobe -v error \
  -select_streams v:0 \
  -show_entries stream=codec_name,codec_tag_string,pix_fmt,width,height \
  -of default=noprint_wrappers=1 \
  openai-h264.mp4
```
