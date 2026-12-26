// 首屏及独立帮助页只读取当前账号的主题，偏好写入由应用管理。
(function () {
  var mode = 'light'
  try {
    var user = JSON.parse(localStorage.getItem('wekbgo_user') || 'null')
    mode = localStorage.getItem('WeKBGo_' + (user && user.id || 'anon') + '_theme')
  } catch (_) { /* 存储不可用时使用浅色 */ }
  var system = matchMedia('(prefers-color-scheme: dark)')
  function apply() {
    var dark = mode === 'dark' || (mode === 'system' && system.matches)
    document.documentElement.setAttribute('theme-mode', dark ? 'dark' : 'light')
  }
  apply()
  if (mode === 'system' && document.currentScript.hasAttribute('data-help')) {
    system.addEventListener('change', apply)
  }
})()
