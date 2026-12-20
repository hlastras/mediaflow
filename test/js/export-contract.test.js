import assert from 'node:assert/strict';
import test from 'node:test';

import {
  EXPORT_OPERATIONS,
  ExportContractError,
  apiErrorFromPayload,
  createExportRequest,
  serverTrimFields,
  normalizeSubtitleSelection,
} from '../../web/static/js/export-contract.js';

test('el contrato normaliza el mismo corte para ambos motores', () => {
  const shared = {
    mediaType: 'video',
    sourceKind: 'local',
    sourceRef: 'media_0123456789abcdef',
    outputID: 'mp4-compatible',
    outputFormat: 'mp4',
    start: 1.25,
    end: 9.5,
    duration: 30,
    precision: 'precise',
  };
  const client = createExportRequest({ ...shared, engine: 'client' });
  const server = createExportRequest({ ...shared, engine: 'server' });

  assert.equal(client.precision, 'precise');
  assert.equal(server.precision, client.precision);
  assert.equal(server.outputID, client.outputID);
  assert.equal(EXPORT_OPERATIONS.EXACT_CUT, 'exact-cut');
});

test('el adaptador servidor conserva rango, salida y precisión', () => {
  const request = createExportRequest({
    engine: 'server',
    mediaType: 'video',
    sourceKind: 'local',
    sourceRef: 'media_0123456789abcdef',
    outputID: 'mp4-compatible',
    start: 1.25,
    end: 9.5,
    precision: 'precise',
  });

  assert.deepEqual(serverTrimFields(request), {
    media_id: 'media_0123456789abcdef',
    output: 'mp4-compatible',
    start: '1.250',
    end: '9.500',
    precision: 'precise',
  });
});

test('audio fuerza precisión rápida y una solicitud inválida falla pronto', () => {
  const audio = createExportRequest({
    engine: 'client',
    mediaType: 'audio',
    sourceKind: 'local',
    sourceRef: 'cancion.wav',
    outputID: 'mp3',
    start: 0,
    end: 10,
    precision: 'precise',
  });
  assert.equal(audio.precision, 'fast');
  assert.throws(
    () => createExportRequest({ engine: 'server', sourceRef: 'media', start: 5, end: 5 }),
    (error) => error instanceof ExportContractError && error.code === 'invalid_range',
  );
});

test('los errores JSON conservan código, mensaje y estado HTTP', () => {
  const error = apiErrorFromPayload(
    { code: 'unsupported_output', message: 'Formato no disponible.' },
    'Error genérico',
    400,
  );
  assert.equal(error.code, 'unsupported_output');
  assert.equal(error.message, 'Formato no disponible.');
  assert.equal(error.status, 400);
});

const originalTrack = { subtitleId: 'sub_original', revision: 1, position: 'bottom' };

test('la versión dos envía solo referencias a subtítulos y conserva el origen del documento', () => {
  const request = createExportRequest({
    engine: 'server', sourceKind: 'local', sourceRef: 'media_local', start: 5, end: 15, duration: 60,
    outputID: 'original', outputFormat: 'webm', precision: 'fast',
    subtitles: { delivery: 'burn', tracks: [originalTrack], showSpeakerLabels: true },
    subtitleSource: { kind: 'local', ref: 'media_local', audioTrackKey: 'original' }, subtitleRangeKey: 'range_123',
  });
  assert.equal(request.version, 2);
  assert.equal(request.precision, 'precise');
  assert.equal(request.outputID, 'mp4-compatible');
  assert.equal(request.outputFormat, 'mp4');
  const fields = serverTrimFields(request);
  assert.deepEqual(JSON.parse(fields.subtitles), request.subtitles);
  assert.deepEqual(JSON.parse(fields.source), request.subtitleSource);
  assert.equal(fields.range_key, 'range_123');
  assert.equal(Object.isFrozen(request.subtitles.tracks[0]), true);
});

test('la versión uno sigue adaptándose sin añadir campos de subtítulos', () => {
  const legacy = { version: 1, engine: 'server', sourceKind: 'staged', sourceRef: 'old-file.mp4', start: 0, end: 5, precision: 'fast', mediaType: 'video', outputFormat: 'mp4' };
  assert.deepEqual(serverTrimFields(legacy), { media: 'old-file.mp4', container: 'mp4', start: '0.000', end: '5.000', precision: 'fast' });
});

test('las selecciones no permiten pistas duplicadas, revisión cero o doble quemado en la misma posición', () => {
  for (const selection of [
    { delivery: 'none', tracks: [originalTrack] },
    { delivery: 'burn', tracks: [] },
    { delivery: 'sidecar', tracks: [originalTrack, originalTrack] },
    { delivery: 'burn', tracks: [{ ...originalTrack, revision: 0 }] },
    { delivery: 'burn', tracks: [originalTrack, { ...originalTrack, subtitleId: 'sub_translation' }] },
  ]) assert.throws(() => normalizeSubtitleSelection(selection), ExportContractError);
  assert.equal(normalizeSubtitleSelection({ delivery: 'sidecar', tracks: [originalTrack, { ...originalTrack, subtitleId: 'sub_translation' }] }).tracks.length, 2);
});

test('el SRT separado requiere vídeo preciso solo cuando se recorta y el audio rechaza quemado', () => {
  const base = { engine: 'client', sourceRef: 'local.mp4', start: 0, end: 10, duration: 10, precision: 'fast', subtitles: { delivery: 'sidecar', tracks: [originalTrack] } };
  assert.equal(createExportRequest(base).precision, 'fast');
  assert.equal(createExportRequest({ ...base, start: 1 }).precision, 'precise');
  assert.equal(createExportRequest({ ...base, duration: 0 }).precision, 'precise');
  assert.throws(() => createExportRequest({ ...base, mediaType: 'audio', subtitles: { delivery: 'burn', tracks: [originalTrack] } }), (error) => error.code === 'subtitles_require_video');
});

test('los nombres de hablantes llegan a ambos motores como una selección independiente', () => {
  const names = { speaker_0: '  Héctor  ', speaker_1: 'Ana' };
  const base = { sourceKind: 'local', sourceRef: 'media_local', start: 0, end: 10, duration: 10,
    subtitles: { delivery: 'burn', tracks: [originalTrack], showSpeakerLabels: true, speakerNames: names },
    subtitleSource: { kind: 'local', ref: 'media_local', audioTrackKey: 'primary' }, subtitleRangeKey: 'range-key' };
  const client = createExportRequest({ ...base, engine: 'client' });
  const server = createExportRequest({ ...base, engine: 'server' });
  names.speaker_0 = 'Nuevo nombre';
  assert.deepEqual(client.subtitles.speakerNames, { speaker_0: 'Héctor', speaker_1: 'Ana' });
  assert.deepEqual(server.subtitles, client.subtitles);
  assert.equal(Object.isFrozen(client.subtitles.speakerNames), true);
  assert.deepEqual(JSON.parse(serverTrimFields(server).subtitles).speakerNames, client.subtitles.speakerNames);
});

test('los nombres inválidos se rechazan y los vacíos conservan las etiquetas predeterminadas', () => {
  const base = { delivery: 'sidecar', tracks: [originalTrack], showSpeakerLabels: true };
  assert.equal('speakerNames' in normalizeSubtitleSelection({ ...base, speakerNames: { speaker_0: ' ' } }), false);
  assert.throws(() => normalizeSubtitleSelection({ ...base, speakerNames: { speaker_0: 'Name\n2\n00:00:00,000 --> 00:00:01,000' } }),
    (error) => error instanceof ExportContractError && error.code === 'invalid_speaker_names');
});
