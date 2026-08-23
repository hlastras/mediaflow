# Plan de procesamiento multimedia en el navegador con FFmpeg WASM

**Proyecto:** MediaFlow

**Fecha:** 22/08/2026

**Estado:** Fases 0, 1, 2, 3, 4, 5 y 7 implementadas; Fase 6 queda aplazada hasta disponer del servicio de subtítulos

**Alcance:** recorte, conversión de formato/códec y futura incrustación de subtítulos. La generación y traducción de subtítulos siguen fuera de esta fase.

## Estado de implementación

La Fase 0 está disponible tras la bandera `MEDIAFLOW_FFMPEG_LAB=1` en
`/internal/ffmpeg-lab`. Incluye:

- Wrapper 0.12.15 y núcleos monohilo/multihilo 0.12.10 servidos localmente.
- Detección de aislamiento, `SharedArrayBuffer`, hilos y memoria declarada.
- Recorte con copia de streams, extracción y conversión de audio, selección de
  códecs de vídeo/audio, recodificación y quemado de SRT.
- Noto Sans distribuida por MediaFlow y montada expresamente en FFmpeg WASM;
  el quemado no depende de las fuentes instaladas en el sistema operativo.
- Entrada mediante WORKERFS para que el archivo de prueba no se suba al backend.
- Progreso, registro técnico, cancelación, salida local y métricas persistidas en el navegador.
- Exportación JSON de resultados para comparar Chrome, Firefox y Safari.
- COOP/COEP limitados al laboratorio y cabeceras adecuadas en workers/activos WASM.
- Versiones, avisos y textos de licencia incluidos en el repositorio.

Las pruebas en Chrome confirman la viabilidad técnica de cortar audio/vídeo,
extraer audio, recodificar y quemar subtítulos. También han permitido detectar
límites reales, en especial la imposibilidad de decodificar AV1 con el núcleo
actual. La matriz de Chrome/Edge, Firefox y Safari continúa siendo obligatoria
antes de considerar el procesamiento cliente apto para producción. El
despliegue usa el backend por defecto; al elegir explícitamente `client`, el
editor real ejecuta las operaciones en el navegador y las rutas nativas se
bloquean para impedir un fallback silencioso.

La Fase 1 ya está implementada. El despliegue selecciona de forma estricta
`MEDIAFLOW_PROCESSING_MODE=client|server`, publica el modo en el documento y
activa aislamiento de origen en las páginas de aplicación cuando corresponde.
El motor reutilizable conserva la API `load`, `process`, `cancel`, `dispose`,
modela operaciones controladas, limita progreso y logs, agrupa repeticiones y
traduce fallos conocidos a errores tipados. La matriz de capacidades vive en un
módulo independiente y tiene una política equivalente en Go.

En `client`, AV1 se excluye de los formatos remotos antes de seleccionar la
calidad y se rechaza en el navegador para archivos locales. Los endpoints
nativos de subida, recorte y conversión de audio se niegan a actuar como
fallback silencioso.

La Fase 2 ya conecta el editor real para archivos locales. Conserva `File`,
metadatos y URL de objeto en una sesión privada de la pestaña, reutiliza la
waveform, zoom y controles actuales, y exporta mediante FFmpeg WASM con
progreso, cancelación, reintento y descarga `blob:`. Los recortes conservando el
formato usan copia de streams; un audio también puede convertirse a MP3,
M4A/AAC u Opus. **Nuevo** libera la sesión y el resultado.

La Fase 3 conecta las fuentes remotas en modo cliente. Tras analizar una URL el
backend crea un `sourceId`, persiste la sesión y prepara en paralelo un proxy
ligero de vídeo y una pista de audio independiente, ambos sin recodificación.
La onda consume solo el audio. Cuando no existe un formato progresivo con ambas
pistas, el navegador une el vídeo y el audio mediante FFmpeg WASM antes de abrir
la vista de vídeo; el servidor no ejecuta ese mux. Los resultados se publican
como artefactos opacos con `HEAD`/`Range` y caché privada hasta su caducidad,
nunca mediante rutas físicas ni URLs arbitrarias. Las sesiones sobreviven a
reinicios, caducan por TTL y comparten una cuota de staging con recolección
periódica.

La Fase 4 ya materializa la calidad final al confirmar una exportación remota.
El backend descarga sin recodificar una pista combinada o pistas separadas y el
navegador las transfiere con progreso, aplica el corte y el mux con FFmpeg WASM
y guarda el `Blob` final localmente. La cancelación abarca `yt-dlp`, `fetch` y
el worker; el resultado nunca se envía de vuelta al servidor.

La Fase 5 conecta las conversiones y la política de capacidad con el editor
real. Audio permite MP3, M4A/AAC y Opus. Vídeo ofrece un recorte **Rápido** que
conserva streams cuando ya son compatibles y un recorte **Preciso** que genera
MP4 H.264/AAC; las fuentes VP8/VP9/H.265 que no pueden entregarse como MP4
compatible fuerzan esta segunda ruta. Antes de confirmar se muestran
estimaciones orientativas de tiempo, salida y memoria. Los límites dependen de
RAM declarada, hilos lógicos y disponibilidad del núcleo multihilo; una
operación que exceda el presupuesto seguro se bloquea antes de descargar o
cargar FFmpeg. La recodificación usa como máximo tres hilos de vídeo.

La Fase 7 consolida ambos motores bajo el mismo contrato de exportación. La UI
normaliza fuente, rango, formato y precisión una sola vez, y adapta esa
solicitud al motor configurado. `fast-cut`, `exact-cut`, `audio-convert` y
`video-transcode` son ahora operaciones compartidas. El servidor admite el
mismo selector Rápido/Preciso para vídeo: el primero conserva streams y el
segundo genera MP4 H.264/AAC. Los endpoints de subida, preparación, descarga,
progreso y recorte devuelven errores JSON estables. Las pruebas inyectan el
ejecutor nativo y garantizan que el modo cliente nunca lo invoca.

## 1. Decisión propuesta

MediaFlow soporta dos despliegues explícitos mediante
`MEDIAFLOW_PROCESSING_MODE=client|server`:

- `client`: el navegador ejecuta FFmpeg WASM y la Raspberry se limita a
  análisis, descarga, proxy y almacenamiento temporal.
- `server`: FFmpeg nativo conserva el procesamiento cuando MediaFlow se ejecuta
  en un servidor suficientemente potente.

En modo cliente, la Raspberry Pi debe limitarse a:

- Analizar URLs y formatos mediante `yt-dlp`.
- Descargar los archivos de origen elegidos sin recodificarlos.
- Servirlos al navegador desde el mismo origen, con peticiones por rangos.
- Mantener sesiones, estados de descarga, caducidad y limpieza de archivos.

En ese mismo modo, el navegador debe encargarse de:

- Conservar directamente los archivos locales, sin subirlos al servidor.
- Descargar desde MediaFlow los archivos remotos ya preparados.
- Recortar, combinar pistas, convertir formatos/códecs e incrustar subtítulos con FFmpeg WASM.
- Mostrar progreso y permitir cancelar.
- Guardar el resultado directamente en el equipo del usuario, sin volver a subirlo a la Raspberry.

Se admite como excepción temporal que `yt-dlp` invoque FFmpeg nativo para **combinar o remultiplexar pistas con `-c copy`**, porque no recodifica y su coste principal es E/S. El objetivo final preferido es que el backend pueda entregar vídeo y audio como artefactos separados y que el navegador también realice esa combinación.

El modo servidor no es un simple rollback temporal: debe mantenerse como opción
soportada. La política de códecs y formatos debe depender del motor seleccionado.
Los detalles y el bloqueo conocido de AV1 están recogidos en
`PENDIENTES_COMPATIBILIDAD_CODECS_PROCESAMIENTO.md`.

## 2. Flujo actual

### Medio remoto

1. `POST /api/formats` ejecuta `yt-dlp -J` y devuelve metadatos y opciones.
2. Al pulsar **Editar**, `POST /api/stage/start` ejecuta `yt-dlp` en la Raspberry.
3. `yt-dlp` descarga una pista o combina vídeo y audio en `mediaflow-staging`.
4. `/media/<archivo>` sirve ese archivo y el `<video>` o `<audio>` del navegador lo reproduce.
5. La descarga directa mediante `POST /api/download/start` también puede hacer que `yt-dlp` invoque FFmpeg para combinar/remultiplexar vídeo o convertir audio.
6. Al exportar desde el editor, `POST /api/trim` ejecuta el binario nativo `ffmpeg` en la Raspberry.
7. El resultado del recorte se devuelve como attachment en esa misma petición.

### Archivo local

1. El navegador sube el archivo completo a `POST /api/upload`.
2. La Raspberry lo guarda y lo inspecciona con `ffprobe`.
3. El navegador vuelve a recibir el archivo mediante `/media/<mediaId>` para reproducirlo.
4. La Raspberry ejecuta `ffmpeg` para recortarlo o convertirlo.

### Problemas del flujo actual

- La Raspberry asume el coste de cualquier recodificación.
- Un archivo local realiza dos transferencias innecesarias: navegador → servidor → navegador.
- El recorte es síncrono y su progreso no se puede consultar.
- El futuro quemado de subtítulos obligaría a recodificar el vídeo completo en la Raspberry.
- Los trabajos y parte de su identidad viven en memoria y se pierden al reiniciar el proceso.

## 3. Arquitectura objetivo

```mermaid
flowchart LR
    U["URL remota"] --> Y["Go + yt-dlp\nanaliza y descarga"]
    Y --> S["Staging de origen\nsin recodificar"]
    S -->|"HTTPS + Range"| B["Navegador\ncache/archivo local"]
    L["Archivo local"] -->|"sin subir"| B
    B --> W["Web Worker\nFFmpeg WASM"]
    W --> O["Archivo resultante"]
    O --> D["Guardar en el dispositivo"]
```

La UI continúa siendo SSR + HTMX. FFmpeg WASM no convierte la aplicación en una SPA: se encapsula como un servicio JavaScript cargado únicamente en el área de trabajo.

### Responsabilidad del backend

- Resolver fuentes y metadatos.
- Seleccionar formatos que puedan descargarse sin recodificación.
- Preparar un proxy ligero para edición.
- Preparar, al exportar, la pista o pistas de máxima calidad elegidas.
- Exponer artefactos opacos y del mismo origen con `Content-Length`, `Content-Type`, `Accept-Ranges` y soporte `HEAD`/`Range`.
- Publicar progreso de las descargas de origen.
- Cancelar procesos de `yt-dlp` y limpiar archivos parciales.
- Aplicar cuota de disco y tiempo de vida a sesiones y artefactos.

### Responsabilidad del navegador

- Mantener un `MediaSession` cliente con la selección, origen y corte.
- Descargar artefactos con progreso y cancelación.
- Ejecutar FFmpeg en un Web Worker.
- Elegir un comando de una lista controlada de operaciones; nunca aceptar argumentos FFmpeg arbitrarios desde formularios.
- Traducir logs/progreso a fases comprensibles.
- Guardar y limpiar resultados, blobs, workers y almacenamiento temporal.

## 4. Dos calidades con propósitos diferentes

No debe descargarse siempre el archivo más pesado para poder abrir el editor.

### Proxy de edición

- Se prepara después de analizar la URL.
- Vídeo recomendado: una variante progresiva con audio de 360p/480p, reproducible por el navegador y sin recodificación.
- Audio recomendado: una pista ligera compatible con Web Audio.
- Solo se usa para reproducir, dibujar la onda y decidir el rango.
- La selección se expresa en segundos, por lo que puede aplicarse después al origen final.

### Origen de exportación

- Se descarga cuando el usuario confirma la exportación.
- Respeta la resolución, pista de audio y formato solicitados.
- Puede contener un solo archivo o dos artefactos: vídeo y audio separados.
- FFmpeg WASM aplica el mismo rango elegido sobre esos artefactos.

Esto evita descargar un vídeo de una hora en 1080p solo para empezar a editar, y evita conservar permanentemente dos copias pesadas.

## 5. Contrato de sesión y artefactos

Crear una identidad estable para el trabajo, en vez de usar nombres físicos de staging como contrato público.

### Análisis

`POST /api/sources`

```json
{
  "url": "https://…"
}
```

Respuesta orientativa:

```json
{
  "sourceId": "src_123",
  "title": "Título",
  "durationSeconds": 191.2,
  "mediaType": "video",
  "outputs": [],
  "previewJobId": "job_preview_123"
}
```

### Preparación de origen

`POST /api/sources/:sourceId/materializations`

```json
{
  "purpose": "export",
  "optionId": "identificador_opaco"
}
```

Resultado del trabajo:

```json
{
  "jobId": "job_123",
  "operation": "source_download",
  "state": "done",
  "artifacts": [
    {
      "id": "artifact_video_123",
      "role": "video",
      "url": "/api/artifacts/artifact_video_123/content",
      "mimeType": "video/mp4",
      "sizeBytes": 61000000,
      "container": "mp4",
      "videoCodec": "h264",
      "audioCodec": "none"
    },
    {
      "id": "artifact_audio_123",
      "role": "audio",
      "url": "/api/artifacts/artifact_audio_123/content",
      "mimeType": "audio/mp4",
      "sizeBytes": 3100000,
      "container": "m4a",
      "audioCodec": "aac"
    }
  ],
  "expiresAt": "2026-08-22T15:00:00Z"
}
```

El navegador no necesita conocer la ruta física, los argumentos de `yt-dlp` ni URLs directas del proveedor.

## 6. Integración de FFmpeg WASM

### Distribución

- Fijar versiones concretas de `@ffmpeg/ffmpeg`, `@ffmpeg/core` y `@ffmpeg/core-mt`.
- Alojar el wrapper, worker, JavaScript y WASM bajo `/static/vendor/ffmpeg/`; no depender de un CDN en ejecución.
- Servir `.wasm` como `application/wasm` y los recursos con caché larga e identificadores versionados.
- Cargar el núcleo bajo demanda, al confirmar la primera operación que realmente lo necesite.

### Aislamiento y multihilo

El núcleo multihilo requiere `SharedArrayBuffer` y aislamiento de origen. Será necesario servir, al menos:

```text
Cross-Origin-Opener-Policy: same-origin
Cross-Origin-Embedder-Policy: require-corp
```

Antes de activarlo hay que auditar todos los recursos externos. La miniatura remota es el caso visible actual y deberá servirse mediante un proxy/caché del propio backend o con cabeceras CORS/CORP compatibles.

Estrategia propuesta:

- Usar `core-mt` cuando `crossOriginIsolated`, `SharedArrayBuffer` y la memoria disponible lo permitan.
- Usar el núcleo de un solo hilo como fallback para operaciones pequeñas.
- Rechazar con un mensaje claro operaciones pesadas que el dispositivo no pueda completar con seguridad; no redirigirlas silenciosamente a la Raspberry.
- Evaluar un núcleo propio reducido después del piloto, con solo H.264, AAC, MP3, Opus y libass.

### Entrada de archivos

- Archivo local: conservar el objeto `File` y usar una URL de objeto para la reproducción.
- Archivo remoto: descargarlo desde el backend mediante `fetch`, idealmente escribiendo el stream en OPFS para no mantener otra copia JavaScript completa.
- Montar entradas como `File`/`Blob` mediante WORKERFS cuando sea posible, en lugar de copiarlas con `writeFile` a MEMFS.

OPFS ayuda a descargar y conservar archivos grandes, pero el núcleo oficial de FFmpeg WASM sigue necesitando memoria para buena parte del procesamiento y para la salida. No debe considerarse una solución automática al límite de memoria.

### Salida y guardado

- Para resultados pequeños/medios: `readFile` → `Blob` → `URL.createObjectURL` → descarga.
- Cuando esté disponible: `showSaveFilePicker()` para que el usuario elija destino.
- Fallback: enlace con atributo `download`.
- Revocar URLs de objeto y borrar archivos virtuales al cerrar o terminar.
- Investigar una compilación con salida respaldada por OPFS antes de prometer soporte para resultados de varios GB.

## 7. Operaciones y rutas rápidas

| Operación | Estrategia | Recodifica | Coste esperado |
|---|---|---:|---|
| Recorte rápido, mismos códecs | `-ss/-t`, mapeo y `-c copy` | No | Bajo |
| Combinar H.264 + AAC en MP4 | `-map`, `-c copy`, `-movflags +faststart` | No | Bajo |
| Extraer audio sin cambiar códec | `-vn -c:a copy` | No | Bajo |
| Convertir a MP3/M4A/Opus | Codificador correspondiente | Solo audio | Medio |
| Recorte exacto entre fotogramas | H.264 + AAC | Sí | Alto |
| Quemar subtítulos | Filtro `subtitles`/libass + H.264 | Sí, vídeo completo | Muy alto |
| Entregar SRT separado | Copiar/generar fichero | No | Muy bajo |
| Subtítulo seleccionable en MP4 | `mov_text` si procede | No en vídeo | Bajo |

El recorte con copia de streams solo puede comenzar de forma exacta en determinados fotogramas clave. El producto debe decidir y explicar dos modos:

- **Rápido:** no recodifica; puede ajustar ligeramente el primer fotograma.
- **Preciso:** respeta el instante exacto; recodifica y tarda más.

Para máxima compatibilidad, la salida de vídeo recomendada será MP4 con H.264, AAC y `yuv420p`. La implementación concreta debe revisar también las obligaciones de licencia de x264/FFmpeg antes de distribuir el núcleo.

## 8. Progreso, cancelación y errores

El frontend mostrará un único modal, pero las fases proceden de dos ejecutores distintos:

1. **Preparando origen:** trabajo `yt-dlp` del backend.
2. **Transfiriendo al navegador:** progreso de `fetch` mediante `Content-Length`.
3. **Cargando motor:** descarga/inicialización de FFmpeg WASM.
4. **Procesando:** evento de progreso y análisis de `time=` respecto a la duración del corte.
5. **Preparando descarga:** lectura/creación del resultado.
6. **Listo.**

La cancelación debe:

- Enviar cancelación al backend si `yt-dlp` continúa activo.
- Abortar el `fetch` con `AbortController`.
- Abortar `ffmpeg.exec()` o terminar el worker.
- Borrar entradas, salidas parciales y archivos OPFS de la sesión.
- Distinguir `cancelled` de `error`.

No debe usarse únicamente el evento `progress` de la librería: su propia documentación indica que es fiable sobre todo cuando entrada y salida tienen la misma duración. Para recortes se debe calcular progreso a partir del tiempo procesado y aceptar estado indeterminado cuando no exista una medida fiable.

## 9. Límites que deben formar parte del producto

FFmpeg WASM descarga un núcleo de decenas de MB, es sensiblemente más lento que FFmpeg nativo y puede necesitar varias copias del archivo en memoria. El núcleo multihilo oficial reserva una cantidad elevada de memoria inicial. Por tanto:

- No prometer inicialmente vídeos arbitrariamente largos o de varios GB.
- Estimar antes de comenzar: tamaño de entradas + tamaño previsto de salida + margen del motor.
- Definir límites distintos para copia de streams, audio y recodificación de vídeo.
- Advertir si cerrar la pestaña cancelará el trabajo.
- Impedir dos exportaciones pesadas simultáneas en una misma pestaña.
- Mantener la UI en el hilo principal y todo FFmpeg en workers.
- Ofrecer siempre descarga del original si el dispositivo no puede procesar la operación solicitada.

El navegador normalmente tendrá más CPU que la Raspberry, pero FFmpeg WASM no tiene la velocidad de FFmpeg nativo. Quemar subtítulos en una charla de una hora puede seguir siendo lento incluso en un portátil. Este caso debe medirse, no asumirse.

## 10. Fases de implementación

### Fase 0 — Piloto técnico bloqueante

No modificar todavía el flujo de producción. Crear una página o bandera interna que permita:

1. Cargar el núcleo single-thread y multithread desde el propio servidor.
2. Recortar con `-c copy` un MP4 H.264/AAC local.
3. Convertir un audio a MP3.
4. Recodificar a H.264 un fragmento corto.
5. Quemar un SRT de prueba con libass y una fuente incluida.
6. Cancelar cada operación.
7. Medir tiempo total, factor respecto a la duración, memoria máxima y tamaño máximo estable.

**Resultado:** prueba de concepto aceptada tras validar las operaciones
principales en Chrome. La matriz completa de navegadores pasa a ser una puerta
de producción, no una condición para empezar la Fase 1.

### Fase 1 — Motor cliente aislado

- Convertir el motor del laboratorio en un módulo de producción sin acoplarlo a
  la página de mediciones.
- Introducir `MEDIAFLOW_PROCESSING_MODE=client|server` y publicar el modo activo
  al frontend mediante configuración renderizada.
- Mantener una API pequeña: `load`, `process`, `cancel`, `dispose`.
- Modelar operaciones como datos controlados: `fast-cut`, `exact-cut`,
  `audio-convert`, `video-transcode` y `burn-subtitles`.
- Centralizar capacidades de entrada/salida y rechazar pronto códecs no
  procesables, comenzando por AV1 en modo cliente.
- Limitar y agrupar logs repetidos, conservar errores tipados y mejorar el
  progreso/cancelación de operaciones largas.
- Conservar el endpoint nativo como implementación del modo servidor, no solo
  como rollback informal.

**Resultado:** implementado. Incluye pruebas unitarias Go y JavaScript para la
configuración, normalización, rechazo temprano de AV1, aislamiento, ausencia de
fallback nativo y agrupación de logs.

### Fase 2 — Archivos locales sin backend

Es el primer flujo real recomendado porque no depende de CORS ni de `yt-dlp`:

- No llamar a `/api/upload` para editar.
- Conservar `File`, nombre, tamaño y URL de objeto en la sesión cliente.
- Obtener metadatos suficientes mediante el elemento de media y FFmpeg/ffprobe WASM si hace falta.
- Reutilizar la waveform y los controles actuales.
- Exportar completamente en el navegador.
- Liberar todos los recursos al pulsar **Nuevo**.

**Resultado:** implementado. `/api/upload` se bloquea en modo cliente; el
archivo se inspecciona mediante firmas de contenedor y metadatos del elemento
multimedia, AV1 se rechaza antes de P3 y la navegación HTMX conserva el `File`
sin una recarga. La exportación normal usa el motor WASM monohilo para recorte
con copia de streams y conversiones de audio, mantiene el modal con progreso,
permite cancelar/reintentar y descarga el `Blob` resultante. La sesión es
volátil de forma intencionada: una recarga completa obliga a elegir de nuevo el
archivo.

### Fase 3 — Sesión remota y proxy ligero

- Crear `sourceId`, manifiesto persistente y trabajos cancelables.
- Preparar automáticamente el proxy tras el análisis.
- Abrir P3 mientras el proxy sigue descargándose.
- Servir artefactos mediante IDs opacos y `Range`.
- Aplicar TTL, cuota de staging y recolección periódica.
- Evitar que MediaFlow se convierta en un proxy HTTP abierto.

**Resultado:** implementado. `/api/formats` crea la sesión y arranca un trabajo
de proxy; `/api/jobs/:id` permite consultar y cancelar; `/api/sources/:id`
expone únicamente metadatos seguros; y
`/api/artifacts/:artifactId/content` entrega el fichero con longitud, MIME,
`HEAD` y rangos de bytes. Los manifiestos se guardan con permisos privados bajo
el staging configurable. Los trabajos interrumpidos por un reinicio se marcan
como error recuperable, mientras que los artefactos terminados siguen
disponibles hasta `expiresAt`. El endpoint de materializaciones solo devuelve
el propósito `preview` al abrir el editor; la Fase 4 añade la materialización
`export` bajo el mismo contrato.

### Fase 4 — Exportación remota en navegador

- Al confirmar exportación, pedir al backend los artefactos del formato elegido.
- Descargar una pista combinada o las pistas de vídeo/audio por separado.
- Ejecutar el recorte y mux final en FFmpeg WASM.
- Guardar localmente el resultado.
- No enviar el resultado al backend.
- Mantener la exportación nativa solo como bandera de rollback durante la validación.

**Resultado:** implementado. El catálogo y el plan técnico se conservan en el
manifiesto de la fuente, pero la API solo publica descriptores y `optionId`
opacos. `POST /api/sources/:sourceId/materializations` acepta
`purpose=export`, reutiliza trabajos terminados y prepara cada pista sin
conversión ni merge en el servidor. El editor y la descarga directa transfieren
los artefactos, montan una o dos entradas en WORKERFS, recortan/remultiplexan en
WASM y ofrecen el resultado mediante una URL `blob:`. Los trabajos, artefactos,
reintentos, cancelación, TTL, cuota y recuperación tras reinicio comparten el
modelo introducido en la Fase 3.

### Fase 5 — Conversiones y compatibilidad

- MP3, M4A/AAC y Opus para audio.
- MP4 H.264/AAC para vídeo cuando la fuente no sea compatible.
- Selector **Rápido/Preciso**.
- Estimación de tiempo, tamaño y memoria antes de procesar.
- Reglas de capacidad por navegador/dispositivo.

**Resultado:** implementado. La política vive en
`web/static/js/client-export-policy.js`, se aplica tanto a archivos locales
como a materializaciones remotas y se vuelve a validar con el tamaño real de
las pistas antes de ejecutar FFmpeg. Las estimaciones son conservadoras y no
constituyen una promesa de tiempo: deben recalibrarse con la matriz de
navegadores y dispositivos reales.

### Fase 6 — Subtítulos

Cuando exista el servicio de transcripción/traducción:

- Preview con WebVTT sin recodificar.
- Descarga SRT separada.
- Pista seleccionable cuando el contenedor lo permita.
- Quemado mediante libass como operación explícitamente pesada.
- Fuente tipográfica alojada en el mismo origen y empaquetada con el trabajo.

### Fase 7 — Consolidación de los dos motores

- Mantener la recodificación de `/api/trim` y las conversiones nativas cuando el
  despliegue use `MEDIAFLOW_PROCESSING_MODE=server`.
- En modo cliente, limitar el backend a inspección, descarga, proxy y remux sin
  recodificación cuando sea necesario para `yt-dlp`.
- Compartir contratos de operación, errores y formatos de salida entre ambos
  motores para que la UI no duplique flujos.
- Actualizar `PENDIENTES_FRONTEND_POR_BACKEND.md`: en modo cliente el progreso
  del recorte es responsabilidad del navegador; el backend solo publica el de
  preparación del origen.
- Añadir tests que aseguren que cada modo ejecuta FFmpeg únicamente en el lugar
  configurado.

**Resultado:** implementado. `web/static/js/export-contract.js` define el
contrato que consume la UI y centraliza la lectura de errores API. Su
vocabulario coincide con `internal/httpserver/export_contract.go`, donde el
modo servidor planifica copia rápida, recorte exacto H.264/AAC y conversiones
de audio. El formulario del editor envía el mismo rango, salida y precisión a
ambos adaptadores. Los formatos locales de vídeo incluyen explícitamente
`mp4-compatible`; si la fuente no es H.264/AAC, esa salida fuerza el plan
preciso también en el backend. Se conserva `/api/trim` síncrono en servidor y
el progreso local de WASM en cliente, una diferencia de transporte que queda
publicada en el inventario de pendientes sin duplicar la decisión de producto.

## 11. Seguridad y operación en la Raspberry

- Validar URLs y bloquear redes privadas/metadata para reducir SSRF.
- No exponer URLs arbitrarias a través del endpoint de artefactos.
- Usar IDs opacos y comprobar propiedad/sesión cuando exista autenticación.
- Limitar descargas concurrentes, tamaño y tiempo.
- Guardar en staging con cuota y espacio mínimo de seguridad.
- Eliminar parciales tras error/cancelación y artefactos tras el TTL.
- No registrar URLs completas con tokens ni argumentos sensibles.
- Servir resultados como `private, no-store` o con una política de caché explícita.
- Añadir CSP compatible con workers y WASM sin abrir `script-src` innecesariamente.
- Exigir HTTPS en despliegue; localhost solo para desarrollo.

## 12. Matriz de validación

### Casos de entrada

- MP4 H.264/AAC combinado.
- MP4 con vídeo y audio separados.
- WebM VP9/Opus.
- MP3, WAV, M4A y Opus.
- Vídeo con varias pistas de audio e idioma original.
- Nombres Unicode y archivos sin extensión fiable.

### Tamaños y duraciones

- 10 segundos, 3 minutos, 30 minutos y 1 hora.
- Aproximadamente 50 MB, 250 MB, 500 MB y 1 GB.
- Los límites superiores solo se habilitan después de demostrar estabilidad.

### Navegadores/dispositivos

- Chrome/Edge de escritorio con núcleo multihilo.
- Firefox de escritorio.
- Safari de macOS.
- iOS/iPadOS y Android como capacidades separadas, no asumidas por equivalencia.
- Equipo con poca RAM o sin `SharedArrayBuffer`.

### Criterios de aceptación

- La Raspberry no ejecuta codificación de vídeo o audio durante la exportación cliente.
- La reproducción empieza desde el proxy sin esperar el origen final.
- Un archivo local no abandona el navegador.
- El hilo de UI permanece usable durante el procesamiento.
- El usuario puede cancelar en todas las fases.
- Audio y vídeo permanecen sincronizados.
- El rango obtenido cumple la precisión anunciada por el modo elegido.
- El archivo final reproduce en los navegadores/dispositivos objetivo.
- Error, recarga o cancelación no dejan staging ni OPFS creciendo indefinidamente.

## 13. Orden inmediato recomendado

1. Probar el flujo local completo en un segundo navegador/equipo.
2. Probar el proxy remoto y `Range` en un segundo navegador/equipo.
3. Ampliar la matriz real de la Fase 4 a Firefox, Safari y archivos grandes.
4. Recalibrar las estimaciones y límites de la Fase 5 con la matriz real.
5. Mantener la Fase 6 aplazada hasta disponer del servicio de subtítulos.
6. Conservar el modo servidor sin mezclarlo silenciosamente con el cliente.

## 14. Referencias técnicas

- [Arquitectura de ffmpeg.wasm](https://ffmpegwasm.netlify.app/docs/overview/)
- [Uso y WORKERFS](https://ffmpegwasm.netlify.app/docs/getting-started/usage/)
- [API de FFmpeg: progreso, montaje y terminate](https://ffmpegwasm.netlify.app/docs/api/ffmpeg/classes/ffmpeg/)
- [Comparativa de rendimiento oficial](https://ffmpegwasm.netlify.app/docs/performance/)
- [Cabeceras necesarias para aislamiento de origen](https://developer.mozilla.org/en-US/docs/Web/HTTP/Reference/Headers/Cross-Origin-Embedder-Policy)
- [Origin Private File System](https://developer.mozilla.org/en-US/docs/Web/API/File_System_API/Origin_private_file_system)
- [Build oficial, códecs y libass](https://github.com/ffmpegwasm/ffmpeg.wasm/blob/main/Dockerfile)
