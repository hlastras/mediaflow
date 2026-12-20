import { FFmpeg } from '../vendor/ffmpeg/ffmpeg-0.12.15-mf1/index.js';
import {
  CLIENT_MEDIA_CAPABILITIES,
  evaluateClientMediaInput,
} from './media-capabilities.js';
import { EXPORT_OPERATIONS } from './export-contract.js';
import { createLimitedFFmpegLogger } from './ffmpeg-log.js';

export { createLimitedFFmpegLogger } from './ffmpeg-log.js';

const CORE_VERSION = '0.12.10';
const WRAPPER_VERSION = '0.12.15';
const SINGLE_CORE = `/static/vendor/ffmpeg/core-${CORE_VERSION}`;
const MULTI_CORE = `/static/vendor/ffmpeg/core-mt-${CORE_VERSION}`;
const FONT_URL = '/static/vendor/fonts/notosans/NotoSans-Variable.ttf';
const MAX_INPUT_BYTES = 2 * 1024 * 1024 * 1024;
const LOAD_TIMEOUT_MS = 120000;
const DEFAULT_VIDEO_ENCODER_THREADS = 3;
const MAX_VIDEO_ENCODER_THREADS = 3;
const PREVIEW_MUX_OPERATION = 'preview-mux';
export const MAX_TRANSCRIPTION_AUDIO_BYTES = 24_000_000;

const MIME_TYPES = {
  ogg: 'audio/ogg',
  mp3: 'audio/mpeg',
  m4a: 'audio/mp4',
  mp4: 'video/mp4',
  opus: 'audio/ogg',
  wav: 'audio/wav',
  webm: 'video/webm',
};

const VIDEO_CODECS = {
  h264: {
    ffmpeg: 'libx264',
    extension: 'mp4',
    args: ['-preset', 'veryfast', '-crf', '23', '-pix_fmt', 'yuv420p'],
  },
  h265: {
    ffmpeg: 'libx265',
    extension: 'mp4',
    args: ['-preset', 'ultrafast', '-crf', '28', '-pix_fmt', 'yuv420p', '-tag:v', 'hvc1'],
  },
  vp8: {
    ffmpeg: 'libvpx',
    extension: 'webm',
    args: ['-deadline', 'realtime', '-cpu-used', '5', '-crf', '10', '-b:v', '2M'],
  },
  vp9: {
    ffmpeg: 'libvpx-vp9',
    extension: 'webm',
    args: ['-deadline', 'realtime', '-cpu-used', '5', '-crf', '32', '-b:v', '0'],
  },
};

const AUDIO_CODECS = {
  aac: { ffmpeg: 'aac', extension: 'm4a', args: ['-b:a', '160k'] },
  mp3: { ffmpeg: 'libmp3lame', extension: 'mp3', args: ['-b:a', '192k'] },
  opus: { ffmpeg: 'libopus', extension: 'opus', args: ['-b:a', '128k'] },
  pcm: { ffmpeg: 'pcm_s16le', extension: 'wav', args: [] },
  vorbis: { ffmpeg: 'libvorbis', extension: 'ogg', args: ['-q:a', '5'] },
};

function clamp(value, min, max) {
  return Math.max(min, Math.min(max, value));
}

function extensionOf(name, fallback = 'bin') {
  const match = String(name || '').toLowerCase().match(/\.([a-z0-9]{1,8})$/);
  return match ? match[1] : fallback;
}

function safeStem(name) {
  const withoutExtension = String(name || 'mediaflow').replace(/\.[^.]+$/, '');
  const normalized = withoutExtension.normalize('NFKD').replace(/[\u0300-\u036f]/g, '');
  return normalized.replace(/[^a-zA-Z0-9._-]+/g, '-').replace(/^-+|-+$/g, '').slice(0, 80) || 'mediaflow';
}

function seconds(value, fallback) {
  const parsed = Number(value);
  return Number.isFinite(parsed) && parsed >= 0 ? parsed : fallback;
}

function ffmpegTime(value) {
  return Math.max(0, Number(value) || 0).toFixed(3);
}

function codecConfig(collection, requested, fallback, kind) {
  const key = String(requested || fallback).toLowerCase();
  const config = collection[key];
  if (!config) throw new MediaProcessorError('unsupported_codec', `Códec de ${kind} no compatible: ${key}`);
  return { key, ...config };
}

function outputDetails(operation, input, requestedFormat, videoCodec, audioCodec) {
  const inputExtension = extensionOf(input.name, input.type?.startsWith('audio/') ? 'm4a' : 'mp4');
  switch (operation) {
    case EXPORT_OPERATIONS.AUDIO_CONVERT: {
      const audio = codecConfig(AUDIO_CODECS, audioCodec, 'mp3', 'audio');
      const extension = requestedFormat || audio.extension;
      const mimeType = extension === 'webm' ? 'audio/webm' : MIME_TYPES[extension];
      return { extension, mimeType: mimeType || MIME_TYPES[audio.extension] };
    }
    case EXPORT_OPERATIONS.PREPARE_TRANSCRIPTION_AUDIO:
    case 'audio-mp3':
      return { extension: 'mp3', mimeType: MIME_TYPES.mp3 };
    case 'audio-m4a':
      return { extension: 'm4a', mimeType: MIME_TYPES.m4a };
    case 'audio-opus':
      return { extension: 'opus', mimeType: MIME_TYPES.opus };
    case EXPORT_OPERATIONS.BURN_SUBTITLES:
      return { extension: 'mp4', mimeType: MIME_TYPES.mp4 };
    case EXPORT_OPERATIONS.EXACT_CUT:
    case 'h264-sample':
    case EXPORT_OPERATIONS.VIDEO_TRANSCODE: {
      const video = codecConfig(VIDEO_CODECS, videoCodec, 'h264', 'vídeo');
      return { extension: video.extension, mimeType: MIME_TYPES[video.extension] };
    }
    case EXPORT_OPERATIONS.FAST_CUT: {
      const extension = requestedFormat || inputExtension;
      return { extension, mimeType: MIME_TYPES[extension] || input.type || 'application/octet-stream' };
    }
    case PREVIEW_MUX_OPERATION: {
      const extension = requestedFormat || inputExtension;
      return { extension, mimeType: MIME_TYPES[extension] || input.type || 'application/octet-stream' };
    }
    default:
      throw new MediaProcessorError('unsupported_operation', `Operación no compatible: ${operation}`);
  }
}

export function buildMediaOperationArgs({
  operation,
  inputPath,
  audioInputPath,
  outputPath,
  start,
  end,
  subtitlePath,
  subtitleFormat = 'ass',
  preserveClipTimeline = false,
  fontsDir,
  videoThreads,
  videoCodec,
  audioCodec,
}) {
  const duration = Math.max(0, end - start);
  const rangeBeforeInput = start > 0 ? ['-ss', ffmpegTime(start)] : [];
  const rangeAfterInput = duration > 0 ? ['-t', ffmpegTime(duration)] : [];
  const mp4Finish = ['-movflags', '+faststart'];
  const encoderThreads = clamp(
    Math.round(seconds(videoThreads, DEFAULT_VIDEO_ENCODER_THREADS)),
    1,
    MAX_VIDEO_ENCODER_THREADS
  );
  const burnsSubtitles = operation === EXPORT_OPERATIONS.BURN_SUBTITLES;
  const video = codecConfig(VIDEO_CODECS, burnsSubtitles ? 'h264' : videoCodec, 'h264', 'vídeo');
  const audio = codecConfig(AUDIO_CODECS, burnsSubtitles ? 'aac' : audioCodec, video.extension === 'webm' ? 'opus' : 'aac', 'audio');
  const videoOperation = [EXPORT_OPERATIONS.EXACT_CUT, 'h264-sample', EXPORT_OPERATIONS.VIDEO_TRANSCODE, EXPORT_OPERATIONS.BURN_SUBTITLES].includes(operation);
  const compatibleAudio = video.extension === 'webm' ? ['opus', 'vorbis'] : ['aac', 'mp3'];
  if (videoOperation && !compatibleAudio.includes(audio.key)) {
    throw new MediaProcessorError(
      'incompatible_codecs',
      `${video.key.toUpperCase()} no es compatible con ${audio.key.toUpperCase()} en el contenedor ${video.extension.toUpperCase()}.`
    );
  }
  const videoEncoding = ['-c:v', video.ffmpeg, '-threads:v', String(encoderThreads), ...video.args];
  const audioEncoding = ['-c:a', audio.ffmpeg, ...audio.args];
  const containerFinish = outputPath.endsWith('.mp4') || outputPath.endsWith('.m4a') ? mp4Finish : [];

  switch (operation) {
    case PREVIEW_MUX_OPERATION:
      if (!audioInputPath) {
        throw new MediaProcessorError('invalid_input', 'La unión de previsualización necesita una pista de audio.');
      }
      // Some extractors (notably Instagram) omit the media duration entirely.
      // Mux until EOF instead of turning missing metadata into an invalid 0..0 cut.
      return [
        '-i', inputPath,
        '-i', audioInputPath,
        '-map', '0:v:0?', '-map', '1:a:0?',
        '-c', 'copy',
        '-avoid_negative_ts', 'make_zero',
        ...(outputPath.endsWith('.mp4') ? mp4Finish : []),
        outputPath,
      ];
    case EXPORT_OPERATIONS.FAST_CUT:
      if (audioInputPath) {
        return [
          ...rangeBeforeInput,
          '-i', inputPath,
          ...rangeBeforeInput,
          '-i', audioInputPath,
          ...rangeAfterInput,
          '-map', '0:v:0?', '-map', '1:a:0?',
          '-c', 'copy',
          '-avoid_negative_ts', 'make_zero',
          ...(outputPath.endsWith('.mp4') ? mp4Finish : []),
          outputPath,
        ];
      }
      return [
        ...rangeBeforeInput,
        '-i', inputPath,
        ...rangeAfterInput,
        '-map', '0:v?', '-map', '0:a?',
        '-c', 'copy',
        '-avoid_negative_ts', 'make_zero',
        ...(outputPath.endsWith('.mp4') ? mp4Finish : []),
        outputPath,
      ];
    case EXPORT_OPERATIONS.EXACT_CUT:
    case 'h264-sample':
    case EXPORT_OPERATIONS.VIDEO_TRANSCODE:
      return [
        ...rangeBeforeInput,
        '-i', inputPath,
        ...(audioInputPath ? [...rangeBeforeInput, '-i', audioInputPath] : []),
        ...rangeAfterInput,
        '-map', '0:v:0', '-map', audioInputPath ? '1:a:0?' : '0:a:0?',
        ...videoEncoding,
        ...(preserveClipTimeline ? ['-vsync', '0', '-enc_time_base:v', '1:1000'] : []),
        ...audioEncoding,
        ...containerFinish,
        outputPath,
      ];
    case EXPORT_OPERATIONS.AUDIO_CONVERT:
      return [
        ...rangeBeforeInput,
        '-i', inputPath,
        ...rangeAfterInput,
        '-vn', ...audioEncoding,
        ...containerFinish,
        outputPath,
      ];
    case EXPORT_OPERATIONS.PREPARE_TRANSCRIPTION_AUDIO:
      return [
        ...rangeBeforeInput,
        '-i', audioInputPath || inputPath,
        ...rangeAfterInput,
        '-map', '0:a:0', '-vn',
        // Audio may legitimately begin after the clip origin. Fill that gap
        // instead of moving the first spoken sample to time zero.
        '-af', 'aresample=async=1:first_pts=0',
        '-ac', '1', '-ar', '16000',
        '-c:a', 'libmp3lame', '-b:a', '48k',
        outputPath,
      ];
    case 'audio-mp3':
      return [
        ...rangeBeforeInput,
        '-i', inputPath,
        ...rangeAfterInput,
        '-vn', '-c:a', 'libmp3lame', '-b:a', '192k',
        outputPath,
      ];
    case 'audio-m4a':
      return [
        ...rangeBeforeInput,
        '-i', inputPath,
        ...rangeAfterInput,
        '-vn', '-c:a', 'aac', '-b:a', '160k',
        ...mp4Finish,
        outputPath,
      ];
    case 'audio-opus':
      return [
        ...rangeBeforeInput,
        '-i', inputPath,
        ...rangeAfterInput,
        '-vn', '-c:a', 'libopus', '-b:a', '128k',
        outputPath,
      ];
    case EXPORT_OPERATIONS.BURN_SUBTITLES:
      return [
        ...rangeBeforeInput,
        '-i', inputPath,
        ...(audioInputPath ? [...rangeBeforeInput, '-i', audioInputPath] : []),
        ...rangeAfterInput,
        '-map', '0:v:0', '-map', audioInputPath ? '1:a:0?' : '0:a:0?',
        // Accurate input seeking gives both streams the same clip origin. Do
        // not subtract start again or independently reset each stream's PTS:
        // that would shift libass cues or discard a legitimate A/V offset.
        '-vf', `subtitles=filename=${subtitlePath}:fontsdir=${fontsDir}${subtitleFormat === 'srt' ? ":force_style='FontName=Noto Sans'" : ''}`,
        ...videoEncoding,
        // Keep the real frame offset within the requested clip. Default CFR
        // timestamp rounding can shift both the first frame and ASS events.
        '-vsync', '0', '-enc_time_base:v', '1:1000',
        ...audioEncoding,
        ...containerFinish,
        outputPath,
      ];
    default:
      throw new MediaProcessorError('unsupported_operation', `Operación no compatible: ${operation}`);
  }
}

function parseProcessedSeconds(message) {
  const match = String(message || '').match(/time=(\d+):(\d+):(\d+(?:\.\d+)?)/);
  if (!match) return null;
  return Number(match[1]) * 3600 + Number(match[2]) * 60 + Number(match[3]);
}

function classifyFFmpegFailure(logText, cause) {
  const detail = `${String(logText || '')}\n${String(cause?.message || cause || '')}`;
  if (/Missing Sequence Header|hardware accelerated AV1 decoding|Failed to get pixel format/i.test(detail)) {
    return new MediaProcessorError(
      'unsupported_input_codec',
      'El vídeo usa AV1 y el motor incluido en el navegador no puede decodificarlo. Usa una fuente H.264 o el modo servidor.',
      cause
    );
  }
  if (/memory access out of bounds|out of memory|Cannot enlarge memory arrays/i.test(detail)) {
    return new MediaProcessorError(
      'wasm_memory_exhausted',
      'El navegador agotó la memoria disponible durante el procesamiento multimedia.',
      cause
    );
  }
  return null;
}

function createProgressReporter(onProgress) {
  let lastPhase = '';
  let lastProgress = -1;
  let lastAt = 0;
  return (update) => {
    if (!onProgress) return;
    const now = performance.now();
    const progress = Number(update?.progress);
    const changedPhase = update?.phase !== lastPhase;
    const significantProgress = Number.isFinite(progress) && (progress >= 1 || progress - lastProgress >= 0.005);
    if (!changedPhase && !significantProgress && now - lastAt < 100) return;
    lastPhase = update?.phase || lastPhase;
    if (Number.isFinite(progress)) lastProgress = progress;
    lastAt = now;
    onProgress(update);
  };
}

export class MediaProcessorError extends Error {
  constructor(code, message, cause) {
    super(message, cause ? { cause } : undefined);
    this.name = 'MediaProcessorError';
    this.code = code;
  }
}

export function mediaProcessorCapabilities() {
  const sharedArrayBuffer = typeof SharedArrayBuffer !== 'undefined';
  const isolated = globalThis.crossOriginIsolated === true;
  const hardwareConcurrency = navigator.hardwareConcurrency || 1;
  const deviceMemoryGB = Number(navigator.deviceMemory) || null;
  return {
    wrapperVersion: WRAPPER_VERSION,
    coreVersion: CORE_VERSION,
    isolated,
    sharedArrayBuffer,
    hardwareConcurrency,
    deviceMemoryGB,
    multiThread: isolated && sharedArrayBuffer && hardwareConcurrency > 1,
    fileSystemAccess: typeof globalThis.showSaveFilePicker === 'function',
    memoryMeasurement: typeof performance.measureUserAgentSpecificMemory === 'function',
    media: CLIENT_MEDIA_CAPABILITIES,
  };
}

export class MediaProcessor extends EventTarget {
  constructor() {
    super();
    this.ffmpeg = null;
    this.mode = null;
    this.loadPromise = null;
    this.abortController = null;
    this.operationDuration = 0;
    this.operationProgress = null;
    this.logCallback = null;
    this.progressCallback = null;
    this.cleanupPromise = null;
  }

  get loaded() {
    return Boolean(this.ffmpeg?.loaded);
  }

  resolveMode(requested = 'auto') {
    const capabilities = mediaProcessorCapabilities();
    if (requested === 'multi' && !capabilities.multiThread) {
      throw new MediaProcessorError(
        'multi_thread_unavailable',
        'El núcleo multihilo necesita SharedArrayBuffer y aislamiento de origen.'
      );
    }
    if (requested === 'single' || requested === 'multi') return requested;
    return capabilities.multiThread ? 'multi' : 'single';
  }

  async load({ mode = 'auto', onStatus, signal } = {}) {
    const resolvedMode = this.resolveMode(mode);
    if (this.loaded && this.mode === resolvedMode) return { mode: this.mode, loadMs: 0, cached: true };
    if (this.loadPromise && this.mode === resolvedMode) return this.loadPromise;
    if (this.ffmpeg) {
      // Cambiar de núcleo forma parte de la operación actual: no debemos
      // abortar ni borrar su AbortController al retirar el motor anterior.
      this.ffmpeg.terminate();
      this.ffmpeg = null;
      this.mode = null;
      this.loadPromise = null;
    }

    this.mode = resolvedMode;
    this.ffmpeg = new FFmpeg();
    const coreRoot = resolvedMode === 'multi' ? MULTI_CORE : SINGLE_CORE;
    const startedAt = performance.now();
    onStatus?.({ phase: 'loading', message: `Cargando núcleo ${resolvedMode === 'multi' ? 'multihilo' : 'monohilo'}…` });
    let loadTimeout = 0;
    const loadRequest = this.ffmpeg.load({
      coreURL: `${coreRoot}/ffmpeg-core.js`,
      wasmURL: `${coreRoot}/ffmpeg-core.wasm`,
      ...(resolvedMode === 'multi' ? { workerURL: `${coreRoot}/ffmpeg-core.worker.js` } : {}),
    }, { signal });
    const timeoutRequest = new Promise((_, reject) => {
      loadTimeout = globalThis.setTimeout(() => {
        reject(new MediaProcessorError('load_timeout', 'FFmpeg WASM no respondió durante la inicialización.'));
      }, LOAD_TIMEOUT_MS);
    });
    this.loadPromise = Promise.race([loadRequest, timeoutRequest]).then(() => {
      const result = { mode: resolvedMode, loadMs: performance.now() - startedAt, cached: false };
      onStatus?.({ phase: 'loaded', message: 'Motor multimedia preparado.' });
      return result;
    }).catch((error) => {
      const cancelled = signal?.aborted || error?.name === 'AbortError';
      this.dispose();
      if (cancelled) throw new MediaProcessorError('cancelled', 'La operación se ha cancelado.', error);
      if (error instanceof MediaProcessorError) throw error;
      const detail = String(error?.message || error || '').trim();
      throw new MediaProcessorError('load_failed', `No se pudo cargar FFmpeg WASM${detail ? `: ${detail}` : '.'}`, error);
    }).finally(() => {
      globalThis.clearTimeout(loadTimeout);
      this.loadPromise = null;
    });
    return this.loadPromise;
  }

  async process(options) {
    const {
      input,
      audioInput = null,
      operation,
      mode = 'auto',
      requestedFormat = '',
      subtitleText = '',
      subtitleASS = '',
      preserveClipTimeline = false,
      maxOutputBytes = MAX_TRANSCRIPTION_AUDIO_BYTES,
      videoThreads = DEFAULT_VIDEO_ENCODER_THREADS,
      videoCodec = 'h264',
      audioCodec = 'aac',
      inputVideoCodec = '',
      inputAudioCodec = '',
      inputContainer = '',
      onLog,
      onProgress,
      onStatus,
      onCleanup,
    } = options || {};
    if (!(input instanceof Blob)) {
      throw new MediaProcessorError('invalid_input', 'Selecciona un archivo multimedia válido.');
    }
    if (audioInput !== null && !(audioInput instanceof Blob)) {
      throw new MediaProcessorError('invalid_input', 'La pista de audio adicional no es válida.');
    }
    const transcriptionAudio = operation === EXPORT_OPERATIONS.PREPARE_TRANSCRIPTION_AUDIO;
    const totalInputBytes = transcriptionAudio && audioInput ? audioInput.size : input.size + (audioInput?.size || 0);
    if (input.size <= 0 || (audioInput && audioInput.size <= 0) || totalInputBytes > MAX_INPUT_BYTES) {
      throw new MediaProcessorError('input_too_large', 'El procesamiento en navegador admite archivos de hasta 2 GB.');
    }
    const inputCompatibility = evaluateClientMediaInput({
      videoCodec: transcriptionAudio ? 'none' : inputVideoCodec,
      audioCodec: inputAudioCodec,
      container: inputContainer || extensionOf(input.name),
    });
    if (!inputCompatibility.processable) {
      throw new MediaProcessorError(inputCompatibility.code, inputCompatibility.message);
    }
    if (this.abortController) {
      throw new MediaProcessorError('busy', 'Ya hay una operación multimedia en curso.');
    }
    if (this.cleanupPromise) {
      onStatus?.({ phase: 'waiting-cleanup', message: 'Terminando la limpieza de la prueba anterior…' });
      await this.cleanupPromise;
    }
    if (this.abortController) {
      throw new MediaProcessorError('busy', 'Ya hay una operación multimedia en curso.');
    }

    const totalDuration = seconds(options.duration, 0);
    const start = clamp(seconds(options.start, 0), 0, totalDuration || Number.MAX_SAFE_INTEGER);
    const end = clamp(seconds(options.end, totalDuration), start, totalDuration || Number.MAX_SAFE_INTEGER);
    if (operation !== PREVIEW_MUX_OPERATION && !(end > start)) {
      throw new MediaProcessorError('invalid_range', 'El final debe ser posterior al inicio.');
    }
    const selectedDuration = operation === PREVIEW_MUX_OPERATION
      ? totalDuration
      : end - start;
    const audioOutputLimit = Math.min(MAX_TRANSCRIPTION_AUDIO_BYTES, Math.max(1, seconds(maxOutputBytes, MAX_TRANSCRIPTION_AUDIO_BYTES)));
    if (transcriptionAudio && selectedDuration * 6000 + 4096 > audioOutputLimit) {
      throw new MediaProcessorError('transcription_audio_too_large', 'El audio del fragmento supera el límite de transcripción. Selecciona un rango más corto.');
    }
    const output = outputDetails(operation, input, requestedFormat, videoCodec, audioCodec);
    const outputName = `${safeStem(input.name)}-mediaflow.${output.extension}`;
    const mountPoint = '/mediaflow-input';
    const fontMountPoint = '/mediaflow-fonts';
    const inputName = `input.${extensionOf(input.name, 'bin')}`;
    const inputPath = `${mountPoint}/${inputName}`;
    const audioInputName = audioInput ? `audio.${extensionOf(audioInput.name, 'm4a')}` : '';
    const audioInputPath = audioInput ? `${mountPoint}/${audioInputName}` : '';
    const outputPath = `/mediaflow-output.${output.extension}`;
    const subtitleFormat = String(subtitleASS).trim() ? 'ass' : 'srt';
    const subtitlePath = `${mountPoint}/subtitles.${subtitleFormat}`;
    const usesVideoEncoder = [EXPORT_OPERATIONS.EXACT_CUT, 'h264-sample', EXPORT_OPERATIONS.VIDEO_TRANSCODE, EXPORT_OPERATIONS.BURN_SUBTITLES].includes(operation);
    const usesAudioEncoder = usesVideoEncoder || [EXPORT_OPERATIONS.AUDIO_CONVERT, EXPORT_OPERATIONS.PREPARE_TRANSCRIPTION_AUDIO, 'audio-mp3', 'audio-m4a', 'audio-opus'].includes(operation);
    const selectedVideoCodec = usesVideoEncoder ? codecConfig(VIDEO_CODECS, operation === EXPORT_OPERATIONS.BURN_SUBTITLES ? 'h264' : videoCodec, 'h264', 'vídeo').key : null;
    const fixedAudioCodec = {
      'audio-mp3': 'mp3',
      'audio-m4a': 'aac',
      'audio-opus': 'opus',
      [EXPORT_OPERATIONS.PREPARE_TRANSCRIPTION_AUDIO]: 'mp3',
      [EXPORT_OPERATIONS.BURN_SUBTITLES]: 'aac',
    }[operation];
    const selectedAudioCodec = usesAudioEncoder
      ? codecConfig(AUDIO_CODECS, fixedAudioCodec || audioCodec, operation === EXPORT_OPERATIONS.AUDIO_CONVERT ? 'mp3' : 'aac', 'audio').key
      : null;
    const encoderThreads = clamp(
      Math.round(seconds(videoThreads, DEFAULT_VIDEO_ENCODER_THREADS)),
      1,
      MAX_VIDEO_ENCODER_THREADS
    );

    this.abortController = new AbortController();
    this.operationDuration = selectedDuration;
    this.operationProgress = onProgress;
    const metrics = {
      operation,
      inputBytes: totalInputBytes,
      outputBytes: 0,
      selectedDurationSeconds: selectedDuration,
      mode: null,
      videoThreads: usesVideoEncoder ? encoderThreads : null,
      videoCodec: selectedVideoCodec,
      audioCodec: selectedAudioCodec,
      loadMs: 0,
      prepareMs: 0,
      processMs: 0,
      outputReadMs: 0,
      blobMs: 0,
      frontendOverheadMs: 0,
      totalMs: 0,
      realtimeFactor: null,
      jsHeapPeakBytes: null,
      measuredMemoryBytes: null,
      startedAt: new Date().toISOString(),
    };
    const totalStartedAt = performance.now();
    let heapTimer = 0;
    let heapPeak = performance.memory?.usedJSHeapSize || 0;
    let inputMounted = false;
    let fontsMounted = false;
    const logSink = createLimitedFFmpegLogger(onLog);
    const reportProgress = createProgressReporter(onProgress);

    this.logCallback = ({ message }) => {
      logSink.write(message);
      const processed = parseProcessedSeconds(message);
      if (processed !== null && selectedDuration > 0) {
        reportProgress({ phase: 'processing', progress: clamp(processed / selectedDuration, 0, 0.99), processedSeconds: processed });
      }
    };
    this.progressCallback = ({ progress, time }) => {
      if (!Number.isFinite(progress)) return;
      reportProgress({ phase: 'processing', progress: clamp(progress, 0, 0.99), processedMicroseconds: time });
    };

    try {
      const loaded = await this.load({ mode, onStatus, signal: this.abortController.signal });
      metrics.mode = loaded.mode;
      if (usesVideoEncoder && loaded.mode === 'single') metrics.videoThreads = 1;
      metrics.loadMs = loaded.loadMs;
      this.ffmpeg.on('log', this.logCallback);
      this.ffmpeg.on('progress', this.progressCallback);
      if (performance.memory) {
        heapTimer = globalThis.setInterval(() => {
          heapPeak = Math.max(heapPeak, performance.memory.usedJSHeapSize || 0);
        }, 200);
      }

      onStatus?.({ phase: 'preparing', message: 'Montando el archivo sin copiarlo al servidor…' });
      const prepareStartedAt = performance.now();
      await this.ffmpeg.createDir(mountPoint).catch(() => {});
      const blobs = transcriptionAudio && audioInput ? [] : [{ name: inputName, data: input }];
      if (audioInput) blobs.push({ name: audioInputName, data: audioInput });
      if (operation === EXPORT_OPERATIONS.BURN_SUBTITLES) {
        const content = subtitleFormat === 'ass' ? String(subtitleASS) : String(subtitleText);
        if (!content.trim()) {
          throw new MediaProcessorError('missing_subtitles', 'Selecciona los subtítulos que quieres quemar.');
        }
        if (subtitleFormat === 'ass' && (!content.includes('[Script Info]') || !content.includes('[Events]'))) {
          throw new MediaProcessorError('invalid_subtitle_render_plan', 'El plan de subtítulos no es un ASS válido.');
        }
        const fontResponse = await fetch(FONT_URL, { signal: this.abortController.signal });
        if (!fontResponse.ok) throw new MediaProcessorError('font_failed', 'No se pudo cargar la fuente de subtítulos.');
        blobs.push({ name: `subtitles.${subtitleFormat}`, data: new Blob([content], { type: subtitleFormat === 'ass' ? 'text/x-ssa' : 'application/x-subrip' }) });
        await this.ffmpeg.createDir(fontMountPoint).catch(() => {});
        await this.ffmpeg.mount('WORKERFS', {
          blobs: [{ name: 'NotoSans.ttf', data: await fontResponse.blob() }],
        }, fontMountPoint);
        fontsMounted = true;
      }
      await this.ffmpeg.mount('WORKERFS', { blobs }, mountPoint);
      inputMounted = true;
      await this.ffmpeg.deleteFile(outputPath).catch(() => {});
      metrics.prepareMs = performance.now() - prepareStartedAt;

      const args = buildMediaOperationArgs({
        operation,
        inputPath,
        audioInputPath,
        outputPath,
        start,
        end,
        subtitlePath,
        subtitleFormat,
        preserveClipTimeline,
        fontsDir: fontMountPoint,
        videoThreads: metrics.videoThreads || encoderThreads,
        videoCodec: selectedVideoCodec || videoCodec,
        audioCodec: selectedAudioCodec || audioCodec,
      });
      onStatus?.({ phase: 'processing', message: 'Procesando en este navegador…', args: [...args] });
      const processStartedAt = performance.now();
      const exitCode = await this.ffmpeg.exec(args, -1, { signal: this.abortController.signal });
      metrics.processMs = performance.now() - processStartedAt;
      logSink.flush();
      if (exitCode !== 0) {
        throw classifyFFmpegFailure(logSink.diagnosticText(), `FFmpeg terminó con código ${exitCode}.`)
          || new MediaProcessorError('ffmpeg_failed', `FFmpeg terminó con código ${exitCode}.`);
      }
      logSink.write('FFmpeg terminó correctamente (código 0).');
      logSink.flush();

      onStatus?.({ phase: 'reading', message: 'Leyendo el archivo resultante de la memoria WASM…' });
      const outputReadStartedAt = performance.now();
      const bytes = await this.ffmpeg.readFile(outputPath, 'binary', { signal: this.abortController.signal });
      metrics.outputReadMs = performance.now() - outputReadStartedAt;
      if (transcriptionAudio && bytes.byteLength > audioOutputLimit) {
        throw new MediaProcessorError('transcription_audio_too_large', 'El audio preparado supera el límite de transcripción. Selecciona un rango más corto.');
      }
      onStatus?.({ phase: 'creating-blob', message: 'Preparando la descarga en el navegador…' });
      const blobStartedAt = performance.now();
      const blob = new Blob([bytes], { type: output.mimeType });
      metrics.blobMs = performance.now() - blobStartedAt;
      metrics.outputBytes = blob.size;
      metrics.totalMs = performance.now() - totalStartedAt;
      metrics.frontendOverheadMs = Math.max(0, metrics.totalMs - metrics.processMs);
      metrics.realtimeFactor = selectedDuration > 0 ? metrics.processMs / 1000 / selectedDuration : null;
      metrics.jsHeapPeakBytes = heapPeak || null;
      reportProgress({ phase: 'done', progress: 1, processedSeconds: selectedDuration });
      onStatus?.({ phase: 'done', message: 'Archivo listo.' });
      return { blob, fileName: outputName, mimeType: output.mimeType, metrics, args };
    } catch (error) {
      logSink.flush();
      if (error?.name === 'AbortError' || this.abortController?.signal.aborted) {
        throw new MediaProcessorError('cancelled', 'La operación se ha cancelado.', error);
      }
      const diagnosed = classifyFFmpegFailure(logSink.diagnosticText(), error);
      if (diagnosed) throw diagnosed;
      if (error instanceof MediaProcessorError) throw error;
      throw new MediaProcessorError('processing_failed', 'No se pudo procesar el archivo en el navegador.', error);
    } finally {
      if (heapTimer) globalThis.clearInterval(heapTimer);
      const ffmpeg = this.ffmpeg;
      if (ffmpeg?.loaded) {
        ffmpeg.off('log', this.logCallback);
        ffmpeg.off('progress', this.progressCallback);
        const cleanupStartedAt = performance.now();
        let cleanupPromise;
        cleanupPromise = (async () => {
          await ffmpeg.deleteFile(outputPath).catch(() => {});
          if (inputMounted) await ffmpeg.unmount(mountPoint).catch(() => {});
          if (fontsMounted) await ffmpeg.unmount(fontMountPoint).catch(() => {});
          await ffmpeg.deleteDir(mountPoint).catch(() => {});
          if (fontsMounted) await ffmpeg.deleteDir(fontMountPoint).catch(() => {});
          onCleanup?.({ cleanupMs: performance.now() - cleanupStartedAt });
        })().finally(() => {
          if (this.cleanupPromise === cleanupPromise) this.cleanupPromise = null;
        });
        this.cleanupPromise = cleanupPromise;
      }
      this.logCallback = null;
      this.progressCallback = null;
      this.operationDuration = 0;
      this.operationProgress = null;
      this.abortController = null;
    }
  }

  cancel() {
    if (!this.abortController) return false;
    this.abortController.abort();
    this.ffmpeg?.terminate();
    this.ffmpeg = null;
    this.mode = null;
    this.loadPromise = null;
    this.cleanupPromise = null;
    return true;
  }

  dispose() {
    this.abortController?.abort();
    this.ffmpeg?.terminate();
    this.ffmpeg = null;
    this.mode = null;
    this.loadPromise = null;
    this.cleanupPromise = null;
    this.abortController = null;
  }
}

export const mediaProcessor = new MediaProcessor();
