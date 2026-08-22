import { evaluateClientMediaInput } from './media-capabilities.js';

const MAX_CLIENT_INPUT_BYTES = 2 * 1024 * 1024 * 1024;
const SIGNATURE_READ_BYTES = 4 * 1024 * 1024;

const VIDEO_SIGNATURES = Object.freeze([
  ['av1', ['av01', 'V_AV1']],
  ['h264', ['avc1', 'avc3']],
  ['h265', ['hvc1', 'hev1']],
  ['vp9', ['vp09', 'V_VP9']],
  ['vp8', ['vp08', 'V_VP8']],
]);

const AUDIO_SIGNATURES = Object.freeze([
  ['aac', ['mp4a']],
  ['opus', ['OpusHead', 'A_OPUS']],
  ['vorbis', ['vorbis', 'A_VORBIS']],
]);

export class LocalMediaInspectionError extends Error {
  constructor(code, message, cause) {
    super(message, cause ? { cause } : undefined);
    this.name = 'LocalMediaInspectionError';
    this.code = code;
  }
}

export function localMediaExtension(name) {
  const match = String(name || '').toLowerCase().match(/\.([a-z0-9]{1,8})$/);
  return match ? match[1] : '';
}

function chunkText(chunk) {
  if (typeof chunk === 'string') return chunk;
  return new TextDecoder('latin1').decode(chunk);
}

function codecFromSignatures(text, signatures) {
  for (const [codec, candidates] of signatures) {
    if (candidates.some((signature) => text.includes(signature))) return codec;
  }
  return 'none';
}

export function detectCodecSignatures(chunks, extension = '') {
  const text = Array.from(chunks || [], chunkText).join('\n');
  let videoCodec = codecFromSignatures(text, VIDEO_SIGNATURES);
  let audioCodec = codecFromSignatures(text, AUDIO_SIGNATURES);
  const container = localMediaExtension(`file.${extension}`) || String(extension || '').toLowerCase();

  if (container === 'mp3') audioCodec = 'mp3';
  if (container === 'wav') audioCodec = 'pcm';
  if (container === 'm4a' && audioCodec === 'none') audioCodec = 'aac';
  return { videoCodec, audioCodec };
}

async function readSignatureChunks(file) {
  const head = new Uint8Array(await file.slice(0, SIGNATURE_READ_BYTES).arrayBuffer());
  if (file.size <= SIGNATURE_READ_BYTES) return [head];
  const tailStart = Math.max(SIGNATURE_READ_BYTES, file.size - SIGNATURE_READ_BYTES);
  const tail = new Uint8Array(await file.slice(tailStart).arrayBuffer());
  return [head, tail];
}

function mimeTypeFor(mediaType, container, declared = '') {
  if (declared) return declared;
  const known = {
    mp4: 'video/mp4',
    webm: mediaType === 'audio' ? 'audio/webm' : 'video/webm',
    mp3: 'audio/mpeg',
    wav: 'audio/wav',
    m4a: 'audio/mp4',
  };
  return known[container] || 'application/octet-stream';
}

function availableOutputs(mediaType, container) {
  if (mediaType !== 'audio') return ['original'];
  return ['original', ...['mp3', 'm4a', 'opus'].filter((output) => output !== container)];
}

function loadElementMetadata(file, likelyAudio) {
  return new Promise((resolve, reject) => {
    const element = document.createElement(likelyAudio ? 'audio' : 'video');
    const objectURL = URL.createObjectURL(file);
    let settled = false;
    const finish = (error) => {
      if (settled) return;
      settled = true;
      const metadata = {
        durationSeconds: Number.isFinite(element.duration) ? element.duration : 0,
        width: element instanceof HTMLVideoElement ? element.videoWidth : 0,
        height: element instanceof HTMLVideoElement ? element.videoHeight : 0,
      };
      element.removeAttribute('src');
      element.load();
      URL.revokeObjectURL(objectURL);
      if (error) reject(error);
      else resolve(metadata);
    };
    element.preload = 'metadata';
    element.addEventListener('loadedmetadata', () => finish(), { once: true });
    element.addEventListener('error', () => finish(new LocalMediaInspectionError(
      'unsupported_browser_playback',
      'El navegador no puede abrir este archivo para editarlo. Prueba el modo servidor o usa MP4 H.264/AAC, WebM, MP3, WAV o M4A.'
    )), { once: true });
    element.src = objectURL;
  });
}

export async function inspectLocalMedia(file) {
  if (!(file instanceof Blob) || !file.name) {
    throw new LocalMediaInspectionError('invalid_input', 'Selecciona un archivo multimedia válido.');
  }
  if (file.size <= 0 || file.size > MAX_CLIENT_INPUT_BYTES) {
    throw new LocalMediaInspectionError('input_too_large', 'El procesamiento en navegador admite archivos de hasta 2 GB.');
  }

  const container = localMediaExtension(file.name);
  const codecs = detectCodecSignatures(await readSignatureChunks(file), container);
  const compatibility = evaluateClientMediaInput({ ...codecs, container });
  if (!compatibility.processable) {
    throw new LocalMediaInspectionError(compatibility.code, compatibility.message);
  }

  const audioExtension = ['mp3', 'wav', 'm4a'].includes(container);
  const declaredAudio = String(file.type || '').startsWith('audio/');
  const metadata = await loadElementMetadata(file, audioExtension || declaredAudio);
  const mediaType = audioExtension || declaredAudio || (codecs.videoCodec === 'none' && metadata.width === 0)
    ? 'audio'
    : 'video';

  return {
    originalName: file.name,
    sizeBytes: file.size,
    durationSeconds: metadata.durationSeconds,
    mediaType,
    container,
    mimeType: mimeTypeFor(mediaType, container, file.type),
    width: mediaType === 'video' ? metadata.width : null,
    height: mediaType === 'video' ? metadata.height : null,
    videoCodec: compatibility.videoCodec,
    audioCodec: compatibility.audioCodec,
    availableOutputs: availableOutputs(mediaType, container),
  };
}

export class LocalMediaSession {
  constructor(file, metadata) {
    this.file = file;
    this.metadata = Object.freeze({ ...metadata, clientLocal: true });
    this.objectURL = URL.createObjectURL(file);
    this.released = false;
  }

  release() {
    if (this.released) return;
    this.released = true;
    URL.revokeObjectURL(this.objectURL);
    this.objectURL = '';
    this.file = null;
  }
}

export async function createLocalMediaSession(file) {
  return new LocalMediaSession(file, await inspectLocalMedia(file));
}
