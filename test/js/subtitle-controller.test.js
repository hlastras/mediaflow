import assert from 'node:assert/strict';
import test from 'node:test';
import { setMaxListeners } from 'node:events';
import { createSubtitleController } from '../../web/static/js/subtitle-controller.js';

class Element extends EventTarget {
  constructor(tagName = 'div') {
    super(); this.tagName = tagName; this.children = []; this.value = ''; this.options = []; this.disabled = false; this.checked = false; this.textContent = ''; this.attributes = {};
    const classes = new Set();
    this.classList = { contains: (name) => classes.has(name), toggle: (name, value) => value ? classes.add(name) : classes.delete(name), add: (name) => classes.add(name) };
  }
  setAttribute(key, value) { this.attributes[key] = value; }
  toggleAttribute(key, value) { if (key === 'disabled') this.disabled = value; }
  closest() { return this; }
  append(...elements) {
    for (const element of elements) {
      if (element.tagName === '#document-fragment') this.append(...element.children);
      else { this.children.push(element); element.parentElement = this; }
    }
  }
  appendChild(element) { this.append(element); }
  replaceChildren(...elements) { this.children = []; this.options = []; this.value = ''; this.append(...elements); }
  add(option) { this.options.push(option); if (!this.value || option.selected) this.value = option.value; }
  focus() { globalThis.document.activeElement = this; }
  setSelectionRange(start, end) { this.selectionStart = start; this.selectionEnd = end; }
  click() { this.dispatchEvent(new Event('click')); }
  remove() { if (this.parentElement) this.parentElement.children = this.parentElement.children.filter((element) => element !== this); }
}
const tick = () => new Promise((resolve) => setImmediate(resolve));
async function settle(controller) { for (let i = 0; i < 30 && controller.isBusy(); i += 1) await tick(); assert.equal(controller.isBusy(), false); }
const json = (value) => new Response(JSON.stringify(value), { headers: { 'Content-Type': 'application/json' } });
const source = { kind: 'local', ref: 'opaque-tab', audioTrackKey: 'primary' };
const range = { startMs: 80000, endMs: 95000 };
const subtitle = { id: 'sub-original', revision: 1, source, range, rangeKey: 'backend-hash', language: 'en', cues: [{ index: 1, startMs: 1000, endMs: 3000, text: 'Hello' }] };

function harness(route, { processingMode = 'server', prepareAudio, isMediaBusy = () => false } = {}) {
  const saved = { document: globalThis.document, window: globalThis.window, fetch: globalThis.fetch, Option: globalThis.Option };
  const nodes = new Map();
  const get = (selector) => { if (!nodes.has(selector)) nodes.set(selector, new Element()); return nodes.get(selector); };
  const workspace = { isConnected: true }; nodes.set('#trimWorkspace', workspace);
  const createdElements = [];
  globalThis.document = {
    querySelector: get, body: new Element('body'), activeElement: null,
    createDocumentFragment: () => new Element('#document-fragment'),
    createElement: (tagName) => { const element = new Element(tagName); createdElements.push(element); return element; },
  };
  globalThis.window = { document: globalThis.document };
  globalThis.Option = class { constructor(text, value, _default, selected) { this.text = text; this.value = value; this.selected = selected; } };
  const requests = [];
  globalThis.fetch = async (url, options = {}) => {
    requests.push({ url, ...options });
    if (url === '/api/subtitle-capabilities') return json({ processingMode, maxAudioBytes: 24000000, providers: [{ id: 'groq', enabled: true, diarization: false }], translation: { enabled: true }, targetLanguages: [{ code: 'es', label: 'Español' }] });
    return route(url, options);
  };
  setMaxListeners(0);
  const player = new Element(); player.currentTime = 81; player.readyState = 1;
  let snapshot = { source, range, mediaType: 'video' };
  const messages = []; const changes = [];
  const controller = createSubtitleController({ workspace, player, getSnapshot: () => snapshot, prepareAudio, isMediaBusy, onMessage: (message) => messages.push(message), onChange: () => changes.push(true) });
  return { controller, player, requests, get, messages, changes, createdElements, speakerInput(id) { return get('#subtitleSpeakerNameFields').children.find((label) => label.children[0].textContent === id)?.children[1]; }, changeRange(next) { snapshot = { ...snapshot, range: next }; controller.sync(); }, restore() { controller.destroy(); Object.assign(globalThis, saved); } };
}

test('a completed response for the old range never enables its export or preview', async () => {
  let finish;
  const pending = new Promise((resolve) => { finish = resolve; });
  const h = harness(async (url) => {
    if (url === '/api/subtitle-jobs') { await pending; return json({ id: 'job-1', state: 'done', subtitleId: subtitle.id }); }
    if (url === `/api/subtitles/${subtitle.id}`) return json(subtitle);
    return new Response(null, { status: 204 });
  });
  try {
    await tick();
    h.get('#subtitleGenerate').dispatchEvent(new Event('click'));
    await tick(); h.changeRange({ startMs: 81000, endMs: 95000 }); finish();
    await settle(h.controller);
    assert.match(h.get('#subtitleSummary').textContent, /desactualizados/);
    assert.equal(h.get('#subtitleOverlayBottom').textContent, '');
    h.get('#subtitleDelivery').value = 'sidecar'; h.get('#subtitleDelivery').dispatchEvent(new Event('change'));
    assert.throws(() => h.controller.exportSelection(), /otro rango/);
    h.get('#subtitleDelivery').value = 'none'; h.get('#subtitleDelivery').dispatchEvent(new Event('change'));
    assert.equal(h.controller.exportSelection().delivery, 'none');
    h.changeRange(range); assert.equal(h.get('#subtitleOverlayBottom').textContent, 'Hello');
  } finally { h.restore(); }
});

test('translation pins the original revision and chooses both tracks; deleting clears delivery', async () => {
  const translated = { ...subtitle, id: 'sub-es', baseSubtitleId: subtitle.id, language: 'es' };
  const h = harness(async (url, options) => {
    if (url === '/api/subtitle-jobs') {
      const fields = JSON.parse(options.body);
      return json({ id: fields.operation, state: 'done', subtitleId: fields.operation === 'translate' ? translated.id : subtitle.id });
    }
    if (url === `/api/subtitles/${subtitle.id}` && options.method !== 'DELETE') return json(subtitle);
    if (url === `/api/subtitles/${translated.id}` && options.method !== 'DELETE') return json(translated);
    return new Response(null, { status: 204 });
  });
  try {
    await tick(); h.get('#subtitleGenerate').dispatchEvent(new Event('click')); await settle(h.controller);
    h.get('#subtitleTranslate').dispatchEvent(new Event('click')); await settle(h.controller);
    const fields = h.requests.filter((request) => request.url === '/api/subtitle-jobs').map((request) => JSON.parse(request.body));
    assert.equal(fields[1].revision, 1); assert.equal(fields[1].subtitleId, subtitle.id); assert.equal(fields[1].targetLanguage, 'es');
    h.get('#subtitleDelivery').value = 'burn'; h.get('#subtitleDelivery').dispatchEvent(new Event('change'));
    assert.deepEqual(h.controller.exportSelection().tracks.map((track) => track.subtitleId), [subtitle.id, translated.id]);
    h.get('#subtitleDelete').dispatchEvent(new Event('click'));
    assert.equal(h.controller.hasResults(), false); assert.equal(h.controller.exportSelection().delivery, 'none');
    assert.equal(h.requests.filter((request) => request.method === 'DELETE').length, 2);
  } finally { h.restore(); }
});

test('cancelling a running job sends DELETE and removes its activity immediately', async () => {
  const h = harness(async (url) => url === '/api/subtitle-jobs' ? json({ id: 'job-running', state: 'running' }) : new Response(null, { status: 204 }));
  try {
    await tick(); h.get('#subtitleGenerate').dispatchEvent(new Event('click')); await tick();
    assert.equal(h.controller.isBusy(), true);
    h.get('#subtitleCancel').dispatchEvent(new Event('click')); await tick();
    assert.equal(h.controller.isBusy(), false);
    assert.ok(h.requests.some((request) => request.url === '/api/subtitle-jobs/job-running' && request.method === 'DELETE'));
    assert.equal(h.controller.hasResults(), false);
  } finally { h.restore(); }
});


test('client preparation sends only the prepared audio with metadata and obeys the media lock', async () => {
  let locked = true;
  let prepared = 0;
  const audio = new Blob(['prepared MP3'], { type: 'audio/mpeg' });
  const h = harness(async (url, options) => {
    if (url === '/api/subtitle-jobs') {
      assert.ok(options.body instanceof FormData);
      assert.equal(options.body.get('audio').size, audio.size);
      assert.equal(options.body.get('audio').name, 'fragmento.mp3');
      assert.deepEqual(JSON.parse(options.body.get('request')).source, source);
      return json({ id: 'client-job', state: 'done', subtitleId: subtitle.id });
    }
    if (url === `/api/subtitles/${subtitle.id}`) return json(subtitle);
    return new Response(null, { status: 204 });
  }, { processingMode: 'client', isMediaBusy: () => locked, prepareAudio: async () => { prepared += 1; return audio; } });
  try {
    await tick();
    assert.equal(h.get('#subtitleGenerate').disabled, true);
    h.get('#subtitleGenerate').dispatchEvent(new Event('click')); await tick(); assert.equal(prepared, 0);
    locked = false; h.controller.sync();
    h.get('#subtitleGenerate').dispatchEvent(new Event('click')); await settle(h.controller);
    assert.equal(prepared, 1); assert.equal(h.controller.hasResults(), true);
  } finally { h.restore(); }
});


test('leaving an editor retains cached documents that another tab can reuse', async () => {
  const h = harness(async (url) => url === '/api/subtitle-jobs' ? json({ id: 'job-cached', state: 'done', subtitleId: subtitle.id }) : json(subtitle));
  try {
    await tick(); h.get('#subtitleGenerate').dispatchEvent(new Event('click')); await settle(h.controller);
    h.controller.destroy();
    assert.equal(h.requests.filter((request) => request.url.startsWith('/api/subtitles/') && request.method === 'DELETE').length, 0);
  } finally { h.restore(); }
});

const diarizedSubtitle = {
  ...subtitle, diarization: true,
  cues: [
    { index: 1, startMs: 1000, endMs: 3000, text: 'Hello', speakerId: 'speaker_0' },
    { index: 2, startMs: 4000, endMs: 5000, text: 'Goodbye', speakerId: 'speaker_1' },
  ],
};
const toggleLabels = (h, checked) => {
  h.get('#subtitleSpeakerLabels').checked = checked;
  h.get('#subtitleSpeakerLabels').dispatchEvent(new Event('change'));
};
const editName = (h, id, value) => {
  const input = h.speakerInput(id);
  assert.ok(input, `Missing field for ${id}`);
  input.value = value; input.dispatchEvent(new Event('input'));
  return input;
};
async function generate(h) { await tick(); h.get('#subtitleGenerate').dispatchEvent(new Event('click')); await settle(h.controller); }

function diarizedRoute(url, options) {
  if (url === '/api/subtitle-jobs') {
    const fields = JSON.parse(options.body);
    return json({ id: fields.operation, state: 'done', subtitleId: fields.operation === 'translate' ? 'sub-es' : diarizedSubtitle.id });
  }
  if (url === `/api/subtitles/${diarizedSubtitle.id}`) return json(diarizedSubtitle);
  if (url === '/api/subtitles/sub-es') return json({ ...diarizedSubtitle, id: 'sub-es', baseSubtitleId: diarizedSubtitle.id, language: 'es', cues: diarizedSubtitle.cues.map((cue) => ({ ...cue, text: cue.index === 1 ? 'Hola' : 'Adiós' })) });
  if (url.includes('/content?')) return new Response('1\n00:00:01,000 --> 00:00:03,000\nLabel: text\n', { headers: { 'Content-Type': 'application/x-subrip' } });
  return new Response(null, { status: 204 });
}

test('speaker names are opt-in labels, update preview immediately, and preserve input focus and IDs', async () => {
  const h = harness(diarizedRoute);
  try {
    await generate(h);
    assert.equal(h.get('#subtitleSpeakerLabels').checked, false);
    assert.ok(h.get('#subtitleSpeakerNames').classList.contains('is-hidden'));
    assert.equal(h.get('#subtitleOverlayBottom').textContent, 'Hello');
    assert.equal(h.controller.selection().speakerNames, undefined);
    toggleLabels(h, true);
    assert.equal(h.get('#subtitleSpeakerNames').classList.contains('is-hidden'), false);
    assert.equal(h.get('#subtitleOverlayBottom').textContent, 'Hablante 1: Hello');
    const input = h.speakerInput('speaker_0');
    assert.equal(input.maxLength, 160); assert.equal(input.placeholder, 'Hablante 1');
    input.focus(); input.setSelectionRange(3, 3);
    const changeCount = h.changes.length;
    editName(h, 'speaker_0', '  María & Ana  ');
    assert.equal(h.get('#subtitleOverlayBottom').textContent, 'María & Ana: Hello');
    assert.equal(h.changes.length, changeCount + 1);
    assert.equal(input.value, '  María & Ana  ');
    h.player.dispatchEvent(new Event('timeupdate')); h.controller.sync();
    assert.equal(h.speakerInput('speaker_0'), input);
    assert.equal(globalThis.document.activeElement, input);
    assert.equal(input.selectionStart, 3);
    assert.equal(h.get('#subtitleSpeakerNameFields').children[0].children[0].textContent, 'speaker_0');
    const selected = h.controller.selection();
    assert.deepEqual(selected.speakerNames, { speaker_0: 'María & Ana' });
    assert.ok(Object.isFrozen(selected.speakerNames));
    toggleLabels(h, false);
    assert.equal(h.get('#subtitleOverlayBottom').textContent, 'Hello');
    assert.ok(h.get('#subtitleSpeakerNames').classList.contains('is-hidden'));
    assert.deepEqual(h.controller.selection().speakerNames, { speaker_0: 'María & Ana' });
    toggleLabels(h, true);
    assert.equal(h.speakerInput('speaker_0'), input);
    editName(h, 'speaker_0', '   ');
    assert.equal(h.get('#subtitleOverlayBottom').textContent, 'Hablante 1: Hello');
    assert.equal(h.controller.selection().speakerNames, undefined);
    editName(h, 'speaker_1', 'Second');
    h.player.currentTime = 84; h.player.dispatchEvent(new Event('timeupdate'));
    assert.equal(h.get('#subtitleOverlayBottom').textContent, 'Second: Goodbye');
  } finally { h.restore(); }
});

test('translation preserves speaker names and field identity; rendering, downloads and ZIP use snapshots', async () => {
  let finishRender;
  const pendingRender = new Promise((resolve) => { finishRender = resolve; });
  const h = harness(async (url, options) => {
    if (url === '/api/subtitle-render-plans') { await pendingRender; return json({ assText: '[Script Info]\n' }); }
    return diarizedRoute(url, options);
  });
  try {
    await generate(h); toggleLabels(h, true);
    const input = editName(h, 'speaker_0', 'Original name');
    h.get('#subtitleTranslate').dispatchEvent(new Event('click')); await settle(h.controller);
    assert.equal(h.speakerInput('speaker_0'), input);
    assert.equal(input.value, 'Original name');
    assert.equal(h.get('#subtitleOverlayBottom').textContent, 'Original name: Hello');
    assert.equal(h.get('#subtitleOverlayTop').textContent, 'Original name: Hola');
    const translationRequest = h.requests.filter((request) => request.url === '/api/subtitle-jobs').map((request) => JSON.parse(request.body)).find((fields) => fields.operation === 'translate');
    assert.equal(translationRequest.speakerNames, undefined);
    h.get('#subtitleDelivery').value = 'burn'; h.get('#subtitleDelivery').dispatchEvent(new Event('change'));
    const preparing = h.controller.prepareExport({ width: 640, height: 360 });
    await tick(); editName(h, 'speaker_0', 'Later name'); finishRender();
    const exported = await preparing;
    assert.deepEqual(exported.subtitles.speakerNames, { speaker_0: 'Original name' });
    const renderFields = JSON.parse(h.requests.find((request) => request.url === '/api/subtitle-render-plans').body);
    assert.deepEqual(renderFields.subtitles.speakerNames, { speaker_0: 'Original name' });
    h.get('#subtitleDownloadTranslated').dispatchEvent(new Event('click'));
    await tick(); await tick();
    const downloaded = h.requests.filter((request) => request.url.includes('/content?')).at(-1);
    const downloadQuery = new URL(downloaded.url, 'http://localhost').searchParams;
    assert.equal(downloadQuery.get('speakers'), '1');
    assert.deepEqual(JSON.parse(downloadQuery.get('speakerNames')), { speaker_0: 'Later name' });
    const sidecar = { ...exported.subtitles, delivery: 'sidecar', speakerNames: { ...exported.subtitles.speakerNames } };
    const bundling = h.controller.bundleResult({ blob: new Blob(['video']), fileName: 'video.mp4' }, sidecar);
    sidecar.speakerNames.speaker_0 = 'Changed after ZIP started';
    const zipped = await bundling;
    assert.equal(zipped.mimeType, 'application/zip');
    for (const request of h.requests.filter((request) => request.url.includes('/content?')).slice(-2)) {
      const query = new URL(request.url, 'http://localhost').searchParams;
      assert.deepEqual(JSON.parse(query.get('speakerNames')), { speaker_0: 'Original name' });
      assert.equal(query.get('speakers'), '1');
    }
  } finally { h.restore(); }
});

test('regeneration clears names even for the same cached ID; deleting removes the fields and overrides', async () => {
  const h = harness(diarizedRoute);
  try {
    await generate(h); toggleLabels(h, true);
    const oldInput = editName(h, 'speaker_0', 'Cached name');
    await generate(h);
    assert.equal(h.controller.selection().speakerNames, undefined);
    assert.notEqual(h.speakerInput('speaker_0'), oldInput);
    assert.equal(h.speakerInput('speaker_0').value, '');
    assert.equal(h.get('#subtitleOverlayBottom').textContent, 'Hablante 1: Hello');
    // Replaced fields no longer retain live input listeners.
    oldInput.value = 'Orphan'; oldInput.dispatchEvent(new Event('input'));
    assert.equal(h.controller.selection().speakerNames, undefined);
    editName(h, 'speaker_0', 'New name');
    h.get('#subtitleDelete').dispatchEvent(new Event('click'));
    assert.equal(h.controller.selection().speakerNames, undefined);
    assert.equal(h.get('#subtitleSpeakerNameFields').children.length, 0);
    assert.ok(h.get('#subtitleSpeakerNames').classList.contains('is-hidden'));
  } finally { h.restore(); }
});

test('names reject control characters and excessive lengths, accept literal markup, and handle prototype-like IDs', async () => {
  const unusual = { ...diarizedSubtitle, cues: [{ ...diarizedSubtitle.cues[0], speakerId: '__proto__' }, { ...diarizedSubtitle.cues[1], speakerId: 'constructor' }] };
  let mediaBusy = false;
  const h = harness(async (url, options) => url === `/api/subtitles/${subtitle.id}` ? json(unusual) : diarizedRoute(url, options), { isMediaBusy: () => mediaBusy });
  try {
    await generate(h); toggleLabels(h, true);
    assert.equal(h.get('#subtitleOverlayBottom').textContent, 'Hablante 1: Hello');
    const input = editName(h, '__proto__', '<b>Alice</b> & Co');
    assert.equal(h.get('#subtitleOverlayBottom').textContent, '<b>Alice</b> & Co: Hello');
    assert.equal(h.get('#subtitleSpeakerNameFields').children[0].children[0].textContent, '__proto__');
    assert.equal(Object.getPrototypeOf(h.controller.selection().speakerNames), Object.prototype);
    assert.equal(Object.hasOwn(h.controller.selection().speakerNames, '__proto__'), true);
    editName(h, '__proto__', 'Bad\nName');
    assert.equal(input.value, '<b>Alice</b> & Co');
    assert.equal(h.messages.length, 1);
    editName(h, '__proto__', 'x'.repeat(81));
    assert.equal(input.value, '<b>Alice</b> & Co'); assert.equal(h.messages.length, 2);
    const eightyEmoji = '🙂'.repeat(80);
    editName(h, '__proto__', eightyEmoji);
    assert.equal(input.value, eightyEmoji);
    assert.equal(h.controller.selection().speakerNames.__proto__, eightyEmoji);
    editName(h, '__proto__', '🙂'.repeat(81));
    assert.equal(input.value, eightyEmoji); assert.equal(h.messages.length, 3);
    mediaBusy = true; h.controller.sync(); assert.equal(input.disabled, true);
    mediaBusy = false; h.controller.sync(); assert.equal(input.disabled, false);
  } finally { h.restore(); }
});
