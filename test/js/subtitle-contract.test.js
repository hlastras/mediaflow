import assert from 'node:assert/strict';
import test from 'node:test';
import {
  activeSubtitleCues, subtitleMatchesSnapshot, subtitleSnapshotKey,
  subtitleTrackSelection, validateSubtitleSelection, normalizeSpeakerNames,
} from '../../web/static/js/subtitle-contract.js';

const snapshot = { source: { kind: 'local', ref: 'opaque-tab', audioTrackKey: 'primary' }, range: { startMs: 80000, endMs: 95000 } };
const original = { ...snapshot, id: 'sub-original', revision: 1, language: 'en', cues: [{ index: 1, startMs: 1000, endMs: 3000, text: 'Hello' }] };
const translated = { ...original, id: 'sub-translated', language: 'es', cues: [{ index: 1, startMs: 1000, endMs: 3000, text: 'Hola' }] };

test('preview adds the clip offset once, including the exclusive end boundary', () => {
  assert.deepEqual(activeSubtitleCues(original, 81000).map((cue) => cue.text), ['Hello']);
  assert.deepEqual(activeSubtitleCues(original, 83000), []);
  assert.deepEqual(activeSubtitleCues(original, 1000), []);
});

test('range, source and audio changes invalidate subtitles, returning to the exact selection restores them', () => {
  assert.ok(subtitleMatchesSnapshot(original, snapshot));
  assert.equal(subtitleMatchesSnapshot(original, { ...snapshot, range: { ...snapshot.range, endMs: 95001 } }), false);
  assert.equal(subtitleMatchesSnapshot(original, { ...snapshot, source: { ...snapshot.source, audioTrackKey: 'dub-es' } }), false);
  assert.equal(subtitleMatchesSnapshot(original, { ...snapshot, source: { ...snapshot.source, ref: 'new-file' } }), false);
  assert.ok(subtitleMatchesSnapshot(original, structuredClone(snapshot)));
  assert.equal(subtitleSnapshotKey({ ...snapshot, range: { startMs: 1, endMs: 1 } }), '');
});

test('both subtitle layouts retain language identities and use opposite positions', () => {
  const bottom = subtitleTrackSelection(original, translated, 'both', 'bottom');
  assert.deepEqual(bottom, [{ subtitleId: original.id, revision: 1, position: 'bottom' }, { subtitleId: translated.id, revision: 1, position: 'top' }]);
  assert.deepEqual(subtitleTrackSelection(original, translated, 'both', 'top').map((track) => track.position), ['top', 'bottom']);
  assert.equal(subtitleTrackSelection(original, translated, 'translated', 'bottom')[0].subtitleId, translated.id);
});

test('stale results cannot export, while explicit none can; burned audio is rejected', () => {
  const selection = { delivery: 'burn', tracks: subtitleTrackSelection(original, translated, 'both'), showSpeakerLabels: false };
  assert.equal(validateSubtitleSelection(selection, [original, translated], snapshot), selection);
  assert.throws(() => validateSubtitleSelection(selection, [original, translated], { ...snapshot, range: { startMs: 0, endMs: 15000 } }), /otro rango/);
  assert.throws(() => validateSubtitleSelection(selection, [original, translated], snapshot, 'audio'), /vídeo/);
  assert.deepEqual(validateSubtitleSelection({ delivery: 'none' }, [original], {}), { delivery: 'none', tracks: [], showSpeakerLabels: false });
});

test('missing revisions, duplicated documents and duplicate burn positions are rejected', () => {
  const selection = { delivery: 'burn', tracks: subtitleTrackSelection(original, translated, 'both') };
  assert.throws(() => validateSubtitleSelection({ ...selection, tracks: selection.tracks.map((track) => ({ ...track, revision: 2 })) }, [original, translated], snapshot), /otro rango/);
  assert.throws(() => validateSubtitleSelection({ ...selection, tracks: [selection.tracks[0], selection.tracks[0]] }, [original], snapshot), /dos veces/);
  assert.throws(() => validateSubtitleSelection({ ...selection, tracks: selection.tracks.map((track) => ({ ...track, position: 'bottom' })) }, [original, translated], snapshot), /posición diferente/);
});

test('speaker display names preserve IDs and support Unicode without mutating subtitle text', () => {
  const names = { speaker_0: '  Héctor 🎙️  ', speaker_1: ' ' };
  const selected = validateSubtitleSelection({ delivery: 'sidecar', tracks: subtitleTrackSelection(original), showSpeakerLabels: true, speakerNames: names }, [original], snapshot);
  assert.deepEqual(selected.speakerNames, { speaker_0: 'Héctor 🎙️' });
  names.speaker_0 = 'Changed after preparing export';
  assert.equal(selected.speakerNames.speaker_0, 'Héctor 🎙️');
  assert.equal(Object.isFrozen(selected.speakerNames), true);
  assert.equal(original.cues[0].text, 'Hello');
  assert.deepEqual(normalizeSpeakerNames({}), {});
  assert.deepEqual(normalizeSpeakerNames(JSON.parse('{"__proto__":"Name"}')), JSON.parse('{"__proto__":"Name"}'));
});

test('speaker names cannot insert cue boundaries or exceed the display limits', () => {
  for (const names of [
    [], 'Name', { speaker_0: 42 }, { '': 'Name' }, { ' ': 'Name' },
    { speaker_0: 'Line one\nLine two' }, { speaker_0: 'Name\u0000' },
    { speaker_0: 'Name\u0085' }, { speaker_0: 'x'.repeat(81) }, { ['k'.repeat(81)]: 'Name' },
    Object.fromEntries(Array.from({ length: 101 }, (_, index) => [`speaker_${index}`, 'Name'])),
  ]) assert.throws(() => normalizeSpeakerNames(names));
  assert.equal(normalizeSpeakerNames({ speaker_0: '🎙'.repeat(80) }).speaker_0.length, 160);
});
