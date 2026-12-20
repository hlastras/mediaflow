# Comprobación de subtítulos con proveedores reales

La implementación se prueba automáticamente con proveedores simulados y medios
locales. Esta guía cubre las comprobaciones que requieren tus claves. Introduce
las claves solo en tu `.env`; no hace falta compartirlas en el chat.

## Arranque

1. Copia `.env.example` a `.env` y completa `GROQ_API_KEY` y `OPENROUTER_API_KEY`.
2. Define `MEDIAFLOW_OPENROUTER_TRANSLATION_MODEL` con el ID de un modelo de texto
   de OpenRouter que quieras probar. Es independiente del modelo de Scribe.
3. Construye y arranca:

```bash
docker build -t mediaflow:local .
docker run --rm --name mediaflow \
  -p 127.0.0.1:8080:8080 --env-file .env mediaflow:local
```

Abre <http://localhost:8080>. El panel debería mostrar los proveedores que has
configurado. Para el segundo modo, para el contenedor, cambia
`MEDIAFLOW_PROCESSING_MODE` en `.env` y vuelve a arrancarlo. El staging de estos
comandos desaparece al eliminar el contenedor.

## Prueba corta de extremo a extremo

Usa primero un vídeo con 15–30 segundos de voz clara en inglés y dos personas.
Selecciona un corte que empiece después de cero, para comprobar el offset.

| Comprobación | Resultado esperado |
|---|---|
| Groq sin identificar hablantes | Trabajo finaliza; preview sincronizado y SRT original descargable |
| Cambiar a `whisper-large-v3` en `.env` y recrear | La misma interfaz usa el modelo nuevo sin reconstruir la imagen |
| Activar identificar hablantes | Se selecciona OpenRouter; el resultado mantiene etiquetas de hablante |
| Mostrar etiquetas y asignar nombres debajo de la casilla | El preview, los SRT y el vídeo quemado muestran los nombres; original y traducción usan el mismo mapa |
| Vaciar un nombre o desmarcar Mostrar etiquetas | Un campo vacío usa la etiqueta predeterminada; desmarcar oculta los prefijos y conserva los nombres para volver a activarlos |
| Traducir a español | Se conserva el original y se crea otra pista con idénticos índices y tiempos |
| Original abajo, español arriba | Preview muestra ambos; MP4 quemado tiene las dos posiciones |
| Invertir las posiciones | No vuelve a llamar a IA; el nuevo MP4 invierte los idiomas |
| Descargar SRT separados | ZIP con el medio y uno/dos SRT; pueden abrirse manualmente con VLC |
| Cambiar el corte | Se indica resultado desactualizado; no exporta SRT del rango anterior |
| Cancelar o pulsar Nuevo | Se detiene el trabajo local/proxy y se liberan los resultados de la sesión |
| Archivo de audio | Permite SRT/traducción; quemado está deshabilitado |
| Sin claves | MediaFlow arranca y conserva recorte/exportación; la generación está deshabilitada |

Repite el flujo con un archivo local y una URL remota en cada modo. En cliente,
comprueba que la exportación remota mantiene el audio elegido aunque las pistas
se preparen por separado. Empieza por un fragmento pequeño; esta versión no
divide audio ni traducciones grandes.

Si una llamada falla, devuelve el código/mensaje de error y el modelo elegido,
sin claves. Un resultado de Scribe sin tiempos/hablantes o una traducción con
otro número de bloques debe fallar de forma visible, en vez de entregar un SRT
incompleto. Comparar la calidad lingüística de los modelos queda a tu criterio.

Las palabras de duración cero, incluidas las que colapsan al redondear a
milisegundos, se conservan en el texto del bloque y no invalidan la
transcripción. Si un bloque o segmento completo no tiene duración, recibe
un milisegundo para poder representarse en un SRT. Los tiempos invertidos,
ausentes, negativos o fuera del fragmento siguen produciendo un error.

Los nombres se editan en el panel de resultados, debajo de **Mostrar etiquetas
de hablantes**. Cada campo identifica el ID original (por ejemplo, `speaker_0`)
y acepta un nombre de hasta 80 caracteres. Los cambios se aplican en el editor
y en la exportación, sin enviar una nueva petición de transcripción o
traducción. Al regenerar el original o eliminar los subtítulos se reinician
los nombres, porque los IDs pueden pertenecer a otras voces.

## Diagnóstico de respuestas de transcripción

Si el proveedor responde pero su resultado falla al convertirlo a subtítulos,
MediaFlow conserva un diagnóstico privado bajo
`MEDIAFLOW_STAGING_DIR/subtitles/diagnostics/<jobId>.json`. Con la configuración
predeterminada, esa ruta está dentro del contenedor:

```text
/tmp/mediaflow-staging/subtitles/diagnostics/<jobId>.json
```

El fichero incluye la respuesta original, el modelo, el error y los índices y
tiempos problemáticos. Permite reproducir la validación sin volver a enviar audio
al proveedor. Los mensajes públicos no contienen la transcripción ni la
respuesta completa; el fichero caduca con su trabajo y respeta la cuota de
staging. Solo se guarda si cabe en los límites configurados y la escritura
termina correctamente.

Para sacar los diagnósticos sin consultar variables ni claves:

```bash
docker cp mediaflow:/tmp/mediaflow-staging/subtitles/diagnostics ./diagnosticos-subtitulos
```

Si usas otra ruta de staging, sustituye el prefijo del comando. Los intentos
anteriores a este cambio conservan únicamente el estado/error del trabajo: su
respuesta original no se puede recuperar desde esos manifiestos.
