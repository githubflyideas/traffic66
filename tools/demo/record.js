// Records what the web UI asks a running "traffic66 demo" for, for the
// static online demo: node record.js http://127.0.0.1:9066 password data.json
// Visits every page at several ranges and keeps each GET answer of the API
// by its path and query (without the clock-dependent from, to and tz).
const { chromium } = require('playwright');
const fs = require('fs');
const [base, pass, out] = process.argv.slice(2);
const key = (u) => {
  const q = [...u.searchParams].filter(([k]) => !['tz', 'from', 'to', '_'].includes(k)).sort().map(([k, v]) => k + '=' + v).join('&');
  return u.pathname + (q ? '?' + q : '');
};
(async () => {
  const b = await chromium.launch();
  const ctx = await b.newContext({ viewport: { width: 1440, height: 900 } });
  const p = await ctx.newPage();
  const responses = {};
  p.on('response', async (r) => {
    const u = new URL(r.url());
    if (!u.pathname.startsWith('/api/') || r.request().method() !== 'GET' || !r.ok()) return;
    try { responses[key(u)] = await r.json(); } catch { /* not JSON */ }
  });
  const login = await p.request.post(base + '/api/login', { data: { user: 'admin', password: pass }, headers: { Origin: base } });
  if (!login.ok()) throw new Error('login failed: ' + login.status());
  const seen = new Set();
  const visit = async (hash) => {
    if (seen.has(hash)) return; seen.add(hash);
    await p.goto(base + '/' + hash); await p.waitForLoadState('load'); await p.waitForTimeout(2500);
  };
  const views = ['overview', 'topn', 'traffic', 'records', 'sankey', 'ifaces', 'billing', 'findings', 'threats', 'geo',
    'integrations', 'sources', 'sandbox', 'cleanup', 'help'];
  for (const r of ['24h', '1h', '6h', '7d']) for (const v of views) await visit(`#v=${v}&r=${r}`);
  for (const r of ['15m', '30m', '12h', '30d']) for (const v of ['overview', 'traffic', 'topn', 'ifaces']) await visit(`#v=${v}&r=${r}`);
  for (const x of ['tm=table&dim=conv', 'tm=table&dim=client', 'tm=table&dim=server', 'tm=table&dim=app', 'tm=table&dim=country', 'tm=table&dim=asn'])
    await visit(`#v=topn&r=24h&${x}`);
  for (const x of ['by=segment', 'by=conv']) await visit(`#v=sankey&r=24h&${x}`);
  await visit('#v=traffic&r=24h&ra=client');
  // every language of the manual
  const langs = await p.$$eval('#lang option', os => os.map(o => o.value));
  for (const l of langs) {
    const r = await p.request.get(base + '/api/manual?lang=' + l);
    if (r.ok()) responses['/api/manual?lang=' + l] = { __text: await r.text() };
  }
  // the version as a release names it, without the build's "-dev+commit"
  const st = responses['/api/status'];
  if (st && typeof st.version === 'string') st.version = st.version.replace(/-dev\+.*$/, '');
  const logo = await p.request.get(base + '/logo');
  fs.writeFileSync(out.replace(/[^/]*$/, 'logo.svg'), await logo.body());
  fs.writeFileSync(out, JSON.stringify({ recorded_at: new Date().toISOString(), responses }));
  console.log(Object.keys(responses).length, 'answers from', seen.size, 'pages');
  await b.close();
})();
