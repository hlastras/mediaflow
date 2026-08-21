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
| P0 | Tarjeta del medio (P2) | Muestra placeholders explícitos | Metadatos: título, miniatura, duración, tipo y origen |
| P0 | Modal de descarga | Usa formatos crudos y muestra tamaños pendientes | Catálogo de salidas agrupado por resolución/formato con tamaño total estimado |
| P1 | Proxy de edición | Se prepara al pulsar **Editar** y no en segundo plano | Proxy ligero, progreso, reintento y cancelación asociados a una sesión |
| P1 | Archivo local | Solo se conserva el nombre técnico del staging | Metadatos del archivo original y catálogo real de conversiones |
| P1 | Recorte/exportación | La petición es síncrona y no publica fases | Trabajo asíncrono de recorte con progreso, error, reintento y descarga posterior |
| P1 | Errores | Algunos endpoints responden texto plano | Errores JSON estables, localizables y recuperables |
| P1 | Ciclo de vida de trabajos | **Nuevo** no puede cancelar procesos en backend | Cancelación de proxy, descarga, recorte y subtítulos |
| P2 | Subtítulos | Panel visible pero desactivado | Transcripción, traducción, WebVTT/SRT, regeneración y exportación |
| P2 | Nombre de salida | Se utilizan nombres genéricos `mediaflow-*` | Nombre sugerido basado en título o archivo original y operación aplicada |

## 3. Capacidades que ya ofrece el backend

El frontend puede utilizar actualmente:

- `POST /api/formats`: obtiene formatos crudos de `yt-dlp` y devuelve filas HTML.
- `POST /api/stage/start`: inicia la preparación de un medio remoto.
- `GET /api/progress?id=…`: publica estado y porcentaje de staging o descarga.
- `POST /api/download/start`: inicia una descarga final en segundo plano.
- `GET /download/:id`: entrega una descarga finalizada.
- `POST /api/upload`: almacena un archivo local y devuelve su ruta de staging.
- `GET /media/:file`: sirve el medio preparado para previsualización.
- `POST /api/trim`: recorta y devuelve el archivo en la misma petición.

La lógica frontend de reproducción, selección del corte, timecodes, waveform, zoom y controles de comprobación no depende de nuevos endpoints.

## 4. Inventario detallado

### 4.1. Metadatos para la tarjeta del medio (P2)

**Estado actual**

`POST /api/formats` solo proporciona filas con formatos. No entrega los metadatos necesarios para construir la tarjeta diseñada. Por ello, la interfaz muestra de forma intencionada:

- `Título pendiente del backend`.
- Badge `Metadatos pendientes`.
- Duración `--:--`.
- Una onda genérica en lugar de miniatura.
- El dominio de la URL inferido en el navegador como origen.

Marcadores actuales:

- `web/templates/pages/home.html`: `mediaThumbnail`, `mediaDuration`, `mediaCardTitle`, `sourceBadge` y `mediaMeta`.
- `web/static/js/app.js`: funciones `sourceName()` y `revealMediaCard()`.

**Información necesaria**

- Identificador estable del medio o de la sesión.
- Título.
- URL de miniatura o indicación de que no existe.
- Duración exacta en segundos.
- Tipo: `video` o `audio`.
- Fuente detectada: YouTube, Vimeo, Instagram, etc.
- Opcionalmente: ancho, alto y nombre del autor/canal si producto decide mostrarlos en el futuro.

**Contrato orientativo**

Puede ampliarse `/api/formats` o crearse un endpoint de análisis. Ejemplo conceptual:

```json
{
  "sourceId": "src_123",
  "title": "Cómo entrenar a tu dragón — charla completa",
  "thumbnailUrl": "https://…",
  "durationSeconds": 3734.25,
  "mediaType": "video",
  "sourceName": "YouTube",
  "width": 1920,
  "height": 1080
}
```

**Cambio frontend cuando esté disponible**

1. Sustituir los placeholders de P2 por los valores devueltos.
2. Eliminar la nota informativa sobre metadatos pendientes.
3. Usar la duración real también en la navegación hacia el área de trabajo mientras se prepara el proxy.
4. Dejar de inferir el origen a partir del hostname salvo como fallback.

**Criterio de aceptación**

La tarjeta puede pintarse completa sin texto provisional y mantiene título, miniatura y duración aunque la preparación del proxy falle.

---

### 4.2. Proxy ligero en segundo plano

**Estado actual**

El diseño plantea iniciar un proxy de baja calidad tras analizar la URL. El backend actual solo permite iniciar un staging genérico y el frontend lo hace al pulsar **Editar**. Este archivo puede corresponder al formato final seleccionado, no necesariamente a un proxy 360p/480p.

La tarjeta muestra `Previsualización bajo demanda` y explica que el proxy en segundo plano está pendiente.

Marcadores actuales:

- `web/templates/pages/home.html`: `proxyState`.
- `web/static/js/app.js`: `stageForEditing()`.

**Acciones necesarias en backend**

- Crear el proxy automáticamente a partir de un `sourceId` o sesión.
- Elegir internamente una variante ligera adecuada:
  - Vídeo: 360p/480p con audio.
  - Audio: archivo ligero compatible con Web Audio para dibujar la onda.
- Publicar `pending`, `running`, `done` y `error` con porcentaje cuando sea posible.
- Devolver `mediaUrl`, tipo MIME, duración y dimensiones del proxy.
- Permitir reintentar.
- Permitir cancelar el proxy cuando el usuario elige descarga directa o pulsa **Nuevo**.
- Mantener el trabajo aunque el usuario navegue de P2 a P3.

**Cambio frontend cuando esté disponible**

1. Iniciar el proxy en cuanto termina el análisis.
2. Sustituir la nota provisional por la barra de progreso del mockup.
3. Mostrar `Previsualización lista` al completar.
4. Abrir P3 inmediatamente; si el proxy sigue en curso, mostrar allí el estado de carga y deshabilitar temporalmente los controles del medio.
5. Implementar **Reintentar** sobre el mismo `sourceId`.
6. Cancelar el proxy al iniciar una descarga directa.

**Criterio de aceptación**

P2 informa del progreso real sin bloquear **Editar** ni **Descargar**, y P3 puede esperar al mismo trabajo sin iniciar una segunda descarga.

---

### 4.3. Catálogo de exportación y tamaños estimados

**Estado actual**

El frontend oculta la tabla técnica de `yt-dlp` y agrupa visualmente sus filas lo mejor posible. Sin embargo:

- El tamaño de una pista de vídeo no equivale al tamaño final de vídeo más audio.
- No existe un tamaño estimado de la salida recodificada.
- No se conoce una opción canónica de `mejor calidad` ya normalizada.
- La agrupación por resolución se realiza en cliente y puede contener información incompleta.
- MP3 funciona como salida de audio; M4A y OPUS aparecen desactivados con el texto `pendiente backend`.
- No hay catálogo específico para archivo local.

Marcadores actuales:

- `web/templates/partials/modals.html`: `videoSizeText`, `audioSizeText`, `resolutionSelect`, `formatSelect` y la nota de opciones pendientes.
- `web/static/js/app.js`: `parseFormats()`, `populateRemoteExport()`, `updateExportKindUI()` y `buildRemoteFields()`.

**Información necesaria**

El backend debe exponer opciones orientadas a producto, no codecs crudos:

- Opción recomendada de vídeo.
- Resoluciones disponibles, una entrada por resolución.
- Formato final normalizado, inicialmente MP4 para vídeo.
- Opción recomendada de audio.
- Formatos de audio realmente ejecutables: MP3, M4A y OPUS.
- Tamaño estimado total de cada salida.
- Identificador opaco de cada opción para no reconstruir combinaciones de `format_id` en el navegador.
- Indicación de si el tamaño es exacto o aproximado.

**Contrato orientativo**

```json
{
  "outputs": {
    "video": [
      {
        "optionId": "video_1080_mp4",
        "resolution": 1080,
        "format": "mp4",
        "estimatedBytes": 471859200,
        "recommended": true
      }
    ],
    "audio": [
      {
        "optionId": "audio_best_m4a",
        "format": "m4a",
        "estimatedBytes": 24117248,
        "recommended": true
      }
    ]
  }
}
```

**Cambio frontend cuando esté disponible**

1. Dejar de leer celdas de una tabla HTML oculta.
2. Pintar las radio-tarjetas y selects directamente desde `outputs`.
3. Mostrar tamaños con el indicador aproximado cuando corresponda.
4. Activar M4A/OPUS únicamente si existe una opción ejecutable.
5. Enviar solo `optionId` al iniciar la descarga.

**Criterio de aceptación**

El modal no muestra `Tamaño pendiente`, nunca expone codecs y cada opción visible puede descargarse correctamente.

---

### 4.4. Metadatos y exportación de archivos locales

**Estado actual**

`POST /api/upload` devuelve `id`, `url` y el nombre técnico del staging. El frontend no recibe:

- Nombre original persistido.
- Tamaño.
- Duración.
- Tipo de media.
- Contenedor y MIME validados.
- Dimensiones del vídeo.
- Formatos de conversión realmente soportados.

Por ello P3 puede mostrar un nombre técnico como `Medio preparado.mp4`, y el modal local muestra `Tamaño pendiente`.

Marcadores actuales:

- `web/templates/partials/modals.html`: `localExportCard` y `localFormatText`.
- `web/static/js/app.js`: `uploadLocalFile()`, `friendlyMediaName()` y la rama local de `openExport()`.

**Respuesta de upload necesaria**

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

**Cambio frontend cuando esté disponible**

1. Navegar a P3 con `mediaId`, no con el nombre físico del staging.
2. Mostrar el nombre original, duración y tipo desde backend.
3. Mostrar tamaño y formato original en el modal.
4. Activar únicamente las conversiones incluidas en `availableOutputs`.
5. Evitar inferir audio/vídeo exclusivamente por extensión.

**Criterio de aceptación**

Un archivo local conserva su identidad durante todo el flujo y todas las conversiones ofrecidas son válidas.

---

### 4.5. Progreso del recorte y exportación local

**Estado actual**

`POST /api/trim` procesa el recorte y devuelve el attachment en la misma respuesta. No existe identificador de trabajo ni progreso consultable. El modal informa de esta limitación y se cierra después de enviar el formulario.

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

1. **Metadatos de análisis y catálogo de salidas.** Completa P2 y el modal sin cambiar todavía el procesamiento.
2. **Metadatos de archivo local.** Elimina inferencias por extensión y conserva el nombre original.
3. **Modelo de sesión y proxy ligero.** Permite el comportamiento real P1 → P2 → P3 del diseño.
4. **Errores JSON y cancelación.** Hace recuperables y seguros los procesos asíncronos.
5. **Recorte/exportación asíncronos.** Completa M2 con fases reales.
6. **Subtítulos.** Activa los cuatro estados del panel y su integración con exportación.
7. **Nombre final y refinamientos.** Retira los últimos placeholders del modal de progreso.

## 6. Lista de retirada de placeholders

Cuando los contratos estén disponibles, buscar y eliminar o sustituir estos textos:

- `Metadatos pendientes`.
- `Título pendiente del backend`.
- `duración pendiente`.
- `El endpoint actual no devuelve título, miniatura ni duración`.
- `El proxy ligero en segundo plano requiere soporte adicional del backend`.
- `Tamaño total pendiente`.
- `Tamaño estimado pendiente`.
- `Tamaño pendiente`.
- `M4A · pendiente backend`.
- `OPUS · pendiente backend`.
- `Los tamaños agregados y las alternativas M4A/OPUS…`.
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

