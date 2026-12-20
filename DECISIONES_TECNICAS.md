# Registro de decisiones técnicas de MediaFlow

**Última actualización:** 20/12/2026
**Alcance:** decisiones de producto, diseño y arquitectura que condicionan una
refactorización aunque su motivación no sea evidente al leer solamente el
código.

## 1. Cómo utilizar este documento

Este registro complementa el README y los documentos de arquitectura y
compatibilidad. Explica las decisiones que evitan que una refactorización
reintroduzca problemas ya investigados.

Estados utilizados:

- **Vigente:** forma parte del comportamiento aceptado y debe preservarse o
  sustituirse por una solución que mantenga sus garantías.
- **Temporal:** está implementado para facilitar la evolución del producto,
  pero existe una dirección futura conocida.
- **Pendiente:** decisión de producto acordada, todavía sin implementación
  completa.

Si una refactorización contradice una decisión vigente, debe actualizar este
documento explicando qué garantía se mantiene de otra manera o por qué deja de
ser necesaria.

## 2. Resumen

| ID | Estado | Decisión |
|---|---|---|
| DT-001 | Vigente | Mantener SSR + HTMX y JavaScript acotado a interacciones multimedia complejas. |
| DT-002 | Vigente | Conservar controles de corte propios y la waveform funcional, aunque P3 se aparte del mockup. |
| DT-003 | Vigente | Usar azul frío para representar el rango de corte y ámbar para contenido/progreso. |
| DT-004 | Vigente | No usar copia de streams para cortes de audio que prometen precisión de milisegundos. |
| DT-005 | Vigente | Previsualizar rangos de audio con el reloj de Web Audio, no deteniendo un `<audio>` mediante timers. |
| DT-006 | Vigente | Seleccionar explícitamente procesamiento `client` o `server`, sin fallback silencioso. |
| DT-007 | Vigente | En modo cliente, los archivos locales no abandonan el navegador. |
| DT-008 | Vigente | Para fuentes remotas, separar proxy de edición y origen de exportación. |
| DT-009 | Vigente | Descargar en paralelo el vídeo de trabajo seleccionado y un audio independiente de máxima calidad. |
| DT-010 | Vigente | Elegir la mejor calidad compatible y priorizar el audio original frente a doblajes automáticos. |
| DT-011 | Vigente | Centralizar capacidades de códecs y rechazar AV1 antes de procesar en el núcleo WASM actual. |
| DT-012 | Vigente | Limitar a tres hilos la codificación de vídeo de producción; usar monohilo para copia y audio. |
| DT-013 | Vigente | Diferenciar exportación de vídeo rápida y precisa. |
| DT-014 | Vigente | Usar sesiones y artefactos opacos, con TTL, cuota, cancelación y soporte `Range`. |
| DT-015 | Vigente | Compartir el contrato de exportación entre motores, aunque su transporte de progreso sea distinto. |
| DT-016 | Vigente | Subtítulos con transcripción/traducción por proxy, contrato temporal compartido y fuente empaquetada. |
| DT-017 | Vigente | Evolucionar el backend hacia un monolito modular solo después de caracterizar todos los casos de uso. |
| DT-018 | Vigente | Vídeo y waveform son dos vistas del mismo rango; cambiar de vista no cambia la salida. |

## 3. Decisiones detalladas

### DT-001 — SSR + HTMX como arquitectura de interfaz

**Contexto**

El rediseño visual no es una autorización para convertir MediaFlow en una SPA.
La aplicación debe seguir siendo pequeña, desplegable como un único servicio y
usable con renderizado del servidor.

**Decisión**

- Go y `html/template` generan las páginas y parciales.
- HTMX conserva la navegación y los intercambios parciales.
- JavaScript se reserva para aquello que el navegador debe ejecutar de forma
  local: waveform, selección temporal, reproducción, sesiones de archivos,
  transferencia con progreso y FFmpeg WASM.
- El HTML entregado en los mockups se reutiliza cuando no entra en conflicto
  con comportamiento ya validado.

**Consecuencia para un refactor**

No introducir un framework SPA únicamente para reorganizar componentes. Un
cambio de arquitectura necesitaría una ventaja concreta y debería conservar
la navegación progresiva y el despliegue sencillo.

### DT-002 — P3 conserva la interacción multimedia existente

**Contexto**

Los mockups de vídeo y audio no representaban toda la funcionalidad que ya era
usable: waveform real, zoom centrado en el puntero, selección arrastrable,
marcas verticales, sombreado del rango y una barra de reproducción separada.
Los controles nativos de `<video>` no permiten dibujar el rango con el nivel de
control requerido.

**Decisión**

- El elemento de audio/vídeo reproduce el medio, pero el transporte visible es
  un componente propio y separado.
- Audio mantiene una waveform Canvas obtenida de muestras reales decodificadas
  en el navegador.
- El zoom conserva el instante bajo el puntero y se limita al viewport de la
  onda; inicio, fin, selección y playhead comparten la misma transformación
  tiempo ↔ píxel.
- La rueda o gesto vertical controla el zoom incluso si el puntero está sobre
  un handle. El gesto horizontal desplaza el viewport sin cambiar el zoom;
  `Mayús + rueda` ofrece el mismo desplazamiento a ratones sin rueda lateral.
- El máximo no es un valor global fijo: se calcula como `duración / 0,3 s`.
  Por tanto, el mayor zoom siempre muestra una ventana temporal de 0,3 s
  (o el medio completo si dura menos), independientemente de si el audio dura
  segundos u horas.
- P3 conserva botones explícitos para llevar el inicio a cero y el final a la
  duración total, además de timecodes editables.
- Al entrar no existe una selección implícita de todo el medio.
- La barra de progreso es fina y contiene dentro de sí el rango y sus handles.
- Vídeo y audio comparten el lenguaje de selección aunque solo audio dibuje la
  waveform.
- La pantalla de vídeo debe caber razonablemente en una ventana útil de un
  portátil de 13 pulgadas; no volver a imponer una altura fija que esconda los
  controles inferiores.

**Consecuencia para un refactor**

La waveform y la barra no son decoración intercambiable por controles nativos.
Antes de reemplazarlas hay que demostrar selección, zoom, edición manual,
preview y accesibilidad equivalentes.

### DT-003 — Código de color del rango

**Contexto**

El rojo original no destacaba suficientemente junto al ámbar de la waveform,
especialmente para usuarios con daltonismo. Además, ámbar ya significa
contenido reproducido o disponible.

**Decisión**

- Ámbar representa onda/progreso.
- Azul frío representa rango de corte en toda P3.
- En tema oscuro, los handles usan `#60a5fa` con 2 px; la banda de waveform
  usa `rgba(96, 165, 250, 0.15)` y la banda de la barra fina
  `rgba(96, 165, 250, 0.28)`.
- El tema claro utiliza equivalentes de mayor contraste definidos como tokens,
  no colores dispersos en componentes.

**Consecuencia para un refactor**

No reutilizar el azul para progreso ni volver a rojo sin una prueba de
contraste y distinguibilidad. La semántica es “azul = rango de corte”.

### DT-004 — Los cortes exactos de audio siempre decodifican y codifican

**Contexto**

`-c copy` no corta audio en cualquier milisegundo: solo puede conservar paquetes
o tramas completos. En la muestra de regresión, solicitar `0 → 3.849` sobre
WAV llegó a producir salidas de aproximadamente `3.883` o `3.925333` según el
motor. MP3 tiene además tramas de 1152 muestras: a 48 kHz son 24 ms.

El fallo parecía visual porque la salida incluía una parte del golpe posterior,
pero la waveform y el timecode eran correctos. El problema era la granularidad
de la copia de streams.

**Decisión**

- Todo corte de audio pasa por `audio-convert`, incluso si el usuario elige
  “Original”.
- WAV original se decodifica y vuelve a escribir como PCM `s16le`; sigue siendo
  sin pérdida.
- MP3 se genera con `libmp3lame`, M4A con AAC y Opus con `libopus`.
- Cliente y servidor aplican la misma política.
- La salida lógica debe declarar exactamente la duración solicitada. El encoder
  puede almacenar delay/padding interno, que los reproductores modernos deben
  compensar mediante sus metadatos.

**Trade-off aceptado**

MP3, AAC y Opus se vuelven a comprimir y por tanto pueden perder mínimamente
calidad. Es el coste necesario para prometer un límite arbitrario preciso. Una
opción futura de “sin recomprimir” tendría que etiquetarse como aproximada.

**Invariante de regresión**

Con `testdata/manual/audio-cut-boundaries-10s.*`, el corte `0 → 3.849` no debe
contener el golpe que comienza en `3.850`, y su duración debe ser `3.849000`.

### DT-005 — Preview de audio con reloj de Web Audio

**Contexto**

Detener un `HTMLMediaElement` en `timeupdate`, `requestAnimationFrame` o
`setTimeout` no es sample-accurate. El navegador puede haber enviado ya unos
milisegundos adicionales al dispositivo de audio. Adelantar `pause()` evitaba
el exceso, pero recortaba el final audible de selecciones pequeñas, por ejemplo
un rango de unos 300 ms.

**Decisión**

- Los botones **Reproducir corte**, **3 s iniciales** y **3 s finales** de audio
  usan el `AudioBuffer` ya decodificado para la waveform.
- Un `AudioBufferSourceNode` inicia en el offset elegido y programa `stop()` en
  el reloj de `AudioContext`, que pertenece al pipeline de audio y no al reloj
  de eventos de la interfaz.
- La UI calcula el playhead desde ese mismo reloj durante el preview y deja el
  elemento `<audio>` en el instante final exacto al terminar.
- La reproducción normal completa sigue usando `<audio>`.
- Si Web Audio no está disponible o no puede decodificar, se conserva un
  fallback basado en el elemento multimedia, sin presentar esa ruta como
  sample-accurate.

**Consecuencia para un refactor**

No reemplazar esta ruta por un margen fijo o un timer “más rápido”. La elección
de Web Audio resuelve una limitación del pipeline, no una falta de frecuencia
de eventos.

### DT-006 — Motor cliente o servidor, nunca una mezcla silenciosa

**Contexto**

El despliegue objetivo puede ser una Raspberry Pi incapaz de recodificar vídeo,
pero MediaFlow también puede ejecutarse en un ordenador potente donde FFmpeg
nativo es más eficiente que WASM.

**Decisión**

- `MEDIAFLOW_PROCESSING_MODE=client|server` elige el motor.
- El valor predeterminado es `server` por compatibilidad operativa.
- Un valor desconocido impide arrancar.
- En `client`, las rutas nativas que harían recodificación se rechazan; no se
  usa la CPU del servidor como fallback oculto.
- En `server`, FFmpeg nativo sigue siendo una implementación soportada, no un
  mecanismo legado que pueda eliminarse sin reemplazo.
- Un posible modo `auto` futuro deberá informar al usuario de qué motor usará;
  no puede cambiar de motor silenciosamente tras un fallo.

### DT-007 — Archivos locales privados en la pestaña

**Contexto**

Subir un archivo local al servidor para volver a descargarlo añade dos
transferencias, almacenamiento y exposición innecesarios en modo cliente.

**Decisión**

- El `File` local y su URL `blob:` permanecen en memoria dentro de la pestaña.
- No se llama a `/api/upload` en modo cliente.
- Una recarga completa pierde deliberadamente esa sesión y solicita de nuevo el
  archivo; no se persiste en servidor, IndexedDB ni OPFS por ahora.
- **Nuevo** revoca URLs, resultados y worker.

**Consecuencia**

La pérdida de la sesión tras recargar no es un bug accidental. Cambiarla exige
decidir explícitamente privacidad, cuota, recuperación y limpieza.

### DT-008 — Proxy de edición distinto del origen final

**Contexto**

Descargar una calidad sin límite antes de editar puede hacer que una charla
larga tarde demasiado, pero usar silenciosamente 360p/480p cuando P2 muestra
1080p vuelve incoherente la selección y empeora la previsualización.

**Decisión**

- El medio de edición limita su selección automática a 1080p y prioriza
  compatibilidad.
- La calidad final se materializa al confirmar la exportación.
- Ambos aplican el mismo rango expresado en segundos.
- El backend descarga y sirve; el navegador corta, combina y convierte en modo
  cliente.

**Consecuencia**

No asumir que el medio de trabajo es la salida final si el usuario elige otra
calidad al exportar.

### DT-009 — Dos artefactos de trabajo coherentes en paralelo

**Contexto**

La waveform tardaba decenas de segundos cuando se extraía el audio de un vídeo
ya unido. `yt-dlp` normalmente publica vídeo y audio separados y el audio es
mucho más pequeño.

**Decisión**

- P2 muestra de forma compacta la miniatura y los metadatos; pista y calidad
  quedan plegadas en «Opciones avanzadas» como vía de rescate.
- La selección automática mostrada y las pistas descargadas en modo cliente
  comparten exactamente la misma política.
- Tras analizar una URL se preparan concurrentemente:
  - `preview_video`: la mejor variante compatible de hasta 1080p; si no existe
    ninguna por debajo del límite, la resolución superior más cercana.
  - `preview_audio`: audio original independiente de máxima calidad,
    priorizando M4A/AAC y descartando doblajes automáticos.
- Diferencias de `language_preference` entre calidades del mismo idioma no
  permiten que un HLS de baja calidad gane a un M4A de alta calidad.
- **Editar audio** y la waveform consumen solo `preview_audio`.
- Si vídeo y audio solo existen separados, FFmpeg WASM los combina con
  `-c copy` en el navegador para la reproducción de vídeo.
- El servidor no recodifica ni hace ese mux en modo cliente.

**Consecuencia**

La coherencia entre selector y descarga tiene prioridad sobre el antiguo proxy
de 360p/480p. Aunque haya cierta duplicación de bytes, se acepta para acelerar
la waveform y disponer de audio de calidad. No borrar la pista de audio tras
preparar vídeo.

### DT-010 — Calidad compatible y pista original

**Contexto**

YouTube puede publicar varias pistas por idioma, incluidas versiones
`dubbed-auto`. Agrupar solo por bitrate provocó que un vídeo español se
descargara con doblaje automático inglés.

**Decisión**

- Las pistas se agrupan por identidad/idioma antes de comparar calidades.
- Se prioriza la pista declarada como original o predeterminada y se penaliza
  `dubbed-auto`.
- Dentro de la pista elegida se busca la mejor calidad compatible con el
  contenedor y el motor.
- Para vídeo final ampliamente compatible se favorece MP4 H.264 + AAC; la
  “mejor calidad” se calcula después de excluir combinaciones no procesables.
- Los IDs técnicos de `yt-dlp` quedan encapsulados detrás de `optionId` opacos.

**Límite conocido**

Los metadatos del proveedor pueden ser incompletos. La heurística debe conservar
tests con pistas originales y doblajes automáticos; no asumir que bitrate
mayor equivale a pista correcta.

### DT-011 — Matriz central de capacidades y rechazo temprano de AV1

**Contexto**

El navegador puede reproducir AV1 mediante su decodificador nativo mientras el
FFmpeg 5.1.4 WASM distribuido por MediaFlow no puede decodificarlo. El fallo solo
aparecía al recodificar o quemar subtítulos, después de descargar y editar el
vídeo, y generaba decenas de miles de errores `Missing Sequence Header`.

**Decisión**

- La capacidad se evalúa contra el núcleo de procesamiento, no contra
  `canPlayType()` del navegador.
- En modo cliente se excluye AV1 de fuentes remotas y se rechaza un archivo AV1
  local antes de P3.
- La regla vive en una política central de capacidades compartida por análisis,
  archivos locales, modal y exportación; no como `if AV1` dispersos.
- H.265, VP8, VP9 y otras familias permanecen “no verificadas” hasta ampliar la
  matriz con archivos reales.

### DT-012 — Hilos y memoria de FFmpeg WASM

**Contexto**

El núcleo multihilo reserva aproximadamente 1 GiB de memoria compartida y cada
hilo de x264 aumenta memoria y presión del navegador. Más hilos no garantizan
una mejora lineal y en pruebas largas podían empeorar estabilidad.

**Decisión**

- El núcleo multihilo solo se usa si existen aislamiento de origen,
  `SharedArrayBuffer` y capacidad suficiente.
- La política de producción limita la codificación de vídeo a
  `min(3, hardwareConcurrency - 1)` y como mínimo uno.
- Copia/remux y conversión de audio usan el núcleo monohilo para evitar el coste
  fijo del núcleo multihilo.
- El procesador aplica el máximo de tres hilos también en el laboratorio.
- Las estimaciones de memoria y duración son guardas conservadoras, no promesas.

### DT-013 — Vídeo rápido frente a vídeo preciso

**Contexto**

Copiar vídeo con `-c copy` es muy rápido, pero el inicio puede ajustarse a un
fotograma clave. Recodificar permite un límite exacto a costa de CPU, memoria,
tiempo y pérdida generacional.

**Decisión**

- **Rápido** conserva streams compatibles y comunica la posible aproximación
  del primer fotograma.
- **Preciso** genera MP4 H.264/AAC, `yuv420p` y `+faststart`.
- Una fuente incompatible con MP4 ampliamente reproducible fuerza la ruta
  precisa aunque se haya solicitado rápida.
- La promesa de audio es distinta: el audio se procesa siempre para respetar
  el límite exacto, según DT-004.

### DT-014 — Sesiones, trabajos y artefactos opacos

**Contexto**

Exponer nombres físicos o URLs arbitrarias convertiría MediaFlow en un proxy
abierto y acoplaría el frontend al staging. Los procesos remotos además deben
cancelarse, sobrevivir a reinicios y limpiarse.

**Decisión**

- `sourceId`, `jobId`, `artifactId` y `optionId` son contratos públicos opacos.
- Las rutas físicas y argumentos de `yt-dlp` permanecen privados.
- Los artefactos admiten `HEAD`, `Content-Length`, `Accept-Ranges` y `206` para
  reproducción eficiente.
- Manifiestos terminados sobreviven a reinicios; trabajos interrumpidos se
  marcan recuperables.
- TTL, cuota, tamaño máximo, concurrencia y limpieza son configurables.
- Cancelar o pulsar **Nuevo** debe limpiar el conjunto de la sesión.

### DT-015 — Un contrato, dos ejecutores

**Contexto**

Duplicar la lógica del modal y los rangos para cliente y servidor terminaría
produciendo formatos y errores diferentes.

**Decisión**

- La UI crea una solicitud común con motor, tipo, fuente, rango, salida,
  precisión y selección de subtítulos. La versión 2 del contrato admite
  solicitudes de la versión 1 sin subtítulos.
- Ambos motores comparten `fast-cut`, `exact-cut`, `audio-convert`,
  `video-transcode` y `burn-subtitles`, además de códigos de error estables.
- El adaptador cliente llama FFmpeg WASM; el adaptador servidor construye la
  operación nativa.
- El progreso no se fuerza a ser idéntico: WASM lo publica localmente y
  `/api/trim` servidor sigue siendo síncrono hasta que se implemente un trabajo
  asíncrono nativo.

### DT-016 — Subtítulos, contrato temporal y fuente empaquetada

**Contexto**

El servicio de subtítulos se implementó el 12/10/2026 con Groq y OpenRouter,
traducción SRT validada y quemado en ambos motores. La prueba de concepto demostró que
depender de las fuentes instaladas en el sistema produce resultados diferentes
o fallos.

**Decisión**

- Las claves y llamadas de IA permanecen en Go. En modo cliente solo se envía
  al proveedor el audio del corte. FFmpeg y el resultado final permanecen en
  la pestaña.
- El editor consulta `/api/subtitle-capabilities` y gestiona la generación
  y cancelación en `/api/subtitle-jobs`. La ruta `/api/subtitles/:id` sirve el
  documento y `/api/subtitles/:id/content` devuelve el contenido en SRT o
  WebVTT. El navegador obtiene el ASS desde
  `/api/subtitle-render-plans` para usar el mismo diseño que el servidor.
- El documento y el SRT usan milisegundos relativos al corte. La previsualización
  y el WebVTT suman el inicio del corte una sola vez. Cada pista se valida
  por su ID y revisión, el medio de origen, la pista de audio y el rango.
- La traducción conserva índices y tiempos exactos. Si llega una respuesta
  incompleta, se rechaza y el original permanece disponible.
- Los nombres de hablantes se aplican al mostrar o exportar los subtítulos.
  Editarlos conserva los identificadores y evita volver a llamar al proveedor.
- El audio para IA conserva silencios/desfases iniciales mediante resampling,
  en vez de mover la primera voz artificialmente al inicio del clip.
- Dos idiomas se dibujan con un ASS de dos estilos en una sola recodificación.
- Los SRT se entregan individualmente o junto al medio en ZIP. Un corte
  de vídeo con SRT requiere precisión. El quemado fuerza MP4 H.264/AAC.
- Ambos motores usan la fuente Noto Sans incluida en MediaFlow para que
  libass pueda renderizar los subtítulos en equipos sin esa fuente instalada.

### DT-017 — Monolito modular antes que reescritura arquitectónica

**Contexto**

El backend creció como un monolito procedural en `internal/httpserver`. Una
separación prematura antes de completar los flujos habría creado módulos según
endpoints, no según responsabilidades reales.

**Decisión**

- Mantener un único despliegue Go y no introducir microservicios ni frameworks
  sin una necesidad operativa.
- Antes de mover código, crear pruebas de caracterización.
- La dirección probable es un monolito modular por capacidades: HTTP, fuentes,
  `yt-dlp`, FFmpeg, storage y jobs.
- Los handlers deben acabar traduciendo HTTP; las reglas de selección y
  operaciones deben poder probarse sin procesos externos.
- Introducir interfaces cuando permitan sustituir una dependencia real, no por
  apariencia de Clean/Hexagonal Architecture.

El análisis completo y el orden propuesto viven en
`PENDIENTES_ARQUITECTURA_BACKEND.md`.

### DT-018 — Vídeo y waveform son vistas, no trabajos distintos

**Contexto**

Los silencios y golpes se localizan mejor en la onda, pero abrir «Editar audio»
como un trabajo independiente hace que la exportación natural pase a ser solo
audio. Además, los vídeos verticales quedaban recortados si la miniatura o el
reproductor rellenaban un marco horizontal por anchura.

**Decisión**

- Un trabajo cuyo origen es vídeo conserva `mediaType=video` durante todo el
  flujo y se exporta como vídeo con audio.
- El toggle de P3 cambia únicamente la vista entre imagen y waveform; el rango,
  timecodes, barra de progreso y estado de exportación son compartidos.
- La vista de audio usa `preview_audio` cuando existe. En archivos locales o
  modo servidor puede decodificar el audio del propio contenedor como fallback.
- Miniaturas y reproductores usan encaje completo (`contain`). Cuando el medio
  es vertical, el reproductor fija el alto y deja bandas laterales en vez de
  ampliar o recortar la imagen.

**Consecuencia**

No implementar el cambio de vista mediante una nueva navegación a «Editar
audio» ni mutar `remoteSource.editMediaType`: eso cambiaría las opciones y el
contrato de exportación. La waveform de un vídeo puede cargarse de forma
diferida al abrir la vista Audio.

## 4. Trabajo pendiente y validación

- **Exportación en servidor.** Añadir progreso asíncrono a `/api/trim` y
  unificar la cancelación y limpieza de descargas, recortes y subtítulos al
  descartar una sesión. Conservar el rango y la salida elegida al reintentar.
- **Interfaz.** Completar la selección de calidad final al exportar y sugerir
  nombres basados en el título o archivo original. El nombre mostrado debe
  coincidir con el de la descarga.
- **Subtítulos.** Comprobar Groq, Scribe y el modelo de traducción elegido
  con [la guía de pruebas](PRUEBAS_SUBTITULOS.md). Queda pendiente dividir
  audios y traducciones largos. Hoy se rechazan si exceden los límites.
- **FFmpeg WASM.** Probar archivos locales y remotos, pistas separadas,
  peticiones `Range` y archivos grandes en Chrome/Edge, Firefox y Safari.
  Incluir equipos con poca RAM y sin `SharedArrayBuffer`. Usar los resultados
  para ajustar los límites de memoria y las estimaciones de tiempo.
  Alinear el selector de hilos del laboratorio con el máximo efectivo de tres.

## 5. Archivos de regresión manual

`testdata/manual/audio-cut-boundaries-10s.wav` es PCM mono, 48 kHz y 10 s. La
versión MP3 equivalente usa 320 kb/s. Se generaron sin fades ni limitador para
evitar latencia añadida por filtros y contienen límites conocidos, entre ellos:

- silencio hasta `1.000`;
- dos golpes dentro de `3.500 → 4.000`;
- segundo golpe desde `3.850`;
- silencios y ráfagas adicionales hasta `10.000`.

Prueba crítica:

1. Cargar WAV o MP3.
2. Seleccionar `00:00:00.000 → 00:00:03.849`.
3. **Reproducir corte** no debe dejar oír el segundo golpe.
4. Exportar y volver a cargar el resultado.
5. La duración debe ser `3.849` y tampoco debe contener el segundo golpe.

Esta prueba cubre dos mecanismos diferentes: DT-005 para preview y DT-004 para
exportación.

## 6. Checklist mínimo antes de una refactorización multimedia

- Probar archivos locales en `client` sin ninguna petición a `/api/upload`.
- Probar el mismo rango y salida en `client` y `server`.
- Ejecutar la regresión `0 → 3.849` en WAV y MP3, tanto preview como exportación.
- Verificar zoom vertical anclado, desplazamiento horizontal, rueda sobre los
  handles, drag, `pointercancel`, pérdida de captura y Escape en la waveform.
- Verificar que no aparece una selección inicial automática.
- Verificar vídeo rápido y preciso por separado.
- Confirmar que AV1 se rechaza antes de P3 en modo cliente.
- Confirmar que la waveform remota descarga `preview_audio`, no el vídeo.
- Confirmar `HEAD` y `Range` sobre artefactos remotos.
- Confirmar cancelación y limpieza de `File`, blobs, workers, jobs y artefactos.
- Probar una ventana útil equivalente a un portátil de 13 pulgadas.
- Ejecutar pruebas Go/JavaScript, `go vet`, build y comprobación sintáctica de
  los scripts.

## 7. Documentación relacionada

- `README.md`: configuración y comportamiento operativo actual.
- [PRUEBAS_SUBTITULOS.md](PRUEBAS_SUBTITULOS.md) recoge las pruebas con
  proveedores reales y el manejo de diagnósticos privados.
- `PENDIENTES_COMPATIBILIDAD_CODECS_PROCESAMIENTO.md`: incidente AV1 y matriz
  de códecs pendiente.
- `PENDIENTES_ARQUITECTURA_BACKEND.md`: diagnóstico y dirección modular futura.
- `THIRD_PARTY_NOTICES.md`: versiones y licencias del motor distribuido.
