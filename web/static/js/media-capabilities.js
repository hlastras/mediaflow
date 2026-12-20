import { EXPORT_OPERATIONS } from './export-contract.js';

export const CLIENT_MEDIA_CAPABILITIES = Object.freeze({
  operations: Object.freeze([
    EXPORT_OPERATIONS.FAST_CUT,
    EXPORT_OPERATIONS.EXACT_CUT,
    EXPORT_OPERATIONS.AUDIO_CONVERT,
    EXPORT_OPERATIONS.VIDEO_TRANSCODE,
    EXPORT_OPERATIONS.BURN_SUBTITLES,
    EXPORT_OPERATIONS.PREPARE_TRANSCRIPTION_AUDIO,
  ]),
  inputVideoCodecs: Object.freeze({
    h264: 'supported',
    h265: 'unverified',
    vp8: 'unverified',
    vp9: 'unverified',
    av1: 'unsupported',
    none: 'supported',
    unknown: 'unverified',
  }),
  inputAudioCodecs: Object.freeze({
    aac: 'supported',
    mp3: 'supported',
    opus: 'supported',
    vorbis: 'supported',
    flac: 'unverified',
    pcm: 'supported',
    none: 'supported',
    unknown: 'unverified',
  }),
  outputVideoCodecs: Object.freeze(['h264', 'h265', 'vp8', 'vp9']),
  outputAudioCodecs: Object.freeze(['aac', 'mp3', 'opus', 'vorbis', 'pcm']),
});

export function normalizeVideoCodec(value) {
  const codec = String(value || '').trim().toLowerCase();
  if (!codec || codec === 'none') return 'none';
  if (codec.startsWith('av01') || codec === 'av1' || codec.startsWith('av1.')) return 'av1';
  if (codec.startsWith('avc1') || codec.startsWith('avc3') || codec === 'h264' || codec === 'avc') return 'h264';
  if (codec.startsWith('hev1') || codec.startsWith('hvc1') || codec === 'h265' || codec === 'hevc') return 'h265';
  if (codec.startsWith('vp09') || codec === 'vp9') return 'vp9';
  if (codec.startsWith('vp08') || codec === 'vp8') return 'vp8';
  return 'unknown';
}
export function normalizeAudioCodec(value) {
  const codec = String(value || '').trim().toLowerCase();
  if (!codec || codec === 'none') return 'none';
  if (codec.startsWith('mp4a') || codec.includes('aac')) return 'aac';
  if (codec.includes('opus')) return 'opus';
  if (codec.includes('vorbis')) return 'vorbis';
  if (codec.includes('mp3')) return 'mp3';
  if (codec.includes('flac')) return 'flac';
  if (codec.startsWith('pcm_')) return 'pcm';
  return 'unknown';
}

export function evaluateClientMediaInput({ videoCodec = '', audioCodec = '', container = '' } = {}) {
  const normalizedVideoCodec = normalizeVideoCodec(videoCodec);
  const normalizedAudioCodec = normalizeAudioCodec(audioCodec);
  const result = {
    videoCodec: normalizedVideoCodec,
    audioCodec: normalizedAudioCodec,
    container: String(container || '').trim().toLowerCase(),
    processable: true,
    code: '',
    message: '',
  };
  if (normalizedVideoCodec === 'av1') {
    result.processable = false;
    result.code = 'unsupported_input_codec';
    result.message = 'El motor del navegador no puede decodificar vídeo AV1. Elige una variante H.264 o procesa en modo servidor.';
  }
  return result;
}
