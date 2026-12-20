import assert from 'node:assert/strict';
import test from 'node:test';

import {
  classifyClientDevice,
  createClientExportPlan,
} from '../../web/static/js/client-export-policy.js';

const capable = {
  hardwareConcurrency: 10,
  deviceMemoryGB: 16,
  multiThread: true,
};

test('el recorte rápido conserva streams H.264/AAC compatibles', () => {
  const plan = createClientExportPlan({
    mediaType: 'video',
    inputVideoCodec: 'avc1.640028',
    inputAudioCodec: 'mp4a.40.2',
    inputContainer: 'mp4',
    targetFormat: 'mp4',
    precision: 'fast',
    inputBytes: 60 * 1024 ** 2,
    estimatedOutputBytes: 60 * 1024 ** 2,
    duration: 180,
    selectedDuration: 30,
    width: 1920,
    height: 1080,
    capabilities: capable,
  });

  assert.equal(plan.operation, 'fast-cut');
  assert.equal(plan.category, 'copy');
  assert.equal(plan.precision, 'fast');
  assert.equal(plan.blocked, false);
  assert.equal(plan.engineMode, 'single');
});

test('el modo preciso recodifica vídeo a MP4 H.264/AAC con un máximo de tres hilos', () => {
  const plan = createClientExportPlan({
    mediaType: 'video',
    inputVideoCodec: 'h264',
    inputAudioCodec: 'aac',
    inputContainer: 'mp4',
    targetFormat: 'mp4',
    precision: 'precise',
    inputBytes: 60 * 1024 ** 2,
    duration: 180,
    selectedDuration: 30,
    width: 1920,
    height: 1080,
    capabilities: capable,
  });

  assert.equal(plan.operation, 'exact-cut');
  assert.equal(plan.requestedFormat, 'mp4');
  assert.equal(plan.videoCodec, 'h264');
  assert.equal(plan.audioCodec, 'aac');
  assert.equal(plan.engineMode, 'multi');
  assert.equal(plan.videoThreads, 3);
});

test('una fuente VP9 fuerza la conversión compatible aunque se solicite rápido', () => {
  const plan = createClientExportPlan({
    mediaType: 'video',
    inputVideoCodec: 'vp09.00.41.08',
    inputAudioCodec: 'opus',
    inputContainer: 'webm',
    targetFormat: 'mp4',
    precision: 'fast',
    inputBytes: 80 * 1024 ** 2,
    duration: 300,
    selectedDuration: 60,
    capabilities: capable,
  });

  assert.equal(plan.operation, 'video-transcode');
  assert.equal(plan.fastAvailable, false);
  assert.equal(plan.forcedPrecise, true);
  assert.equal(plan.precision, 'precise');
});

test('audio siempre se procesa para respetar límites exactos', () => {
  const copied = createClientExportPlan({
    mediaType: 'audio',
    inputAudioCodec: 'aac',
    inputContainer: 'm4a',
    targetFormat: 'm4a',
    inputBytes: 8 * 1024 ** 2,
    duration: 240,
    selectedDuration: 60,
    capabilities: capable,
  });
  const converted = createClientExportPlan({
    mediaType: 'audio',
    inputAudioCodec: 'aac',
    inputContainer: 'm4a',
    targetFormat: 'mp3',
    inputBytes: 8 * 1024 ** 2,
    duration: 240,
    selectedDuration: 60,
    capabilities: capable,
  });
  const originalWAV = createClientExportPlan({
    mediaType: 'audio',
    inputAudioCodec: 'pcm_s16le',
    inputContainer: 'wav',
    targetFormat: 'original',
    inputBytes: 20 * 1024 ** 2,
    duration: 60,
    selectedDuration: 30,
    capabilities: capable,
  });

  assert.equal(copied.operation, 'audio-convert');
  assert.equal(copied.category, 'audio');
  assert.equal(converted.operation, 'audio-convert');
  assert.equal(converted.audioCodec, 'mp3');
  assert.equal(originalWAV.operation, 'audio-convert');
  assert.equal(originalWAV.audioCodec, 'pcm');
  assert.equal(originalWAV.requestedFormat, 'wav');
});

test('las reglas de capacidad bloquean una recodificación excesiva para un dispositivo limitado', () => {
  const profile = classifyClientDevice({ hardwareConcurrency: 2, deviceMemoryGB: 2, multiThread: false });
  const plan = createClientExportPlan({
    mediaType: 'video',
    inputVideoCodec: 'h264',
    inputAudioCodec: 'aac',
    inputContainer: 'mp4',
    targetFormat: 'mp4',
    precision: 'precise',
    inputBytes: 700 * 1024 ** 2,
    duration: 3600,
    selectedDuration: 3600,
    width: 1920,
    height: 1080,
    capabilities: { hardwareConcurrency: 2, deviceMemoryGB: 2, multiThread: false },
  });

  assert.equal(profile.key, 'constrained');
  assert.equal(plan.blocked, true);
  assert.ok(plan.reasons.length >= 2);
});

const subtitleTracks = [{ subtitleId: 'sub_original', revision: 1, position: 'bottom' }];

test('quemar uno o dos idiomas requiere recodificación MP4 y respeta el presupuesto de vídeo', () => {
  const base = { mediaType: 'video', inputVideoCodec: 'h264', inputAudioCodec: 'aac', inputContainer: 'mp4', targetFormat: 'original', precision: 'fast', inputBytes: 60 * 1024 ** 2, duration: 180, selectedDuration: 30, capabilities: capable };
  const plan = createClientExportPlan({ ...base, subtitles: { delivery: 'burn', tracks: [...subtitleTracks, { subtitleId: 'sub_translation', revision: 1, position: 'top' }] } });
  assert.equal(plan.operation, 'burn-subtitles');
  assert.equal(plan.category, 'video');
  assert.equal(plan.precision, 'precise');
  assert.equal(plan.fastAvailable, false);
  assert.equal(plan.requestedFormat, 'mp4');
  assert.equal(plan.videoThreads, 3);
  const tooLarge = createClientExportPlan({ ...base, inputBytes: 2 * 1024 ** 3, subtitles: { delivery: 'burn', tracks: subtitleTracks } });
  assert.equal(tooLarge.blocked, true);
});

test('SRT separado permite copia del medio completo y exige precisión en un fragmento', () => {
  const base = { mediaType: 'video', inputVideoCodec: 'h264', inputAudioCodec: 'aac', inputContainer: 'mp4', targetFormat: 'original', precision: 'fast', duration: 60, capabilities: capable, subtitles: { delivery: 'sidecar', tracks: subtitleTracks } };
  assert.equal(createClientExportPlan({ ...base, selectedDuration: 60 }).operation, 'fast-cut');
  const clip = createClientExportPlan({ ...base, selectedDuration: 30 });
  assert.equal(clip.operation, 'exact-cut');
  assert.equal(clip.precision, 'precise');
  assert.equal(clip.fastAvailable, false);
});

test('audio puede descargar un SRT separado, pero no quemarlo', () => {
  const base = { mediaType: 'audio', inputAudioCodec: 'mp3', inputContainer: 'mp3', duration: 60, capabilities: capable };
  assert.equal(createClientExportPlan({ ...base, subtitles: { delivery: 'sidecar', tracks: subtitleTracks } }).blocked, false);
  assert.equal(createClientExportPlan({ ...base, subtitles: { delivery: 'burn', tracks: subtitleTracks } }).blocked, true);
});
