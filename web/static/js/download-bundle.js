// ZIP STORE uses the original immutable Blobs as parts. Only a one MiB CRC
// window is read into JS, so bundling does not allocate a second media buffer.
export const MAX_BUNDLE_BYTES = 2 * 1024 ** 3;
const CRC_CHUNK_BYTES = 1024 ** 2;
const encoder = new TextEncoder();
const crcTable = new Uint32Array(256);
for (let value = 0; value < 256; value += 1) {
  let crc = value;
  for (let bit = 0; bit < 8; bit += 1) crc = crc & 1 ? 0xedb88320 ^ (crc >>> 1) : crc >>> 1;
  crcTable[value] = crc >>> 0;
}

export class DownloadBundleError extends Error {
  constructor(code, message) {
    super(message);
    this.name = code === 'cancelled' ? 'AbortError' : 'DownloadBundleError';
    this.code = code;
  }
}

function checkCancelled(signal) {
  if (signal?.aborted) throw new DownloadBundleError('cancelled', 'La preparación del ZIP se ha cancelado.');
}

function safeFileName(value) {
  const name = String(value || '').normalize('NFC').replace(/[\u0000-\u001f\u007f<>:"/\\|?*]/g, '-').replace(/^\.+|[. ]+$/g, '').trim();
  if (!name || encoder.encode(name).length > 255) {
    throw new DownloadBundleError('invalid_bundle_filename', 'El nombre de descarga no es válido.');
  }
  return name;
}

function localHeader(name, size, crc) {
  const bytes = new Uint8Array(30);
  const view = new DataView(bytes.buffer);
  view.setUint32(0, 0x04034b50, true);
  view.setUint16(4, 20, true);
  view.setUint16(6, 0x0800, true); // UTF-8 names; known CRC, no data descriptor.
  view.setUint16(12, 0x0021, true); // DOS date 1980-01-01, independent of locale.
  view.setUint32(14, crc, true);
  view.setUint32(18, size, true);
  view.setUint32(22, size, true);
  view.setUint16(26, name.length, true);
  return bytes;
}

function centralHeader(name, size, crc, offset) {
  const bytes = new Uint8Array(46);
  const view = new DataView(bytes.buffer);
  view.setUint32(0, 0x02014b50, true);
  view.setUint16(4, 20, true);
  view.setUint16(6, 20, true);
  view.setUint16(8, 0x0800, true);
  view.setUint16(14, 0x0021, true);
  view.setUint32(16, crc, true);
  view.setUint32(20, size, true);
  view.setUint32(24, size, true);
  view.setUint16(28, name.length, true);
  view.setUint32(42, offset, true);
  return bytes;
}

function endRecord(count, size, offset) {
  const bytes = new Uint8Array(22);
  const view = new DataView(bytes.buffer);
  view.setUint32(0, 0x06054b50, true);
  view.setUint16(8, count, true);
  view.setUint16(10, count, true);
  view.setUint32(12, size, true);
  view.setUint32(16, offset, true);
  return bytes;
}

export async function createStoredZip(entries, { onProgress, signal } = {}) {
  if (!Array.isArray(entries) || entries.length < 1 || entries.length > 3) {
    throw new DownloadBundleError('invalid_bundle_entries', 'El ZIP admite un medio y hasta dos ficheros de subtítulos.');
  }
  const names = new Set();
  const files = entries.map((entry) => {
    if (!(entry?.blob instanceof Blob) || entry.blob.size === 0) {
      throw new DownloadBundleError('invalid_bundle_entries', 'Uno de los archivos de descarga no es válido.');
    }
    const fileName = safeFileName(entry.fileName);
    if (names.has(fileName)) throw new DownloadBundleError('duplicate_bundle_filename', 'Los archivos del ZIP deben tener nombres distintos.');
    names.add(fileName);
    return { blob: entry.blob, fileName, encodedName: encoder.encode(fileName) };
  });
  const payloadBytes = files.reduce((sum, file) => sum + file.blob.size, 0);
  const archiveBytes = 22 + files.reduce((sum, file) => sum + file.blob.size + 76 + 2 * file.encodedName.length, 0);
  if (archiveBytes > MAX_BUNDLE_BYTES) {
    throw new DownloadBundleError('bundle_too_large', 'El ZIP supera el límite de 2 GiB del navegador. Descarga los archivos por separado.');
  }
  checkCancelled(signal);
  const parts = [];
  const directory = [];
  let processedBytes = 0;
  let offset = 0;
  for (const file of files) {
    let crc = 0xffffffff;
    for (let position = 0; position < file.blob.size; position += CRC_CHUNK_BYTES) {
      checkCancelled(signal);
      const bytes = new Uint8Array(await file.blob.slice(position, position + CRC_CHUNK_BYTES).arrayBuffer());
      checkCancelled(signal);
      for (const byte of bytes) crc = crcTable[(crc ^ byte) & 0xff] ^ (crc >>> 8);
      processedBytes += bytes.length;
      onProgress?.({ phase: 'packaging', progress: processedBytes / payloadBytes, processedBytes, totalBytes: payloadBytes });
    }
    crc = (crc ^ 0xffffffff) >>> 0;
    const header = localHeader(file.encodedName, file.blob.size, crc);
    parts.push(header, file.encodedName, file.blob);
    directory.push(centralHeader(file.encodedName, file.blob.size, crc, offset), file.encodedName);
    offset += header.length + file.encodedName.length + file.blob.size;
  }
  checkCancelled(signal);
  const directoryBytes = directory.reduce((sum, part) => sum + part.length, 0);
  const blob = new Blob([...parts, ...directory, endRecord(files.length, directoryBytes, offset)], { type: 'application/zip' });
  onProgress?.({ phase: 'done', progress: 1, processedBytes: payloadBytes, totalBytes: payloadBytes });
  return blob;
}

export async function createDownloadBundle({ media, subtitles, fileName, onProgress, signal } = {}) {
  if (!Array.isArray(subtitles) || subtitles.length < 1 || subtitles.length > 2) {
    throw new DownloadBundleError('invalid_bundle_entries', 'Selecciona una o dos pistas de subtítulos para la descarga.');
  }
  const blob = await createStoredZip([media, ...subtitles], { onProgress, signal });
  const mediaName = safeFileName(media.fileName).replace(/\.[^.]+$/, '');
  return {
    blob,
    fileName: safeFileName(fileName || `${mediaName}-subtitulos.zip`),
    mimeType: 'application/zip',
  };
}
