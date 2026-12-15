/*
 * InfraDash theme bootstrap. Loaded synchronously from <head> so the saved
 * theme is applied before the first paint (no flash). Kept as an external
 * file because the production CSP forbids inline scripts. Must stay in sync
 * with src/lib/theme/themeStore.ts (storage key and attribute names).
 */
;(function () {
  var root = document.documentElement
  var pref = 'system'
  try {
    var stored = window.localStorage.getItem('infradash.theme')
    if (stored === 'light' || stored === 'dark' || stored === 'system') pref = stored
  } catch (_) {
    /* storage unavailable (privacy mode): fall back to the system theme */
  }
  var dark =
    pref === 'dark' ||
    (pref === 'system' &&
      !(window.matchMedia && window.matchMedia('(prefers-color-scheme: light)').matches))
  root.setAttribute('data-theme', dark ? 'dark' : 'light')
  root.style.colorScheme = dark ? 'dark' : 'light'
})()
