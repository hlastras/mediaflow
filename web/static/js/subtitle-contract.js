// Display names do not change provider speaker IDs or the subtitle text sent for translation.
export const MAX_SPEAKER_NAME_LENGTH = 80;

export function normalizeSpeakerNames(value) {
  if (value == null) return Object.freeze({});
  if (typeof value !== 'object' || Array.isArray(value)) throw new Error('Los nombres de hablantes no son válidos.');
  const entries = Object.entries(value);
  const controls = /[\u0000-\u001f\u007f-\u009f]/u;
  if (entries.length > 100) throw new Error('Solo se pueden asignar nombres a 100 hablantes.');
  const normalized = [];
  for (const [id, name] of entries) {
    if (!id.trim() || Array.from(id).length > MAX_SPEAKER_NAME_LENGTH || controls.test(id)
      || typeof name !== 'string' || Array.from(name).length > MAX_SPEAKER_NAME_LENGTH || controls.test(name)) {
      throw new Error('Los nombres de hablantes deben tener hasta 80 caracteres y ocupar una sola línea.');
    }
    if (name.trim()) normalized.push([id, name.trim()]);
  }
  return Object.freeze(Object.fromEntries(normalized));
}

// The document timeline starts at the clip; the editor plays the complete source.
export function subtitleSnapshotKey(snapshot) {
  if (!snapshot?.source || !snapshot?.range) return '';
  const { kind, ref, audioTrackKey = '' } = snapshot.source;
  const { startMs, endMs } = snapshot.range;
  if (!ref || !Number.isInteger(startMs) || !Number.isInteger(endMs) || startMs < 0 || endMs <= startMs) return '';
  return JSON.stringify([kind, ref, audioTrackKey, startMs, endMs]);
}

export function subtitleMatchesSnapshot(document, snapshot) {
  return Boolean(document && subtitleSnapshotKey(document) === subtitleSnapshotKey(snapshot));
}

export function activeSubtitleCues(document, sourceTimeMs) {
  const time = sourceTimeMs - (document?.range?.startMs || 0);
  return (document?.cues || []).filter((cue) => time >= cue.startMs && time < cue.endMs);
}

export function subtitleTrackSelection(original, translation, choice = 'original', originalPosition = 'bottom') {
  const selected = choice === 'both' ? [original, translation] : [choice === 'translated' ? translation : original];
  return selected.filter(Boolean).map((document) => ({
    subtitleId: document.id,
    revision: document.revision,
    position: document === original ? originalPosition : (originalPosition === 'bottom' ? 'top' : 'bottom'),
  }));
}

export function validateSubtitleSelection(selection, documents, snapshot, mediaType = 'video') {
  if (!selection || selection.delivery === 'none') return { delivery: 'none', tracks: [], showSpeakerLabels: false };
  if (!['sidecar', 'burn'].includes(selection.delivery)) throw new Error('Elige cómo descargar los subtítulos.');
  if (selection.delivery === 'burn' && mediaType === 'audio') throw new Error('Solo se pueden quemar subtítulos en vídeo.');
  if (!selection.tracks?.length || selection.tracks.length > 2) throw new Error('Genera y selecciona los subtítulos antes de exportar.');
  const ids = new Set();
  const positions = new Set();
  for (const track of selection.tracks) {
    const document = documents.find((item) => item?.id === track.subtitleId && item.revision === track.revision);
    if (!document || !subtitleMatchesSnapshot(document, snapshot)) throw new Error('Los subtítulos corresponden a otro rango o pista. Regénéralos o exporta sin subtítulos.');
    if (ids.has(track.subtitleId)) throw new Error('La misma pista no puede seleccionarse dos veces.');
    ids.add(track.subtitleId);
    if (!['top', 'bottom'].includes(track.position)) throw new Error('La posición de los subtítulos no es válida.');
    if (selection.delivery === 'burn' && positions.has(track.position)) throw new Error('Cada idioma debe ocupar una posición diferente.');
    positions.add(track.position);
  }
  if (selection.speakerNames == null) return selection;
  const speakerNames = normalizeSpeakerNames(selection.speakerNames);
  const { speakerNames: _unused, ...rest } = selection;
  return Object.keys(speakerNames).length ? { ...rest, speakerNames } : rest;
}

export function subtitleFileName(document) {
  const language = String(document?.language || 'original').replace(/[^a-zA-Z0-9-]/g, '').slice(0, 24) || 'original';
  return `subtitulos.${document?.baseSubtitleId ? 'traducidos' : 'original'}.${language}.srt`;
}
