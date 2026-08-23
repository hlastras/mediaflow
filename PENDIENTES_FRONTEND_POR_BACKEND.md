# Pendientes del frontend dependientes del backend

**Proyecto:** MediaFlow  
**Fecha de inventario:** 21/08/2026  
**Alcance:** elementos del nuevo frontend que están incompletos, desactivados o representados mediante placeholders porque los endpoints actuales no devuelven la información o no ofrecen la acción necesaria.

## 1. Objetivo

Este documento registra la deuda funcional que queda en el frontend después de aplicar el nuevo diseño. Su propósito es que, cuando el backend incorpore los contratos necesarios, se pueda localizar y completar cada parte provisional sin volver a auditar toda la interfaz.

No describe cambios ya resueltos de maquetación, temas, recorte, waveform o zoom. Tampoco implica que deban usarse exactamente los nombres de endpoint propuestos: lo importante es el contrato y el comportamiento que necesita la interfaz.

## 2. Resumen ejecutivo

| Prioridad | Área | Situación actual en el frontend | Dependencia pendiente |
|---|---|---|---|
| Hecho | Tarjeta del medio (P2) | Muestra metadatos reales y fallback visual | Ninguna para la tarjeta; la continuidad de sesión se abordará con el proxy |
| Hecho | Modal de descarga remota | Usa catálogo normalizado, tamaños y opciones ejecutables | Ninguna para la descarga remota directa |
| Hecho | Proxy y exportación remota | P3 reutiliza el proxy y materializa la calidad final al exportar | Ninguna para el recorte rápido en modo cliente |
| Hecho | Archivo local | En cliente permanece en la pestaña; en servidor conserva manifiesto validado | Ninguna para este flujo |
| P1 servidor / Hecho cliente | Recorte/exportación | Ambos motores comparten rango, formato, precisión y operaciones; WASM publica progreso local y FFmpeg nativo continúa síncrono | Trabajo asíncrono solo para el modo servidor y futuros artefactos remotos |
| Hecho en APIs de operación | Errores | Subida, preparación, descarga, progreso, materialización y recorte usan errores JSON estables | Mantener el contrato al añadir nuevos endpoints |
| P1 parcial | Ciclo de vida de trabajos | **Nuevo** cancela y elimina la sesión del proxy remoto | Falta unificar cancelación de descarga, recorte servidor y futuros subtítulos |
| Fuera de esta fase | Subtítulos | Panel visible pero desactivado | Se abordará más adelante cuando exista acceso a IA para transcripción y traducción |
| P2 | Nombre de salida | Se utilizan nombres genéricos `mediaflow-*` | Nombre sugerido basado en título o archivo original y operación aplicada |

## 3. Capacidades que ya ofrece el backend

El frontend puede utilizar actualmente:

- `POST /api/formats`: obtiene metadatos y formatos de `yt-dlp`, y los devuelve en un parcial HTML para HTMX.
- `POST /api/stage/start`: inicia la preparación de un medio remoto.
- `GET /api/progress?id=…`: publica estado y porcentaje de staging o descarga.
- `GET/DELETE /api/jobs/:jobId`: consulta o cancela un trabajo remoto de proxy.
- `GET/DELETE /api/sources/:sourceId`: consulta metadatos seguros o descarta una sesión remota persistida.
- `POST /api/sources/:sourceId/materializations`: devuelve o inicia las materializaciones `preview` y `export`.
- `GET/HEAD /api/artifacts/:artifactId/content`: sirve artefactos opacos con MIME, longitud y rangos de bytes.
- `POST /api/download/start`: inicia una descarga final en segundo plano.
- Las descargas remotas aceptan un `option_id` opaco para MP4, MP3, M4A u OPUS.
- `GET /download/:id`: entrega una descarga finalizada.
- `POST /api/upload`: valida un archivo local con `ffprobe`, persiste su manifiesto y devuelve identidad, metadatos y salidas disponibles.
- `GET /media/:mediaId`: resuelve el manifiesto y sirve el medio preparado sin exponer su nombre físico; conserva temporalmente las rutas antiguas.
- `POST /api/trim`: recorta y devuelve el archivo en la misma petición.

La lógica frontend de reproducción, selección del corte, timecodes, waveform, zoom y controles de comprobación no depende de nuevos endpoints.

## 4. Inventario detallado

### 4.1. Metadatos para la tarjeta del medio (P2) — Resuelto el 22/08/2026

**Estado actual**

`POST /api/formats` entrega en el mismo parcial HTMX los formatos y un contrato de metadatos con:

- Identificador de la fuente.
- Título.
- URL de miniatura HTTP(S).
- Duración en segundos.
- Tipo de medio: vídeo o audio.
- Fuente detectada.
- Dimensiones, con inferencia desde los formatos cuando el resultado principal no las incluye.

La tarjeta muestra título, miniatura, duración, tipo y origen reales. Si no existe miniatura o no puede cargarse, conserva la onda visual como fallback. La detección del dominio en JavaScript permanece únicamente como fallback de compatibilidad.

**Contrato implementado**

El parcial incluye una fila técnica oculta `#mediaMetadata` con los siguientes atributos:

```text
data-source-id
data-title
data-thumbnail-url
data-duration-seconds
data-media-type
data-source-name
data-width
data-height
```

Este formato conserva el endpoint y el flujo HTMX existentes. Podrá sustituirse por un DTO JSON si el futuro modelo de sesión hace innecesaria la tabla técnica.

**Validación realizada**

- Pruebas unitarias de extracción, clasificación, dimensiones y URLs de miniatura seguras.
- Verificación real con un vídeo de YouTube.
- Comprobación de la carga de miniatura y de ambos temas mediante el flujo local.

La propagación de estos metadatos a P3 se resolverá junto con el modelo de sesión y el proxy ligero; no bloquea ni deja incompleta la tarjeta P2.

---

### 4.2. Proxy ligero en segundo plano — Resuelto el 22/08/2026

**Comportamiento implementado**

1. En modo cliente, `POST /api/formats` crea un `sourceId` opaco, persiste un
   manifiesto privado y arranca inmediatamente dos preparaciones concurrentes:
   vídeo ligero y audio independiente.
2. La selección de vídeo favorece un formato progresivo 360p/480p. La pista de
   audio prioriza el idioma original, evita doblajes automáticos y elige la
   mayor calidad compatible. Si el proveedor solo ofrece vídeo y audio
   separados, el navegador los combina sin recodificar mediante FFmpeg WASM.
3. P2 publica estado y progreso real, permite cancelar y conserva disponibles
   **Editar vídeo**, **Editar audio** y **Descargar**.
4. Ambos botones de edición abren P3 inmediatamente con el mismo `sourceId`.
   Audio puede estar disponible antes que vídeo y la onda nunca descarga el
   proxy de vídeo. Si una preparación continúa, el reproductor muestra su
   estado y los controles quedan inactivos hasta que el artefacto necesario
   está listo.
5. El artefacto se sirve con ID opaco mediante
   `/api/artifacts/:artifactId/content`, incluyendo `HEAD`, `Content-Length`,
   MIME, caché privada hasta la caducidad, `Accept-Ranges` y respuestas `206`.
6. Los manifiestos y estados sobreviven al reinicio. Un trabajo que estaba en
   curso se marca como error recuperable; uno terminado sigue reproduciéndose.
7. TTL, cuota total, límite por artefacto, concurrencia y recolección periódica
   son configurables. **Nuevo** cancela y descarta la sesión.

**Exportación relacionada — Resuelta en la Fase 4**

La sesión conserva el catálogo y el plan de pistas de cada `optionId`. Al
exportar, el backend prepara sin recodificar una pista combinada o las pistas de
vídeo/audio separadas. El navegador las descarga con progreso, ejecuta el corte
y mux final con FFmpeg WASM y guarda el resultado localmente. La cancelación
abarca el trabajo remoto, la transferencia y el worker, y un reintento reutiliza
una materialización ya terminada.

**Validación realizada**

- Pruebas unitarias de selección ligera, persistencia, cancelación y artefactos.
- Respuestas reales `HEAD` y `Range` verificadas con `206 Partial Content`.
- Flujo real con YouTube para vídeo y audio, incluida la waveform.
- Reinicio real del servidor conservando la sesión y el artefacto reproducible.

---

### 4.3. Catálogo de exportación y tamaños estimados — Resuelto el 22/08/2026

**Estado actual**

El backend genera un catálogo normalizado junto con el análisis de formatos. El modal remoto ya no agrupa resoluciones ni combina IDs técnicos por su cuenta.

Para cada pista de audio, el catálogo ofrece:

- Una opción MP4 por resolución compatible, priorizando vídeo H.264 y audio AAC.
- Tamaño total de MP4 como suma de vídeo y audio.
- MP3 a 192 kb/s, M4A y OPUS como salidas ejecutables.
- Tamaño exacto cuando la salida reutiliza directamente una pista y `yt-dlp` lo conoce; los MP4 combinados se marcan como aproximados por el overhead del contenedor.
- Una opción recomendada de vídeo y otra de audio.
- Identificadores opacos que encapsulan formatos de origen y contenedor final.

El backend conserva temporalmente los campos antiguos `format_id`, `video_id`, `audio_id` y `container` para no romper staging ni clientes existentes, pero el modal de descarga envía solamente la URL y `option_id`.

**Contrato implementado**

Cada salida se incluye como una fila técnica oculta `data-output-option` en el parcial HTMX, con:

```text
data-option-id
data-output-kind
data-output-format
data-output-resolution
data-output-quality
data-estimated-bytes
data-estimated-size
data-approximate
data-recommended
data-track-key
```

La asociación por pista permite que la opción de idioma elegida en P2 también se respete al exportar vídeo o audio.

**Validación realizada**

- Pruebas unitarias del catálogo, estimaciones, prioridades y codificación de opciones.
- Verificación real de MP4 H.264/AAC, MP3, M4A/AAC y OPUS mediante `ffprobe`.
- Comparación entre tamaños estimados y archivos resultantes.
- Flujo completo desde el modal hasta el estado **Tu archivo está listo**.
- Comprobación visual en escritorio y móvil.

El catálogo específico para un archivo subido no forma parte de este punto; se resolvió de forma independiente en 4.4.

---

### 4.4. Metadatos y exportación de archivos locales — Resuelto el 22/08/2026

**Estado actual**

En modo servidor, `POST /api/upload` inspecciona el contenido real con `ffprobe`
antes de aceptarlo. En modo cliente, la Fase 2 conserva el `File` y una URL de
objeto dentro de la pestaña, inspecciona el códec antes de P3 y bloquea
`/api/upload` explícitamente.

El archivo físico y un manifiesto JSON se guardan en staging. El navegador solo recibe un `mediaId` aleatorio; P3, `/media/:mediaId` y `/api/trim` resuelven internamente ese manifiesto. Así el nombre físico deja de actuar como identidad pública.

**Respuesta implementada**

```json
{
  "mediaId": "media_123",
  "mediaUrl": "/media/media_123",
  "originalName": "entrevista-rio-manzanares.wav",
  "sizeBytes": 188743680,
  "durationSeconds": 2892.4,
  "mediaType": "audio",
  "container": "wav",
  "mimeType": "audio/wav",
  "width": null,
  "height": null,
  "availableOutputs": ["original", "mp3", "m4a", "opus"]
}
```

Los campos antiguos `id`, `url` y `file` continúan temporalmente en la respuesta para no romper clientes anteriores, pero contienen el mismo `mediaId` opaco y nunca el nombre físico.

**Comportamiento implementado**

1. La subida navega a P3 con `mediaId`.
2. P3 muestra el nombre original y recibe duración, tipo, contenedor, MIME, tamaño y dimensiones desde el backend.
3. La modal muestra el formato y tamaño originales; las conversiones incluyen un tamaño estimado.
4. Un audio ofrece conservar el original y convertir a MP3 192 kb/s, M4A/AAC 128 kb/s u OPUS 128 kb/s, omitiendo duplicados del contenedor original.
5. Un vídeo ofrece conservar su contenedor y códecs sin recodificación. No se anuncian conversiones de vídeo que puedan fallar o provocar una transcodificación costosa.
6. `/api/trim` rechaza cualquier salida que no figure en el manifiesto del archivo.

**Validación realizada**

- Pruebas unitarias de clasificación, contenedor, carátulas, salidas, persistencia del manifiesto y contrato de upload.
- Subida real de WAV y MP4, incluyendo nombre original, tamaño, duración, MIME y dimensiones.
- Exportaciones reales WAV, MP3, M4A/AAC, OPUS y MP4 verificadas con `ffprobe`.
- Comprobación visual de P3 y de la modal con formato, tamaños, selector e icono acordes al tipo de medio.

---

### 4.5. Progreso del recorte y exportación local — Resuelto en modo cliente

**Estado actual**

Para archivos locales en modo cliente, el modal ya recibe las fases y el
porcentaje de FFmpeg WASM, permite cancelar/reintentar y ofrece el `Blob` final
sin enviarlo al backend. En modo servidor, `POST /api/trim` continúa procesando
el recorte y devolviendo el attachment en la misma respuesta, sin progreso
consultable.

La Fase 7 unificó el contrato previo al procesamiento. La UI crea una única
solicitud con motor, tipo de medio, fuente, rango, salida y precisión. El
adaptador cliente la entrega a FFmpeg WASM y el adaptador servidor la convierte
al formulario de `/api/trim`. Los dos motores comparten estas operaciones:

- `fast-cut`: conserva streams y puede ajustar el inicio a un fotograma clave.
- `exact-cut`: recodifica a MP4 H.264/AAC para un rango exacto.
- `audio-convert`: genera MP3, M4A/AAC u Opus.
- `video-transcode`: normaliza una fuente incompatible en el motor cliente.

Los errores de estos flujos tienen `{code, message}` estable. La diferencia que
permanece es deliberada y visible: el navegador publica su propio progreso,
mientras `/api/trim` devuelve el resultado al terminar y no ofrece todavía un
trabajo asíncrono consultable.

Marcadores actuales:

- `web/templates/partials/modals.html`: `trimProgressNote`.
- `web/static/js/app.js`: `submitTrim()` y la rama `trim` de `confirmExport()`.

**Acciones necesarias en backend**

- Iniciar el recorte como trabajo asíncrono.
- Publicar solo las fases aplicables:
  - Preparando/descargando origen final.
  - Combinando vídeo y audio.
  - Cortando.
  - Recodificando o convirtiendo.
  - Añadiendo subtítulos.
  - Listo.
- Publicar porcentaje cuando exista y estado indeterminado cuando no.
- Devolver nombre final y URL/ID de descarga.
- Permitir reintento sin perder los timestamps.
- Permitir cancelación.

Puede reutilizarse el modelo de `/api/download/start` y `/api/progress`, ampliando el tipo de trabajo y sus fases.

**Cambio frontend cuando esté disponible**

1. Sustituir el envío del formulario síncrono por el inicio de un trabajo.
2. Mantener abierto el modal M2 durante el procesamiento.
3. Pintar fases, porcentaje y errores reales.
4. Mostrar **Guardar archivo** solo cuando el trabajo esté listo.
5. Eliminar `trimProgressNote`.

**Criterio de aceptación**

El usuario puede conocer el estado del recorte, reintentar un fallo y descargar el resultado sin perder su selección.

---

### 4.6. Subtítulos

**Estado actual**

No existe ningún endpoint de subtítulos. El panel reproduce el diseño final, pero está desactivado y marcado como `Pendiente de backend`.

Marcadores actuales:

- `web/templates/pages/trim.html`: `subtitleToggle`, `subtitlePanel` y fieldset desactivado.
- `web/static/js/app.js`: `toggleSubtitlePanel()`; solo controla apertura y cierre.

**Capacidades necesarias**

- Iniciar una transcripción limitada a `startSeconds` y `endSeconds`.
- Idioma original o autodetección.
- Traducción opcional a un idioma soportado.
- Lista de idiomas disponible desde backend o configuración compartida.
- Estado asíncrono por fases: transcribiendo, traduciendo y listo.
- Resultado WebVTT para preview nativo con `<track>`.
- Resultado SRT para descarga.
- Idioma detectado y/o final.
- Regeneración usando el corte y el idioma actuales.
- Identificador/versionado que permita saber si los subtítulos están desactualizados tras cambiar el corte.
- Integración con la exportación: incrustados, `.srt` separado o ambos.
- Manejo de error y reintento.

**Contrato orientativo**

```json
{
  "subtitleJobId": "sub_123",
  "state": "running",
  "phase": "transcribing",
  "language": "es",
  "range": { "startSeconds": 80, "endSeconds": 225.5 }
}
```

Resultado:

```json
{
  "subtitleId": "subtitle_123",
  "state": "done",
  "language": "es",
  "webvttUrl": "/subtitles/subtitle_123.vtt",
  "srtUrl": "/subtitles/subtitle_123.srt",
  "range": { "startSeconds": 80, "endSeconds": 225.5 }
}
```

**Cambio frontend cuando esté disponible**

1. Quitar `disabled` e `inert` de los controles de configuración, manteniendo `inert` solo cuando el panel esté cerrado.
2. Implementar los estados A–D del diseño: configurar, generando/error, listo y corte desincronizado.
3. Insertar/actualizar un `<track kind="subtitles">` en vídeo.
4. Mostrar texto sincronizado alternativo en audio si producto confirma ese comportamiento.
5. Añadir las opciones de entrega al modal de descarga.
6. Marcar los subtítulos como desactualizados al cambiar el rango y ofrecer **Regenerar**.

**Criterio de aceptación**

La generación no bloquea el editor, el preview usa WebVTT, el cambio de corte se detecta y la exportación aplica la opción de entrega elegida.

---

### 4.7. Errores estructurados y recuperables

**Estado actual**

Varios endpoints devuelven mensajes de texto plano. El frontend puede detectar el código HTTP, pero no distinguir de forma fiable causas como:

- URL inválida.
- Medio privado.
- Restricción geográfica.
- Formato no disponible.
- Fallo de red recuperable.
- Fallo de `yt-dlp`.
- Fallo de ffmpeg.
- Trabajo cancelado.

Esto obliga a usar mensajes genéricos y limita cuándo deben habilitarse **Editar**, **Descargar** o **Reintentar**.

**Contrato necesario**

```json
{
  "error": {
    "code": "SOURCE_PRIVATE",
    "message": "No se pudo obtener el vídeo.",
    "retryable": false,
    "operation": "proxy"
  }
}
```

**Cambio frontend cuando esté disponible**

1. Mapear `error.code` a la microcopy correspondiente.
2. Mostrar el error en el componente donde ocurrió.
3. Mostrar **Reintentar** solo cuando `retryable` sea verdadero.
4. Mantener la URL, corte y selección de salida tras el error.
5. No exponer errores internos completos; mostrar un código corto de soporte cuando proceda.

**Criterio de aceptación**

Cada error aparece localmente con una acción coherente y sin usar `alert()` ni perder el estado del trabajo.

---

### 4.8. Cancelación y ciclo de vida de trabajos

**Estado actual**

El frontend permite empezar un trabajo nuevo, pero el backend no expone una acción para cancelar procesos en curso. Esto afecta al proxy, descarga, recorte y futuros subtítulos.

**Acción necesaria**

- Endpoint de cancelación por `jobId`.
- Estado final `cancelled` distinguible de `error`.
- Cancelación idempotente.
- Limpieza posterior de archivos temporales.
- Asociación de todos los trabajos a una sesión o `sourceId` para poder cancelar el conjunto al descartar.

**Cambio frontend cuando esté disponible**

1. Cancelar trabajos al confirmar **Descartar y empezar**.
2. Cancelar el proxy al elegir descarga directa si deja de ser necesario.
3. Conectar el botón **Cancelar** del modal de progreso.
4. Resolver carreras entre cancelación y finalización sin mostrar un error falso.

**Criterio de aceptación**

Descartar un trabajo detiene los procesos asociados y no deja descargas ni conversiones ejecutándose en segundo plano.

---

### 4.9. Nombre final del archivo

**Estado actual**

Las descargas usan nombres técnicos como `mediaflow-<id>.mp4` o `mediaflow-cut-<fecha>.mp4`. El frontend no dispone de un nombre sugerido estable basado en el título o en el archivo original.

**Información necesaria**

- `suggestedFileName` en la opción de exportación o en el resultado del trabajo.
- Nombre sanitizado por backend.
- Sufijos según operación: `_corte`, `_subtitulado`, idioma, etc.

**Cambio frontend cuando esté disponible**

1. Mostrar el nombre real durante el progreso.
2. Mostrarlo en el estado **Tu archivo está listo**.
3. Usar el mismo nombre en `Content-Disposition`.

**Criterio de aceptación**

El nombre mostrado antes de guardar coincide con el nombre ofrecido por el navegador.

## 5. Orden recomendado de implementación

1. **Completado: metadatos de análisis y catálogo de salidas remotas.**
2. **Metadatos de archivo local.** Elimina inferencias por extensión y conserva el nombre original.
3. **Modelo de sesión y proxy ligero.** Permite el comportamiento real P1 → P2 → P3 del diseño.
4. **Errores JSON y cancelación.** Hace recuperables y seguros los procesos asíncronos.
5. **Recorte/exportación asíncronos.** Completa M2 con fases reales.
6. **Subtítulos, fuera de la fase actual.** Se retomarán cuando exista acceso a IA para transcripción y traducción.
7. **Nombre final y refinamientos.** Retira los últimos placeholders del modal de progreso.

## 6. Lista de retirada de placeholders

Cuando los contratos estén disponibles, buscar y eliminar o sustituir estos textos:

- `El proxy ligero en segundo plano requiere soporte adicional del backend`.
- `El recorte actual no publica progreso por fases…`.
- `Pendiente de backend` en el panel de subtítulos.
- `No existe un endpoint para transcribir, traducir o devolver WebVTT`.

Después de retirar cada placeholder deben validarse ambos temas, el breakpoint móvil, la navegación HTMX, los estados de error y los flujos de vídeo y audio.

## 7. Definición global de terminado

El trabajo pendiente se considera cerrado cuando:

- Ningún componente visible contiene textos provisionales relacionados con backend.
- P2 se construye con metadatos reales.
- El modal solo ofrece salidas ejecutables y muestra tamaños estimados.
- P3 puede abrirse mientras el proxy se prepara y comparte el mismo estado de trabajo.
- Archivo local conserva nombre y metadatos originales.
- El recorte muestra progreso real y finaliza con **Guardar archivo**.
- Los subtítulos recorren los estados A–D y pueden exportarse.
- Todos los trabajos se pueden reintentar o cancelar según corresponda.
- Los errores son locales, estructurados y no destruyen el trabajo del usuario.
- El nombre mostrado del resultado coincide con el nombre descargado.
