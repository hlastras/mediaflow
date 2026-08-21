# MediaFlow

## Datos de formatos de YouTube

El fichero local `data-example.json` se generó para inspeccionar los metadatos y formatos disponibles de un vídeo mediante `yt-dlp`:

```bash
yt-dlp -J "https://www.youtube.com/watch?v=EB5w8CPXWE8" > data-example.json
```

La aplicación no depende de este fichero; obtiene los formatos bajo demanda ejecutando `yt-dlp -J` desde el endpoint `/api/formats`.
