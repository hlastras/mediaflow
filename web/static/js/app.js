// Minimal JS to keep UI interactive until backend is wired
function initMediaflowUI() {
  const root = document.documentElement;
  const themeToggleBtn = document.getElementById('themeToggleBtn');
  const themeIcon = document.getElementById('themeIcon');
  const burgerBtn = document.getElementById('burgerBtn');
  const sidebar = document.getElementById('sidebar');
  const resetBtn = document.getElementById('resetBtn');
  const prefersDark = window.matchMedia && window.matchMedia('(prefers-color-scheme: dark)').matches;
  const savedTheme = localStorage.getItem('mf_theme');
  const initialTheme = savedTheme || (prefersDark ? 'dark' : 'light');

  function setTheme(theme) {
    if (theme === 'light') root.setAttribute('data-theme', 'light');
    else root.removeAttribute('data-theme');
    localStorage.setItem('mf_theme', theme);
    if (!themeIcon) return;
    if (theme === 'light') {
      themeIcon.setAttribute('viewBox', '0 0 24 24');
      themeIcon.innerHTML = '<path d="M6.76 4.84L5.34 3.42 3.92 4.84l1.42 1.42 1.42-1.42zM1 11h3v2H1v-2zm10-7h2v3h-2V4zm9.66-.58l-1.41 1.42 1.41 1.41 1.42-1.41-1.42-1.42zM20 11h3v2h-3v-2zM6.76 19.16l-1.42 1.42 1.42 1.42 1.41-1.42-1.41-1.42zM11 20h2v3h-2v-3zm7.24-.84l1.41 1.42 1.42-1.42-1.42-1.41-1.41 1.41z"/><circle cx="12" cy="12" r="4"/>';
    } else {
      themeIcon.setAttribute('viewBox', '0 0 24 24');
      themeIcon.innerHTML = '<path d="M21 12.79A9 9 0 1111.21 3a7 7 0 109.79 9.79z"/>';
    }
  }

  // Apply theme once refs exist
  setTheme(initialTheme);

  if (themeToggleBtn) themeToggleBtn.addEventListener('click', () => {
    const isLight = root.getAttribute('data-theme') === 'light';
    setTheme(isLight ? 'dark' : 'light');
  });

  if (burgerBtn && sidebar) burgerBtn.addEventListener('click', () => {
    sidebar.classList.toggle('open');
  });

  // Sidebar step highlighting -------------------------------------------------
  function updateSidebarForScreen() {
    const onTrim = !!document.getElementById('screen2');
    const step1 = document.getElementById('stepNav1');
    const step2 = document.getElementById('stepNav2');
    const st1 = document.getElementById('status1');
    const st2 = document.getElementById('status2');
    if (step1) step1.classList.toggle('active', !onTrim);
    if (step2) step2.classList.toggle('active', onTrim);
    if (st1) st1.textContent = onTrim ? '' : 'Actual';
    if (st2) {
      st2.textContent = onTrim ? 'Actual' : 'Pendiente';
      st2.classList.toggle('locked', !onTrim);
    }
  }

  // Sanitize YouTube URLs: remove playlist `list` param when pasting a single video URL
  function sanitizeYouTubePlaylistParam(raw) {
    const text = String(raw || '').trim().replace(/^@+/, '');
    if (!text) return text;
    let u = null;
    try { u = new URL(text); } catch {}
    if (!u && /^(?:https?:\/\/)?(?:www\.)?(?:youtube\.com|youtu\.be)\//i.test(text)) {
      try { u = new URL(/^https?:\/\//i.test(text) ? text : 'https://' + text); } catch {}
    }
    if (!u) return text;
    const host = (u.hostname || '').toLowerCase();
    const isYouTube = host.includes('youtube.com') || host.includes('youtu.be');
    if (!isYouTube) return text;
    const hasVideo = u.searchParams.has('v') || host.includes('youtu.be') || u.pathname === '/watch';
    if (hasVideo && u.searchParams.has('list')) {
      u.searchParams.delete('list');
      return u.toString();
    }
    return text;
  }

  function wireUrlInputSanitizer() {
    const input = document.getElementById('urlInput');
    if (!input || input.__sanitized) return;
    const applySanitize = () => {
      const before = input.value;
      const after = sanitizeYouTubePlaylistParam(before);
      if (after !== before) input.value = after;
    };
    input.addEventListener('paste', () => setTimeout(applySanitize, 0));
    input.addEventListener('blur', applySanitize);
    input.addEventListener('change', applySanitize);
    input.__sanitized = true;
  }

  // Footer progress (backend-driven) ----------------------------------------
  function setFooterProgressLabel(text) {
    const lbl = document.getElementById('progressLabel');
    if (lbl) lbl.textContent = text || 'Procesando…';
  }
  function showFooterProgress(labelText) {
    const lbl = document.getElementById('progressLabel');
    const bar = document.getElementById('progressBar');
    const fill = document.getElementById('progressFill');
    setFooterProgressLabel(labelText || 'Procesando…');
    if (lbl) lbl.style.display = 'block';
    if (bar) bar.style.display = 'block';
    if (fill) fill.style.width = '0%';
  }
  function completeFooterProgress() {
    const fill = document.getElementById('progressFill');
    if (fill) fill.style.width = '100%';
  }
  function hideFooterProgress() {
    const lbl = document.getElementById('progressLabel');
    const bar = document.getElementById('progressBar');
    const fill = document.getElementById('progressFill');
    if (lbl) lbl.style.display = 'none';
    if (bar) bar.style.display = 'none';
    if (fill) fill.style.width = '0%';
  }

  // Simple mode toggle with event delegation (works after HTMX swaps)
  function setMode(next) {
    const modeUrl = document.getElementById('modeUrl');
    const modeUpload = document.getElementById('modeUpload');
    const modeUrlBtn = document.getElementById('modeUrlBtn');
    const modeUploadBtn = document.getElementById('modeUploadBtn');
    if (!modeUrl || !modeUpload || !modeUrlBtn || !modeUploadBtn) return;
    const isUrl = next === 'url';
    modeUrl.style.display = isUrl ? '' : 'none';
    modeUpload.style.display = isUrl ? 'none' : '';
    modeUrlBtn.classList.toggle('active', isUrl);
    modeUploadBtn.classList.toggle('active', !isUrl);
    updateActionButtons();
  }

  document.addEventListener('click', (e) => {
    const btnUrl = e.target && e.target.closest && e.target.closest('#modeUrlBtn');
    if (btnUrl) { e.preventDefault(); setMode('url'); return; }
    const btnUpload = e.target && e.target.closest && e.target.closest('#modeUploadBtn');
    if (btnUpload) { e.preventDefault(); setMode('upload'); return; }
  });

  // Initialize mode on first load if present
  if (document.getElementById('modeUrl') || document.getElementById('modeUpload')) {
    setMode('url');
    updateActionButtons();
    try { wireUrlInputSanitizer(); } catch {}
    // Prepare upload handlers if upload tab exists
    if (document.getElementById('modeUpload')) {
      try { wireUpload(); } catch {}
    }
  }
  updateSidebarForScreen();

  // Re-initialize after HTMX swaps into <main>
  document.body.addEventListener('htmx:afterSwap', () => {
    // If a progress was showing during navigation, hide it now
    completeFooterProgress();
    setTimeout(hideFooterProgress, 150);
    if (document.getElementById('modeUrl') || document.getElementById('modeUpload')) {
      setMode('url');
      updateActionButtons();
      try { wireUrlInputSanitizer(); } catch {}
      if (document.getElementById('modeUpload')) {
        try { wireUpload(); } catch {}
      }
    }
    updateSidebarForScreen();
    initTrimBindings();
  });

  // HTMX integration for formats results: show results area and simple filters
  function revealResults() {
    const area = document.getElementById('resultsArea');
    if (area) area.style.display = '';
  }

  document.body.addEventListener('htmx:afterOnLoad', (e) => {
    const target = e?.detail?.target || e?.detail?.elt;
    if (!(target && (target.id === 'formatsBody' || target.closest?.('#formatsBody')))) return;
    const fb = target.id === 'formatsBody' ? target : target.closest('#formatsBody');
    const hasFormats = !!(fb?.querySelector('input[type="radio"]') || fb?.querySelector('tr[data-kind]'));
    if (!hasFormats) return; // keep hidden until real results exist
    revealResults();
    // Default to collapsed view and refresh summary
    setCollapsed(true);
    updateSummary();
    updateSummaryVisibilityForMode();
    updateActionButtons();
  });

  // Show/hide indicator manually in case hx-indicator isn't enough
  document.body.addEventListener('htmx:beforeRequest', (e) => {
    const indicator = document.getElementById('processState');
    if (indicator) indicator.style.display = '';
    const targetSel = e?.detail?.elt?.getAttribute?.('hx-target');
    if (targetSel === '#formatsBody') {
      const area = document.getElementById('resultsArea');
      if (area) area.style.display = 'none';
    }
  });
  document.body.addEventListener('htmx:afterRequest', (e) => {
    const indicator = document.getElementById('processState');
    if (indicator) indicator.style.display = 'none';
  });

  // Filters: All / Video / Audio
  document.addEventListener('click', (e) => {
    const idToggle = e.target && e.target.closest && e.target.closest('#toggleFormatIds');
    if (idToggle) {
      e.preventDefault();
      const table = document.getElementById('formatsTable');
      if (table) table.classList.toggle('show-format-ids');
      return;
    }
    const btnAll = e.target && e.target.closest && e.target.closest('#filterAll');
    const btnVideo = e.target && e.target.closest && e.target.closest('#filterVideo');
    const btnAudio = e.target && e.target.closest && e.target.closest('#filterAudio');
    if (!btnAll && !btnVideo && !btnAudio) return;
    e.preventDefault();
    const rows = document.querySelectorAll('#formatsBody tr');
    let mode = 'all';
    if (btnVideo) mode = 'video';
    if (btnAudio) mode = 'audio';
    rows.forEach((tr) => {
      const kind = tr.getAttribute('data-kind');
      tr.style.display = '';
      if (mode === 'video' && kind === 'audio') tr.style.display = 'none';
      if (mode === 'audio' && kind !== 'audio') tr.style.display = 'none';
    });
    const g = document.querySelectorAll('.segmented button');
    g.forEach((b) => b.classList.remove('active'));
    if (mode === 'all') document.getElementById('filterAll')?.classList.add('active');
    if (mode === 'video') document.getElementById('filterVideo')?.classList.add('active');
    if (mode === 'audio') document.getElementById('filterAudio')?.classList.add('active');

    // Also adjust summary rows to reflect current tab
    updateSummaryVisibilityForMode();
    updateActionButtons();
  });

  // Collapse toggle button
  document.addEventListener('click', (e) => {
    const btn = e.target && e.target.closest && e.target.closest('#toggleListBtn');
    if (!btn) return;
    e.preventDefault();
    const isCollapsed = isCurrentlyCollapsed();
    setCollapsed(!isCollapsed);
  });

  // Update summary when user changes selection (broad compatibility)
  function maybeUpdateSummaryFromEvent(e) {
    const el = e.target && (e.target.matches?.('input[type="radio"]') ? e.target : e.target.closest?.('input[type="radio"]'));
    if (!el) return;
    if (!el.closest || !el.closest('#formatsBody')) return;
    // In some browsers radio state settles after click; queue microtask
    queueMicrotask(updateSummary);
    queueMicrotask(updateActionButtons);
  }
  document.addEventListener('change', maybeUpdateSummaryFromEvent);
  document.addEventListener('input', maybeUpdateSummaryFromEvent);
  document.addEventListener('click', maybeUpdateSummaryFromEvent);

  function isCurrentlyCollapsed() {
    const wrap = document.getElementById('formatsTableWrap');
    if (!wrap) return true;
    return wrap.style.display === 'none' || wrap.offsetParent === null;
  }

  function setCollapsed(collapsed) {
    const wrap = document.getElementById('formatsTableWrap');
    const summary = document.getElementById('formatsSummary');
    const btn = document.getElementById('toggleListBtn');
    if (wrap) wrap.style.display = collapsed ? 'none' : '';
    if (summary) summary.style.display = '';
    if (btn) btn.textContent = collapsed ? 'Mostrar todos' : 'Ocultar lista';
  }

  function getCurrentMode() {
    const all = document.getElementById('filterAll');
    const vid = document.getElementById('filterVideo');
    const aud = document.getElementById('filterAudio');
    if (vid && vid.classList.contains('active')) return 'video';
    if (aud && aud.classList.contains('active')) return 'audio';
    return 'all';
  }

  function isSelectionValidForMode() {
    const mode = getCurrentMode();
    const hasVideo = !!getCheckedRadioForKind('video');
    const hasAudio = !!getCheckedRadioForKind('audio');
    if (mode === 'all') return hasVideo && hasAudio;
    if (mode === 'video') return hasVideo;
    if (mode === 'audio') return hasAudio;
    return false;
  }

  function updateActionButtons() {
    const finish = document.getElementById('finishBtn');
    const goTrim = document.getElementById('goTrimBtn');
    const formatsBody = document.getElementById('formatsBody');
    const hasAnyFormat = !!(formatsBody && (formatsBody.querySelector('input[type="radio"]') || formatsBody.querySelector('tr[data-kind]')));
    const enable = hasAnyFormat && isSelectionValidForMode();
    // If Upload tab is visible, hide Download and keep Cut disabled
    const modeUpload = document.getElementById('modeUpload');
    const isUploadTab = !!(modeUpload && modeUpload.style.display !== 'none');
    if (finish) finish.style.display = isUploadTab ? 'none' : '';
    if (!isUploadTab) {
      if (finish) finish.disabled = !enable;
      if (goTrim) goTrim.disabled = !enable;
    } else {
      if (goTrim) goTrim.disabled = true;
    }
  }

  function updateSummaryVisibilityForMode() {
    const mode = getCurrentMode();
    const rows = document.querySelectorAll('#summaryBody .summary-row');
    rows.forEach((tr) => {
      const kind = tr.getAttribute('data-kind');
      tr.style.display = '';
      if (mode === 'video' && kind === 'audio') tr.style.display = 'none';
      if (mode === 'audio' && kind !== 'audio') tr.style.display = 'none';
    });
  }

  function updateSummary() {
    const body = document.getElementById('summaryBody');
    if (!body) return;
    const audioText = summaryForKind('audio');
    const videoText = summaryForKind('video');
    const audioCell = body.querySelector('.summary-cell[data-kind="audio"]');
    const videoCell = body.querySelector('.summary-cell[data-kind="video"]');
    if (audioCell) audioCell.textContent = audioText || 'No seleccionado';
    if (videoCell) videoCell.textContent = videoText || 'No seleccionado';
  }

  function summaryForKind(kind) {
    const checked = getCheckedRadioForKind(kind);
    if (!checked) return '';
    const tr = checked.closest('tr');
    if (!tr) return '';
    const tds = tr.querySelectorAll('td');
    // Columns: [radio, id, ext, resolution, filesize, tbr, proto, vcodec, vbr, acodec, abr, asr, info]
    const id = (tds[1]?.textContent || '').trim();
    const ext = (tds[2]?.textContent || '').trim();
    const res = (tds[3]?.textContent || '').trim();
    const size = (tds[4]?.textContent || '').trim();
    const tbr = (tds[5]?.textContent || '').trim();
    const vcodec = (tds[7]?.textContent || '').trim();
    const acodec = (tds[9]?.textContent || '').trim();
    const abr = (tds[10]?.textContent || '').trim();
    const asr = (tds[11]?.textContent || '').trim();
    const info = (tds[12]?.textContent || '').trim();

    if (kind === 'audio') {
      const rate = abr || tbr;
      const parts = [id, ext, acodec, rate, asr, size];
      // Include language/note if present
      if (info) parts.push(info);
      return parts.filter(Boolean).join(' · ');
    }
    const parts = [id, ext, res, vcodec, tbr, size];
    return parts.filter(Boolean).join(' · ');
  }

  function getCheckedRadioForKind(kind) {
    if (kind === 'video') {
      const vid = document.querySelector('#formatsBody input[name="select-video"]:checked');
      if (vid) return vid;
      const av = document.querySelector('#formatsBody input[name="select-av"]:checked');
      if (av) return av;
      return null;
    }
    return document.querySelector('#formatsBody input[name="select-' + kind + '"]:checked');
  }

  // --- Download wiring (background with progress, then fetch) ---
  async function submitDownloadJob(fields) {
    const body = new URLSearchParams();
    Object.entries(fields).forEach(([k, v]) => { if (v != null && v !== '') body.set(k, v); });
    const resp = await fetch('/api/download/start', { method: 'POST', headers: { 'Content-Type': 'application/x-www-form-urlencoded' }, body: body.toString() });
    if (!resp.ok) throw new Error('No se pudo iniciar la descarga');
    const data = await resp.json();
    const id = data && data.id;
    if (!id) throw new Error('Respuesta inválida');
    return id;
  }

  async function pollProgressUntilDone(jobId, onUpdate) {
    while (true) {
      await new Promise(r => setTimeout(r, 800));
      const p = await fetch('/api/progress?id=' + encodeURIComponent(jobId), { headers: { 'Accept': 'application/json' } });
      if (!p.ok) throw new Error('Error consultando progreso');
      const st = await p.json();
      onUpdate && onUpdate(st);
      if (st?.state === 'done') return st;
      if (st?.state === 'error') throw new Error(st?.message || 'Error en descarga');
    }
  }

  function triggerFileDownloadByJob(id) {
    const a = document.createElement('a');
    a.href = '/download/' + encodeURIComponent(id);
    a.rel = 'noopener';
    document.body.appendChild(a);
    a.click();
    setTimeout(() => a.remove(), 1000);
  }

  async function handleFinishClick(e) {
    const btn = e.target && e.target.closest && e.target.closest('#finishBtn');
    if (!btn) return;
    e.preventDefault();

    const urlInput = document.getElementById('urlInput');
    const urlVal = (urlInput?.value || '').trim();
    if (!urlVal) { alert('Introduce una URL válida.'); return; }

    const mode = getCurrentMode();
    const pickedVideo = getCheckedRadioForKind('video'); // may be video or av
    const pickedAudio = getCheckedRadioForKind('audio');

    let fields = { url: urlVal };
    if (mode === 'all') {
      if (!pickedVideo || !pickedAudio) { alert('En la pestaña Video+Audio, selecciona Video y Audio.'); return; }
      fields.video_id = pickedVideo.value;
      fields.audio_id = pickedAudio.value;
      fields.container = 'mp4';
    } else if (mode === 'video') {
      if (!pickedVideo) { alert('Selecciona un formato de Video.'); return; }
      fields.format_id = pickedVideo.value;
      fields.container = 'mp4';
    } else {
      if (!pickedAudio) { alert('Selecciona un formato de Audio.'); return; }
      fields.format_id = pickedAudio.value;
      fields.container = 'mp3';
    }

    try {
      showFooterProgress('Preparando descarga…');
      const jobId = await submitDownloadJob(fields);
      await pollProgressUntilDone(jobId, (st) => {
        const lbl = st?.message || (st?.state === 'running' ? 'Descargando…' : 'Preparando…');
        setFooterProgressLabel(lbl);
        const pct = typeof st?.percent === 'number' ? st.percent : NaN;
        if (!Number.isNaN(pct)) {
          const fill = document.getElementById('progressFill');
          if (fill) fill.style.width = Math.max(0, Math.min(100, pct)) + '%';
        }
      });
      completeFooterProgress();
      setFooterProgressLabel('Iniciando descarga…');
      triggerFileDownloadByJob(jobId);
      setTimeout(hideFooterProgress, 1200);
    } catch (err) {
      alert(err.message || 'Error iniciando la descarga');
      hideFooterProgress();
    }
  }

  document.addEventListener('click', handleFinishClick);

  // --- Upload wiring (local file -> /api/upload -> go /trim) ---
  function wireUpload() {
    const dropZone = document.getElementById('dropZone');
    const fileInput = document.getElementById('fileInput');
    const uploadInfo = document.getElementById('uploadInfo');
    const fileNameEl = document.getElementById('fileName');
    if (!dropZone && !fileInput) return;

    function setFileUI(file) {
      if (fileNameEl) fileNameEl.textContent = file?.name || '';
      if (uploadInfo) uploadInfo.style.display = '';
      updateActionButtons();
    }

    function uploadLocalFile(file) {
      if (!file) return;
      setFileUI(file);
      try { showFooterProgress('Subiendo archivo…'); } catch {}
      const form = new FormData();
      form.append('file', file, file.name || 'file');

      const xhr = new XMLHttpRequest();
      xhr.open('POST', '/api/upload');
      xhr.responseType = 'json';
      if (xhr.upload && xhr.upload.addEventListener) {
        xhr.upload.addEventListener('progress', (ev) => {
          if (!ev.lengthComputable) return;
          const pct = Math.max(0, Math.min(100, (ev.loaded / ev.total) * 100));
          const fill = document.getElementById('progressFill');
          if (fill) fill.style.width = pct + '%';
          setFooterProgressLabel('Subiendo… ' + Math.round(pct) + '%');
        });
      }
      xhr.onload = () => {
        if (xhr.status >= 200 && xhr.status < 300) {
          const data = xhr.response || {};
          const fileName = (data && (data.file || (data.url ? String(data.url).split('/').pop() : ''))) || '';
          if (!fileName) {
            alert('Subida ok pero respuesta inválida');
            hideFooterProgress();
            return;
          }
          const nextUrl = '/trim?media=' + encodeURIComponent(fileName);
          setFooterProgressLabel('Cargando editor…');
          if (window.htmx) {
            window.htmx.ajax('GET', nextUrl, { target: 'main' });
            try { window.history.pushState({}, '', nextUrl); } catch {}
          } else {
            window.location.href = nextUrl;
          }
        } else {
          alert('Error subiendo archivo');
          hideFooterProgress();
        }
      };
      xhr.onerror = () => {
        alert('Error de red subiendo archivo');
        hideFooterProgress();
      };
      xhr.send(form);
    }

    function acceptFiles(list) {
      if (!list || !list.length) return;
      const file = list[0];
      uploadLocalFile(file);
    }

    if (fileInput && !fileInput.__wired) {
      fileInput.addEventListener('change', (e) => {
        const files = e.target && e.target.files ? e.target.files : null;
        acceptFiles(files);
      });
      fileInput.__wired = true;
    }

    if (dropZone && !dropZone.__wired) {
      dropZone.addEventListener('dragover', (e) => { e.preventDefault(); dropZone.classList.add('drag'); });
      dropZone.addEventListener('dragleave', () => { dropZone.classList.remove('drag'); });
      dropZone.addEventListener('drop', (e) => {
        e.preventDefault();
        dropZone.classList.remove('drag');
        const files = e.dataTransfer && e.dataTransfer.files ? e.dataTransfer.files : null;
        acceptFiles(files);
      });
      dropZone.__wired = true;
    }
  }

  // --- Stage for Trim wiring ---
  async function handleGoTrimClick(e) {
    const btn = e.target && e.target.closest && e.target.closest('#goTrimBtn');
    if (!btn) return;
    if (!document.getElementById('formatsBody')) return;
    e.preventDefault();

    const urlInput = document.getElementById('urlInput');
    const urlVal = (urlInput?.value || '').trim();
    if (!urlVal) { alert('Introduce una URL válida.'); return; }

    const mode = getCurrentMode();
    const pickedVideo = getCheckedRadioForKind('video');
    const pickedAudio = getCheckedRadioForKind('audio');

    let formData = new URLSearchParams();
    formData.set('url', urlVal);
    // container depends on mode
    formData.set('container', mode === 'audio' ? 'mp3' : 'mp4');
    if (mode === 'all') {
      if (!pickedVideo || !pickedAudio) { alert('En la pestaña Video+Audio, selecciona Video y Audio.'); return; }
      formData.set('video_id', pickedVideo.value);
      formData.set('audio_id', pickedAudio.value);
    } else if (mode === 'video') {
      if (!pickedVideo) { alert('Selecciona un formato de Video.'); return; }
      formData.set('format_id', pickedVideo.value);
    } else {
      if (!pickedAudio) { alert('Selecciona un formato de Audio.'); return; }
      formData.set('format_id', pickedAudio.value);
    }

    try {
      showFooterProgress('Preparando medio…');
      // Start background job
      const startResp = await fetch('/api/stage/start', { method: 'POST', headers: { 'Content-Type': 'application/x-www-form-urlencoded' }, body: formData.toString() });
      if (!startResp.ok) throw new Error('No se pudo iniciar la preparación');
      const startData = await startResp.json();
      const jobId = startData?.id;
      if (!jobId) throw new Error('Respuesta inválida');

      // Poll progress
      let finished = false;
      while (!finished) {
        await new Promise(r => setTimeout(r, 800));
        const p = await fetch('/api/progress?id=' + encodeURIComponent(jobId), { headers: { 'Accept': 'application/json' } });
        if (!p.ok) break;
        const st = await p.json();
        // Update footer UI
        const lbl = st?.message || (st?.state === 'running' ? 'Descargando…' : 'Preparando…');
        setFooterProgressLabel(lbl);
        const pct = typeof st?.percent === 'number' ? st.percent : NaN;
        if (!Number.isNaN(pct)) {
          const fill = document.getElementById('progressFill');
          if (fill) fill.style.width = Math.max(0, Math.min(100, pct)) + '%';
        }
        if (st?.state === 'done') {
          finished = true;
          completeFooterProgress();
          const file = (st?.fileName || '').trim();
          if (!file) throw new Error('Archivo no disponible');
          const nextUrl = '/trim?media=' + encodeURIComponent(file);
          setFooterProgressLabel('Cargando editor…');
          if (window.htmx) {
            window.htmx.ajax('GET', nextUrl, { target: 'main' });
            try { window.history.pushState({}, '', nextUrl); } catch {}
          } else {
            window.location.href = nextUrl;
          }
          break;
        }
        if (st?.state === 'error') {
          throw new Error(st?.message || 'Error preparando el medio');
        }
      }
    } catch (err) {
      alert(err.message || 'Error preparando el medio');
      hideFooterProgress();
    }
  }

  document.addEventListener('click', handleGoTrimClick);

  // Reset pipeline button → go Home and reset UI -----------------------------
  if (resetBtn) resetBtn.addEventListener('click', (e) => {
    e.preventDefault();
    try {
      if (window.htmx) {
        window.htmx.ajax('GET', '/', { target: 'main' });
        try { window.history.pushState({}, '', '/'); } catch {}
      } else {
        window.location.href = '/';
      }
    } finally {
      // Optimistically reflect sidebar state immediately
      updateSidebarForScreen();
    }
  });

  // --- Trim player custom controls ---
  function initTrimBindings() {
    const video = document.getElementById('trimPlayer');
    const playerBox = document.getElementById('playerBox');
    const waveCanvas = document.getElementById('waveCanvas');
    const playhead = document.getElementById('playhead');
    const ppBtn = document.getElementById('ppBtn');
    const ppIcon = document.getElementById('ppIcon');
    const timeline = document.getElementById('timeline');
    const progress = document.getElementById('tlProgress');
    const seg = document.getElementById('segment');
    const handleStart = document.getElementById('handleStart');
    const handleEnd = document.getElementById('handleEnd');
    // Waveform overlay handles (only for audio mode)
    const waveformHandleStart = document.getElementById('waveformHandleStart');
    const waveformHandleEnd = document.getElementById('waveformHandleEnd');
    const startTimeInput = document.getElementById('startTime');
    const endTimeInput = document.getElementById('endTime');
    const playStartBtn = document.getElementById('playStartBtn');
    const playSegmentBtn = document.getElementById('playSegmentBtn');
    const playEndBtn = document.getElementById('playEndBtn');
    const startAtZeroBtn = document.getElementById('startAtZeroBtn');
    const endAtEndBtn = document.getElementById('endAtEndBtn');
    const finishTrimBtn = document.getElementById('finishFromTrimBtn');
    if (!video || !ppBtn || !timeline) return;

    // On metadata, adapt container aspect-ratio to source to avoid overflow (portrait/landscape)
    function applyAspectFromVideo() {
      if (!playerBox) return;
      // If we have a waveform canvas (audio mode), use a wider aspect suited for audio
      if (waveCanvas && (!video.videoWidth || !video.videoHeight)) {
        playerBox.style.aspectRatio = '16 / 4';
        playerBox.style.maxHeight = '40vh';
        return;
      }
      if (!video.videoWidth || !video.videoHeight) return;
      const ar = video.videoWidth / video.videoHeight; // e.g., 1.777 for 16:9, <1 for portrait
      playerBox.style.aspectRatio = ar ? String(ar) : '16 / 9';
      playerBox.style.maxHeight = '50vh';
    }
    if (video.readyState >= 1) applyAspectFromVideo();
    video.addEventListener('loadedmetadata', applyAspectFromVideo);

    // --- Audio waveform (for audio mode) ---
    (function setupWaveform() {
      if (!waveCanvas) return;
      let decodedBuffer = null;
      let drawing = false;

      // Zoom state
      let zoomState = {
        level: 1.0,        // 1.0 = no zoom, >1.0 = zoomed in
        viewportStart: 0,  // Start time of visible area (seconds)
        viewportEnd: 0,    // End time of visible area (seconds)
        maxZoom: 50.0      // Maximum zoom level
      };

      async function ensureDecoded() {
        if (decodedBuffer) return decodedBuffer;
        try {
          const AudioCtx = window.AudioContext || window.webkitAudioContext;
          if (!AudioCtx) return null;
          const ctx = new AudioCtx();
          const src = video.currentSrc || video.src;
          if (!src) return null;
          const resp = await fetch(src, { credentials: 'same-origin' });
          const ab = await resp.arrayBuffer();
          decodedBuffer = await ctx.decodeAudioData(ab);
          try { ctx.close(); } catch {}
        } catch (e) {
          decodedBuffer = null;
        }
        return decodedBuffer;
      }

      // Zoom functions
      function resetZoom() {
        const duration = video.duration || 0;
        zoomState.level = 1.0;
        zoomState.viewportStart = 0;
        zoomState.viewportEnd = duration;
        updateZoomUI();
      }

      function zoomAt(mouseX, zoomFactor) {
        const rect = waveCanvas.getBoundingClientRect();
        const duration = video.duration || 0;
        if (duration <= 0) return;

        // Calculate mouse position in time (relative to current viewport)
        const viewportDuration = zoomState.viewportEnd - zoomState.viewportStart;
        const mouseTime = zoomState.viewportStart + (mouseX / rect.width) * viewportDuration;

        // Calculate new zoom level
        const newZoomLevel = Math.max(1.0, Math.min(zoomState.maxZoom, zoomState.level * zoomFactor));

        // If zooming out to level 1, reset to full view
        if (newZoomLevel === 1.0) {
          resetZoom();
          return;
        }

        // Calculate new viewport duration
        const newViewportDuration = duration / newZoomLevel;

        // Keep mouse position as the pivot point (fixed anchor)
        // The mouse position should remain at the same relative position in the canvas
        const mouseRatio = mouseX / rect.width; // 0 to 1, where mouse is on canvas

        // Calculate new viewport to keep mouse position fixed
        let newStart = mouseTime - mouseRatio * newViewportDuration;
        let newEnd = mouseTime + (1 - mouseRatio) * newViewportDuration;

        // Clamp to audio boundaries
        if (newStart < 0) {
          newStart = 0;
          newEnd = newViewportDuration;
        }
        if (newEnd > duration) {
          newEnd = duration;
          newStart = Math.max(0, duration - newViewportDuration);
        }

        zoomState.level = newZoomLevel;
        zoomState.viewportStart = newStart;
        zoomState.viewportEnd = newEnd;
        updateZoomUI();
      }

      async function updateZoomUI() {
        // Redraw waveform with new zoom, then update overlay/handles to avoid clearing them
        await draw();
        updateSegmentUI();
      }

      function timeToCanvasX(time) {
        const rect = waveCanvas.getBoundingClientRect();
        const viewportDuration = zoomState.viewportEnd - zoomState.viewportStart;
        if (viewportDuration <= 0) return 0;

        const relativeTime = time - zoomState.viewportStart;
        return (relativeTime / viewportDuration) * rect.width;
      }

      function canvasXToTime(x) {
        const rect = waveCanvas.getBoundingClientRect();
        const viewportDuration = zoomState.viewportEnd - zoomState.viewportStart;
        const ratio = x / rect.width;
        return zoomState.viewportStart + ratio * viewportDuration;
      }

      function drawPeaks(buffer) {
        if (!buffer) return;
        if (drawing) return;
        drawing = true;
        const dpr = Math.max(1, Math.floor(window.devicePixelRatio || 1));
        const cw = Math.max(1, Math.floor(waveCanvas.clientWidth || playerBox.clientWidth || 600));
        const ch = Math.max(1, Math.floor(waveCanvas.clientHeight || playerBox.clientHeight || 160));
        waveCanvas.width = cw * dpr;
        waveCanvas.height = ch * dpr;
        const ctx2 = waveCanvas.getContext('2d');
        ctx2.save();
        ctx2.scale(dpr, dpr);
        ctx2.clearRect(0, 0, cw, ch);

        // Background subtle
        ctx2.fillStyle = getComputedStyle(document.documentElement).getPropertyValue('--role-surface-alt') || '#0e1422';
        ctx2.fillRect(0, 0, cw, ch);

        const duration = video.duration || buffer.duration || 0;
        const sampleRate = buffer.sampleRate;
        const channelDataL = buffer.getChannelData(0);
        const channelDataR = buffer.numberOfChannels > 1 ? buffer.getChannelData(1) : null;
        const totalSamples = channelDataL.length;

        // Calculate which samples to show based on zoom
        const viewportDuration = zoomState.viewportEnd - zoomState.viewportStart;
        const samplesPerSecond = totalSamples / duration;
        const viewportStartSample = Math.floor(zoomState.viewportStart * samplesPerSecond);
        const viewportEndSample = Math.floor(zoomState.viewportEnd * samplesPerSecond);
        const viewportSamples = viewportEndSample - viewportStartSample;

        // Samples per pixel for the zoomed view
        const blockSize = Math.max(1, Math.floor(viewportSamples / cw));
        const amp = ch / 2 * 0.95;

        ctx2.translate(0, ch / 2);

        // Grid line
        ctx2.strokeStyle = getComputedStyle(document.documentElement).getPropertyValue('--role-border') || '#283046';
        ctx2.lineWidth = 1;
        ctx2.beginPath();
        ctx2.moveTo(0, 0);
        ctx2.lineTo(cw, 0);
        ctx2.stroke();

        // Wave color
        ctx2.fillStyle = getComputedStyle(document.documentElement).getPropertyValue('--role-accent') || '#6aa3ff';

        for (let x = 0; x < cw; x++) {
          // Map canvas x position to sample position in the viewport
          const samplePos = viewportStartSample + Math.floor((x / cw) * viewportSamples);
          const start = Math.max(0, samplePos);
          const end = Math.min(totalSamples, start + blockSize);

          let min = 1.0, max = -1.0;
          for (let i = start; i < end; i++) {
            const sL = channelDataL[i] || 0;
            const sR = channelDataR ? channelDataR[i] : 0;
            const s = channelDataR ? (sL + sR) / 2 : sL;
            if (s < min) min = s;
            if (s > max) max = s;
          }
          const h = Math.max(1, (max - min) * amp);
          const y = -((max + min) / 2) * amp;
          ctx2.fillRect(x, y - h / 2, 1, h);
        }
        ctx2.restore();
        drawing = false;
      }

      async function draw() {
        const buf = await ensureDecoded();
        drawPeaks(buf);
      }

      function drawOverlay(start, end, dur) {
        const dpr = Math.max(1, Math.floor(window.devicePixelRatio || 1));
        const cw = Math.max(1, Math.floor(waveCanvas.clientWidth || playerBox.clientWidth || 600));
        const ch = Math.max(1, Math.floor(waveCanvas.clientHeight || playerBox.clientHeight || 160));
        const ctx2 = waveCanvas.getContext('2d');
        // Redraw peaks base first to clear previous overlay
        drawPeaks(decodedBuffer);
        if (!dur || dur <= 0) return;

        const hasStart = Number.isFinite(start);
        const hasEnd = Number.isFinite(end);

        // Convert time positions to canvas positions considering zoom
        const x1 = hasStart ? timeToCanvasX(start) : NaN;
        const x2 = hasEnd ? timeToCanvasX(end) : NaN;

        const left = (hasStart && hasEnd) ? Math.min(x1, x2) : (hasStart ? x1 : x2);
        const right = (hasStart && hasEnd) ? Math.max(x1, x2) : (hasStart ? x1 : x2);

        ctx2.save();
        ctx2.scale(dpr, dpr);
        const danger = (getComputedStyle(document.documentElement).getPropertyValue('--role-danger') || '#ef4444').trim() || '#ef4444';

        // If both set, fill area and draw both borders
        if (hasStart && hasEnd) {
          ctx2.fillStyle = 'rgba(248, 113, 113, 0.35)';
          ctx2.fillRect(left, 0, Math.max(0, right - left), ch);
          ctx2.fillStyle = danger;
          ctx2.fillRect(left - 1, 0, 2, ch);
          ctx2.fillRect(right - 1, 0, 2, ch);
          ctx2.restore();
          return;
        }
        // Only one bound set: draw a single vertical line
        ctx2.fillStyle = danger;
        const x = hasStart ? x1 : (hasEnd ? x2 : NaN);
        if (Number.isFinite(x)) ctx2.fillRect(x - 1, 0, 2, ch);
        ctx2.restore();
      }

      // expose selection overlay drawer
      waveCanvas.__drawSelection = drawOverlay;

      // Mouse wheel zoom
      function handleWheel(e) {
        e.preventDefault();

        // Only zoom if mouse is over the canvas
        const rect = waveCanvas.getBoundingClientRect();
        if (e.clientX < rect.left || e.clientX > rect.right ||
            e.clientY < rect.top || e.clientY > rect.bottom) {
          return;
        }

        const mouseX = e.clientX - rect.left;

        // Determine zoom direction and factor
        const deltaY = Math.abs(e.deltaY);
        let zoomFactor;

        if (e.deltaY > 0) {
          // Zoom out - more delta = more zoom out
          zoomFactor = Math.max(0.1, 0.9 - (deltaY / 1000));
        } else {
          // Zoom in - more delta = more zoom in
          zoomFactor = Math.min(10, 1.1 + (deltaY / 500));
        }

        // Add temporary visual feedback
        const isZoomingIn = zoomFactor > 1;
        waveCanvas.style.cursor = isZoomingIn ? 'zoom-in' : 'zoom-out';
        waveCanvas.classList.add('zooming');

        // Highlight zoom level indicator
        if (zoomLevelDisplay) {
          zoomLevelDisplay.classList.add('zooming');
        }

        setTimeout(() => {
          waveCanvas.style.cursor = '';
          waveCanvas.classList.remove('zooming');
          if (zoomLevelDisplay) {
            zoomLevelDisplay.classList.remove('zooming');
          }
        }, 200);

        zoomAt(mouseX, zoomFactor);
      }

      waveCanvas.addEventListener('wheel', handleWheel, { passive: false });

      const ro = new ResizeObserver(() => {
        // Ensure base waveform is redrawn first, then update overlay/handles
        Promise.resolve(draw()).then(() => {
          try {
            updateSegmentUI();
          } catch {}
        });
      });
      try { ro.observe(playerBox); } catch {}

      // Initialize zoom state when metadata loads
      function initZoom() {
        const duration = video.duration || 0;
        zoomState.viewportStart = 0;
        zoomState.viewportEnd = duration;
        zoomState.level = 1.0;
        draw();
      }

      if (video.readyState >= 1) initZoom();
      video.addEventListener('loadedmetadata', initZoom, { once: true });

      // Zoom controls
      const zoomControls = document.getElementById('zoomControls');
      const zoomLevelDisplay = document.getElementById('zoomLevel');
      const zoomInBtn = document.getElementById('zoomInBtn');
      const zoomOutBtn = document.getElementById('zoomOutBtn');
      const zoomResetBtn = document.getElementById('zoomResetBtn');

      // Show/hide zoom controls based on audio mode
      if (zoomControls) {
        zoomControls.style.display = waveCanvas ? '' : 'none';
      }

      // Update zoom level display
      function updateZoomDisplay() {
        if (zoomLevelDisplay) {
          zoomLevelDisplay.textContent = zoomState.level.toFixed(1) + 'x';
        }
      }

      // Initialize zoom display
      updateZoomDisplay();

      // Override zoom functions to update display
      const originalResetZoom = resetZoom;
      const originalZoomAt = zoomAt;

      resetZoom = function() {
        originalResetZoom();
        updateZoomDisplay();
      };

      zoomAt = function(mouseX, zoomFactor) {
        originalZoomAt(mouseX, zoomFactor);
        updateZoomDisplay();
      };

      // Button event handlers
      if (zoomInBtn) {
        zoomInBtn.addEventListener('click', () => {
          const rect = waveCanvas.getBoundingClientRect();
          // Use center of current viewport as pivot point
          const centerX = rect.width / 2;

          // Add visual feedback
          zoomInBtn.style.transform = 'scale(0.95)';
          zoomInBtn.style.backgroundColor = 'var(--role-accent)';
          waveCanvas.classList.add('zooming');
          if (zoomLevelDisplay) zoomLevelDisplay.classList.add('zooming');

          setTimeout(() => {
            zoomInBtn.style.transform = '';
            zoomInBtn.style.backgroundColor = '';
            waveCanvas.classList.remove('zooming');
            if (zoomLevelDisplay) zoomLevelDisplay.classList.remove('zooming');
          }, 150);

          zoomAt(centerX, 2.0); // Zoom in by 2x for more noticeable effect
        });
      }

      if (zoomOutBtn) {
        zoomOutBtn.addEventListener('click', () => {
          const rect = waveCanvas.getBoundingClientRect();
          // Use center of current viewport as pivot point
          const centerX = rect.width / 2;

          // Add visual feedback
          zoomOutBtn.style.transform = 'scale(0.95)';
          zoomOutBtn.style.backgroundColor = 'var(--role-accent)';
          waveCanvas.classList.add('zooming');
          if (zoomLevelDisplay) zoomLevelDisplay.classList.add('zooming');

          setTimeout(() => {
            zoomOutBtn.style.transform = '';
            zoomOutBtn.style.backgroundColor = '';
            waveCanvas.classList.remove('zooming');
            if (zoomLevelDisplay) zoomLevelDisplay.classList.remove('zooming');
          }, 150);

          zoomAt(centerX, 0.5); // Zoom out by 2x for more noticeable effect
        });
      }

      if (zoomResetBtn) {
        zoomResetBtn.addEventListener('click', resetZoom);
      }

      // Expose zoom functions for external use
      waveCanvas.__resetZoom = resetZoom;
      waveCanvas.__zoomAt = zoomAt;
      waveCanvas.__getZoomState = () => ({ ...zoomState });
      waveCanvas.__canvasXToTime = canvasXToTime;
      waveCanvas.__timeToCanvasX = timeToCanvasX;
    })();

    // Update play/pause icon
    function setPlayIcon(isPlaying) {
      if (!ppIcon) return;
      if (isPlaying) {
        ppIcon.setAttribute('viewBox', '0 0 24 24');
        ppIcon.innerHTML = '<path d="M6 5h4v14H6zM14 5h4v14h-4z"/>';
      } else {
        ppIcon.setAttribute('viewBox', '0 0 24 24');
        ppIcon.innerHTML = '<path d="M8 5v14l11-7z"/>';
      }
    }

    // Toggle play/pause
    ppBtn.onclick = function () {
      if (video.paused) {
        video.play();
      } else {
        video.pause();
      }
    };
    video.addEventListener('play', () => setPlayIcon(true));
    video.addEventListener('pause', () => setPlayIcon(false));
    // Toggle playhead visibility on playback state and drive with rAF for smoothness
    let playheadRAF = 0;
    const showPlayhead = !!waveCanvas; // Only show playhead in audio mode
    function loopPlayhead() {
      if (!showPlayhead || !playhead || !video || !video.duration || !playerBox) { playheadRAF = 0; return; }

      // Use zoom-aware positioning if available
      let x;
      if (waveCanvas && waveCanvas.__timeToCanvasX) {
        x = waveCanvas.__timeToCanvasX(video.currentTime);
      } else {
        const rect = playerBox.getBoundingClientRect();
        x = (video.currentTime / video.duration) * rect.width;
      }

      playhead.style.transform = 'translateX(' + x + 'px)';
      playheadRAF = requestAnimationFrame(loopPlayhead);
    }
    function stopPlayheadLoop() {
      if (playheadRAF) { cancelAnimationFrame(playheadRAF); playheadRAF = 0; }
    }
    video.addEventListener('play', () => { if (showPlayhead && playhead) playhead.style.display = ''; if (showPlayhead && !playheadRAF) loopPlayhead(); });
    video.addEventListener('pause', () => { if (showPlayhead && playhead) playhead.style.display = 'none'; stopPlayheadLoop(); });
    video.addEventListener('ended', () => { if (showPlayhead && playhead) playhead.style.display = 'none'; stopPlayheadLoop(); });

    // Timeline click-to-seek
    function seekFromEvent(ev) {
      if (!video.duration || !Number.isFinite(video.duration)) return;
      const rect = timeline.getBoundingClientRect();
      const x = Math.min(Math.max(ev.clientX - rect.left, 0), rect.width);
      const ratio = x / rect.width;
      video.currentTime = ratio * video.duration;

      // Update playhead position considering zoom
      if (showPlayhead && playhead && playerBox) {
        let playheadX;
        if (waveCanvas && waveCanvas.__timeToCanvasX) {
          playheadX = waveCanvas.__timeToCanvasX(video.currentTime);
        } else {
          const pRect = playerBox.getBoundingClientRect();
          playheadX = ratio * pRect.width;
        }
        playhead.style.transform = 'translateX(' + playheadX + 'px)';
      }
    }
    timeline.addEventListener('click', seekFromEvent);

    // Update progress bar
    let isSegmentPlaying = false;
    let segmentStopAt = null; // number|null
    video.addEventListener('timeupdate', () => {
      if (progress && video.duration) {
        progress.style.width = (video.currentTime / video.duration) * 100 + '%';
      }
      // Stop exactly at segment end when in segment mode
      if (isSegmentPlaying && video.duration && Number.isFinite(segmentStopAt)) {
        if (video.currentTime >= segmentStopAt - 0.02) { // 20ms tolerance
          video.pause();
          video.currentTime = segmentStopAt;
          isSegmentPlaying = false;
          segmentStopAt = null;
        }
      }
    });

    // --- Trim selection state (null = unset) ---
    let selStart = null; // seconds or null
    let selEnd = null;   // seconds or null

    function secondsToInput(v) {
      // mm:ss:ms (3-digit ms)
      if (typeof v !== 'number' || !Number.isFinite(v)) return '-';
      const sign = v < 0 ? '-' : '';
      v = Math.max(0, Math.abs(v));
      const m = Math.floor(v / 60);
      const s = Math.floor(v % 60);
      const ms = Math.floor((v - Math.floor(v)) * 1000);
      const pad = (n, p=2) => String(n).padStart(p, '0');
      return `${sign}${pad(m)}:${pad(s)}:${pad(ms,3)}`;
    }

    function inputToSeconds(text) {
      // Accept mm:ss:ms or hh:mm:ss.ms gracefully
      const t = String(text || '').trim();
      if (!t || t === '-' || t === '—') return NaN;
      if (t.includes(':')) {
        const parts = t.split(':');
        if (parts.length === 3) {
          const mm = parseInt(parts[0], 10) || 0;
          const ss = parseInt(parts[1], 10) || 0;
          const ms = parseInt(parts[2], 10) || 0;
          return mm * 60 + ss + (ms / 1000);
        }
        if (parts.length === 2) {
          const mm = parseInt(parts[0], 10) || 0;
          const ss = parseFloat(parts[1]) || 0;
          return mm * 60 + ss;
        }
      }
      // seconds float fallback
      const val = parseFloat(t);
      return Number.isFinite(val) ? val : NaN;
    }

    function clampSelection() {
      const dur = Number.isFinite(video.duration) ? video.duration : 0;
      if (Number.isFinite(selStart)) selStart = Math.max(0, Math.min(selStart, dur));
      if (Number.isFinite(selEnd)) selEnd = Math.max(0, Math.min(selEnd, dur));
      if (Number.isFinite(selStart) && Number.isFinite(selEnd) && selEnd < selStart) selEnd = selStart;
    }

    function updateSegmentUI() {
      const dur = video.duration || 0;
      const startSet = Number.isFinite(selStart) && dur > 0;
      const endSet = Number.isFinite(selEnd) && dur > 0;
      const hasBoth = startSet && endSet;
      const leftPct = startSet ? (selStart / dur) * 100 : 0;
      const rightPct = endSet ? (100 - (selEnd / dur) * 100) : 0;

      // Timeline elements (always visible)
      if (seg) {
        seg.style.display = hasBoth ? '' : 'none';
        if (hasBoth) {
          seg.style.left = leftPct + '%';
          seg.style.right = rightPct + '%';
        }
      }
      if (handleStart) {
        handleStart.style.display = startSet ? '' : 'none';
        if (startSet) handleStart.style.left = leftPct + '%';
      }
      if (handleEnd) {
        handleEnd.style.display = endSet ? '' : 'none';
        if (endSet) handleEnd.style.right = rightPct + '%';
      }

      // Waveform overlay elements (only for audio mode)
      if (waveCanvas && waveformHandleStart && waveformHandleEnd) {
        const rect = waveCanvas.getBoundingClientRect();
        const xStart = startSet
          ? (waveCanvas.__timeToCanvasX ? waveCanvas.__timeToCanvasX(selStart) : (selStart / dur) * rect.width)
          : NaN;
        const xEnd = endSet
          ? (waveCanvas.__timeToCanvasX ? waveCanvas.__timeToCanvasX(selEnd) : (selEnd / dur) * rect.width)
          : NaN;

        const leftPctCanvas = Number.isFinite(xStart) ? (xStart / rect.width) * 100 : 0;
        const rightPctCanvas = Number.isFinite(xEnd) ? (100 - (xEnd / rect.width) * 100) : 0;

        if (waveformHandleStart) {
          waveformHandleStart.style.display = startSet ? '' : 'none';
          if (startSet) waveformHandleStart.style.left = leftPctCanvas + '%';
        }
        if (waveformHandleEnd) {
          waveformHandleEnd.style.display = endSet ? '' : 'none';
          if (endSet) waveformHandleEnd.style.right = rightPctCanvas + '%';
        }
      }

      // Canvas waveform overlay
      if (waveCanvas && waveCanvas.__drawSelection) {
        waveCanvas.__getSelection = () => [selStart, selEnd, dur];
        try { waveCanvas.__drawSelection(selStart, selEnd, dur); } catch {}
      }
    }

    function updateInputsFromSelection() {
      if (startTimeInput) startTimeInput.value = secondsToInput(selStart);
      if (endTimeInput) endTimeInput.value = secondsToInput(selEnd);
    }

    function setSelection(startSec, endSec) {
      selStart = (typeof startSec === 'number' && Number.isFinite(startSec)) ? startSec : (startSec === null ? null : selStart);
      selEnd = (typeof endSec === 'number' && Number.isFinite(endSec)) ? endSec : (endSec === null ? null : selEnd);
      clampSelection();
      updateSegmentUI();
      updateInputsFromSelection();
    }

    // Default: no selection on metadata
    function initNoSelection() {
      selStart = null; selEnd = null;
      updateSegmentUI();
      updateInputsFromSelection();
    }
    if (video.readyState >= 1) initNoSelection();
    video.addEventListener('loadedmetadata', initNoSelection);

    // In audio mode, allow timeline scrub to also reflect on waveform visually (optional highlight)
    if (waveCanvas) {
      timeline.addEventListener('mousemove', (ev) => {
        // Could implement hover indicator over waveform; kept minimal for now
      });
    }

    // Buttons: Corte Inicial/Final
    if (document.getElementById('markStartBtn')) {
      document.getElementById('markStartBtn').addEventListener('click', (e) => {
        e.preventDefault();
        setSelection(video.currentTime || 0, selEnd);
      });
    }
    if (document.getElementById('markEndBtn')) {
      document.getElementById('markEndBtn').addEventListener('click', (e) => {
        e.preventDefault();
        setSelection(selStart, video.currentTime || 0);
      });
    }

    // Quick-set: start=0, end=duration
    startAtZeroBtn?.addEventListener('click', (e) => {
      e.preventDefault();
      setSelection(0, selEnd);
    });
    endAtEndBtn?.addEventListener('click', (e) => {
      e.preventDefault();
      const apply = () => setSelection(selStart, video.duration || 0);
      if (video.readyState >= 1 && Number.isFinite(video.duration) && (video.duration || 0) > 0) apply();
      else video.addEventListener('loadedmetadata', apply, { once: true });
    });

    function playRange(start, stop) {
      const dur = video.duration || 0;
      if (!Number.isFinite(start) || !Number.isFinite(stop) || dur <= 0) return;
      const s = Math.max(0, Math.min(start, dur));
      const e = Math.max(0, Math.min(stop, dur));
      if (!(e > s)) return;
      if (!video.paused && isSegmentPlaying && Math.abs(video.currentTime - s) < 0.05 && Math.abs(segmentStopAt - e) < 0.05) {
        video.pause();
        isSegmentPlaying = false;
        segmentStopAt = null;
        return;
      }
      isSegmentPlaying = true;
      segmentStopAt = e;
      video.currentTime = s;
      video.play();
    }

    // Buttons: reproducir inicio (3s), todo, final (3s)
    playStartBtn?.addEventListener('click', (e) => {
      e.preventDefault();
      if (!(Number.isFinite(selStart) && Number.isFinite(selEnd))) return;
      const s = selStart;
      const eStop = Math.min(selStart + 3, selEnd);
      playRange(s, eStop);
    });
    playSegmentBtn?.addEventListener('click', (e) => {
      e.preventDefault();
      if (!(Number.isFinite(selStart) && Number.isFinite(selEnd))) return;
      playRange(selStart, selEnd);
    });
    playEndBtn?.addEventListener('click', (e) => {
      e.preventDefault();
      if (!(Number.isFinite(selStart) && Number.isFinite(selEnd))) return;
      const s = Math.max(selEnd - 3, selStart);
      const eStop = selEnd;
      playRange(s, eStop);
    });

    // Inputs: manual precision
    function syncFromInputs() {
      const s = inputToSeconds(startTimeInput?.value);
      const e = inputToSeconds(endTimeInput?.value);
      const start = Number.isFinite(s) ? s : null;
      const end = Number.isFinite(e) ? e : null;
      setSelection(start, end);
    }
    startTimeInput?.addEventListener('change', syncFromInputs);
    endTimeInput?.addEventListener('change', syncFromInputs);

    // Download trimmed segment: submit a form to /api/trim
    finishTrimBtn?.addEventListener('click', (e) => {
      e.preventDefault();
      // Extract staged media file name from current page query (?media=<file>)
      const params = new URLSearchParams(window.location.search);
      let media = params.get('media');
      // Fallback: derive from <video> src if URL lacks the param
      if (!media) {
        const src = (document.querySelector('#trimPlayer source')?.getAttribute('src')) || document.getElementById('trimPlayer')?.currentSrc || '';
        if (src) media = src.split('/').pop();
      }
      if (!media) { alert('No hay medio preparado.'); return; }
      if (!(Number.isFinite(selStart) && Number.isFinite(selEnd))) { alert('Debes establecer inicio y fin del corte.'); return; }
      const start = selStart;
      const end = selEnd;
      if (!(end > start)) { alert('Rango inválido.'); return; }
      const form = document.createElement('form');
      form.method = 'POST';
      form.action = '/api/trim';
      const add = (n,v) => { const i = document.createElement('input'); i.type='hidden'; i.name=n; i.value=String(v); form.appendChild(i); };
      add('media', media);
      add('start', start.toFixed(3));
      add('end', end.toFixed(3));
      // Preserve container based on staged media extension (mp3 for audio-only)
      const ext = (media.split('.').pop() || '').toLowerCase();
      const container = ext === 'mp3' ? 'mp3' : 'mp4';
      add('container', container);
      document.body.appendChild(form);
      form.submit();
      setTimeout(() => form.remove(), 1000);
    });

    // --- Draggable handles (timeline and waveform) ---
    let isDragging = false;
    let draggedHandle = null;
    let initialX = 0;
    let initialHandlePos = 0;
    let dragContainer = null; // timeline or playerBox

    function getHandlePosition(handle) {
      const container = dragContainer || (handle.closest('#timeline') ? timeline : playerBox);
      const rect = container.getBoundingClientRect();
      const handleRect = handle.getBoundingClientRect();
      return handleRect.left - rect.left;
    }

    function setHandlePosition(handle, position) {
      const container = dragContainer || (handle.closest('#timeline') ? timeline : playerBox);
      const rect = container.getBoundingClientRect();
      const ratio = Math.max(0, Math.min(1, position / rect.width));
      let time;
      // When dragging over waveform (playerBox), use zoom viewport to map ratio→time
      if (container === playerBox && waveCanvas && waveCanvas.__getZoomState) {
        const z = waveCanvas.__getZoomState();
        const vd = Math.max(0, (z.viewportEnd - z.viewportStart) || 0);
        time = z.viewportStart + ratio * vd;
      } else {
        time = ratio * (video.duration || 0);
      }

      if (handle.id === 'handleStart' || handle.id === 'waveformHandleStart') {
        setSelection(time, selEnd);
      } else if (handle.id === 'handleEnd' || handle.id === 'waveformHandleEnd') {
        setSelection(selStart, time);
      }
    }

    function startDrag(e, handle) {
      e.preventDefault();
      e.stopPropagation();
      isDragging = true;
      draggedHandle = handle;
      dragContainer = handle.closest('#timeline') ? timeline : playerBox;
      initialX = e.clientX;
      initialHandlePos = getHandlePosition(handle);
      document.body.style.cursor = 'ew-resize';
      handle.style.cursor = 'ew-resize';

      // Add visual feedback
      handle.classList.add('dragging');
      playerBox.classList.add('dragging');
    }

    function handleDrag(e) {
      if (!isDragging || !draggedHandle) return;

      e.preventDefault();
      const deltaX = e.clientX - initialX;
      const newPos = initialHandlePos + deltaX;
      setHandlePosition(draggedHandle, newPos);
    }

    function stopDrag(e) {
      if (!isDragging) return;

      e.preventDefault();
      isDragging = false;
      document.body.style.cursor = '';
      if (draggedHandle) {
        draggedHandle.style.cursor = '';
        draggedHandle.classList.remove('dragging');
      }
      draggedHandle = null;
      dragContainer = null;
      playerBox.classList.remove('dragging');
    }

    // Add event listeners for timeline handles
    if (handleStart) handleStart.addEventListener('mousedown', (e) => startDrag(e, handleStart));
    if (handleEnd) handleEnd.addEventListener('mousedown', (e) => startDrag(e, handleEnd));

    // Add event listeners for waveform handles (only if they exist)
    if (waveformHandleStart) waveformHandleStart.addEventListener('mousedown', (e) => startDrag(e, waveformHandleStart));
    if (waveformHandleEnd) waveformHandleEnd.addEventListener('mousedown', (e) => startDrag(e, waveformHandleEnd));

    // Global mouse events
    document.addEventListener('mousemove', handleDrag);
    document.addEventListener('mouseup', stopDrag);

    // Prevent text selection during drag
    document.addEventListener('selectstart', (e) => {
      if (isDragging) e.preventDefault();
    });

    // --- Drag and drop selection on waveform ---
    if (waveCanvas) {
      let isSelecting = false;
      let selectionStart = 0;
      let selectionEnd = 0;

      function startSelection(e) {
        // Don't start selection if we're already dragging a handle
        if (isDragging) return;

        e.preventDefault();
        const rect = waveCanvas.getBoundingClientRect();
        const x = e.clientX - rect.left;

        // Use zoom-aware time conversion
        const time = waveCanvas.__canvasXToTime ?
          waveCanvas.__canvasXToTime(x) :
          (x / rect.width) * (video.duration || 0);

        isSelecting = true;
        selectionStart = time;
        selectionEnd = time;

        // Clear previous selection
        setSelection(null, null);

        waveCanvas.style.cursor = 'crosshair';
        playerBox.classList.add('dragging');
      }

      function updateSelection(e) {
        if (!isSelecting || isDragging) return;

        e.preventDefault();
        const rect = waveCanvas.getBoundingClientRect();
        const x = Math.max(0, Math.min(rect.width, e.clientX - rect.left));

        // Use zoom-aware time conversion
        const time = waveCanvas.__canvasXToTime ?
          waveCanvas.__canvasXToTime(x) :
          (x / rect.width) * (video.duration || 0);

        selectionEnd = time;

        // Update selection in real-time
        const start = Math.min(selectionStart, selectionEnd);
        const end = Math.max(selectionStart, selectionEnd);
        setSelection(start, end);
      }

      function finishSelection(e) {
        if (!isSelecting) return;

        e.preventDefault();
        isSelecting = false;
        waveCanvas.style.cursor = '';
        playerBox.classList.remove('dragging');

        // Ensure selection is valid
        if (Math.abs(selectionEnd - selectionStart) < 0.1) {
          // If selection is too small, clear it
          setSelection(null, null);
        }
      }

      // Handle mouse events on waveform
      waveCanvas.addEventListener('mousedown', startSelection);
      document.addEventListener('mousemove', updateSelection);
      document.addEventListener('mouseup', finishSelection);
    }

    // Initialize state
    setPlayIcon(!video.paused && !video.ended);
    if (progress && video.duration) progress.style.width = (video.currentTime / video.duration) * 100 + '%';
  }

  // Initialize trim bindings on first load if already on /trim
  initTrimBindings();
}

if (document.readyState === 'loading') {
  document.addEventListener('DOMContentLoaded', initMediaflowUI);
} else {
  initMediaflowUI();
}


