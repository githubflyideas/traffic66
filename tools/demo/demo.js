// The static online demo: the web UI served without a server. Every GET
// the UI makes is answered from data.json, recorded from "traffic66 demo"
// (see record.js); its times move with the clock, so "last 24 hours" stays
// the last 24 hours. Nothing is saved: a change is answered with a notice.
// Loaded before the UI (see build.sh); not part of the product.
(() => {
  const realFetch = window.fetch.bind(window);
  let data = {}, byPath = {}, shift = 0;
  const ready = realFetch('demo/data.json').then(r => r.json()).then(d => {
    data = d.responses;
    // whole five minutes, so the chart buckets stay on their boundaries
    shift = Math.floor((Date.now() - Date.parse(d.recorded_at)) / 3e5) * 3e5;
    for (const k of Object.keys(data)) {
      const p = k.split('?')[0];
      if (!byPath[p] || k.includes('range=24h')) byPath[p] = k;
    }
  });
  // the fields that hold a time in milliseconds; other large numbers are byte counts
  const MS = new Set(['now', 'from', 'to', 'oldest', 'settled_to', 'rolled_from', 'rolled_to', 'data_from', 'peak_at', 'ts', 'times', 'partial_from', 't']);
  const iso = /^\d{4}-\d\d-\d\dT\d\d:\d\d:\d\d(\.\d+)?(Z|[+-]\d\d:\d\d)$/;
  const moved = (v, k) => {
    if (typeof v === 'string' && iso.test(v) && !v.startsWith('0001')) return new Date(Date.parse(v) + shift).toISOString();
    if (typeof v === 'number' && MS.has(k) && v > 1e12) return v + shift;
    if (Array.isArray(v)) return v.map(x => moved(x, k));
    if (v && typeof v === 'object') { const o = {}; for (const x in v) o[x] = moved(v[x], x); return o; }
    return v;
  };
  const params = (u) => [...u.searchParams].filter(([k]) => !['tz', 'from', 'to', '_'].includes(k));
  const keyOf = (u, ps) => u.pathname.slice(u.pathname.indexOf('/api/')) + (ps.length ? '?' + ps.sort().map(([k, v]) => k + '=' + v).join('&') : '');
  // the recorded answer for a request: the same one, else the same at 24 hours, else any for that path
  const lookup = (u) => {
    const ps = params(u), exact = keyOf(u, ps);
    if (data[exact] !== undefined) return data[exact];
    const day = keyOf(u, ps.map(([k, v]) => [k, k === 'range' ? '24h' : v]));
    if (data[day] !== undefined) return data[day];
    const p = byPath[exact.split('?')[0]];
    return p === undefined ? undefined : data[p];
  };
  const zh = () => (document.documentElement.lang || navigator.language || '').startsWith('zh');
  const ja = () => (document.documentElement.lang || navigator.language || '').startsWith('ja');
  const json = (status, body) => new Response(JSON.stringify(body), { status, headers: { 'Content-Type': 'application/json' } });
  const notSaved = () => ({ code: 'demo', message: zh() ? '这是在线演示，修改不会保存。下载安装后即可使用全部功能。'
    : ja() ? 'これはオンラインデモです。変更は保存されません。ダウンロードしてすべての機能をお使いください。'
    : 'This is the online demo: changes are not saved. Download traffic66 to use it for real.' });
  window.fetch = async (input, init) => {
    const u = new URL(typeof input === 'string' ? input : input.url, location.href);
    if (!u.pathname.includes('/api/')) return realFetch(input, init);
    await ready;
    const method = ((init && init.method) || 'GET').toUpperCase();
    const path = u.pathname.slice(u.pathname.indexOf('/api/'));
    if (method === 'GET') {
      const hit = lookup(u);
      if (hit === undefined) return json(404, { code: 'not_found', message: 'not in the demo' });
      if (hit && hit.__text !== undefined) return new Response(hit.__text, { status: 200, headers: { 'Content-Type': 'text/markdown; charset=utf-8' } });
      return json(200, moved(hit));
    }
    if (path === '/api/login' || path === '/api/logout') return json(200, {});
    if (path === '/api/resolve') return json(200, {});
    return json(403, notSaved());
  };
  // A banner across the top, in the language the page is shown in.
  addEventListener('DOMContentLoaded', () => {
    const b = document.createElement('div');
    b.className = 'demo-ribbon';
    const dl = 'https://github.com/githubflyideas/traffic66/releases/latest', gh = 'https://github.com/githubflyideas/traffic66';
    const say = () => {
      b.innerHTML = zh()
        ? `这是 traffic66 的在线演示（只读，模拟网络的示例数据）。 <a href="${dl}">下载安装</a> · <a href="${gh}">GitHub</a>`
        : ja()
          ? `traffic66 のオンラインデモです（読み取り専用、模擬ネットワークのサンプルデータ）。 <a href="${dl}">ダウンロード</a> · <a href="${gh}">GitHub</a>`
          : `This is the traffic66 online demo (read-only, sample data from a simulated network). <a href="${dl}">Download</a> · <a href="${gh}">GitHub</a>`;
    };
    say();
    new MutationObserver(say).observe(document.documentElement, { attributes: true, attributeFilter: ['lang'] });
    document.body.prepend(b);
  });
})();
