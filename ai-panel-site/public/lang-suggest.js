/* Non-blocking language suggestion. No redirects: shows a dismissible banner once per browser.
   Preference is stored in localStorage under "aip-lang" and set when the user
   accepts, dismisses, or picks a language from the switcher. */
(function () {
  var KEY = 'aip-lang';
  try {
    if (localStorage.getItem(KEY)) return;
  } catch (e) {
    return;
  }

  var path = location.pathname;
  var onZh = path === '/zh' || path.indexOf('/zh/') === 0;
  var navLangs = (navigator.languages && navigator.languages.length ? navigator.languages : [navigator.language || 'en']);
  var first = String(navLangs[0] || 'en').toLowerCase();
  var wantsZh = first.indexOf('zh') === 0;

  function remember(v) {
    try { localStorage.setItem(KEY, v); } catch (e) {}
  }

  // Remember explicit choices made through any language switcher.
  document.addEventListener('click', function (ev) {
    var a = ev.target && ev.target.closest && ev.target.closest('a[data-lang-switch]');
    if (a) remember(a.getAttribute('data-lang-switch'));
  });
  document.addEventListener('change', function (ev) {
    var sel = ev.target;
    if (sel && sel.tagName === 'SELECT' && sel.closest && sel.closest('starlight-lang-select')) {
      remember(/^\/zh(\/|$)/.test(sel.value) ? 'zh' : 'en');
    }
  });

  if (onZh === wantsZh) return; // already matches

  var target = onZh ? path.replace(/^\/zh/, '') || '/' : '/zh' + (path === '/' ? '/' : path);
  var txt = onZh
    ? { msg: 'This page is also available in English.', go: 'View in English', no: 'Stay here', close: 'Dismiss' }
    : { msg: '本页也提供简体中文版本。', go: '切换到简体中文', no: '留在当前语言', close: '关闭' };

  function show() {
    var wrap = document.createElement('div');
    wrap.className = 'lang-suggest';
    wrap.setAttribute('role', 'region');
    wrap.setAttribute('aria-label', 'Language');
    var box = document.createElement('div');
    var msg = document.createElement('span');
    msg.textContent = txt.msg;
    var go = document.createElement('a');
    go.className = 'go';
    go.href = target + location.search + location.hash;
    go.lang = onZh ? 'en' : 'zh-CN';
    go.textContent = txt.go;
    go.addEventListener('click', function () { remember(onZh ? 'en' : 'zh'); });
    var no = document.createElement('button');
    no.type = 'button';
    no.textContent = txt.no;
    no.setAttribute('aria-label', txt.close);
    no.addEventListener('click', function () {
      remember(onZh ? 'zh' : 'en');
      wrap.remove();
    });
    box.appendChild(msg);
    box.appendChild(go);
    box.appendChild(no);
    wrap.appendChild(box);
    document.body.appendChild(wrap);
  }

  if (document.readyState === 'loading') document.addEventListener('DOMContentLoaded', show);
  else show();
})();
