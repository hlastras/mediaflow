(() => {
  'use strict';

  const state = {
    formats: [],
    outputs: [],
    metadata: null,
    exportContext: null,
    pendingDownloadJob: null,
    lastDownloadFields: null,
    lastDownloadOutput: null,
    localMedia: null,
    remoteSource: null,
    clientLocalSession: null,
    pendingClientDownload: null,
    clientExportController: null,
    clientMediaProcessor: null,
    clientExportPlan: null,
    remotePreviewObjectURL: null,
    remoteAudioPreviewObjectURL: null,
    trim: null,
    subtitles: null,
    remotePreviewBusy: false,
    processingMode: document.documentElement.dataset.processingMode === 'client' ? 'client' : 'server',
  };

  const $ = (selector, root = document) => root.querySelector(selector);
  const $$ = (selector, root = document) => Array.from(root.querySelectorAll(selector));
  const wait = (ms) => new Promise((resolve) => window.setTimeout(resolve, ms));
  let clientExportPolicyPromise = null;
  let exportContractPromise = null;
  let clientExportPlanRequest = 0;

  function loadClientExportPolicy() {
    if (!clientExportPolicyPromise) clientExportPolicyPromise = import('/static/js/client-export-policy.js?v=audio-precision-1');
    return clientExportPolicyPromise;
  }

  function loadExportContract() {
    if (!exportContractPromise) exportContractPromise = import('/static/js/export-contract.js?v=phase7-1');
    return exportContractPromise;
  }

  function clamp(value, min, max) {
    return Math.max(min, Math.min(max, value));
  }

  function setTheme(theme) {
    const root = document.documentElement;
    const resolved = theme === 'light' ? 'light' : 'dark';
    if (resolved === 'light') root.setAttribute('data-theme', 'light');
    else root.removeAttribute('data-theme');
    try { localStorage.setItem('mf_theme', resolved); } catch (_) {}
    const icon = $('#themeIcon');
    if (icon) {
      if (resolved === 'light') {
        icon.innerHTML = '<circle cx="12" cy="12" r="4"></circle><path d="M12 2v2M12 20v2M4.93 4.93l1.42 1.42M17.66 17.66l1.41 1.41M2 12h2M20 12h2M4.93 19.07l1.42-1.42M17.66 6.34l1.41-1.41"></path>';
      } else {
        icon.innerHTML = '<path d="M21 12.79A9 9 0 1 1 11.21 3 7 7 0 0 0 21 12.79Z"></path>';
      }
    }
    document.dispatchEvent(new CustomEvent('mediaflow:themechange'));
  }

  function initTheme() {
    let saved = null;
    try { saved = localStorage.getItem('mf_theme'); } catch (_) {}
    const prefersDark = window.matchMedia?.('(prefers-color-scheme: dark)').matches;
    setTheme(saved || (prefersDark ? 'dark' : 'light'));
    const button = $('#themeToggleBtn');
    if (button && !button.dataset.wired) {
      button.dataset.wired = 'true';
      button.addEventListener('click', () => {
        setTheme(document.documentElement.hasAttribute('data-theme') ? 'dark' : 'light');
      });
    }
  }

  function initBrandWaves(root = document) {
    $$('[data-brand-wave]', root).forEach((container) => {
      if (container.dataset.drawn) return;
      container.dataset.drawn = 'true';
      const count = container.classList.contains('thumbnail-wave') ? 48 : 72;
      const fragment = document.createDocumentFragment();
      for (let i = 0; i < count; i += 1) {
        const bar = document.createElement('i');
        const sample = Math.abs(
          Math.sin(i * 0.83 + 1.2) * 0.58 +
          Math.sin(i * 0.31 + 3.24) * 0.34 +
          Math.sin(i * 2.3 + 1.2) * 0.16
        );
        bar.style.height = `${Math.round(5 + sample * 46)}px`;
        if (i >= Math.round(count * 0.58) && i < Math.round(count * 0.76)) bar.classList.add('is-accent');
        fragment.appendChild(bar);
      }
      container.appendChild(fragment);
    });
  }

  function sanitizeYouTubeURL(raw) {
    const text = String(raw || '').trim().replace(/^@+/, '');
    if (!text) return text;
    let url;
    try { url = new URL(text); } catch (_) { return text; }
    const host = url.hostname.toLowerCase();
    if ((host.includes('youtube.com') || host.includes('youtu.be')) && url.searchParams.has('list')) {
      url.searchParams.delete('list');
      return url.toString();
    }
    return text;
  }

  function sourceName(raw) {
    try {
      const host = new URL(raw).hostname.replace(/^www\./, '').toLowerCase();
      if (host.includes('youtube') || host === 'youtu.be') return 'YouTube';
      if (host.includes('twitter') || host === 'x.com') return 'Twitter/X';
      if (host.includes('instagram')) return 'Instagram';
      if (host.includes('vimeo')) return 'Vimeo';
      if (host.includes('tiktok')) return 'TikTok';
      return host;
    } catch (_) {
      return 'Origen';
    }
  }

  function showToast(message, kind = 'success', persistent = false) {
    const region = $('#toastRegion');
    if (!region) return;
    const toast = document.createElement('div');
    toast.className = `toast ${kind}`;
    const path = kind === 'error'
      ? '<path d="m21.73 18-8-14a2 2 0 0 0-3.48 0l-8 14A2 2 0 0 0 4 20h16a2 2 0 0 0 1.73-2Z"></path><path d="M12 9v4M12 17h.01"></path>'
      : '<path d="M20 6 9 17l-5-5"></path>';
    toast.innerHTML = `<svg viewBox="0 0 24 24" aria-hidden="true">${path}</svg><span></span>`;
    $('span', toast).textContent = message;
    region.appendChild(toast);
    if (!persistent) window.setTimeout(() => toast.remove(), 4000);
    return toast;
  }

  function initConnectivity() {
    if (document.body.dataset.connectivityWired) return;
    document.body.dataset.connectivityWired = 'true';
    let offlineToast = null;
    window.addEventListener('offline', () => {
      offlineToast = showToast('Sin conexión. Reintentando…', 'error', true);
    });
    window.addEventListener('online', () => {
      offlineToast?.remove();
      offlineToast = null;
      showToast('Conexión restablecida');
    });
  }

  function showModal(modal) {
    const backdrop = $('#modalBackdrop');
    if (!backdrop || !modal) return;
    $$('.modal', backdrop).forEach((item) => item.classList.add('is-hidden'));
    modal.classList.remove('is-hidden');
    backdrop.classList.remove('is-hidden');
    backdrop.setAttribute('aria-hidden', 'false');
    document.body.style.overflow = 'hidden';
    window.setTimeout(() => $('button:not([disabled]), a[href], input:not([disabled]), select:not([disabled])', modal)?.focus(), 0);
  }

  function releasePendingClientDownload(delay = 0) {
    if (!state.pendingClientDownload) return;
    const { url } = state.pendingClientDownload;
    state.pendingClientDownload = null;
    window.setTimeout(() => URL.revokeObjectURL(url), delay);
  }

  function releaseClientLocalSession() {
    state.subtitles?.destroy();
    state.subtitles = null;
    state.remotePreviewBusy = false;
    state.clientExportController?.cancel?.();
    state.clientExportController = null;
    state.clientMediaProcessor?.dispose?.();
    state.clientMediaProcessor = null;
    if (state.remotePreviewObjectURL) {
      URL.revokeObjectURL(state.remotePreviewObjectURL);
      state.remotePreviewObjectURL = null;
    }
    if (state.remoteAudioPreviewObjectURL) {
      URL.revokeObjectURL(state.remoteAudioPreviewObjectURL);
      state.remoteAudioPreviewObjectURL = null;
    }
    releasePendingClientDownload();
    state.clientLocalSession?.release?.();
    state.clientLocalSession = null;
    if (state.localMedia?.clientLocal) state.localMedia = null;
  }

  function releaseRemoteSource() {
    const sourceID = state.remoteSource?.sourceId;
    state.remoteSource = null;
    if (!sourceID) return;
    fetch(`/api/sources/${encodeURIComponent(sourceID)}`, {
      method: 'DELETE',
      keepalive: true,
    }).catch(() => {});
  }

  function closeModal() {
    if ($('#exportModal')?.classList.contains('is-processing')) return;
    const backdrop = $('#modalBackdrop');
    if (!backdrop) return;
    backdrop.classList.add('is-hidden');
    backdrop.setAttribute('aria-hidden', 'true');
    document.body.style.overflow = '';
    $('#exportModal')?.classList.remove('is-processing');
    releasePendingClientDownload(1000);
  }

  function initModalShell() {
    const backdrop = $('#modalBackdrop');
    if (!backdrop || backdrop.dataset.wired) return;
    backdrop.dataset.wired = 'true';
    backdrop.addEventListener('click', (event) => {
      if (event.target === backdrop || event.target.closest('[data-close-modal]')) closeModal();
    });
    document.addEventListener('keydown', (event) => {
      if (event.key !== 'Escape' || backdrop.classList.contains('is-hidden')) return;
      if ($('#exportModal')?.classList.contains('is-processing')) return;
      closeModal();
    });

    $('#advancedToggle')?.addEventListener('click', (event) => {
      const button = event.currentTarget;
      const expanded = button.getAttribute('aria-expanded') === 'true';
      button.setAttribute('aria-expanded', String(!expanded));
      $('#advancedOptions')?.classList.toggle('is-hidden', expanded);
    });

    $$('input[name="exportKind"]').forEach((radio) => {
      radio.addEventListener('change', updateExportKindUI);
    });
    $('#resolutionSelect')?.addEventListener('change', () => {
      if (state.exportContext === 'remote') syncRemoteExportSummary();
      else if (state.remoteSource && !state.localMedia) syncRemoteTrimExportSummary();
      refreshClientExportPlan();
    });
    $('#formatSelect')?.addEventListener('change', () => {
      if (state.exportContext === 'remote') syncRemoteExportSummary();
      else if (state.remoteSource && !state.localMedia) syncRemoteTrimExportSummary();
      else {
        if (state.localMedia?.mediaType === 'video' && $('#formatSelect')?.value === 'original') {
          const fast = $('input[name="exportPrecision"][value="fast"]');
          if (fast) fast.checked = true;
          syncPrecisionUI();
        }
        syncLocalExportSummary();
      }
      refreshClientExportPlan();
    });
    $$('input[name="exportPrecision"]').forEach((radio) => {
      radio.addEventListener('change', () => {
        syncPrecisionUI();
        if (radio.checked && radio.value === 'precise' && state.localMedia?.mediaType === 'video') {
          const compatible = Array.from($('#formatSelect')?.options || []).find((option) => option.value === 'mp4-compatible');
          if (compatible) $('#formatSelect').value = compatible.value;
          syncLocalExportSummary();
        }
        refreshClientExportPlan();
      });
    });
    $('#confirmExportBtn')?.addEventListener('click', confirmExport);
    $('#retryExportBtn')?.addEventListener('click', () => {
      if (state.clientExportController?.retry) {
        state.clientExportController.retry();
      } else if (state.exportContext === 'remote' && state.lastDownloadFields) {
        startRemoteExport(state.lastDownloadFields, state.lastDownloadOutput);
      }
    });
    $('#saveFileBtn')?.addEventListener('click', () => {
      if (state.pendingClientDownload) {
        const result = state.pendingClientDownload;
        const anchor = document.createElement('a');
        anchor.href = result.url;
        anchor.download = result.fileName;
        document.body.appendChild(anchor);
        anchor.click();
        anchor.remove();
        showToast('Archivo guardado');
        closeModal();
        return;
      }
      if (!state.pendingDownloadJob) return;
      const anchor = document.createElement('a');
      anchor.href = `/download/${encodeURIComponent(state.pendingDownloadJob)}`;
      anchor.rel = 'noopener';
      document.body.appendChild(anchor);
      anchor.click();
      window.setTimeout(() => anchor.remove(), 1000);
      showToast('Archivo guardado');
      closeModal();
    });
    $('#cancelExportBtn')?.addEventListener('click', () => state.clientExportController?.cancel?.());
    $('#confirmDiscardBtn')?.addEventListener('click', () => {
      releaseClientLocalSession();
      releaseRemoteSource();
    });
  }

  function resetExportViews() {
    $('#exportOptionsView')?.classList.remove('is-hidden');
    $('#exportProgressView')?.classList.add('is-hidden');
    $('#exportSuccessView')?.classList.add('is-hidden');
    $('#exportErrorView')?.classList.add('is-hidden');
    $('#exportModal')?.classList.remove('is-processing');
    $('#cancelExportBtn')?.classList.add('is-hidden');
    $('#confirmExportBtn')?.removeAttribute('disabled');
    state.clientExportPlan = null;
  }

  function updateExportKindUI() {
    const kind = $('input[name="exportKind"]:checked')?.value || 'video';
    $$('.export-card[data-export-kind]').forEach((card) => {
      card.classList.toggle('is-selected', card.dataset.exportKind === kind);
    });
    const formatSelect = $('#formatSelect');
    const resolutionSelect = $('#resolutionSelect');
    const resolution = resolutionSelect?.closest('label');
    formatSelect?.closest('label')?.classList.remove('is-hidden');
    if (!formatSelect || !resolutionSelect) return;
    const outputs = outputOptionsFor(kind);
    formatSelect.replaceChildren();
    resolutionSelect.replaceChildren();
    if (kind === 'audio') {
      resolution?.classList.add('is-hidden');
      outputs.forEach((output) => {
        const label = `${output.format.toUpperCase()} · ${output.estimatedSize}`;
        formatSelect.add(new Option(label, output.id, false, output.recommended));
      });
    } else {
      resolution?.classList.remove('is-hidden');
      formatSelect.add(new Option('MP4', 'mp4'));
      outputs.forEach((output) => {
        const label = `${output.quality} · ${output.estimatedSize}`;
        resolutionSelect.add(new Option(label, output.id, false, output.recommended));
      });
    }
    syncRemoteExportSummary();
    refreshClientExportPlan();
  }

  function parseFormats() {
    const rows = $$('#formatsBody tr[data-kind]');
    return rows.map((row) => {
      const cells = $$('td', row).map((cell) => cell.textContent.trim());
      const ext = (cells[2] || '').toLowerCase();
      const rawKind = row.dataset.kind;
      const inferredKind = rawKind === 'unknown'
        ? (['mp3', 'wav', 'm4a', 'aac', 'opus', 'ogg', 'flac'].includes(ext) ? 'audio' : 'video')
        : rawKind;
      return {
        row,
        kind: inferredKind,
        id: row.dataset.id,
        input: $('input[type="radio"]', row),
        ext,
        resolution: cells[3] || '',
        size: cells[4] || '',
        tbr: cells[5] || '',
        vcodec: cells[7] || '',
        acodec: cells[9] || '',
        abr: cells[10] || '',
        info: cells[12] || '',
        language: row.dataset.language || '',
        languagePreference: Number(row.dataset.languagePreference) || 0,
        original: row.dataset.original === 'true',
        autoDubbed: row.dataset.autoDubbed === 'true',
        videoCodec: row.dataset.videoCodec || '',
        audioCodec: row.dataset.audioCodec || '',
        clientProcessable: row.dataset.clientProcessable !== 'false',
        incompatibilityCode: row.dataset.incompatibilityCode || '',
      };
    });
  }

  function outputOptionFromElement(element) {
    return {
      id: element.dataset.optionId || '',
      kind: element.dataset.outputKind || '',
      format: element.dataset.outputFormat || '',
      resolution: element.dataset.outputResolution || '',
      quality: element.dataset.outputQuality || '',
      estimatedBytes: Number(element.dataset.estimatedBytes) || 0,
      estimatedSize: element.dataset.estimatedSize || 'No disponible',
      approximate: element.dataset.approximate === 'true',
      recommended: element.dataset.recommended === 'true',
      trackKey: element.dataset.trackKey || '',
      videoCodec: element.dataset.videoCodec || 'none',
      audioCodec: element.dataset.audioCodec || 'none',
    };
  }

  function parseOutputOptions(selector = '#formatsBody tr[data-output-option]') {
    return $$(selector).map(outputOptionFromElement).filter((output) => output.id && output.kind && output.format);
  }

  function parseMediaMetadata() {
    const element = $('#mediaMetadata');
    if (!element) return null;
    const durationSeconds = Number(element.dataset.durationSeconds);
    return {
      sourceId: element.dataset.sourceId || '',
      title: element.dataset.title?.trim() || 'Medio analizado',
      thumbnailUrl: element.dataset.thumbnailUrl?.trim() || '',
      durationSeconds: Number.isFinite(durationSeconds) && durationSeconds > 0 ? durationSeconds : 0,
      mediaType: element.dataset.mediaType === 'audio' ? 'audio' : 'video',
      sourceName: element.dataset.sourceName?.trim() || sourceName($('#urlInput')?.value),
      width: Number(element.dataset.width) || 0,
      height: Number(element.dataset.height) || 0,
      rejectedFormats: Number(element.dataset.rejectedFormats) || 0,
      previewJobId: element.dataset.previewJobId || '',
      previewArtifactId: element.dataset.previewArtifactId || '',
      audioPreviewJobId: element.dataset.audioPreviewJobId || '',
      audioPreviewArtifactId: element.dataset.audioPreviewArtifactId || '',
      previewHasAudio: element.dataset.previewHasAudio === 'true',
      expiresAt: element.dataset.expiresAt || '',
    };
  }

  function applyMediaMetadata(metadata) {
    const resolved = metadata || {
      title: 'Medio analizado',
      thumbnailUrl: '',
      durationSeconds: 0,
      mediaType: selectedFormat('video') ? 'video' : 'audio',
      sourceName: sourceName($('#urlInput')?.value),
    };
    const mediaTypeLabel = resolved.mediaType === 'audio' ? 'audio' : 'vídeo';
    const durationLabel = resolved.durationSeconds > 0
      ? secondsToClock(resolved.durationSeconds, resolved.durationSeconds >= 3600)
      : '';

    const title = $('#mediaCardTitle');
    if (title) title.textContent = resolved.title;
    const source = $('#sourceBadge');
    if (source) source.textContent = resolved.sourceName;
    const meta = $('#mediaMeta');
    if (meta) meta.textContent = [durationLabel, mediaTypeLabel].filter(Boolean).join(' · ');

    const duration = $('#mediaDuration');
    if (duration) {
      duration.textContent = durationLabel;
      duration.classList.toggle('is-hidden', !durationLabel);
    }

    const thumbnail = $('#mediaThumbnail');
    const image = $('#mediaThumbnailImage');
    thumbnail?.classList.remove('has-thumbnail');
    thumbnail?.classList.toggle('is-portrait', Number(resolved.height) > Number(resolved.width));
    if (!image) return;
    image.onload = () => {
      image.classList.remove('is-hidden');
      thumbnail?.classList.add('has-thumbnail');
    };
    image.onerror = () => {
      image.classList.add('is-hidden');
      thumbnail?.classList.remove('has-thumbnail');
    };
    if (resolved.thumbnailUrl) {
      image.alt = `Miniatura de ${resolved.title}`;
      image.src = resolved.thumbnailUrl;
    } else {
      image.removeAttribute('src');
      image.alt = '';
      image.classList.add('is-hidden');
    }

    if (state.processingMode === 'client' && resolved.rejectedFormats > 0) {
      const proxy = $('#proxyState');
      const strong = $('strong', proxy);
      const small = $('small', proxy);
      if (strong) strong.textContent = 'Calidad compatible con este navegador';
      if (small) {
        const count = resolved.rejectedFormats;
        small.textContent = `${count} ${count === 1 ? 'variante AV1 se ha omitido' : 'variantes AV1 se han omitido'} antes de seleccionar la mejor calidad.`;
      }
    }
  }

  function selectedFormat(kind) {
    const candidates = state.formats.filter((format) => {
      if (kind === 'video') return format.kind === 'video' || format.kind === 'av';
      return format.kind === 'audio';
    });
    return candidates.find((format) => format.input?.checked) || candidates[0] || null;
  }

  function formatByID(id) {
    return state.formats.find((format) => format.id === id) || null;
  }

  function numericRate(value) {
    return Number.parseFloat(String(value || '').replace(/[^\d.]/g, '')) || 0;
  }

  function videoResolutionKey(format) {
    return String(format?.resolution || format?.id || '').replace(/\s*@.*$/, '').trim();
  }

  function videoResolutionHeight(format) {
    const match = videoResolutionKey(format).match(/\d+\s*x\s*(\d+)/i);
    return match ? Number.parseInt(match[1], 10) || 0 : 0;
  }

  function videoQualityFormats() {
    const grouped = new Map();
    state.formats.filter((format) => format.kind === 'video' || format.kind === 'av').forEach((format) => {
      const key = videoResolutionKey(format);
      const current = grouped.get(key);
      if (!current || format.input?.checked || (!current.input?.checked && numericRate(format.tbr) > numericRate(current.tbr))) {
        grouped.set(key, format);
      }
    });
    return Array.from(grouped.values()).sort((left, right) => {
      return videoResolutionHeight(right) - videoResolutionHeight(left) || numericRate(right.tbr) - numericRate(left.tbr);
    });
  }

  function audioTrackKey(format) {
    if (format.kind !== 'audio') return 'embedded';
    return format.language || 'und';
  }

  function audioTracks() {
    const dedicatedAudio = state.formats.filter((format) => format.kind === 'audio');
    const candidates = dedicatedAudio.length
      ? dedicatedAudio
      : state.formats.filter((format) => format.kind === 'video' || format.kind === 'av');
    const grouped = new Map();
    candidates.forEach((format) => {
      const key = audioTrackKey(format);
      const track = grouped.get(key) || { key, formats: [] };
      track.formats.push(format);
      grouped.set(key, track);
    });
    return Array.from(grouped.values()).sort((left, right) => {
      const leftOriginal = left.formats.some((format) => format.original);
      const rightOriginal = right.formats.some((format) => format.original);
      if (leftOriginal !== rightOriginal) return leftOriginal ? -1 : 1;
      const leftSelected = left.formats.some((format) => format.input?.checked);
      const rightSelected = right.formats.some((format) => format.input?.checked);
      if (leftSelected !== rightSelected) return leftSelected ? -1 : 1;
      return audioTrackLabel(left).localeCompare(audioTrackLabel(right), 'es');
    });
  }

  function audioQualityKey(format) {
    if (format.kind !== 'audio') return 'embedded';
    const rate = format.abr || format.tbr;
    if (rate) return rate;
    const noteQuality = format.info.match(/\b(low|medium|high)\b/i)?.[1];
    return noteQuality?.toLowerCase() || 'unknown';
  }

  function audioQualityRank(format) {
    if (format.kind !== 'audio') return 0;
    const rate = numericRate(format.abr || format.tbr);
    if (rate) return rate;
    const ranks = { high: 3, medium: 2, low: 1 };
    return ranks[format.info.match(/\b(low|medium|high)\b/i)?.[1]?.toLowerCase()] || 0;
  }

  function audioQualityFormats(trackKey = '') {
    const tracks = audioTracks();
    const track = tracks.find((candidate) => candidate.key === trackKey) || tracks[0];
    if (!track) return [];
    const grouped = new Map();
    track.formats.forEach((format) => {
      const key = audioQualityKey(format);
      const current = grouped.get(key);
      if (!current || format.input?.checked || (!current.input?.checked && numericRate(format.tbr) > numericRate(current.tbr))) {
        grouped.set(key, format);
      }
    });
    return Array.from(grouped.values()).sort((left, right) => {
      return audioQualityRank(right) - audioQualityRank(left);
    });
  }

  function languageLabel(code) {
    if (!code) return 'Idioma sin identificar';
    const [language, region] = code.split('-');
    try {
      const name = new Intl.DisplayNames(['es'], { type: 'language' }).of(language) || language;
      return region ? `${name} (${region.toUpperCase()})` : name;
    } catch (_error) {
      return code;
    }
  }

  function audioTrackLabel(track) {
    const first = track.formats[0];
    if (!first || first.kind !== 'audio') return 'Audio incluido en el vídeo';
    const parts = [languageLabel(first.language)];
    if (track.formats.some((format) => format.original)) parts.push('original');
    else if (track.formats.some((format) => format.autoDubbed)) parts.push('doblaje automático');
    else parts.push('pista alternativa');
    return parts.join(' · ');
  }

  function videoQualityLabel(format) {
    const raw = String(format.resolution || '').trim();
    const match = raw.match(/\d+\s*x\s*(\d+)(?:\s*@\s*([\d.]+))?/i);
    const quality = match
      ? `${match[1]}p${match[2] ? ` · ${match[2]} fps` : ''}`
      : (raw || 'Calidad disponible');
    return [quality, format.size].filter(Boolean).join(' · ');
  }

  function audioQualityLabel(format) {
    if (format.kind !== 'audio') return 'Audio incluido en el vídeo';
    const rate = format.abr || format.tbr;
    const namedQuality = format.info.match(/\b(low|medium|high)\b/i)?.[1]?.toLowerCase();
    const qualityNames = { low: 'Baja', medium: 'Media', high: 'Alta' };
    const quality = rate
      ? `${String(rate).replace(/k$/i, '')} kb/s`
      : (qualityNames[namedQuality] || 'Calidad HLS');
    const codec = format.acodec && format.acodec !== 'none' ? format.acodec.toUpperCase() : format.ext.toUpperCase();
    return [quality, codec, format.size].filter(Boolean).join(' · ');
  }

  function setSelectedFormat(kind, id) {
    state.formats.forEach((format) => {
      const matchesKind = kind === 'video'
        ? format.kind === 'video' || format.kind === 'av'
        : format.kind === 'audio';
      if (matchesKind && format.input) format.input.checked = format.id === id;
    });
  }

  function syncEditButtonAvailability() {
    const video = selectedFormat('video');
    const selectedAudioID = $('#mediaAudioQualitySelect')?.value;
    const audio = formatByID(selectedAudioID) || audioQualityFormats($('#mediaAudioTrackSelect')?.value)[0];
    const videoButton = $('#editVideoBtn');
    const audioButton = $('#editAudioBtn');
    if (videoButton) videoButton.disabled = !video;
    if (audioButton) audioButton.disabled = !audio;
  }

  function populateEditQualityOptions() {
    const videoFormats = videoQualityFormats();
    const tracks = audioTracks();
    const videoSelect = $('#mediaVideoQualitySelect');
    const audioTrackSelect = $('#mediaAudioTrackSelect');
    const audioSelect = $('#mediaAudioQualitySelect');
    const videoField = $('#videoQualityField');
    const audioField = $('#audioQualityField');
    const qualityOptions = $('#mediaQualityOptions');

    videoField?.classList.toggle('is-hidden', !videoFormats.length);
    audioField?.classList.toggle('is-hidden', !tracks.length);
    qualityOptions?.classList.toggle('is-single', Boolean(videoFormats.length) !== Boolean(tracks.length));

    if (videoSelect) {
      videoSelect.replaceChildren();
      const selected = selectedFormat('video');
      videoFormats.forEach((format) => {
        videoSelect.add(new Option(videoQualityLabel(format), format.id, false, format.id === selected?.id));
      });
      videoSelect.onchange = () => {
        setSelectedFormat('video', videoSelect.value);
        populateRemoteExport();
        syncEditButtonAvailability();
      };
    }
    if (audioTrackSelect && audioSelect) {
      const selectedAudio = selectedFormat('audio');
      const selectedTrackKey = selectedAudio ? audioTrackKey(selectedAudio) : tracks[0]?.key;
      audioTrackSelect.replaceChildren();
      tracks.forEach((track) => {
        audioTrackSelect.add(new Option(audioTrackLabel(track), track.key, false, track.key === selectedTrackKey));
      });

      const populateAudioQualities = (trackKey, preferredID = '') => {
        const audioFormats = audioQualityFormats(trackKey);
        const selectedID = audioFormats.some((format) => format.id === preferredID)
          ? preferredID
          : audioFormats[0]?.id;
        audioSelect.replaceChildren();
        audioFormats.forEach((format) => {
          audioSelect.add(new Option(audioQualityLabel(format), format.id, false, format.id === selectedID));
        });
        if (formatByID(selectedID)?.kind === 'audio') setSelectedFormat('audio', selectedID);
        return audioFormats;
      };

      let audioFormats = populateAudioQualities(selectedTrackKey, selectedAudio?.id);
      audioTrackSelect.onchange = () => {
        audioFormats = populateAudioQualities(audioTrackSelect.value);
        const audioHint = $('#audioQualityHint');
        if (audioHint) audioHint.textContent = `${tracks.length} ${tracks.length === 1 ? 'pista' : 'pistas'} · ${audioFormats.length} ${audioFormats.length === 1 ? 'calidad' : 'calidades'}`;
        populateRemoteExport();
        syncEditButtonAvailability();
      };
      audioSelect.onchange = () => {
        if (formatByID(audioSelect.value)?.kind === 'audio') setSelectedFormat('audio', audioSelect.value);
        populateRemoteExport();
        syncEditButtonAvailability();
      };
      const audioHint = $('#audioQualityHint');
      if (audioHint) audioHint.textContent = `${tracks.length} ${tracks.length === 1 ? 'pista' : 'pistas'} · ${audioFormats.length} ${audioFormats.length === 1 ? 'calidad' : 'calidades'}`;
    } else if (audioSelect) {
      audioSelect.replaceChildren();
    }

    const videoHint = $('#videoQualityHint');
    if (videoHint) videoHint.textContent = `${videoFormats.length} ${videoFormats.length === 1 ? 'resolución disponible' : 'resoluciones disponibles'}`;
    syncEditButtonAvailability();
  }

  function buildStageFields(kind = 'video', preferredFormatID = '') {
    const audio = preferredFormatID && kind === 'audio' ? formatByID(preferredFormatID) : selectedFormat('audio');
    if (kind === 'audio') {
      if (!audio || !['audio', 'video', 'av'].includes(audio.kind)) throw new Error('No hay un formato de audio disponible.');
      return { url: $('#urlInput')?.value.trim(), format_id: audio.id, container: 'mp3' };
    }

    const selectedID = preferredFormatID || $('#resolutionSelect')?.value;
    const video = formatByID(selectedID) || selectedFormat('video');
    if (!video || (video.kind !== 'video' && video.kind !== 'av')) throw new Error('No hay un formato de vídeo disponible.');
    if (video.kind === 'av' || !audio) {
      return { url: $('#urlInput')?.value.trim(), format_id: video.id, container: 'mp4' };
    }
    return { url: $('#urlInput')?.value.trim(), video_id: video.id, audio_id: audio.id, container: 'mp4' };
  }

  function selectedOutputTrackKey() {
    const selectedTrack = $('#mediaAudioTrackSelect')?.value;
    if (selectedTrack) return selectedTrack;
    const selectedAudio = selectedFormat('audio');
    if (selectedAudio) return audioTrackKey(selectedAudio);
    return 'embedded';
  }

  function outputOptionsFor(kind) {
    const candidates = state.outputs.filter((output) => output.kind === kind);
    const trackKey = selectedOutputTrackKey();
    const matchingTrack = candidates.filter((output) => output.trackKey === trackKey);
    if (matchingTrack.length) return matchingTrack;
    const embedded = candidates.filter((output) => output.trackKey === 'embedded');
    return embedded.length ? embedded : candidates;
  }

  function selectedOutputOption(kind) {
    const outputs = outputOptionsFor(kind);
    const selectedID = kind === 'audio' ? $('#formatSelect')?.value : $('#resolutionSelect')?.value;
    return outputs.find((output) => output.id === selectedID)
      || outputs.find((output) => output.recommended)
      || outputs[0]
      || null;
  }

  function syncRemoteExportSummary() {
    const video = selectedOutputOption('video');
    const audio = selectedOutputOption('audio');
    if (video) {
      $('#videoQualityText').textContent = `${video.quality || video.resolution || 'Mejor calidad'} · ${video.format.toUpperCase()}`;
      $('#videoSizeText').textContent = video.estimatedSize;
    }
    if (audio) {
      $('#audioQualityText').textContent = `Mejor calidad disponible · ${audio.format.toUpperCase()}`;
      $('#audioSizeText').textContent = audio.estimatedSize;
    }
  }

  function buildRemoteDownloadFields(kind = 'video') {
    const output = selectedOutputOption(kind);
    if (!output) throw new Error(`No hay una salida de ${kind === 'audio' ? 'audio' : 'vídeo'} disponible.`);
    return {
      fields: { url: $('#urlInput')?.value.trim(), option_id: output.id },
      output,
    };
  }

  function populateRemoteExport() {
    const video = outputOptionsFor('video')[0];
    const audio = outputOptionsFor('audio')[0];
    const videoCard = $('.export-card[data-export-kind="video"]');
    const audioCard = $('.export-card[data-export-kind="audio"]');
    videoCard?.classList.toggle('is-hidden', !video);
    audioCard?.classList.toggle('is-hidden', !audio);
    const defaultKind = video ? 'video' : 'audio';
    const defaultRadio = $(`input[name="exportKind"][value="${defaultKind}"]`);
    if (defaultRadio) defaultRadio.checked = true;
    updateExportKindUI();
  }

  function humanFileSize(bytes, approximate = false) {
    const value = Number(bytes) || 0;
    if (value <= 0) return 'No disponible';
    const units = [['GiB', 1024 ** 3], ['MiB', 1024 ** 2], ['KiB', 1024]];
    const unit = units.find(([, divisor]) => value >= divisor);
    const label = unit ? `${(value / unit[1]).toFixed(2)}${unit[0]}` : `${Math.round(value)}B`;
    return approximate ? `≈ ${label}` : label;
  }

  function selectedExportPrecision() {
    return $('input[name="exportPrecision"]:checked')?.value === 'precise' ? 'precise' : 'fast';
  }

  function syncPrecisionUI() {
    const selected = selectedExportPrecision();
    $$('[data-precision-option]').forEach((option) => {
      option.classList.toggle('is-selected', option.dataset.precisionOption === selected);
    });
  }

  function parseDimensions(value, fallbackWidth = 0, fallbackHeight = 0) {
    const match = String(value || '').match(/(\d+)\s*[x×]\s*(\d+)/i);
    return {
      width: match ? Number(match[1]) : Number(fallbackWidth) || 0,
      height: match ? Number(match[2]) : Number(fallbackHeight) || 0,
    };
  }

  function currentClientExportSelection() {
    const range = state.trim?.currentRange?.();
    if (state.exportContext === 'remote') {
      const mediaType = $('input[name="exportKind"]:checked')?.value === 'audio' ? 'audio' : 'video';
      const output = selectedOutputOption(mediaType);
      if (!output || !state.remoteSource) return null;
      const dimensions = parseDimensions(output.resolution, state.remoteSource.width, state.remoteSource.height);
      return {
        mediaType,
        output,
        inputVideoCodec: output.videoCodec,
        inputAudioCodec: output.audioCodec,
        inputContainer: output.format,
        targetFormat: output.format,
        inputBytes: output.estimatedBytes,
        estimatedOutputBytes: output.estimatedBytes,
        duration: state.remoteSource.durationSeconds,
        selectedDuration: state.remoteSource.durationSeconds,
        ...dimensions,
      };
    }
    if (state.localMedia) {
      const output = localOutputOptions().find((candidate) => candidate.id === $('#formatSelect')?.value) || localOutputOptions()[0];
      if (!output) return null;
      return {
        mediaType: state.localMedia.mediaType,
        output,
        inputVideoCodec: state.localMedia.videoCodec,
        inputAudioCodec: state.localMedia.audioCodec,
        inputContainer: state.localMedia.container,
        targetFormat: output.id,
        inputBytes: state.localMedia.sizeBytes,
        estimatedOutputBytes: output.estimatedBytes,
        duration: state.localMedia.durationSeconds,
        selectedDuration: range?.selectedDuration || state.localMedia.durationSeconds,
        width: state.localMedia.width,
        height: state.localMedia.height,
      };
    }
    if (state.remoteSource) {
      const output = selectedRemoteTrimOutput();
      if (!output) return null;
      const dimensions = parseDimensions(output.resolution, state.remoteSource.width, state.remoteSource.height);
      return {
        mediaType: state.remoteSource.editMediaType === 'audio' ? 'audio' : 'video',
        output,
        inputVideoCodec: output.videoCodec,
        inputAudioCodec: output.audioCodec,
        inputContainer: output.format,
        targetFormat: output.format,
        inputBytes: output.estimatedBytes,
        estimatedOutputBytes: output.estimatedBytes,
        duration: state.remoteSource.durationSeconds,
        selectedDuration: range?.selectedDuration || state.remoteSource.durationSeconds,
        ...dimensions,
      };
    }
    return null;
  }

  async function buildClientExportPlan(overrides = {}) {
    const selection = currentClientExportSelection();
    if (!selection) return null;
    const policy = await loadClientExportPolicy();
    return policy.createClientExportPlan({
      ...selection,
      precision: selectedExportPrecision(),
      subtitles: state.exportContext === 'trim' ? state.subtitles?.selection() : undefined,
      capabilities: policy.detectClientDeviceCapabilities(),
      ...overrides,
    });
  }

  async function refreshClientExportPlan() {
    const settings = $('#clientExportSettings');
    const selection = currentClientExportSelection();
    state.subtitles?.sync();
    const subtitleSelection = state.exportContext === 'trim' ? state.subtitles?.selection() : null;
    const range = state.trim?.currentRange();
    const subtitlePrecise = selection?.mediaType === 'video' && (subtitleSelection?.delivery === 'burn' || (subtitleSelection?.delivery === 'sidecar' && (range?.start > 0 || range?.end < range?.duration)));
    if (subtitlePrecise) {
      const precise = $('input[name="exportPrecision"][value="precise"]');
      if (precise) precise.checked = true;
      syncPrecisionUI();
    }
    const clientActive = state.processingMode === 'client' && Boolean(selection);
    const serverActive = state.processingMode === 'server'
      && state.exportContext === 'trim'
      && state.trim?.mediaType === 'video';
    const active = clientActive || serverActive;
    settings?.classList.toggle('is-hidden', !active);
    if (!active) {
      state.clientExportPlan = null;
      return;
    }

    const estimate = $('#clientExportEstimate');
    const message = $('#clientExportMessage');
    if (serverActive) {
      state.clientExportPlan = null;
      $('#precisionSelector')?.classList.remove('is-hidden');
      $('#clientExportModeTitle').textContent = 'Tipo de corte';
      $('#clientCapacityBadge').textContent = 'Procesamiento en servidor';
      estimate?.classList.add('is-hidden');
      const fastInput = $('input[name="exportPrecision"][value="fast"]');
      const videoCodec = String(selection?.inputVideoCodec || '').toLowerCase();
      const audioCodec = String(selection?.inputAudioCodec || '').toLowerCase();
      const compatibleSource = (!videoCodec || videoCodec === 'h264')
        && (!audioCodec || audioCodec === 'aac' || audioCodec === 'none');
      const requiresCompatibleMP4 = selection?.output?.id === 'mp4-compatible';
      const fastDisabled = subtitlePrecise || (requiresCompatibleMP4 && !compatibleSource);
      fastInput?.toggleAttribute('disabled', fastDisabled);
      $('[data-precision-option="fast"]')?.classList.toggle('is-disabled', fastDisabled);
      if (fastDisabled && selectedExportPrecision() === 'fast') {
        const precise = $('input[name="exportPrecision"][value="precise"]');
        if (precise) precise.checked = true;
        syncPrecisionUI();
      }
      if (message) {
        message.textContent = selectedExportPrecision() === 'precise'
          ? 'El servidor recodificará el vídeo a MP4 H.264/AAC para respetar exactamente el inicio del corte.'
          : 'El servidor conservará los códecs y ajustará el inicio al fotograma clave más próximo cuando sea necesario.';
        if (subtitlePrecise) message.textContent = subtitleSelection.delivery === 'burn' ? 'Los subtítulos se quemarán en MP4 H.264/AAC con corte preciso.' : 'El corte preciso mantiene sincronizados el vídeo y los SRT separados.';
        message.classList.remove('is-error');
      }
      $('#confirmExportBtn')?.removeAttribute('disabled');
      return;
    }

    estimate?.classList.remove('is-hidden');
    const request = ++clientExportPlanRequest;
    try {
      const policy = await loadClientExportPolicy();
      let plan = await buildClientExportPlan();
      if (request !== clientExportPlanRequest || !plan) return;
      const isVideo = selection?.mediaType === 'video';
      const precision = $('#precisionSelector');
      precision?.classList.toggle('is-hidden', !isVideo);
      $('#clientExportModeTitle').textContent = isVideo ? 'Tipo de corte' : 'Estimación del proceso';

      const fastInput = $('input[name="exportPrecision"][value="fast"]');
      const fastOption = $('[data-precision-option="fast"]');
      const originalOutput = selection?.output?.id === 'original';
      const fastDisabled = subtitlePrecise || (isVideo && !plan.fastAvailable && !originalOutput);
      if (fastInput) fastInput.disabled = fastDisabled;
      fastOption?.classList.toggle('is-disabled', fastDisabled);
      if (fastDisabled && plan.precision !== 'fast') {
        const precise = $('input[name="exportPrecision"][value="precise"]');
        if (precise) precise.checked = true;
        syncPrecisionUI();
        plan = await buildClientExportPlan({ precision: 'precise' });
      }

      state.clientExportPlan = plan;
      $('#clientCapacityBadge').textContent = plan.profileLabel;
      $('#clientEstimateTime').textContent = policy.formatEstimateDuration(plan.estimatedSeconds);
      $('#clientEstimateSize').textContent = `≈ ${policy.formatEstimateBytes(plan.estimatedOutputBytes)}`;
      $('#clientEstimateMemory').textContent = `≈ ${policy.formatEstimateBytes(plan.estimatedMemoryBytes)}`;
      const text = plan.blocked ? plan.reasons.join(' ') : plan.warning;
      if (message) {
        message.textContent = text;
        message.classList.toggle('is-error', plan.blocked);
      }
      $('#confirmExportBtn')?.toggleAttribute('disabled', plan.blocked);
    } catch (error) {
      state.clientExportPlan = null;
      $('#clientExportMessage').textContent = error?.message || 'No se pudo estimar esta exportación.';
      $('#clientExportMessage')?.classList.add('is-error');
      $('#confirmExportBtn')?.setAttribute('disabled', '');
    }
  }

  function localOutputOptions() {
    const media = state.localMedia;
    if (!media) return [];
    const available = media.mediaType === 'video'
      ? Array.from(new Set([...(media.availableOutputs || ['original']), 'mp4-compatible']))
      : media.availableOutputs;
    return available.map((output) => {
      const format = output === 'original' ? media.container : (output === 'mp4-compatible' ? 'mp4' : output);
      let estimatedBytes = output === 'original' ? media.sizeBytes : 0;
      let approximate = false;
      if (output === 'mp4-compatible' && media.durationSeconds > 0) {
        const pixels = (Number(media.width) || 0) * (Number(media.height) || 0);
        const bitrate = pixels >= 1920 * 1080 ? 5160 : (pixels >= 1280 * 720 ? 2660 : 1360);
        estimatedBytes = (bitrate * 1000 * media.durationSeconds) / 8;
        approximate = true;
      } else if (output !== 'original' && media.durationSeconds > 0) {
        const bitrate = { mp3: 192, m4a: 160, opus: 128 }[output] || 128;
        estimatedBytes = (bitrate * 1000 * media.durationSeconds) / 8;
        approximate = true;
      }
      return {
        id: output,
        format,
        estimatedBytes,
        estimatedSize: humanFileSize(estimatedBytes, approximate),
        original: output === 'original',
        compatible: output === 'mp4-compatible',
      };
    });
  }

  function syncLocalExportSummary() {
    const select = $('#formatSelect');
    const options = localOutputOptions();
    const output = options.find((candidate) => candidate.id === select?.value) || options[0];
    if (!output) return;
    $('#localExportTitle').textContent = output.original
      ? 'Conservar formato'
      : (output.compatible ? 'MP4 compatible' : `Convertir a ${output.format.toUpperCase()}`);
    $('#localFormatText').textContent = output.original
      ? `${output.format.toUpperCase()} · formato original`
      : (output.compatible ? 'H.264 + AAC · máxima compatibilidad' : `${output.format.toUpperCase()} · conversión de audio`);
    $('#localSizeText').textContent = output.estimatedSize;
  }

  function populateLocalExport() {
    const media = state.localMedia;
    const formatSelect = $('#formatSelect');
    const resolutionLabel = $('#resolutionSelect')?.closest('label');
    formatSelect?.closest('label')?.classList.remove('is-hidden');
    resolutionLabel?.classList.add('is-hidden');
    formatSelect?.replaceChildren();
    if (!media) return;
    const icon = $('#localExportIcon');
    if (icon) {
      icon.innerHTML = media.mediaType === 'audio'
        ? '<path d="M9 18V5l12-2v13"></path><circle cx="6" cy="18" r="3"></circle><circle cx="18" cy="16" r="3"></circle>'
        : '<path d="m22 8-6 4 6 4V8Z"></path><rect x="2" y="6" width="14" height="12" rx="2"></rect>';
    }
    localOutputOptions().forEach((output) => {
      const prefix = output.original
        ? `Original (${output.format.toUpperCase()})`
        : (output.compatible ? 'MP4 compatible (H.264/AAC)' : output.format.toUpperCase());
      formatSelect?.add(new Option(`${prefix} · ${output.estimatedSize}`, output.id));
    });
    syncLocalExportSummary();
  }

  function remoteTrimOutputOptions() {
    const source = state.remoteSource;
    if (!source) return [];
    const kind = source.editMediaType === 'audio' ? 'audio' : 'video';
    return (source.outputs || []).filter((output) => output.kind === kind);
  }

  function selectedRemoteTrimOutput() {
    const outputs = remoteTrimOutputOptions();
    const select = state.remoteSource?.editMediaType === 'audio' ? $('#formatSelect') : $('#resolutionSelect');
    return outputs.find((output) => output.id === select?.value)
      || outputs.find((output) => output.recommended)
      || outputs[0]
      || null;
  }

  function syncRemoteTrimExportSummary() {
    const output = selectedRemoteTrimOutput();
    if (!output) return;
    const audio = state.remoteSource?.editMediaType === 'audio';
    const icon = $('#localExportIcon');
    if (icon) {
      icon.innerHTML = audio
        ? '<path d="M9 18V5l12-2v13"></path><circle cx="6" cy="18" r="3"></circle><circle cx="18" cy="16" r="3"></circle>'
        : '<path d="m22 8-6 4 6 4V8Z"></path><rect x="2" y="6" width="14" height="12" rx="2"></rect>';
    }
    $('#localExportTitle').textContent = audio ? `Exportar audio ${output.format.toUpperCase()}` : 'Exportar vídeo';
    $('#localFormatText').textContent = audio
      ? `${output.format.toUpperCase()} · calidad final`
      : `${output.quality || output.resolution || 'Mejor calidad'} · ${output.format.toUpperCase()}`;
    $('#localSizeText').textContent = output.estimatedSize;
  }

  function populateRemoteTrimExport() {
    const previousOutput = selectedRemoteTrimOutput();
    const outputs = remoteTrimOutputOptions();
    const audio = state.remoteSource?.editMediaType === 'audio';
    const formatSelect = $('#formatSelect');
    const resolutionSelect = $('#resolutionSelect');
    const formatLabel = formatSelect?.closest('label');
    const resolutionLabel = resolutionSelect?.closest('label');
    formatSelect?.replaceChildren();
    resolutionSelect?.replaceChildren();
    formatLabel?.classList.toggle('is-hidden', !audio);
    resolutionLabel?.classList.toggle('is-hidden', audio);
    if (!outputs.length) {
      $('#localExportTitle').textContent = 'Calidad final no disponible';
      $('#localFormatText').textContent = 'Vuelve a analizar el enlace para actualizar esta sesión';
      $('#localSizeText').textContent = '—';
      $('#confirmExportBtn')?.setAttribute('disabled', '');
      return;
    }
    const trackCount = new Set(outputs.map((output) => output.trackKey).filter((track) => track && track !== 'embedded')).size;
    const preferred = outputs.find((output) => output.id === previousOutput?.id) || outputs.find((output) => output.recommended) || outputs[0];
    outputs.forEach((output) => {
      const track = trackCount > 1 ? ` · ${output.trackKey}` : '';
      const label = audio
        ? `${output.format.toUpperCase()}${track} · ${output.estimatedSize}`
        : `${output.quality || output.resolution}${track} · ${output.estimatedSize}`;
      const select = audio ? formatSelect : resolutionSelect;
      select?.add(new Option(label, output.id, false, output.id === preferred?.id));
    });
    syncRemoteTrimExportSummary();
  }

  function openExport(context) {
    state.exportContext = context;
    state.pendingDownloadJob = null;
    releasePendingClientDownload();
    resetExportViews();
    const remote = context === 'remote';
    const local = context === 'trim' && Boolean(state.localMedia);
    const remoteTrim = context === 'trim' && state.processingMode === 'client' && Boolean(state.remoteSource);
    $('#remoteExportCards')?.classList.toggle('is-hidden', !remote);
    $('#localExportCard')?.classList.toggle('is-hidden', remote);
    const optionCount = remoteTrim ? remoteTrimOutputOptions().length : (local ? localOutputOptions().length : 0);
    $('#advancedToggle')?.classList.toggle('is-hidden', !remote && optionCount <= 1);
    $('#advancedOptions')?.classList.add('is-hidden');
    $('#advancedToggle')?.setAttribute('aria-expanded', 'false');
    $('#trimProgressNote')?.classList.toggle('is-hidden', remote);
    if (!remote && $('#trimProgressNote span')) {
      $('#trimProgressNote span').textContent = state.processingMode === 'client' && (state.localMedia?.clientLocal || remoteTrim)
        ? (remoteTrim
          ? 'El servidor solo preparará las pistas originales. El recorte y el archivo final se crearán en este navegador.'
          : 'El archivo se procesará en este navegador y no se enviará al servidor.')
        : 'El recorte actual no publica progreso por fases. La descarga comenzará cuando ffmpeg termine.';
    }
    if (remote) {
      populateRemoteExport();
    } else if (local) {
      populateLocalExport();
    } else if (remoteTrim) {
      populateRemoteTrimExport();
    } else {
      const media = new URLSearchParams(location.search).get('media') || 'archivo';
      const ext = (media.split('.').pop() || '').toUpperCase();
      $('#localFormatText').textContent = `${ext || 'Formato original'} · archivo preparado`;
      $('#localSizeText').textContent = 'No disponible';
    }
    showModal($('#exportModal'));
    state.subtitles?.sync();
    if (remote) $('#exportSubtitleSettings')?.classList.add('is-hidden');
    refreshClientExportPlan();
  }

  async function submitDownloadJob(fields) {
    const body = new URLSearchParams();
    Object.entries(fields).forEach(([key, value]) => {
      if (value !== null && value !== undefined && value !== '') body.set(key, value);
    });
    const response = await fetch('/api/download/start', {
      method: 'POST',
      headers: { 'Content-Type': 'application/x-www-form-urlencoded' },
      body: body.toString(),
    });
    if (!response.ok) {
      const contract = await loadExportContract();
      throw await contract.readAPIError(response, 'No se pudo iniciar la descarga.');
    }
    const data = await response.json();
    if (!data?.id) throw new Error('El backend devolvió una respuesta inválida.');
    return data.id;
  }

  async function pollJob(jobID, onUpdate) {
    while (true) {
      const response = await fetch(`/api/progress?id=${encodeURIComponent(jobID)}`, { headers: { Accept: 'application/json' } });
      if (!response.ok) {
        const contract = await loadExportContract();
        throw await contract.readAPIError(response, 'No se pudo consultar el progreso.');
      }
      const job = await response.json();
      onUpdate?.(job);
      if (job.state === 'done') return job;
      if (job.state === 'error') throw new Error(job.message || 'El proceso ha fallado.');
      if (job.state === 'cancelled') throw new Error(job.message || 'La operación se ha cancelado.');
      await wait(800);
    }
  }

  async function startRemoteExport(fields, output) {
    state.lastDownloadFields = fields;
    state.lastDownloadOutput = output;
    $('#exportOptionsView')?.classList.add('is-hidden');
    $('#exportErrorView')?.classList.add('is-hidden');
    $('#exportSuccessView')?.classList.add('is-hidden');
    $('#exportProgressView')?.classList.remove('is-hidden');
    $('#exportModal')?.classList.add('is-processing');
    $('#cancelExportBtn')?.classList.add('is-hidden');
    $('#downloadPhaseLabel').textContent = 'Descargando archivo';
    $('#processPhaseLabel').textContent = 'Combinando y procesando';
    $('#downloadPhase')?.classList.add('is-active');
    $('#downloadPhase')?.classList.remove('is-done');
    $('#processPhase')?.classList.remove('is-active', 'is-done');
    $('#exportProgressFill').style.width = '0%';
    $('#exportProgressPercent').textContent = '0 %';
    const outputFormat = output?.format || 'mp4';
    $('#progressFileName').textContent = `mediaflow.${outputFormat}`;

    try {
      const jobID = await submitDownloadJob(fields);
      const job = await pollJob(jobID, (progress) => {
        const percent = clamp(Number(progress.percent) || 0, 0, 100);
        $('#exportProgressFill').style.width = `${percent}%`;
        $('#exportProgressPercent').textContent = `${Math.round(percent)} %`;
        if (percent >= 99 || String(progress.message || '').toLowerCase().includes('proces')) {
          $('#downloadPhase')?.classList.add('is-done');
          $('#processPhase')?.classList.add('is-active');
        }
        if (progress.fileName) $('#progressFileName').textContent = progress.fileName;
      });
      state.pendingDownloadJob = jobID;
      $('#exportProgressView')?.classList.add('is-hidden');
      $('#exportSuccessView')?.classList.remove('is-hidden');
      $('#exportModal')?.classList.remove('is-processing');
      $('#successFileName').textContent = job.fileName || `mediaflow.${outputFormat}`;
      $('#exportSubtitleResultNote')?.classList.add('is-hidden');
      $('#saveFileBtn')?.focus();
    } catch (error) {
      $('#exportProgressView')?.classList.add('is-hidden');
      $('#exportErrorView')?.classList.remove('is-hidden');
      $('#exportModal')?.classList.remove('is-processing');
      $('#exportErrorText').textContent = error.message || 'No se pudo completar la descarga.';
    }
  }

  function setClientExportPhase(phase, message = '') {
    const loading = ['loading', 'loaded', 'preparing', 'waiting-cleanup'].includes(phase);
    const processing = ['processing', 'reading', 'creating-blob', 'done'].includes(phase);
    $('#downloadPhase')?.classList.toggle('is-active', loading);
    $('#downloadPhase')?.classList.toggle('is-done', processing);
    $('#processPhase')?.classList.toggle('is-active', processing && phase !== 'done');
    $('#processPhase')?.classList.toggle('is-done', phase === 'done');
    if (message) {
      if (loading) $('#downloadPhaseLabel').textContent = message;
      else $('#processPhaseLabel').textContent = message;
    }
  }

  async function startClientTrimExport(request) {
    const session = state.clientLocalSession;
    if (!session?.file) {
      showToast('El archivo local ya no está disponible en esta pestaña.', 'error');
      return;
    }

    releasePendingClientDownload();
    $('#exportOptionsView')?.classList.add('is-hidden');
    $('#exportErrorView')?.classList.add('is-hidden');
    $('#exportSuccessView')?.classList.add('is-hidden');
    $('#exportProgressView')?.classList.remove('is-hidden');
    $('#exportModal')?.classList.add('is-processing');
    $('#cancelExportBtn')?.classList.remove('is-hidden');
    $('#downloadPhaseLabel').textContent = 'Cargando motor multimedia';
    $('#processPhaseLabel').textContent = 'Procesando en este navegador';
    $('#exportProgressFill').style.width = '0%';
    $('#exportProgressPercent').textContent = '0 %';
    $('#progressFileName').textContent = session.metadata.originalName;
    setClientExportPhase('loading');

    let processor = null;
    let cancelled = false;
    const bundleAbort = new AbortController();
    const controller = {
      signal: bundleAbort.signal,
      cancel() {
        cancelled = true;
        bundleAbort.abort();
        processor?.cancel();
      },
      retry: () => startClientTrimExport(request),
    };
    state.clientExportController = controller;

    const output = request.output || 'original';
    const subtitleController = state.subtitles;
    subtitleController?.sync();

    try {
      const policy = await loadClientExportPolicy();
      const outputOption = localOutputOptions().find((candidate) => candidate.id === output) || localOutputOptions()[0];
      const plan = policy.createClientExportPlan({
        mediaType: session.metadata.mediaType,
        inputVideoCodec: session.metadata.videoCodec,
        inputAudioCodec: session.metadata.audioCodec,
        inputContainer: session.metadata.container,
        targetFormat: outputOption?.id || output,
        inputBytes: session.file.size,
        estimatedOutputBytes: outputOption?.estimatedBytes,
        duration: request.duration,
        selectedDuration: request.end - request.start,
        width: session.metadata.width,
        height: session.metadata.height,
        precision: request.precision,
        subtitles: request.subtitles,
        capabilities: policy.detectClientDeviceCapabilities(),
      });
      if (plan.blocked) {
        throw Object.assign(new Error(plan.reasons.join(' ')), { code: 'capacity_exceeded' });
      }
      ({ mediaProcessor: processor } = await import('/static/js/media-processor.js'));
      state.clientMediaProcessor = processor;
      if (cancelled) throw Object.assign(new Error('La operación se ha cancelado.'), { code: 'cancelled' });
      let result = await processor.process({
        input: session.file,
        operation: plan.operation,
        preserveClipTimeline: plan.preserveClipTimeline,
        subtitleASS: request.subtitleASS,
        mode: plan.engineMode,
        requestedFormat: plan.requestedFormat,
        duration: request.duration,
        start: request.start,
        end: request.end,
        videoCodec: plan.videoCodec,
        audioCodec: plan.audioCodec,
        videoThreads: plan.videoThreads,
        inputVideoCodec: session.metadata.videoCodec,
        inputAudioCodec: session.metadata.audioCodec,
        inputContainer: session.metadata.container,
        onProgress: ({ progress }) => {
          const percent = clamp((Number(progress) || 0) * 100, 0, 100);
          $('#exportProgressFill').style.width = `${percent}%`;
          $('#exportProgressPercent').textContent = `${Math.round(percent)} %`;
        },
        onStatus: ({ phase, message }) => setClientExportPhase(phase, message),
      });
      if (request.subtitles?.delivery === 'sidecar') {
        setClientExportPhase('processing', 'Empaquetando el medio y los subtítulos…');
        result = await subtitleController.bundleResult(result, request.subtitles, controller.signal);
      }
      if (cancelled) throw Object.assign(new Error('La operación se ha cancelado.'), { code: 'cancelled' });
      const url = URL.createObjectURL(result.blob);
      state.pendingClientDownload = { url, fileName: result.fileName, blob: result.blob };
      state.clientExportController = null;
      setClientExportPhase('done', 'Archivo listo');
      $('#exportProgressFill').style.width = '100%';
      $('#exportProgressPercent').textContent = '100 %';
      $('#exportProgressView')?.classList.add('is-hidden');
      $('#exportSuccessView')?.classList.remove('is-hidden');
      $('#exportModal')?.classList.remove('is-processing');
      $('#cancelExportBtn')?.classList.add('is-hidden');
      $('#successFileName').textContent = result.fileName;
      subtitleController?.sync();
      $('#exportSubtitleResultNote')?.classList.toggle('is-hidden', !request.subtitles || request.subtitles.delivery === 'none');
      $('#saveFileBtn')?.focus();
    } catch (error) {
      const wasCancelled = cancelled || error?.code === 'cancelled';
      state.clientExportController = {
        cancel() {},
        retry: () => startClientTrimExport(request),
      };
      $('#exportProgressView')?.classList.add('is-hidden');
      $('#exportErrorView')?.classList.remove('is-hidden');
      $('#exportModal')?.classList.remove('is-processing');
      $('#cancelExportBtn')?.classList.add('is-hidden');
      subtitleController?.sync();
      $('#exportErrorText').textContent = wasCancelled
        ? 'La exportación se ha cancelado. El archivo original sigue en esta pestaña.'
        : (error?.message || 'No se pudo procesar el archivo en este navegador.');
    }
  }

  async function remoteAPIError(response, fallback) {
    const contract = await loadExportContract();
    return (await contract.readAPIError(response, fallback)).message;
  }

  async function pollRemoteMaterialization(jobID, signal, onUpdate) {
    while (true) {
      const response = await fetch(`/api/jobs/${encodeURIComponent(jobID)}`, {
        headers: { Accept: 'application/json' },
        signal,
      });
      if (!response.ok) throw new Error(await remoteAPIError(response, 'No se pudo consultar la preparación del origen.'));
      const job = await response.json();
      onUpdate?.(job);
      if (job.state === 'done') return job;
      if (job.state === 'error') throw new Error(job.message || 'No se pudo preparar el origen.');
      if (job.state === 'cancelled') throw Object.assign(new Error(job.message || 'La operación se ha cancelado.'), { code: 'cancelled' });
      await wait(800);
      if (signal.aborted) throw Object.assign(new Error('La operación se ha cancelado.'), { code: 'cancelled' });
    }
  }

  function setRemoteClientExportPhase(phase, message = '') {
    const downloading = phase === 'source' || phase === 'transfer';
    const processing = ['loading', 'loaded', 'preparing', 'processing', 'reading', 'creating-blob', 'waiting-cleanup'].includes(phase);
    $('#downloadPhase')?.classList.toggle('is-active', downloading);
    $('#downloadPhase')?.classList.toggle('is-done', processing || phase === 'done');
    $('#processPhase')?.classList.toggle('is-active', processing);
    $('#processPhase')?.classList.toggle('is-done', phase === 'done');
    if (!message) return;
    if (downloading) $('#downloadPhaseLabel').textContent = message;
    else $('#processPhaseLabel').textContent = message;
  }

  async function fetchRemoteArtifact(artifact, signal, onProgress) {
    const response = await fetch(artifact.url, { signal });
    if (!response.ok) throw new Error(await remoteAPIError(response, `No se pudo transferir la pista de ${artifact.role}.`));
    const total = Number(response.headers.get('Content-Length')) || Number(artifact.sizeBytes) || 0;
    if (!response.body?.getReader) {
      const blob = await response.blob();
      onProgress?.(blob.size, total || blob.size);
      return new File([blob], `remote-${artifact.role}.${artifact.container}`, { type: artifact.mimeType || blob.type });
    }
    const reader = response.body.getReader();
    const chunks = [];
    let loaded = 0;
    while (true) {
      const { done, value } = await reader.read();
      if (done) break;
      chunks.push(value);
      loaded += value.byteLength;
      onProgress?.(loaded, total);
    }
    const blob = new Blob(chunks, { type: artifact.mimeType || 'application/octet-stream' });
    return new File([blob], `remote-${artifact.role}.${artifact.container}`, { type: artifact.mimeType || blob.type });
  }

  async function prepareSubtitleAudio(snapshot, { signal, maxAudioBytes, onStatus }) {
    let input = state.clientLocalSession?.file;
    let processor = null;
    let remoteJobID = '';
    const source = state.remoteSource;
    const cancel = () => {
      processor?.cancel();
      if (remoteJobID) fetch(`/api/jobs/${encodeURIComponent(remoteJobID)}`, { method: 'DELETE', keepalive: true }).catch(() => {});
    };
    signal.addEventListener('abort', cancel, { once: true });
    try {
      if (!input && source?.sourceId) {
        const audioOutput = (source.outputs || []).find((output) => output.kind === 'audio' && (output.trackKey || 'primary') === snapshot.source.audioTrackKey);
        if (!audioOutput) throw new Error('No hay una pista de audio disponible para el idioma seleccionado.');
        onStatus?.({ message: 'Preparando la pista de audio seleccionada…' });
        const response = await fetch(`/api/sources/${encodeURIComponent(source.sourceId)}/materializations`, {
          method: 'POST', headers: { 'Content-Type': 'application/json', Accept: 'application/json' },
          body: JSON.stringify({ purpose: 'export', optionId: audioOutput.id }), signal,
        });
        if (!response.ok) throw new Error(await remoteAPIError(response, 'No se pudo preparar la pista de audio.'));
        let job = await response.json();
        remoteJobID = job.id;
        if (job.state !== 'done') job = await pollRemoteMaterialization(remoteJobID, signal, (progress) => onStatus?.({ message: progress.message || 'Preparando audio…' }));
        const artifact = job.artifacts?.find((item) => item.role === 'audio' || item.role === 'media');
        if (!artifact?.url) throw new Error('El servidor no devolvió la pista de audio.');
        input = await fetchRemoteArtifact(artifact, signal, (loaded, total) => onStatus?.({ message: `Transfiriendo audio al navegador… ${total ? Math.round(loaded / total * 100) + ' %' : ''}` }));
      }
      if (!input) throw new Error('El audio del medio ya no está disponible.');
      if (signal.aborted) throw new DOMException('Cancelado', 'AbortError');
      ({ mediaProcessor: processor } = await import('/static/js/media-processor.js'));
      state.clientMediaProcessor = processor;
      if (signal.aborted) throw new DOMException('Cancelado', 'AbortError');
      const range = snapshot.range;
      const result = await processor.process({
        input, operation: 'prepare-transcription-audio', mode: 'single',
        start: range.startMs / 1000, end: range.endMs / 1000,
        duration: state.trim?.currentRange()?.duration,
        maxOutputBytes: maxAudioBytes, onStatus,
      });
      return result.blob;
    } finally {
      signal.removeEventListener('abort', cancel);
    }
  }

  async function startRemoteClientTrimExport(request) {
    const source = state.remoteSource;
    const output = request.output;
    if (!source?.sourceId || !output?.id) {
      showToast('La sesión remota o la calidad elegida ya no está disponible.', 'error');
      return;
    }

    releasePendingClientDownload();
    $('#exportOptionsView')?.classList.add('is-hidden');
    $('#exportErrorView')?.classList.add('is-hidden');
    $('#exportSuccessView')?.classList.add('is-hidden');
    $('#exportProgressView')?.classList.remove('is-hidden');
    $('#exportModal')?.classList.add('is-processing');
    $('#cancelExportBtn')?.classList.remove('is-hidden');
    $('#downloadPhaseLabel').textContent = 'Preparando origen de máxima calidad';
    $('#processPhaseLabel').textContent = 'Recortando en este navegador';
    $('#exportProgressFill').style.width = '0%';
    $('#exportProgressPercent').textContent = '0 %';
    $('#progressFileName').textContent = `${source.title || 'mediaflow'}.${output.format}`;
    setRemoteClientExportPhase('source');

    let processor = null;
    let materializationJobID = '';
    let cancelled = false;
    const transferController = new AbortController();
    const controller = {
      cancel() {
        cancelled = true;
        transferController.abort();
        processor?.cancel();
        if (materializationJobID) {
          fetch(`/api/jobs/${encodeURIComponent(materializationJobID)}`, { method: 'DELETE', keepalive: true }).catch(() => {});
        }
      },
      retry: () => startRemoteClientTrimExport(request),
    };
    state.clientExportController = controller;
    const subtitleController = state.subtitles;
    subtitleController?.sync();

    try {
      const policy = await loadClientExportPolicy();
      const dimensions = parseDimensions(output.resolution, source.width, source.height);
      const preflightPlan = policy.createClientExportPlan({
        mediaType: output.kind,
        inputVideoCodec: output.videoCodec,
        inputAudioCodec: output.audioCodec,
        inputContainer: output.format,
        targetFormat: output.format,
        inputBytes: output.estimatedBytes,
        estimatedOutputBytes: output.estimatedBytes,
        duration: request.duration,
        selectedDuration: request.end - request.start,
        ...dimensions,
        precision: request.precision,
        subtitles: request.subtitles,
        capabilities: policy.detectClientDeviceCapabilities(),
      });
      if (preflightPlan.blocked) {
        throw Object.assign(new Error(preflightPlan.reasons.join(' ')), { code: 'capacity_exceeded' });
      }
      const materializationResponse = await fetch(`/api/sources/${encodeURIComponent(source.sourceId)}/materializations`, {
        method: 'POST',
        headers: { 'Content-Type': 'application/json', Accept: 'application/json' },
        body: JSON.stringify({ purpose: 'export', optionId: output.id }),
        signal: transferController.signal,
      });
      if (!materializationResponse.ok) {
        throw new Error(await remoteAPIError(materializationResponse, 'No se pudo preparar la calidad final.'));
      }
      let job = await materializationResponse.json();
      materializationJobID = job.id;
      if (!materializationJobID) throw new Error('El backend no devolvió el trabajo de materialización.');
      if (job.state !== 'done') {
        job = await pollRemoteMaterialization(materializationJobID, transferController.signal, (progress) => {
          const percent = clamp(Number(progress.percent) || 0, 0, 100);
          $('#exportProgressFill').style.width = `${percent}%`;
          $('#exportProgressPercent').textContent = `${Math.round(percent)} %`;
          setRemoteClientExportPhase('source', progress.message || 'Preparando origen de máxima calidad…');
        });
      }
      const artifacts = Array.isArray(job.artifacts) ? job.artifacts : [];
      if (!artifacts.length) throw new Error('El backend no devolvió las pistas preparadas.');

      setRemoteClientExportPhase('transfer', 'Transfiriendo pistas al navegador…');
      const expectedTotal = artifacts.reduce((sum, artifact) => sum + (Number(artifact.sizeBytes) || 0), 0);
      let completedBytes = 0;
      const files = new Map();
      for (const artifact of artifacts) {
        const file = await fetchRemoteArtifact(artifact, transferController.signal, (loaded, total) => {
          const denominator = expectedTotal || (completedBytes + total);
          const percent = denominator > 0 ? clamp((completedBytes + loaded) / denominator * 100, 0, 100) : 0;
          $('#exportProgressFill').style.width = `${percent}%`;
          $('#exportProgressPercent').textContent = `${Math.round(percent)} %`;
        });
        files.set(artifact.id, file);
        completedBytes += Number(artifact.sizeBytes) || file.size;
      }
      if (cancelled) throw Object.assign(new Error('La operación se ha cancelado.'), { code: 'cancelled' });

      const mediaArtifact = artifacts.find((artifact) => artifact.role === 'media');
      const videoArtifact = artifacts.find((artifact) => artifact.role === 'video');
      const audioArtifact = artifacts.find((artifact) => artifact.role === 'audio');
      const primaryArtifact = mediaArtifact || videoArtifact || audioArtifact;
      const primaryFile = files.get(primaryArtifact?.id);
      if (!primaryArtifact || !primaryFile) throw new Error('No se pudo identificar la pista principal.');
      const separateAudioFile = videoArtifact && audioArtifact ? files.get(audioArtifact.id) : null;
      const sourceAudioCodec = primaryArtifact.audioCodec && primaryArtifact.audioCodec !== 'none'
        ? primaryArtifact.audioCodec
        : (audioArtifact?.audioCodec || 'none');
      const actualPlan = policy.createClientExportPlan({
        mediaType: output.kind,
        inputVideoCodec: primaryArtifact.videoCodec || 'none',
        inputAudioCodec: sourceAudioCodec || 'none',
        inputContainer: primaryArtifact.container,
        targetFormat: output.format,
        inputBytes: Array.from(files.values()).reduce((sum, file) => sum + file.size, 0),
        estimatedOutputBytes: output.estimatedBytes,
        duration: request.duration,
        selectedDuration: request.end - request.start,
        ...dimensions,
        precision: request.precision,
        subtitles: request.subtitles,
        capabilities: policy.detectClientDeviceCapabilities(),
      });
      if (actualPlan.blocked) {
        throw Object.assign(new Error(actualPlan.reasons.join(' ')), { code: 'capacity_exceeded' });
      }

      ({ mediaProcessor: processor } = await import('/static/js/media-processor.js'));
      state.clientMediaProcessor = processor;
      let result = await processor.process({
        input: primaryFile,
        audioInput: separateAudioFile,
        operation: actualPlan.operation,
        preserveClipTimeline: actualPlan.preserveClipTimeline,
        subtitleASS: request.subtitleASS,
        mode: actualPlan.engineMode,
        requestedFormat: actualPlan.requestedFormat,
        duration: request.duration,
        start: request.start,
        end: request.end,
        videoCodec: actualPlan.videoCodec,
        audioCodec: actualPlan.audioCodec,
        videoThreads: actualPlan.videoThreads,
        inputVideoCodec: primaryArtifact.videoCodec || 'none',
        inputAudioCodec: sourceAudioCodec || 'none',
        inputContainer: primaryArtifact.container,
        onProgress: ({ progress }) => {
          const percent = clamp((Number(progress) || 0) * 100, 0, 100);
          $('#exportProgressFill').style.width = `${percent}%`;
          $('#exportProgressPercent').textContent = `${Math.round(percent)} %`;
        },
        onStatus: ({ phase, message }) => setRemoteClientExportPhase(phase, message),
      });
      if (request.subtitles?.delivery === 'sidecar') {
        setRemoteClientExportPhase('process', 'Empaquetando el medio y los subtítulos…');
        result = await subtitleController.bundleResult(result, request.subtitles, transferController.signal);
      }
      if (cancelled) throw Object.assign(new Error('La operación se ha cancelado.'), { code: 'cancelled' });
      const url = URL.createObjectURL(result.blob);
      state.pendingClientDownload = { url, fileName: result.fileName, blob: result.blob };
      state.clientExportController = null;
      setRemoteClientExportPhase('done', 'Archivo listo');
      $('#exportProgressFill').style.width = '100%';
      $('#exportProgressPercent').textContent = '100 %';
      $('#exportProgressView')?.classList.add('is-hidden');
      $('#exportSuccessView')?.classList.remove('is-hidden');
      $('#exportModal')?.classList.remove('is-processing');
      $('#cancelExportBtn')?.classList.add('is-hidden');
      $('#successFileName').textContent = result.fileName;
      subtitleController?.sync();
      $('#exportSubtitleResultNote')?.classList.toggle('is-hidden', !request.subtitles || request.subtitles.delivery === 'none');
      $('#saveFileBtn')?.focus();
    } catch (error) {
      const wasCancelled = cancelled || transferController.signal.aborted || error?.code === 'cancelled' || error?.name === 'AbortError';
      state.clientExportController = { cancel() {}, retry: () => startRemoteClientTrimExport(request) };
      $('#exportProgressView')?.classList.add('is-hidden');
      $('#exportErrorView')?.classList.remove('is-hidden');
      $('#exportModal')?.classList.remove('is-processing');
      $('#cancelExportBtn')?.classList.add('is-hidden');
      subtitleController?.sync();
      $('#exportErrorText').textContent = wasCancelled
        ? 'La exportación se ha cancelado. La previsualización y el corte siguen disponibles.'
        : (error?.message || 'No se pudo procesar el medio remoto en este navegador.');
    }
  }

  async function startServerSubtitleExport(request, fields) {
    const controller = new AbortController();
    const subtitleController = state.subtitles;
    state.clientExportController = { cancel: () => controller.abort(), retry: () => startServerSubtitleExport(request, fields) };
    releasePendingClientDownload();
    $('#exportOptionsView')?.classList.add('is-hidden');
    $('#exportErrorView')?.classList.add('is-hidden');
    $('#exportSuccessView')?.classList.add('is-hidden');
    $('#exportProgressView')?.classList.remove('is-hidden');
    $('#exportModal')?.classList.add('is-processing');
    $('#cancelExportBtn')?.classList.remove('is-hidden');
    $('#downloadPhaseLabel').textContent = 'Preparando medio y subtítulos';
    $('#processPhaseLabel').textContent = request.subtitles.delivery === 'burn' ? 'Quemando subtítulos en el servidor' : 'Empaquetando medio y SRT';
    $('#exportProgressFill').style.width = '0%';
    $('#exportProgressPercent').textContent = '…';
    $('#progressFileName').textContent = request.subtitles.delivery === 'sidecar' ? 'mediaflow.zip' : 'mediaflow.mp4';
    setClientExportPhase('processing');
    subtitleController?.sync();
    try {
      const response = await fetch('/api/trim', {
        method: 'POST', headers: { 'Content-Type': 'application/x-www-form-urlencoded' },
        body: new URLSearchParams(fields), signal: controller.signal,
      });
      if (!response.ok) {
        const contract = await loadExportContract();
        throw await contract.readAPIError(response, 'No se pudo exportar el medio con subtítulos.');
      }
      const disposition = response.headers.get('Content-Disposition') || '';
      const matched = disposition.match(/filename="([^"\r\n]+)"/i) || disposition.match(/filename=([^;\s]+)/i);
      const fileName = matched?.[1] || (request.subtitles.delivery === 'sidecar' ? 'mediaflow.zip' : 'mediaflow.mp4');
      const blob = await response.blob();
      if (controller.signal.aborted) throw new DOMException('Cancelado', 'AbortError');
      state.pendingClientDownload = { url: URL.createObjectURL(blob), fileName, blob };
      state.clientExportController = null;
      $('#successFileName').textContent = fileName;
      $('#exportProgressView')?.classList.add('is-hidden');
      $('#exportSuccessView')?.classList.remove('is-hidden');
      $('#exportSubtitleResultNote')?.classList.remove('is-hidden');
      $('#saveFileBtn')?.focus();
    } catch (error) {
      $('#exportProgressView')?.classList.add('is-hidden');
      $('#exportErrorView')?.classList.remove('is-hidden');
      $('#exportErrorText').textContent = controller.signal.aborted ? 'La exportación se ha cancelado.' : error.message;
    } finally {
      $('#exportModal')?.classList.remove('is-processing');
      $('#cancelExportBtn')?.classList.add('is-hidden');
      subtitleController?.sync();
    }
  }

  async function confirmExport() {
    if (state.exportContext === 'trim') {
      const output = state.localMedia
        ? ($('#formatSelect')?.value || 'original')
        : (state.remoteSource ? selectedRemoteTrimOutput() : '');
      if (state.processingMode === 'client' && state.clientExportPlan?.blocked) {
        showToast(state.clientExportPlan.reasons?.[0] || 'Esta exportación supera la capacidad segura del dispositivo.', 'error');
        return;
      }
      if (!await state.trim?.submitTrim(output, { precision: selectedExportPrecision() })) return;
      if (state.processingMode === 'client' || (state.subtitles && state.subtitles.selection().delivery !== 'none')) return;
      closeModal();
      showToast('Preparando el recorte. La descarga comenzará al terminar.');
      return;
    }
    try {
      const kind = $('input[name="exportKind"]:checked')?.value || 'video';
      const request = buildRemoteDownloadFields(kind);
      if (state.processingMode === 'client' && state.remoteSource?.sourceId) {
        state.remoteSource.editMediaType = kind;
        startRemoteClientTrimExport({
          output: request.output,
          start: 0,
          end: state.remoteSource.durationSeconds,
          duration: state.remoteSource.durationSeconds,
          precision: selectedExportPrecision(),
        });
        return;
      }
      startRemoteExport(request.fields, request.output);
    } catch (error) {
      showToast(error.message, 'error');
    }
  }

  function setURLLoading(loading) {
    $('#urlInputShell')?.classList.toggle('is-loading', loading);
    $('#urlInput')?.toggleAttribute('aria-busy', loading);
    const status = $('#urlStatus');
    if (status && loading) {
      status.textContent = 'Leyendo el enlace…';
      status.classList.remove('is-error');
    }
  }

  function showURLError(message) {
    setURLLoading(false);
    $('#urlInputShell')?.classList.add('is-error');
    const status = $('#urlStatus');
    if (status) {
      status.textContent = message || 'No se pudo leer este enlace. Comprueba que la URL es correcta y pública.';
      status.classList.add('is-error');
    }
  }

  function revealMediaCard() {
    state.formats = parseFormats();
    state.outputs = parseOutputOptions();
    state.metadata = parseMediaMetadata();
    if (!state.formats.length) {
      showURLError('No se encontraron formatos reproducibles para este enlace.');
      return;
    }
    setURLLoading(false);
    $('#urlInputShell')?.classList.remove('is-error');
    applyMediaMetadata(state.metadata);
    state.remoteSource = state.processingMode === 'client' && state.metadata
      ? { ...state.metadata, outputs: [...state.outputs] }
      : null;
    $('#sourceScreen')?.classList.add('is-hidden');
    $('#mediaResult')?.classList.remove('is-hidden');
    $('#newJobBtn')?.classList.remove('is-hidden');
    populateEditQualityOptions();
    populateRemoteExport();
    monitorRemotePreview();
  }

  function renderRemotePreviewState(job) {
    const proxy = $('#proxyState');
    if (!proxy || !job) return;
    const strong = $('strong', proxy);
    const small = $('small', proxy);
    const cancel = $('#cancelPreviewBtn');
    const terminal = ['done', 'error', 'cancelled'].includes(job.state);
    proxy.classList.toggle('is-running', !terminal);
    proxy.classList.toggle('is-error', job.state === 'error' || job.state === 'cancelled');
    cancel?.classList.toggle('is-hidden', terminal);
    if (job.state === 'done') {
      if (strong) strong.textContent = 'Vídeo y audio listos';
      if (small) small.textContent = 'El editor usará la calidad seleccionada; la salida final se elegirá al exportar.';
      return;
    }
    if (job.state === 'error' || job.state === 'cancelled') {
      if (strong) strong.textContent = job.state === 'cancelled' ? 'Preparación cancelada' : 'No se pudo preparar el medio';
      if (small) small.textContent = job.message || 'Vuelve a analizar el enlace para reintentar.';
      return;
    }
    const percent = Math.round(clamp(Number(job.percent) || 0, 0, 100));
    if (strong) strong.textContent = `Preparando vídeo y audio… ${percent} %`;
    if (small) small.textContent = job.message || 'La descarga continúa en segundo plano.';
  }

  async function cancelRemoteJob(jobID) {
    if (!jobID) return null;
    const response = await fetch(`/api/jobs/${encodeURIComponent(jobID)}`, { method: 'DELETE' });
    if (!response.ok && response.status !== 404) throw new Error('No se pudo cancelar la preparación.');
    return response.status === 404 ? null : response.json();
  }

  async function monitorRemotePreview() {
    const metadata = state.remoteSource;
    if (!metadata?.previewJobId) return;
    const previews = [
      { id: metadata.previewJobId, label: metadata.mediaType === 'audio' ? 'Audio' : 'Vídeo' },
      ...(metadata.audioPreviewJobId && metadata.audioPreviewJobId !== metadata.previewJobId
        ? [{ id: metadata.audioPreviewJobId, label: 'Audio' }]
        : []),
    ];
    const latest = new Map(previews.map((preview) => [preview.id, { state: 'pending', percent: 0, message: '' }]));
    const render = () => {
      const entries = previews.map((preview) => ({ ...preview, job: latest.get(preview.id) }));
      const failed = entries.find(({ job }) => job?.state === 'error' || job?.state === 'cancelled');
      if (failed) {
        renderRemotePreviewState({ state: failed.job.state, message: `${failed.label}: ${failed.job.message || 'No se pudo preparar.'}` });
        return;
      }
      if (entries.every(({ job }) => job?.state === 'done')) {
        renderRemotePreviewState({ state: 'done', percent: 100, message: 'Audio y vídeo listos' });
        return;
      }
      const percent = entries.reduce((sum, { job }) => sum + clamp(Number(job?.percent) || 0, 0, 100), 0) / entries.length;
      const details = entries.map(({ label, job }) => `${label} ${Math.round(clamp(Number(job?.percent) || 0, 0, 100))} %`).join(' · ');
      renderRemotePreviewState({ state: 'running', percent, message: details });
    };
    const cancel = $('#cancelPreviewBtn');
    if (cancel && !cancel.dataset.wired) {
      cancel.dataset.wired = 'true';
      cancel.addEventListener('click', async () => {
        cancel.disabled = true;
        try {
          const jobs = await Promise.all(previews.map((preview) => cancelRemoteJob(preview.id)));
          jobs.forEach((job, index) => { if (job) latest.set(previews[index].id, job); });
          render();
        } catch (error) {
          showToast(error.message, 'error');
        } finally {
          cancel.disabled = false;
        }
      });
    }
    await Promise.all(previews.map(async (preview) => {
      try {
        const job = await pollJob(preview.id, (update) => {
          latest.set(preview.id, update);
          render();
        });
        latest.set(preview.id, job);
      } catch (error) {
        latest.set(preview.id, { state: 'error', message: error.message });
      }
      render();
    }));
  }

  function acceptedLocalFile(file) {
    const ext = (file?.name?.split('.').pop() || '').toLowerCase();
    return ['mp4', 'webm', 'mp3', 'wav', 'm4a'].includes(ext);
  }

  async function openClientLocalEditor(file) {
    $('#uploadProgressLabel')?.classList.remove('is-hidden');
    $('#uploadProgressLabel').textContent = `Analizando ${file.name} en este navegador…`;
    let session = null;
    try {
      const { createLocalMediaSession } = await import('/static/js/local-media-session.js');
      session = await createLocalMediaSession(file);
      releaseClientLocalSession();
      state.clientLocalSession = session;
      state.localMedia = session.metadata;
      $('#uploadProgressLabel').textContent = 'Abriendo el área de trabajo…';
      const params = new URLSearchParams({
        client_local: '1',
        media_type: session.metadata.mediaType,
      });
      await window.htmx.ajax('GET', `/trim?${params}`, {
        target: '#appMain',
        swap: 'innerHTML',
      });
    } catch (error) {
      session?.release?.();
      if (state.clientLocalSession === session) releaseClientLocalSession();
      $('#dropZone')?.classList.add('is-error');
      $('#dropZoneError').textContent = error?.message || 'No se pudo abrir el archivo en este navegador.';
      $('#uploadProgressLabel')?.classList.add('is-hidden');
    }
  }

  async function uploadLocalFile(file) {
    if (!file) return;
    if (!acceptedLocalFile(file)) {
      $('#dropZone')?.classList.add('is-error');
      $('#dropZoneError').textContent = 'Formato no compatible. Usa MP4, WebM, MP3, WAV o M4A.';
      return;
    }
    $('#dropZone')?.classList.remove('is-error');
    $('#dropZoneError').textContent = '';
    if (state.processingMode === 'client') {
      await openClientLocalEditor(file);
      return;
    }
    $('#uploadProgressLabel')?.classList.remove('is-hidden');
    $('#uploadProgressLabel').textContent = `Subiendo ${file.name} · 0 %`;
    const data = new FormData();
    data.append('file', file, file.name);
    const request = new XMLHttpRequest();
    request.open('POST', '/api/upload');
    request.responseType = 'json';
    request.upload.addEventListener('progress', (event) => {
      if (!event.lengthComputable) return;
      const percent = Math.round((event.loaded / event.total) * 100);
      $('#uploadProgressLabel').textContent = `Subiendo ${file.name} · ${percent} %`;
    });
    request.addEventListener('load', () => {
      if (request.status < 200 || request.status >= 300) {
        $('#dropZone')?.classList.add('is-error');
        const message = request.response?.message;
        $('#dropZoneError').textContent = message || 'No se pudo subir el archivo. Inténtalo de nuevo.';
        return;
      }
      const response = request.response || {};
      const mediaID = response.mediaId || response.id;
      if (!mediaID) {
        $('#dropZoneError').textContent = 'La subida terminó, pero el backend no devolvió el identificador del medio.';
        return;
      }
      $('#uploadProgressLabel').textContent = 'Abriendo el área de trabajo…';
      location.assign(`/trim?media=${encodeURIComponent(mediaID)}`);
    });
    request.addEventListener('error', () => {
      $('#dropZone')?.classList.add('is-error');
      $('#dropZoneError').textContent = 'No se pudo conectar con el servidor durante la subida.';
    });
    request.send(data);
  }

  async function stageForEditing(kind) {
    const buttons = [$('#editVideoBtn'), $('#editAudioBtn')].filter(Boolean);
    const proxy = $('#proxyState');
    try {
      buttons.forEach((button) => { button.disabled = true; });
      proxy?.classList.add('is-running');
      proxy?.classList.remove('is-error');
      if (state.processingMode === 'client' && state.remoteSource?.sourceId && state.remoteSource?.previewJobId) {
        const params = new URLSearchParams({
          source: state.remoteSource.sourceId,
          media_type: kind,
        });
        location.assign(`/trim?${params}`);
        return;
      }
      const preferredFormatID = kind === 'audio'
        ? $('#mediaAudioQualitySelect')?.value
        : $('#mediaVideoQualitySelect')?.value;
      const fields = buildStageFields(kind, preferredFormatID);
      const body = new URLSearchParams(fields);
      const response = await fetch('/api/stage/start', {
        method: 'POST',
        headers: { 'Content-Type': 'application/x-www-form-urlencoded' },
        body: body.toString(),
      });
      if (!response.ok) {
        const contract = await loadExportContract();
        throw await contract.readAPIError(response, 'No se pudo preparar el medio.');
      }
      const { id } = await response.json();
      if (!id) throw new Error('El backend no devolvió un identificador de preparación.');
      const result = await pollJob(id, (job) => {
        const percent = Math.round(clamp(Number(job.percent) || 0, 0, 100));
        const strong = $('strong', proxy);
        const small = $('small', proxy);
        if (strong) strong.textContent = `Preparando editor de ${kind === 'audio' ? 'audio' : 'vídeo'}… ${percent} %`;
        if (small) small.textContent = job.message || `Descargando la calidad de ${kind === 'audio' ? 'audio' : 'vídeo'} seleccionada.`;
      });
      if (!result.fileName) throw new Error('El archivo preparado no está disponible.');
      location.assign(`/trim?media=${encodeURIComponent(result.fileName)}`);
    } catch (error) {
      syncEditButtonAvailability();
      proxy?.classList.remove('is-running');
      proxy?.classList.add('is-error');
      const strong = $('strong', proxy);
      const small = $('small', proxy);
      if (strong) strong.textContent = 'No se pudo obtener el medio';
      if (small) small.textContent = error.message || 'Puede ser privado o no estar disponible en tu región.';
    }
  }

  function initHome() {
    const home = $('#homeFlow');
    if (!home) return;
    $('#newJobBtn')?.classList.add('is-hidden');
    state.trim = null;
    if (home.dataset.wired) return;
    home.dataset.wired = 'true';
    const input = $('#urlInput');
    const clearButton = $('#clearUrlBtn');
    input?.addEventListener('input', () => {
      clearButton?.classList.toggle('is-hidden', !input.value);
      $('#urlInputShell')?.classList.remove('is-error');
      $('#urlStatus')?.classList.remove('is-error');
      if (!input.value) $('#urlStatus').textContent = '';
    });
    input?.addEventListener('paste', () => window.setTimeout(() => {
      input.value = sanitizeYouTubeURL(input.value);
      clearButton?.classList.toggle('is-hidden', !input.value);
    }, 0));
    input?.addEventListener('change', () => { input.value = sanitizeYouTubeURL(input.value); });
    clearButton?.addEventListener('click', () => {
      input.value = '';
      clearButton.classList.add('is-hidden');
      $('#urlStatus').textContent = '';
      $('#urlInputShell')?.classList.remove('is-error');
      input.focus();
    });

    $('#fileInput')?.addEventListener('change', (event) => uploadLocalFile(event.target.files?.[0]));
    const dropZone = $('#dropZone');
    dropZone?.addEventListener('dragover', (event) => { event.preventDefault(); dropZone.classList.add('is-dragging'); });
    dropZone?.addEventListener('dragleave', () => dropZone.classList.remove('is-dragging'));
    dropZone?.addEventListener('drop', (event) => {
      event.preventDefault();
      dropZone.classList.remove('is-dragging');
      uploadLocalFile(event.dataTransfer?.files?.[0]);
    });

    let dragDepth = 0;
    window.addEventListener('dragenter', (event) => {
      if (!event.dataTransfer?.types?.includes('Files')) return;
      dragDepth += 1;
      $('#dropOverlay')?.classList.add('is-visible');
    });
    window.addEventListener('dragleave', () => {
      dragDepth = Math.max(0, dragDepth - 1);
      if (!dragDepth) $('#dropOverlay')?.classList.remove('is-visible');
    });
    window.addEventListener('dragover', (event) => {
      if (event.dataTransfer?.types?.includes('Files')) event.preventDefault();
    });
    window.addEventListener('drop', (event) => {
      if (!event.dataTransfer?.files?.length) return;
      event.preventDefault();
      dragDepth = 0;
      $('#dropOverlay')?.classList.remove('is-visible');
      if (!dropZone?.contains(event.target)) uploadLocalFile(event.dataTransfer.files[0]);
    });

    $('#downloadMediaBtn')?.addEventListener('click', () => openExport('remote'));
    $('#editVideoBtn')?.addEventListener('click', () => stageForEditing('video'));
    $('#editAudioBtn')?.addEventListener('click', () => stageForEditing('audio'));
  }

  function isFormatsRequest(event) {
    const element = event?.detail?.elt;
    const target = event?.detail?.target;
    return element?.id === 'urlForm' || element?.closest?.('#urlForm') || target?.id === 'formatsBody';
  }

  function initHTMXEvents() {
    if (document.body.dataset.htmxWired) return;
    document.body.dataset.htmxWired = 'true';
    document.body.addEventListener('htmx:beforeRequest', (event) => {
      if (!isFormatsRequest(event)) return;
      const input = $('#urlInput');
      if (input) input.value = sanitizeYouTubeURL(input.value);
      setURLLoading(true);
    });
    document.body.addEventListener('htmx:afterOnLoad', (event) => {
      if (event.detail?.target?.id === 'formatsBody') revealMediaCard();
    });
    document.body.addEventListener('htmx:afterRequest', (event) => {
      if (!isFormatsRequest(event)) return;
      if (event.detail?.successful === false) showURLError();
    });
    document.body.addEventListener('htmx:responseError', (event) => {
      if (isFormatsRequest(event)) showURLError();
    });
    document.body.addEventListener('htmx:beforeCleanupElement', (event) => {
      if (event.detail?.elt === $('#trimWorkspace')) {
        state.subtitles?.destroy();
        state.subtitles = null;
        state.trim = null;
      }
    });
    document.body.addEventListener('htmx:afterSwap', () => initializePage());
  }

  function secondsToTimecode(value) {
    if (!Number.isFinite(value)) return '00:00:00.000';
    const totalMilliseconds = Math.max(0, Math.round(value * 1000));
    const hours = Math.floor(totalMilliseconds / 3600000);
    const minutes = Math.floor((totalMilliseconds % 3600000) / 60000);
    const seconds = Math.floor((totalMilliseconds % 60000) / 1000);
    const milliseconds = totalMilliseconds % 1000;
    return `${String(hours).padStart(2, '0')}:${String(minutes).padStart(2, '0')}:${String(seconds).padStart(2, '0')}.${String(milliseconds).padStart(3, '0')}`;
  }

  function secondsToClock(value, withHours = false) {
    if (!Number.isFinite(value)) return withHours ? '00:00:00' : '00:00';
    const total = Math.max(0, Math.floor(value));
    const hours = Math.floor(total / 3600);
    const minutes = Math.floor((total % 3600) / 60);
    const seconds = total % 60;
    if (withHours || hours > 0) return `${String(hours).padStart(2, '0')}:${String(minutes).padStart(2, '0')}:${String(seconds).padStart(2, '0')}`;
    return `${String(minutes).padStart(2, '0')}:${String(seconds).padStart(2, '0')}`;
  }

  function parseTimecode(raw) {
    const text = String(raw || '').trim().replace(',', '.');
    if (!text) return NaN;
    if (!text.includes(':')) return Number.parseFloat(text);
    const parts = text.split(':');
    if (parts.length === 3) {
      return (Number.parseInt(parts[0], 10) || 0) * 3600 +
        (Number.parseInt(parts[1], 10) || 0) * 60 +
        (Number.parseFloat(parts[2]) || 0);
    }
    if (parts.length === 2) return (Number.parseInt(parts[0], 10) || 0) * 60 + (Number.parseFloat(parts[1]) || 0);
    return NaN;
  }

  function humanDuration(value) {
    const seconds = Math.max(0, Math.round(value));
    const hours = Math.floor(seconds / 3600);
    const minutes = Math.floor((seconds % 3600) / 60);
    const rest = seconds % 60;
    return [hours ? `${hours} h` : '', minutes ? `${minutes} min` : '', rest ? `${rest} s` : ''].filter(Boolean).join(' ') || '0 s';
  }

  function friendlyMediaName(media) {
    let decoded = media || 'Medio preparado';
    try { decoded = decodeURIComponent(decoded); } catch (_) {}
    return decoded.replace(/^mediaflow-[a-f0-9]+-/i, '').replace(/^mediaflow-[a-f0-9]+/i, 'Medio preparado').replace(/[-_]+/g, ' ');
  }

  function initTrim() {
    const workspace = $('#trimWorkspace');
    if (!workspace || workspace.dataset.wired) return;
    workspace.dataset.wired = 'true';
    const player = $('#trimPlayer');
    if (!player) return;
    const clientLocal = workspace.dataset.clientLocal === 'true';
    const clientSession = clientLocal ? state.clientLocalSession : null;
    const remoteSourceID = workspace.dataset.remoteSourceId || '';
    const remoteJobID = workspace.dataset.remoteJobId || '';
    const remoteSource = remoteSourceID ? {
      sourceId: remoteSourceID,
      previewJobId: remoteJobID,
      previewArtifactId: workspace.dataset.remoteArtifactId || '',
      audioPreviewJobId: workspace.dataset.remoteAudioJobId || '',
      audioPreviewArtifactId: workspace.dataset.remoteAudioArtifactId || '',
      previewHasAudio: workspace.dataset.remotePreviewHasAudio === 'true',
      previewContainer: workspace.dataset.remotePreviewContainer || 'mp4',
      previewVideoCodec: workspace.dataset.remotePreviewVideoCodec || '',
      audioPreviewContainer: workspace.dataset.remoteAudioPreviewContainer || 'm4a',
      audioPreviewCodec: workspace.dataset.remoteAudioPreviewCodec || '',
      title: workspace.dataset.remoteTitle || 'Medio remoto',
      durationSeconds: Number(workspace.dataset.remoteDurationSeconds) || 0,
      width: Number(workspace.dataset.remoteWidth) || 0,
      height: Number(workspace.dataset.remoteHeight) || 0,
      expiresAt: workspace.dataset.remoteExpiresAt || '',
      outputs: parseOutputOptions('#remoteExportOptions [data-remote-output-option]'),
    } : null;
    if (remoteSource) state.remoteSource = remoteSource;
    if (clientLocal && (!clientSession?.file || !clientSession.objectURL)) {
      showToast('La sesión del archivo local ya no está disponible. Selecciona el archivo de nuevo.', 'error');
      return;
    }
    const isAudio = workspace.dataset.audio === 'true';
    let audioView = isAudio;
    if (remoteSource) remoteSource.editMediaType = isAudio ? 'audio' : 'video';
    const media = clientSession?.file?.name || remoteSource?.title || new URLSearchParams(location.search).get('media') || workspace.dataset.mediaUrl.split('/').pop();
    state.localMedia = clientSession ? {
      ...clientSession.metadata,
      clientLocal: true,
    } : workspace.dataset.mediaId ? {
      mediaId: workspace.dataset.mediaId,
      originalName: workspace.dataset.originalName || 'Medio preparado',
      sizeBytes: Number(workspace.dataset.sizeBytes) || 0,
      size: workspace.dataset.mediaSize || 'No disponible',
      durationSeconds: Number(workspace.dataset.durationSeconds) || 0,
      mediaType: workspace.dataset.mediaType || (isAudio ? 'audio' : 'video'),
      container: workspace.dataset.container || '',
      mimeType: workspace.dataset.mimeType || '',
      width: Number(workspace.dataset.width) || null,
      height: Number(workspace.dataset.height) || null,
      videoCodec: workspace.dataset.videoCodec || '',
      audioCodec: workspace.dataset.audioCodec || '',
      availableOutputs: String(workspace.dataset.availableOutputs || 'original').split(',').filter(Boolean),
    } : null;
    if (clientSession) player.src = clientSession.objectURL;
    $('#workspaceTitle').textContent = state.localMedia?.originalName || remoteSource?.title || friendlyMediaName(media);
    $('#newJobBtn')?.classList.remove('is-hidden');

    const playerBox = $('#playerBox');
    const waveformView = $('#waveformView');
    const waveCanvas = $('#waveCanvas');
    const timeline = $('#timeline');
    const progress = $('#tlProgress');
    const timelinePlayhead = $('#timelinePlayhead');
    const segment = $('#segment');
    const handleStart = $('#handleStart');
    const handleEnd = $('#handleEnd');
    const waveHandleStart = $('#waveformHandleStart');
    const waveHandleEnd = $('#waveformHandleEnd');
    const startInput = $('#startTime');
    const endInput = $('#endTime');
    let selectionStart = null;
    let selectionEnd = null;
    let duration = 0;
    let rangeStop = null;
    let rangeStopTimer = 0;
    let preciseAudioContext = null;
    let preciseAudioPreview = null;
    let preciseAudioGeneration = 0;
    let raf = 0;
    let dirty = false;
    let waveform = null;
    let waveformAudioSource = remoteSource?.audioPreviewArtifactId
      ? `/api/artifacts/${encodeURIComponent(remoteSource.audioPreviewArtifactId)}/content`
      : (clientSession?.objectURL || workspace.dataset.mediaUrl || player.currentSrc || player.src || '');

    function syncVideoOrientation() {
      if (isAudio || !(player instanceof HTMLVideoElement)) return;
      const width = player.videoWidth || state.localMedia?.width || remoteSource?.width || 0;
      const height = player.videoHeight || state.localMedia?.height || remoteSource?.height || 0;
      playerBox.classList.toggle('is-portrait', width > 0 && height > width);
    }

    function currentPlaybackTime() {
      if (!preciseAudioPreview) return player.currentTime;
      const elapsed = Math.max(0, preciseAudioPreview.context.currentTime - preciseAudioPreview.startedAt);
      return clamp(
        preciseAudioPreview.start + elapsed * preciseAudioPreview.playbackRate,
        preciseAudioPreview.start,
        preciseAudioPreview.end,
      );
    }

    function playbackIsActive() {
      return Boolean(preciseAudioPreview) || (!player.paused && !player.ended);
    }

    function setPlayIcon(playing) {
      const icon = $('#ppIcon');
      if (!icon) return;
      icon.innerHTML = playing
        ? '<path d="M6 5h4v14H6zM14 5h4v14h-4z"></path>'
        : '<path d="M8 5v14l11-7z"></path>';
      $('#ppBtn')?.setAttribute('aria-label', playing ? 'Pausar' : 'Reproducir');
    }

    function updatePlaybackUI() {
      if (!duration) return;
      const playbackTime = currentPlaybackTime();
      const ratio = clamp(playbackTime / duration, 0, 1);
      progress.style.width = `${ratio * 100}%`;
      timelinePlayhead.style.left = `${ratio * 100}%`;
      timeline.setAttribute('aria-valuenow', String(Math.round(ratio * 100)));
      $('#currentTime').textContent = secondsToClock(playbackTime);
      if (waveCanvas && waveform) {
        const x = waveform.timeToX(playbackTime);
        const visible = x >= 0 && x <= waveCanvas.clientWidth;
        $('#playhead').style.display = visible && playbackIsActive() ? 'block' : 'none';
        $('#playhead').style.transform = `translateX(${x}px)`;
      }
    }

    function playbackLoop() {
      if (!preciseAudioPreview && shouldStopRangePlayback()) {
        finishRangePlayback();
        raf = 0;
        return;
      }
      updatePlaybackUI();
      if (!playbackIsActive()) { raf = 0; return; }
      raf = requestAnimationFrame(playbackLoop);
    }

    function clearRangeStopTimer() {
      if (!rangeStopTimer) return;
      window.clearTimeout(rangeStopTimer);
      rangeStopTimer = 0;
    }

    function shouldStopRangePlayback() {
      return Number.isFinite(rangeStop) && player.currentTime >= rangeStop;
    }

    function finishRangePlayback() {
      if (!Number.isFinite(rangeStop)) return false;
      const stopAt = rangeStop;
      rangeStop = null;
      clearRangeStopTimer();
      player.pause();
      player.currentTime = stopAt;
      updatePlaybackUI();
      return true;
    }

    function scheduleRangeStop() {
      clearRangeStopTimer();
      if (!Number.isFinite(rangeStop) || player.paused || player.ended) return;
      const remaining = rangeStop - player.currentTime;
      if (remaining <= 0) {
        finishRangePlayback();
        return;
      }
      const playbackRate = Math.max(.01, Math.abs(player.playbackRate) || 1);
      const delay = Math.max(0, remaining / playbackRate * 1000);
      rangeStopTimer = window.setTimeout(() => {
        rangeStopTimer = 0;
        finishRangePlayback();
      }, delay);
    }

    function updateSelectionUI() {
      if (!duration) return;
      const startSet = Number.isFinite(selectionStart);
      const endSet = Number.isFinite(selectionEnd);
      if (startSet) selectionStart = clamp(selectionStart, 0, duration);
      if (endSet) selectionEnd = clamp(selectionEnd, 0, duration);
      if (startSet && endSet && selectionEnd < selectionStart) selectionEnd = selectionStart;

      const hasSelection = startSet && endSet;
      const left = startSet ? (selectionStart / duration) * 100 : 0;
      const right = endSet ? 100 - (selectionEnd / duration) * 100 : 0;
      segment.style.display = hasSelection ? 'block' : 'none';
      if (hasSelection) {
        segment.style.left = `${left}%`;
        segment.style.right = `${right}%`;
      }
      handleStart.style.display = startSet ? 'block' : 'none';
      handleEnd.style.display = endSet ? 'block' : 'none';
      if (startSet) handleStart.style.left = `${left}%`;
      if (endSet) handleEnd.style.left = `${100 - right}%`;
      startInput.value = startSet ? secondsToTimecode(selectionStart) : '—';
      endInput.value = endSet ? secondsToTimecode(selectionEnd) : '—';

      const summary = $('#cutSummary');
      if (!startSet && !endSet) {
        summary.textContent = 'Sin rango de corte seleccionado';
      } else if (!endSet) {
        summary.textContent = `Inicio: ${secondsToTimecode(selectionStart)} · selecciona el final`;
      } else if (!startSet) {
        summary.textContent = `Fin: ${secondsToTimecode(selectionEnd)} · selecciona el inicio`;
      } else if (selectionStart <= 0.001 && Math.abs(selectionEnd - duration) <= 0.001) {
        summary.textContent = `Corte: medio completo · ${humanDuration(duration)}`;
      } else {
        summary.textContent = `Corte: ${secondsToTimecode(selectionStart)} → ${secondsToTimecode(selectionEnd)} · ${humanDuration(selectionEnd - selectionStart)}`;
      }

      if (audioView && waveCanvas && waveform) {
        const width = waveCanvas.clientWidth;
        const startX = startSet ? waveform.timeToX(selectionStart) : NaN;
        const endX = endSet ? waveform.timeToX(selectionEnd) : NaN;
        const startVisible = Number.isFinite(startX) && startX >= -1 && startX <= width + 1;
        const endVisible = Number.isFinite(endX) && endX >= -1 && endX <= width + 1;
        waveHandleStart.style.display = startVisible ? 'block' : 'none';
        waveHandleEnd.style.display = endVisible ? 'block' : 'none';
        if (startVisible) waveHandleStart.style.left = `${startX}px`;
        if (endVisible) waveHandleEnd.style.left = `${endX}px`;
        waveform.draw();
      } else if (waveform) {
        waveHandleStart.style.display = 'none';
        waveHandleEnd.style.display = 'none';
      }
    }

    function setSelection(start, end, markDirty = true) {
      if (start !== undefined) selectionStart = Number.isFinite(start) ? start : null;
      if (end !== undefined) selectionEnd = Number.isFinite(end) ? end : null;
      if (Number.isFinite(selectionStart) && Number.isFinite(selectionEnd) && selectionEnd < selectionStart) {
        if (start !== undefined && end === undefined) selectionStart = selectionEnd;
        else selectionEnd = selectionStart;
      }
      dirty ||= markDirty;
      updateSelectionUI();
      state.subtitles?.sync();
    }

    function playMediaElementRange(start, end) {
      if (!(duration > 0 && end > start)) return;
      clearRangeStopTimer();
      rangeStop = clamp(end, 0, duration);
      player.currentTime = clamp(start, 0, duration);
      player.play().then(scheduleRangeStop).catch(() => {});
    }

    function stopPreciseAudioPreview(finalTime, invalidate = true) {
      if (invalidate) preciseAudioGeneration += 1;
      const preview = preciseAudioPreview;
      if (!preview) return false;
      const stopAt = Number.isFinite(finalTime) ? finalTime : currentPlaybackTime();
      preciseAudioPreview = null;
      preview.source.onended = null;
      try { preview.source.stop(); } catch (_) {}
      try { preview.source.disconnect(); } catch (_) {}
      player.currentTime = clamp(stopAt, 0, duration);
      setPlayIcon(false);
      if (raf) cancelAnimationFrame(raf);
      raf = 0;
      updatePlaybackUI();
      return true;
    }

    async function playPreciseAudioRange(start, end) {
      const AudioContextClass = window.AudioContext || window.webkitAudioContext;
      if (!audioView || !AudioContextClass || !waveform?.getDecodedBuffer) return false;

      const generation = preciseAudioGeneration + 1;
      preciseAudioGeneration = generation;
      stopPreciseAudioPreview(undefined, false);
      clearRangeStopTimer();
      rangeStop = null;
      player.pause();

      try {
        if (!preciseAudioContext || preciseAudioContext.state === 'closed') {
          preciseAudioContext = new AudioContextClass();
        }
        const resume = preciseAudioContext.state === 'suspended'
          ? preciseAudioContext.resume()
          : Promise.resolve();
        const [buffer] = await Promise.all([waveform.getDecodedBuffer(), resume]);
        if (generation !== preciseAudioGeneration) return true;
        if (!buffer) return false;

        const exactStart = clamp(start, 0, Math.min(duration, buffer.duration));
        const exactEnd = clamp(end, exactStart, Math.min(duration, buffer.duration));
        if (!(exactEnd > exactStart)) return false;

        const source = preciseAudioContext.createBufferSource();
        const playbackRate = Math.max(.01, Math.abs(player.playbackRate) || 1);
        const startedAt = preciseAudioContext.currentTime + .005;
        source.buffer = buffer;
        source.playbackRate.value = playbackRate;
        source.connect(preciseAudioContext.destination);
        const preview = {
          context: preciseAudioContext,
          source,
          start: exactStart,
          end: exactEnd,
          playbackRate,
          startedAt,
        };
        preciseAudioPreview = preview;
        player.currentTime = exactStart;
        source.onended = () => {
          if (preciseAudioPreview !== preview) return;
          preciseAudioPreview = null;
          try { source.disconnect(); } catch (_) {}
          player.currentTime = exactEnd;
          setPlayIcon(false);
          if (raf) cancelAnimationFrame(raf);
          raf = 0;
          updatePlaybackUI();
        };
        source.start(startedAt, exactStart);
        source.stop(startedAt + (exactEnd - exactStart) / playbackRate);
        setPlayIcon(true);
        updatePlaybackUI();
        if (!raf) raf = requestAnimationFrame(playbackLoop);
        return true;
      } catch (_) {
        if (generation === preciseAudioGeneration) stopPreciseAudioPreview(undefined, false);
        return false;
      }
    }

    function playRange(start, end) {
      if (!(duration > 0 && end > start)) return;
      if (!audioView) {
        playMediaElementRange(start, end);
        return;
      }
      playPreciseAudioRange(start, end).then((started) => {
        if (!started) playMediaElementRange(start, end);
      });
    }

    function seekTimeline(event) {
      if (event.target.closest('.timeline-handle')) return;
      stopPreciseAudioPreview();
      const rect = timeline.getBoundingClientRect();
      player.currentTime = clamp((event.clientX - rect.left) / rect.width, 0, 1) * duration;
      updatePlaybackUI();
    }

    function bindHandle(handle, surface, which, timeFromX) {
      if (!handle) return;
      let activePointer = null;

      const removeDragListeners = () => {
        window.removeEventListener('pointermove', moveHandle);
        window.removeEventListener('pointerup', stopHandle);
        window.removeEventListener('pointercancel', cancelHandle);
        window.removeEventListener('blur', cancelHandle);
        document.removeEventListener('visibilitychange', cancelHiddenHandle);
        document.removeEventListener('keydown', cancelHandleWithEscape);
        handle.removeEventListener('lostpointercapture', cancelHandle);
      };

      const stopHandle = (event) => {
        if (!activePointer) return;
        if (event?.pointerId !== undefined && event.pointerId !== activePointer.id) return;
        const pointerID = activePointer.id;
        activePointer = null;
        removeDragListeners();
        handle.classList.remove('dragging');
        if (handle.hasPointerCapture?.(pointerID)) handle.releasePointerCapture(pointerID);
      };

      const cancelHandle = (event) => stopHandle(event);
      const cancelHiddenHandle = () => {
        if (document.visibilityState === 'hidden') stopHandle();
      };
      const cancelHandleWithEscape = (event) => {
        if (event.key !== 'Escape' || !activePointer) return;
        event.preventDefault();
        stopHandle();
      };
      const moveHandle = (event) => {
        if (!activePointer || event.pointerId !== activePointer.id) return;
        // A mouse move without a pressed button means its pointerup was lost.
        if (event.pointerType !== 'touch' && event.buttons === 0) {
          stopHandle(event);
          return;
        }
        const rect = surface.getBoundingClientRect();
        const x = clamp(event.clientX - rect.left, 0, rect.width);
        const time = timeFromX ? timeFromX(x) : (x / rect.width) * duration;
        if (which === 'start') {
          setSelection(Number.isFinite(selectionEnd) ? Math.min(time, selectionEnd) : time, undefined);
        } else {
          setSelection(undefined, Number.isFinite(selectionStart) ? Math.max(time, selectionStart) : time);
        }
      };

      handle.addEventListener('pointerdown', (event) => {
        if (!event.isPrimary || (event.pointerType === 'mouse' && event.button !== 0)) return;
        event.preventDefault();
        event.stopPropagation();
        stopHandle();
        activePointer = { id: event.pointerId };
        handle.setPointerCapture?.(event.pointerId);
        handle.classList.add('dragging');
        window.addEventListener('pointermove', moveHandle);
        window.addEventListener('pointerup', stopHandle);
        window.addEventListener('pointercancel', cancelHandle);
        window.addEventListener('blur', cancelHandle);
        document.addEventListener('visibilitychange', cancelHiddenHandle);
        document.addEventListener('keydown', cancelHandleWithEscape);
        handle.addEventListener('lostpointercapture', cancelHandle);
      });
    }

    function setupWaveform() {
      if (!waveCanvas) return null;
      const navigation = window.MediaFlowWaveformNavigation;
      if (!navigation) throw new Error('No se ha cargado la navegación de la onda de audio.');
      let decoded = null;
      let loading = null;
      let zoom = 1;
      let viewportStart = 0;
      let viewportEnd = duration;

      function colors() {
        const styles = getComputedStyle(document.documentElement);
        return {
          wave: styles.getPropertyValue('--wave-selected').trim() || '#ffb020',
          region: styles.getPropertyValue('--wave-region').trim() || styles.getPropertyValue('--timeline-region').trim() || 'rgba(96,165,250,.15)',
          grid: styles.getPropertyValue('--border-default').trim() || '#2e3842',
          background: styles.getPropertyValue('--bg-inset').trim() || '#0b0e11',
        };
      }

      async function decode() {
        if (decoded) return decoded;
        if (loading) return loading;
        const source = waveformAudioSource || player.currentSrc || player.src;
        if (!source) return null;
        loading = (async () => {
          try {
            const AudioContextClass = window.AudioContext || window.webkitAudioContext;
            if (!AudioContextClass) return null;
            const context = new AudioContextClass();
            const response = await fetch(source, { credentials: 'same-origin' });
            const buffer = await response.arrayBuffer();
            decoded = await context.decodeAudioData(buffer.slice(0));
            await context.close();
            return decoded;
          } catch (_) {
            loading = null;
            return null;
          }
        })();
        return loading;
      }

      function timeToX(time) {
        const span = viewportEnd - viewportStart || duration || 1;
        return ((time - viewportStart) / span) * waveCanvas.clientWidth;
      }

      function xToTime(x) {
        const span = viewportEnd - viewportStart || duration || 1;
        return viewportStart + clamp(x / waveCanvas.clientWidth, 0, 1) * span;
      }

      async function draw() {
        if (!(duration > 0)) return;
        const buffer = decoded || await decode();
        const dpr = Math.max(1, window.devicePixelRatio || 1);
        const width = Math.max(1, Math.floor(waveCanvas.clientWidth));
        const height = Math.max(1, Math.floor(waveCanvas.clientHeight));
        if (waveCanvas.width !== Math.floor(width * dpr) || waveCanvas.height !== Math.floor(height * dpr)) {
          waveCanvas.width = Math.floor(width * dpr);
          waveCanvas.height = Math.floor(height * dpr);
        }
        const context = waveCanvas.getContext('2d');
        context.setTransform(dpr, 0, 0, dpr, 0, 0);
        context.clearRect(0, 0, width, height);
        const palette = colors();
        context.fillStyle = palette.background;
        context.fillRect(0, 0, width, height);

        context.fillStyle = palette.grid;
        context.fillRect(0, Math.floor(height / 2), width, 1);
        if (buffer) {
          const leftChannel = buffer.getChannelData(0);
          const rightChannel = buffer.numberOfChannels > 1 ? buffer.getChannelData(1) : null;
          const audioDuration = buffer.duration || duration || 1;
          const viewportStartSample = clamp(Math.floor((viewportStart / audioDuration) * leftChannel.length), 0, leftChannel.length - 1);
          const viewportEndSample = clamp(Math.ceil((viewportEnd / audioDuration) * leftChannel.length), viewportStartSample + 1, leftChannel.length);
          const viewportSamples = Math.max(1, viewportEndSample - viewportStartSample);
          const amplitude = height / 2 * .95;

          context.fillStyle = palette.wave;
          for (let x = 0; x < width; x += 1) {
            const sampleStart = viewportStartSample + Math.floor((x / width) * viewportSamples);
            const sampleEnd = Math.min(leftChannel.length, viewportStartSample + Math.floor(((x + 1) / width) * viewportSamples));
            let minimum = 1;
            let maximum = -1;
            for (let index = sampleStart; index < Math.max(sampleStart + 1, sampleEnd); index += 1) {
              const left = leftChannel[index] || 0;
              const sample = rightChannel ? (left + (rightChannel[index] || 0)) / 2 : left;
              if (sample < minimum) minimum = sample;
              if (sample > maximum) maximum = sample;
            }
            const barHeight = Math.max(1, (maximum - minimum) * amplitude);
            const centerOffset = -((maximum + minimum) / 2) * amplitude;
            context.fillRect(x, height / 2 + centerOffset - barHeight / 2, 1, barHeight);
          }
        }

        const hasSelection = Number.isFinite(selectionStart) && Number.isFinite(selectionEnd) && selectionEnd > selectionStart;
        if (hasSelection) {
          const selectionLeft = clamp(timeToX(selectionStart), 0, width);
          const selectionRight = clamp(timeToX(selectionEnd), 0, width);
          context.fillStyle = palette.region;
          if (selectionRight > selectionLeft) context.fillRect(selectionLeft, 0, selectionRight - selectionLeft, height);
        }
      }

      function refreshViewport() {
        const level = $('#zoomLevel');
        if (level) {
          const maximum = navigation.maxZoomForDuration(duration);
          level.textContent = `${zoom.toFixed(zoom < 100 ? 1 : 0)}×`;
          level.title = `Zoom máximo para este audio: ${maximum.toFixed(maximum < 100 ? 1 : 0)}×`;
        }
        updateSelectionUI();
      }

      function zoomAt(x, factor) {
        if (!duration) return;
        const ratio = clamp(x / waveCanvas.clientWidth, 0, 1);
        const next = navigation.zoomViewport({
          duration,
          start: viewportStart,
          end: viewportEnd,
          zoom,
          factor,
          anchorRatio: ratio,
          maxZoom: navigation.maxZoomForDuration(duration),
        });
        zoom = next.zoom;
        viewportStart = next.start;
        viewportEnd = next.end;
        refreshViewport();
      }

      function panByPixels(deltaPixels) {
        if (!duration || zoom <= 1) return;
        const next = navigation.panViewport({
          duration,
          start: viewportStart,
          end: viewportEnd,
          deltaPixels,
          surfaceWidth: waveCanvas.clientWidth,
        });
        viewportStart = next.start;
        viewportEnd = next.end;
        refreshViewport();
      }

      function reset() {
        zoom = 1;
        viewportStart = 0;
        viewportEnd = duration;
        refreshViewport();
      }

      function reload() {
        decoded = null;
        loading = null;
        reset();
        if (audioView) draw();
      }

      function setSource(source) {
        const next = String(source || '');
        if (next === waveformAudioSource && (decoded || loading)) return;
        waveformAudioSource = next;
        reload();
      }

      playerBox.addEventListener('wheel', (event) => {
        if (event.target !== waveCanvas && !event.target.closest?.('.waveform-handle')) return;
        event.preventDefault();
        const rect = waveCanvas.getBoundingClientRect();
        const deltas = navigation.normalizeWheelDeltas(event, rect.width);
        const gesture = navigation.classifyWheelGesture({
          deltaX: deltas.x,
          deltaY: deltas.y,
          shiftKey: event.shiftKey,
        });
        if (gesture.kind === 'pan') {
          panByPixels(gesture.delta);
          return;
        }
        if (gesture.kind === 'zoom') {
          const factor = Math.exp(-gesture.delta * .0025);
          zoomAt(event.clientX - rect.left, factor);
        }
      }, { passive: false });
      $('#zoomInBtn')?.addEventListener('click', () => zoomAt(waveCanvas.clientWidth / 2, 2));
      $('#zoomOutBtn')?.addEventListener('click', () => zoomAt(waveCanvas.clientWidth / 2, .5));
      $('#zoomResetBtn')?.addEventListener('click', reset);

      let pointer = null;

      const removeWavePointerListeners = () => {
        window.removeEventListener('pointermove', moveWavePointer);
        window.removeEventListener('pointerup', finishWavePointer);
        window.removeEventListener('pointercancel', cancelWavePointer);
        window.removeEventListener('blur', cancelWavePointer);
        document.removeEventListener('visibilitychange', cancelHiddenWavePointer);
        document.removeEventListener('keydown', cancelWavePointerWithEscape);
        waveCanvas.removeEventListener('lostpointercapture', cancelWavePointer);
      };

      const endWavePointer = (event, seekOnClick = false) => {
        if (!pointer) return;
        if (event?.pointerId !== undefined && event.pointerId !== pointer.id) return;
        const finishedPointer = pointer;
        pointer = null;
        removeWavePointerListeners();
        if (waveCanvas.hasPointerCapture?.(finishedPointer.id)) waveCanvas.releasePointerCapture(finishedPointer.id);
        if (seekOnClick && !finishedPointer.moved) {
          stopPreciseAudioPreview();
          player.currentTime = finishedPointer.time;
          updatePlaybackUI();
        }
      };

      const finishWavePointer = (event) => endWavePointer(event, true);
      const cancelWavePointer = (event) => endWavePointer(event, false);
      const cancelHiddenWavePointer = () => {
        if (document.visibilityState === 'hidden') endWavePointer();
      };
      const cancelWavePointerWithEscape = (event) => {
        if (event.key !== 'Escape' || !pointer) return;
        event.preventDefault();
        endWavePointer();
      };
      const moveWavePointer = (event) => {
        if (!pointer || pointer.id !== event.pointerId) return;
        // This recovers from browsers occasionally dropping pointerup while
        // still delivering hover moves after the mouse button was released.
        if (event.pointerType !== 'touch' && event.buttons === 0) {
          finishWavePointer(event);
          return;
        }
        const rect = waveCanvas.getBoundingClientRect();
        const x = clamp(event.clientX - rect.left, 0, rect.width);
        if (Math.abs(x - pointer.x) > 3) pointer.moved = true;
        if (!pointer.moved) return;
        const current = xToTime(x);
        setSelection(Math.min(pointer.time, current), Math.max(pointer.time, current));
      };

      waveCanvas.addEventListener('pointerdown', (event) => {
        if (!event.isPrimary || (event.pointerType === 'mouse' && event.button !== 0)) return;
        event.preventDefault();
        endWavePointer();
        const rect = waveCanvas.getBoundingClientRect();
        pointer = { id: event.pointerId, x: event.clientX - rect.left, time: xToTime(event.clientX - rect.left), moved: false };
        waveCanvas.setPointerCapture?.(event.pointerId);
        window.addEventListener('pointermove', moveWavePointer);
        window.addEventListener('pointerup', finishWavePointer);
        window.addEventListener('pointercancel', cancelWavePointer);
        window.addEventListener('blur', cancelWavePointer);
        document.addEventListener('visibilitychange', cancelHiddenWavePointer);
        document.addEventListener('keydown', cancelWavePointerWithEscape);
        waveCanvas.addEventListener('lostpointercapture', cancelWavePointer);
      });
      document.addEventListener('mediaflow:themechange', () => {
        if (audioView) draw();
      });
      new ResizeObserver(() => {
        if (audioView) draw();
        updateSelectionUI();
      }).observe(playerBox);
      return { draw, reset, reload, setSource, zoomAt, panByPixels, timeToX, xToTime, getDecodedBuffer: decode };
    }

    waveform = setupWaveform();
    bindHandle(handleStart, timeline, 'start');
    bindHandle(handleEnd, timeline, 'end');
    bindHandle(waveHandleStart, waveCanvas, 'start', (x) => waveform.xToTime(x));
    bindHandle(waveHandleEnd, waveCanvas, 'end', (x) => waveform.xToTime(x));

    function setEditorView(view) {
      const nextAudioView = isAudio || view === 'audio';
      if (audioView === nextAudioView && workspace.dataset.view) return;
      const playbackTime = currentPlaybackTime();
      stopPreciseAudioPreview(playbackTime);
      clearRangeStopTimer();
      rangeStop = null;
      player.pause();
      player.currentTime = clamp(playbackTime, 0, duration || playbackTime);
      audioView = nextAudioView;
      workspace.dataset.view = audioView ? 'audio' : 'video';
      playerBox.classList.toggle('audio-well', audioView);
      player.classList.toggle('is-hidden', audioView && !isAudio);
      waveformView?.classList.toggle('is-hidden', !audioView);
      $$('#mediaViewToggle [data-media-view]').forEach((button) => {
        const active = button.dataset.mediaView === (audioView ? 'audio' : 'video');
        button.classList.toggle('is-active', active);
        button.setAttribute('aria-pressed', String(active));
      });
      if (audioView) {
        window.requestAnimationFrame(() => {
          waveform?.draw();
          updateSelectionUI();
          updatePlaybackUI();
        });
      } else {
        updateSelectionUI();
        updatePlaybackUI();
      }
      state.subtitles?.sync();
    }

    $$('#mediaViewToggle [data-media-view]').forEach((button) => {
      button.addEventListener('click', () => setEditorView(button.dataset.mediaView));
    });
    setEditorView(isAudio ? 'audio' : 'video');

    function useRemoteAudioFile(file) {
      if (!file) return;
      if (state.remoteAudioPreviewObjectURL) URL.revokeObjectURL(state.remoteAudioPreviewObjectURL);
      state.remoteAudioPreviewObjectURL = URL.createObjectURL(file);
      waveform?.setSource(state.remoteAudioPreviewObjectURL);
    }

    async function hydrateRemotePreview() {
      if (!remoteSource) return;
      if (player.getAttribute('src')) {
        if (!isAudio && remoteSource.audioPreviewJobId && remoteSource.audioPreviewJobId !== remoteJobID) {
          pollJob(remoteSource.audioPreviewJobId).then((audioJob) => {
            const artifactURL = audioJob.artifacts?.[0]?.url;
            if (artifactURL) waveform?.setSource(artifactURL);
          }).catch(() => waveform?.setSource(player.currentSrc || player.src));
        }
        return;
      }
      state.remotePreviewBusy = true;
      state.subtitles?.sync();
      const status = $('#remotePreviewStatus');
      const title = $('#remotePreviewTitle');
      const message = $('#remotePreviewMessage');
      const cancel = $('#cancelRemotePreviewBtn');
      const previewJobIDs = [remoteJobID];
      const needsClientMux = !isAudio && !remoteSource.previewHasAudio;
      const needsWaveformAudio = !isAudio && remoteSource.audioPreviewJobId && remoteSource.audioPreviewJobId !== remoteJobID;
      if (remoteSource.audioPreviewJobId && remoteSource.audioPreviewJobId !== remoteJobID) {
        previewJobIDs.push(remoteSource.audioPreviewJobId);
      }
      const transferController = new AbortController();
      let previewProcessor = null;
      if (cancel && !cancel.dataset.wired) {
        cancel.dataset.wired = 'true';
        cancel.addEventListener('click', async () => {
          cancel.disabled = true;
          transferController.abort();
          previewProcessor?.cancel?.();
          try {
            await Promise.all(previewJobIDs.filter(Boolean).map(cancelRemoteJob));
          } catch (error) {
            showToast(error.message, 'error');
            cancel.disabled = false;
          }
        });
      }
      try {
        if (!remoteJobID) throw new Error('La sesión no contiene un trabajo de previsualización válido.');
        if (needsClientMux && !remoteSource.audioPreviewJobId) {
          throw new Error('La sesión no contiene la pista de audio necesaria para preparar el vídeo.');
        }
        const updateProgress = (progressJob, label = 'Previsualización') => {
          const percent = Math.round(clamp(Number(progressJob.percent) || 0, 0, 100));
          if (title) title.textContent = `${label}… ${percent} %`;
          if (message) message.textContent = progressJob.message || 'La descarga continúa en segundo plano.';
        };
        const videoJobPromise = pollJob(remoteJobID, (job) => updateProgress(job, isAudio ? 'Preparando audio' : 'Preparando vídeo'));
        const audioJobPromise = needsWaveformAudio
          ? pollJob(remoteSource.audioPreviewJobId, (job) => updateProgress(job, 'Preparando audio'))
          : null;
        const [job, audioJob] = await Promise.all([videoJobPromise, audioJobPromise]);
        const audioArtifact = audioJob?.artifacts?.[0];
        if (audioArtifact?.url) waveform?.setSource(audioArtifact.url);

        if (needsClientMux) {
          const videoArtifact = job.artifacts?.[0];
          if (!videoArtifact?.url || !audioArtifact?.url) {
            throw new Error('El backend no devolvió las pistas separadas de previsualización.');
          }
          if (title) title.textContent = 'Transfiriendo vídeo y audio…';
          const progress = new Map([[videoArtifact.id, 0], [audioArtifact.id, 0]]);
          const expected = (Number(videoArtifact.sizeBytes) || 0) + (Number(audioArtifact.sizeBytes) || 0);
          const reportTransfer = (artifact, loaded) => {
            progress.set(artifact.id, loaded);
            const transferred = Array.from(progress.values()).reduce((sum, value) => sum + value, 0);
            const percent = expected > 0 ? clamp(transferred / expected * 100, 0, 100) : 0;
            if (message) message.textContent = `Transfiriendo pistas al navegador… ${Math.round(percent)} %`;
          };
          const [videoFile, audioFile] = await Promise.all([
            fetchRemoteArtifact(videoArtifact, transferController.signal, (loaded) => reportTransfer(videoArtifact, loaded)),
            fetchRemoteArtifact(audioArtifact, transferController.signal, (loaded) => reportTransfer(audioArtifact, loaded)),
          ]);
          useRemoteAudioFile(audioFile);
          if (title) title.textContent = 'Uniendo vídeo y audio en este navegador…';
          if (message) message.textContent = 'La unión conserva los códecs originales y no recodifica el contenido.';
          ({ mediaProcessor: previewProcessor } = await import('/static/js/media-processor.js'));
          state.clientMediaProcessor = previewProcessor;
          const result = await previewProcessor.process({
            input: videoFile,
            audioInput: audioFile,
            operation: 'preview-mux',
            mode: 'single',
            requestedFormat: remoteSource.previewContainer,
            duration: remoteSource.durationSeconds,
            start: 0,
            end: remoteSource.durationSeconds,
            inputVideoCodec: videoArtifact.videoCodec || remoteSource.previewVideoCodec || 'none',
            inputAudioCodec: audioArtifact.audioCodec || remoteSource.audioPreviewCodec || 'none',
            inputContainer: videoArtifact.container || remoteSource.previewContainer,
            onStatus: ({ message: statusMessage }) => {
              if (statusMessage && message) message.textContent = statusMessage;
            },
          });
          if (state.remotePreviewObjectURL) URL.revokeObjectURL(state.remotePreviewObjectURL);
          state.remotePreviewObjectURL = URL.createObjectURL(result.blob);
          workspace.dataset.mediaUrl = state.remotePreviewObjectURL;
          player.src = state.remotePreviewObjectURL;
        } else {
          const artifactURL = job.artifacts?.[0]?.url || job.mediaUrl;
          if (!artifactURL) throw new Error('El backend no devolvió el artefacto de previsualización.');
          workspace.dataset.mediaUrl = artifactURL;
          player.src = artifactURL;
        }
        player.load();
        $('#transportControls')?.classList.remove('is-disabled');
        $('#cutControls')?.classList.remove('is-disabled');
        $('#finishFromTrimBtn')?.removeAttribute('disabled');
        status?.classList.add('is-hidden');
      } catch (error) {
        status?.classList.add('is-error');
        if (title) title.textContent = 'No se pudo preparar la previsualización';
        if (message) message.textContent = error.message || 'Vuelve a analizar el enlace para reintentar.';
        if (cancel) cancel.classList.add('is-hidden');
      } finally {
        state.remotePreviewBusy = false;
        state.subtitles?.sync();
      }
    }

    timeline.addEventListener('click', seekTimeline);
    timeline.addEventListener('keydown', (event) => {
      if (!['ArrowLeft', 'ArrowRight'].includes(event.key)) return;
      event.preventDefault();
      const playbackTime = currentPlaybackTime();
      stopPreciseAudioPreview();
      player.currentTime = clamp(playbackTime + (event.key === 'ArrowRight' ? 1 : -1), 0, duration);
      updatePlaybackUI();
    });
    $('#ppBtn').addEventListener('click', () => {
      if (stopPreciseAudioPreview()) return;
      preciseAudioGeneration += 1;
      rangeStop = null;
      clearRangeStopTimer();
      if (player.paused) player.play().catch(() => {});
      else player.pause();
    });
    player.addEventListener('play', () => { setPlayIcon(true); if (!raf) raf = requestAnimationFrame(playbackLoop); });
    player.addEventListener('playing', scheduleRangeStop);
    player.addEventListener('pause', () => {
      clearRangeStopTimer();
      setPlayIcon(false);
      if (raf) cancelAnimationFrame(raf);
      raf = 0;
      updatePlaybackUI();
    });
    player.addEventListener('ended', () => {
      clearRangeStopTimer();
      setPlayIcon(false);
      rangeStop = null;
      updatePlaybackUI();
    });
    player.addEventListener('seeked', scheduleRangeStop);
    player.addEventListener('ratechange', scheduleRangeStop);
    player.addEventListener('timeupdate', () => {
      updatePlaybackUI();
      if (shouldStopRangePlayback()) finishRangePlayback();
      else scheduleRangeStop();
    });

    $('#markStartBtn').addEventListener('click', () => {
      const playbackTime = currentPlaybackTime();
      const start = Number.isFinite(selectionEnd) ? Math.min(playbackTime, selectionEnd) : playbackTime;
      setSelection(start, undefined);
    });
    $('#markEndBtn').addEventListener('click', () => {
      const playbackTime = currentPlaybackTime();
      const end = Number.isFinite(selectionStart) ? Math.max(playbackTime, selectionStart) : playbackTime;
      setSelection(undefined, end);
    });
    $('#startAtZeroBtn').addEventListener('click', () => setSelection(0, undefined));
    $('#endAtEndBtn').addEventListener('click', () => setSelection(undefined, duration));
    $('#playSegmentBtn').addEventListener('click', () => playRange(selectionStart, selectionEnd));
    $('#playStartBtn').addEventListener('click', () => playRange(selectionStart, Math.min(selectionStart + 3, selectionEnd)));
    $('#playEndBtn').addEventListener('click', () => playRange(Math.max(selectionStart, selectionEnd - 3), selectionEnd));

    function syncInputs() {
      const parseOptionalTimecode = (value) => {
        const text = String(value || '').trim();
        if (!text || text === '-' || text === '—') return null;
        return parseTimecode(text);
      };
      const start = parseOptionalTimecode(startInput.value);
      const end = parseOptionalTimecode(endInput.value);
      if ((start !== null && !Number.isFinite(start)) || (end !== null && !Number.isFinite(end)) ||
          (Number.isFinite(start) && Number.isFinite(end) && end < start)) {
        showToast('Usa un rango válido con formato HH:MM:SS.mmm.', 'error');
        updateSelectionUI();
        return;
      }
      setSelection(start, end);
    }
    let manualInputTimer = 0;
    [startInput, endInput].forEach((input) => {
      input.addEventListener('change', syncInputs);
      input.addEventListener('blur', syncInputs);
      input.addEventListener('input', () => {
        window.clearTimeout(manualInputTimer);
        manualInputTimer = window.setTimeout(syncInputs, 300);
      });
      input.addEventListener('keydown', (event) => {
        if (event.key === 'Enter') {
          event.preventDefault();
          syncInputs();
          input.blur();
          return;
        }
      if (!['ArrowUp', 'ArrowDown'].includes(event.key)) return;
      event.preventDefault();
      const next = clamp((parseTimecode(input.value) || 0) + (event.key === 'ArrowUp' ? .1 : -.1), 0, duration);
      input.value = secondsToTimecode(next);
      syncInputs();
      });
    });

    async function submitTrim(output = '', exportOptions = {}) {
      if (!(duration > 0 && selectionEnd > selectionStart)) {
        showToast('No hay un rango de corte válido.', 'error');
        return false;
      }

      const outputOption = output && typeof output === 'object' ? output : null;
      const outputID = outputOption?.id || output || (isAudio ? 'original' : 'original');
      const sourceKind = state.processingMode === 'client'
        ? (state.clientLocalSession?.file ? 'local' : 'remote')
        : (state.localMedia ? 'local' : 'staged');
      const sourceRef = state.processingMode === 'client'
        ? (state.clientLocalSession?.metadata?.originalName || remoteSource?.sourceId)
        : (state.localMedia?.mediaId || media);
      if (!sourceRef) {
        showToast('La sesión del medio ya no está disponible. Vuelve a abrirlo desde la pantalla principal.', 'error');
        return false;
      }

      let contract;
      let request;
      let subtitleOptions = {};
      try {
        if (state.subtitles?.isBusy() || state.remotePreviewBusy) throw new Error('Espera a que termine la preparación del medio o de los subtítulos.');
        const dimensions = parseDimensions(outputOption?.resolution, state.localMedia?.width || remoteSource?.width || player.videoWidth, state.localMedia?.height || remoteSource?.height || player.videoHeight);
        subtitleOptions = await state.subtitles?.prepareExport(dimensions) || {};
        contract = await loadExportContract();
        request = contract.createExportRequest({
          engine: state.processingMode,
          mediaType: isAudio ? 'audio' : 'video',
          sourceKind,
          sourceRef,
          outputID,
          outputFormat: outputOption?.format || (state.localMedia?.container || (isAudio ? 'mp3' : 'mp4')),
          start: selectionStart,
          end: selectionEnd,
          duration,
          precision: exportOptions.precision,
          ...subtitleOptions,
        });
      } catch (error) {
        showToast(error?.message || 'La solicitud de exportación no es válida.', 'error');
        return false;
      }

      if (state.processingMode === 'client') {
        const clientRequest = {
          output: request.outputID,
          start: request.start,
          end: request.end,
          duration: request.duration,
          precision: request.precision,
          ...subtitleOptions,
        };
        if (state.clientLocalSession?.file) {
          startClientTrimExport(clientRequest);
        } else if (remoteSource) {
          const selected = remoteTrimOutputOptions().find((candidate) => candidate.id === (outputOption?.id || request.outputID));
          if (!selected) {
            showToast('La calidad seleccionada ya no está disponible. Analiza de nuevo el enlace.', 'error');
            return false;
          }
          startRemoteClientTrimExport({ ...clientRequest, output: selected });
        } else {
          showToast('La sesión remota o su catálogo de exportación ya no está disponible. Analiza de nuevo el enlace.', 'error');
          return false;
        }
        return true;
      }

      const values = contract.serverTrimFields(request);
      if (request.subtitles?.delivery && request.subtitles.delivery !== 'none') {
        startServerSubtitleExport(request, values);
        return true;
      }
      const form = document.createElement('form');
      form.method = 'POST';
      form.action = '/api/trim';
      form.target = 'downloadFrame';
      Object.entries(values).forEach(([name, value]) => {
        const input = document.createElement('input');
        input.type = 'hidden';
        input.name = name;
        input.value = value;
        form.appendChild(input);
      });
      document.body.appendChild(form);
      form.submit();
      window.setTimeout(() => form.remove(), 1000);
      return true;
    }

    state.trim = {
      submitTrim,
      isDirty: () => dirty || Boolean(state.subtitles?.hasResults()),
      mediaType: isAudio ? 'audio' : 'video',
      currentRange: () => ({
        start: Number.isFinite(selectionStart) ? selectionStart : 0,
        end: Number.isFinite(selectionEnd) ? selectionEnd : duration,
        duration,
        selectedDuration: Number.isFinite(selectionStart) && Number.isFinite(selectionEnd)
          ? Math.max(0, selectionEnd - selectionStart)
          : duration,
      }),
    };
    $('#finishFromTrimBtn').addEventListener('click', () => openExport('trim'));
    if (clientSession && !clientSession.subtitleSourceRef) clientSession.subtitleSourceRef = crypto.randomUUID();
    const subtitleSnapshot = () => {
      const range = state.trim?.currentRange();
      const selectedOutput = remoteSource ? selectedRemoteTrimOutput() : null;
      const ref = clientSession?.subtitleSourceRef || remoteSource?.sourceId || state.localMedia?.mediaId || workspace.dataset.subtitleSourceRef;
      return {
        source: { kind: clientSession ? 'local' : remoteSource ? 'remote' : state.localMedia ? 'local' : 'staged', ref: ref || '', audioTrackKey: selectedOutput?.trackKey || 'primary' },
        range: { startMs: Math.round((range?.start || 0) * 1000), endMs: Math.round((range?.end || 0) * 1000) },
        mediaType: isAudio ? 'audio' : 'video',
        hasAudio: remoteSource
          ? (remoteSource.outputs || []).some((output) => output.kind === 'audio' && (output.trackKey || 'primary') === (selectedOutput?.trackKey || 'primary'))
          : state.localMedia?.audioCodec !== 'none',
      };
    };
    import('/static/js/subtitle-controller.js?v=subtitles-1').then(({ createSubtitleController }) => {
      if (!workspace.isConnected) return;
      state.subtitles?.destroy();
      state.subtitles = createSubtitleController({
        workspace, player, getSnapshot: subtitleSnapshot,
        prepareAudio: prepareSubtitleAudio,
        isMediaBusy: () => state.remotePreviewBusy || Boolean($('#exportModal')?.classList.contains('is-processing')),
        onChange: () => refreshClientExportPlan(),
        onMessage: (message) => showToast(message, 'error'),
      });
    }).catch((error) => showToast(error.message, 'error'));


    function toggleSubtitlePanel(force) {
      const panel = $('#subtitlePanel');
      const toggle = $('#subtitleToggle');
      const open = typeof force === 'boolean' ? force : !panel.classList.contains('is-open');
      panel.classList.toggle('is-open', open);
      panel.setAttribute('aria-hidden', String(!open));
      panel.inert = !open;
      toggle.classList.toggle('is-active', open);
      toggle.setAttribute('aria-expanded', String(open));
    }
    $('#subtitleToggle').addEventListener('click', () => toggleSubtitlePanel());
    $('#closeSubtitlePanel').addEventListener('click', () => toggleSubtitlePanel(false));

    player.addEventListener('loadedmetadata', () => {
      stopPreciseAudioPreview();
      duration = Number.isFinite(player.duration) ? player.duration : 0;
      syncVideoOrientation();
      selectionStart = null;
      selectionEnd = null;
      $('#workspaceDuration').textContent = secondsToClock(duration, true);
      $('#totalTime').textContent = secondsToClock(duration);
      if (waveform?.reload) waveform.reload();
      else waveform?.reset();
      updateSelectionUI();
      updatePlaybackUI();
      state.subtitles?.sync();
    });
    if (player.readyState >= 1) player.dispatchEvent(new Event('loadedmetadata'));
    hydrateRemotePreview();
  }

  function initNewJobLinks() {
    if (document.body.dataset.newJobWired) return;
    document.body.dataset.newJobWired = 'true';
    document.addEventListener('click', (event) => {
      const link = event.target.closest('#newJobBtn, #brandHomeLink');
      if (!link) return;
      if ($('#trimWorkspace') && state.trim?.isDirty()) {
        event.preventDefault();
        showModal($('#discardModal'));
        return;
      }
      releaseClientLocalSession();
      releaseRemoteSource();
    });
  }

  function initializePage() {
    initTheme();
    initBrandWaves();
    initModalShell();
    initConnectivity();
    initHTMXEvents();
    initNewJobLinks();
    initHome();
    initTrim();
  }

  if (document.readyState === 'loading') document.addEventListener('DOMContentLoaded', initializePage);
  else initializePage();
  window.addEventListener('beforeunload', releaseClientLocalSession);
})();
