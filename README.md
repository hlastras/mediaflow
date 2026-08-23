# MediaFlow

## Documentación técnica

Antes de modificar los flujos multimedia o emprender una refactorización,
consulta [el registro de decisiones técnicas](DECISIONES_TECNICAS.md). Explica
las garantías que no son obvias leyendo solamente el código, especialmente la
precisión de cortes de audio, Web Audio, los dos motores de procesamiento, los
artefactos remotos y los límites de FFmpeg WASM.

## Modo de procesamiento

MediaFlow dispone de dos modos explícitos. Si no se configura nada conserva el
comportamiento actual y procesa con FFmpeg nativo en el servidor:

```bash
MEDIAFLOW_PROCESSING_MODE=server go run ./cmd/mediaflow
```

Para preparar un despliegue donde FFmpeg WASM procese en el navegador:

```bash
MEDIAFLOW_PROCESSING_MODE=client go run ./cmd/mediaflow
```

Solo se aceptan `client` y `server`; un valor desconocido impide arrancar para
evitar mezclar ambos motores silenciosamente. El modo activo se publica en
`<html data-processing-mode="…">` y, en modo cliente, las páginas reciben las
cabeceras COOP/COEP necesarias para `SharedArrayBuffer`.

Las Fases 1 a 5 y la Fase 7 aportan la configuración, la política de
capacidades, el motor WASM endurecido y los flujos local, de previsualización y
de exportación remota. En modo `client`, un archivo local se inspecciona y
permanece en la pestaña mediante una URL `blob:`: no se
llama a `/api/upload`. El recorte rápido, la extracción/conversión de audio, el
progreso, la cancelación y la descarga del resultado se ejecutan en el
navegador. Al pulsar **Nuevo** se liberan el archivo, resultados y worker.

Por seguridad, `/api/upload`, `/api/trim` y las conversiones nativas de audio se
rechazan en modo cliente; no recurren a la CPU del servidor. Una recarga completa del editor
local pierde el `File` deliberadamente y obliga a seleccionarlo de nuevo; la
aplicación no lo persiste en el servidor, IndexedDB ni OPFS.

Para una URL remota, el análisis crea una sesión persistente y comienza a
descargar en paralelo el vídeo de trabajo seleccionado y una pista de audio
independiente. En el editor de vídeo, el toggle **Vídeo/Audio** permite definir
el mismo rango sobre la imagen o sobre la onda sin cambiar la salida: al
exportar sigue generándose vídeo con audio. La waveform reutiliza la pista de
audio independiente. El vídeo usa la variante compatible seleccionada hasta
1080p y, cuando ambas pistas llegan separadas, el navegador las une sin
recodificar mediante FFmpeg WASM. El servidor nunca realiza ese mux en modo
cliente. Las miniaturas y reproductores usan encaje completo para no recortar
medios verticales. Los artefactos usan IDs opacos, caché privada hasta su
caducidad y se sirven con `HEAD` y `Range`; pulsar **Nuevo** cancela/descarta la sesión. La exportación
solicita la calidad final mediante el `sourceId`: el backend descarga las pistas
sin recodificarlas y el navegador las transfiere, recorta, combina cuando sea
necesario y guarda el resultado localmente. El resultado final nunca se sube al
servidor. Tanto la descarga directa de P2 como el recorte de P3 usan este flujo
en modo cliente.

La exportación cliente distingue dos modos para vídeo: **Rápido** conserva los
streams H.264/AAC y puede ajustar el inicio al fotograma clave más próximo;
**Preciso** recodifica a MP4 H.264/AAC. Si la fuente usa VP8, VP9, H.265 u otra
combinación no adecuada para un MP4 ampliamente compatible, MediaFlow fuerza
la recodificación. Para audio se puede conservar o convertir a MP3, M4A/AAC y
Opus. El modal estima tiempo, tamaño de salida y memoria, clasifica el
dispositivo con la RAM/hilos que publica el navegador y bloquea trabajos que
superan sus límites conservadores. La recodificación de vídeo utiliza como
máximo tres hilos; los recortes por copia y las conversiones de audio usan el
núcleo monohilo para evitar el coste de memoria del núcleo multihilo.

El modo servidor expone el mismo selector **Rápido/Preciso** en el editor. La
ruta rápida conserva streams con FFmpeg nativo; la precisa recodifica a MP4
H.264/AAC. Ambos motores comparten los nombres de operación, el contrato de
rango/salida/precisión y los códigos de error. La diferencia intencionada es el
transporte del progreso: WASM informa desde el navegador, mientras que
`/api/trim` continúa siendo una descarga síncrona en modo servidor.

El staging remoto se puede ajustar con estas variables:

```bash
MEDIAFLOW_STAGING_DIR=/ruta/privada/mediaflow
MEDIAFLOW_REMOTE_TTL=2h
MEDIAFLOW_STAGING_MAX_BYTES=4294967296
MEDIAFLOW_REMOTE_ARTIFACT_MAX_BYTES=2147483648
MEDIAFLOW_REMOTE_MAX_JOBS=2
MEDIAFLOW_REMOTE_CLEANUP_INTERVAL=5m
```

Los límites de tamaño se expresan en bytes. Por defecto, las sesiones caducan
en 2 horas, la cuota total es de 4 GiB, cada artefacto puede ocupar hasta 2 GiB
y se permiten dos preparaciones simultáneas.

En modo cliente, los formatos AV1 de una URL se excluyen antes de elegir la
calidad. Los archivos locales MP4/WebM se inspeccionan en el navegador y un AV1
se rechaza antes de abrir el editor. H.264 está confirmado; H.265, VP8, VP9 y
códecs aún desconocidos permanecen marcados como no verificados hasta ampliar
la matriz.

## Datos de formatos de YouTube

El fichero local `data-example.json` se generó para inspeccionar los metadatos y formatos disponibles de un vídeo mediante `yt-dlp`:

```bash
yt-dlp -J "https://www.youtube.com/watch?v=EB5w8CPXWE8" > data-example.json
```

La aplicación no depende de este fichero; obtiene los formatos bajo demanda ejecutando `yt-dlp -J` desde el endpoint `/api/formats`.

## Piloto de FFmpeg WASM

El laboratorio interno de procesamiento en navegador está desactivado por
defecto. Para probarlo:

```bash
MEDIAFLOW_FFMPEG_LAB=1 go run ./cmd/mediaflow
```

Después abre <http://localhost:8080/internal/ffmpeg-lab>. El archivo elegido se
mantiene en el navegador. La pantalla permite probar recorte rápido, conversión
de audio (AAC, MP3, Opus o Vorbis), recodificación de vídeo (H.264, H.265,
VP8 o VP9), subtítulos y cancelación, y exportar las métricas como JSON. El
formulario filtra las combinaciones de audio incompatibles con MP4 o WebM.

Consulta [el plan y su estado](PLAN_PROCESAMIENTO_CLIENTE_FFMPEG_WASM.md) y
[los avisos de terceros](THIRD_PARTY_NOTICES.md) antes de activar este motor en
producción. Los núcleos incluidos declaran licencia GPL-2.0-or-later.

## Verificación

```bash
GOCACHE=/tmp/mediaflow-go-build go test ./...
go vet ./...
go build ./cmd/mediaflow
node --experimental-default-type=module --test test/js/*.test.js
node --check web/static/js/app.js
node --check web/static/js/media-processor.js
```
