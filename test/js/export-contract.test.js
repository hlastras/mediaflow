import assert from 'node:assert/strict';
import test from 'node:test';

import {
  EXPORT_OPERATIONS,
  ExportContractError,
  apiErrorFromPayload,
  createExportRequest,
  serverTrimFields,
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
