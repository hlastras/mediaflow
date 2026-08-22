import assert from 'node:assert/strict';
import test from 'node:test';

import {
  detectCodecSignatures,
  localMediaExtension,
} from '../../web/static/js/local-media-session.js';

const bytes = (value) => new TextEncoder().encode(value);

test('detecta AV1 y AAC en un MP4 mediante sus sample entries', () => {
  assert.deepEqual(detectCodecSignatures([bytes('ftypisom....av01....mp4a')], 'mp4'), {
    videoCodec: 'av1',
    audioCodec: 'aac',
  });
});

test('detecta los códecs habituales de MP4 y WebM', () => {
  assert.deepEqual(detectCodecSignatures([bytes('avc1....mp4a')], 'mp4'), {
    videoCodec: 'h264',
    audioCodec: 'aac',
  });
  assert.deepEqual(detectCodecSignatures([bytes('V_VP9....A_OPUS')], 'webm'), {
    videoCodec: 'vp9',
    audioCodec: 'opus',
  });
});

test('infiere los códecs de audio definidos por la extensión', () => {
  assert.deepEqual(detectCodecSignatures([], 'mp3'), { videoCodec: 'none', audioCodec: 'mp3' });
  assert.deepEqual(detectCodecSignatures([], 'wav'), { videoCodec: 'none', audioCodec: 'pcm' });
  assert.equal(localMediaExtension('Entrevista.Final.M4A'), 'm4a');
});
