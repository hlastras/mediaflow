// Minimal JS to keep UI interactive until backend is wired
function initMediaflowUI() {
  const root = document.documentElement;
  const themeToggleBtn = document.getElementById('themeToggleBtn');
  const themeIcon = document.getElementById('themeIcon');
  const burgerBtn = document.getElementById('burgerBtn');
  const sidebar = document.getElementById('sidebar');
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
  }

  // Re-initialize after HTMX swaps into <main>
  document.body.addEventListener('htmx:afterSwap', () => {
    if (document.getElementById('modeUrl') || document.getElementById('modeUpload')) {
      setMode('url');
    }
  });

  // HTMX integration for formats results: show results area and simple filters
  function revealResults() {
    const area = document.getElementById('resultsArea');
    if (area) area.style.display = '';
  }

  document.body.addEventListener('htmx:afterOnLoad', (e) => {
    const target = e?.detail?.target || e?.detail?.elt;
    if (target && (target.id === 'formatsBody' || target.closest?.('#formatsBody'))) {
      revealResults();
    }
  });

  // Show/hide indicator manually in case hx-indicator isn't enough
  document.body.addEventListener('htmx:beforeRequest', (e) => {
    const indicator = document.getElementById('processState');
    if (indicator) indicator.style.display = '';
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
  });
}

if (document.readyState === 'loading') {
  document.addEventListener('DOMContentLoaded', initMediaflowUI);
} else {
  initMediaflowUI();
}


