import assert from 'node:assert/strict';
import test from 'node:test';
import { createDownloadBundle, createStoredZip, MAX_BUNDLE_BYTES } from '../../web/static/js/download-bundle.js';

function zipEntries(bytes) {
  const view = new DataView(bytes.buffer, bytes.byteOffset, bytes.byteLength);
  const files = [];
  let offset = 0;
  while (view.getUint32(offset, true) === 0x04034b50) {
    const nameLength = view.getUint16(offset + 26, true);
    const size = view.getUint32(offset + 18, true);
    const dataOffset = offset + 30 + nameLength;
    files.push({ name: new TextDecoder().decode(bytes.slice(offset + 30, dataOffset)), data: bytes.slice(dataOffset, dataOffset + size), crc: view.getUint32(offset + 14, true), flags: view.getUint16(offset + 6, true), offset });
    offset = dataOffset + size;
  }
  return { files, directoryOffset: offset, view };
}

test('el ZIP entrega un medio y dos SRT con CRC, directorio y nombres UTF-8 válidos', async () => {
  const media = { blob: new Blob(['123456789']), fileName: 'vídeo.mp4' };
  const subtitles = [{ blob: new Blob(['original']), fileName: 'vídeo.en.srt' }, { blob: new Blob(['traducción']), fileName: 'vídeo.es.srt' }];
  const result = await createDownloadBundle({ media, subtitles });
  assert.equal(result.mimeType, 'application/zip');
  assert.equal(result.fileName, 'vídeo-subtitulos.zip');
  const bytes = new Uint8Array(await result.blob.arrayBuffer());
  const { files, directoryOffset, view } = zipEntries(bytes);
  assert.deepEqual(files.map((entry) => entry.name), ['vídeo.mp4', 'vídeo.en.srt', 'vídeo.es.srt']);
  assert.equal(files[0].crc, 0xcbf43926); // Canonical CRC-32 test vector.
  assert.equal(files[0].flags, 0x0800);
  assert.equal(new TextDecoder().decode(files[2].data), 'traducción');
  assert.equal(view.getUint32(directoryOffset, true), 0x02014b50);
  assert.equal(view.getUint32(directoryOffset + 42, true), files[0].offset);
  const endOffset = bytes.length - 22;
  assert.equal(view.getUint32(endOffset, true), 0x06054b50);
  assert.equal(view.getUint16(endOffset + 10, true), 3);
  assert.equal(view.getUint32(endOffset + 16, true), directoryOffset);
  assert.equal(view.getUint32(endOffset + 12, true), endOffset - directoryOffset);
});

test('solo lee ventanas de hasta un MiB y nunca el Blob completo del medio', async () => {
  const windows = [];
  class WindowedBlob extends Blob {
    arrayBuffer() { throw new Error('Full media read is forbidden'); }
    slice(start, end) { windows.push(end - start); return super.slice(start, end); }
  }
  const media = new WindowedBlob([new Uint8Array(2 * 1024 ** 2 + 17)]);
  const blob = await createStoredZip([{ blob: media, fileName: 'media.mp4' }]);
  assert.equal(windows.length, 3);
  assert.ok(windows.every((size) => size <= 1024 ** 2));
  assert.ok(blob.size > media.size);
});

test('rechaza entradas inválidas, nombres duplicados y paquetes fuera de límite antes de leer', async () => {
  const media = { blob: new Blob(['video']), fileName: 'video.mp4' };
  await assert.rejects(createDownloadBundle({ media, subtitles: [] }), (error) => error.code === 'invalid_bundle_entries');
  await assert.rejects(createStoredZip([media, media]), (error) => error.code === 'duplicate_bundle_filename');
  const huge = new Blob(['x']);
  Object.defineProperty(huge, 'size', { value: MAX_BUNDLE_BYTES });
  await assert.rejects(createStoredZip([{ blob: huge, fileName: 'huge.mp4' }]), (error) => error.code === 'bundle_too_large');
});

test('la cancelación aborta el CRC sin entregar un ZIP parcial', async () => {
  const controller = new AbortController();
  let updates = 0;
  await assert.rejects(createStoredZip([{ blob: new Blob([new Uint8Array(2 * 1024 ** 2)]), fileName: 'media.mp4' }], {
    signal: controller.signal,
    onProgress() { updates += 1; controller.abort(); },
  }), (error) => error.name === 'AbortError');
  assert.equal(updates, 1);
});
