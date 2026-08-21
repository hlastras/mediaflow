# Documento de diseño de usabilidad — Gestor multimedia de vídeo y audio

**Versión:** 1.0 · **Fecha:** 21/08/2026
**Alcance:** experiencia de usuario y flujos. No cubre diseño visual de componentes ni implementación.

---

## 1. Principios de diseño

Estos son los principios acordados que gobiernan todas las decisiones del documento:

1. **Mínimas decisiones por adelantado.** El usuario no decide nada hasta que es imprescindible. Las decisiones de formato y calidad se posponen al final del flujo (exportación), no al principio.
2. **Modelo mental de 3 fases:** Fuente → Espacio de trabajo → Exportar. La app no es un conjunto de features que compiten, sino un embudo con herramientas opcionales.
3. **Herramientas como capas, no como pasos.** Cortar y subtitular no son pantallas de un wizard: son modos opcionales sobre un mismo espacio de trabajo. Quien no las usa, no las ve estorbar.
4. **La espera no bloquea y es útil.** Las descargas en segundo plano se enmascaran mostrando información inmediata (metadatos) y aprovechando el tiempo para la única decisión real del usuario.
5. **Errores locales y recuperables.** Un fallo aparece donde ocurrió, con opción de reintentar, y nunca expulsa al usuario de la pantalla ni le hace perder trabajo (URL pegada, corte marcado, etc.).
6. **Proxy de baja calidad.** El preview del área de trabajo usa una copia ligera descargada automáticamente; la calidad final se aplica solo al exportar. El corte y los subtítulos son metadatos (timestamps + .srt), no tocan píxeles hasta la exportación.

---

## 2. Casos de uso priorizados

| # | Caso de uso | Frecuencia | Clics/acciones objetivo |
|---|---|---|---|
| 1 | Pegar URL y descargar el vídeo (o solo audio) tal cual | Muy alta | Pegar + 1 clic |
| 2 | Pegar URL, recortar un fragmento y descargarlo | Alta | Pegar + Editar + marcar corte + Exportar |
| 3 | Pegar URL y descargar con subtítulos (originales o traducidos) | Alta | Pegar + Editar + activar subtítulos + Generar + Exportar |
| 4 | Archivo local: cortar y/o subtitular | Baja | Soltar archivo + editar + Exportar |

Los casos 2 y 3 son combinables (cortar + subtitular en la misma sesión).

---

## 3. Mapa de pantallas

Solo hay **3 pantallas** (más el modal de exportación):

```
┌─────────────┐      ┌──────────────────┐      ┌─────────────────────┐
│  1. INICIO  │ URL  │  2. TARJETA DEL  │ Editar │ 3. ÁREA DE TRABAJO │
│             │─────▶│     VÍDEO        │──────▶│  (preview + capas)  │
│ URL         │      │  (metadatos +    │      │                     │
│ ───O───     │      │   2 botones)     │      │  [Cortar] [Subtít.] │
│ Dropzone    │      └──────┬───────────┘      └──────────┬──────────┘
└──────┬──────┘             │ Descargar                   │ Exportar
       │ archivo local      ▼                             ▼
       │            ┌───────────────┐             ┌───────────────┐
       └───────────▶│ MODAL EXPORTAR │◀───────────│ MODAL EXPORTAR │
   (directo al área │ (calidad/formato)            │ (+ subtítulos) │
    de trabajo)     └───────────────┘             └───────────────┘
```

- La ruta de **archivo local salta la pantalla 2**: al soltar el archivo se va directo al área de trabajo (el usuario ya tiene el archivo; si no quisiera editarlo, no lo habría subido).
- El caso de uso nº 1 nunca pisa el área de trabajo: Inicio → Tarjeta → Descargar.

---

## 4. Pantalla 1 — Inicio (Fuente)

Layout vertical, patrón familiar de los conversores web:

1. **Campo de texto horizontal** para pegar la URL (YouTube, Twitter, Instagram, etc.).
2. Separador visual: una **"O"**.
3. **Dropzone grande** debajo: arrastrar y soltar un archivo, o clic para abrir el selector de archivos del sistema.

Comportamiento:

- Al pegar una URL válida se lanza automáticamente el análisis de metadatos (spinner suave en el propio campo, 2–3 s) y se pasa a la pantalla 2.
- URL inválida o sitio no soportado → **error inline en el propio campo** ("No se pudo leer esta URL"). El usuario corrige sin cambiar de pantalla.
- Al soltar un archivo → **directo al área de trabajo** (pantalla 3), sin pasos intermedios.
- **Formatos de entrada aceptados (v1):** los comunes — MP4, WebM, MP3, WAV, M4A. Formato raro → mensaje claro "Formato no soportado" en la propia dropzone. No se promete de más.

---

## 5. Pantalla 2 — Tarjeta del vídeo (solo ruta URL)

Aparece en cuanto llegan los metadatos (título, miniatura, duración). El usuario confirma de un vistazo que ha acertado con la URL.

**En paralelo y en segundo plano**, el servidor comienza a descargar el **proxy de baja calidad** (360p/480p, o solo audio para la onda). Barra de progreso discreta en la tarjeta. Esta descarga puede tardar de segundos a un minuto según el vídeo — por eso no bloquea nada.

Contenido de la pantalla:

- Miniatura + título + duración.
- **Dos únicos botones:**
  - **Descargar** → abre el modal de exportación. No espera al proxy (se cancela). Resuelve el caso de uso nº 1 con pegar + 1 clic.
  - **Editar** → pasa al área de trabajo. Si el proxy aún no está listo, se muestra el progreso dentro del área de trabajo hasta que lo esté.

Errores:

- Fallo en la descarga del proxy (vídeo privado, geo-bloqueo, caída) → error en la propia tarjeta con botón **Reintentar**. La URL no se pierde.

---

## 6. Pantalla 3 — Área de trabajo

Regla de oro: **el preview es el centro, las herramientas orbitan alrededor.**

### 6.1. Preview central (fijo)

- **Vídeo:** reproductor tipo YouTube con play y barra de progreso.
- **Audio:** visualización de la onda con zoom fácil. *(Interfaz ya diseñada y validada — no se toca.)*
- El preview reproduce el **proxy ligero**, no el archivo final.

### 6.2. Capa "Cortar" (siempre presente, neutra por defecto)

Interfaz actual, que se conserva tal cual:

- Barras verticales sobre el preview para marcar inicio y fin del corte.
- Campo de texto editable para el **corte inicial** (min:seg:ms) + botón "Inicio" (fijar a 00:00).
- Campo de texto editable para el **corte final** + botón "Fin" (fijar al final del medio).
- Tres botones de comprobación: **Reproducir corte** (entero), **Inicio** (3 primeros segundos del corte), **Final** (3 últimos segundos del corte).

Estado por defecto: sin corte = medio completo (barras en los extremos). Cortar es **opcional sin decisión**: quien no corta, no toca nada.

### 6.3. Capa "Subtítulos" (activable, con 4 estados)

| Estado | Comportamiento |
|---|---|
| **1. Inactivo** | Solo un botón/toggle "Subtítulos" en la barra de herramientas. No ocupa espacio. |
| **2. Configurar** | Al activar: selector de idioma de salida — **"Original"** (preseleccionado) o **"Traducir a [dropdown]"** — y botón **Generar subtítulos**. Nada más. |
| **3. Generando** | Mensaje de estado por fases ("Transcribiendo…" / "Traduciendo…"). Sin barra de progreso determinista (duración desconocida). Si falla: el mensaje pasa a rojo con error y opción de reintentar. El resto del área de trabajo sigue operativa. |
| **4. Listo** | Los subtítulos se muestran sobre el preview + botón **Regenerar**. |

Decisiones de alcance (v1):

- **Sin edición de texto ni de timestamps.** Lo que genera Whisper se quema tal cual. (Posible ampliación futura.)
- **Regenerar sí está permitido** — cubre dos situaciones: el usuario cambió el corte (sobre todo si lo amplió y hay tramo sin transcribir) o quiere otro idioma.
- La transcripción se hace **solo sobre el rango cortado**, no sobre el medio completo.
- Si el corte cambia después de generar subtítulos → **aviso "el corte cambió — regenerar subtítulos"**. No se diseña sincronización automática compleja.

Nota técnica (riesgo resuelto): la previsualización de subtítulos sin quemarlos es viable en web — elemento HTML5 `<video>` con `<track>` en formato WebVTT (conversión trivial desde la salida de Whisper). El quemado con ffmpeg solo ocurre en la exportación final.

### 6.4. Salida

Un único botón **Exportar** que abre el modal de exportación.

---

## 7. Modal de Exportar / Descargar

Mismo modal para ambas rutas (Descargar directo desde la tarjeta, o Exportar desde el área de trabajo). **Dos niveles, sin modo experto:**

### Nivel 1 — visible para todos

- Tarjeta **"Vídeo (mejor calidad)"** — preseleccionada. Subtexto informativo en gris: "1080p · MP4 · ~450 MB".
- Tarjeta **"Solo audio (mejor calidad)"** — subtexto: "MP3/M4A · ~23 MB".
- Botón grande **Descargar**.

La calidad no se pregunta: se informa. El 80 % de usuarios pulsa Descargar sin pensar.

### Nivel 2 — "Opciones avanzadas" (plegado)

- Dropdown **Resolución**: solo las disponibles para ese vídeo (1080p / 720p / 480p / 360p…), cada una con tamaño estimado.
- Dropdown **Formato** (audio): MP3 / M4A / OPUS.

**Los codecs no se exponen nunca** (avc1, vp9, av01…). El backend agrupa los formatos crudos de yt-dlp por resolución, elige internamente el mejor codec y ffmpeg normaliza la salida (vídeo siempre a MP4). El usuario que necesita elegir codec usa yt-dlp directamente: no es el público de esta app.

Si hay subtítulos generados, el modal añade la opción de entrega: **quemar en el vídeo / archivo .srt aparte / ambos**.

Ruta de archivo local: el modal se simplifica — no hay resoluciones que elegir, solo formato de salida.

**Nota de mantenimiento:** este modal es una pieza aislada del flujo; iterar sobre él (añadir o quitar opciones) es barato y no afecta al resto del diseño.

---

## 8. Proceso de exportación (espera larga)

Al confirmar la exportación:

- Modal de progreso con **fases nombradas**: "Descargando vídeo → Cortando → Añadiendo subtítulos → Listo".
- Al terminar: botón grande **Guardar archivo**.
- Si algo falla: ventana de error "Algo ha salido mal en la exportación" con opción de reintentar.

Nota técnica: el corte y la recodificación se ejecutan en el **frontend con ffmpeg compilado a WASM**; el servidor descarga la calidad elegida y la sirve al cliente (actúa de proxy de red).

---

## 9. Modelo de sesión (v1)

- **Un trabajo a la vez.** Sin cola ni historial de descargas.
- Botón **"Nuevo"** siempre visible para empezar otro trabajo, con confirmación si hay trabajo sin exportar.
- Anotado como evolución futura: cola/historial de trabajos (afectaría a la navegación global; se descarta conscientemente en v1).

---

## 10. Resumen de decisiones y descartes

| Decisión | Elegido | Descartado |
|---|---|---|
| Entrada | Campo URL + "O" + dropzone, en vertical | Toggle URL/local; componente único mixto |
| Momento de elegir calidad | Al final (modal de exportar) | Al pegar la URL |
| Preview | Proxy de baja calidad automático | Descargar la calidad final para previsualizar |
| Pantalla post-URL | Tarjeta con metadatos + 2 botones | Lista de formatos + decisiones inmediatas |
| Cortar y subtitular | Capas opcionales sobre un área de trabajo | Wizard de pasos; pantallas separadas por feature |
| Edición de subtítulos | Ninguna en v1 (se pegan tal cual); solo Regenerar | Editar texto; editar timestamps; re-traducir tramos |
| Selección de codecs | Nunca expuesta; backend normaliza a MP4 | Modo experto con la tabla completa de yt-dlp |
| Archivo local | Directo al área de trabajo | Tarjeta intermedia con botones |
| Formatos de entrada locales | Comunes (MP4, WebM, MP3, WAV, M4A) con error claro | Aceptar cualquier contenedor |
| Sesión | Un trabajo a la vez + botón "Nuevo" | Cola/historial (futuro) |
| Errores | Locales, inline, con Reintentar, sin perder estado | Pantallas de error globales |

---

## 11. Pendientes / riesgos abiertos

1. **Verificar en implementación** el rendimiento del preview de subtítulos con `<track>`/WebVTT en el reproductor del cliente (riesgo bajo: soporte nativo del navegador).
2. Definir el **tamaño/calidad exacta del proxy** (360p vs 480p; solo-audio para la onda) según pruebas reales de tiempos de descarga.
3. Ajustar los **tamaños estimados** mostrados en el modal de exportación (yt-dlp los da aproximados en algunos formatos m3u8).
4. Evolución futura anotada: edición de subtítulos (texto/timestamps), cola/historial de trabajos.
