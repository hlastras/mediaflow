import {
  normalizeAudioCodec,
  normalizeVideoCodec,
} from './media-capabilities.js';
import {
  EXPORT_OPERATIONS,
  EXPORT_PRECISIONS,
  normalizeSubtitleSelection,
} from './export-contract.js';

const MIB = 1024 ** 2;
const GIB = 1024 ** 3;

const AUDIO_BITRATES = Object.freeze({
  mp3: 192_000,
  m4a: 160_000,
  opus: 128_000,
  wav: 1_536_000,
});

const DEVICE_PROFILES = Object.freeze({
  constrained: Object.freeze({
    label: 'Dispositivo limitado',
    memoryBudgetBytes: 768 * MIB,
    limits: Object.freeze({
      copy: Object.freeze({ maxInputBytes: 512 * MIB, maxDurationSeconds: 4 * 3600 }),
      audio: Object.freeze({ maxInputBytes: 384 * MIB, maxDurationSeconds: 2 * 3600 }),
      video: Object.freeze({ maxInputBytes: 256 * MIB, maxDurationSeconds: 20 * 60 }),
    }),
    speed: Object.freeze({ copy: 100, audio: 24, video: 0.28 }),
  }),
  standard: Object.freeze({
    label: 'Dispositivo estándar',
    memoryBudgetBytes: 2560 * MIB,
    limits: Object.freeze({
      copy: Object.freeze({ maxInputBytes: 1280 * MIB, maxDurationSeconds: 8 * 3600 }),
      audio: Object.freeze({ maxInputBytes: 768 * MIB, maxDurationSeconds: 4 * 3600 }),
      video: Object.freeze({ maxInputBytes: 600 * MIB, maxDurationSeconds: 60 * 60 }),
    }),
    speed: Object.freeze({ copy: 180, audio: 45, video: 0.65 }),
  }),
  capable: Object.freeze({
    label: 'Dispositivo de alta capacidad',
    memoryBudgetBytes: 6 * GIB,
    limits: Object.freeze({
      copy: Object.freeze({ maxInputBytes: 1792 * MIB, maxDurationSeconds: 12 * 3600 }),
      audio: Object.freeze({ maxInputBytes: 1280 * MIB, maxDurationSeconds: 8 * 3600 }),
      video: Object.freeze({ maxInputBytes: 1280 * MIB, maxDurationSeconds: 2 * 3600 }),
    }),
    speed: Object.freeze({ copy: 260, audio: 75, video: 1.1 }),
  }),
});

function finite(value, fallback = 0) {
  const number = Number(value);
  return Number.isFinite(number) && number >= 0 ? number : fallback;
}

function normalizeFormat(value) {
  const format = String(value || '').trim().toLowerCase();
  if (format === 'aac') return 'm4a';
  if (format === 'mp4-compatible') return 'mp4';
  return format || 'mp4';
}

function audioCodecForFormat(format) {
  return { mp3: 'mp3', m4a: 'aac', opus: 'opus', wav: 'pcm', webm: 'opus' }[normalizeFormat(format)] || 'aac';
}

function videoBitrate(width, height) {
  const pixels = finite(width) * finite(height);
  if (pixels >= 3840 * 2160) return 14_000_000;
  if (pixels >= 2560 * 1440) return 8_000_000;
  if (pixels >= 1920 * 1080) return 5_000_000;
  if (pixels >= 1280 * 720) return 2_500_000;
  if (pixels >= 854 * 480) return 1_200_000;
  return 750_000;
}

function estimateOutputBytes({ category, inputBytes, estimatedOutputBytes, totalDuration, selectedDuration, format, width, height }) {
  const ratio = totalDuration > 0 ? Math.min(1, selectedDuration / totalDuration) : 1;
  if (category === 'copy') {
    return Math.max(1, Math.round((estimatedOutputBytes || inputBytes) * ratio));
  }
  if (category === 'audio') {
    return Math.max(1, Math.round((AUDIO_BITRATES[normalizeFormat(format)] || AUDIO_BITRATES.opus) * selectedDuration / 8));
  }
  return Math.max(1, Math.round((videoBitrate(width, height) + AUDIO_BITRATES.m4a) * selectedDuration / 8));
}

function estimateMemoryBytes(category, inputBytes, outputBytes) {
  const coreReserve = category === 'video' ? 512 * MIB : 256 * MIB;
  const inputWorkingSet = Math.min(inputBytes, category === 'copy' ? 384 * MIB : 768 * MIB);
  return Math.round(coreReserve + inputWorkingSet + outputBytes * 2.2);
}

export function detectClientDeviceCapabilities(scope = globalThis) {
  const navigatorObject = scope?.navigator || {};
  return {
    hardwareConcurrency: Math.max(1, Math.round(finite(navigatorObject.hardwareConcurrency, 1))),
    deviceMemoryGB: finite(navigatorObject.deviceMemory, 0) || null,
    multiThread: scope?.crossOriginIsolated === true && typeof scope?.SharedArrayBuffer !== 'undefined' && finite(navigatorObject.hardwareConcurrency, 1) > 1,
  };
}

export function classifyClientDevice(capabilities = {}) {
  const threads = Math.max(1, Math.round(finite(capabilities.hardwareConcurrency, 1)));
  const memory = finite(capabilities.deviceMemoryGB, 0);
  let key = 'standard';
  if (threads <= 2 || (memory > 0 && memory < 4)) key = 'constrained';
  else if (threads >= 8 && (memory === 0 || memory >= 8)) key = 'capable';
  return { key, ...DEVICE_PROFILES[key], hardwareConcurrency: threads, deviceMemoryGB: memory || null };
}

export function formatEstimateBytes(bytes) {
  const value = finite(bytes);
  if (!value) return '—';
  if (value >= GIB) return `${(value / GIB).toFixed(1)} GiB`;
  if (value >= MIB) return `${(value / MIB).toFixed(value >= 100 * MIB ? 0 : 1)} MiB`;
  return `${Math.max(1, Math.round(value / 1024))} KiB`;
}

export function formatEstimateDuration(seconds) {
  const value = Math.max(1, Math.round(finite(seconds, 1)));
  if (value < 60) return `≈ ${value} s`;
  if (value < 3600) return `≈ ${Math.ceil(value / 60)} min`;
  const hours = value / 3600;
  return `≈ ${hours < 10 ? hours.toFixed(1) : Math.ceil(hours)} h`;
}

export function createClientExportPlan(options = {}) {
  const mediaType = options.mediaType === 'audio' ? 'audio' : 'video';
  const subtitles = normalizeSubtitleSelection(options.subtitles);
  const requestedPrecision = options.precision === EXPORT_PRECISIONS.PRECISE
    ? EXPORT_PRECISIONS.PRECISE
    : EXPORT_PRECISIONS.FAST;
  const inputVideoCodec = normalizeVideoCodec(options.inputVideoCodec);
  const inputAudioCodec = normalizeAudioCodec(options.inputAudioCodec);
  const inputContainer = normalizeFormat(options.inputContainer || '');
  const requestedTarget = String(options.targetFormat || (mediaType === 'audio' ? 'mp3' : 'mp4')).toLowerCase();
  const targetFormat = normalizeFormat(requestedTarget === 'original' ? inputContainer : requestedTarget);
  const inputBytes = finite(options.inputBytes);
  const totalDuration = finite(options.duration);
  const selectedDuration = finite(options.selectedDuration, totalDuration) || totalDuration;
  const capabilities = options.capabilities || detectClientDeviceCapabilities();
  const profile = classifyClientDevice(capabilities);
  const targetAudioCodec = audioCodecForFormat(targetFormat);
  const sourceIsCompatibleMP4 = inputVideoCodec === 'h264' && ['aac', 'none'].includes(inputAudioCodec);
  const originalOutput = requestedTarget === 'original';

  let operation = EXPORT_OPERATIONS.FAST_CUT;
  let category = 'copy';
  let precision = requestedPrecision;
  let fastAvailable = true;
  let forcedPrecise = false;
  let warning = '';

  const sidecarNeedsPrecise = subtitles.delivery === 'sidecar' && mediaType === 'video'
    && (totalDuration <= 0 || Math.round(selectedDuration * 1000) !== Math.round(totalDuration * 1000));
  if (subtitles.delivery === 'burn' && mediaType === 'video') {
    operation = EXPORT_OPERATIONS.BURN_SUBTITLES;
    category = 'video';
    precision = EXPORT_PRECISIONS.PRECISE;
    fastAvailable = false;
    forcedPrecise = requestedPrecision !== EXPORT_PRECISIONS.PRECISE;
    warning = 'El quemado de subtítulos recodifica a MP4 H.264/AAC para mantener la sincronía del fragmento.';
  } else if (sidecarNeedsPrecise) {
    operation = sourceIsCompatibleMP4 ? EXPORT_OPERATIONS.EXACT_CUT : EXPORT_OPERATIONS.VIDEO_TRANSCODE;
    category = 'video';
    precision = EXPORT_PRECISIONS.PRECISE;
    fastAvailable = false;
    forcedPrecise = requestedPrecision !== EXPORT_PRECISIONS.PRECISE;
    warning = 'Los subtítulos del fragmento requieren un corte preciso a MP4 H.264/AAC para mantener la sincronía.';
  } else if (mediaType === 'audio') {
    precision = EXPORT_PRECISIONS.FAST;
    // Stream copy can only end on encoded packet boundaries. Decode and encode
    // audio even when preserving its format so millisecond cuts remain exact.
    operation = EXPORT_OPERATIONS.AUDIO_CONVERT;
    category = 'audio';
    warning = originalOutput
      ? `El audio conservará el formato ${targetFormat.toUpperCase()} y se procesará para respetar exactamente el rango.`
      : `El audio se convertirá a ${targetFormat.toUpperCase()} y se recortará con precisión; no se recodificará vídeo.`;
  } else if (originalOutput && requestedPrecision === EXPORT_PRECISIONS.FAST) {
    operation = EXPORT_OPERATIONS.FAST_CUT;
  } else {
    fastAvailable = sourceIsCompatibleMP4;
    if (requestedPrecision === EXPORT_PRECISIONS.FAST && sourceIsCompatibleMP4) {
      operation = EXPORT_OPERATIONS.FAST_CUT;
    } else {
      precision = EXPORT_PRECISIONS.PRECISE;
      forcedPrecise = requestedPrecision === EXPORT_PRECISIONS.FAST && !sourceIsCompatibleMP4;
      operation = sourceIsCompatibleMP4 ? EXPORT_OPERATIONS.EXACT_CUT : EXPORT_OPERATIONS.VIDEO_TRANSCODE;
      category = 'video';
      warning = forcedPrecise
        ? 'La fuente no es MP4 H.264/AAC compatible: se recodificará para evitar un archivo que falle en otros dispositivos.'
        : 'El modo preciso recodifica a MP4 H.264/AAC y puede tardar bastante más.';
    }
  }

  const outputBytes = estimateOutputBytes({
    category,
    inputBytes,
    estimatedOutputBytes: finite(options.estimatedOutputBytes),
    totalDuration,
    selectedDuration,
    format: targetFormat,
    width: options.width,
    height: options.height,
  });
  const memoryBytes = estimateMemoryBytes(category, inputBytes, outputBytes);
  const limit = profile.limits[category];
  const reasons = [];
  if (mediaType === 'audio' && subtitles.delivery === 'burn') {
    reasons.push('Los subtítulos solo se pueden quemar en vídeo. Descárgalos como SRT junto al audio.');
  }
  if (inputVideoCodec === 'av1') reasons.push('Este núcleo no puede decodificar vídeo AV1.');
  if (inputBytes > 0 && inputBytes > limit.maxInputBytes) {
    reasons.push(`El origen supera el límite recomendado de ${formatEstimateBytes(limit.maxInputBytes)} para esta operación.`);
  }
  if (selectedDuration > limit.maxDurationSeconds) {
    reasons.push(`El fragmento supera el límite recomendado de ${formatEstimateDuration(limit.maxDurationSeconds).replace('≈ ', '')}.`);
  }
  if (memoryBytes > profile.memoryBudgetBytes) {
    reasons.push(`La memoria estimada supera el presupuesto seguro de ${formatEstimateBytes(profile.memoryBudgetBytes)}.`);
  }

  const speed = profile.speed[category];
  const estimatedSeconds = category === 'video'
    ? selectedDuration / speed
    : Math.max(1, selectedDuration / speed);
  const engineMode = category === 'video' && capabilities.multiThread ? 'multi' : 'single';
  const videoThreads = engineMode === 'multi'
    ? Math.max(1, Math.min(3, profile.hardwareConcurrency - 1 || 1))
    : 1;

  return {
    mediaType,
    subtitles,
    operation,
    category,
    precision,
    requestedPrecision,
    fastAvailable,
    forcedPrecise,
    preserveClipTimeline: subtitles.delivery !== 'none' && category === 'video',
    requestedFormat: mediaType === 'video' && category === 'video' ? 'mp4' : targetFormat,
    videoCodec: 'h264',
    audioCodec: mediaType === 'audio' ? targetAudioCodec : 'aac',
    engineMode,
    videoThreads,
    profileKey: profile.key,
    profileLabel: profile.label,
    estimatedSeconds,
    estimatedOutputBytes: outputBytes,
    estimatedMemoryBytes: memoryBytes,
    blocked: reasons.length > 0,
    reasons,
    warning,
  };
}
