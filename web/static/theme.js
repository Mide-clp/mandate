/* Sets the theme before the first paint: the saved choice, else the system's on a first visit. A file, not an
   inline script, so the page's CSP needs no exception. */
(function () {
  var t = null;
  try { t = localStorage.getItem('m-theme'); } catch (e) {}
  if (t !== 'day' && t !== 'night') t = window.matchMedia && matchMedia('(prefers-color-scheme: dark)').matches ? 'night' : 'day';
  document.documentElement.dataset.theme = t;
})();
