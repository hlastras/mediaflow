import test from 'node:test';
import assert from 'node:assert/strict';

import {
  CLIENT_MEDIA_CAPABILITIES,
  evaluateClientMediaInput,
  normalizeAudioCodec,
  normalizeVideoCodec,
} from '../../web/static/js/media-capabilities.js';
import { createLimitedFFmpegLogger } from '../../web/static/js/ffmpeg-log.js';

test('normaliza las familias de codecs publicadas por yt-dlp y ffprobe', () => {
  assert.equal(normalizeVideoCodec('av01.0.08M.08'), 'av1');
  assert.equal(normalizeVideoCodec('avc1.640028'), 'h264');
  assert.equal(normalizeVideoCodec('hvc1.1.6.L120'), 'h265');
  assert.equal(normalizeVideoCodec('vp09.00.41.08'), 'vp9');
  assert.equal(normalizeAudioCodec('mp4a.40.2'), 'aac');
  assert.equal(normalizeAudioCodec('opus'), 'opus');
  assert.equal(normalizeAudioCodec('pcm_s16le'), 'pcm');
  assert.ok(CLIENT_MEDIA_CAPABILITIES.outputAudioCodecs.includes('pcm'));
});

test('rechaza AV1 antes de arrancar FFmpeg WASM', () => {
  const result = evaluateClientMediaInput({ videoCodec: 'av01.0.08M.08', audioCodec: 'mp4a.40.2', container: 'mp4' });
  assert.equal(result.processable, false);
  assert.equal(result.code, 'unsupported_input_codec');
  assert.equal(CLIENT_MEDIA_CAPABILITIES.inputVideoCodecs.av1, 'unsupported');
});

test('mantiene codecs desconocidos como no verificados para ampliar la matriz', () => {
  const result = evaluateClientMediaInput({ videoCodec: 'future-codec', audioCodec: 'future-audio' });
  assert.equal(result.processable, true);
  assert.equal(result.videoCodec, 'unknown');
  assert.equal(CLIENT_MEDIA_CAPABILITIES.inputVideoCodecs.unknown, 'unverified');
});

test('agrupa los mensajes repetidos de FFmpeg y omite Aborted() benigno', () => {
  const lines = [];
  const logger = createLimitedFFmpegLogger((line) => lines.push(line), 20);
  logger.write('Missing Sequence Header.');
  logger.write('Last message repeated 1 times');
  logger.write('Last message repeated 2 times');
  logger.write('Last message repeated 67350 times');
  logger.write('Conversion failed!');
  logger.write('Aborted()');
  logger.flush();

  assert.deepEqual(lines, [
    'Missing Sequence Header.',
    'Last message repeated 1 times',
    '↳ Mensaje anterior agrupado: 3 apariciones.',
    'Conversion failed!',
  ]);
  assert.match(logger.diagnosticText(), /Conversion failed!/);
  assert.doesNotMatch(logger.diagnosticText(), /Aborted\(\)/);
});
