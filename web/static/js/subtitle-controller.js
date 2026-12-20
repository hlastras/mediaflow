import {
  activeSubtitleCues, subtitleFileName, subtitleMatchesSnapshot,
  subtitleSnapshotKey, subtitleTrackSelection, validateSubtitleSelection, normalizeSpeakerNames,
} from './subtitle-contract.js';

export function createSubtitleController({ workspace, player, getSnapshot, prepareAudio, isMediaBusy, onChange, onMessage }) {
  const $ = (selector) => document.querySelector(selector);
  const lifetime = new AbortController();
  let capabilities = null;
  let original = null;
  let translation = null;
  let activeJob = '';
  let operation = null;
  let generation = 0;
  let busy = false;
  let destroyed = false;
  let message = 'Consultando servicios de subtítulos…';
  let error = false;
  let delivery = 'none';
  let choice = 'original';
  let originalPosition = 'bottom';
  let speakerNames = Object.freeze({});
  let speakerFieldsKey = null;
  let speakerFieldsLifetime = null;
  lifetime.signal.addEventListener('abort', () => speakerFieldsLifetime?.abort(), { once: true });
  const speakerInputs = new Map();
  const localURLs = new Set();
  const resultIDs = new Set();

  async function request(url, options = {}) {
    const response = await fetch(url, { ...options, signal: options.signal || lifetime.signal });
    if (!response.ok) {
      let payload;
      try { payload = await response.json(); } catch (_) {}
      throw Object.assign(new Error(payload?.message || payload?.error?.message || 'No se pudo completar la operación de subtítulos.'), { code: payload?.code || payload?.error?.code });
    }
    return response;
  }

  function fresh(document) { return subtitleMatchesSnapshot(document, getSnapshot()); }
  function tracks() { return subtitleTrackSelection(original, translation, choice, originalPosition); }
  function selection() {
    const names = normalizeSpeakerNames(speakerNames);
    return {
      delivery, tracks: delivery === 'none' ? [] : tracks(),
      showSpeakerLabels: Boolean($('#subtitleSpeakerLabels')?.checked),
      ...(Object.keys(names).length ? { speakerNames: names } : {}),
    };
  }
  function setMessage(text, failed = false) { message = text; error = failed; render(); }
  function notify() { render(); onChange?.(); }
  function selectedProvider() { return capabilities?.providers?.find((provider) => provider.id === $('#subtitleProvider')?.value); }
  function canTranslate() { return capabilities?.translation?.enabled && fresh(original); }
  function sourceReady() { return getSnapshot()?.hasAudio !== false && Boolean(subtitleSnapshotKey(getSnapshot())) && player.readyState >= 1; }

  function render() {
    if (destroyed) return;
    const stale = Boolean(original && !fresh(original));
    const mediaBusy = Boolean(isMediaBusy?.());
    const available = Boolean(capabilities?.providers?.some((provider) => provider.enabled));
    const uiMessage = $('#subtitleStatus');
    const noAudio = getSnapshot()?.hasAudio === false;
    if (uiMessage) {
      uiMessage.textContent = noAudio ? 'Este medio no contiene una pista de audio para transcribir.' : stale && !busy ? 'El rango o la pista ha cambiado. Regenera los subtítulos para este corte.' : message;
      uiMessage.classList.toggle('is-error', error || stale);
      uiMessage.setAttribute('aria-busy', String(busy));
    }
    $('#subtitleUnavailable')?.classList.toggle('is-hidden', available);
    $('#subtitleGenerate')?.toggleAttribute('disabled', !available || !sourceReady() || busy || isMediaBusy?.());
    if ($('#subtitleGenerate')) $('#subtitleGenerate').textContent = original ? 'Regenerar subtítulos' : 'Generar subtítulos';
    $('#subtitleProvider')?.toggleAttribute('disabled', busy || !available);
    const diarize = $('#subtitleDiarization');
    const provider = selectedProvider();
    if (diarize) {
      diarize.disabled = busy || !provider?.enabled || !provider?.diarization;
      if (!provider?.diarization) diarize.checked = false;
    }
    $('#subtitleTranslate')?.toggleAttribute('disabled', busy || mediaBusy || !canTranslate());
    $('#subtitleTargetLanguage')?.toggleAttribute('disabled', busy || !capabilities?.translation?.enabled);
    $('#subtitleCancel')?.classList.toggle('is-hidden', !busy);
    $('#subtitleResults')?.classList.toggle('is-hidden', !original);
    $('#subtitleDelete')?.toggleAttribute('disabled', busy || mediaBusy || !original);
    $('#subtitleDownloadOriginal')?.toggleAttribute('disabled', !original);
    $('#subtitleDownloadTranslated')?.classList.toggle('is-hidden', !translation);
    $('#subtitleSpeakerLabels')?.closest('label')?.classList.toggle('is-hidden', !original?.diarization);
    renderSpeakerNames({ disabled: busy || mediaBusy || stale });
    $('#subtitleOriginalMeta') && ($('#subtitleOriginalMeta').textContent = original ? `${original.language || 'Idioma detectado'} · ${original.cues?.length || 0} bloques${stale ? ' · Desactualizados' : ''}` : '');
    $('#subtitleTranslatedMeta') && ($('#subtitleTranslatedMeta').textContent = translation ? `Traducción: ${translation.language} · ${translation.cues?.length || 0} bloques` : '');
    for (const select of [$('#subtitleTrackChoice'), $('#exportSubtitleTracks')]) {
      if (!select) continue;
      select.value = choice;
      for (const option of select.options) option.disabled = option.value !== 'original' && !translation;
      select.disabled = busy || mediaBusy || !original || stale;
    }
    for (const select of [$('#subtitleDelivery'), $('#exportSubtitleDelivery')]) {
      if (!select) continue;
      select.value = delivery;
      select.disabled = busy || mediaBusy;
      for (const option of select.options) {
        option.disabled = option.value !== 'none' && (!original || stale || (option.value === 'burn' && getSnapshot()?.mediaType === 'audio'));
      }
    }
    for (const select of [$('#subtitleOriginalPosition'), $('#exportSubtitlePosition')]) {
      if (!select) continue;
      select.value = originalPosition;
      select.disabled = busy || mediaBusy || !original || stale;
    }
    const exportVisible = Boolean(workspace.isConnected && $('#trimWorkspace') === workspace);
    $('#exportSubtitleSettings')?.classList.toggle('is-hidden', !exportVisible);
    const exportNote = $('#exportSubtitleNote');
    if (exportNote) exportNote.textContent = stale
      ? 'Subtítulos desactualizados. Regenera o elige «Sin subtítulos».'
      : delivery === 'burn'
        ? 'MP4 H.264/AAC y corte preciso. Dos idiomas ocupan posiciones opuestas.'
        : delivery === 'sidecar'
          ? 'Descarga un ZIP con el medio y los SRT. La posición depende del reproductor. Un corte de vídeo utiliza el modo preciso.'
          : 'El archivo se exportará sin subtítulos.';
    const footer = $('#subtitleSummary');
    if (footer) footer.textContent = busy ? 'Generando subtítulos…' : stale ? 'Subtítulos desactualizados' : original ? `${original.language || 'Original'}${translation ? ` + ${translation.language}` : ''}` : 'Sin subtítulos';
    renderPreview();
  }

  function renderPreview() {
    for (const position of ['top', 'bottom']) {
      const element = $(`#subtitleOverlay${position === 'top' ? 'Top' : 'Bottom'}`);
      if (!element) continue;
      const document = tracks().find((track) => track.position === position);
      const item = [original, translation].find((result) => result?.id === document?.subtitleId);
      const texts = item && fresh(item) ? activeSubtitleCues(item, Math.round(player.currentTime * 1000)).map((cue) => {
        const label = $('#subtitleSpeakerLabels')?.checked && cue.speakerId ? `${speakerLabel(cue.speakerId)}: ` : '';
        return label + cue.text;
      }) : [];
      element.textContent = texts.join('\n');
      element.classList.toggle('is-hidden', texts.length === 0 || player.classList.contains('is-hidden'));
    }
  }

  function speakerIDs() {
    return [...new Set((original?.cues || []).map((cue) => cue.speakerId).filter(Boolean))];
  }

  function defaultSpeakerLabel(id) {
    return `Hablante ${Math.max(0, speakerIDs().indexOf(id)) + 1}`;
  }

  function speakerNameOverride(id) {
    return Object.hasOwn(speakerNames, id) ? speakerNames[id] : '';
  }

  function speakerLabel(id) {
    return speakerNameOverride(id) || defaultSpeakerLabel(id);
  }

  function resetSpeakerNames() {
    speakerNames = Object.freeze({});
    // A regeneration may return the same cached document ID and revision.
    // Reset the field identity as well so old names cannot remain in the inputs.
    speakerFieldsKey = null;
  }

  function renderSpeakerNames({ disabled }) {
    const editor = $('#subtitleSpeakerNames');
    const fields = $('#subtitleSpeakerNameFields');
    if (!editor || !fields) return;
    const visible = Boolean(original?.diarization && $('#subtitleSpeakerLabels')?.checked);
    editor.classList.toggle('is-hidden', !visible);
    editor.setAttribute('aria-hidden', String(!visible));
    const ids = speakerIDs();
    const key = JSON.stringify([original?.id, original?.revision, ids]);
    if (key !== speakerFieldsKey) {
      speakerFieldsKey = key;
      speakerFieldsLifetime?.abort();
      speakerFieldsLifetime = new AbortController();
      speakerInputs.clear();
      const fragment = document.createDocumentFragment();
      for (const id of ids) {
        const label = document.createElement('label');
        label.className = 'subtitle-speaker-name-field';
        const identifier = document.createElement('span');
        identifier.className = 'subtitle-speaker-id mono';
        identifier.textContent = id;
        const input = document.createElement('input');
        input.type = 'text';
        // Native maxlength counts UTF-16 units; the validator limits names to
        // 80 Unicode code points, each of which can require two units.
        input.maxLength = 160;
        input.autocomplete = 'off';
        input.placeholder = defaultSpeakerLabel(id);
        input.value = speakerNameOverride(id);
        input.setAttribute('aria-label', `Nombre para ${id}`);
        input.addEventListener('input', () => {
          try {
            const names = { ...speakerNames, [id]: input.value };
            speakerNames = normalizeSpeakerNames(names);
            // Keep the raw input and its caret; trimming is applied to usage.
            notify();
          } catch (failure) {
            input.value = speakerNameOverride(id);
            onMessage?.(failure.message);
          }
        }, { signal: speakerFieldsLifetime.signal });
        label.append(identifier, input);
        fragment.append(label);
        speakerInputs.set(id, input);
      }
      fields.replaceChildren(fragment);
    }
    for (const input of speakerInputs.values()) input.disabled = disabled;
  }

  function subtitleContentURL(id, selected) {
    const parameters = new URLSearchParams({ format: 'srt' });
    if (selected.showSpeakerLabels) {
      parameters.set('speakers', '1');
      const names = normalizeSpeakerNames(selected.speakerNames);
      if (Object.keys(names).length) parameters.set('speakerNames', JSON.stringify(names));
    }
    return `/api/subtitles/${encodeURIComponent(id)}/content?${parameters}`;
  }

  async function poll(job, signal, token) {
    activeJob = job.id || job.jobId;
    if (!activeJob) throw new Error('El servidor no devolvió un trabajo de subtítulos.');
    while (!['done', 'error', 'cancelled'].includes(job.state)) {
      if (token !== generation || signal.aborted) throw new DOMException('Cancelado', 'AbortError');
      setMessage(job.message || ({ pending: 'Trabajo en cola…', running: 'Procesando subtítulos…' }[job.state] || 'Procesando subtítulos…'));
      await new Promise((resolve, reject) => {
        const abort = () => { clearTimeout(timer); reject(new DOMException('Cancelado', 'AbortError')); };
        const timer = setTimeout(() => { signal.removeEventListener('abort', abort); resolve(); }, 900);
        signal.addEventListener('abort', abort, { once: true });
      });
      job = await (await request(`/api/subtitle-jobs/${encodeURIComponent(activeJob)}`, { signal })).json();
    }
    if (job.state !== 'done') throw new Error(job.error?.message || (job.state === 'cancelled' ? 'La generación se ha cancelado.' : 'No se pudieron generar los subtítulos.'));
    if (!job.subtitleId) throw new Error('El trabajo terminó sin un documento de subtítulos.');
    return (await request(`/api/subtitles/${encodeURIComponent(job.subtitleId)}`, { signal })).json();
  }

  async function run(kind) {
    if (busy || destroyed) return;
    if (isMediaBusy?.()) { onMessage?.('Espera a que termine la preparación o exportación del medio.'); return; }
    if (kind === 'translate' && !canTranslate()) return;
    const snapshot = getSnapshot();
    if (snapshot?.hasAudio === false) { setMessage('Este medio no contiene una pista de audio para transcribir.', true); return; }
    if (!subtitleSnapshotKey(snapshot)) { setMessage('Selecciona un rango de audio válido antes de generar.', true); return; }
    busy = true;
    operation = new AbortController();
    const signal = operation.signal;
    const token = ++generation;
    const oldOriginal = original;
    const provider = selectedProvider();
    const fields = kind === 'translate'
      ? { version: 1, operation: kind, subtitleId: original.id, revision: original.revision, targetLanguage: $('#subtitleTargetLanguage').value, requestId: crypto.randomUUID() }
      : { version: 1, operation: kind, source: snapshot.source, range: snapshot.range, provider: provider?.id, diarization: Boolean($('#subtitleDiarization')?.checked), sourceLanguage: 'auto', requestId: crypto.randomUUID() };
    setMessage(kind === 'translate' ? 'Traduciendo y validando bloques y tiempos…' : 'Preparando el audio del fragmento…');
    onChange?.();
    try {
      let body = JSON.stringify(fields);
      let headers = { 'Content-Type': 'application/json' };
      if (kind === 'transcribe' && capabilities.processingMode === 'client') {
        const blob = await prepareAudio(snapshot, { signal, maxAudioBytes: capabilities.maxAudioBytes, onStatus: ({ message: text }) => text && setMessage(text) });
        if (signal.aborted) throw new DOMException('Cancelado', 'AbortError');
        if (!blob?.size || blob.size > capabilities.maxAudioBytes) throw new Error('El audio preparado supera el tamaño permitido. Selecciona un fragmento más corto.');
        body = new FormData();
        body.append('request', JSON.stringify(fields));
        body.append('audio', blob, 'fragmento.mp3');
        headers = {};
      }
      const job = await (await request('/api/subtitle-jobs', { method: 'POST', body, headers, signal })).json();
      const document = await poll(job, signal, token);
      resultIDs.add(document.id);
      if (token !== generation || signal.aborted || destroyed) return;
      if (kind === 'transcribe') {
        original = document;
        resetSpeakerNames();
        translation = null;
        choice = 'original';
      } else if (original === oldOriginal) {
        translation = document;
        choice = 'both';
      }
      // Old responses remain visible as stale; they can never enable an export for a new range.
      setMessage(fresh(document) ? 'Subtítulos listos. Puedes previsualizarlos y descargarlos.' : 'El resultado pertenece al rango anterior. Regenera para la selección actual.');
    } catch (failure) {
      if (token === generation && !destroyed) setMessage(signal.aborted ? 'Generación cancelada.' : failure.message, !signal.aborted);
    } finally {
      if (token === generation) { busy = false; activeJob = ''; operation = null; notify(); }
    }
  }

  function cancel() {
    generation += 1;
    operation?.abort();
    if (activeJob) fetch(`/api/subtitle-jobs/${encodeURIComponent(activeJob)}`, { method: 'DELETE', keepalive: true }).catch(() => {});
    busy = false; activeJob = ''; operation = null;
    setMessage('Generación cancelada.'); onChange?.();
  }

  async function download(document) {
    if (!document) return;
    try {
      const selected = selection();
      const result = await request(subtitleContentURL(document.id, selected));
      const blob = await result.blob();
      const url = URL.createObjectURL(blob); localURLs.add(url);
      const anchor = window.document.createElement('a');
      anchor.href = url; anchor.download = subtitleFileName(document);
      window.document.body.appendChild(anchor); anchor.click(); anchor.remove();
      setTimeout(() => { URL.revokeObjectURL(url); localURLs.delete(url); }, 1000);
    } catch (failure) { onMessage?.(failure.message); }
  }

  function listen(selector, event, handler) { $(selector)?.addEventListener(event, handler, { signal: lifetime.signal }); }
  listen('#subtitleGenerate', 'click', () => run('transcribe'));
  listen('#subtitleTranslate', 'click', () => run('translate'));
  listen('#subtitleCancel', 'click', cancel);
  listen('#subtitleProvider', 'change', render);
  listen('#subtitleDownloadOriginal', 'click', () => download(original));
  listen('#subtitleDownloadTranslated', 'click', () => download(translation));
  listen('#subtitleDelete', 'click', () => {
    for (const id of resultIDs) fetch(`/api/subtitles/${encodeURIComponent(id)}`, { method: 'DELETE', keepalive: true }).catch(() => {});
    resultIDs.clear(); original = null; translation = null; delivery = 'none'; choice = 'original';
    resetSpeakerNames();
    setMessage('Subtítulos eliminados.'); notify();
  });
  for (const selector of ['#subtitleDelivery', '#exportSubtitleDelivery']) listen(selector, 'change', (event) => { delivery = event.target.value; notify(); });
  for (const selector of ['#subtitleTrackChoice', '#exportSubtitleTracks']) listen(selector, 'change', (event) => { choice = event.target.value; notify(); });
  for (const selector of ['#subtitleOriginalPosition', '#exportSubtitlePosition']) listen(selector, 'change', (event) => { originalPosition = event.target.value; notify(); });
  listen('#subtitleSpeakerLabels', 'change', notify);
  for (const event of ['timeupdate', 'seeked', 'play', 'pause']) player.addEventListener(event, renderPreview, { signal: lifetime.signal });
  render();
  request('/api/subtitle-capabilities').then((response) => response.json()).then((result) => {
    if (destroyed) return;
    capabilities = result;
    const select = $('#subtitleProvider'); select?.replaceChildren();
    for (const provider of result.providers || []) {
      const label = `${provider.id === 'groq' ? 'Groq · rápido' : 'OpenRouter · ElevenLabs'}${!provider.enabled ? ' · No configurado' : ''}`;
      const option = new Option(label, provider.id, false, provider.enabled && !select.value);
      option.disabled = !provider.enabled; select?.add(option);
    }
    const enabled = result.providers?.find((provider) => provider.enabled);
    if (enabled && select) select.value = enabled.id;
    else if (select) { select.add(new Option('No hay proveedores configurados', 'unconfigured', true, true)); select.value = 'unconfigured'; }
    const languages = $('#subtitleTargetLanguage'); languages?.replaceChildren();
    for (const language of result.targetLanguages || []) languages?.add(new Option(language.label, language.code, false, language.code === 'es'));
    setMessage(enabled ? 'El idioma se detecta automáticamente. Genera los subtítulos del fragmento seleccionado.' : 'Proveedor no configurado: define las claves y modelos de transcripción para habilitar este panel.');
    $('#subtitleTranslationHelp') && ($('#subtitleTranslationHelp').textContent = result.translation?.enabled ? 'La traducción conserva los bloques y los tiempos del original.' : 'Traducción no configurada. Define la clave y el modelo de texto de OpenRouter.');
    notify();
  }).catch((failure) => { if (!destroyed) {
    if ($('#subtitleUnavailableTitle')) $('#subtitleUnavailableTitle').textContent = 'Servicio de subtítulos no disponible';
    setMessage(failure.message, true);
  } });

  return {
    sync: render,
    isBusy: () => busy,
    hasResults: () => Boolean(original),
    selection,
    exportSelection() {
      if (busy && delivery !== 'none') throw new Error('Espera a que termine la generación de subtítulos.');
      return validateSubtitleSelection(selection(), [original, translation], getSnapshot(), getSnapshot()?.mediaType);
    },
    async prepareExport({ width, height } = {}) {
      const selected = this.exportSelection();
      const snapshot = getSnapshot();
      const selectedDocument = [original, translation].find((item) => item?.id === selected.tracks[0]?.subtitleId);
      const result = { subtitles: selected, subtitleSource: snapshot?.source, subtitleRangeKey: selectedDocument?.rangeKey || '' };
      if (selected.delivery === 'burn') {
        const response = await request('/api/subtitle-render-plans', {
          method: 'POST', headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify({ version: 1, source: snapshot.source, range: snapshot.range, rangeKey: result.subtitleRangeKey, width, height, subtitles: selected }),
        });
        const plan = await response.json();
        if (!plan.assText) throw new Error('El servidor no devolvió el plan de subtítulos.');
        if (!subtitleMatchesSnapshot(selectedDocument, getSnapshot())) throw new Error('El rango o la pista ha cambiado durante la preparación. Vuelve a exportar.');
        result.subtitleASS = plan.assText;
      }
      return result;
    },
    async bundleResult(result, selected, signal, onProgress) {
      if (selected?.delivery !== 'sidecar') return result;
      const contentSelection = {
        showSpeakerLabels: selected.showSpeakerLabels,
        speakerNames: normalizeSpeakerNames(selected.speakerNames),
      };
      const subtitles = [];
      for (const track of selected.tracks) {
        const document = [original, translation].find((item) => item?.id === track.subtitleId);
        if (!document) throw new Error('La pista de subtítulos ya no está disponible.');
        const response = await request(subtitleContentURL(track.subtitleId, contentSelection), { signal });
        subtitles.push({ blob: await response.blob(), fileName: subtitleFileName(document) });
      }
      const { createDownloadBundle } = await import('./download-bundle.js');
      return createDownloadBundle({ media: result, subtitles, signal, onProgress });
    },
    destroy() {
      if (destroyed) return;
      cancel(); destroyed = true; lifetime.abort();
      for (const url of localURLs) URL.revokeObjectURL(url);
      localURLs.clear();
      // Cached documents can be reused by another tab. Only explicit deletion
      // removes them; abandoning this editor leaves cleanup to the server TTL.
      resultIDs.clear();
      $('#exportSubtitleSettings')?.classList.add('is-hidden');
    },
  };
}
