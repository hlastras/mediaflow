# MediaFlow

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

La Fase 1 aporta la configuración, la política de capacidades y el motor WASM
endurecido, pero todavía no conecta la exportación del editor al navegador. Por
seguridad, en modo `client` `/api/trim` y las conversiones nativas de audio se
rechazan con `client_processing_required`; no recurren a la CPU del servidor.
La integración de archivos locales corresponde a la Fase 2 y la de medios
remotos a las fases 3 y 4.

En modo cliente, los formatos AV1 de una URL se excluyen antes de elegir la
calidad. Una subida AV1 al flujo heredado se rechaza tras `ffprobe` con
`unsupported_input_codec`. H.264 está confirmado; H.265, VP8, VP9 y códecs aún
desconocidos permanecen marcados como no verificados hasta ampliar la matriz.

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
