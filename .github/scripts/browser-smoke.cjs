// Browser smoke test: the demo is open in a real browser and the main
// pages are walked. A page error, a missing element or a failed request
// fails the run. Usage: node browser-smoke.cjs http://127.0.0.1:18066 PASSWORD
const { chromium } = require('playwright');
const [base, pass] = process.argv.slice(2);
(async () => {
  const b = await chromium.launch();
  const p = await b.newPage({ viewport: { width: 1300, height: 1000 } });
  const bad = [];
  p.on('pageerror', e => bad.push('page error: ' + e.message));
  p.on('response', r => { if (r.url().includes('/api/') && r.status() >= 500) bad.push(r.status() + ' ' + r.url()); });
  const need = async (sel, what) => { try { await p.waitForSelector(sel, { timeout: 15000 }); } catch { bad.push('missing: ' + what); } };
  await p.goto(base + '/');
  await p.locator('input[autocomplete=username]:visible').first().fill('admin');
  await p.locator('input[type=password]:visible').fill(pass);
  await p.locator('button:visible', { hasText: /Sign in/ }).click();
  await need('#nav', 'navigation after sign-in');
  // overview and its comparison control
  await p.goto(base + '/#v=overview');
  await need('#chStack', 'overview chart');
  await need('[data-cmp]', 'comparison control');
  // an address: menu, then its details, then the peers on a click
  await need('.view.on button[data-ip]', 'an address on the overview');
  const ip = await p.$eval('.view.on button[data-ip]', e => e.dataset.ip);
  await p.click(`.view.on button[data-ip="${ip}"]`);
  await need('#pop [data-a=detail]', 'address menu');
  await p.keyboard.press('d');
  await need('#peersGo', 'peers button on the details page');
  await p.click('#peersGo');
  await need('#peersBox table, #peersBox .empty', 'peers after the click');
  // traffic statistics with the monthly statements
  await p.goto(base + '/#v=billing');
  await need('#blBody', 'traffic statistics');
  await need('#stPanel', 'monthly statements panel');
  // the other main pages open without an error
  for (const v of ['records', 'findings', 'ifaces', 'sources']) {
    await p.goto(base + '/#v=' + v);
    await need('.view.on', 'view ' + v);
    await p.waitForTimeout(800);
  }
  await b.close();
  if (bad.length) { console.error(bad.join('\n')); process.exit(1); }
  console.log('browser smoke: ok');
})().catch(e => { console.error(e.message); process.exit(1); });
