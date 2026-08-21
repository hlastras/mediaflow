# MediaFlow — Documento de diseño de producto

**Versión:** 1.0 · **Fecha:** 21/08/2026
**Audiencia:** equipo de diseño (mockups en Figma)
**Documento hermano:** *Documento de diseño de usabilidad* (flujos y decisiones UX). Este documento traduce esos flujos a especificaciones visuales y de componentes. Ante cualquier conflicto entre ambos, manda el de usabilidad en lo relativo a flujo, y este en lo relativo a apariencia.

---

## 1. Qué es MediaFlow (contexto para el equipo)

MediaFlow es una aplicación web para descargar, recortar y subtitular vídeo y audio. El usuario pega una URL (YouTube, Twitter, Instagram…) o arrastra un archivo local, y puede: descargarlo tal cual, recortar un fragmento, generar subtítulos con IA (transcritos o traducidos) y exportar el resultado.

El público es el usuario medio de internet, **no** el editor profesional. Eso condiciona todo el diseño: la app debe parecer una herramienta sencilla de consumo (tipo conversor online bien hecho), no un editor tipo Premiere. Sin embargo, su corazón funcional —la línea de tiempo, la onda de audio, los timecodes— pertenece al mundo de la edición, y de ahí sacamos la identidad visual.

**Principio rector heredado del documento de usabilidad:** mínimas decisiones visibles en cada momento. Cada pantalla muestra solo lo imprescindible; lo avanzado está plegado; lo opcional está desactivado por defecto.

---

## 2. Marca

### 2.1. Nombre y logotipo

- **Nombre:** MediaFlow. Se escribe siempre con M y F mayúsculas, junto, sin espacio.
- **Concepto de logotipo propuesto** (el equipo de diseño tiene libertad para explorarlo o proponer alternativas): un wordmark donde un tramo de las letras aparece "seleccionado" entre dos corchetes o asas de recorte —el gesto central del producto, marcar un fragmento—. Ejemplo conceptual: `Media[Flo]w`, donde el tramo entre corchetes lleva el color de acento y los corchetes son las asas de la línea de tiempo. Esto da además un **isotipo** natural para favicon y espacios reducidos: los dos corchetes/asas enfrentados `[ ]` con un tramo de onda de audio entre ellos.
- El logotipo debe funcionar en ambos temas (claro y oscuro) y en una versión monocroma.

### 2.2. Motivo visual recurrente ("signature")

La **onda de audio con una región seleccionada** es el elemento de identidad de MediaFlow. Aparece en:

1. El isotipo/favicon.
2. La pantalla de inicio, como ilustración ambiental sutil (una onda decorativa de baja opacidad atravesando la zona del hero, con un tramo iluminado en el color de acento).
3. Los estados de carga: la animación de espera preferente no es un spinner genérico sino una **onda que se dibuja/ondula** (ver §9, Movimiento).
4. Los estados vacíos.

Este es el único lugar donde el diseño "se luce". Todo lo demás debe ser sobrio y disciplinado.

### 2.3. Tono de voz

Directo, en español neutro, sin exclamaciones ni humor forzado. Los botones dicen exactamente lo que hacen ("Descargar", "Generar subtítulos", "Reintentar"). Los errores explican qué pasó y cómo seguir, sin disculparse ni ser vagos. Sentence case en todo (solo mayúscula inicial), nunca TODO MAYÚSCULAS salvo en el timecode. Ver tabla completa de microcopy en §12.

---

## 3. Dirección estética

**Concepto: "cabina de edición amable".** Tomamos el lenguaje de las salas de edición y los equipos de audio —fondos oscuros azulados, displays de timecode en monoespaciada, el ámbar de las agujas de los vúmetros— pero lo suavizamos con generoso espacio en blanco, esquinas redondeadas y una jerarquía muy clara, para que nunca intimide.

- **El modo oscuro es el tema "hero"** (es el hábitat natural de una herramienta de vídeo y donde mejor luce el preview), pero el modo claro es un ciudadano de primera, no una inversión automática de colores. Ambos se diseñan a la vez.
- **Una sola familia de acento.** El ámbar señal (inspirado en vúmetros y pilotos de grabación) es el único color de marca. El rojo queda reservado en exclusiva para errores y acciones destructivas; el verde, para éxito. No se usan degradados de acento.
- **La monoespaciada es funcional, no decorativa.** Todo dato técnico (timecodes, duraciones, tamaños de archivo, resoluciones) se escribe en la fuente mono. Esto crea textura visual y refuerza la credibilidad "de herramienta" sin recargar.
- Densidad baja: pocas cosas por pantalla, grandes y bien separadas. Cuando dudéis entre añadir o quitar, quitad.

---

## 4. Fundamentos (design tokens)

Los tokens se definen de forma **semántica** para que el cambio claro/oscuro sea un intercambio de valores, no un rediseño. En Figma, implementar como *variables* con dos modos (Light / Dark).

### 4.1. Paleta — Modo oscuro ("Cabina")

| Token | Hex | Uso |
|---|---|---|
| `bg/base` | `#101418` | Fondo general de la aplicación (carbón azulado, no negro puro) |
| `bg/surface` | `#1A2027` | Tarjetas, paneles, campos de formulario |
| `bg/elevated` | `#232B34` | Modales, dropdowns abiertos, tooltips |
| `bg/inset` | `#0B0E11` | Zona del reproductor/onda (más oscura que la base, "pozo" del media) |
| `border/default` | `#2E3842` | Bordes de tarjetas, inputs, separadores |
| `border/strong` | `#43505C` | Bordes en hover, separadores destacados |
| `text/primary` | `#F2F5F7` | Titulares y texto principal |
| `text/secondary` | `#9AA7B2` | Texto de apoyo, subtextos, labels |
| `text/disabled` | `#5B6873` | Texto y controles deshabilitados |
| `accent/base` | `#FFB020` | Ámbar señal. Botón primario, selección activa, foco, progreso |
| `accent/hover` | `#FFC24D` | Hover del primario |
| `accent/pressed` | `#E69C0F` | Estado presionado |
| `accent/subtle` | `#FFB020` al 12 % | Fondos de selección, chips activos, fila seleccionada |
| `text/on-accent` | `#1A1200` | Texto sobre ámbar (marrón casi negro, nunca blanco) |
| `success/base` | `#3DD68C` | Confirmaciones, checks de fase completada |
| `error/base` | `#FF5C5C` | Errores, validación fallida |
| `error/subtle` | `#FF5C5C` al 12 % | Fondo de banners de error |
| `info/base` | `#6FB3FF` | Mensajes informativos neutros (uso escaso) |

**Tokens específicos del media** (modo oscuro):

| Token | Hex | Uso |
|---|---|---|
| `wave/idle` | `#43505C` | Onda de audio fuera de la selección |
| `wave/selected` | `#FFB020` | Onda dentro de la región de corte |
| `timeline/track` | `#2E3842` | Pista de la línea de tiempo |
| `timeline/handle` | `#FFB020` | Asas de inicio/fin del corte |
| `timeline/region` | `#FFB020` al 18 % | Relleno de la región seleccionada |
| `timeline/playhead` | `#F2F5F7` | Cabezal de reproducción (línea fina blanca) |
| `subtitle/overlay-text` | `#FFFFFF` con sombra `#000000` al 80 % | Subtítulos sobre el vídeo |

### 4.2. Paleta — Modo claro ("Estudio")

Base fría y gris-azulada (no crema, no beige). El ámbar se oscurece donde actúa como texto para cumplir contraste.

| Token | Hex | Uso |
|---|---|---|
| `bg/base` | `#F4F6F8` | Fondo general |
| `bg/surface` | `#FFFFFF` | Tarjetas, paneles, campos |
| `bg/elevated` | `#FFFFFF` (+ sombra, ver §4.6) | Modales, dropdowns |
| `bg/inset` | `#E7EBEF` | Zona del reproductor/onda |
| `border/default` | `#D9E0E6` | Bordes e separadores |
| `border/strong` | `#B9C4CD` | Hover, destacados |
| `text/primary` | `#151E26` | Titulares y texto principal |
| `text/secondary` | `#5B6873` | Texto de apoyo |
| `text/disabled` | `#9AA7B2` | Deshabilitados |
| `accent/base` | `#E89B00` | Relleno de botón primario, asas, selección |
| `accent/hover` | `#C98600` | Hover |
| `accent/pressed` | `#A87000` | Presionado |
| `accent/text` | `#8A5B00` | Ámbar como texto o enlace sobre fondos claros (garantiza AA) |
| `accent/subtle` | `#E89B00` al 10 % | Fondos de selección |
| `text/on-accent` | `#1A1200` | Texto sobre ámbar |
| `success/base` | `#0E9A5E` | Éxito |
| `error/base` | `#D93636` | Error |
| `error/subtle` | `#D93636` al 8 % | Banners de error |
| `info/base` | `#2273CC` | Informativos |

**Tokens del media** (modo claro): `wave/idle` `#B9C4CD` · `wave/selected` `#E89B00` · `timeline/track` `#D9E0E6` · `timeline/handle` `#E89B00` · `timeline/region` ámbar al 14 % · `timeline/playhead` `#151E26`.

> **Nota de contraste:** todos los pares texto/fondo deben cumplir WCAG AA (4.5:1 texto normal, 3:1 texto grande y componentes UI). El ámbar `#FFB020` **nunca** se usa como color de texto pequeño sobre claro; para eso existe `accent/text`. Verificar cada combinación en Figma con un plugin de contraste.

### 4.3. Tipografía

| Rol | Fuente | Uso |
|---|---|---|
| **Display / marca** | **Space Grotesk** (600/700) | Wordmark, titular del hero de inicio, títulos de modal. Uso con moderación. |
| **UI / cuerpo** | **IBM Plex Sans** (400/500/600) | Todo el interfaz: labels, párrafos, botones. |
| **Datos / técnica** | **IBM Plex Mono** (400/500) | Timecodes, duraciones, tamaños de archivo, resoluciones, nombres de archivo. |

Las tres son open source (Google Fonts), con soporte completo de español. Plex Sans y Plex Mono comparten esqueleto, lo que da coherencia entre texto e datos.

**Escala tipográfica** (px / line-height):

| Token | Tamaño | Uso |
|---|---|---|
| `display` | 34/40, Space Grotesk 700 | Titular de la pantalla de inicio |
| `h1` | 24/32, Space Grotesk 600 | Título de modales y del área de trabajo |
| `h2` | 18/26, Plex Sans 600 | Títulos de sección y de tarjeta |
| `body` | 15/24, Plex Sans 400 | Texto general |
| `body-strong` | 15/24, Plex Sans 600 | Labels de botón, énfasis |
| `small` | 13/20, Plex Sans 400 | Subtextos, ayudas, metadatos |
| `caption` | 12/16, Plex Sans 500 | Labels de campo, eyebrows (pueden ir en versalitas con tracking +4 %) |
| `mono` | 14/20, Plex Mono 500 | Timecodes y datos. En los campos de timecode del área de trabajo sube a 16/24. |

### 4.4. Espaciado y retícula

- **Unidad base: 4 px.** Escala: 4 · 8 · 12 · 16 · 24 · 32 · 48 · 64 · 96.
- **Desktop (frame de referencia 1440×900):** contenido centrado en una columna de **máx. 960 px** para inicio y tarjeta; el área de trabajo puede expandirse hasta **1200 px**. Márgenes laterales mínimos 32 px.
- **Móvil (frame de referencia 390×844):** una columna, márgenes 16 px, targets táctiles mínimos 44×44 px.
- Separación vertical entre bloques principales: 32–48 px. Dentro de un componente: 8–16 px.

### 4.5. Radios de esquina

| Token | Valor | Uso |
|---|---|---|
| `radius/s` | 8 px | Inputs, botones, chips |
| `radius/m` | 12 px | Tarjetas, dropzone, paneles |
| `radius/l` | 16 px | Modales, contenedor del reproductor |
| `radius/full` | pill | Toggles, badges, botones de icono circulares |

### 4.6. Elevación

- **Modo oscuro:** la elevación se expresa **aclarando la superficie** (`bg/surface` → `bg/elevated`), con sombras muy sutiles solo en modales (`0 8px 32px #000 al 45 %`).
- **Modo claro:** sombras suaves: nivel 1 tarjetas `0 1px 3px rgba(21,30,38,.08)`; nivel 2 dropdowns `0 4px 16px rgba(21,30,38,.10)`; nivel 3 modales `0 12px 40px rgba(21,30,38,.16)`.
- Fondo de overlay bajo modales: `#000` al 55 % (oscuro) / `#151E26` al 40 % (claro), con desenfoque de fondo opcional de 8 px si el rendimiento lo permite.

### 4.7. Iconografía

- Set base: **Lucide** (o equivalente de trazo), retícula 24 px, trazo 1.75 px, esquinas redondeadas. Tamaños de uso: 16 (inline en texto), 20 (dentro de botones), 24 (barra de herramientas).
- Iconos necesarios (inventario mínimo): enlace/link, subir archivo (upload-cloud), descargar (download), tijeras (scissors), subtítulos (captions/badge "CC"), play, pausa, salto a inicio (skip-back), salto a fin (skip-forward), volumen, zoom-in, zoom-out, check, cruz/cerrar, alerta (triangle-alert), reintentar (rotate-cw), ajustes/avanzado (sliders-horizontal), chevron (up/down), sol, luna, más/nuevo (plus), archivo de vídeo, archivo de audio, globo/idioma (languages), papelera.
- Los iconos heredan el color del texto que acompañan; nunca llevan color propio salvo en estados (error rojo, éxito verde).

---

## 5. Estructura global y navegación

Todas las pantallas comparten un **header global** fijo, de 64 px de alto (56 px en móvil):

```
┌──────────────────────────────────────────────────────────────────┐
│  [isotipo] MediaFlow                    [+ Nuevo]   [☾/☀]        │
└──────────────────────────────────────────────────────────────────┘
```

- **Izquierda:** isotipo + wordmark. Clic → vuelve a la pantalla de inicio (con confirmación si hay trabajo sin exportar, ver §7.8).
- **Derecha:**
  - **Botón "Nuevo"** (secundario, icono `plus` + label). Solo visible a partir de la pantalla 2 (en inicio no aparece: no hay nada que resetear). Acción: descarta el trabajo actual y vuelve a inicio, con modal de confirmación si hay trabajo sin exportar.
  - **Toggle de tema** (botón de icono circular, sol/luna). Cambia claro/oscuro con transición suave (ver §10). Es el único control de ajustes de la v1; no hay menú de configuración.
- El header usa `bg/base` con un borde inferior `border/default` de 1 px. En el área de trabajo puede volverse ligeramente translúcido con blur al hacer scroll (opcional, a criterio de diseño).
- No hay más navegación global: MediaFlow es un flujo lineal de un solo trabajo a la vez. Sin sidebar, sin tabs, sin historial en v1.

---

## 6. Inventario de componentes

Construir en Figma como componentes con variantes. Estados obligatorios de todo control interactivo: **default · hover · pressed · focus (anillo visible) · disabled**.

### 6.1. Botones

| Variante | Anatomía | Uso |
|---|---|---|
| **Primario** | Relleno `accent/base`, texto `text/on-accent`, radius 8, alto 44 (52 en CTAs grandes), padding horizontal 20, icono opcional a la izquierda | Una sola vez por vista: la acción principal (Descargar, Exportar, Generar subtítulos) |
| **Secundario** | Fondo transparente, borde 1.5 px `border/strong`, texto `text/primary` | Acción alternativa (Editar, Cancelar, Nuevo) |
| **Terciario / ghost** | Solo texto `text/secondary`, hover con fondo `accent/subtle` | Acciones menores (Mostrar opciones avanzadas, enlaces de acción) |
| **Destructivo** | Como secundario pero texto y borde `error/base`; relleno rojo solo en confirmaciones | Descartar trabajo |
| **Botón de icono** | 40×40, radius full, icono 20 | Toggle de tema, cerrar modal, controles compactos |
| **Botón de transporte** | Circular 48×48 (play principal) y 40×40 (secundarios), relleno `bg/elevated`, icono `text/primary` | Play/pausa y saltos del área de trabajo |

Anillo de foco universal: 2 px `accent/base` con offset de 2 px (en claro, `#C98600`).

### 6.2. Campos

- **Input de URL:** alto 52, radius 8, fondo `bg/surface`, borde `border/default` (→ `accent/base` en focus, `error/base` en error), icono `link` a la izquierda en `text/secondary`, placeholder en `text/secondary`. Con contenido válido muestra a la derecha un botón interno de limpiar (×). Estado "analizando": el icono de link se sustituye por un spinner pequeño.
- **Campo de timecode:** monoespaciada 16, formato fijo `HH:MM:SS.mmm`, ancho fijo (~150 px), alineado al centro. Editable por teclado; flechas ↑/↓ ajustan la unidad bajo el cursor. Con label superior en `caption` ("Inicio del corte" / "Fin del corte").
- **Select / dropdown:** alto 44, radius 8, chevron a la derecha; menú desplegado sobre `bg/elevated` con radius 12, opción activa con check y fondo `accent/subtle`. Cada opción puede llevar texto secundario a la derecha en mono (p. ej. tamaño estimado).
- **Radio-tarjeta (selección grande):** tarjeta seleccionable de ancho completo, radius 12, borde 1.5 px; seleccionada → borde `accent/base` 2 px + fondo `accent/subtle` + check en la esquina. Es el componente de las opciones Vídeo/Solo audio del modal de exportación y de la entrega de subtítulos.
- **Toggle/switch:** pista 44×24, radius full; activo → pista `accent/base`, bola blanca. Siempre con label a la izquierda.

### 6.3. Dropzone

Área de ancho completo, alto ~220 px (móvil ~160), radius 12, **borde discontinuo** 2 px `border/strong`, fondo `bg/surface`. Contenido centrado: icono `upload-cloud` 32, línea principal "Arrastra un archivo de vídeo o audio", línea secundaria en `small`: "o haz clic para buscarlo · MP4, WebM, MP3, WAV, M4A". Estados: **hover** (borde `accent/base`), **drag-over** (borde `accent/base` sólido + fondo `accent/subtle` + el icono se agranda ligeramente), **error** (borde y mensaje en `error/base`, ver §7.2).

### 6.4. Barras de progreso

- **Determinista:** pista 6 px `timeline/track`, relleno `accent/base`, radius full; porcentaje opcional a la derecha en mono.
- **Indeterminada:** misma pista con un segmento ámbar que se desplaza en bucle. Se usa cuando no hay estimación (Whisper, análisis).
- **Lista de fases** (modal de exportación y panel de subtítulos): filas con icono de estado a la izquierda —check verde (hecha), spinner ámbar (en curso), punto gris (pendiente), alerta roja (fallida)— y label en `body`. La fase en curso puede llevar debajo su barra determinista si hay porcentaje.

### 6.5. Tarjetas, modales y avisos

- **Tarjeta de media:** ver especificación completa en §7.3.
- **Modal:** ancho 480 px (exportación) o 560 px (progreso), radius 16, fondo `bg/elevated`, padding 32, título `h1` + botón cerrar (×) arriba a la derecha (el modal de progreso no tiene ×: se cierra solo con sus botones). En móvil, los modales se convierten en **bottom sheets** a ancho completo con asa superior.
- **Banner inline de error:** fondo `error/subtle`, borde izquierdo 3 px `error/base`, icono de alerta, texto en `body`, botón terciario "Reintentar" a la derecha. Aparece en el lugar del fallo, nunca como pantalla completa.
- **Toast:** esquina inferior derecha (inferior centrada en móvil), fondo `bg/elevated`, radius 12, autodescartable a los 4 s. Uso escaso: confirmaciones que no merecen modal ("Archivo guardado").
- **Tooltip:** fondo `bg/elevated` (en claro, `#151E26` con texto blanco), radius 8, `small`, delay 500 ms. Obligatorio en todos los botones de solo-icono.

---

## 7. Pantallas

Inventario: **P1 Inicio · P2 Tarjeta del vídeo · P3 Área de trabajo** (variantes vídeo/audio, con panel de subtítulos) · **M1 Modal Exportar · M2 Modal de progreso de exportación · M3 Confirmación de descarte**. Más los estados de error y carga de cada una.

---

### 7.1. P1 — Inicio

**Objetivo:** una sola cosa que hacer: aportar la fuente. Composición centrada vertical y horizontalmente, mucho aire.

```
┌────────────────────────────────────────────────────────────┐
│ [logo] MediaFlow                                    [☾]     │  header (sin "Nuevo")
├────────────────────────────────────────────────────────────┤
│                                                            │
│              ~~~~~~~[~~~~ onda decorativa ~~~~]~~~~~~~     │  motivo de marca, sutil
│                                                            │
│           Descarga, recorta y subtitula                    │  display, centrado
│              cualquier vídeo o audio                       │
│                                                            │
│   ┌──────────────────────────────────────────────────┐    │
│   │ 🔗  Pega aquí un enlace de YouTube, Twitter…     │    │  input URL, 52 px
│   └──────────────────────────────────────────────────┘    │
│                                                            │
│                        ── o ──                             │  separador
│                                                            │
│   ┌──────────────────────────────────────────────────┐    │
│   │              ☁︎  Arrastra un archivo               │    │
│   │        de vídeo o audio, o haz clic para          │    │  dropzone 220 px
│   │                    buscarlo                        │    │
│   │        MP4 · WebM · MP3 · WAV · M4A               │    │
│   └──────────────────────────────────────────────────┘    │
│                                                            │
└────────────────────────────────────────────────────────────┘
```

Especificaciones:

- Columna central de 640 px máx.
- **Titular** en `display`, con opción de destacar una palabra con el motivo de corchetes de la marca.
- **Input de URL:** el foco entra automáticamente al cargar la página. Al pegar una URL válida no hay botón "Analizar": el análisis arranca solo (spinner dentro del campo + texto bajo el campo en `small`: "Leyendo el enlace…") y transiciona a P2 en cuanto llegan los metadatos (2–3 s).
- **Separador "o":** línea de 1 px `border/default` con la palabra "o" en `small`/`text/secondary` centrada sobre fondo base.
- **Dropzone:** al soltar o elegir archivo válido → transición directa a P3 (sin pasar por P2). El drag-over debe poder activarse soltando el archivo **en cualquier punto de la página**, no solo dentro del recuadro (toda la ventana se convierte en zona de drop con un overlay "Suelta el archivo aquí").
- **Errores inline** (ver también §8): URL no válida o sitio no soportado → borde del input en rojo + mensaje bajo el campo: "No se pudo leer este enlace. Comprueba que la URL es correcta y pública." Archivo de formato no soportado → dropzone en estado error: "Formato no compatible. Usa MP4, WebM, MP3, WAV o M4A."
- En móvil: mismo orden vertical, dropzone de 160 px cuyo tap abre directamente el selector de archivos del sistema.

---

### 7.2. P2 — Tarjeta del vídeo (solo ruta URL)

**Objetivo:** confirmar de un vistazo que la URL es la buena y ofrecer la única decisión real: tal cual o editado. Mientras, el proxy se descarga en segundo plano.

```
┌────────────────────────────────────────────────────────────┐
│ [logo] MediaFlow                        [+ Nuevo]  [☾]      │
├────────────────────────────────────────────────────────────┤
│                                                            │
│        ┌───────────────────────────────────────────┐      │
│        │ ┌─────────────────────┐                    │      │
│        │ │                     │  Cómo entrenar     │      │
│        │ │   miniatura 16:9    │  a tu dragón —     │      │  título, h2, máx 2 líneas
│        │ │                     │  charla completa    │      │
│        │ └─────────────────────┘                    │      │
│        │  [YouTube]              1:02:14 · vídeo    │      │  badge fuente + mono
│        │                                            │      │
│        │  Preparando la previsualización…    46 %   │      │  progreso del proxy
│        │  ▓▓▓▓▓▓▓▓▓▓░░░░░░░░░░░░░░░░░░░░░░░░░░      │      │
│        │                                            │      │
│        │        [ Editar ]      [ ▼ Descargar ]     │      │  secundario · primario
│        └───────────────────────────────────────────┘      │
│                                                            │
└────────────────────────────────────────────────────────────┘
```

Especificaciones:

- Tarjeta centrada de 560 px, radius 12, `bg/surface`, padding 24. Entra con una transición suave desde el input de P1 (el input "se convierte" en la tarjeta; ver §9).
- **Miniatura** 16:9, radius 8, con la duración superpuesta en la esquina inferior derecha (chip negro al 70 %, texto mono blanco) — patrón que el usuario ya conoce de YouTube. Si la fuente no da miniatura (algunos audios), se muestra el motivo de onda sobre `bg/inset`.
- **Badge de fuente:** chip pequeño con el nombre del sitio detectado (YouTube, Twitter/X, Instagram…) en `caption`. No usar los logos oficiales de las plataformas (evitar problemas de marca); solo texto.
- **Metadatos** en mono/`small`: duración · tipo (vídeo/audio).
- **Progreso del proxy:** barra determinista + texto "Preparando la previsualización…". Cuando termina, la fila cambia a un check verde discreto con "Previsualización lista". Este bloque informa, no bloquea: ambos botones están activos desde el primer segundo.
- **Botones:**
  - **Descargar** (primario, icono download): abre M1 (modal de exportación) inmediatamente. No espera al proxy.
  - **Editar** (secundario, icono scissors): navega a P3. Si el proxy no está listo, P3 se abre igualmente y muestra el progreso en la zona del preview (ver P3, estado de carga).
- **Error de proxy** (vídeo privado, geo-bloqueo, caída): el bloque de progreso se sustituye por un banner inline de error dentro de la propia tarjeta: "No se pudo obtener el vídeo. Puede ser privado o no estar disponible en tu región." + botón "Reintentar". La miniatura y el título permanecen; el botón Editar pasa a disabled, Descargar permanece activo solo si el fallo afecta únicamente al proxy (a criterio técnico; diseñar ambos casos).

---

### 7.3. P3 — Área de trabajo

**Objetivo:** el preview es el centro; las herramientas orbitan. Cortar está siempre presente pero neutro; Subtítulos es un panel activable. Una sola salida: Exportar.

**Layout desktop (variante vídeo, panel de subtítulos cerrado):**

```
┌──────────────────────────────────────────────────────────────────────┐
│ [logo] MediaFlow                                  [+ Nuevo]  [☾]      │
├──────────────────────────────────────────────────────────────────────┤
│  Cómo entrenar a tu dragón — charla completa      1:02:14   [CC Subtítulos] │ barra de contexto
├──────────────────────────────────────────────────────────────────────┤
│                                                                      │
│        ┌────────────────────────────────────────────────┐            │
│        │                                                │            │
│        │                REPRODUCTOR 16:9                │            │  bg/inset
│        │            (subtítulos superpuestos             │            │
│        │             si están generados)                 │            │
│        │                                                │            │
│        │  ▶  ────────────●───────────────  00:12:04     │            │  controles del player
│        └────────────────────────────────────────────────┘            │
│                                                                      │
│   LÍNEA DE TIEMPO / RECORTE                                          │
│   ┃▓▓▓▓[━━━━━━━━━ región seleccionada ━━━━━━━━━]▓▓▓▓▓▓▓▓▓▓┃         │  asas ámbar
│                                                                      │
│   Inicio del corte              Comprobar               Fin del corte│
│   ┌────────────┐ [⏮ Inicio]  [▶ Corte][▶ 3s in][3s fin ▶]  [Fin ⏭] ┌────────────┐
│   │00:00:00.000│                                            │01:02:14.000│      │  mono 16
│   └────────────┘                                            └────────────┘      │
│                                                                      │
├──────────────────────────────────────────────────────────────────────┤
│                                             [ ▼ Exportar ]           │  footer fijo
└──────────────────────────────────────────────────────────────────────┘
```

**Zonas, de arriba abajo:**

1. **Barra de contexto** (48 px): título del media (truncado con ellipsis) + duración en mono a la izquierda; a la derecha, el **botón "Subtítulos"** — un toggle-button con icono CC y label, estado off (secundario) / on (fondo `accent/subtle`, borde ámbar). Es el interruptor de la capa de subtítulos (§7.5).
2. **Preview** sobre `bg/inset` con radius 16:
   - **Vídeo:** reproductor 16:9 (máx. 960 px de ancho). Controles integrados en la parte inferior del propio reproductor: play/pausa (48 px), barra de progreso fina con playhead, tiempo actual en mono. Los subtítulos, si existen, se pintan superpuestos en el tercio inferior (`subtitle/overlay-text`, 2 líneas máx.).
   - **Audio:** en lugar del reproductor, la **vista de onda** ocupa la zona (alto ~240 px): onda en `wave/idle`, tramo seleccionado en `wave/selected`, playhead vertical. Controles de zoom (+/−) en la esquina superior derecha de la zona, más gesto de scroll/pinch. *(Esta interfaz ya existe y funciona: el equipo de diseño debe re-skinearla con estos tokens, no reinventar su interacción.)*
3. **Línea de tiempo de recorte** (barra horizontal de ancho completo del preview, alto 40 px): pista `timeline/track` con miniatura de la onda o filmstrip tenue dentro; dos **asas** verticales ámbar (12 px de ancho, con muescas de agarre) marcan inicio y fin; la región entre ambas se rellena con `timeline/region`. Por defecto las asas están en los extremos (= sin corte). Las asas se arrastran con imán suave al playhead. Cursor col-resize en hover.
4. **Controles de corte** (una fila, tres grupos):
   - Grupo izquierdo: label "Inicio del corte" + campo timecode + botón terciario "⏮ Inicio" (fija 00:00:00.000).
   - Grupo central, "Comprobar": tres botones de transporte con label — **"Reproducir corte"** (reproduce la selección completa), **"Inicio del corte"** (3 primeros segundos), **"Final del corte"** (3 últimos segundos). Tooltips explicativos.
   - Grupo derecho: label "Fin del corte" + campo timecode + botón terciario "Fin ⏭" (fija el final del media).
5. **Footer de acción** (fijo al fondo, 72 px, borde superior 1 px): botón **Exportar** (primario, grande, alineado a la derecha). Si hay corte activo, a su izquierda un resumen en `small`/mono: "Corte: 00:01:20.000 → 00:03:45.500 · 2 min 25 s". Si hay subtítulos generados, se añade el chip "CC español".

**Estado de carga del proxy** (si se entró antes de que terminara): la zona del preview muestra el motivo de onda animado + "Preparando la previsualización… 46 %" con barra. La línea de tiempo y los controles de corte aparecen deshabilitados (`text/disabled`) hasta que el proxy esté listo. El botón Exportar sí está activo.

**Móvil:** mismo orden vertical apilado; los tres grupos de controles de corte se apilan (inicio / comprobar / fin); el footer es una barra fija inferior con Exportar a ancho completo; el panel de subtítulos se abre como bottom sheet.

---

### 7.4. P3 — Variante audio

Idéntica a la de vídeo salvo:

- El preview es la **onda grande** (240 px) en lugar del reproductor. La onda es a la vez visualización y superficie de interacción (clic para situar el playhead, arrastre de asas directamente sobre la onda, zoom).
- La línea de tiempo de recorte (zona 3) puede fusionarse con la propia onda si el equipo lo prefiere: las asas viven sobre la onda. Mantener en cualquier caso los campos de timecode y los botones de comprobación tal cual.
- Los subtítulos generados no se superponen (no hay imagen): se muestran como una línea de texto bajo la onda sincronizada con la reproducción ("karaoke" simple, opcional) o simplemente se listan en el panel.

---

### 7.5. Panel de Subtítulos (capa activable dentro de P3)

Al activar el toggle "Subtítulos" de la barra de contexto, se despliega un **panel lateral derecho** de 320 px (desktop) que empuja/estrecha el preview, o un bottom sheet (móvil). El panel tiene 4 estados secuenciales:

**Estado A — Configurar** (recién abierto):

```
┌──────────────────────────────┐
│ Subtítulos              [×]  │
│                              │
│ Idioma de los subtítulos     │
│ (●) Idioma original          │
│ ( ) Traducir a  [Español ▾]  │
│                              │
│ Se generarán con IA sobre    │
│ el fragmento seleccionado.   │  small, text/secondary
│                              │
│ [   Generar subtítulos   ]   │  primario, ancho completo
└──────────────────────────────┘
```

- Dos radios: "Idioma original" (preseleccionado) y "Traducir a" con dropdown de idiomas (lista v1 a definir por producto; diseñar con: Español, English, Français, Deutsch, Português, Italiano).
- El botón de cerrar (×) o volver a pulsar el toggle CC pliega el panel sin perder nada.

**Estado B — Generando:**

- El contenido se sustituye por la lista de fases (§6.4): "Transcribiendo audio…" (spinner/indeterminada) → "Traduciendo al español…" (solo si aplica). Texto de apoyo: "Esto puede tardar unos minutos según la duración."
- Sin botón de cancelar en v1 (el usuario puede cerrar el panel; el proceso sigue). El resto del área de trabajo permanece **totalmente operativa**: puede seguir ajustando el corte o reproducir.
- **Fallo:** la fase en curso pasa a rojo con icono de alerta: "No se pudieron generar los subtítulos." + botón "Reintentar" (secundario, ancho completo). Nada más se bloquea.

**Estado C — Listo:**

```
┌──────────────────────────────┐
│ Subtítulos              [×]  │
│ ✓ Generados · español        │  success + resumen
│                              │
│ Se muestran sobre el vídeo.  │
│ Se aplicarán al exportar.    │  small
│                              │
│ Idioma  [Español ▾]          │
│ [     Regenerar     ]        │  secundario
└──────────────────────────────┘
```

- Los subtítulos aparecen inmediatamente superpuestos en el preview (`<track>`/WebVTT).
- **No hay lista editable de segmentos** en v1: ni texto ni timestamps. El panel es deliberadamente mínimo.
- "Regenerar" repite el proceso con el idioma seleccionado y el corte actual (cubre cambio de corte y cambio de idioma).

**Estado D — Corte desincronizado:** si el usuario modifica el corte después de generar, aparece dentro del panel (y como badge de alerta sobre el toggle CC si el panel está cerrado) un aviso: banner ámbar suave "El corte ha cambiado. Regenera los subtítulos para que coincidan." + botón "Regenerar". Los subtítulos antiguos siguen visibles mientras tanto (marcados como desactualizados).

---

### 7.6. M1 — Modal Exportar / Descargar

Se abre desde "Descargar" (P2) y desde "Exportar" (P3). **Es el mismo componente**; varía el contenido según contexto. Ancho 480 px.

```
┌──────────────────────────────────────────────┐
│  Descargar                              [×]  │  h1
│                                              │
│  ┌────────────────────────────────────────┐  │
│  │ ▣  Vídeo                        ✓      │  │  radio-tarjeta seleccionada
│  │    Mejor calidad · 1080p · MP4         │  │
│  │    ~450 MB                              │  │  mono
│  └────────────────────────────────────────┘  │
│  ┌────────────────────────────────────────┐  │
│  │ ♪  Solo audio                           │  │  radio-tarjeta
│  │    Mejor calidad · M4A                  │  │
│  │    ~23 MB                               │  │
│  └────────────────────────────────────────┘  │
│                                              │
│  Opciones avanzadas                    ⌄     │  acordeón plegado
│  ┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈    │
│  (desplegado:)                               │
│    Resolución   [1080p · ~450 MB      ▾]     │
│    Formato      [MP4                  ▾]     │
│                                              │
│  ── Subtítulos (solo si hay generados) ──    │
│  ¿Cómo quieres los subtítulos?               │
│  (●) Incrustados en el vídeo                 │
│  ( ) Archivo .srt aparte                     │
│  ( ) Ambos                                   │
│                                              │
│  [            ▼ Descargar             ]      │  primario, ancho completo, 52 px
└──────────────────────────────────────────────┘
```

Reglas:

- **Nivel 1:** dos radio-tarjetas (Vídeo preseleccionado / Solo audio). El subtexto informa de la calidad por defecto y el tamaño estimado en mono. La calidad no se pregunta, se informa.
- **Nivel 2 — "Opciones avanzadas":** acordeón plegado por defecto (chevron). Dentro, solo dos selects: **Resolución** (únicamente las disponibles para ese vídeo, cada opción con su tamaño estimado) y **Formato** (en vídeo: MP4; en audio: MP3 / M4A / OPUS). **Nunca se muestran codecs** ni la tabla cruda de formatos. Al cambiar algo aquí, el subtexto de la tarjeta del nivel 1 se actualiza.
- **Bloque de subtítulos:** solo aparece si hay subtítulos generados (por tanto, nunca en la ruta desde P2). Tres radios; "Incrustados en el vídeo" preseleccionado. En "Solo audio" este bloque cambia: solo ofrece "Archivo .srt aparte" (no se puede incrustar en audio).
- **Ruta de archivo local:** el nivel 1 se reduce (no hay resoluciones de origen): se ofrece "Mismo formato" vs "Convertir a…" con el select de formato. Diseñar esta variante.
- CTA final: **Descargar** (aunque el botón de P3 diga "Exportar", dentro del modal la acción final siempre se llama Descargar: es lo que ocurre). Al pulsarlo, el modal se transforma en M2.

---

### 7.7. M2 — Modal de progreso de exportación

Sustituye al contenido de M1 (mismo contenedor, transición de contenido). Sin botón de cerrar durante el proceso.

```
┌──────────────────────────────────────────────┐
│  Preparando tu archivo                       │  h1
│                                              │
│  ✓  Descargando vídeo                        │  hecha (verde)
│  ◉  Cortando            ▓▓▓▓▓▓░░░░  62 %     │  en curso (ámbar)
│  ○  Añadiendo subtítulos                     │  pendiente (gris)
│                                              │
│  cómo-entrenar-a-tu-dragón_corte.mp4         │  mono, small
│                                              │
│  [ Cancelar ]                                │  terciario
└──────────────────────────────────────────────┘
```

- Lista de fases (§6.4). Las fases posibles: "Descargando vídeo" · "Descargando audio" · "Combinando" · "Cortando" · "Añadiendo subtítulos" — solo se listan las que apliquen al trabajo.
- **Al terminar:** el contenido cambia a estado de éxito: icono check grande en círculo `success`, "Tu archivo está listo", nombre de archivo en mono, y botón primario **"Guardar archivo"** + terciario "Cerrar". (El guardado dispara el diálogo del sistema.) Tras guardar, toast "Archivo guardado".
- **Fallo:** icono de alerta, "Algo ha salido mal al preparar el archivo", detalle breve del error en `small`, botones "Reintentar" (primario) y "Cerrar" (terciario). Nunca se pierde el estado del área de trabajo.

---

### 7.8. M3 — Confirmación de descarte

Modal pequeño (400 px) al pulsar "Nuevo" o el logo con trabajo sin exportar: título "¿Empezar de nuevo?", texto "Perderás el corte y los subtítulos de este trabajo.", botones "Cancelar" (secundario) y "Descartar y empezar" (destructivo relleno). Si no hay nada que perder, la acción es directa, sin modal.

---

## 8. Estados de error y vacíos — resumen transversal

| Dónde | Qué falla | Tratamiento |
|---|---|---|
| P1, input URL | URL inválida / sitio no soportado | Borde rojo + mensaje bajo el campo. El texto pegado no se borra. |
| P1, dropzone | Formato no soportado | Dropzone en estado error con mensaje y formatos válidos. |
| P2, tarjeta | Proxy falla (privado, geo, red) | Banner inline dentro de la tarjeta + Reintentar. Miniatura y título permanecen. |
| P3, panel CC | Whisper / traducción falla | Fase en rojo + Reintentar dentro del panel. El resto de P3 sigue vivo. |
| M2 | Exportación falla | Estado de error del modal + Reintentar. |
| Global | Pérdida de conexión | Toast persistente "Sin conexión. Reintentando…" (diseñar). |

Principio: **el error aparece donde ocurrió, con acción de recuperación, y jamás destruye trabajo del usuario.** No existen páginas de error a pantalla completa en los flujos.

---

## 9. Movimiento y micro-interacciones

- **Curva estándar:** `cubic-bezier(0.2, 0, 0, 1)`. Duraciones: 120 ms (hovers, toggles), 200 ms (despliegues, acordeones), 280 ms (modales, transiciones de pantalla).
- **Transición P1 → P2:** el input de URL se desliza hacia arriba y "se expande" en la tarjeta (morph sencillo o cross-fade con desplazamiento). Da sensación de continuidad: la URL se ha convertido en el vídeo.
- **Carga con identidad:** el estado de espera de marca (análisis de URL, preparación del proxy, transcripción) usa la **onda animada**: una línea de onda que ondula suavemente en `text/secondary` con un tramo en ámbar recorriéndola. Es el sustituto del spinner en esperas largas; los spinners pequeños quedan para esperas breves dentro de controles.
- **Asas de recorte:** al agarrarlas, escala 1.1 y sombra; el timecode correspondiente se resalta (fondo `accent/subtle`) mientras se arrastra, reforzando la conexión asa↔campo.
- **Botones de comprobación** ("3s inicio/fin"): al pulsarlos, la región reproducida se ilumina brevemente en la línea de tiempo.
- **Cambio de tema:** cross-fade de 200 ms de todos los tokens; el icono sol/luna rota 180°.
- **Respetar `prefers-reduced-motion`:** con la preferencia activa, todo se reduce a fades de 100 ms y la onda animada se vuelve estática.

---

## 10. Comportamiento del tema claro/oscuro

- Control: el botón de icono del header (§5). Ciclo simple claro↔oscuro (v1 sin opción "sistema" explícita en UI, pero el **valor por defecto en la primera visita sigue la preferencia del sistema**; después se persiste la elección del usuario).
- Ambos temas comparten exactamente la misma estructura, espaciados y componentes: solo cambian los valores de los tokens. En Figma, usar variables con modos para poder alternar cada frame con un clic.
- Cuidados específicos del claro: el ámbar como texto usa `accent/text`; las sombras sustituyen al aclarado de superficies; el "pozo" del reproductor (`bg/inset`) sigue siendo la zona más oscura de la pantalla para que el vídeo respire.

---

## 11. Accesibilidad (requisitos de diseño)

1. Contraste AA en todos los pares (ver nota en §4.2). Comprobar especialmente ámbar sobre claro y `text/secondary` sobre `bg/surface`.
2. Foco visible en todo elemento interactivo (anillo ámbar, §6.1). Diseñar el estado focus de cada componente, no solo hover.
3. Targets táctiles ≥ 44×44 px (crítico en asas de recorte y botones de transporte en móvil; las asas pueden tener zona de toque invisible mayor que su dibujo).
4. Todo botón de solo-icono lleva tooltip y label accesible.
5. La información nunca se codifica solo por color: las fases llevan icono + texto; los errores, icono + mensaje; la región de corte, asas físicas además del tinte.
6. Los subtítulos superpuestos cumplen contraste con sombra/veladura y cuerpo mínimo de 18 px en el player a tamaño normal.
7. Orden de lectura y de tabulación coherente con el orden visual descrito en cada pantalla.

---

## 12. Microcopy de referencia

Textos canónicos v1 (el equipo puede afinar, manteniendo el tono de §2.3):

| Contexto | Texto |
|---|---|
| P1 titular | "Descarga, recorta y subtitula cualquier vídeo o audio" |
| P1 placeholder URL | "Pega aquí un enlace de YouTube, Twitter…" |
| P1 dropzone | "Arrastra un archivo de vídeo o audio" / "o haz clic para buscarlo" / "MP4 · WebM · MP3 · WAV · M4A" |
| P1 analizando | "Leyendo el enlace…" |
| P1 error URL | "No se pudo leer este enlace. Comprueba que la URL es correcta y pública." |
| P1 error formato | "Formato no compatible. Usa MP4, WebM, MP3, WAV o M4A." |
| P2 progreso proxy | "Preparando la previsualización…" / "Previsualización lista" |
| P2 error proxy | "No se pudo obtener el vídeo. Puede ser privado o no estar disponible en tu región." |
| P2 botones | "Editar" · "Descargar" |
| P3 labels corte | "Inicio del corte" · "Fin del corte" · "Reproducir corte" · "Inicio" · "Fin" |
| P3 resumen corte | "Corte: 00:01:20.000 → 00:03:45.500 · 2 min 25 s" |
| CC estado A | "Idioma de los subtítulos" · "Idioma original" · "Traducir a" · "Se generarán con IA sobre el fragmento seleccionado." · "Generar subtítulos" |
| CC estado B | "Transcribiendo audio…" · "Traduciendo al español…" · "Esto puede tardar unos minutos según la duración." |
| CC error | "No se pudieron generar los subtítulos." · "Reintentar" |
| CC listo | "Generados · español" · "Se muestran sobre el vídeo. Se aplicarán al exportar." · "Regenerar" |
| CC desincronizado | "El corte ha cambiado. Regenera los subtítulos para que coincidan." |
| M1 título | "Descargar" |
| M1 tarjetas | "Vídeo — Mejor calidad · 1080p · MP4" · "Solo audio — Mejor calidad · M4A" |
| M1 avanzado | "Opciones avanzadas" · "Resolución" · "Formato" |
| M1 subtítulos | "¿Cómo quieres los subtítulos?" · "Incrustados en el vídeo" · "Archivo .srt aparte" · "Ambos" |
| M2 título | "Preparando tu archivo" |
| M2 fases | "Descargando vídeo" · "Descargando audio" · "Combinando" · "Cortando" · "Añadiendo subtítulos" |
| M2 éxito | "Tu archivo está listo" · "Guardar archivo" |
| M2 error | "Algo ha salido mal al preparar el archivo" · "Reintentar" |
| M3 | "¿Empezar de nuevo?" · "Perderás el corte y los subtítulos de este trabajo." · "Cancelar" · "Descartar y empezar" |
| Toasts | "Archivo guardado" · "Sin conexión. Reintentando…" |

---

## 13. Entregables esperados del equipo de diseño

1. **Librería de componentes** en Figma con variantes y todos los estados (§6), construida sobre variables de color con modos Light/Dark y variables de espaciado/radio.
2. **Exploración de logotipo:** wordmark + isotipo, versiones para tema claro, oscuro y monocroma; favicon 32 px.
3. **Pantallas en ambos temas y dos breakpoints** (desktop 1440, móvil 390):
   - P1 Inicio (default, analizando, error URL, error formato, drag-over).
   - P2 Tarjeta (proxy descargando, proxy listo, error proxy).
   - P3 Área de trabajo vídeo (proxy cargando, listo sin corte, con corte activo, con panel CC en sus 4 estados A–D).
   - P3 Área de trabajo audio (onda, con corte).
   - M1 Exportar (ruta URL con y sin subtítulos, plegado y desplegado, variante solo-audio, variante archivo local).
   - M2 Progreso (en curso, éxito, error). M3 Confirmación.
4. **Prototipo navegable** de los 4 casos de uso del documento de usabilidad: descarga directa · URL+corte · URL+subtítulos · archivo local+corte.
5. **Especificación de movimiento** de las 3 transiciones clave: P1→P2, apertura del panel CC, M1→M2.

### Preguntas abiertas para la primera revisión con producto

- Forma final del isotipo y tratamiento del wordmark (§2.1 es una propuesta, no un mandato).
- Lista definitiva de idiomas del dropdown de traducción.
- Si el panel CC en desktop es lateral (propuesto) o inferior; validar con el ancho real de la onda.
- Tratamiento exacto del caso "Descargar activo con proxy fallido" en P2 (depende de una decisión técnica).
