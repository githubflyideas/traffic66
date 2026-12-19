// Browser test of the web UI against the demo: every page at a desktop
// and a phone width, every range, every language and every colour theme,
// plus the main clicks. A page error, a console error, a failed request,
// a missing element, text such as "undefined" or "NaN" on a page, or a page
// wider than the screen fails the run, and so does a serious accessibility
// violation found by axe-core (when it is installed), in English and Chinese.
// Usage: node browser-smoke.cjs http://127.0.0.1:18066 PASSWORD
const { chromium } = require('playwright');
const [base, pass] = process.argv.slice(2);
const PAGES = ['overview', 'findings', 'topn', 'traffic', 'sankey', 'geo', 'threats', 'records', 'ifaces', 'billing',
  'integrations', 'sources', 'sandbox', 'cleanup', 'names', 'account', 'tokens', 'help'];
const OPTIONAL = ['/api/ldap', '/api/syslog', '/api/embeds'];
const RANGES = ['15m', '30m', '1h', '6h', '12h', '24h', '7d', '30d'];
const LANGS = ['en', 'zh', 'hi', 'es', 'ar', 'fr', 'bn', 'pt', 'ru', 'id', 'ur', 'de', 'ja', 'vi', 'ko', 'zh-tw'];
(async () => {
  const b = await chromium.launch();
  const bad = [];
  let where = 'start';
  const watch = (p) => {
    p.on('pageerror', e => bad.push(`${where}: page error: ${e.message}`));
    // a failed load is reported by the response check below, with its address
    p.on('console', m => { if (m.type() === 'error' && !m.text().startsWith('Failed to load resource')) bad.push(`${where}: console: ${m.text()}`); });
    p.on('response', r => {
      const u = new URL(r.url());
      if (!u.pathname.startsWith('/api/') || r.status() < 400) return;
      if (r.status() === 401 && where === 'sign-in') return;
      // pages of builds this one is not: the UI asks, and hides them on a 404
      if (r.status() === 404 && OPTIONAL.includes(u.pathname)) return;
      bad.push(`${where}: ${r.status()} ${u.pathname}`);
    });
  };
  const ctx = await b.newContext({ viewport: { width: 1300, height: 1000 } });
  const p = await ctx.newPage();
  watch(p);
  const need = async (sel, what) => { try { await p.waitForSelector(sel, { timeout: 15000 }); } catch { bad.push(`${where}: missing ${what}`); } };
  // the page is drawn: the view is on and nothing in it is still loading
  const settle = async () => {
    await p.waitForSelector('.view.on', { timeout: 15000 }).catch(() => bad.push(`${where}: no view`));
    await p.waitForFunction(() => !document.querySelector('.view.on .loading, .view.on .spin'), null, { timeout: 15000 }).catch(() => {});
    await p.waitForTimeout(600);
  };
  // what the reader sees must not show a programming slip, and must fit the screen
  const look = async (page = p) => {
    const r = await page.evaluate(() => {
      const v = document.querySelector('.view.on');
      const txt = v ? v.innerText : '';
      const slip = (txt.match(/\b(undefined|NaN|null|\[object Object\])\b/) || [])[0] || '';
      return { slip, wide: document.documentElement.scrollWidth - innerWidth, empty: !txt.trim() };
    });
    if (r.slip) bad.push(`${where}: shows "${r.slip}"`);
    if (r.wide > 1) bad.push(`${where}: ${r.wide}px wider than the screen`);
    if (r.empty) bad.push(`${where}: empty page`);
  };

  where = 'sign-in';
  await p.goto(base + '/');
  await p.locator('input[autocomplete=username]:visible').first().fill('admin');
  await p.locator('input[type=password]:visible').fill(pass);
  await p.locator('button:visible', { hasText: /Sign in/ }).click();
  await need('#nav', 'navigation after sign-in');

  // every page
  for (const v of PAGES) {
    where = v;
    await p.goto(`${base}/#v=${v}&r=24h`);
    await settle(); await look();
  }
  // an Integrations panel whose request fails says so, and is not taken
  // for a missing licence
  where = 'integrations, failed request';
  await p.route('**/api/readonly', r => r.abort());
  await p.goto(`${base}/#v=integrations&it=ro&r=24h`);
  await settle();
  if (await p.locator('.view.on .paywall').count()) bad.push(`${where}: shows the licence notice`);
  if (!(await p.locator('.view.on .empty', { hasText: 'Could not load' }).count())) bad.push(`${where}: no error shown`);
  await p.unroute('**/api/readonly');
  // every range on the pages that follow it
  for (const v of ['overview', 'traffic', 'topn', 'ifaces']) for (const r of RANGES) {
    where = `${v} ${r}`;
    await p.goto(`${base}/#v=${v}&r=${r}`);
    await settle(); await look();
  }
  // every language, on the busiest pages; Arabic and Urdu read right to left
  for (const l of LANGS) {
    await p.selectOption('#lang', l);
    for (const v of ['overview', 'findings', 'billing']) {
      where = `${v} in ${l}`;
      await p.goto(`${base}/#v=${v}&r=24h`);
      await settle(); await look();
    }
    const dir = await p.evaluate(() => document.documentElement.dir);
    if ((l === 'ar' || l === 'ur') !== (dir === 'rtl')) bad.push(`${l}: text direction ${dir}`);
  }
  await p.selectOption('#lang', 'en');
  // every colour theme
  for (let i = 0; i < 5; i++) {
    where = 'theme ' + (await p.evaluate(() => window.t66Theme && t66Theme.get()));
    await p.click('#theme');
    await p.goto(`${base}/#v=overview&r=24h`);
    await settle(); await look();
  }

  // the main clicks: an address, its menu, its details and its peers
  where = 'address details';
  await p.goto(base + '/#v=overview&r=24h');
  await need('#chStack', 'overview chart');
  await need('[data-cmp]', 'comparison control');
  await need('.view.on button[data-ip]', 'an address on the overview');
  const ip = await p.$eval('.view.on button[data-ip]', e => e.dataset.ip);
  await p.click(`.view.on button[data-ip="${ip}"]`);
  await need('#pop [data-a=detail]', 'address menu');
  await p.keyboard.press('d');
  await need('#peersGo', 'peers button on the details page');
  await p.click('#peersGo');
  await need('#peersBox table, #peersBox .empty', 'peers after the click');
  await look();
  where = 'traffic statistics';
  await p.goto(base + '/#v=billing');
  await need('#blMain .bltab, #blMain .empty', 'traffic statistics');
  await need('#stPanel', 'monthly statements panel');

  // accessibility: axe-core over every page. Its own context lets the
  // library be injected past the page's content security policy, which the
  // contexts above keep as it is. The accessible names are translated, so two
  // languages are checked; the experimental rule that the name of a control
  // contains its visible text is switched on.
  let axeSrc = '';
  try { axeSrc = require('fs').readFileSync(require.resolve('axe-core/axe.min.js'), 'utf8'); } catch {}
  if (axeSrc) {
    const axeCtx = await b.newContext({ viewport: { width: 1300, height: 1000 }, bypassCSP: true, storageState: await ctx.storageState() });
    const a = await axeCtx.newPage();
    await a.goto(base + '/#v=overview&r=24h');
    await a.waitForSelector('.view.on', { timeout: 15000 });
    await a.evaluate(s => { const x = document.createElement('script'); x.textContent = s; document.head.appendChild(x); }, axeSrc);
    for (const l of ['en', 'zh']) {
      await a.selectOption('#lang', l);
      for (const v of PAGES) {
        where = `${v} in ${l}, accessibility`;
        await a.evaluate(h => { location.hash = h; }, `#v=${v}&r=24h`);
        await a.waitForSelector('.view.on', { timeout: 15000 }).catch(() => {});
        await a.waitForTimeout(1200);
        const found = await a.evaluate(async () => {
          const r = await window.axe.run(document, { resultTypes: ['violations'], rules: { 'label-content-name-mismatch': { enabled: true } } });
          return r.violations.filter(x => x.impact === 'serious' || x.impact === 'critical')
            .map(x => `${x.id} (${x.nodes.length}): ${x.nodes[0].html.slice(0, 90)}`);
        });
        for (const f of found) bad.push(`${where}: axe ${f}`);
      }
    }
    // the customer billing page, a page of its own
    for (const l of ['en', 'zh']) {
      await a.evaluate(c => localStorage.setItem('t66.lang', c), l);
      for (const h of ['customers', 'contracts', 'invoices', 'audit']) {
        where = `customer billing ${h} in ${l}, accessibility`;
        await a.goto(`${base}/billing/#${h}`);
        await a.waitForSelector('#main > *', { timeout: 15000 }).catch(() => bad.push(`${where}: the page did not draw`));
        await a.evaluate(s => { const x = document.createElement('script'); x.textContent = s; document.head.appendChild(x); }, axeSrc);
        const found = await a.evaluate(async () => {
          const r = await window.axe.run(document, { resultTypes: ['violations'], rules: { 'label-content-name-mismatch': { enabled: true } } });
          return r.violations.filter(x => x.impact === 'serious' || x.impact === 'critical')
            .map(x => `${x.id} (${x.nodes.length}): ${x.nodes[0].html.slice(0, 90)}`);
        });
        for (const f of found) bad.push(`${where}: axe ${f}`);
      }
    }
    await axeCtx.close();
  } else {
    console.log('axe-core is not installed: the accessibility pass is skipped');
  }

  // a phone: every page fits the screen
  const phone = await b.newContext({ viewport: { width: 390, height: 844 }, deviceScaleFactor: 1, isMobile: true, hasTouch: true,
    storageState: await ctx.storageState() });
  const q = await phone.newPage();
  watch(q);
  for (const v of PAGES) {
    where = `${v} on a phone`;
    await q.goto(`${base}/#v=${v}&r=24h`);
    await q.waitForSelector('.view.on', { timeout: 15000 }).catch(() => bad.push(`${where}: no view`));
    await q.waitForTimeout(900);
    await look(q);
  }
  await b.close();
  if (bad.length) { console.error([...new Set(bad)].join('\n')); process.exit(1); }
  console.log(`browser test: ok (${PAGES.length} pages, ${RANGES.length} ranges, ${LANGS.length} languages, 5 themes, phone width)`);
})().catch(e => { console.error(e.message); process.exit(1); });
