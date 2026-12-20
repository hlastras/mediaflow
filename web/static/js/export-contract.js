import { normalizeSpeakerNames } from './subtitle-contract.js';

export const EXPORT_CONTRACT_VERSION = 2;

export const EXPORT_ENGINES = Object.freeze({
  CLIENT: 'client',
  SERVER: 'server',
});

export const EXPORT_OPERATIONS = Object.freeze({
  FAST_CUT: 'fast-cut',
  EXACT_CUT: 'exact-cut',
  AUDIO_CONVERT: 'audio-convert',
  VIDEO_TRANSCODE: 'video-transcode',
  BURN_SUBTITLES: 'burn-subtitles',
  PREPARE_TRANSCRIPTION_AUDIO: 'prepare-transcription-audio',
});

export const EXPORT_PRECISIONS = Object.freeze({
  FAST: 'fast',
  PRECISE: 'precise',
});

export class ExportContractError extends Error {
  constructor(code, message, status = 0) {
    super(message);
    this.name = 'ExportContractError';
    this.code = code || 'export_failed';
    this.status = Number(status) || 0;
  }
}

function finite(value, fallback = 0) {
  const number = Number(value);
  return Number.isFinite(number) ? number : fallback;
}

export function normalizeExportPrecision(value) {
  return value === EXPORT_PRECISIONS.PRECISE
    ? EXPORT_PRECISIONS.PRECISE
    : EXPORT_PRECISIONS.FAST;
}

export function normalizeSubtitleSelection(value) {
  if (value == null) return Object.freeze({ delivery: 'none', tracks: Object.freeze([]), showSpeakerLabels: false });
  const delivery = String(value.delivery || 'none');
  if (!['none', 'sidecar', 'burn'].includes(delivery) || !Array.isArray(value.tracks || [])) {
    throw new ExportContractError('invalid_subtitle_selection', 'La selección de subtítulos no es válida.');
  }
  const rawTracks = value.tracks || [];
  if ((delivery === 'none' && rawTracks.length !== 0) || (delivery !== 'none' && (rawTracks.length < 1 || rawTracks.length > 2))) {
    throw new ExportContractError('invalid_subtitle_selection', 'Selecciona una o dos pistas de subtítulos.');
  }
  const ids = new Set();
  const positions = new Set();
  const tracks = rawTracks.map((track) => {
    const subtitleId = String(track?.subtitleId || '').trim();
    const revision = Number(track?.revision);
    const position = String(track?.position || 'bottom');
    if (!subtitleId || !Number.isSafeInteger(revision) || revision < 1 || !['top', 'bottom'].includes(position) || ids.has(subtitleId)) {
      throw new ExportContractError('invalid_subtitle_selection', 'La pista de subtítulos no es válida.');
    }
    if (delivery === 'burn' && positions.has(position)) {
      throw new ExportContractError('subtitle_position_conflict', 'Coloca cada idioma en una posición distinta.');
    }
    ids.add(subtitleId);
    positions.add(position);
    return Object.freeze({ subtitleId, revision, position });
  });
  let speakerNames;
  try { speakerNames = normalizeSpeakerNames(value.speakerNames); }
  catch (error) { throw new ExportContractError('invalid_speaker_names', error.message); }
  return Object.freeze({
    delivery, tracks: Object.freeze(tracks), showSpeakerLabels: value.showSpeakerLabels === true,
    ...(Object.keys(speakerNames).length ? { speakerNames } : {}),
  });
}

export function createExportRequest(options = {}) {
  const engine = options.engine === EXPORT_ENGINES.CLIENT ? EXPORT_ENGINES.CLIENT : EXPORT_ENGINES.SERVER;
  const mediaType = options.mediaType === 'audio' ? 'audio' : 'video';
  const sourceKind = ['local', 'remote', 'staged'].includes(options.sourceKind)
    ? options.sourceKind
    : 'staged';
  const sourceRef = String(options.sourceRef || '').trim();
  const outputID = String(options.outputID || (mediaType === 'audio' ? 'original' : 'original')).trim();
  const outputFormat = String(options.outputFormat || '').trim().toLowerCase();
  const start = finite(options.start, -1);
  const end = finite(options.end, -1);
  const duration = Math.max(0, finite(options.duration));
  const subtitles = normalizeSubtitleSelection(options.subtitles);

  if (!sourceRef) throw new ExportContractError('media_required', 'Selecciona un medio para exportar.');
  if (start < 0 || end <= start) throw new ExportContractError('invalid_range', 'El rango de corte no es válido.');
  if (!outputID) throw new ExportContractError('unsupported_output', 'Selecciona un formato de salida.');
  if (mediaType === 'audio' && subtitles.delivery === 'burn') {
    throw new ExportContractError('subtitles_require_video', 'Los subtítulos solo se pueden quemar en vídeo.');
  }

  const needsPrecise = subtitles.delivery === 'burn' || (subtitles.delivery === 'sidecar' && mediaType === 'video' && (start > 0 || duration <= 0 || end < duration));
  const subtitleSource = options.subtitleSource ? Object.freeze({
    kind: String(options.subtitleSource.kind || ''),
    ref: String(options.subtitleSource.ref || ''),
    audioTrackKey: String(options.subtitleSource.audioTrackKey || ''),
  }) : null;

  return Object.freeze({
    version: EXPORT_CONTRACT_VERSION,
    engine,
    mediaType,
    sourceKind,
    sourceRef,
    outputID: subtitles.delivery === 'burn' ? 'mp4-compatible' : outputID,
    outputFormat: subtitles.delivery === 'burn' ? 'mp4' : outputFormat,
    start,
    end,
    duration,
    precision: mediaType === 'audio' ? EXPORT_PRECISIONS.FAST : (needsPrecise ? EXPORT_PRECISIONS.PRECISE : normalizeExportPrecision(options.precision)),
    subtitles,
    ...(subtitleSource ? { subtitleSource } : {}),
    ...(options.subtitleRangeKey ? { subtitleRangeKey: String(options.subtitleRangeKey) } : {}),
  });
}

export function serverTrimFields(request) {
  if (!request || ![1, EXPORT_CONTRACT_VERSION].includes(request.version)) {
    throw new ExportContractError('invalid_export_request', 'La solicitud de exportación no es válida.');
  }
  if (request.engine !== EXPORT_ENGINES.SERVER) {
    throw new ExportContractError('wrong_processing_engine', 'Esta exportación no pertenece al motor del servidor.');
  }
  const fields = {
    start: request.start.toFixed(3),
    end: request.end.toFixed(3),
    precision: request.precision,
  };
  const subtitles = normalizeSubtitleSelection(request.subtitles);
  if (subtitles.delivery !== 'none') {
    fields.subtitles = JSON.stringify(subtitles);
    if (request.subtitleSource) fields.source = JSON.stringify(request.subtitleSource);
    if (request.subtitleRangeKey) fields.range_key = request.subtitleRangeKey;
  }
  if (request.sourceKind === 'local') {
    fields.media_id = request.sourceRef;
    fields.output = request.outputID;
  } else {
    fields.media = request.sourceRef;
    fields.container = request.outputFormat || (request.mediaType === 'audio' ? 'mp3' : 'mp4');
  }
  return fields;
}

export function apiErrorFromPayload(payload, fallback = 'No se pudo completar la operación.', status = 0) {
  if (payload && typeof payload === 'object') {
    return new ExportContractError(
      String(payload.code || 'export_failed'),
      String(payload.message || fallback),
      status,
    );
  }
  const text = String(payload || '').trim();
  return new ExportContractError('export_failed', text || fallback, status);
}

export async function readAPIError(response, fallback = 'No se pudo completar la operación.') {
  const contentType = response?.headers?.get?.('Content-Type') || '';
  if (contentType.includes('application/json')) {
    try {
      return apiErrorFromPayload(await response.json(), fallback, response.status);
    } catch (_) {
      return apiErrorFromPayload(null, fallback, response?.status);
    }
  }
  try {
    return apiErrorFromPayload(await response.text(), fallback, response?.status);
  } catch (_) {
    return apiErrorFromPayload(null, fallback, response?.status);
  }
}
