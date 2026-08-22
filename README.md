# MediaFlow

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
