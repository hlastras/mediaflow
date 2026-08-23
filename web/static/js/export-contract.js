export const EXPORT_CONTRACT_VERSION = 1;

export const EXPORT_ENGINES = Object.freeze({
  CLIENT: 'client',
  SERVER: 'server',
});

export const EXPORT_OPERATIONS = Object.freeze({
  FAST_CUT: 'fast-cut',
  EXACT_CUT: 'exact-cut',
  AUDIO_CONVERT: 'audio-convert',
  VIDEO_TRANSCODE: 'video-transcode',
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

  if (!sourceRef) throw new ExportContractError('media_required', 'Selecciona un medio para exportar.');
  if (start < 0 || end <= start) throw new ExportContractError('invalid_range', 'El rango de corte no es válido.');
  if (!outputID) throw new ExportContractError('unsupported_output', 'Selecciona un formato de salida.');

  return Object.freeze({
    version: EXPORT_CONTRACT_VERSION,
    engine,
    mediaType,
    sourceKind,
    sourceRef,
    outputID,
    outputFormat,
    start,
    end,
    duration,
    precision: mediaType === 'audio' ? EXPORT_PRECISIONS.FAST : normalizeExportPrecision(options.precision),
  });
}

export function serverTrimFields(request) {
  if (!request || request.version !== EXPORT_CONTRACT_VERSION) {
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
