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
}

if (document.readyState === 'loading') {
  document.addEventListener('DOMContentLoaded', initMediaflowUI);
} else {
  initMediaflowUI();
}


