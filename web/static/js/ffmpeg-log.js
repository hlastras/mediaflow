const DEFAULT_MAX_LOG_LINES = 400;
const MAX_DIAGNOSTIC_LINES = 120;

function normalizedLogKey(message) {
  const line = String(message || '').trim();
  if (/^Last message repeated \d+ times$/i.test(line)) return 'ffmpeg:last-message-repeated';
  return line;
}
export function createLimitedFFmpegLogger(onLog, maxLines = DEFAULT_MAX_LOG_LINES) {
  let emitted = 0;
  let omitted = false;
  let lastKey = '';
  let lastLine = '';
  let repeats = 0;
  const diagnosticLines = [];

  const emit = (line) => {
    if (!line || !onLog) return;
    if (emitted < maxLines) {
      emitted += 1;
      onLog(line);
      return;
    }
    if (!omitted) {
      omitted = true;
      onLog(`[Registro limitado a ${maxLines} líneas; se han omitido mensajes adicionales.]`);
    }
  };

  const flushRepeat = () => {
    if (repeats > 1) emit(`↳ Mensaje anterior agrupado: ${repeats} apariciones.`);
    repeats = 0;
  };

  return {
    write(message) {
      const line = String(message || '').trim();
      if (!line || line === 'Aborted()') return;
      diagnosticLines.push(line);
      if (diagnosticLines.length > MAX_DIAGNOSTIC_LINES) diagnosticLines.shift();
      const key = normalizedLogKey(line);
      if (key === lastKey) {
        repeats += 1;
        lastLine = line;
        return;
      }
      flushRepeat();
      lastKey = key;
      lastLine = line;
      repeats = 1;
      emit(line);
    },
    flush() {
      flushRepeat();
    },
    diagnosticText() {
      return diagnosticLines.join('\n');
    },
    lastLine() {
      return lastLine;
    },
  };
}
