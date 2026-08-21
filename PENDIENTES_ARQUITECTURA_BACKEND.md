# Pendientes y sugerencias de arquitectura del backend

**Proyecto:** MediaFlow
**Fecha del análisis:** 22/08/2026
**Estado:** documento de referencia para abordar después de completar la funcionalidad necesaria del backend.

## 1. Objetivo y criterio de trabajo

Este documento registra el estado arquitectónico actual y posibles mejoras futuras. No propone detener la implementación funcional ni realizar ahora una migración general de arquitectura.

La decisión de modularización se aplaza deliberadamente hasta disponer de todos los casos de uso del backend. Con el flujo completo será más fácil identificar límites reales, responsabilidades compartidas y abstracciones útiles, evitando crear capas o módulos basados en supuestos que después no coincidan con el producto.

Mientras se implementan las funcionalidades pendientes:

- Mantener el backend como un único despliegue y conservar el enfoque SSR, HTMX y `net/http`.
- Evitar introducir frameworks o una arquitectura distribuida sin una necesidad concreta.
- No bloquear una funcionalidad solamente porque todavía no exista el módulo definitivo donde debería residir.
- Procurar que la lógica nueva no aumente innecesariamente la duplicación de ejecución de `yt-dlp`, `ffmpeg`, trabajos y almacenamiento.
- Añadir pruebas a las decisiones de negocio que puedan expresarse como funciones independientes.

## 2. Arquitectura existente

Actualmente el backend es un monolito pequeño con un estilo principalmente procedural o de *transaction script*. No sigue de forma explícita arquitectura hexagonal, Clean Architecture, DDD ni una separación clásica por capas.

El flujo habitual es:

```text
Petición HTTP/HTMX
    ↓
Handler de internal/httpserver/server.go
    ├── valida la entrada
    ├── decide el flujo y los formatos
    ├── ejecuta yt-dlp o ffmpeg
    ├── accede al filesystem
    ├── actualiza trabajos en memoria
    └── devuelve HTML, JSON o un archivo
```

La aplicación se compone actualmente de:

- `cmd/mediaflow`: arranque del servidor y lectura de la dirección HTTP.
- `internal/httpserver`: rutas, handlers, plantillas, modelos de formatos, políticas de selección, ejecución de procesos, almacenamiento temporal y trabajos.
- `web/templates` y `web/static`: frontend SSR/HTMX y recursos estáticos.

### Aspectos positivos que conviene conservar

- Un solo binario y un despliegue sencillo.
- Uso directo de la biblioteca estándar de Go.
- Código privado bajo `internal`.
- Contextos y límites de tiempo en procesos externos.
- Filtrado, ordenación y selección de formatos expresados parcialmente como funciones comprobables.
- Estado concurrente de trabajos protegido frente a carreras mediante mutex.
- Separación del punto de entrada respecto al servidor HTTP.

## 3. Deuda arquitectónica observada

### 3.1. Concentración de responsabilidades

`internal/httpserver/server.go` concentra rutas, renderizado, validación, selección de formatos, invocación de procesos, archivos temporales, trabajos, progreso, descargas, staging, subida y recorte.

Esto hace que una modificación funcional pueda afectar varias responsabilidades y dificulta localizar el lugar correcto para nuevas reglas.

### 3.2. Acoplamiento entre HTTP e infraestructura

Los handlers llaman directamente a `exec.CommandContext`, `os`, el filesystem y las plantillas. No existen puertos o interfaces que permitan sustituir `yt-dlp`, `ffmpeg`, almacenamiento o trabajos durante una prueba.

Consecuencias actuales:

- Las pruebas de un flujo completo requieren binarios y archivos reales.
- Los errores de infraestructura se traducen a respuestas HTTP dentro del mismo método.
- Resulta difícil reutilizar una operación desde otro flujo que no sea HTTP.

### 3.3. Mezcla de modelos

`formatVM` nació como modelo de vista, pero también se usa para filtrar, ordenar y decidir la mejor combinación de audio y vídeo. Conviene separar en el futuro:

- Datos crudos devueltos por `yt-dlp`.
- Modelo interno de formato multimedia.
- DTO o modelo preparado específicamente para la interfaz.

### 3.4. Flujos duplicados

Las variantes síncronas y asíncronas de descarga y staging repiten partes de:

- Lectura y validación del formulario.
- Construcción de la selección de formatos.
- Preparación de rutas.
- Construcción de argumentos de `yt-dlp`.
- Ejecución, progreso y tratamiento de errores.

Cuando los requisitos definitivos estén claros, estas operaciones deberían compartir un caso de uso y diferenciar solamente el modo de entrega o seguimiento.

### 3.5. Trabajos únicamente en memoria

El estado de los trabajos vive en un mapa dentro del proceso:

- Se pierde al reiniciar el servidor.
- No permite ejecutar varias instancias de la aplicación.
- No tiene todavía una política de expiración o limpieza.
- No modela de forma general cancelación, reintentos o recuperación.

Esto puede ser totalmente válido para la primera versión. Solo debe revisarse si los requisitos reales exigen persistencia, recuperación o escalado horizontal.

### 3.6. Configuración implícita

Rutas temporales, nombres de binarios y límites de tiempo están definidos directamente en el código. Podrían agruparse posteriormente en una configuración inyectada, especialmente para facilitar pruebas y distintos entornos.

### 3.7. Documentación desactualizada

`AGENTS.md` todavía describe el backend como un scaffolding sin funcionalidad, aunque ya existen análisis de formatos, descarga, staging, progreso, subida, streaming y recorte. Debe actualizarse cuando se estabilice el nuevo backend para que futuros cambios partan del estado real.

## 4. Posible dirección futura

La opción inicialmente más adecuada parece un monolito modular con una adaptación ligera de puertos y adaptadores. Es una hipótesis, no una estructura cerrada.

Una posible distribución sería:

```text
cmd/mediaflow
    Composición, configuración y arranque

internal/httpserver
    Rutas, handlers, formularios, DTO, respuestas y templates

internal/media o paquetes por capacidad
    Casos de uso y tipos internos

internal/ytdlp
    Obtención de metadatos, formatos y descarga remota

internal/ffmpeg
    Inspección, recorte, remux y conversión

internal/storage
    Staging, archivos temporales, nombres y ciclo de vida

internal/jobs
    Ejecución asíncrona, progreso, cancelación y estado
```

También puede resultar mejor dividir los casos de uso por capacidades —por ejemplo `source`, `staging`, `export` y `trim`— en vez de crear un único paquete genérico `media`. La decisión debe tomarse después de completar los flujos.

### Regla de dependencias sugerida

```text
HTTP → casos de uso → contratos de infraestructura
                         ↑
              yt-dlp / ffmpeg / storage / jobs
```

- HTTP traduce peticiones y respuestas, pero no conoce argumentos concretos de procesos.
- Los casos de uso contienen las decisiones del producto.
- Los adaptadores conocen herramientas externas y filesystem.
- El punto de entrada crea las implementaciones y las conecta.
- En Go, las interfaces deberían aparecer donde exista una necesidad real de sustitución y, normalmente, cerca del código consumidor.

## 5. Límites que habrá que descubrir con la implementación

Antes de fijar módulos definitivos conviene observar:

- Si analizar una fuente, preparar un proxy y exportar comparten una misma sesión o agregado.
- Si archivos remotos y locales convergen después del ingreso o necesitan flujos distintos.
- Qué metadatos deben persistir durante toda la edición.
- Si selección de calidad, idioma y compatibilidad pertenece al análisis o a la exportación.
- Si la pantalla de trabajo usa un proxy diferente del archivo final.
- Si un recorte se aplica antes o después de decidir contenedor y calidad final.
- Cómo se relacionan subtítulos, audio, vídeo y selección temporal.
- Qué operaciones requieren progreso, cancelación, reintento o persistencia.
- Qué archivos deben limpiarse, cuándo y según qué propietario o sesión.
- Si se necesitará más de una instancia de MediaFlow.

Estas respuestas deberían determinar los módulos; los nombres de endpoints o la estructura actual de las pantallas no deberían hacerlo por sí solos.

## 6. Prácticas provisionales durante el desarrollo funcional

Sin iniciar todavía el refactor general, se recomienda:

1. Mantener pequeñas las funciones nuevas y extraer políticas puras cuando sea natural.
2. No añadir más lógica de negocio a modelos llamados `VM`, request o response.
3. Centralizar la construcción de comandos cuando un mismo proceso se utilice desde varios handlers.
4. Propagar `context.Context` a toda operación lenta o cancelable.
5. Evitar variables globales nuevas; mantener las dependencias asociadas al servidor o a una estructura explícita.
6. Representar errores internos con suficiente información y traducirlos a HTTP en el handler.
7. Añadir pruebas unitarias para selección de formatos, rangos, estados y construcción de operaciones.
8. Documentar cualquier decisión temporal que condicione el diseño posterior.
9. No crear interfaces de una sola implementación únicamente por apariencia arquitectónica; introducirlas cuando permitan aislar una dependencia o probar un caso de uso.

## 7. Plan de revisión cuando termine la implementación

Cuando el backend tenga todos sus casos de uso principales:

1. Inventariar flujos, estados, entidades y dependencias externas reales.
2. Identificar código duplicado y reglas compartidas.
3. Definir límites por capacidad y el modelo interno mínimo.
4. Crear pruebas de caracterización de los flujos existentes antes de moverlos.
5. Extraer primero ejecución de `yt-dlp`, `ffmpeg`, storage y jobs.
6. Extraer después los casos de uso de los handlers.
7. Dejar en `internal/httpserver` solamente transporte y presentación.
8. Actualizar `AGENTS.md`, README y contratos de endpoints.
9. Evaluar si el job store en memoria sigue siendo suficiente.
10. Ejecutar el refactor de forma incremental, manteniendo rutas y comportamiento compatibles durante cada paso.

## 8. Criterio de finalización de la futura mejora

La arquitectura se considerará suficientemente modular cuando:

- Los handlers no construyan directamente comandos de `yt-dlp` o `ffmpeg`.
- Las reglas de selección, staging, recorte y exportación puedan probarse sin ejecutar procesos reales.
- El frontend consuma contratos estables y no reconstruya decisiones internas del backend.
- Los procesos externos, el almacenamiento y el estado de trabajos puedan sustituirse en pruebas.
- Cada capacidad tenga un lugar reconocible sin obligar a recorrer un único archivo central.
- Se conserve la sencillez operativa de un único servicio Go SSR/HTMX.
