import { mediaProcessor, mediaProcessorCapabilities } from '/static/js/media-processor.js';

const STORAGE_KEY = 'mediaflow.ffmpeg-lab.results.v1';
const MAX_LOG_LINES = 240;
const $ = (selector) => document.querySelector(selector);
const AUDIO_CODEC_LABELS = {
  aac: 'AAC · nativo',
  mp3: 'MP3 · libmp3lame',
  opus: 'Opus · libopus',
  vorbis: 'Vorbis · libvorbis',
};
const VIDEO_CODEC_LABELS = {
  h264: 'H.264',
  h265: 'H.265/HEVC',
  vp8: 'VP8',
  vp9: 'VP9',
};
const VIDEO_AUDIO_COMPATIBILITY = {
  h264: ['aac', 'mp3'],
  h265: ['aac', 'mp3'],
  vp8: ['opus', 'vorbis'],
  vp9: ['opus', 'vorbis'],
};

let mediaDuration = 0;
let resultURL = '';
let logLines = [];
let browserCapabilities = mediaProcessorCapabilities();

function bytes(value) {
  const size = Number(value) || 0;
  if (!size) return '—';
  const units = [['GiB', 1024 ** 3], ['MiB', 1024 ** 2], ['KiB', 1024]];
  const unit = units.find(([, divisor]) => size >= divisor);
  return unit ? `${(size / unit[1]).toFixed(2)} ${unit[0]}` : `${Math.round(size)} B`;
}

function milliseconds(value) {
  const duration = Number(value) || 0;
  if (!duration) return '—';
  return duration >= 1000 ? `${(duration / 1000).toFixed(2)} s` : `${Math.round(duration)} ms`;
}

function browserName() {
  const ua = navigator.userAgent;
  if (/Edg\//.test(ua)) return `Edge ${ua.match(/Edg\/(\d+)/)?.[1] || ''}`.trim();
  if (/Firefox\//.test(ua)) return `Firefox ${ua.match(/Firefox\/(\d+)/)?.[1] || ''}`.trim();
  if (/Chrome\//.test(ua)) return `Chrome ${ua.match(/Chrome\/(\d+)/)?.[1] || ''}`.trim();
  if (/Safari\//.test(ua)) return `Safari ${ua.match(/Version\/(\d+)/)?.[1] || ''}`.trim();
  return 'Navegador desconocido';
}

function storedResults() {
  try { return JSON.parse(localStorage.getItem(STORAGE_KEY) || '[]'); } catch (_) { return []; }
}

function saveResults(results) {
  try { localStorage.setItem(STORAGE_KEY, JSON.stringify(results.slice(-100))); } catch (_) {}
}

function setStatus(message, state = '') {
  $('#labStatus').textContent = message;
  $('#labStatusDot').className = `status-dot ${state}`.trim();
}

function setProgress(value) {
  const percent = Math.max(0, Math.min(100, Math.round((Number(value) || 0) * 100)));
  $('#labProgressFill').style.width = `${percent}%`;
  $('#labProgress').setAttribute('aria-valuenow', String(percent));
}

function appendLog(line) {
  if (!line) return;
  logLines.push(String(line));
  logLines = logLines.slice(-MAX_LOG_LINES);
  $('#labLog').textContent = logLines.join('\n');
}

function testModuleWorker() {
  return new Promise((resolve) => {
    const worker = new Worker('/static/vendor/ffmpeg/worker-smoke-v2.js', { type: 'module' });
    const timeout = setTimeout(() => {
      worker.terminate();
      resolve({ ok: false, isolated: false, reason: 'timeout' });
    }, 5000);
    worker.onmessage = ({ data }) => {
      clearTimeout(timeout);
      worker.terminate();
      resolve({ ok: data?.ok === true, isolated: data?.isolated === true, reason: '' });
    };
    worker.onerror = (event) => {
      clearTimeout(timeout);
      worker.terminate();
      resolve({ ok: false, isolated: false, reason: event.message || 'worker error' });
    };
  });
}

async function renderCapabilities() {
  const capabilities = mediaProcessorCapabilities();
  browserCapabilities = capabilities;
  const worker = await testModuleWorker();
  const multiOption = $('#labMode option[value="multi"]');
  multiOption.disabled = !capabilities.multiThread;
  const parts = [
    capabilities.isolated ? 'origen aislado' : 'sin aislamiento de origen',
    capabilities.sharedArrayBuffer ? 'SharedArrayBuffer disponible' : 'sin SharedArrayBuffer',
    `${capabilities.hardwareConcurrency} hilos lógicos`,
    capabilities.deviceMemoryGB ? `${capabilities.deviceMemoryGB} GB declarados` : 'RAM no declarada',
    worker.ok ? `worker modular ${worker.isolated ? 'aislado' : 'sin aislar'}` : `worker modular no disponible (${worker.reason})`,
  ];
  $('#labIsolationText').textContent = capabilities.multiThread
    ? `Multihilo disponible · ${parts.join(' · ')}`
    : `Solo monohilo · ${parts.join(' · ')}`;
  $('#labIsolationWarning').classList.toggle('is-ok', capabilities.multiThread);
  const threadSelect = $('#labThreads');
  const maxThreads = Math.max(1, Math.min(16, capabilities.hardwareConcurrency));
  threadSelect.replaceChildren();
  for (let threads = 1; threads <= maxThreads; threads += 1) {
    threadSelect.add(new Option(String(threads), String(threads), false, threads === Math.min(3, maxThreads)));
  }
  syncCodecControls();
  syncThreadControl();
}

function renderMetrics(metrics = {}) {
  $('#labMetricMode').textContent = metrics.mode || '—';
  $('#labMetricThreads').textContent = metrics.videoThreads || '—';
  $('#labMetricVideoCodec').textContent = VIDEO_CODEC_LABELS[metrics.videoCodec] || '—';
  $('#labMetricAudioCodec').textContent = AUDIO_CODEC_LABELS[metrics.audioCodec] || '—';
  $('#labMetricLoad').textContent = milliseconds(metrics.loadMs);
  $('#labMetricPrepare').textContent = milliseconds(metrics.prepareMs);
  $('#labMetricProcess').textContent = milliseconds(metrics.processMs);
  $('#labMetricRead').textContent = milliseconds(metrics.outputReadMs);
  $('#labMetricBlob').textContent = milliseconds(metrics.blobMs);
  $('#labMetricOverhead').textContent = milliseconds(metrics.frontendOverheadMs);
  $('#labMetricReady').textContent = milliseconds(metrics.uiReadyMs || metrics.totalMs);
  $('#labMetricFactor').textContent = Number.isFinite(metrics.realtimeFactor) ? `${metrics.realtimeFactor.toFixed(2)}×` : '—';
  $('#labMetricMemory').textContent = bytes(metrics.jsHeapPeakBytes || metrics.measuredMemoryBytes);
  $('#labMetricOutput').textContent = bytes(metrics.outputBytes);
}

function renderHistory() {
  const rows = storedResults();
  const body = $('#labResults');
  body.replaceChildren();
  if (!rows.length) {
    const row = body.insertRow();
    const cell = row.insertCell();
    cell.colSpan = 15;
    cell.textContent = 'Todavía no hay mediciones.';
    return;
  }
  rows.slice().reverse().forEach((result) => {
    const row = body.insertRow();
    [
      new Date(result.startedAt).toLocaleString('es'),
      result.browser,
      result.operation,
      result.mode || '—',
      result.videoThreads || '—',
      VIDEO_CODEC_LABELS[result.videoCodec] || '—',
      AUDIO_CODEC_LABELS[result.audioCodec] || '—',
      bytes(result.inputBytes),
      `${Number(result.selectedDurationSeconds || 0).toFixed(2)} s`,
      milliseconds(result.processMs),
      milliseconds(result.frontendOverheadMs),
      milliseconds(result.uiReadyMs || result.totalMs),
      Number.isFinite(result.realtimeFactor) ? `${result.realtimeFactor.toFixed(2)}×` : '—',
      bytes(result.jsHeapPeakBytes || result.measuredMemoryBytes),
      result.success ? bytes(result.outputBytes) : `Error: ${result.errorCode || 'desconocido'}`,
    ].forEach((value) => {
      const cell = row.insertCell();
      cell.textContent = value;
    });
  });
}

function recordResult(result) {
  const results = storedResults();
  results.push({ ...result, browser: browserName(), userAgent: navigator.userAgent });
  saveResults(results);
  renderHistory();
}

function revokeResult() {
  if (resultURL) URL.revokeObjectURL(resultURL);
  resultURL = '';
  $('#labDownload').classList.add('is-hidden');
  $('#labDownload').removeAttribute('href');
}

function loadMediaDuration(file) {
  return new Promise((resolve) => {
    const element = document.createElement(file.type.startsWith('audio/') ? 'audio' : 'video');
    const url = URL.createObjectURL(file);
    element.preload = 'metadata';
    const finish = (duration = 0) => {
      URL.revokeObjectURL(url);
      resolve(Number.isFinite(duration) ? duration : 0);
    };
    element.addEventListener('loadedmetadata', () => finish(element.duration), { once: true });
    element.addEventListener('error', () => finish(0), { once: true });
    element.src = url;
  });
}

async function onFileSelected() {
  const file = $('#labFile').files?.[0];
  mediaDuration = file ? await loadMediaDuration(file) : 0;
  $('#labEnd').value = mediaDuration ? mediaDuration.toFixed(3) : '';
  $('#labFileMeta').textContent = file
    ? `${file.name} · ${bytes(file.size)} · ${mediaDuration ? `${mediaDuration.toFixed(2)} s` : 'duración no disponible'} · no se sube al servidor`
    : 'El archivo no se sube al servidor.';
  setStatus(file ? 'Listo para ejecutar' : 'Esperando un archivo', file ? 'is-ready' : '');
}

function syncThreadControl() {
  const operation = $('#labOperation').value;
  const mode = $('#labMode').value;
  const videoEncoding = ['video-transcode', 'burn-subtitles'].includes(operation);
  const singleThread = mode === 'single' || (mode === 'auto' && !browserCapabilities.multiThread);
  $('#labThreads').disabled = !videoEncoding || singleThread;
  if (!videoEncoding) {
    $('#labThreadsHelp').textContent = 'Esta operación no recodifica vídeo.';
  } else if (singleThread) {
    $('#labThreadsHelp').textContent = 'El núcleo monohilo utiliza siempre un hilo.';
  } else {
    $('#labThreadsHelp').textContent = 'Valores superiores a 3 pueden bloquear Chromium; el valor inicial es 3.';
  }
}

function replaceAudioCodecs(codecs, preferred) {
  const select = $('#labAudioCodec');
  const current = select.value;
  select.replaceChildren(...codecs.map((codec) => new Option(AUDIO_CODEC_LABELS[codec], codec)));
  const selected = codecs.includes(current) ? current : (codecs.includes(preferred) ? preferred : codecs[0]);
  select.value = selected;
}

function syncCodecControls() {
  const operation = $('#labOperation').value;
  const videoSelect = $('#labVideoCodec');
  const audioSelect = $('#labAudioCodec');
  const videoHelp = $('#labVideoCodecHelp');
  const audioHelp = $('#labAudioCodecHelp');

  if (operation === 'fast-cut') {
    videoSelect.disabled = true;
    audioSelect.disabled = true;
    replaceAudioCodecs(['aac', 'mp3', 'opus', 'vorbis'], 'aac');
    videoHelp.textContent = 'El recorte rápido conserva el códec original.';
    audioHelp.textContent = 'El recorte rápido conserva el códec original.';
    return;
  }

  if (operation === 'audio-convert') {
    videoSelect.disabled = true;
    audioSelect.disabled = false;
    replaceAudioCodecs(['aac', 'mp3', 'opus', 'vorbis'], 'mp3');
    videoHelp.textContent = 'Esta operación descarta el vídeo.';
    audioHelp.textContent = 'La extensión de salida se adapta al códec elegido.';
    return;
  }

  videoSelect.disabled = false;
  audioSelect.disabled = false;
  const videoCodec = videoSelect.value;
  const codecs = VIDEO_AUDIO_COMPATIBILITY[videoCodec] || ['aac', 'mp3'];
  replaceAudioCodecs(codecs, videoCodec.startsWith('vp') ? 'opus' : 'aac');
  videoHelp.textContent = videoCodec.startsWith('vp')
    ? 'VP8 y VP9 generan un contenedor WebM.'
    : 'H.264 y H.265 generan un contenedor MP4.';
  audioHelp.textContent = 'Solo se muestran combinaciones compatibles con el contenedor.';
}

function operationChanged() {
  const operation = $('#labOperation').value;
  $('#labSubtitleField').classList.toggle('is-hidden', operation !== 'burn-subtitles');
  const start = Number($('#labStart').value) || 0;
  if (['video-transcode', 'burn-subtitles'].includes(operation) && Number($('#labEnd').value) - start > 10) {
    $('#labEnd').value = Math.min(mediaDuration || start + 10, start + 10).toFixed(3);
  }
  syncCodecControls();
  syncThreadControl();
}

async function run(event) {
  event.preventDefault();
  const file = $('#labFile').files?.[0];
  if (!file) return;
  const operation = $('#labOperation').value;
  const start = Number($('#labStart').value);
  const end = Number($('#labEnd').value);
  const runStartedAt = performance.now();
  logLines = [];
  $('#labLog').textContent = '';
  revokeResult();
  renderMetrics();
  setProgress(0);
  $('#labRun').disabled = true;
  $('#labCancel').disabled = false;
  setStatus('Preparando prueba…', 'is-running');

  const baseResult = {
    startedAt: new Date().toISOString(),
    operation,
    inputBytes: file.size,
    selectedDurationSeconds: Math.max(0, end - start),
    requestedMode: $('#labMode').value,
    requestedVideoThreads: Number($('#labThreads').value) || 1,
    requestedVideoCodec: $('#labVideoCodec').value,
    requestedAudioCodec: $('#labAudioCodec').value,
  };
  try {
    const result = await mediaProcessor.process({
      input: file,
      operation,
      mode: $('#labMode').value,
      duration: mediaDuration || end,
      start,
      end,
      subtitleText: $('#labSubtitles').value,
      videoThreads: Number($('#labThreads').value) || 1,
      videoCodec: $('#labVideoCodec').value,
      audioCodec: $('#labAudioCodec').value,
      onLog: appendLog,
      onProgress: ({ progress }) => setProgress(progress),
      onStatus: ({ message, args }) => {
        setStatus(message, 'is-running');
        if (args) appendLog(`ffmpeg ${args.join(' ')}`);
      },
      onCleanup: ({ cleanupMs }) => appendLog(`Limpieza interna en segundo plano: ${milliseconds(cleanupMs)}.`),
    });
    resultURL = URL.createObjectURL(result.blob);
    const link = $('#labDownload');
    link.href = resultURL;
    link.download = result.fileName;
    link.textContent = `Guardar ${result.fileName}`;
    link.classList.remove('is-hidden');
    result.metrics.uiReadyMs = performance.now() - runStartedAt;
    result.metrics.interfaceMs = Math.max(0, result.metrics.uiReadyMs - result.metrics.totalMs);
    renderMetrics(result.metrics);
    setProgress(1);
    setStatus('Prueba completada', 'is-done');
    recordResult({ ...baseResult, ...result.metrics, success: true });
  } catch (error) {
    const cancelled = error?.code === 'cancelled';
    setStatus(cancelled ? 'Prueba cancelada' : (error?.message || 'La prueba ha fallado'), cancelled ? 'is-cancelled' : 'is-error');
    appendLog(`${error?.code || 'error'}: ${error?.message || error}`);
    if (error?.cause) appendLog(`causa: ${error.cause?.message || error.cause}`);
    recordResult({ ...baseResult, success: false, errorCode: error?.code || 'unknown', errorMessage: error?.message || String(error) });
  } finally {
    $('#labRun').disabled = false;
    $('#labCancel').disabled = true;
  }
}

function exportResults() {
  const blob = new Blob([JSON.stringify({
    exportedAt: new Date().toISOString(),
    capabilities: mediaProcessorCapabilities(),
    results: storedResults(),
  }, null, 2)], { type: 'application/json' });
  const url = URL.createObjectURL(blob);
  const anchor = document.createElement('a');
  anchor.href = url;
  anchor.download = `mediaflow-ffmpeg-wasm-${new Date().toISOString().slice(0, 10)}.json`;
  anchor.click();
  setTimeout(() => URL.revokeObjectURL(url), 1000);
}

$('#labFile')?.addEventListener('change', onFileSelected);
$('#labOperation')?.addEventListener('change', operationChanged);
$('#labMode')?.addEventListener('change', syncThreadControl);
$('#labVideoCodec')?.addEventListener('change', syncCodecControls);
$('#labForm')?.addEventListener('submit', run);
$('#labCancel')?.addEventListener('click', () => mediaProcessor.cancel());
$('#labExportResults')?.addEventListener('click', exportResults);
$('#labClearResults')?.addEventListener('click', () => {
  saveResults([]);
  renderHistory();
});
window.addEventListener('beforeunload', () => {
  mediaProcessor.dispose();
  revokeResult();
});

renderCapabilities();
renderHistory();
