// Customer billing and upstream cost. Same sign-in, theme and language
// store as the main page; its own texts are in billing/i18n.
(() => {
'use strict';
const $ = s => document.querySelector(s);
const LANGS = [['en', 'English'], ['zh', '简体中文'], ['zh-tw', '繁體中文'], ['ja', '日本語'], ['ko', '한국어'], ['de', 'Deutsch'], ['fr', 'Français'],
  ['es', 'Español'], ['pt', 'Português'], ['ru', 'Русский'], ['ar', 'العربية'], ['ur', 'اردو'], ['hi', 'हिन्दी'], ['bn', 'বাংলা'], ['id', 'Indonesia'], ['vi', 'Tiếng Việt']];
const RTL = new Set(['ar', 'ur']);
let EN = {}, DICT = {}, LANG = 'en';
const t = (k, a) => {
  let s = DICT[k] ?? EN[k] ?? k;
  if (a) for (const x in a) s = s.replaceAll('{' + x + '}', a[x]);
  return s;
};
const esc = s => String(s ?? '').replace(/[&<>"']/g, c => ({'&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;'}[c]));
const BASE = document.currentScript && document.currentScript.src ? new URL('./', document.currentScript.src).href : '';
const get = async c => (await fetch(BASE + 'i18n/' + c + '.json')).json();
// Inside the main page the views are drawn into a host element and keep
// their own address here, so the page's own address is left alone.
let HASH = null, HOST = null;
const curHash = () => HASH ?? location.hash;
const goHash = h => { if (HASH === null) { location.hash = h; return; } HASH = h.startsWith('#') ? h : '#' + h; drawHosted(); };

async function loadLang(code) {
  if (!Object.keys(EN).length) EN = await get('en');
  DICT = code === 'en' ? EN : await get(code).catch(() => ({}));
  LANG = code;
  document.documentElement.lang = code;
  document.documentElement.dir = RTL.has(code) ? 'rtl' : 'ltr';
  try { localStorage.setItem('t66.lang', code); } catch (e) {}
  document.querySelectorAll('[data-i]').forEach(el => { el.textContent = t(el.dataset.i); });
  document.title = 'traffic66 · ' + t('b.title');
  themeLabel();
}
function pickLang() {
  let saved = null;
  try { saved = localStorage.getItem('t66.lang'); } catch (e) {}
  if (saved && LANGS.some(l => l[0] === saved)) return saved;
  for (const l of navigator.languages || [navigator.language || 'en']) {
    const c = l.toLowerCase();
    const hit = LANGS.find(x => c === x[0] || c.split('-')[0] === x[0]);
    if (hit) return hit[0];
  }
  return 'en';
}
function themeLabel() {
  const b = $('#theme'), cur = window.t66Theme ? t66Theme.get() : 'black';
  b.querySelector('span').textContent = cur;
  b.setAttribute('aria-label', t('b.theme') + ': ' + cur);
}

// ------------------------------------------------------------ api
async function call(path, opt) {
  const r = await fetch('/api/' + path, opt);
  if (r.status === 401) { location.href = HOST ? '/' : '../'; throw new Error('signin'); }
  const text = await r.text();
  let j = null;
  try { j = JSON.parse(text); } catch (e) {}
  if (!r.ok) { const e = new Error((j && j.error) || r.statusText); e.code = j && j.code; e.status = r.status; throw e; }
  return j ?? text;
}
const callPost = (path, body) => call(path, {method: 'POST', headers: {'Content-Type': 'application/json'}, body: JSON.stringify(body)});
function toast(msg) {
  const el = $('#toast');
  el.textContent = msg; el.hidden = false;
  clearTimeout(toast.h); toast.h = setTimeout(() => { el.hidden = true; }, 3500);
}
const money = (a, inv) => {
  const e = inv.exponent || 0, v = a / Math.pow(10, e);
  try { return new Intl.NumberFormat(LANG, {style: 'currency', currency: inv.currency, minimumFractionDigits: e, maximumFractionDigits: e}).format(v); }
  catch (x) { return v.toFixed(e) + ' ' + inv.currency; }
};
const dt = s => s ? new Date(s).toLocaleString(LANG) : '';
// a date in the customer's own zone, which is where cycles are cut
const shift = (s, tz) => new Date(new Date(s).getTime() + (tz || 0) * 1000);
const day = (s, tz) => s ? shift(s, tz).toLocaleDateString(LANG, {timeZone: 'UTC'}) : '';
const isoDay = (s, tz) => shift(s, tz).toISOString().slice(0, 10);

// ------------------------------------------------------------ the two books
// The revenue book bills customers' products; the cost book bills the
// links a supplier is paid for. Both are the same pages over different calls.
const MODES = {
  billing: {key: 'billing', api: 'billing/', pre: '', cust: 'customers', data: () => BOOK, objs: () => BOOK.products,
    dir: 'greater', labels: {c: 'b.customer', cs: 'b.customers', ct: 'b.tab.customers', o: 'b.products'}},
  cost: {key: 'cost', api: 'cost/', pre: 'cost-', cust: 'suppliers', data: () => COST, objs: () => COST.links.map(l => l.name),
    dir: 'greater', labels: {c: 'b.supplier', cs: 'b.suppliers', ct: 'b.tab.suppliers', o: 'b.links'}}
};
let BOOK = {customers: [], contracts: [], products: [], recons: []}, COST = {customers: [], contracts: [], links: [], interfaces: [], recons: []}, ADMIN = false;
const api = (m, path, opt) => call(m.api + path, opt);
const post = (m, path, body) => callPost(m.api + path, body);
async function loadBook(m) { const d = await api(m, 'book'); if (m.key === 'cost') COST = d; else BOOK = d; }

// ------------------------------------------------------------ dialogs
// A modal dialog with a form: resolves with the form's data, or null
// when it is cancelled (Escape, the Cancel button).
function ask(title, body, o = {}) {
  return new Promise(resolve => {
    const d = document.createElement('dialog');
    d.className = 'bpdlg';
    d.innerHTML = `<form method="dialog"><h2>${esc(title)}</h2><div class="bpdlgbody">${body}</div><div class="err" data-err></div>
      <div class="bpbar"><span class="grow"></span><button class="b" type="button" data-cancel>${esc(t('b.cancel'))}</button>
      <button class="b ${o.danger ? 'dng' : 'pri'}" type="submit">${esc(o.ok || t('b.confirm'))}</button></div></form>`;
    document.body.appendChild(d);
    let out = null;
    const form = d.querySelector('form');
    d.querySelector('[data-cancel]').onclick = () => d.close();
    form.onsubmit = e => {
      e.preventDefault();
      if (o.validate) { const msg = o.validate(form); if (msg) { d.querySelector('[data-err]').textContent = msg; return; } }
      out = new FormData(form); out.form = form; d.close();
    };
    d.onclose = () => { d.remove(); resolve(out); };
    d.showModal();
    const first = d.querySelector('input,select,textarea'); if (first) first.focus();
  });
}
async function askReason(title, msg, ok, danger) {
  const f = await ask(title, `<p class="muted">${esc(msg)}</p><label class="bpfield">${esc(t('b.reason'))}<textarea name="reason" rows="3" required maxlength="500"></textarea></label>`,
    {ok, danger, validate: fm => fm.elements.reason.value.trim() ? '' : t('b.reasonreq')});
  return f ? f.get('reason').trim() : null;
}

// ------------------------------------------------------------ small widgets
const tabHash = (m, name) => '#' + m.pre + name;
const numfmt = (v, d = 1) => new Intl.NumberFormat(LANG, {maximumFractionDigits: d}).format(v);
const rate = v => v >= 1e9 ? numfmt(v / 1e9, 2) + ' Gbps' : v >= 1e6 ? numfmt(v / 1e6, 1) + ' Mbps' : numfmt(v / 1e3, 0) + ' kbps';

// percentile by the nearest rank, over the buckets that were measured
function pct(vals, p) {
  const a = vals.filter(v => v >= 0).sort((x, y) => x - y);
  if (!a.length) return null;
  return a[Math.max(0, Math.ceil(p * a.length / 100) - 1)];
}
function ruleFor(k, objects) {
  if (!k) return null;
  const key = [...objects].sort().join('\u0000');
  const it = (k.items || []).find(i => [...i.objects].sort().join('\u0000') === key) || (k.items || []).find(i => i.objects.some(o => objects.includes(o)));
  return it ? it.rule : null;
}
// the 5-minute rates behind an invoice, with the 95th-percentile mark
function chart(p, rule) {
  const W = 640, H = 150, L = 8, R = 8, T = 10, B = 18;
  const n = p.in.length;
  if (!n) return '';
  const pc = rule && rule.measure === 'percentile' ? +rule.percentile || 95 : null;
  const d = rule ? rule.direction : 'greater';
  const series = d === 'in' ? [['in', p.in]] : d === 'out' ? [['out', p.out]] : d === 'total' ? [['total', p.total]] : [['in', p.in], ['out', p.out]];
  let max = 0;
  for (const [, s] of series) for (const v of s) if (v > max) max = v;
  if (!max) max = 1;
  const x = i => L + (W - L - R) * i / Math.max(1, n - 1), y = v => T + (H - T - B) * (1 - v / max);
  const colors = {in: 'var(--c1)', out: 'var(--c2)', total: 'var(--c1)'};
  let svg = `<svg viewBox="0 0 ${W} ${H}" class="bpchart" role="img" aria-label="${esc(t('b.chart'))}"><rect x="0" y="0" width="${W}" height="${H}" fill="none"/>`;
  for (const f of [0, .5, 1]) svg += `<line x1="${L}" x2="${W - R}" y1="${y(max * f)}" y2="${y(max * f)}" stroke="var(--line)" stroke-width="1"/>`;
  svg += `<text x="${L}" y="${T - 1}" fill="var(--ink-3)" font-size="10">${esc(rate(max))}</text>`;
  const marks = [];
  for (const [name, s] of series) {
    let path = '', pen = false;
    s.forEach((v, i) => { if (v < 0) { pen = false; return; } path += (pen ? 'L' : 'M') + x(i).toFixed(1) + ' ' + y(v).toFixed(1); pen = true; });
    svg += `<path d="${path}" fill="none" stroke="${colors[name]}" stroke-width="1.2"/>`;
    if (pc) {
      const f = pct(s, pc);
      if (f != null) {
        marks.push(`${name} ${rate(f)}`);
        svg += `<line x1="${L}" x2="${W - R}" y1="${y(f)}" y2="${y(f)}" stroke="${colors[name]}" stroke-dasharray="5 4" stroke-width="1.4"/>`;
      }
    }
  }
  svg += `<text x="${L}" y="${H - 4}" fill="var(--ink-3)" font-size="10">${esc(new Date(p.from).toLocaleDateString(LANG))}</text>`;
  svg += `<text x="${W - R}" y="${H - 4}" text-anchor="end" fill="var(--ink-3)" font-size="10">${esc(new Date(p.to).toLocaleDateString(LANG))}</text></svg>`;
  const gaps = p.in.filter(v => v < 0).length;
  return `<figure class="bpfig"><figcaption>${esc(p.objects.join(', '))}${pc ? ` · P${pc}: ${esc(marks.join(' · '))}` : ''}${gaps ? ` · <span class="warn">${esc(t('b.gaps', {n: gaps}))}</span>` : ''}</figcaption>${svg}</figure>`;
}

function invoiceCard(rec, m, k) {
  const inv = rec.invoice;
  const cust = rec.customer || {};
  const lines = inv.lines.map(l => `<tr><td>${esc(l.description)}${l.note ? `<div class="muted">${esc(l.note)}</div>` : ''}</td><td class="n">${esc(l.quantity || '')}</td><td class="n">${esc(l.price || '')}</td><td class="n">${esc(money(l.amount, inv))}</td></tr>`).join('');
  const kk = rec.contract || k;
  const charts = (rec.points || []).slice(0, 6).map(p => chart(p, ruleFor(kk, p.objects))).join('');
  return `<div class="bpcard" id="inv">
  <h2>${esc(rec.number || cust.name || inv.customer)} ${rec.status ? `<span class="tag ${esc(rec.status)}">${esc(t('b.st.' + rec.status))}</span>` : `<span class="tag">${esc(t('b.preview'))}</span>`}${rec.partial ? ` <span class="tag part">${esc(t('b.partial'))}</span>` : ''}</h2>
  <p>${esc(cust.name || inv.customer)} · ${esc(inv.contract)}<br>${esc(t('b.cycle'))}: ${esc(day(inv.from, cust.tz_seconds))} – ${esc(day(new Date(inv.to) - 1, cust.tz_seconds))}${inv.fraction !== '1' ? ` · ${esc(t('b.fraction'))} ${esc(inv.fraction)}` : ''}</p>
  ${inv.warnings && inv.warnings.length ? inv.warnings.map(w => `<div class="warn">⚠ ${esc(w)}</div>`).join('') : ''}
  ${rec.reason ? `<p class="warn">${esc(t('b.reason'))}: ${esc(rec.reason)}</p>` : ''}
  <table><thead><tr><th></th><th class="n">${esc(t('b.qty'))}</th><th class="n">${esc(t('b.price'))}</th><th class="n">${esc(t('b.amount'))}</th></tr></thead><tbody>${lines}
  <tr class="tot"><td colspan="3">${esc(t('b.subtotal'))}</td><td class="n">${esc(money(inv.subtotal, inv))}</td></tr>
  <tr><td colspan="3">${esc(t('b.adjusted'))}</td><td class="n">${esc(money(inv.adjusted, inv))}</td></tr>
  <tr><td colspan="3">${esc(t('b.taxline'))}</td><td class="n">${esc(money(inv.tax, inv))}</td></tr>
  <tr class="tot"><td colspan="3">${esc(t('b.totalline'))}</td><td class="n">${esc(money(inv.total, inv))}</td></tr></tbody></table>
  ${charts ? `<h3>${esc(t('b.chart'))}</h3>${charts}` : ''}
  ${rec.sha256 ? `<p class="muted">SHA-256 ${esc(rec.sha256)} · ${esc(dt(rec.frozen_at))} · ${esc(rec.by || '')}</p>` : ''}
  <div class="bpbar noprint"><button class="b" data-print>${esc(t('b.print'))}</button>${rec.number ? `<a class="b" href="/api/${m.api}invoice?number=${encodeURIComponent(rec.number)}&format=csv">CSV</a><a class="b" href="/api/${m.api}invoice?number=${encodeURIComponent(rec.number)}">JSON</a>` : ''}</div></div>`;
}

// ------------------------------------------------------------ views
const view = {};

function customersView(m) {
  return async (el, sel) => {
    const D = m.data();
    const L = m.labels;
    el.innerHTML = `<div class="bpbar"><span class="grow"></span>${ADMIN ? `<a class="b pri" href="${tabHash(m, 'customers')}/new">${esc(t('b.new'))}</a>` : ''}</div>
    <table><thead><tr><th>${esc(t('b.id'))}</th><th>${esc(t('b.name'))}</th><th>${esc(t('b.currency'))}</th><th>${esc(t('b.tax'))}</th><th>${esc(t('b.contracts'))}</th></tr></thead><tbody>
    ${D.customers.map(x => `<tr class="click" data-go="${tabHash(m, 'customers')}/${esc(x.id)}" tabindex="0"><td>${esc(x.id)}</td><td>${esc(x.name)}${x.disabled ? ' <span class="tag">' + esc(t('b.disabled')) + '</span>' : ''}</td><td>${esc(x.currency)}</td><td>${esc(x.tax_rate || '—')}</td><td>${D.contracts.filter(k => k.customer === x.id).length}</td></tr>`).join('') || `<tr><td colspan="5" class="bpempty">${esc(t(m.key === 'cost' ? 'b.empty.supplier' : 'b.empty.cust'))}</td></tr>`}
    </tbody></table>`;
    if (!sel) return;
    const isNew = sel === 'new';
    const cur = isNew ? {id: '', name: '', currency: 'CNY', exponent: 2, tax_rate: '', tz_seconds: 28800} : D.customers.find(x => x.id === sel);
    if (!cur) return;
    const f = document.createElement('form');
    f.className = 'bpcard';
    f.innerHTML = `<h2>${esc(isNew ? t('b.new') : cur.name)}</h2><div class="bpform">
    <label>${esc(t('b.id'))}<input name="id" value="${esc(cur.id)}" ${isNew ? '' : 'readonly'} required maxlength="64"></label>
    <label>${esc(t('b.name'))}<input name="name" value="${esc(cur.name)}" required maxlength="128"></label>
    <label>${esc(t('b.currency'))}<input name="currency" value="${esc(cur.currency)}" maxlength="8" required></label>
    <label>${esc(t('b.exponent'))}<input name="exponent" type="number" min="0" max="4" value="${esc(cur.exponent)}"></label>
    <label>${esc(t('b.tax'))}<input name="tax_rate" value="${esc(cur.tax_rate || '')}" placeholder="0.06"></label>
    <label>${esc(t('b.tz'))}<input name="tz" type="number" step="0.5" min="-14" max="14" value="${esc(cur.tz_seconds / 3600)}"></label>
    <label class="wide">${esc(t('b.note'))}<input name="note" value="${esc(cur.note || '')}" maxlength="1000"></label>
    <label class="chk"><input name="disabled" type="checkbox" ${cur.disabled ? 'checked' : ''}><span>${esc(t('b.disabled'))}</span></label></div>
    <div class="err" id="ferr" role="alert"></div>
    ${ADMIN ? `<button class="b pri" type="submit">${esc(t('b.save'))}</button>` : ''}`;
    el.appendChild(f);
    f.onsubmit = async e => {
      e.preventDefault();
      const d = new FormData(f);
      try {
        await post(m, m.cust, {id: d.get('id').trim(), name: d.get('name').trim(), currency: d.get('currency').trim().toUpperCase(),
          exponent: +d.get('exponent'), tax_rate: d.get('tax_rate').trim(), tz_seconds: Math.round(+d.get('tz') * 3600),
          note: d.get('note'), disabled: f.elements.disabled.checked});
        await loadBook(m); toast(t('b.saved')); goHash(tabHash(m, 'customers'));
      } catch (x) { $('#ferr').textContent = x.message; }
    };
  };
}

// ---- contract terms: lines, fees and adjustments as lists with their own dialogs
const MEASURES = [['percentile', 'b.percentile'], ['peak', 'b.peak'], ['avg', 'b.avg'], ['volume', 'b.volume']];
const DIRS = [['greater', 'b.greater'], ['in', 'b.in'], ['out', 'b.out'], ['total', 'b.total']];
const UNITS = ['mbps', 'gbps', 'kbps', 'gb', 'tb', 'gib', 'tib', 'mb'];
const tiersText = ts => (ts || []).map(x => (x.upto || '*') + ':' + x.price).join(', ');
function parseTiers(s) {
  return s.split(',').map(x => x.trim()).filter(Boolean).map(x => {
    const [u, p] = x.split(':').map(y => y.trim());
    return u === '*' || u === '' ? {price: p} : {upto: u, price: p};
  });
}
function nextId(list, pre) {
  let n = list.length + 1;
  while (list.some(x => x.id === pre + n)) n++;
  return pre + n;
}
function itemSummary(it) {
  const r = it.rule || {};
  const mt = MEASURES.find(x => x[0] === r.measure);
  return `${it.name} · ${(it.objects || []).join(', ')} · ${mt ? t(mt[1]) : r.measure}${r.measure === 'percentile' ? ' P' + r.percentile : ''} · ${r.direction} · ${r.unit}${r.minimum ? ' · min ' + r.minimum : ''} · ${tiersText(r.tiers)}`;
}
async function itemDialog(m, it, exp) {
  const cur = it || {name: 'Bandwidth', objects: [], combine: 'pool', prorate: true, rule: {measure: 'percentile', percentile: '95', direction: m.dir, unit: 'mbps', tiers: [{price: ''}]}};
  const r = cur.rule;
  const opt = (arr, v, lab) => arr.map(x => { const val = Array.isArray(x) ? x[0] : x; const text = Array.isArray(x) ? t(x[1]) : x; return `<option value="${esc(val)}" ${val === v ? 'selected' : ''}>${esc(text)}</option>`; }).join('');
  const objs = m.objs();
  const body = `<div class="bpform">
  <label class="wide">${esc(t('b.itemname'))}<input name="name" value="${esc(cur.name)}" required maxlength="128"></label>
  <fieldset class="wide bpset"><legend>${esc(t(m.labels.o))}</legend>${objs.map(o => `<label class="chk"><input type="checkbox" name="obj" value="${esc(o)}" ${(cur.objects || []).includes(o) ? 'checked' : ''}><span>${esc(o)}</span></label>`).join('') || `<span class="muted">${esc(t('b.noobjects'))}</span>`}</fieldset>
  <label>${esc(t('b.combine'))}<select name="combine">${opt([['pool', 'b.pool'], ['separate', 'b.separate']], cur.combine)}</select></label>
  <label>${esc(t('b.measure'))}<select name="measure">${opt(MEASURES, r.measure)}</select></label>
  <label>${esc(t('b.pct'))}<input name="percentile" value="${esc(r.percentile || '95')}"></label>
  <label>${esc(t('b.direction'))}<select name="direction">${opt(DIRS, r.direction)}</select></label>
  <label>${esc(t('b.unit'))}<select name="unit">${opt(UNITS, r.unit)}</select></label>
  <label>${esc(t('b.minimum'))}<input name="minimum" value="${esc(r.minimum || '')}" placeholder="1000"></label>
  <label class="wide">${esc(t('b.tiers'))}<input name="tiers" value="${esc(tiersText(r.tiers))}" required placeholder="1000:30, *:25"></label>
  <label class="chk"><input type="checkbox" name="prorate" ${cur.prorate ? 'checked' : ''}><span>${esc(t('b.prorate'))}</span></label></div>`;
  const f = await ask(it ? t('b.edit') : t('b.addline'), body, {ok: t('b.save'), validate: fm => !fm.querySelectorAll('input[name=obj]:checked').length ? t('b.pickobject') : ''});
  if (!f) return null;
  const ms = f.get('measure');
  return {id: cur.id, name: f.get('name').trim(), objects: f.getAll('obj'), combine: f.get('combine'), prorate: f.has('prorate') && ms !== 'volume',
    rule: {id: cur.rule.id, measure: ms, percentile: ms === 'percentile' ? f.get('percentile').trim() : undefined, direction: f.get('direction'),
      unit: f.get('unit'), round: 'up', decimals: 0, minimum: f.get('minimum').trim() || undefined, tier_mode: 'graduated',
      tiers: parseTiers(f.get('tiers')), exponent: exp}};
}
async function feeDialog(f0) {
  const cur = f0 || {name: '', amount: '', once: false, prorate: false};
  const f = await ask(f0 ? t('b.edit') : t('b.addfee'), `<div class="bpform"><label class="wide">${esc(t('b.name'))}<input name="name" value="${esc(cur.name)}" required maxlength="128"></label>
    <label>${esc(t('b.amount'))}<input name="amount" value="${esc(cur.amount)}" required inputmode="decimal"></label>
    <label class="chk"><input type="checkbox" name="once" ${cur.once ? 'checked' : ''}><span>${esc(t('b.once'))}</span></label>
    <label class="chk"><input type="checkbox" name="prorate" ${cur.prorate ? 'checked' : ''}><span>${esc(t('b.prorate'))}</span></label></div>`, {ok: t('b.save')});
  return f ? {id: cur.id, name: f.get('name').trim(), amount: f.get('amount').trim(), once: f.has('once'), prorate: f.has('prorate')} : null;
}
async function adjustDialog(a0) {
  const cur = a0 || {name: '', kind: 'percent', value: ''};
  const f = await ask(a0 ? t('b.edit') : t('b.addadj'), `<div class="bpform"><label class="wide">${esc(t('b.name'))}<input name="name" value="${esc(cur.name)}" required maxlength="128"></label>
    <label>${esc(t('b.adjkind'))}<select name="kind"><option value="percent" ${cur.kind === 'percent' ? 'selected' : ''}>${esc(t('b.percent'))}</option><option value="amount" ${cur.kind === 'amount' ? 'selected' : ''}>${esc(t('b.fixed'))}</option></select></label>
    <label>${esc(t('b.adjvalue'))}<input name="value" value="${esc(cur.value)}" required inputmode="decimal" placeholder="-10"></label></div>`, {ok: t('b.save')});
  return f ? {id: cur.id, name: f.get('name').trim(), kind: f.get('kind'), value: f.get('value').trim()} : null;
}

function contractsView(m) {
  return async (el, sel) => {
    const D = m.data();
    const L = m.labels;
    el.innerHTML = `<div class="bpbar"><span class="grow"></span>${ADMIN ? `<a class="b pri" href="${tabHash(m, 'contracts')}/new">${esc(t('b.new'))}</a>` : ''}</div>
    <table><thead><tr><th>${esc(t('b.id'))}</th><th>${esc(t(L.c))}</th><th>${esc(t('b.name'))}</th><th>${esc(t('b.start'))}</th><th>${esc(t('b.end'))}</th><th>${esc(t(L.o))}</th></tr></thead><tbody>
    ${D.contracts.map(k => `<tr class="click" data-go="${tabHash(m, 'contracts')}/${esc(k.id)}" tabindex="0"><td>${esc(k.id)}</td><td>${esc(k.customer)}</td><td>${esc(k.name)}${k.disabled ? ' <span class="tag">' + esc(t('b.disabled')) + '</span>' : ''}</td><td>${esc(k.start)}</td><td>${esc(k.end || '—')}</td><td>${esc((k.items || []).flatMap(i => i.objects).join(', '))}</td></tr>`).join('') || `<tr><td colspan="6" class="bpempty">${esc(t('b.empty.contract'))}</td></tr>`}
    </tbody></table>`;
    if (!sel) return;
    const isNew = sel === 'new';
    const k = isNew ? {id: '', customer: D.customers[0]?.id || '', name: '', start: new Date().toISOString().slice(0, 10), end: '', cycle_day: 1, items: [], fees: [], adjust: []} : D.contracts.find(x => x.id === sel);
    if (!k) return;
    const terms = {items: [...(k.items || [])], fees: [...(k.fees || [])], adjust: [...(k.adjust || [])]};
    const f = document.createElement('form');
    f.className = 'bpcard';
    f.innerHTML = `<h2>${esc(isNew ? t('b.new') : k.name)}</h2><div class="bpform">
    <label>${esc(t('b.id'))}<input name="id" value="${esc(k.id)}" ${isNew ? '' : 'readonly'} required maxlength="64"></label>
    <label>${esc(t(L.c))}<select name="customer" ${isNew ? '' : 'disabled'}>${D.customers.map(c => `<option value="${esc(c.id)}" ${c.id === k.customer ? 'selected' : ''}>${esc(c.id)} · ${esc(c.name)}</option>`).join('')}</select></label>
    <label>${esc(t('b.name'))}<input name="name" value="${esc(k.name)}" required maxlength="128"></label>
    <label>${esc(t('b.start'))}<input name="start" type="date" value="${esc(k.start)}" required></label>
    <label>${esc(t('b.end'))}<input name="end" type="date" value="${esc(k.end || '')}"></label>
    <label>${esc(t('b.cycleday'))}<input name="cycle_day" type="number" min="1" max="28" value="${esc(k.cycle_day || 1)}"></label>
    <label class="chk"><input name="disabled" type="checkbox" ${k.disabled ? 'checked' : ''}><span>${esc(t('b.disabled'))}</span></label></div>
    <h3>${esc(t('b.terms'))}</h3><div id="termsbox"></div>
    <details class="bpadv"><summary>${esc(t('b.advanced'))}</summary><textarea id="terms" spellcheck="false" aria-label="${esc(t('b.advanced'))}"></textarea>
    <button class="b" type="button" id="applyjson">${esc(t('b.applyjson'))}</button></details>
    <div class="err" id="ferr" role="alert"></div>
    ${ADMIN ? `<button class="b pri" type="submit">${esc(t('b.save'))}</button>` : ''}`;
    el.appendChild(f);
    const exp = () => { const c = D.customers.find(x => x.id === f.elements.customer.value); return c ? c.exponent : 2; };
    const draw = () => {
      const sec = (title, list, add, row) => `<div class="bpsec"><div class="bpbar"><strong>${esc(title)}</strong><span class="grow"></span>${ADMIN ? `<button class="b" type="button" data-add="${add}">${esc(t('b.' + add))}</button>` : ''}</div>
        ${list.length ? `<table><tbody>${list.map((x, i) => `<tr><td>${esc(row(x))}</td><td class="n">${ADMIN ? `<button class="b" type="button" data-edit="${add}:${i}">${esc(t('b.edit'))}</button> <button class="b dng" type="button" data-rm="${add}:${i}">${esc(t('b.remove'))}</button>` : ''}</td></tr>`).join('')}</tbody></table>` : `<p class="muted">${esc(t('b.nolines'))}</p>`}</div>`;
      $('#termsbox').innerHTML = sec(t('b.lines'), terms.items, 'addline', itemSummary) + sec(t('b.fees'), terms.fees, 'addfee', x => `${x.name} · ${x.amount}${x.once ? ' · ' + t('b.once') : ''}`) + sec(t('b.adjusts'), terms.adjust, 'addadj', x => `${x.name} · ${x.value}${x.kind === 'percent' ? '%' : ''}`);
      $('#terms').value = JSON.stringify(terms, null, 2);
    };
    const KEY = {addline: 'items', addfee: 'fees', addadj: 'adjust'};
    $('#termsbox').onclick = async e => {
      const b = e.target.closest('button'); if (!b) return;
      if (b.dataset.add) {
        const key = KEY[b.dataset.add];
        const v = b.dataset.add === 'addline' ? await itemDialog(m, null, exp()) : b.dataset.add === 'addfee' ? await feeDialog() : await adjustDialog();
        if (v) { v.id = v.id || nextId(terms[key], key === 'items' ? 'i' : key === 'fees' ? 'f' : 'a'); if (key === 'items' && !v.rule.id) v.rule.id = 'r' + v.id; terms[key].push(v); draw(); }
      } else if (b.dataset.edit || b.dataset.rm) {
        const [a, i] = (b.dataset.edit || b.dataset.rm).split(':'); const key = KEY[a];
        if (b.dataset.rm) { terms[key].splice(+i, 1); draw(); return; }
        const cur = terms[key][+i];
        const v = a === 'addline' ? await itemDialog(m, cur, exp()) : a === 'addfee' ? await feeDialog(cur) : await adjustDialog(cur);
        if (v) { if (!v.id) v.id = cur.id; if (key === 'items' && !v.rule.id) v.rule.id = cur.rule.id; terms[key][+i] = v; draw(); }
      }
    };
    $('#applyjson').onclick = () => {
      try { const j = JSON.parse($('#terms').value); terms.items = j.items || []; terms.fees = j.fees || []; terms.adjust = j.adjust || []; draw(); $('#ferr').textContent = ''; }
      catch (x) { $('#ferr').textContent = x.message; }
    };
    draw();
    f.onsubmit = async e => {
      e.preventDefault();
      const d = f.elements;
      try {
        await post(m, 'contracts', {id: d.id.value.trim(), customer: d.customer.value, name: d.name.value.trim(), start: d.start.value, end: d.end.value,
          cycle_day: +d.cycle_day.value || 1, items: terms.items, fees: terms.fees, adjust: terms.adjust, disabled: d.disabled.checked});
        await loadBook(m); toast(t('b.saved')); goHash(tabHash(m, 'contracts'));
      } catch (x) { $('#ferr').textContent = x.message; }
    };
  };
}

function invoicesView(m) {
  return async (el) => {
    const D = m.data();
    const q = new URLSearchParams(curHash().split('?')[1] || '');
    const cur = q.get('contract') || D.contracts[0]?.id || '';
    const d0 = new Date(); d0.setUTCMonth(d0.getUTCMonth() - 1, 1);
    const at = q.get('at') || d0.toISOString().slice(0, 10);
    el.innerHTML = `<div class="bpbar noprint"><label>${esc(t('b.contract'))} <select id="kc">${D.contracts.map(k => `<option value="${esc(k.id)}" ${k.id === cur ? 'selected' : ''}>${esc(k.id)} · ${esc(k.name)}</option>`).join('')}</select></label>
    <label>${esc(t('b.dayin'))} <input id="kat" type="date" value="${esc(at)}"></label>
    <button class="b" id="kprev">${esc(t('b.preview'))}</button>
    ${ADMIN ? `<button class="b pri" id="kfreeze">${esc(t('b.freeze'))}</button>` : ''}</div>
    <div class="err" id="ferr" role="alert"></div><div id="show" aria-live="polite"></div><div id="recon"></div><h2>${esc(t('b.kept'))}</h2><div id="list"></div>`;
    let last = null;
    const kOf = () => D.contracts.find(k => k.id === $('#kc').value);
    const recon = () => {
      if (m.key !== 'cost' || !last) { $('#recon').innerHTML = ''; return; }
      const inv = last.invoice, cust = D.customers.find(c => c.id === inv.customer) || {};
      const cycle = isoDay(inv.from, cust.tz_seconds);
      const rec = (COST.recons || []).find(r => r.contract === inv.contract && r.cycle === cycle);
      let diff = '';
      if (rec) {
        const d = rec.amount - inv.total, p = inv.total ? d / inv.total * 100 : 0;
        const cls = Math.abs(p) < 1 ? 'frozen' : Math.abs(p) < 5 ? 'part' : 'bad';
        diff = `<p>${esc(t('b.theirs'))}: <strong>${esc(money(rec.amount, inv))}</strong> · ${esc(t('b.ours'))}: <strong>${esc(money(inv.total, inv))}</strong> · <span class="tag ${cls}">${esc(t('b.diff'))}: ${esc(money(d, inv))} (${numfmt(p, 2)}%)</span>${rec.figure ? ` · ${esc(t('b.theirfigure'))}: ${esc(rec.figure)}` : ''}</p>`;
      }
      $('#recon').innerHTML = `<div class="bpcard noprint"><h2>${esc(t('b.recon'))}</h2>${diff}${ADMIN ? `<form id="rform" class="bpform">
        <label>${esc(t('b.theirs'))}<input name="amount" required inputmode="decimal" placeholder="0.00"></label>
        <label>${esc(t('b.theirfigure'))}<input name="figure" maxlength="32"></label>
        <label class="wide">${esc(t('b.note'))}<input name="note" maxlength="500"></label>
        <div><button class="b pri" type="submit">${esc(t('b.save'))}</button></div></form>` : ''}</div>`;
      const rf = $('#rform');
      if (rf) rf.onsubmit = async e => {
        e.preventDefault();
        const f = rf.elements, minor = Math.round(parseFloat(f.amount.value.replace(',', '.')) * Math.pow(10, inv.exponent));
        if (!isFinite(minor)) { $('#ferr').textContent = t('b.badamount'); return; }
        try { await post(m, 'recon', {contract: inv.contract, cycle, amount: minor, figure: f.figure.value.trim(), note: f.note.value.trim()}); await loadBook(m); toast(t('b.saved')); recon(); }
        catch (x) { $('#ferr').textContent = x.message; }
      };
    };
    const list = async () => {
      const recs = await api(m, 'invoices?contract=' + encodeURIComponent($('#kc').value));
      $('#list').innerHTML = `<table><thead><tr><th>${esc(t('b.number'))}</th><th>${esc(t('b.cycle'))}</th><th class="n">${esc(t('b.totalline'))}</th><th>${esc(t('b.status'))}</th><th></th></tr></thead><tbody>
      ${recs.map(r => `<tr><td>${esc(r.number)}</td><td>${esc(day(r.invoice.from, r.customer && r.customer.tz_seconds))}</td><td class="n">${esc(money(r.invoice.total, r.invoice))}</td><td><span class="tag ${esc(r.status)}">${esc(t('b.st.' + r.status))}</span>${r.partial ? ' <span class="tag part">' + esc(t('b.partial')) + '</span>' : ''}</td>
      <td><button class="b" data-view="${esc(r.number)}">${esc(t('b.open'))}</button>${ADMIN && r.status === 'frozen' ? ` <button class="b" data-revise="${esc(r.number)}" data-at="${esc(r.invoice.from)}">${esc(t('b.revise'))}</button> <button class="b dng" data-void="${esc(r.number)}">${esc(t('b.void'))}</button>` : ''}</td></tr>`).join('') || `<tr><td colspan="5" class="muted">${esc(t('b.none'))}</td></tr>`}</tbody></table>`;
      $('#list').querySelectorAll('[data-view]').forEach(b => b.onclick = async () => {
        last = await api(m, 'invoice?number=' + encodeURIComponent(b.dataset.view));
        $('#show').innerHTML = invoiceCard(last, m); recon(); $('#show').scrollIntoView({behavior: 'smooth', block: 'start'});
      });
      $('#list').querySelectorAll('[data-void]').forEach(b => b.onclick = async () => {
        const reason = await askReason(t('b.void') + ' ' + b.dataset.void, t('b.voidhelp'), t('b.void'), true);
        if (!reason) return;
        try { await post(m, 'invoices/void', {number: b.dataset.void, reason}); toast(t('b.saved')); list(); } catch (x) { $('#ferr').textContent = x.message; }
      });
      $('#list').querySelectorAll('[data-revise]').forEach(b => b.onclick = async () => {
        const reason = await askReason(t('b.revise') + ' ' + b.dataset.revise, t('b.revisehelp'), t('b.revise'));
        if (!reason) return;
        try { await post(m, 'invoices/freeze', {contract: $('#kc').value, at: b.dataset.at, revise: true, reason}); toast(t('b.saved')); list(); } catch (x) { $('#ferr').textContent = x.message; }
      });
    };
    const preview = async () => {
      $('#ferr').textContent = '';
      $('#show').innerHTML = `<p class="muted">${esc(t('b.loading'))}</p>`;
      try {
        const r = await api(m, 'invoices/preview?contract=' + encodeURIComponent($('#kc').value) + '&at=' + $('#kat').value);
        const inv = r.invoice;
        last = {invoice: inv, points: r.points, customer: D.customers.find(c => c.id === inv.customer), contract: kOf()};
        $('#show').innerHTML = invoiceCard(last, m, kOf()); recon();
      } catch (x) { last = null; $('#show').innerHTML = ''; $('#recon').innerHTML = ''; $('#ferr').textContent = x.message; }
    };
    if (D.contracts.length) { $('#kprev').onclick = preview; $('#kc').onchange = list; list(); }
    else $('#kprev').disabled = true;
    if (ADMIN && $('#kfreeze')) $('#kfreeze').onclick = async () => {
      $('#ferr').textContent = '';
      const body = {contract: $('#kc').value, at: $('#kat').value};
      try { await post(m, 'invoices/freeze', body); }
      catch (x) {
        if (!/incomplete/.test(x.message)) { $('#ferr').textContent = x.message; return; }
        const reason = await askReason(t('b.partialtitle'), x.message + ' — ' + t('b.partialask'), t('b.freeze'));
        if (!reason) return;
        try { await post(m, 'invoices/freeze', {...body, partial: true, reason}); } catch (y) { $('#ferr').textContent = y.message; return; }
      }
      toast(t('b.saved')); list();
    };
  };
}

function auditView(m) {
  return async (el) => {
    if (!ADMIN) { el.innerHTML = `<p class="muted">${esc(t('b.adminonly'))}</p>`; return; }
    const [v, es] = await Promise.all([api(m, 'verify'), api(m, 'audit?limit=200')]);
    el.innerHTML = `<div class="bpbar"><span class="tag ${v.ok ? 'frozen' : 'part'}">${esc(v.ok ? t('b.verified') : t('b.unverified'))}</span></div>
    ${v.ok ? '' : `<div class="err">${esc(v.problems.join('; '))}</div>`}
    <table><thead><tr><th>${esc(t('b.time'))}</th><th>${esc(t('b.actor'))}</th><th>${esc(t('b.object'))}</th><th>${esc(t('b.action'))}</th></tr></thead><tbody>
    ${es.map(e => `<tr><td>${esc(dt(e.at))}</td><td>${esc(e.actor)}${e.from ? ' <span class="muted">' + esc(e.from) + '</span>' : ''}</td><td>${esc(e.kind)} ${esc(e.object)}</td><td>${esc(e.action)}</td></tr>`).join('')}</tbody></table>`;
  };
}

view.customers = customersView(MODES.billing);
view.contracts = contractsView(MODES.billing);
view.invoices = invoicesView(MODES.billing);
view.audit = auditView(MODES.billing);
view['cost-customers'] = customersView(MODES.cost);
view['cost-contracts'] = contractsView(MODES.cost);
view['cost-invoices'] = invoicesView(MODES.cost);
view['cost-audit'] = auditView(MODES.cost);

view['cost-links'] = async (el, sel) => {
  const D = COST;
  const known = new Map((D.interfaces || []).map(i => [i.exporter + '/' + i.ifindex, i]));
  el.innerHTML = `<div class="bpbar"><span class="grow"></span><a class="b pri" href="#cost-links/new">${esc(t('b.new'))}</a></div>
  <table><thead><tr><th>${esc(t('b.name'))}</th><th>${esc(t('b.device'))}</th><th>${esc(t('b.ifindex'))}</th><th>${esc(t('b.speed'))}</th><th>${esc(t('b.note'))}</th><th></th></tr></thead><tbody>
  ${D.links.map(l => { const i = known.get(l.exporter + '/' + l.ifindex); return `<tr><td>${esc(l.name)}</td><td>${esc(l.exporter)}</td><td>${l.ifindex}</td><td>${i && i.speed ? esc(rate(i.speed)) : '—'}</td><td>${esc(l.note || '')}</td>
  <td><a class="b" href="#cost-links/${encodeURIComponent(l.name)}">${esc(t('b.edit'))}</a> <button class="b dng" data-del="${esc(l.name)}">${esc(t('b.remove'))}</button></td></tr>`; }).join('') || `<tr><td colspan="6" class="muted">${esc(t('b.none'))}</td></tr>`}
  </tbody></table>`;
  el.querySelectorAll('[data-del]').forEach(b => b.onclick = async () => {
    const f = await ask(t('b.remove') + ' ' + b.dataset.del, `<p class="muted">${esc(t('b.removehelp'))}</p>`, {ok: t('b.remove'), danger: true});
    if (!f) return;
    try { await call('cost/links?name=' + encodeURIComponent(b.dataset.del), {method: 'DELETE'}); await loadBook(MODES.cost); toast(t('b.saved')); route(); } catch (x) { toast(x.message); }
  });
  if (!sel) return;
  const cur = sel === 'new' ? {name: '', exporter: '', ifindex: '', note: ''} : D.links.find(l => l.name === decodeURIComponent(sel));
  if (!cur) return;
  const f = document.createElement('form');
  f.className = 'bpcard';
  f.innerHTML = `<h2>${esc(sel === 'new' ? t('b.new') : cur.name)}</h2><div class="bpform">
  <label>${esc(t('b.name'))}<input name="name" value="${esc(cur.name)}" required maxlength="64" ${sel === 'new' ? '' : 'readonly'}></label>
  <label>${esc(t('b.pickif'))}<select name="pick"><option value="">—</option>${(D.interfaces || []).map(i => `<option value="${esc(i.exporter + '/' + i.ifindex)}" ${i.exporter === cur.exporter && i.ifindex === cur.ifindex ? 'selected' : ''}>${esc(i.exporter)} · ${i.ifindex}${i.speed ? ' · ' + esc(rate(i.speed)) : ''}</option>`).join('')}</select></label>
  <label>${esc(t('b.device'))}<input name="exporter" value="${esc(cur.exporter)}" required></label>
  <label>${esc(t('b.ifindex'))}<input name="ifindex" type="number" min="1" value="${esc(cur.ifindex)}" required></label>
  <label class="wide">${esc(t('b.note'))}<input name="note" value="${esc(cur.note || '')}" maxlength="500"></label></div>
  <p class="muted">${esc(t('b.linkhelp'))}</p><div class="err" id="ferr" role="alert"></div><button class="b pri" type="submit">${esc(t('b.save'))}</button>`;
  el.appendChild(f);
  f.elements.pick.onchange = () => { const v = f.elements.pick.value; if (v) { const [e, i] = v.split('/'); f.elements.exporter.value = e; f.elements.ifindex.value = i; } };
  f.onsubmit = async e => {
    e.preventDefault();
    try {
      await callPost('cost/links', {name: f.elements.name.value.trim(), exporter: f.elements.exporter.value.trim(), ifindex: +f.elements.ifindex.value, note: f.elements.note.value.trim()});
      await loadBook(MODES.cost); toast(t('b.saved')); goHash('#cost-links');
    } catch (x) { $('#ferr').textContent = x.message; }
  };
};

view.margin = async el => {
  const d0 = new Date(); d0.setUTCMonth(d0.getUTCMonth() - 1, 1);
  const q = new URLSearchParams(curHash().split('?')[1] || '');
  const at = q.get('at') || d0.toISOString().slice(0, 10);
  el.innerHTML = `<div class="bpbar noprint"><label>${esc(t('b.dayin'))} <input id="mat" type="date" value="${esc(at)}"></label><button class="b" id="mgo">${esc(t('b.show'))}</button></div><p class="muted">${esc(t('b.marginhelp'))}</p><div id="mout" aria-live="polite"></div>`;
  const go = async () => {
    $('#mout').innerHTML = `<p class="muted">${esc(t('b.loading'))}</p>`;
    try {
      const r = await call('cost/margin?at=' + $('#mat').value);
      const cur = {currency: r.currency || 'USD', exponent: r.exponent || 0};
      const card = (lab, v, cls) => `<div class="bpkpi ${cls || ''}"><span>${esc(lab)}</span><strong>${esc(money(v, cur))}</strong></div>`;
      $('#mout').innerHTML = `<div class="bpkpis">${card(t('b.revenue'), r.revenue)}${card(t('b.cost'), r.cost)}${card(t('b.margin'), r.margin, r.margin < 0 ? 'bad' : 'good')}${card(t('b.unallocated'), r.unallocated)}</div>
      ${r.other && r.other.length ? `<p class="warn">⚠ ${esc(t('b.othercur'))}: ${esc(r.other.join(', '))}</p>` : ''}
      <table><thead><tr><th>${esc(t('b.customer'))}</th><th class="n">${esc(t('b.revenue'))}</th><th class="n">${esc(t('b.share'))}</th><th class="n">${esc(t('b.allocated'))}</th><th class="n">${esc(t('b.margin'))}</th></tr></thead><tbody>
      ${r.rows.map(x => `<tr><td>${esc(x.name || x.customer)}${x.complete ? '' : ' <span class="tag part">' + esc(t('b.incomplete')) + '</span>'}</td><td class="n">${esc(money(x.revenue, cur))}</td>
      <td class="n"><span class="bpbar2"><i style="width:${Math.min(100, x.share * 100).toFixed(1)}%"></i></span> ${numfmt(x.share * 100, 1)}%</td>
      <td class="n">${esc(money(x.cost, cur))}</td><td class="n ${x.margin < 0 ? 'neg' : ''}">${esc(money(x.margin, cur))}</td></tr>`).join('') || `<tr><td colspan="5" class="muted">${esc(t('b.none'))}</td></tr>`}</tbody></table>`;
    } catch (x) { $('#mout').innerHTML = `<div class="err">${esc(x.message)}</div>`; }
  };
  $('#mgo').onclick = go;
  go();
};

// ------------------------------------------------------------ routing
const TABS = [['customers', 'b.tab.customers', 0], ['contracts', 'b.tab.contracts', 0], ['invoices', 'b.tab.invoices', 0], ['audit', 'b.tab.audit', 0],
  ['cost-customers', 'b.tab.suppliers', 1], ['cost-links', 'b.tab.links', 1], ['cost-contracts', 'b.tab.costcontracts', 1], ['cost-invoices', 'b.tab.statements', 1], ['margin', 'b.tab.margin', 1], ['cost-audit', 'b.tab.audit', 1]];
function drawTabs() {
  const grp = g => `<span class="bpgroup">${esc(t(g ? 'b.group.cost' : 'b.revenue'))}</span>`;
  $('#tabs').innerHTML = TABS.filter(x => !x[2] || ADMIN).map((x, i, a) => `${ADMIN && (!i || a[i - 1][2] !== x[2]) ? (i ? '<span class="bpsep" aria-hidden="true"></span>' : '') + grp(x[2]) : ''}<a href="#${x[0]}" data-tab="${x[0]}">${esc(t(x[1]))}</a>`).join('');
}
async function route() {
  const [tab, sel] = (location.hash.slice(1).split('?')[0] || 'customers').split('/');
  const name = view[tab] ? tab : 'customers';
  document.querySelectorAll('#tabs a').forEach(a => { if (a.dataset.tab === name) a.setAttribute('aria-current', 'page'); else a.removeAttribute('aria-current'); });
  const el = $('#main');
  try {
    if (name.startsWith('cost') || name === 'margin') { if (!ADMIN) { el.innerHTML = `<p class="muted">${esc(t('b.adminonly'))}</p>`; return; } }
    await view[name](el, sel);
  } catch (x) { if (x.message !== 'signin') el.innerHTML = `<div class="err">${esc(x.message)}</div>`; }
  el.querySelectorAll('[data-go]').forEach(r => { r.onclick = () => { goHash(r.dataset.go); }; r.onkeydown = e => { if (e.key === 'Enter') goHash(r.dataset.go); }; });
  document.title = 'traffic66 · ' + t('b.title');
}
// the page's script policy allows no inline handlers
document.addEventListener('click', e => { if (e.target.closest('[data-print]')) window.print(); });

async function start() {
  const sel = $('#lang');
  sel.innerHTML = LANGS.map(l => `<option value="${l[0]}">${esc(l[1])}</option>`).join('');
  await loadLang(pickLang());
  sel.value = LANG;
  sel.onchange = async () => { await loadLang(sel.value); drawTabs(); route(); };
  $('#theme').onclick = () => { t66Theme.next(); themeLabel(); };
  try {
    const me = await call('me');
    ADMIN = !!(me && (me.admin || me.is_admin));
    await loadBook(MODES.billing);
    if (ADMIN) { try { await loadBook(MODES.cost); } catch (x) { if (x.status !== 403) throw x; } }
  } catch (x) {
    if (x.status === 403 || x.code === 'not_registered') { $('#main').innerHTML = `<div class="bpcard"><p>${esc(t('b.notregistered'))}</p></div>`; return; }
    if (x.message !== 'signin') $('#main').innerHTML = `<div class="err">${esc(x.message)}</div>`;
    return;
  }
  drawTabs();
  addEventListener('hashchange', route);
  route();
}
async function drawHosted() {
  const [tab, sel] = HASH.slice(1).split('?')[0].split('/');
  const name = view[tab] && !tab.startsWith('cost') && tab !== 'margin' ? tab : 'customers';
  try { await view[name](HOST, sel); } catch (x) { if (x.message !== 'signin') HOST.innerHTML = `<div class="err">${esc(x.message)}</div>`; return; }
  HOST.querySelectorAll('[data-go]').forEach(r => { r.onclick = () => goHash(r.dataset.go); r.onkeydown = e => { if (e.key === 'Enter') goHash(r.dataset.go); }; });
}
// mount draws one of the customer billing tabs into el, for the main page.
async function mount(el, tab, o) {
  HOST = el;
  if (!Object.keys(EN).length) EN = await get('en');
  DICT = o.lang === 'en' ? EN : await get(o.lang).catch(() => ({}));
  LANG = o.lang; ADMIN = !!o.admin;
  if (!$('#toast')) { const d = document.createElement('div'); d.className = 'bptoast'; d.id = 'toast'; d.setAttribute('role', 'status'); d.setAttribute('aria-live', 'polite'); d.hidden = true; document.body.appendChild(d); }
  HASH = '#' + tab;
  el.innerHTML = '';
  try { await loadBook(MODES.billing); } catch (x) {
    if (x.status === 403 || x.code === 'not_registered') { el.innerHTML = `<div class="bpcard"><p>${esc(t('b.notregistered'))}</p></div>`; return; }
    el.innerHTML = `<div class="err">${esc(x.message)}</div>`; return;
  }
  await drawHosted();
}
if (document.body.classList.contains('bp')) start();
else window.T66Bill = {mount};
})();
