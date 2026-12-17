(() => {
'use strict';

// ------------------------------------------------------------ the evaluation mark
// Every page of an unregistered installation carries the mark, with no
// exceptions.
//
// The login screen is not one of these views, so it is never marked:
// nobody has been shown anything yet.
let marked = false;  // from the licence: true until the installation is registered
let markNotice = '';  // the server's wording, so a copy says what a file says

// markTile draws the diagonal text once, as an SVG tile the page repeats.
// It is built here rather than kept as a file because the wording is
// translated, and because the colour has to follow the theme.
function markTile() {
  const text = t('mark.text');
  // A background image is its own document, so currentColor would come out
  // black there whatever the theme. The muted ink of the current theme is
  // read here and written into the tile instead, which is also why the
  // tile is rebuilt whenever the theme changes.
  const ink = getComputedStyle(document.body).getPropertyValue('--ink-3').trim() || '#8a8a8a';
  // One glyph per tile rather than many small ones: the tile is repeated
  // across the whole view, and the tile's size is what sets how often the
  // word appears. 360x235 puts about half again as many of them on a
  // screen as the 460x300 it started at, which is what makes the mark
  // legible as a mark. The glyph is a size up from the 23 it started at
  // and the ink a step darker (see app.css), and still light enough that
  // nothing underneath becomes harder to read.
  // The wording carries the product name, which makes it long in some
  // languages; it is made smaller rather than cut off at the tile's edge.
  let size = 26;
  try {
    const cx = document.createElement('canvas').getContext('2d');
    cx.font = '600 26px system-ui,sans-serif';
    const w = cx.measureText(text).width;
    if (w > 300) size = Math.max(16, Math.floor(26 * 300 / w));
  } catch (e) {}
  const svg = `<svg xmlns="http://www.w3.org/2000/svg" width="360" height="235">` +
    `<text x="180" y="117" transform="rotate(-24 180 117)" text-anchor="middle" ` +
    `font-family="system-ui,sans-serif" font-size="${size}" font-weight="600" ` +
    `fill="${esc(ink)}">${esc(text)}</text></svg>`;
  return `url("data:image/svg+xml;charset=utf-8,${encodeURIComponent(svg)}")`;
}

// applyMark decides whether the view on screen carries the mark.
function applyMark() {
  const on = marked;
  document.body.classList.toggle('marked', on);
  if (on) document.body.style.setProperty('--mark', markTile());
  markChip(on);
}

// The tile cannot be clicked: it lies over the whole view, and anything
// that caught clicks there would take them away from the page underneath.
// So the part somebody can act on is a small chip in the corner of the
// marked view, which says the same thing and opens the registration note.
function markChip(on) {
  let chip = $('#markChip');
  if (!on) { if (chip) chip.remove(); return; }
  if (!chip) {
    chip = document.createElement('button');
    chip.id = 'markChip';
    chip.type = 'button';
    chip.className = 'markchip';
    chip.onclick = markPrompt;
    document.body.appendChild(chip);
  }
  chip.textContent = t('mark.chip');
  chip.title = t('mark.text');
}

// How long the full note stays away after it has been shown once. Somebody
// evaluating the program works under the mark all day; a note that opened
// on every click would be a reason to stop evaluating. Within the pause a
// click gives the one-line version instead, so the click still answers.
const MARK_PROMPT_PAUSE = 6 * 3600 * 1000;
const MARK_PROMPT_KEY = 't66.markPromptAt';

function markPromptDue(now) {
  try {
    const last = Number(localStorage.getItem(MARK_PROMPT_KEY) || 0);
    return !(last > 0 && now - last < MARK_PROMPT_PAUSE);
  } catch { return true; }  // private windows have no storage; still answer
}

function markPrompt() {
  const now = Date.now();
  if (!markPromptDue(now)) { toast(t('mark.chip_hint')); return; }
  try { localStorage.setItem(MARK_PROMPT_KEY, String(now)); } catch {}
  showMarkNote();
}

// The note itself: what the mark means, and where registering happens.
function showMarkNote() {
  let box = $('#markNote');
  if (box) box.remove();
  box = document.createElement('div');
  box.id = 'markNote';
  box.className = 'marknote';
  box.setAttribute('role', 'dialog');
  box.setAttribute('aria-modal', 'true');
  box.innerHTML = `<div class="marknote-in">
    <h3></h3><p class="muted"></p>
    <div class="marknote-act"><button class="btn" data-close></button>
    <a class="btn primary" href="#v=license"></a></div></div>`;
  box.querySelector('h3').textContent = t('mark.note_title');
  box.querySelector('p.muted').textContent = t('mark.note_body');
  box.querySelector('[data-close]').textContent = t('mark.note_close');
  const go = box.querySelector('a.primary');
  go.textContent = t('mark.note_go');
  const close = () => box.remove();
  box.querySelector('[data-close]').onclick = close;
  go.onclick = close;
  box.onclick = e => { if (e.target === box) close(); };
  document.addEventListener('keydown', function esc(e) {
    if (e.key === 'Escape') { close(); document.removeEventListener('keydown', esc); }
  });
  document.body.appendChild(box);
  box.querySelector('[data-close]').focus();
}

// What is copied out of a marked page carries the notice, in both the
// text and the HTML flavour, so it arrives wherever it is pasted. A copy of one short run of text — an address somebody is
// pasting into a terminal — is left alone; the notice is for a copy big
// enough to be a document.
const MARK_COPY_MIN = 120;
function onCopy(e) {
  if (!marked || !markNotice) return;
  const sel = String(document.getSelection() || '');
  if (sel.length < MARK_COPY_MIN) return;
  const note = '\n\n' + markNotice + '\n';
  try {
    e.clipboardData.setData('text/plain', sel + note);
    e.clipboardData.setData('text/html', '<pre>' + esc(sel) + '</pre><p>' + esc(markNotice) + '</p>');
    e.preventDefault();
  } catch {}  // a browser that will not let us rewrite it still copies the text
}
document.addEventListener('copy', onCopy);

// ------------------------------------------------------------ i18n
// Ordered by total number of speakers (Ethnologue).
const LANGS = [['en','English'],['zh','中文'],['hi','हिन्दी'],['es','Español'],['ar','العربية'],['fr','Français'],
  ['bn','বাংলা'],['pt','Português'],['id','Bahasa Indonesia'],['ur','اردو'],['ru','Русский'],['de','Deutsch'],['ja','日本語'],['vi','Tiếng Việt'],['ko','한국어'],['zh-tw','繁體中文']];
const RTL = new Set(['ar', 'ur']);
let LANG = 'en', DICT = {}, EN = {};
// The product's name as the pages show it: traffic66, or, on a white
// labelled installation, the customer's own (see setBrand). Messages say
// {app} where they name it.
let BRAND = {name: 'traffic66', link: '', white: false};
const t = (k, p) => {
  let s = DICT[k] ?? EN[k] ?? k;
  if (p) for (const [a, b] of Object.entries(p)) s = s.split('{' + a + '}').join(b);
  return s.split('{app}').join(BRAND.name);
};
// setBrand takes the brand the server sends (with the sign-in hint and the
// status). White labelled, the people using the installation see the
// customer's name; what says which product it really is — the version,
// the licence, the manual — stays for the administrators, who run it.
function setBrand(b) {
  if (!b || !b.name) return;
  BRAND = {name: b.name, link: b.link || '', white: !!b.white};
  document.body.classList.toggle('white', BRAND.white);
  document.querySelectorAll('img.logo').forEach(i => { i.alt = BRAND.name; });
  const h = $('#help');
  if (h) h.hidden = BRAND.white && !BRAND.link && !(me && me.admin);
}
// the key for n of something: k_one, k_few, ... where the language has
// that form, else k itself
const plural = (k, n) => {
  let f = '';
  try { f = new Intl.PluralRules(LANG).select(n); } catch (e) {}
  return f && f !== 'other' && (DICT[k + '_' + f] ?? (LANG === 'en' ? EN[k + '_' + f] : undefined)) != null ? k + '_' + f : k;
};
const esc = s => String(s ?? '').replace(/[&<>"']/g, c => ({'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;',"'":'&#39;'}[c]));
async function loadLang(code) {
  const get = async c => (await fetch('i18n/' + c + '.json')).json();
  if (!Object.keys(EN).length) EN = await get('en');
  DICT = code === 'en' ? EN : await get(code).catch(() => EN);
  LANG = code;
  document.documentElement.lang = code;
  document.documentElement.dir = RTL.has(code) ? 'rtl' : 'ltr';
  try { localStorage.setItem('t66.lang', code); } catch (e) {}
  regionNames = null;
  document.querySelectorAll('[data-i]').forEach(el => { el.textContent = t(el.dataset.i); });
  refreshLabel();
  themeLabel();
}
// the theme button shows the current theme; a click goes to the next one
function themeLabel() {
  const b = $('#theme'), cur = window.t66Theme ? t66Theme.get() : 'black';
  b.querySelector('span').textContent = t('theme.' + cur);
  b.title = t('theme.label') + ': ' + t('theme.' + cur) + ' · ' + t('theme.next');
  b.setAttribute('aria-label', b.title);
}
function pickLang() {
  let saved = null;
  try { saved = localStorage.getItem('t66.lang'); } catch (e) {}
  if (saved && LANGS.some(l => l[0] === saved)) return saved;
  for (const l of navigator.languages || [navigator.language || 'en']) {
    const c = l.toLowerCase().split('-')[0];
    if (LANGS.some(x => x[0] === c)) return c;
  }
  return 'en';
}

// ------------------------------------------------------------ helpers
const $ = s => document.querySelector(s);
const nf = (v, d = 0) => new Intl.NumberFormat(LANG, {maximumFractionDigits: d, minimumFractionDigits: d}).format(v);
function fmtBps(v) {
  if (v == null || !isFinite(v)) return '—';
  const u = [['Tbps', 1e12], ['Gbps', 1e9], ['Mbps', 1e6], ['Kbps', 1e3]];
  for (const [n, m] of u) if (Math.abs(v) >= m) return nf(v / m, Math.abs(v / m) < 10 ? 2 : Math.abs(v / m) < 100 ? 1 : 0) + ' ' + n;
  return nf(v) + ' bps';
}
function fmtBytes(v) {
  if (v == null) return '—';
  const u = [['TB', 1e12], ['GB', 1e9], ['MB', 1e6], ['KB', 1e3]];
  for (const [n, m] of u) if (v >= m) return nf(v / m, v / m < 10 ? 2 : v / m < 100 ? 1 : 0) + ' ' + n;
  return nf(v) + ' B';
}
const fmtPct = (v, d = 1) => (v > 0 ? '+' : '') + nf(v * 100, d) + '%';
function fmtAxisBps(v) {
  if (v === 0) return '0';
  for (const [n, m] of [['T', 1e12], ['G', 1e9], ['M', 1e6], ['K', 1e3]]) if (v >= m) return nf(v / m, v / m < 10 && v % m ? 1 : 0) + n;
  return nf(v);
}
function fmtPps(v) {
  if (v == null || !isFinite(v)) return '—';
  for (const [n, m] of [['M', 1e6], ['k', 1e3]]) if (Math.abs(v) >= m) return nf(v / m, Math.abs(v / m) < 10 ? 2 : Math.abs(v / m) < 100 ? 1 : 0) + ' ' + n + 'p/s';
  return nf(v, v < 10 ? 1 : 0) + ' p/s';
}
let regionNames = null;
function country(cc) {
  if (cc === '__internal__') return t('internal');
  if (cc === '__other__') return t('other');
  if (!cc || cc === '__unknown__') return t('unknown');
  try { regionNames = regionNames || new Intl.DisplayNames([LANG], {type: 'region'}); return regionNames.of(cc) || cc; } catch (e) { return cc; }
}
const PROTO = {1: 'ICMP', 2: 'IGMP', 4: 'IPIP', 6: 'TCP', 17: 'UDP', 41: 'IPv6', 47: 'GRE', 50: 'ESP', 51: 'AH', 58: 'ICMPv6', 89: 'OSPF', 132: 'SCTP'};
const proto = p => PROTO[p] || String(p);
// A service is "port/protocol"; protocols without ports (ICMP, GRE…) are
// stored as "0/<protocol number>" and shown by the protocol's name.
const portLab = k => { const m = /^0\/(\d+)$/.exec(k || ''); return m ? PROTO[m[1]] || 'IP ' + m[1] : k; };
const ENCAP = ['', 'GRE', 'IPIP', '6in4', 'IPv6-in-IPv6', 'VXLAN', 'GENEVE', 'MPLS'];
const DIRS = {1: 'outbound', 2: 'inbound', 3: 'internal', 4: 'transit'};
// categorical colours in fixed order (validated for colour-blind readers); a
// ninth series is folded into "other", never given a recycled colour
const COLORS = ['var(--c1)', 'var(--c2)', 'var(--c3)', 'var(--c4)', 'var(--c5)', 'var(--c6)', 'var(--c7)', 'var(--c8)'];
const color = (i, key) => key === '__other__' || i >= COLORS.length ? OTHER : COLORS[i];
const OTHER = 'var(--other)';
const appLabel = a => a === '__other__' ? t('other') : a;
function fmtTime(ms, span) {
  const d = new Date(ms);
  if (span > 36 * 3600e3) return new Intl.DateTimeFormat(LANG, {month: 'numeric', day: 'numeric', hour: '2-digit', minute: '2-digit'}).format(d);
  return new Intl.DateTimeFormat(LANG, {hour: '2-digit', minute: '2-digit'}).format(d);
}
function fmtAxisTime(ms, span) {
  const d = new Date(ms);
  if (span > 36 * 3600e3) return new Intl.DateTimeFormat(LANG, {month: 'numeric', day: 'numeric'}).format(d);
  return new Intl.DateTimeFormat(LANG, {hour: '2-digit', minute: '2-digit'}).format(d);
}
function ago(ms) {
  const s = Math.max(0, (Date.now() - ms) / 1000);
  const rtf = new Intl.RelativeTimeFormat(LANG, {numeric: 'auto'});
  if (s < 60) return rtf.format(-Math.round(s), 'second');
  if (s < 3600) return rtf.format(-Math.round(s / 60), 'minute');
  if (s < 86400) return rtf.format(-Math.round(s / 3600), 'hour');
  return rtf.format(-Math.round(s / 86400), 'day');
}
// emptyText is what a page with nothing to show says. For the first
// several minutes of a new installation the honest answer is not "no
// data" but "not yet": the collector is waiting for a template, for a
// sampling rate, or for the most recent minutes to settle. Saying only
// "no data" there reads as a fault, and sends somebody to change ports
// and firewall rules while the collector is about to finish.
// waitedFor says how long the collector has been at this stage, from the
// server's elapsed_sec, so "up to about 15 minutes" can be read against it.
function waitedFor(w) {
  return w.elapsed_sec > 0 ? ' ' + t('wait.elapsed', {m: Math.max(1, Math.floor(w.elapsed_sec / 60))}) : '';
}
// waitHint wraps a first-run waiting message in a prominent callout, so a
// new installation reads "not yet, and here is why" at a glance rather than
// a grey "no data". Ordinary empty periods keep the plain muted text.
function waitHint(msg, elapsed) {
  return `<span class="waithint" role="status"><span class="waithint-ic" aria-hidden="true">⏳</span><span>${msg}${elapsed ? `<span class="waithint-el">${elapsed}</span>` : ''}</span></span>`;
}
function emptyText() {
  const w = waiting;
  if (!w || !w.reason) return t('empty.nodata');
  if (w.reason === 'nothing') return waitHint(firstText());
  if (w.reason === 'templates') return waitHint(t('wait.templates', {n: nf(w.records || 0)}), waitedFor(w));
  if (w.reason === 'sampling') return waitHint(t('wait.sampling', {n: nf(w.records || 0)}), waitedFor(w));
  if (w.reason === 'settling') { const n = Math.max(1, Math.ceil((w.seconds || 0) / 60)); return t(plural('wait.settling', n), {n}); }
  return t('empty.nodata');
}

function toast(msg, ms = 1800) {
  const el = $('#toast'); el.textContent = msg; el.style.display = 'block';
  clearTimeout(toast.h); toast.h = setTimeout(() => el.style.display = 'none', ms);
}
// A change refused because the page's origin does not match the host the
// server sees is a set-up problem (a reverse proxy that does not pass the
// host name on), not a wrong password or a failed action: every request
// that meets it says so, the sign-in form in its own place.
const fetch0 = window.fetch.bind(window);
window.fetch = async (...a) => {
  const res = await fetch0(...a);
  if (res.status === 403 && !$('#app').hidden) res.clone().json().then(j => { if (j && j.code === 'cross_origin') toast(t('err.cross_origin'), 12000); }).catch(() => {});
  return res;
};
// failText says why a request failed: in words for the reasons the server
// names with a code, and the server's short sentence (the "error" half of
// the shape) for the rest.
function failText(res, j = {}) {
  const c = typeof j.code === 'string' ? j.code : '';
  if (c === 'cross_origin') return t('err.cross_origin');
  if (c === 'not_admin') return t('err.not_admin');
  if (c === 'bad_request') return t('err.bad_request') + (j.error && j.error !== 'bad request' ? ' (' + j.error + ')' : '');
  if (c === 'file') return t('acct.err_file');
  if (c === 'invoice_pending') return t('err.invoice_pending');
  if (c === 'overloaded') return t('err.overloaded');
  if (c === 'list_reserved') return t('thr.err_reserved');
  if (c.startsWith('lic_')) return t('lic.err.' + c.slice(4), {d: ((j.detail || '').match(/\d{4}-\d{2}-\d{2}/) || [''])[0], e: j.detail || c});
  if (res.status >= 500) return t('err.server', {e: res.status + (c ? ' ' + c : '')});
  return j.message || j.error || res.statusText || String(res.status);
}
// loginError is what the sign-in form says for a refused sign-in.
async function loginError(res) {
  const j = await res.json().catch(() => ({}));
  if (res.status === 403 && j.code === 'cross_origin') return t('err.cross_origin');
  if (res.status === 429) return t('login.too_many');
  if (res.status === 503 && j.code === 'login_busy') return t('login.busy');
  if (j.code === 'directory_unavailable') return t('login.dir_down');
  if (res.status >= 500) return failText(res, j);
  return t('login.bad');
}
const ICON = {
  ok: '<svg viewBox="0 0 16 16" aria-hidden="true"><circle cx="8" cy="8" r="7" fill="currentColor"/><path d="M4.5 8.2l2.2 2.2 4.8-4.8" stroke="#fff" stroke-width="1.8" fill="none"/></svg>',
  warn: '<svg viewBox="0 0 16 16" aria-hidden="true"><path d="M8 1.5l7 12.5H1z" fill="var(--warn)"/><path d="M8 6v4M8 11.6v.4" stroke="#1b2432" stroke-width="1.6"/></svg>',
  bad: '<svg viewBox="0 0 16 16" aria-hidden="true"><circle cx="8" cy="8" r="7" fill="currentColor"/><path d="M5.5 5.5l5 5M10.5 5.5l-5 5" stroke="#fff" stroke-width="1.8"/></svg>'
};
const status = (kind, text) => `<span class="st ${kind}">${ICON[kind]}${esc(text)}</span>`;
const bar = (x, max, col) => `<div class="sb"><span style="width:${Math.max(1.5, max > 0 ? x / max * 100 : 0)}%${col ? ';background:' + col : ''}"></span></div>`;

// ------------------------------------------------------------ names
const names = new Map();      // ip -> name
const asked = new Set();
function ipCell(ip, field = 'ip') {
  if (!ip) return '—';
  const n = names.get(ip);
  return `<button class="v" data-k="${field}" data-val="${esc(ip)}" data-ip="${esc(ip)}" aria-haspopup="menu">${n ? esc(n) + ` <span class="ip">${esc(ip)}</span>` : esc(ip)}</button>`;
}
function V(field, val, label) {
  return `<button class="v" data-k="${field}" data-val="${esc(val)}" data-label="${esc(label)}" aria-haspopup="menu">${esc(label)}</button>`;
}
async function resolveNames() {
  const ips = [...new Set([...document.querySelectorAll('.view.on [data-ip]')].map(e => e.dataset.ip))].filter(ip => !names.has(ip) && !asked.has(ip));
  if (!ips.length) return;
  ips.forEach(ip => asked.add(ip));
  try {
    const res = await fetch('/api/resolve', {method: 'POST', headers: {'Content-Type': 'application/json'}, body: JSON.stringify({ips: ips.slice(0, 300)})});
    if (!res.ok) return;
    const m = await res.json();
    for (const [ip, n] of Object.entries(m)) names.set(ip, n);
    // lookups skipped by the rate limit may be retried later
    setTimeout(() => ips.forEach(ip => { if (!names.has(ip)) asked.delete(ip); }), 60000);
    document.querySelectorAll('[data-ip]').forEach(el => {
      const n = names.get(el.dataset.ip);
      if (n && !el.querySelector('.ip')) el.innerHTML = esc(n) + ` <span class="ip">${esc(el.dataset.ip)}</span>`;
    });
  } catch (e) {}
}

// ------------------------------------------------------------ state & API
// the billing page is called Customer billing
const navKey = v => v === 'billing' ? 'nav.custbilling' : v === 'tokens' ? 'acct.tok_title' : 'nav.' + v;
const VIEWS = ['help', 'account', 'tokens', 'auth', 'license', 'integrations', 'overview', 'findings', 'topn', 'traffic', 'sankey', 'geo', 'threats', 'records', 'cleanup', 'sandbox', 'ifaces', 'names', 'sources', 'geodb', 'ssl', 'detail', 'billing'];
const RANGES = ['15m', '30m', '1h', '6h', '12h', '24h', '7d', '30d'];
// The selector's short labels, the same in every language (M minutes,
// H hours, D days, W weeks); the full name is the button's tooltip.
const rangeShort = r => ({'24h': '1D', '7d': '1W'})[r] || r.toUpperCase();

// How often a page redraws itself, by range. It follows the width of the
// buckets the range is drawn in: a 15-minute or 1-hour range is drawn per
// minute, so half a minute is as often as it can say anything new, while a
// 30-day range is drawn in three-hour buckets and a redraw every five
// minutes is already generous. A range the user typed ends in the past and
// never changes, so it has no beat at all.
const REFRESH_MS = {'15m': 20000, '30m': 30000, '1h': 30000, '6h': 60000, '12h': 60000, '24h': 60000, '7d': 30000, '30d': 30000};

// The pages that show incoming data. The others (help, the account, the
// asset and name pages, data cleanup, the sandbox, the bill) change when
// somebody changes them, not on their own.
const LIVE_VIEWS = new Set(['overview', 'findings', 'topn', 'traffic', 'detail', 'sankey', 'geo', 'threats', 'records', 'ifaces', 'sources']);

const state = {v: 'overview', r: '24h', f: [], dim: 'conv', ifc: null, ifdir: 'both', ifod: '', ifx: [], sort: {k: 'wire', asc: false}, det: null};
function readHash() {
  const p = new URLSearchParams(location.hash.slice(1));
  if (VIEWS.includes(p.get('v'))) state.v = p.get('v');
  // the tab of the billing and integrations pages is in the address
  if (state.v === 'billing') state.bt = p.get('bt') || 'usage';
  if (state.v === 'integrations') state.it = p.get('it') || 'syslog';
  // the inventory is a tab of the billing page
  if (state.v === 'names') { state.v = 'billing'; state.bt = 'inventory'; }
  // device locations left the inventory; old links land on it
  if (['racks', 'ledger'].includes(p.get('v'))) { state.v = 'billing'; state.bt = 'inventory'; }
  if (RANGES.includes(p.get('r'))) state.r = p.get('r');
  if (p.get('r') === 'custom' && +p.get('from') > 0 && +p.get('to') > +p.get('from')) { state.r = 'custom'; state.cf = +p.get('from'); state.ct = +p.get('to'); }
  if (p.get('dim')) state.dim = p.get('dim');
  state.tm = p.get('tm') === 'table' ? 'table' : 'talkers';  // Top 66 opens on the two ends
  state.sk = ['segment', 'conv'].includes(p.get('by')) ? p.get('by') : 'host';
  state.ra = p.get('ra') === 'client' ? 'client' : 'server';
  state.ds = p.get('ds') === 'sb' ? 'sb' : '';
  state.rl = p.get('live') === '1';
  if (p.get('if')) state.ifv = p.get('if');
  const dd = p.get('d'); if (dd && dd.includes(':')) state.det = {f: dd.slice(0, dd.indexOf(':')), v: dd.slice(dd.indexOf(':') + 1)};
  state.f = (p.get('f') || '').split(',').filter(Boolean).map(s => {
    const neg = s[0] === '!'; if (neg) s = s.slice(1);
    const i = s.indexOf(':');
    return {f: decodeURIComponent(s.slice(0, i)), v: decodeURIComponent(s.slice(i + 1)), neg};
  }).filter(x => x.f && x.v);
}
function writeHash(push) {
  const p = new URLSearchParams({v: state.v, r: state.r});
  if (state.r === 'custom') { p.set('from', state.cf); p.set('to', state.ct); }
  if (state.ds) p.set('ds', state.ds);
  if (state.v === 'topn') { if (state.tm === 'table') { p.set('tm', 'table'); p.set('dim', state.dim); } }
  if (state.v === 'sankey' && state.sk !== 'host') p.set('by', state.sk);
  if (state.v === 'records' && state.rl) p.set('live', '1');
  if (state.ifv && state.ifv !== 'all' && IFV_VIEWS.has(state.v)) p.set('if', state.ifv);
  if (state.v === 'traffic') { if (state.ra === 'client') p.set('ra', 'client'); }
  if (state.v === 'billing' && state.bt && state.bt !== 'usage') p.set('bt', state.bt);
  if (state.v === 'integrations' && state.it && state.it !== 'syslog') p.set('it', state.it);
  if (state.v === 'detail' && state.det) p.set('d', state.det.f + ':' + state.det.v);
  if (state.f.length) p.set('f', state.f.map(x => (x.neg ? '!' : '') + encodeURIComponent(x.f) + ':' + encodeURIComponent(x.v)).join(','));
  const h = '#' + p.toString();
  if (push && h !== location.hash) history.pushState(null, '', h); else history.replaceState(null, '', h);
}
// pages whose data can come from the sandbox (uploaded capture files)
const SB_DATA = new Set(['overview', 'topn', 'sankey', 'series', 'records', 'threats', 'findings', 'rings', 'geolines']);
const inSB = () => state.ds === 'sb' && sbInfo.ready;
let sbInfo = {files: [], ready: false};
// started as "traffic66 file.pcap": there is no live data, only the files
let offlineMode = false;
// the server's clock, shown under the logo
let clockSkew = 0;
function tickClock() {
  try { $('#clock').textContent = new Intl.DateTimeFormat(LANG, {month: '2-digit', day: '2-digit', hour: '2-digit', minute: '2-digit', second: '2-digit'}).format(new Date(Date.now() + clockSkew)); } catch (e) {}
}
setInterval(tickClock, 1000);
// The interface picked at the top (or the one marked default) limits the
// traffic pages to the flows through it; findings, threat intel, interface
// check and settings stay as they are.
const IFV_VIEWS = new Set(['overview', 'topn', 'traffic', 'sankey', 'geo', 'records', 'detail']);
const IFV_DATA = new Set(['overview', 'topn', 'series', 'sankey', 'records', 'rings', 'geolines']);
const ifScoped = path => state.ifv && state.ifv !== 'all' && IFV_VIEWS.has(state.v) && IFV_DATA.has(path) && !inSB();
// What the licence grants. The server checks it too and is the only thing
// that decides.
let lic = null;
// paidFlag: the registered pages are open (a registered installation, or
// the demo); from /api/status
let paidFlag = false;
const paid = () => paidFlag;
// the pages that are a registered feature, and the settings tab that is
const PAID_VIEWS = {billing: 'billing', ifaces: 'recon', findings: 'findings', names: 'inventory'};
// markPaidNav shows the licensed pages in a lighter tone while they are
// closed; they stay in the menu and open to a description of the page
function markPaidNav() {
  for (const v of Object.keys(PAID_VIEWS)) {
    const b = document.querySelector(`#nav [data-v="${v}"], nav [data-v="${v}"]`);
    if (b) b.classList.toggle('navlocked', !paid());
  }
  // everything on Integrations needs a licence: syslog, embedded charts
  // and read-only accounts
  const syslog = !!(lic && lic.registered && (lic.features || []).includes('syslog'));
  const ib = document.querySelector('#nav [data-v="integrations"], nav [data-v="integrations"]');
  if (ib) ib.classList.toggle('navlocked', !paid() && !syslog);
}
// paidPage is what a registered page shows while it is closed: what the
// page does, and the way to registration
function paidPage(el, view) {
  const f = PAID_VIEWS[view];
  el.innerHTML = `<div class="grid"><div class="panel c12"><div class="paywall">
    <h2>${esc(t(navKey(view)))}</h2>
    <p>${esc(t('pay.lead_' + f))}</p>
    <p class="muted">${esc(t('pay.note'))}</p>
    <a class="btn primary" href="#v=license">${esc(t('pay.btn'))}</a></div></div></div>`;
}
let waiting = null;  // what the collector is still waiting for, from /api/status
let setup = null;    // sources, UDP ports and addresses, for the first-run guide

let ifList = null, ifListKey = '';
// the interfaces of the range (busiest first) and the default one, cached a minute
async function loadIfaces() {
  const k = state.r + (state.r === 'custom' ? state.cf + '-' + state.ct : '') + Math.floor(Date.now() / 6e4);
  if (ifList && ifListKey === k) return ifList;
  try { ifList = await api('ifaces'); ifListKey = k; } catch (e) { ifList = ifList || {ifaces: []}; }
  return ifList;
}
async function renderIfsel() {
  const w = $('#ifselWrap'), show = IFV_VIEWS.has(state.v) && !inSB() && !offlineMode;
  w.hidden = !show;
  if (!show) return;
  const d = await loadIfaces(), list = d.ifaces || [];
  if (!list.length) { w.hidden = true; return; }  // e.g. local capture only: nothing to choose
  if (state.ifv === undefined) state.ifv = d.default || 'all';
  const key = f => f.exporter + '/' + f.ifindex;
  const opt = (v, l, tt) => `<option value="${esc(v)}"${tt ? ` title="${esc(tt)}"` : ''}>${esc(l)}</option>`;
  // sampled interfaces only, grouped by device; a peer only when it is the choice
  const shown = list.filter(f => !f.peer || f.default || key(f) === state.ifv), groups = new Map();
  shown.forEach(f => { const g = f.device || f.exporter; if (!groups.has(g)) groups.set(g, []); groups.get(g).push(f); });
  let html = opt('all', t('if.all'));
  groups.forEach((fs, g) => { html += `<optgroup label="${esc(g)}">${fs.map(f => opt(key(f), (f.default ? '★ ' : '') + ifName(f) + (f.tag ? ' [' + f.tag + ']' : ''), (f.device || f.exporter) + ' · ' + f.ifindex)).join('')}</optgroup>`; });
  if (state.ifv !== 'all' && !list.some(f => key(f) === state.ifv)) html += opt(state.ifv, state.ifv);
  const sel = $('#ifsel');
  sel.innerHTML = html;
  sel.value = state.ifv;
  sel.classList.toggle('on', state.ifv !== 'all');
  sel.title = sel.selectedOptions[0]?.title || '';
}
// a time shift as ±hh:mm:ss, the same in every language
// clockBar points out devices whose clock is off, with the way to the
// sources page where the offset and its correction are shown. Closing it
// hides it for that device and offset.
function clockBar(list) {
  let bar = $('#clockBar');
  const key = c => 't66.clockbar.' + c.exporter + '.' + Math.round(c.skew_ns / 36e11);
  const shown = list.filter(c => { try { return !localStorage.getItem(key(c)); } catch { return true; } });
  if (!shown.length || inSB() || offlineMode) { if (bar) bar.remove(); return; }
  if (!bar) {
    bar = document.createElement('div');
    bar.id = 'clockBar'; bar.className = 'verdict warn clockbar'; bar.setAttribute('role', 'status');
    $('#main').prepend(bar);
  }
  const c = shown[0];
  const what = t(c.fix_ns ? 'ban.clock_fixed' : 'ban.clock_pending', {a: names.get(c.exporter) || c.exporter, s: shiftText(c.skew_ns)});
  const more = shown.length > 1 ? ' ' + t('ban.clock_more', {n: nf(shown.length - 1)}) : '';
  bar.innerHTML = `<span>${esc(what + more)}</span><span class="clockbar-act"><button class="btn sm" data-clockgo>${esc(t('ban.clock_go'))}</button><button class="btn sm" data-clockx aria-label="${esc(t('mark.note_close'))}">×</button></span>`;
  bar.querySelector('[data-clockgo]').onclick = () => go('sources');
  bar.querySelector('[data-clockx]').onclick = () => { shown.forEach(x => { try { localStorage.setItem(key(x), '1'); } catch {} }); bar.remove(); };
}
function shiftText(ns) {
  const sec = Math.round(Math.abs(ns) / 1e9), p = n => String(n).padStart(2, '0');
  return (ns < 0 ? '−' : '+') + p(Math.floor(sec / 3600)) + ':' + p(Math.floor(sec % 3600 / 60)) + ':' + p(sec % 60);
}
async function api(path, extra = {}, filters = state.f) {
  if (inSB() && (path === 'ifaces' || path === 'recon')) return {ifaces: []};
  const p = new URLSearchParams(inSB() && SB_DATA.has(path) ? {ds: 'sb', ...sbRange(), ...extra} : extra.range ? extra : state.r === 'custom' ? {from: state.cf, to: state.ct, ...extra} : {range: state.r, ...extra});
  // Which clock the day and six-hour columns are cut on. Without it they
  // were cut on UTC, so a day in Tokyo arrived split across two of them
  // and neither column was a day's traffic. getTimezoneOffset counts
  // minutes behind UTC, so the sign is turned round here.
  p.set('tz', String(-new Date().getTimezoneOffset()));
  if (ifScoped(path) && !filters.some(x => x.f === 'iface')) filters = [...filters, {f: 'iface', v: state.ifv, neg: false}];
  if (filters.length) p.set('f', JSON.stringify(filters.map(x => ({f: x.f, v: x.v, neg: x.neg}))));
  const res = await fetch('/api/' + path + '?' + p).catch(() => { const e = new Error(t('err.network')); e.kind = 'network'; throw e; });
  if (res.status === 401) { showLogin(); throw new Error('login'); }
  if (res.status === 403 && me) { const j = await res.clone().json().catch(() => ({})); if (j.code === 'change_password') { me.must_change = true; go('account'); throw new Error('login'); } }
  const j = await res.json().catch(() => ({}));
  if (!res.ok) { const e = new Error(failText(res, j)); e.kind = j.kind; throw e; }
  // an answer read from flow records that do not reach back to the start of the range
  if (j.partial_from) partialFrom = Math.max(partialFrom, j.partial_from);
  return j;
}
let partialFrom = 0;
function partialNote(el) {
  el.querySelector('.partial')?.remove();
  if (!partialFrom) return;
  const d = new Intl.DateTimeFormat(LANG, {month: '2-digit', day: '2-digit', hour: '2-digit', minute: '2-digit'}).format(new Date(partialFrom));
  el.insertAdjacentHTML('afterbegin', `<div class="partial" role="note"><b>${esc(t('partial.title'))}</b> ${esc(t('partial.body', {d}))}</div>`);
}
// the sandbox's time range: the whole capture, on whole minutes
function sbRange() {
  const a = Math.floor(Date.parse(sbInfo.first) / 6e4) * 6e4, b = Math.ceil((Date.parse(sbInfo.last) + 1) / 6e4) * 6e4;
  return {from: a, to: Math.max(b, a + 6e4)};
}
const spanMs = () => { if (inSB()) { const r = sbRange(); return r.to - r.from; } if (state.r === 'custom') return state.ct - state.cf; return ({'15m': 9e5, '30m': 18e5, '1h': 36e5, '6h': 216e5, '12h': 432e5, '24h': 864e5, '7d': 6048e5, '30d': 2592e6})[state.r]; };
const rangeLabel = () => inSB() ? t('sb.range') : state.r === 'custom' ? customLabel() : t('range.' + state.r);
// "10/05 08:00 – 10/06 08:00": a custom range in the reader's time
function customLabel() {
  const a = new Date(state.cf), b = new Date(state.ct), same = a.toDateString() === b.toDateString();
  const df = new Intl.DateTimeFormat(LANG, {month: '2-digit', day: '2-digit', hour: '2-digit', minute: '2-digit'});
  return df.format(a) + ' – ' + (same ? new Intl.DateTimeFormat(LANG, {hour: '2-digit', minute: '2-digit'}).format(b) : df.format(b));
}
// the custom range picker: start and end as date and time
const localInput = ms => { const d = new Date(ms - new Date(ms).getTimezoneOffset() * 6e4); return d.toISOString().slice(0, 16); };
function openRangePop(btn) {
  let pop = $('#rangePop');
  if (!pop) { pop = document.createElement('div'); pop.id = 'rangePop'; pop.className = 'rangepop'; document.body.appendChild(pop); }
  const now = Date.now(), to = state.r === 'custom' ? state.ct : now, from = state.r === 'custom' ? state.cf : now - (spanMs() || 864e5);
  const dayVal = ms => localInput(ms).slice(0, 10);
  pop.innerHTML = `<label>${t('range.day')}<input type="date" id="rpDay" max="${dayVal(now)}"></label>
    <label>${t('range.from')}<input type="datetime-local" id="rpFrom" value="${localInput(from)}"></label>
    <label>${t('range.to')}<input type="datetime-local" id="rpTo" value="${localInput(to)}"></label>
    <div class="rpmsg" id="rpMsg"></div>
    <div class="rpbtns"><button class="btn" id="rpCancel">${t('range.cancel')}</button><button class="primary" id="rpApply">${t('range.apply')}</button></div>`;
  pop.hidden = false;
  const r = btn.getBoundingClientRect();
  pop.style.top = (r.bottom + 6) + 'px';
  pop.style.left = Math.max(8, Math.min(r.right - pop.offsetWidth, innerWidth - pop.offsetWidth - 8)) + 'px';
  $('#rpCancel').onclick = () => { pop.hidden = true; };
  // a day picked: its start and end fill the two boxes (the end is now for today)
  $('#rpDay').onchange = e => {
    const [y, m, d] = e.target.value.split('-').map(Number); if (!y) return;
    const a = new Date(y, m - 1, d).getTime(), z = new Date(y, m - 1, d + 1).getTime();
    $('#rpFrom').value = localInput(a); $('#rpTo').value = localInput(Math.min(z, Date.now()));
  };
  $('#rpApply').onclick = () => {
    const f = new Date($('#rpFrom').value).getTime(), tt = new Date($('#rpTo').value).getTime();
    if (!(f > 0) || !(tt > f)) { $('#rpMsg').textContent = t('range.bad'); return; }
    if (tt - f > 30 * 864e5) { $('#rpMsg').textContent = t('range.too_long'); return; }
    state.r = 'custom'; state.cf = f; state.ct = Math.min(tt, Date.now() + 6e4);
    pop.hidden = true; render(true);
  };
}
// a custom range that is exactly one local day can be stepped a day at a time
function oneDay() {
  if (state.r !== 'custom') return false;
  const a = new Date(state.cf);
  if (a.getHours() !== 0 || a.getMinutes() !== 0) return false;
  const next = new Date(a.getFullYear(), a.getMonth(), a.getDate() + 1).getTime();
  return Math.abs(state.ct - next) < 12e4 || (next > Date.now() && state.ct >= Date.now() - 12e4);
}
function stepDay(dir) {
  const a = new Date(state.cf), n = new Date(a.getFullYear(), a.getMonth(), a.getDate() + dir);
  const z = new Date(n.getFullYear(), n.getMonth(), n.getDate() + 1).getTime();
  if (n.getTime() > Date.now()) return;
  state.cf = n.getTime(); state.ct = Math.min(z, Date.now() + 6e4); render(true);
}
function renderRange() {
  const od = oneDay();
  $('#range').innerHTML = RANGES.map(r => `<button data-r="${r}" title="${esc(t('range.' + r))}" aria-label="${esc(rangeShort(r) + ', ' + t('range.' + r))}">${rangeShort(r)}</button>`).join('') +
    (od ? `<button data-step="-1" class="step" aria-label="${esc(t('range.prev_day'))}" title="${esc(t('range.prev_day'))}">‹</button>` : '') +
    `<button data-r="custom" class="custom">${state.r === 'custom' ? esc(customLabel()) : t('range.custom')}</button>` +
    (od ? `<button data-step="1" class="step" aria-label="${esc(t('range.next_day'))}" title="${esc(t('range.next_day'))}">›</button>` : '');
  $('#range').querySelectorAll('[data-step]').forEach(b => b.onclick = e => { e.stopPropagation(); stepDay(+b.dataset.step); });
  $('#range').querySelectorAll('button[data-r]').forEach(b => b.setAttribute('aria-pressed', b.dataset.r === state.r));
}

// ------------------------------------------------------------ tooltip & charts
const tip = $('#tip');
function showTip(e, html) {
  tip.innerHTML = html; tip.style.display = 'block';
  const r = tip.getBoundingClientRect();
  let l = e.clientX + 14; if (l + r.width > innerWidth - 8) l = e.clientX - r.width - 14;
  let tp = e.clientY - r.height - 12; if (tp < 8) tp = e.clientY + 16;
  tip.style.left = l + 'px'; tip.style.top = tp + 'px';
}
const hideTip = () => tip.style.display = 'none';
function niceMax(m) {
  if (m <= 0) return 1;
  const p = Math.pow(10, Math.floor(Math.log10(m / 4)));
  for (const s of [1, 2, 2.5, 5, 10]) if (s * p * 4 >= m) return s * p * 4;
  return m;
}
// axisTicks returns round local times between from and to for the time
// axis: the smallest interval that gives at most max labels.
function axisTicks(from, to, max, span) {
  const M = 6e4, D = 864e5;
  const iv = [M, 2 * M, 5 * M, 10 * M, 15 * M, 30 * M, 60 * M, 120 * M, 180 * M, 360 * M, 720 * M, D, 2 * D, 5 * D, 7 * D, 10 * D, 15 * D];
  const fine = span > 36 * 3600e3 ? iv.filter(v => v >= D) : iv; // day labels only once a day
  const I = fine.find(v => (to - from) / v <= max) || fine[fine.length - 1];
  const off = ms => new Date(ms).getTimezoneOffset() * M; // local = utc - off
  const out = [];
  let t = Math.ceil((from - off(from)) / I) * I + off(from);
  for (; t <= to && out.length < 50; t += I) { const a = Math.round((t - off(t)) / I) * I + off(t); out.push(a); }
  return out;
}
// settledTo marks where the data stops being complete: buckets after it
// are drawn, because leaving the newest data off a live chart is its own
// kind of lie, but they are still filling. Without the mark a minute that
// is half counted looks like a fall in traffic.
// dataFrom is when the stored data begins: the buckets that end before it
// are left out (a gap), not drawn as traffic of zero. Lines marked keep
// (a baseline from another day, device counters) are not cut.
function tsChart(el, {times, areas = [], lines = [], fmtY = fmtAxisBps, fmtV = fmtBps, settledTo = 0, dataFrom = 0, empty = ''}) {
  const stepMs = times && times.length > 1 ? times[1] - times[0] : 0;
  if (dataFrom && times) {
    const cut = d => (d || []).map((v, i) => times[i] + stepMs <= dataFrom ? null : v);
    areas = areas.map(a => ({...a, data: cut(a.data)}));
    lines = lines.map(l => l.keep ? l : {...l, data: cut(l.data)});
  }
  const draw = () => {
    const W = el.clientWidth, H = el.clientHeight; if (W < 120 || H < 60 || !times || !times.length) { el.innerHTML = ''; return; }
    // nothing at all to draw: say so instead of an axis from 0 to 1
    const has = d => (d || []).some(v => v != null && v >= 0);
    if (!areas.some(a => has(a.data)) && !lines.some(l => has(l.data))) { el.innerHTML = `<div class="empty">${empty || emptyText()}</div>`; return; }
    const rtl = document.documentElement.dir === 'rtl';
    const L = rtl ? 8 : 50, R = rtl ? 50 : 8, T = 8, B = 22, n = times.length;
    const x = i => rtl ? W - R - (W - L - R) * i / Math.max(1, n - 1) : L + (W - L - R) * i / Math.max(1, n - 1);
    const cum = areas.map(() => new Array(n).fill(null));
    for (let i = 0; i < n; i++) { let s = 0; areas.forEach((a, k) => { const v = a.data[i]; if (v == null || v < 0) return; s += v; cum[k][i] = s; }); }
    let top = 0;
    cum.forEach(c => c.forEach(v => { if (v != null && v > top) top = v; }));
    lines.forEach(l => l.data.forEach(v => { if (v != null && v > top) top = v; }));
    // all zero: a scale up to 1K reads as "nothing", 0..1 rounds to 0,0,1,1,1
    const Y = top > 0 ? niceMax(top * 1.05) : 1000, y = v => T + (H - T - B) * (1 - v / Y);
    const span = times[n - 1] - times[0];
    let s = `<svg viewBox="0 0 ${W} ${H}" height="${H}" role="img" aria-label="${esc(el.getAttribute('aria-label') || el.closest('.panel')?.querySelector('h2,h3')?.textContent || t('nav.' + state.v))}">`;
    for (let k = 0; k <= 4; k++) {
      const yy = y(Y * k / 4);
      s += `<line class="gl" x1="${L}" x2="${W - R}" y1="${yy}" y2="${yy}"/><text class="ax" x="${rtl ? W - R + 8 : L - 8}" y="${yy + 4}" text-anchor="${rtl ? 'start' : 'end'}">${fmtY(Y * k / 4)}</text>`;
    }
    // time labels on round times (every 5, 10, 15, 30 minutes, hours,
    // days at local midnight), placed where that time falls
    const xt = ms => { const f = stepMs ? (ms - times[0]) / stepMs : 0; return rtl ? W - R - (W - L - R) * f / Math.max(1, n - 1) : L + (W - L - R) * f / Math.max(1, n - 1); };
    for (const ms of axisTicks(times[0], times[n - 1], W < 600 ? 4 : 7, span)) s += `<text class="ax" x="${xt(ms).toFixed(1)}" y="${H - 5}" text-anchor="middle">${fmtAxisTime(ms, span)}</text>`;
    // The buckets still filling are not stacked: a stack that falls off a
    // cliff at the right edge reads as traffic stopping. They stay in the
    // tooltip and under the hatching; lines draw them dashed.
    const firstUnsettled = settledTo ? times.findIndex(v => v + stepMs > settledTo) : -1;
    const stackTo = firstUnsettled > 0 ? firstUnsettled : n;
    areas.forEach((a, k) => {
      let seg = [], paths = '';
      const flush = () => {
        if (seg.length < 1) { seg = []; return; }
        let up = '', lo = '';
        seg.forEach(i => { up += (up ? 'L' : 'M') + x(i).toFixed(1) + ' ' + y(cum[k][i]).toFixed(1); });
        for (let j = seg.length - 1; j >= 0; j--) { const i = seg[j]; const b = k ? (cum[k - 1][i] || 0) : 0; lo += 'L' + x(i).toFixed(1) + ' ' + y(b).toFixed(1); }
        paths += up + lo + 'Z'; seg = [];
      };
      for (let i = 0; i < stackTo; i++) { if (cum[k][i] == null) flush(); else seg.push(i); }
      flush();
      s += `<path d="${paths}" fill="${a.color}" fill-opacity=".88" stroke="var(--surface)" stroke-width="1"/>`;
    });
    lines.forEach(l => {
      let d = '', pen = false, area = '', seg = [];
      const close = () => { if (seg.length > 1) area += 'M' + seg.map(i => x(i).toFixed(1) + ' ' + y(l.data[i]).toFixed(1)).join('L') + `L${x(seg[seg.length - 1]).toFixed(1)} ${y(0)}L${x(seg[0]).toFixed(1)} ${y(0)}Z`; seg = []; };
      const lineTo = l.keep ? n : stackTo;
      l.data.forEach((v, i) => { if (i >= lineTo) return; if (v == null || v < 0) { pen = false; close(); return; } d += (pen ? 'L' : 'M') + x(i).toFixed(1) + ' ' + y(v).toFixed(1); pen = true; seg.push(i); });
      close();
      // the unsettled tail, from the last settled point, thin and dashed
      let tail = '';
      if (lineTo < n) { let tp = false; for (let i = lineTo - 1; i < n; i++) { const v = l.data[i]; if (v == null || v < 0) { tp = false; continue; } tail += (tp ? 'L' : 'M') + x(i).toFixed(1) + ' ' + y(v).toFixed(1); tp = true; } }
      if (l.fill && area) s += `<path d="${area}" fill="${l.color}" fill-opacity=".14" stroke="none"/>`;
      s += `<path d="${d}" fill="none" stroke="${l.color}" stroke-width="2" ${l.dash ? 'stroke-dasharray="4 3"' : ''}/>`;
      if (tail) s += `<path class="tail" d="${tail}" fill="none" stroke="${l.color}" stroke-width="1.5" stroke-opacity=".6" stroke-dasharray="2 3"/>`;
    });
    // The tail that is still filling: a hatched wash and a line where the
    // complete data ends, rather than a chart that stops short of now.
    // A bucket is complete only when the whole of it is behind the
    // boundary, so it is the bucket's end that is compared, not its start:
    // at 10:58 with a settle of a minute, the 10:55 bucket still has two
    // minutes to go.
    // starting half a bucket back, so a single filling bucket is visible
    if (firstUnsettled >= 0 && firstUnsettled < n) {
      const xs = n > 1 ? (x(firstUnsettled) + x(Math.max(0, firstUnsettled - 1))) / 2 : x(0);
      const xa = Math.min(xs, x(n - 1)), xb = Math.max(xs, x(n - 1));
      const xEdge = rtl ? xb : xa;
      s += `<defs><pattern id="uns" width="7" height="7" patternUnits="userSpaceOnUse" patternTransform="rotate(45)">` +
        `<line x1="0" y1="0" x2="0" y2="7" stroke="var(--ink-3)" stroke-width="1" opacity=".5"/></pattern></defs>` +
        `<rect x="${xa.toFixed(1)}" y="${T}" width="${Math.max(0, xb - xa).toFixed(1)}" height="${H - T - B}" fill="url(#uns)" opacity=".5" pointer-events="none"/>` +
        `<line x1="${xEdge.toFixed(1)}" x2="${xEdge.toFixed(1)}" y1="${T}" y2="${H - B}" stroke="var(--ink-3)" stroke-width="1" stroke-dasharray="3 3"/>`;
    }
    s += `<line class="xh" x1="0" x2="0" y1="${T}" y2="${H - B}" stroke="var(--ink-2)" stroke-width="1" style="display:none"/><rect class="hit" x="${L}" y="${T}" width="${W - L - R}" height="${H - T - B}" fill="transparent"/></svg>`;
    el.innerHTML = s;
    const svg = el.querySelector('svg'), xh = svg.querySelector('.xh'), hit = svg.querySelector('.hit');
    hit.onmousemove = e => {
      const r = svg.getBoundingClientRect();
      let fx = (e.clientX - r.left - L) / (W - L - R); if (rtl) fx = (W - R - (e.clientX - r.left)) / (W - L - R);
      const i = Math.max(0, Math.min(n - 1, Math.round(fx * (n - 1))));
      xh.setAttribute('x1', x(i)); xh.setAttribute('x2', x(i)); xh.style.display = '';
      let h = `<div class="t">${fmtTime(times[i], span)}${settledTo && times[i] + (n > 1 ? times[1] - times[0] : 0) > settledTo ? ` <span class="muted">· ${esc(t('ch.unsettled'))}</span>` : ''}</div>`, tot = 0, any = false;
      [...areas].reverse().forEach(a => { const v = a.data[i]; if (v == null || v < 0) return; any = true; tot += v; h += `<div class="r"><span><i style="background:${a.color}"></i>${esc(a.name)}</span><b>${fmtV(v)}</b></div>`; });
      if (any && areas.length > 1) h += `<div class="r tot"><span>${t('total')}</span><span>${fmtV(tot)}</span></div>`;
      lines.forEach(l => { const v = l.data[i]; if (v == null || v < 0) return; h += `<div class="r"><span><i style="background:${l.color}"></i>${esc(l.name)}</span><b>${fmtV(v)}</b></div>`; });
      showTip(e, h);
    };
    hit.onmouseleave = () => { xh.style.display = 'none'; hideTip(); };
  };
  el._draw = draw; draw();
  if (!el._ro) { el._ro = new ResizeObserver(() => el._draw && el._draw()); el._ro.observe(el); }
}
function donut(el, parts, field) {
  const tot = parts.reduce((s, p) => s + p.v, 0);
  if (!tot) { el.innerHTML = `<div class="empty">${emptyText()}</div>`; return; }
  const R = 52, r = 34, C = 56; let a0 = -Math.PI / 2;
  let s = `<svg viewBox="0 0 112 112" role="img" aria-label="${esc(parts.map(p => p.n + ' ' + nf(p.v / tot * 100) + '%').join(', '))}">`;
  parts.forEach(p => {
    const frac = p.v / tot;
    if (frac >= 0.9999) { s += `<circle cx="${C}" cy="${C}" r="${(R + r) / 2}" fill="none" stroke="${p.c}" stroke-width="${R - r}"/>`; return; }
    const a1 = a0 + 2 * Math.PI * frac, big = a1 - a0 > Math.PI ? 1 : 0, P = (a, rad) => [C + rad * Math.cos(a), C + rad * Math.sin(a)];
    const [x1, y1] = P(a0, R), [x2, y2] = P(a1, R), [x3, y3] = P(a1, r), [x4, y4] = P(a0, r);
    s += `<path d="M${x1} ${y1}A${R} ${R} 0 ${big} 1 ${x2} ${y2}L${x3} ${y3}A${r} ${r} 0 ${big} 0 ${x4} ${y4}Z" fill="${p.c}" stroke="var(--surface)" stroke-width="2"><title>${esc(p.n)}</title></path>`;
    a0 = a1;
  });
  el.innerHTML = s + '</svg><ul>' + parts.map(p => `<li><i style="background:${p.c}"></i>${p.val != null ? V(field, p.val, p.n) : esc(p.n)}<b>${nf(p.v / tot * 100)}%</b></li>`).join('') + '</ul>';
}

// ------------------------------------------------------------ popover & filters
const pop = $('#pop'); let ctx = null;
// An address opens straight on its page at each site (the browser goes
// there on a click; traffic66 itself contacts none of them). Private and
// reserved addresses have nothing to look up.
const IP_SITES = [
  ['BGP / Hurricane Electric', v => 'https://bgp.he.net/ip/' + v],
  ['ipinfo', v => 'https://ipinfo.io/' + v],
  ['AbuseIPDB', v => 'https://www.abuseipdb.com/check/' + v],
  ['VirusTotal', v => 'https://www.virustotal.com/gui/ip-address/' + v],
  ['Shodan', v => 'https://www.shodan.io/host/' + v],
];
function publicIP(v) {
  const m = /^(\d+)\.(\d+)\.(\d+)\.(\d+)$/.exec(v);
  if (m) {
    const [a, b] = [+m[1], +m[2]];
    return !(a === 0 || a === 10 || a === 127 || a >= 224 || (a === 100 && b >= 64 && b < 128) || (a === 169 && b === 254) || (a === 172 && b >= 16 && b < 32) || (a === 192 && b === 168));
  }
  if (!v.includes(':')) return false;
  const l = v.toLowerCase();
  return !(l === '::' || l === '::1' || /^f[cd]/.test(l) || /^fe[89ab]/.test(l) || l.startsWith('ff') || l.startsWith('::ffff:'));
}
const IP_KEYS = new Set(['ip', 'client', 'server']);
const lookups = () => paid() || !!(lic && lic.registered);
const LOOKUP = {
  asn: v => 'https://bgp.he.net/AS' + encodeURIComponent(v.replace(/^AS/i, '')),
  port: v => 'https://www.speedguide.net/port.php?port=' + encodeURIComponent(v.split('/')[0]),
};
function openPop(c, rect) {
  ctx = c;
  pop.innerHTML = `<div class="who">${esc(t('field.' + c.k))}<strong>${esc(c.label)}</strong></div>
    <button role="menuitem" data-a="only">${t('pop.only')}<kbd>F</kbd></button>
    <button role="menuitem" data-a="not">${t('pop.not')}<kbd>X</kbd></button>
    <button role="menuitem" data-a="records">${t('pop.records')}<kbd>↵</kbd></button>
    ${DETAIL.has(c.k) ? `<button role="menuitem" data-a="detail">${t('pop.detail')}<kbd>D</kbd></button>` : ''}
    ${NAMEABLE.has(c.k) && paid() ? `<button role="menuitem" data-a="name">${t('pop.name')}<kbd>N</kbd></button>` : ''}
    ${IP_KEYS.has(c.k) && publicIP(c.v) && lookups() ? IP_SITES.map((x, i) => `<button role="menuitem" data-a="lk${i}">${esc(x[0])} ↗</button>`).join('') : ''}
    ${LOOKUP[c.k] ? `<button role="menuitem" data-a="lookup">${t('pop.lookup')}</button>` : ''}`;
  pop.style.display = 'block';
  const pr = pop.getBoundingClientRect();
  pop.style.left = Math.max(8, Math.min(rect.left, innerWidth - pr.width - 8)) + 'px';
  pop.style.top = (rect.bottom + pr.height + 8 > innerHeight ? rect.top - pr.height - 6 : rect.bottom + 6) + 'px';
  pop.querySelector('button').focus();
}
// what a value's popup offers besides filtering
const DETAIL = new Set(['ip', 'client', 'server', 'exporter', 'port']);
const NAMEABLE = new Set(['ip', 'client', 'server', 'exporter']);
function showDetail(f, v) { state.det = {f: ['exporter', 'client', 'server'].includes(f) ? 'ip' : f, v}; go('detail'); }
// Name an address from anywhere: the inventory line for it is replaced
// (host for an address, device for a flow exporter) and saved at once.
function nameForm() {
  const kind = ctx.k === 'exporter' ? 'device' : 'host', ip = ctx.v, cur = names.get(ip) || '';
  pop.innerHTML = `<div class="who">${esc(t('pop.name'))}<strong>${esc(ip)}</strong></div>
    <form><input name="n" maxlength="80" value="${esc(cur)}" placeholder="${esc(t('pop.name_ph'))}"><button>${esc(t('src.save'))}</button></form>`;
  const inp = pop.querySelector('input'); inp.focus(); inp.select();
  pop.querySelector('form').onsubmit = async e => {
    e.preventDefault();
    const name = inp.value.trim();
    try {
      const inv = await api('inventory');
      const re = new RegExp('^\\s*(host|device)\\s+' + ip.replace(/[.:]/g, '\\$&') + '(\\s|$)', 'i');
      const lines = (inv.text || '').split('\n').filter(l => !re.test(l));
      while (lines.length && lines[lines.length - 1].trim() === '') lines.pop();
      if (name) lines.push(`${kind} ${ip} ${name}`);
      const res = await fetch('/api/inventory', {method: 'POST', headers: {'Content-Type': 'application/json'}, body: JSON.stringify({text: lines.join('\n') + '\n'})});
      if (!res.ok) { const j = await res.json().catch(() => ({})); toast(failText(res, j)); return; }
      if (name) names.set(ip, name); else names.delete(ip);
      pop.style.display = 'none';
      toast(t('pop.named'));
      await loadStatus(); render();
    } catch (err) { toast(errMsg(err)); }
  };
}
function act(a) {
  if (!ctx) return;
  if (a === 'name') { nameForm(); return; }
  pop.style.display = 'none';
  if (a === 'detail') { showDetail(ctx.k, ctx.v); return; }
  if (/^lk\d$/.test(a) && lookups()) { window.open(IP_SITES[+a[2]][1](encodeURIComponent(ctx.v)), '_blank', 'noopener'); return; }
  if (a === 'lookup') { window.open(LOOKUP[ctx.k](ctx.v), '_blank', 'noopener'); return; }
  state.f = state.f.filter(x => !(x.f === ctx.k && x.v === ctx.v));
  if (a === 'records') { state.f = state.f.filter(x => x.f !== ctx.k); state.f.push({f: ctx.k, v: ctx.v, neg: false}); state.rl = false; go('records'); return; }
  state.f.push({f: ctx.k, v: ctx.v, neg: a === 'not'});
  render();
}
pop.addEventListener('click', e => { e.stopPropagation(); const b = e.target.closest('button[data-a]'); if (b) act(b.dataset.a); });
document.addEventListener('keydown', e => {
  if (pop.style.display !== 'block' || e.target.closest?.('#pop form')) return;
  const k = e.key.toLowerCase();
  if (k === 'escape') pop.style.display = 'none';
  else if (k === 'f') act('only');
  else if (k === 'x') act('not');
  else if (k === 'd' && DETAIL.has(ctx?.k)) act('detail');
  else if (k === 'n' && NAMEABLE.has(ctx?.k)) { e.preventDefault(); act('name'); }
  else if (k === 'enter' && !document.activeElement?.dataset?.a) { e.preventDefault(); act('records'); }
});
document.addEventListener('click', e => {
  const rm = e.target.closest('[data-rm]');
  if (rm) { state.f.splice(+rm.dataset.rm, 1); render(); return; }
  if (e.target.closest('[data-clear]')) { state.f = []; render(); return; }
  const v = e.target.closest('.v');
  if (v) { e.stopPropagation(); openPop({k: v.dataset.k, v: v.dataset.val, label: v.dataset.label || v.textContent}, v.getBoundingClientRect()); return; }
  if (!e.target.closest('#pop')) pop.style.display = 'none';
});
function filterLabel(x) {
  if (x.f === 'country') return country(x.v);
  if (x.f === 'dir') return t('dir.' + Object.keys(DIRS).find(k => DIRS[k] === x.v));
  if (x.f === 'proto') return proto(+x.v) || x.v;
  if (x.f === 'encap') return ENCAP[+x.v] || x.v;
  if (x.f === 'ip' && names.has(x.v)) return names.get(x.v) + ' ' + x.v;
  if (x.f === 'segment' || x.f === 'app') return appLabel(x.v);
  return x.v;
}
function renderFilters() {
  const fb = $('#filters');
  fb.innerHTML = state.f.length
    ? state.f.map((x, i) => `<span class="chip ${x.neg ? 'neg' : ''}">${esc(x.neg ? t('filters.not') : t('filters.only'))} ${esc(t('field.' + x.f))}: ${esc(filterLabel(x))}<button data-rm="${i}" aria-label="${esc(t('filters.remove'))}">✕</button></span>`).join('')
      + (state.f.length > 1 ? `<button class="btn" data-clear style="padding:2px 10px">${t('filters.clear')}</button>` : '')
    : `<span class="hint">${t('filters.hint')}</span>`;
}
// Filter dropdowns: device, client, server, service. Each offers the busiest
// values of the time range (given the other filters) and also takes typed
// values; choosing one replaces any filter on that field, emptying it
// removes the filter.
const FBAR = [['exporter', 'field.exporter'], ['client', 'field.client'], ['server', 'field.server'], ['port', 'col.service']];
// The search box and the filter boxes are on Top 66 and Traffic details
// only; elsewhere filters come from clicking values, and their chips show
// when there are any.
const FBAR_VIEWS = new Set(['topn', 'traffic']);
function renderFbar() {
  const bar = $('#fbar'), on = FBAR_VIEWS.has(state.v);
  bar.hidden = !on;
  // the pages that are not about the traffic (settings, the inventory,
  // rooms and racks, cleanup...) are not filtered, so they show no chips
  $('#filters').hidden = NOBAR_VIEWS.has(state.v) || (!on && !state.f.length);
  if (bar.hidden) return;
  bar.innerHTML = FBAR.map(([f, lab]) => {
    const cur = state.f.find(x => x.f === f && !x.neg);
    return `<label><span>${esc(t(lab))}</span><input data-fb="${f}" list="dl-${f}" autocomplete="off" spellcheck="false" class="${cur ? 'on' : ''}" value="${esc(cur ? cur.v : '')}" placeholder="${esc(t('fbar.any'))}"><datalist id="dl-${f}"></datalist></label>`;
  }).join('');
  bar.querySelectorAll('input').forEach(inp => {
    const f = inp.dataset.fb;
    inp.onfocus = async () => {
      const dl = $('#dl-' + f);
      if (dl.dataset.k === state.r + JSON.stringify(state.f)) return;
      dl.dataset.k = state.r + JSON.stringify(state.f);
      try {
        const d = await api('topn', {dim: f, limit: 200}, state.f.filter(x => x.f !== f));
        const rows = d.rows || [];
        if (f !== 'port') await lookupNames(rows.map(r => r.key));
        dl.innerHTML = rows.map(r => `<option value="${esc(r.key)}">${esc([f === 'port' ? r.extra : names.get(r.key), fmtBytes(r.wire)].filter(Boolean).join(' · '))}</option>`).join('');
      } catch (e) {}
    };
    const apply = () => {
      const v = inp.value.trim(), cur = state.f.find(x => x.f === f && !x.neg);
      if ((cur ? cur.v : '') === v) return;
      state.f = state.f.filter(x => x.f !== f);
      if (v) state.f.push({f, v, neg: false});
      render();
    };
    inp.onchange = apply;
    inp.onkeydown = e => { if (e.key === 'Enter') { e.preventDefault(); apply(); } };
  });
}

// ------------------------------------------------------------ views
const views = {};
let loadSeq = 0;
function panel(cls, title, sub, body) {
  return `<div class="panel ${cls}"><div class="ph"><h2>${title}</h2>${sub ? `<span class="sub">${sub}</span>` : ''}</div>${body}</div>`;
}
// Database failures get a plain explanation; the details are in the log.
function errMsg(err) {
  if (err.kind === 'memory') return t('err.db_memory');
  if (err.kind === 'storage') return t('err.db_busy');
  if (err.kind === 'network') return err.message;
  return t('err.load', {e: err.message});
}
function errorBox(err) { return `<div class="panel"><div class="empty">${esc(errMsg(err))}</div></div>`; }

// what the dashed line and the change compare with: the same time
// yesterday (up to a day), last week (up to a week), or the days before
const baseText = (d, kind) => {
  const k = {day: 'day', week: 'week', prev: 'prev', avg4: 'avg4'}[d.basis];
  return k ? t({line: 'base.', kpi: 'kpi.vs_', sub: 'ov.bw_sub_'}[kind] + k, {n: d.base_days || d.base_weeks || ''}) : '';
};
// "Nothing received yet": the default ports are in the text; other ports
// are named as they were given to -listen.
function firstText() {
  const l = setup?.listen || [], ports = l.map(x => x.port).sort().join(',');
  if (!l.length || ports === '2055,4739,6343') return t('empty.first');
  return t('ob.step1') + ' ' + t('ob.ports') + ' ' + l.map(x => x.name + ' ' + x.port).join(', ');
}
// A new installation with no device yet: say exactly where to send flows,
// with this machine's addresses and the collectors' ports, ready to copy.
function onboardGuide(tot) {
  const s = setup;
  if (!s || s.demo || s.offline || inSB() || s.sources > 0 || (tot && tot.wire > 0) || !(s.listen || []).length) return '';
  const ips = (s.addrs || []).length ? s.addrs : [location.hostname];
  const code = v => `<code class="ob-c">${esc(v)}</code><button class="ob-copy" data-copy="${esc(v)}">${esc(t('ob.copy'))}</button>`;
  const ports = s.listen.map(l => `<span class="ob-p">${esc(l.name)} ${code(l.port)}</span>`).join(' ');
  // ready-made export commands for this machine's address and ports
  const port = n => (s.listen.find(l => l.name === n) || s.listen[0]).port, ip = ips[0];
  const cfg = [
    `/ip traffic-flow target add dst-address=${ip} port=${port('netflow')} version=9`,
    `set protocols sflow collector ${ip} udp-port ${port('sflow')}`,
    `sflow destination ${ip} ${port('sflow')}`,
    `softflowd -i eth0 -n ${ip}:${port('ipfix')} -v 10 -t maxlife=60`,
  ];
  const lab = ['MikroTik, NetFlow v9', 'Juniper, sFlow', 'Arista, sFlow', 'Linux, IPFIX'];
  return `<div class="panel c12 onboard"><div class="ph"><h2>${esc(t('ob.title'))}</h2></div>
    <ol class="ob">
      <li>${esc(t('ob.step1'))}<div class="ob-row">${ips.map(code).join(' ')}</div><div class="ob-row">${esc(t('ob.ports'))} ${ports}</div></li>
      <li>${esc(t('ob.try'))}${cfg.map((c, i) => `<div class="ob-row"><span class="muted">${esc(lab[i])}</span> ${code(c)}</div>`).join('')}
        <div class="ob-row"><a href="#v=help" data-obgo="help">${esc(t('nav.help'))}: Cisco, Huawei, H3C, Juniper …</a></div></li>
      <li>${esc(t('ob.step2'))} <a href="#v=sources" data-obgo="sources">${esc(t('nav.sources'))}</a></li>
    </ol></div>`;
}
document.addEventListener('click', e => {
  const b = e.target.closest('.ob-copy');
  if (b) navigator.clipboard?.writeText(b.dataset.copy).then(() => toast(t('top.copied')), () => toast(b.dataset.copy));
  const g = e.target.closest('[data-obgo]');
  if (g) { e.preventDefault(); go(g.dataset.obgo); }
});
// ---- Help: the user manual (docs/MANUAL*.md, built into the program) ----
// A small markdown renderer for exactly what the manual uses: headings,
// paragraphs, lists, tables, fenced code, images, links, **bold**, `code`
// and <a id> anchors. Everything is escaped first and only these tags are
// made, so nothing in the text can run or load anything else.
const GH = 'https://github.com/githubflyideas/traffic66/blob/main/';
let helpLang = null;  // a language picked on the page; else the UI language
const mdSlug = (s, seen) => {
  let b = s.toLowerCase().replace(/<[^>]*>/g, '').replace(/[^\p{L}\p{N}\s_-]/gu, '').trim().replace(/\s/g, '-'), k = b, n = 0;
  while (seen.has(k)) k = b + '-' + (++n);
  seen.add(k);
  return k;
};
function mdHref(u) {
  let m;
  if (u.startsWith('#')) return {href: u, cls: 'mdin'};
  if ((m = /^MANUAL(?:\.([a-z]{2}))?\.md(#.*)?$/.exec(u))) return {href: '#v=help', lang: m[1] || 'en'};
  if (/^https?:\/\//.test(u)) return {href: u, ext: true};
  if ((m = /^\.\.\/([\w.-]+\.md)$/.exec(u))) return {href: GH + m[1], ext: true};
  return null;
}
function mdInline(s) {
  // code spans first, kept aside so nothing inside them is formatted
  const codes = [];
  s = s.replace(/`([^`]+)`/g, (_, c) => { codes.push(c); return '\u0000' + (codes.length - 1) + '\u0000'; });
  s = esc(s.replace(/<\/?sub>/g, ''));
  s = s.replace(/!\[([^\]]*)\]\(images\/([\w.-]+\.png)\)/g, (_, alt, f) => `<img src="/api/manual/images/${f}" alt="${alt}">`);
  s = s.replace(/\[([^\]]+)\]\(([^)\s]+)\)/g, (all, txt, u) => {
    const h = mdHref(u.replace(/&amp;/g, '&'));
    if (!h) return txt;
    return `<a href="${esc(h.href)}"${h.cls ? ` class="${h.cls}"` : ''}${h.lang ? ` data-hlang="${h.lang}"` : ''}${h.ext ? ' target="_blank" rel="noopener"' : ''}>${txt}</a>`;
  });
  s = s.replace(/\*\*([^*]+)\*\*/g, '<b>$1</b>').replace(/(^|[\s(])\*([^*\s][^*]*)\*(?=[\s).,;:]|$)/g, '$1<i>$2</i>');
  return s.replace(/\u0000(\d+)\u0000/g, (_, i) => `<code>${esc(codes[+i])}</code>`);
}
function mdRender(md) {
  const lines = md.replace(/\r/g, '').split('\n'), out = [], toc = [], seen = new Set();
  let i = 0, para = [];
  const flush = () => { if (para.length) { out.push(`<p>${mdInline(para.join(' '))}</p>`); para = []; } };
  while (i < lines.length) {
    const l = lines[i];
    let m;
    if (/^```/.test(l)) {
      flush();
      const code = [];
      for (i++; i < lines.length && !/^```/.test(lines[i]); i++) code.push(lines[i]);
      i++;
      out.push(`<div class="mdcode"><button class="mdcopy" type="button">${esc(t('ob.copy'))}</button><pre tabindex="0"><code>${esc(code.join('\n'))}</code></pre></div>`);
      continue;
    }
    if ((m = /^<a id="([\w-]+)"><\/a>$/.exec(l.trim()))) { flush(); seen.add(m[1]); out.push(`<span class="mdanchor" id="h-${esc(m[1])}"></span>`); i++; continue; }
    if (/^<\/?div[^>]*>$/.test(l.trim())) { i++; continue; }
    if ((m = /^(#{1,4}) (.*)$/.exec(l))) {
      flush();
      const n = m[1].length, id = mdSlug(m[2], seen);
      if (n === 2) toc.push({id, text: m[2]});
      out.push(`<h${n} id="h-${esc(id)}">${mdInline(m[2])}</h${n}>`);
      i++; continue;
    }
    if (/^\|.*\|\s*$/.test(l) && /^\|[\s:|-]+\|\s*$/.test(lines[i + 1] || '')) {
      flush();
      const cells = r => r.trim().replace(/^\||\|$/g, '').split('|').map(c => c.trim());
      const head = cells(l);
      let html = `<div class="mdtable"><table><tr>${head.map(c => `<th>${c.trim() ? mdInline(c) : '<span class="vh">—</span>'}</th>`).join('')}</tr>`;
      for (i += 2; i < lines.length && /^\|.*\|\s*$/.test(lines[i]); i++) html += `<tr>${cells(lines[i]).map(c => `<td>${mdInline(c)}</td>`).join('')}</tr>`;
      out.push(html + '</table></div>');
      continue;
    }
    if ((m = /^\s*([-*]|\d+\.) (.*)$/.exec(l))) {
      flush();
      const ol = /\d/.test(m[1]), items = [];
      while (i < lines.length && (m = /^\s*([-*]|\d+\.) (.*)$/.exec(lines[i]))) {
        let it = m[2];
        for (i++; i < lines.length && /^\s{2,}\S/.test(lines[i]) && !/^\s*([-*]|\d+\.) /.test(lines[i]); i++) it += ' ' + lines[i].trim();
        items.push(`<li>${mdInline(it)}</li>`);
      }
      out.push(`<${ol ? 'ol' : 'ul'}>${items.join('')}</${ol ? 'ol' : 'ul'}>`);
      continue;
    }
    if (!l.trim()) { flush(); i++; continue; }
    para.push(l.trim());
    i++;
  }
  flush();
  return {html: out.join('\n'), toc};
}
views.help = async (el) => {
  if (whiteHidden()) { go('overview'); return; }
  const lang = helpLang || LANG;
  const res = await fetch('/api/manual?lang=' + encodeURIComponent(lang));
  if (!res.ok) throw new Error('manual: ' + res.status);
  const {html, toc} = mdRender(await res.text());
  const rtl = ['ar', 'ur'].includes(lang);
  el.innerHTML = `<div class="help">
    <nav class="helptoc" aria-label="${esc(t('nav.help'))}">${toc.map(h => `<a href="#h-${esc(h.id)}" class="mdin">${mdInline(h.text)}</a>`).join('')}</nav>
    <article class="manual panel"${rtl ? ' dir="rtl"' : ''}>${html}</article></div>`;
  el.querySelectorAll('.mdcopy').forEach(b => b.onclick = () => {
    const txt = b.nextElementSibling.textContent;
    navigator.clipboard?.writeText(txt).then(() => toast(t('top.copied')), () => toast(txt.slice(0, 80)));
  });
  el.querySelectorAll('a.mdin').forEach(a => a.onclick = e => {
    e.preventDefault();
    const id = a.getAttribute('href').slice(1), tg = document.getElementById(id.startsWith('h-') ? id : 'h-' + id);
    tg?.scrollIntoView({block: 'start'});
  });
  el.querySelectorAll('a[data-hlang]').forEach(a => a.onclick = e => { e.preventDefault(); helpLang = a.dataset.hlang; render(); window.scrollTo(0, 0); });
};
views.overview = async (el) => {
  // total, or only what came in or only what went out. Which way is read
  // off the interface charted above, the same way that chart reads it: in
  // through it is inbound, out through it outbound. Telling it by address
  // instead (outside to inside) left the chart empty wherever the served
  // addresses are public and not listed as your networks, or private at
  // both ends: by address all of that is transit or internal. Without an
  // interface, the address is all there is to go by.
  const od = ['inbound', 'outbound'].includes(state.od) ? state.od : '';
  const cmp = paid() && ['week', 'avg4'].includes(state.cmp) ? state.cmp : '';
  const [d, ifs, fd] = await Promise.all([api('overview', cmp ? {base: cmp} : {}), inSB() ? null : loadIfaces(), api('findings', {limit: 3}).catch(() => null)]);
  // the interface chart: the interface picked at the top, else the default, else the busiest
  const ifl = ifs?.ifaces || [], ikey = f => f.exporter + '/' + f.ifindex;
  const ifk = state.ifv && state.ifv !== 'all' ? state.ifv : (ifs?.default || ((ifl.find(f => !f.peer) || ifl[0]) ? ikey(ifl.find(f => !f.peer) || ifl[0]) : ''));
  const ifSel = ifl.find(f => ikey(f) === ifk);
  const viaIf = ifk && !inSB();
  const [dirSeries] = await Promise.all([
    od ? api('series', {by: 'app', measure: 'wire', top: 8, dup: 1}, [...state.f, viaIf ? {f: od === 'inbound' ? 'iface_in' : 'iface_out', v: ifk, neg: false} : {f: 'bytes', v: od === 'inbound' ? 'in' : 'out', neg: false}]).catch(() => null) : null]);
  const tot = d.totals, base = d.base_totals, basis = d.basis;
  // a baseline that was nearly idle gives figures like +57,695%: more than
  // ten times the baseline reads ">10×", and a baseline under 1 kB is no
  // baseline at all (as in the terminal UI)
  const change = basis && base.wire >= 1000 ? (tot.wire - base.wire) / base.wire : null;
  const changeTxt = change == null ? '' : change > 9 ? '>10×' : fmtPct(change, 0);
  // accuracy: worst interface deviation relative to its statistical error
  let acc = {n: '—', d: t('kpi.no_counters'), kind: null};
  const withCtr = (ifs?.ifaces || []).filter(f => f.has_counters);
  if (withCtr.length) {
    // a direction with counters but no flows at all is an export that is
    // not happening, not a deviation: it is left out of the worst figure
    let worst = 0, bad = false, any = false;
    withCtr.forEach(f => { const dv = ifDev(f); if (dv == null) return; any = true; worst = Math.max(worst, dv); if (dv > Math.max(0.02, 2 * f.stat_err)) bad = true; });
    acc = any ? {n: nf(worst * 100, 1) + '<small>%</small>', d: bad ? t('kpi.check') : t('kpi.trust'), kind: bad ? 'warn' : 'ok'} : {n: '—', d: t('kpi.no_flow'), kind: null};
  }
  const peakTxt = d.peak_at ? t('kpi.peak', {v: fmtBps(d.peak_bps), t: fmtTime(d.peak_at, spanMs())}) : '';
  const series = (od ? dirSeries : d.series) || {times: [], names: [], values: []};
  const areas = series.names.map((n, i) => ({name: appLabel(n), color: color(i, n), data: series.values[i]}));
  const lines = !od && d.baseline && basis ? [{name: baseText(d, 'line'), color: 'var(--base)', dash: true, keep: true, data: d.baseline}] : [];
  const dirParts = (d.dir || []).map((p, i) => ({n: t('dir.' + p.key), v: p.wire, c: color(i), val: DIRS[p.key]}));
  const protoParts = (d.proto || []).map((p, i) => ({n: p.key === '__other__' ? t('other') : proto(+p.key), v: p.wire, c: color(i, p.key), val: p.key === '__other__' ? null : p.key}));
  const cl = d.top_clients || [], cmax = Math.max(1, ...cl.map(r => r.wire));
  const sv = d.top_services || [], smax = Math.max(1, ...sv.map(r => r.wire));
  el.innerHTML = `<div class="grid">
    ${onboardGuide(tot)}
    <div class="panel c12"><div class="kpis">
      ${inSB() ? `<div class="kpi"><div class="lab">${t('sb.avg')}</div><div class="n">${fmtBps(tot.wire * 8 / (spanMs() / 1000))}</div><div class="d muted">&nbsp;</div></div>`
        : `<div class="kpi"><div class="lab">${t('kpi.now')}</div><div class="n">${fmtBps(d.now_bps)}</div><div class="d ${change > 0.1 ? 'up' : 'muted'}">${change == null ? '&nbsp;' : esc(baseText(d, 'kpi').split('{p}').join(changeTxt))}</div></div>`}
      <div class="kpi"><div class="lab">${t('kpi.total', {r: rangeLabel()})}</div><div class="n">${fmtBytes(tot.wire)}</div><div class="d muted">${esc(peakTxt)}</div></div>
      <div class="kpi"><div class="lab">${t('kpi.hosts')}</div><div class="n">${nf(tot.hosts)}</div><div class="d muted">&nbsp;</div></div>
      <div class="kpi"><div class="lab">${t('kpi.peers')}</div><div class="n">${tot.peers_at_least ? '≥ ' : ''}${nf(tot.peers)}</div><div class="d muted">${esc(t('kpi.countries', {n: nf(tot.countries)}))}</div></div>
      <div class="kpi"><div class="lab">${t('kpi.accuracy')}</div><div class="n">${acc.n}</div><div class="d">${acc.kind ? status(acc.kind, acc.d) : `<span class="muted">${esc(acc.d)}</span>`}</div></div>
    </div></div>
    <div class="panel c12"><div class="ph"><h2>${t({'': 'ov.bw_all', inbound: 'ov.bw_in', outbound: 'ov.bw_out'}[od])}</h2><span class="sub">${od && viaIf ? esc(ifSel ? ifName(ifSel) : ifk) : lines.length ? esc(baseText(d, 'sub')) : ''}</span>
      ${!od && spanMs() <= 7 * 864e5 + 36e5 ? `<div class="seg" role="group" style="margin-inline-start:auto" aria-label="${esc(t('ov.cmp'))}">${[['', 'ov.cmp_auto'], ['week', 'ov.cmp_week'], ['avg4', 'ov.cmp_avg4']].map(([k, l]) => `<button data-cmp="${k}" aria-pressed="${cmp === k}" ${k && !paid() ? `disabled title="${esc(t('pay.note'))}"` : ''}>${t(l)}</button>`).join('')}</div>` : ''}
      <div class="seg" role="group" style="${!od && spanMs() <= 7 * 864e5 + 36e5 ? '' : 'margin-inline-start:auto'}">${[['', 'ov.dir_total'], ['inbound', 'if.in'], ['outbound', 'if.out']].map(([k, l]) => `<button data-od="${k}" aria-pressed="${od === k}">${t(l)}</button>`).join('')}</div></div>
      <div class="chart" id="chStack" style="height:250px" aria-label="${esc(t('ov.bw_title'))}"></div>
      <div class="legend">${areas.map((a, i) => `<span><i style="background:${a.color}"></i>${series.names[i] === '__other__' ? esc(a.name) : V('app', series.names[i], a.name)}</span>`).join('')}${lines.length ? `<span><i class="dash"></i>${esc(lines[0].name)}</span>` : ''}</div></div>
    ${panel('c6', t('ov.dir'), '', '<div class="donut" id="dDir"></div>')}
    ${panel('c6', t('ov.proto'), '', '<div class="donut" id="dProto"></div>')}
    ${panel('c6', t('ov.top_clients'), t('ov.top_clients_sub'), `<table><tr><th><span class="vh">#</span></th><th>${t('col.client')}</th><th class="num">${t('col.traffic')}</th><th style="width:34%">${t('col.share')}</th></tr>
      ${cl.map((r, i) => `<tr><td class="rank">${i + 1}</td><td>${ipCell(r.key)}</td><td class="num">${fmtBytes(r.wire)}</td><td>${bar(r.wire, cmax)}</td></tr>`).join('') || `<tr><td colspan="4" class="empty">${emptyText()}</td></tr>`}</table>`)}
    ${panel('c6', t('ov.top_services'), t('ov.top_services_sub'), `<table><tr><th><span class="vh">#</span></th><th>${t('col.server')}</th><th>${t('col.service')}</th><th class="num">${t('col.traffic')}</th><th style="width:24%">${t('col.share')}</th></tr>
      ${sv.map((r, i) => `<tr><td class="rank">${i + 1}</td><td>${ipCell(r.key)}</td><td class="nw">${V('port', r.key2, portLab(r.key2))} <span class="muted">${esc(r.extra)}</span></td><td class="num">${fmtBytes(r.wire)}</td><td>${bar(r.wire, smax)}</td></tr>`).join('') || `<tr><td colspan="5" class="empty">${emptyText()}</td></tr>`}</table>`)}
    ${fd ? findingsPanel(fd) : ''}
    ${offlineMode || inSB() ? '' : panel('c12', t('self.title'), '', '<div class="self" id="self"></div>')}
  </div>`;
  fillSelf();
  const dirWord = od && t(od === 'inbound' ? 'if.in' : 'if.out');
  tsChart($('#chStack'), {times: series.times, areas, lines, settledTo: series.settled_to, dataFrom: series.data_from,
    empty: od && viaIf ? esc(t('ov.dir_empty', {if: ifSel ? ifName(ifSel) : ifk, d: /^[a-z]/i.test(dirWord) ? dirWord.toLocaleLowerCase(LANG) : dirWord})) : ''});
  el.querySelectorAll('[data-od]').forEach(b => b.onclick = () => { state.od = b.dataset.od; render(); });
  el.querySelectorAll('[data-cmp]').forEach(b => b.onclick = () => { state.cmp = b.dataset.cmp; render(); });
  bindFindings(el);
  donut($('#dDir'), dirParts, 'dir');
  donut($('#dProto'), protoParts, 'proto');
};


// ------------------------------------------------------------ findings
// What the detection rules found, as sentences a person can act on.
const SEV = {3: 'high', 2: 'medium', 1: 'low'};
// t() with values that are HTML (buttons for addresses): the text is escaped
// first, then the placeholders are filled.
function tHtml(k, p) {
  let s = esc(t(k));
  for (const [a, b] of Object.entries(p || {})) s = s.split('{' + a + '}').join(b);
  // keep punctuation next to a value on the same line: "203.0.113.200," must
  // not break before the comma
  const B = '<button[^>]*>(?:[^<]|<span[^>]*>[^<]*</span>)*</button>';
  return s.replace(new RegExp(`((?:[(（「“«])*${B}(?:[,，、。.:;)）」”»])+|(?:[(（「“«])+${B})`, 'g'), '<span class="nw">$1</span>');
}
function fmtSpan(f) {
  const a = Date.parse(f.first), b = Date.parse(f.last), min = Math.max(1, Math.round((b - a) / 60000));
  const day = new Date(a).toDateString() !== new Date().toDateString();
  const tf = new Intl.DateTimeFormat(LANG, day ? {month: 'numeric', day: 'numeric', hour: '2-digit', minute: '2-digit'} : {hour: '2-digit', minute: '2-digit'});
  const tt = new Intl.DateTimeFormat(LANG, {hour: '2-digit', minute: '2-digit'});
  const dur = min < 60 ? t('fd.min', {n: nf(min)}) : t('fd.hm', {h: nf(Math.floor(min / 60)), m: nf(min % 60)});
  return `${tf.format(new Date(a))}–${tt.format(new Date(b))} · ${dur}`;
}
const portV = p => p && p !== 'icmp' ? V('port', p, p) : esc(p === 'icmp' ? 'ICMP' : p || '');
function findingText(f) {
  const e = f.ev || {}, src = ipCell(f.src), dst = ipCell(f.dst), port = portV(f.port);
  switch (f.kind) {
    case 'scan': return tHtml('fd.k.scan', {src, port, n: nf(e.targets)});
    case 'portscan': return tHtml('fd.k.portscan', {src, dst, n: nf(e.ports)});
    case 'brute': return tHtml('fd.k.brute', {src, dst, port});
    case 'lateral': return tHtml('fd.k.lateral', {src, port, n: nf(e.hosts)});
    case 'exfil': return tHtml('fd.k.exfil', {src, dst, bytes: esc(fmtBytes(e.up))});
    case 'flood': return tHtml('fd.k.flood', {dst, port, pps: esc(nf(e.pps))});
    case 'threat': return tHtml(e.dir === 2 ? 'fd.k.threat_in' : 'fd.k.threat_out', {src, dst, list: esc(f.port)});
    case 'geo': return tHtml(e.dir === 2 ? 'fd.k.geo_in' : 'fd.k.geo_out', {src, dst, cc: esc(country(f.port))});
    case 'fastscan': return tHtml('fd.k.fastscan', {src, n: nf(e.targets), p: nf(e.ports)});
    case 'beacon': return tHtml('fd.k.beacon', {src, dst, s: nf(Math.round(e.period_s || 0)), n: nf(e.checkins)});
    case 'chain': return tHtml('fd.k.chain', {b: ipCell(e.via), n: nf(e.onward), port});
    case 'volume': {
      // a product line is named; one address is a button like any other
      const who = e.product ? esc(e.product) : ipCell(f.src), dir = e.dir === 'in' || e.dir === 'out' ? ` ${esc(t('fd.e.vol_' + e.dir))}` : '';
      return tHtml('fd.k.volume_' + f.port, {who: who + dir, limit: esc(fmtBps(e.limit || 0)), peak: esc(fmtBps(e.peak || 0)),
        low: esc(fmtBps(Math.max(0, (e.limit || 0) - (e.short || 0)))), pct: esc(nf(Math.round(f.port === 'surge' ? e.rise : e.fall)))});
    }
    case 'volume_ok': return tHtml('fd.k.volume_ok', {who: e.product ? esc(e.product) : ipCell(f.src)});
    case 'llm': return tHtml('fd.k.llm', {src, org: esc(e.org || ''), bytes: esc(fmtBytes(e.bytes))});
  }
  return esc(f.kind);
}
// The numbers behind a finding, and how the data was sampled.
function findingEvidence(f) {
  const e = f.ev || {}, parts = [];
  const list = xs => (xs || []).slice(0, 4).map(x => f.kind === 'portscan' ? esc(x) : ipCell(x)).join(', ') + ((xs || []).length > 4 ? ' …' : '');
  switch (f.kind) {
    case 'scan': case 'portscan':
      parts.push(esc(t('fd.e.pkts', {n: nf(e.pkts)})), esc(t('fd.e.avg', {n: nf(e.avg)})));
      if ((e.examples || []).length) parts.push(tHtml('fd.e.examples', {list: list(e.examples)}));
      break;
    case 'brute': parts.push(esc(t('fd.e.conns', {n: nf(e.conns)})), esc(t('fd.e.pkts', {n: nf(e.pkts)})), esc(t('fd.e.avg', {n: nf(e.avg)}))); break;
    case 'lateral': parts.push(tHtml('fd.e.targets', {list: list(e.targets)}), esc(t('fd.e.bytes', {n: fmtBytes(e.bytes)}))); break;
    case 'exfil': parts.push(esc(t('fd.e.down', {n: fmtBytes(e.down)}))); if (e.cc || e.org) parts.push(esc([e.cc ? country(e.cc) : '', e.org].filter(Boolean).join(', '))); break;
    case 'flood': parts.push(esc(t('fd.e.sources', {n: nf(e.sources)})), esc(t('fd.e.avg', {n: nf(e.avg)})), esc(t('fd.e.usual', {n: nf(e.usual)}))); break;
    case 'threat': parts.push(esc(t('fd.e.up', {n: fmtBytes(e.up)})), esc(t('fd.e.down', {n: fmtBytes(e.down)}))); break;
    case 'geo': parts.push(esc(t('fd.e.up', {n: fmtBytes(e.up)})), esc(t('fd.e.down', {n: fmtBytes(e.down)}))); if (e.org) parts.push(esc(e.org)); break;
    case 'fastscan':
      parts.push(esc(t('fd.e.pkts', {n: nf(e.pkts)})), esc(t('fd.e.avg', {n: nf(e.avg)})));
      if ((e.examples || []).length) parts.push(tHtml('fd.e.examples', {list: list(e.examples)}));
      break;
    case 'beacon': parts.push(esc(t('fd.e.jitter', {n: nf((e.jitter || 0) * 100, 1)})), esc(t('fd.e.bytes', {n: fmtBytes(e.bytes)}))); if (e.org) parts.push(esc(e.org)); break;
    case 'chain':
      parts.push(tHtml('fd.e.reached_by', {list: list(e.from)}), tHtml('fd.e.targets', {list: list(e.to)}));
      parts.push(esc(t('fd.e.hops', {a: e.in_port, b: e.out_port})));
      break;
    case 'llm': parts.push(esc(t('fd.e.up', {n: fmtBytes(e.bytes)})), esc(t('fd.e.minutes', {n: nf(e.minutes)}))); break;
    case 'volume': {
      parts.push(esc(t('fd.e.vol_for', {n: nf(e.for)})));
      if (e.base) parts.push(esc(t('fd.e.vol_base', {n: fmtBps(e.base)})));
      if (e.vips_n > 1) parts.push(esc(t('fd.e.vol_vips', {n: nf(e.vips_n)})));
      // who the traffic was with: those that grew (ceiling, surge) or fell (floor, drop)
      const up = f.port === 'max' || f.port === 'surge', sg = up ? '+' : '−';
      const mv = x => `${sg}${esc(fmtBps(Math.abs(up ? x.now - x.was : x.was - x.now)))}`;
      if ((e.peers || []).length) parts.push(tHtml(up ? 'fd.e.vol_peers_up' : 'fd.e.vol_peers_down', {list: e.peers.map(x => `${ipCell(x.key)}${x.cc ? ' ' + esc(country(x.cc)) : ''} ${mv(x)}`).join(', ')}));
      if ((e.ports || []).length) parts.push(tHtml(up ? 'fd.e.vol_ports_up' : 'fd.e.vol_ports_down', {list: e.ports.map(x => `${portV(x.key)} ${mv(x)}`).join(', ')}));
      return parts.join(' · ');
    }
    case 'volume_ok': {
      const fmt = new Intl.DateTimeFormat(LANG, {month: 'numeric', day: 'numeric', hour: '2-digit', minute: '2-digit'}), m = Math.max(1, Math.round(e.mins || 0));
      parts.push(esc(t('fd.e.vol_since', {t: fmt.format(new Date(e.since))})));
      parts.push(esc(t('fd.e.vol_dur', {d: m < 60 ? t('fd.min', {n: nf(m)}) : t('fd.hm', {h: nf(Math.floor(m / 60)), m: nf(m % 60)})})));
      if (e.peak) parts.push(esc(t('fd.e.vol_peak', {n: fmtBps(e.peak)})));
      else if (e.short) parts.push(esc(t('fd.e.vol_low', {n: fmtBps(Math.max(0, (e.limit || 0) - e.short))})));
      else if (e.fall) parts.push(esc(t('fd.e.vol_fall', {n: nf(Math.round(e.fall))})));
      return parts.join(' · ');
    }
  }
  parts.push(esc(e.sampling > 1 ? t('fd.e.sampling', {n: nf(e.sampling)}) : t('fd.e.unsampled')));
  return parts.join(' · ');
}
function findingRows(list, actions, here) {
  return list.map(f => {
    const open = f.status === 'open', who = (f.kind === 'volume' || f.kind === 'volume_ok') ? (f.ev?.product ? '' : f.src) : f.src || f.dst;
    const acts = !actions ? '' : `<td class="acts">${who && who !== here ? `<button class="btn" data-fd-view="${esc(who)}">${t('fd.view')}</button>` : ''}${open
      ? `<button class="btn" data-fd-set="done" data-id="${f.id}">${t('fd.done')}</button><button class="btn" data-fd-set="false" data-id="${f.id}" title="${esc(t('fd.false_tip'))}">${t('fd.false')}</button>`
      : `<button class="btn" data-fd-set="open" data-id="${f.id}">${t('fd.reopen')}</button>`}</td>`;
    return `<tr class="${open ? '' : 'closed'}"><td><span class="sev s${f.sev}">${t('sev.' + SEV[f.sev])}</span></td>
      <td><div class="kind">${t('fd.kind.' + f.kind)}${open ? '' : `<span class="stl">${t('fd.st_' + f.status)}</span>`}</div><div class="what">${findingText(f)}</div><div class="ev">${findingEvidence(f)}</div></td>
      <td class="when">${esc(fmtSpan(f))}</td>${acts}</tr>`;
  }).join('');
}
function findingCounts(d) {
  const o = d.open || {};
  return ['high', 'medium', 'low'].map(k => `<span class="cnt"><span class="sev s${{high: 3, medium: 2, low: 1}[k]}">${t('sev.' + k)}</span><b>${nf(o[k] || 0)}</b></span>`).join('');
}
// The overview's panel: open findings first, or a line saying there are none.
function findingsPanel(d) {
  const fs = d.findings || [], o = d.open || {}, n = (o.high || 0) + (o.medium || 0) + (o.low || 0);
  const body = fs.length
    ? `<table class="fd">${findingRows(fs, false)}</table>${n > fs.length ? `<p class="fdnote"><button class="btn" data-go="findings">${t('ov.findings_all', {n: nf(n)})}</button></p>` : ''}`
    : `<div style="padding:4px 0">${status('ok', t('fd.none_open'))}</div>`;
  return `<div class="panel c12"><div class="ph"><h2>${t('nav.findings')}</h2><div class="fdhead" style="margin-inline-start:auto">${findingCounts(d)}</div></div>${body}</div>`;
}
function bindFindings(el) {
  el.querySelectorAll('[data-go]').forEach(b => b.onclick = () => go(b.dataset.go));
  el.querySelectorAll('[data-fd-view]').forEach(b => b.onclick = () => showDetail('ip', b.dataset.fdView));
  el.querySelectorAll('[data-fd-set]').forEach(b => b.onclick = async () => {
    const res = await fetch('/api/findings' + (inSB() ? '?ds=sb' : ''), {method: 'POST', headers: {'Content-Type': 'application/json'}, body: JSON.stringify({ids: [+b.dataset.id], status: b.dataset.fdSet})});
    if (!res.ok) { const j = await res.json().catch(() => ({})); toast(failText(res, j)); return; }
    loadStatus(); render();
  });
}
views.findings = async (el) => {
  if (!paid()) return paidPage(el, 'findings');
  const all = state.fd === 'all';
  const d = await api('findings', {status: all ? 'all' : 'open'});
  const fs = d.findings || [], det = d.detector || {};
  const learning = det.learning_until && !det.learning_until.startsWith('0001') ? Date.parse(det.learning_until) : 0;
  el.innerHTML = `<div class="grid"><div class="panel c12">
    <div class="ph"><div class="fdhead">${findingCounts(d)}</div>
      <div class="tools" style="margin-inline-start:auto;display:flex;gap:12px;align-items:center">${det.last_run && !det.last_run.startsWith('0001') ? `<span class="muted" style="font-size:var(--fs-4)">${esc(t('fd.last_run', {t: ago(Date.parse(det.last_run))}))}</span>` : ''}
      <div class="seg" role="group"><button data-fd="open" aria-pressed="${!all}">${t('fd.open')}</button><button data-fd="all" aria-pressed="${all}">${t('fd.all')}</button></div></div></div>
    ${learning > Date.now() ? `<div class="verdict warn" style="margin:0 0 10px">${esc(t('fd.learning', {t: new Intl.DateTimeFormat(LANG, {dateStyle: 'medium', timeStyle: 'short'}).format(new Date(learning))}))}</div>` : ''}
    ${fs.length ? `<table class="fd">${findingRows(fs, true)}</table>` : `<div class="empty">${all ? t('fd.none') : status('ok', t('fd.none_open'))}</div>`}
    <p class="fdnote">${esc(t('fd.note'))}</p></div></div>`;
  el.querySelectorAll('[data-fd]').forEach(b => b.onclick = () => { state.fd = b.dataset.fd; render(); });
  bindFindings(el);
};


// The syslog feed: the findings above, sent on to the customer's SIEM as
// they are made. Registered installations send; the others see the
// settings greyed out and why. Only an administrator changes them.
async function syslogPanel(el) {
  const d = await fetch('/api/syslog').then(r => r.json()).catch(() => null);
  if (!d || !d.available) { el.remove(); return; }
  const c = d.config || {}, st = d.stats || {}, can = d.admin && d.registered;
  const dis = can ? '' : ' disabled';
  const opt = (v, cur, lab) => `<option value="${v}"${v === cur ? ' selected' : ''}>${esc(lab)}</option>`;
  const fmtLab = {cef: 'CEF', leef: 'LEEF', json: 'JSON', text: t('sl.fmt_text')};
  const when = x => x && !x.startsWith('0001') ? ago(Date.parse(x)) : '';
  el.innerHTML = `<div class="ph"><h2>${esc(t('sl.title'))}</h2><span class="sub">${esc(t('sl.sub'))}</span>
      ${d.registered ? `<span class="slstate ${c.enabled ? 'on' : ''}">${esc(t(c.enabled ? 'sl.on' : 'sl.off'))}</span>` : ''}</div>
    ${d.registered ? '' : `<div class="verdict warn" style="margin:0 0 12px">${esc(t('sl.locked'))}</div>`}
    <div class="slform">
      <label class="slchk"><input type="checkbox" id="slOn"${c.enabled ? ' checked' : ''}${dis}> ${esc(t('sl.enabled'))}</label>
      <div class="afield"><label for="slAddr">${esc(t('sl.address'))}</label><input id="slAddr" value="${esc(c.address || '')}" placeholder="10.0.0.5:514" maxlength="255"${dis}></div>
      <div class="afield"><label for="slNet">${esc(t('sl.network'))}</label><select id="slNet"${dis}>${['udp', 'tcp', 'tls'].map(v => opt(v, c.network || 'udp', v.toUpperCase())).join('')}</select></div>
      <div class="afield"><label for="slFmt">${esc(t('sl.format'))}</label><select id="slFmt"${dis}>${(d.formats || ['cef']).map(v => opt(v, c.format || 'cef', fmtLab[v] || v)).join('')}</select></div>
      <div class="afield"><label for="slSev">${esc(t('sl.min_sev'))}</label><select id="slSev"${dis}>${[1, 2, 3].map(v => opt(String(v), String(c.min_sev || 1), t('sev.' + SEV[v]))).join('')}</select></div>
      <div class="afield slwide"><label for="slBase">${esc(t('sl.base_url'))}</label><input id="slBase" value="${esc(c.base_url || '')}" placeholder="https://flows.example.com" maxlength="255"${dis}></div>
      <label class="slchk slwide"><input type="checkbox" id="slAscii"${c.ascii ? ' checked' : ''}${dis}> ${esc(t('sl.ascii'))}</label>
    </div>
    ${can ? `<div class="afbtns" style="justify-content:flex-start"><button class="btn primary" id="slSave">${esc(t('sl.save'))}</button><button class="btn" id="slTest">${esc(t('sl.test'))}</button><span id="slMsg" class="slmsg" role="status"></span></div>` : ''}
    ${d.registered ? `<p class="slstats">${esc(t('sl.stats', {s: nf(st.sent || 0), f: nf(st.failed || 0), d: nf(st.dropped || 0)}))}${st.last_sent && when(st.last_sent) ? ' · ' + esc(t('sl.last_sent', {t: when(st.last_sent)})) : ''}
      ${st.last_error ? `<br><span class="slerr">${esc(t('sl.last_err', {t: when(st.last_error_at), e: st.last_error}))}</span>` : ''}</p>` : ''}`;
  if (!can) return;
  const msg = (ok, text) => { const m = $('#slMsg'); m.className = 'slmsg ' + (ok ? 'ok' : 'bad'); m.textContent = text; };
  const body = () => ({enabled: $('#slOn').checked, address: $('#slAddr').value.trim(), network: $('#slNet').value, format: $('#slFmt').value,
    min_sev: +$('#slSev').value, base_url: $('#slBase').value.trim(), ascii: $('#slAscii').checked});
  const post = async (path, b) => {
    const r = await fetch('/api/syslog' + path, {method: 'POST', headers: {'Content-Type': 'application/json'}, body: b ? JSON.stringify(b) : undefined});
    const j = await r.json().catch(() => ({}));
    return r.ok ? null : j.code === 'not_registered' ? t('sl.locked') : (failText(r, j));
  };
  $('#slSave').onclick = async () => {
    const err = await post('', body());
    if (err) { msg(false, err); return; }
    await syslogPanel(el); msg(true, t('sl.saved'));
  };
  // a test sends with what is saved: save first, so what is on screen is
  // what is tried
  $('#slTest').onclick = async () => {
    const err = await post('', body()) || await post('/test');
    await syslogPanel(el);
    msg(!err, err || t('sl.test_ok'));
  };
}


// Notifications: an e-mail or a chat message when something needs a
// person. Only an administrator sees it; the password and the webhook
// address are never shown again, and an empty field keeps them.
async function notifyPanel(el) {
  const d = await fetch('/api/notify').then(r => r.ok ? r.json() : null).catch(() => null);
  if (!d || !d.available) { el.remove(); return; }
  const c = d.config || {}, m = c.email || {}, h = c.webhook || {}, r = c.report || {}, st = d.stats || {}, rs = d.report || {};
  const dis = d.registered ? '' : ' disabled';
  const opt = (v, cur, lab) => `<option value="${esc(v)}"${String(v) === String(cur) ? ' selected' : ''}>${esc(lab)}</option>`;
  const when = x => x && !x.startsWith('0001') ? ago(Date.parse(x)) : '';
  const fmtLab = {json: 'JSON', slack: 'Slack / Mattermost / Google Chat', telegram: 'Telegram', wecom: 'WeCom / DingTalk', feishu: 'Feishu / Lark'};
  const secLab = {starttls: 'STARTTLS', tls: 'TLS', none: t('nt.sec_none')};
  const fld = (id, lab, input, wide) => `<div class="afield${wide ? ' slwide' : ''}"><label for="${id}">${esc(lab)}</label>${input}</div>`;
  el.innerHTML = `<div class="ph"><h2>${esc(t('nt.title'))}</h2><span class="sub">${esc(t('nt.sub'))}</span>
      ${d.registered ? `<span class="slstate ${c.enabled ? 'on' : ''}">${esc(t(c.enabled ? 'sl.on' : 'sl.off'))}</span>` : ''}</div>
    ${d.registered ? '' : `<div class="verdict warn" style="margin:0 0 12px">${esc(t('nt.locked'))}</div>`}
    <div class="slform">
      <label class="slchk"><input type="checkbox" id="ntOn"${c.enabled ? ' checked' : ''}${dis}> ${esc(t('nt.enabled'))}</label>
      ${fld('ntSev', t('nt.min_sev'), `<select id="ntSev"${dis}>${opt(0, c.min_sev, t('nt.no_findings'))}${[1, 2, 3].map(v => opt(v, c.min_sev, t('sev.' + SEV[v]))).join('')}</select>`)}
      ${fld('ntQuiet', t('nt.quiet'), `<input id="ntQuiet" type="number" min="0" max="10080" value="${+c.quiet_min || 0}"${dis}>`, true)}
      ${fld('ntBase', t('sl.base_url'), `<input id="ntBase" value="${esc(c.base_url || '')}" placeholder="https://flows.example.com" maxlength="255"${dis}>`, true)}
    </div>
    <h3 class="blh3">${esc(t('nt.email'))}</h3>
    <div class="slform">
      <label class="slchk"><input type="checkbox" id="ntMail"${m.enabled ? ' checked' : ''}${dis}> ${esc(t('nt.email_on'))}</label>
      ${fld('ntHost', t('nt.host'), `<input id="ntHost" value="${esc(m.host || '')}" placeholder="smtp.example.com" maxlength="255" autocomplete="off"${dis}>`)}
      ${fld('ntSec', t('nt.security'), `<select id="ntSec"${dis}>${(d.securities || []).map(v => opt(v, m.security || 'starttls', secLab[v] || v)).join('')}</select>`)}
      ${fld('ntPort', t('nt.port'), `<input id="ntPort" type="number" min="1" max="65535" value="${+m.port || ''}"${dis}>`)}
      ${fld('ntFrom', t('nt.from'), `<input id="ntFrom" value="${esc(m.from || '')}" placeholder="traffic66 &lt;noc@example.com&gt;" maxlength="255"${dis}>`)}
      ${fld('ntUser', t('nt.user'), `<input id="ntUser" value="${esc(m.user || '')}" maxlength="255" autocomplete="off"${dis}>`)}
      ${fld('ntPass', t('nt.password'), `<input id="ntPass" type="password" autocomplete="new-password" placeholder="${esc(d.password_set ? t('nt.kept') : '')}"${dis}>`)}
      ${fld('ntTo', t('nt.to'), `<input id="ntTo" value="${esc(m.to || '')}" placeholder="noc@example.com, oncall@example.com" maxlength="4000"${dis}>`, true)}
    </div>
    <h3 class="blh3">${esc(t('nt.webhook'))}</h3>
    <div class="slform">
      <label class="slchk"><input type="checkbox" id="ntHook"${h.enabled ? ' checked' : ''}${dis}> ${esc(t('nt.webhook_on'))}</label>
      ${fld('ntFmt', t('sl.format'), `<select id="ntFmt"${dis}>${(d.formats || []).map(v => opt(v, h.format || 'json', fmtLab[v] || v)).join('')}</select>`)}
      ${fld('ntURL', t('nt.url'), `<input id="ntURL" autocomplete="off" spellcheck="false" maxlength="2000" placeholder="${esc(d.url_set ? h.url + ' ' + t('nt.kept') : 'https://')}"${dis}>`, true)}
      ${fld('ntChat', t('nt.chat'), `<input id="ntChat" value="${esc(h.chat_id || '')}" maxlength="100"${dis}>`)}
    </div>
    <p class="muted" style="margin:0 0 10px;font-size:var(--fs-4)">${esc(t('nt.note'))}</p>
    <h3 class="blh3">${esc(t('nt.report'))}</h3>
    <div class="slform">
      <label class="slchk"><input type="checkbox" id="ntRep"${r.enabled ? ' checked' : ''}${dis}> ${esc(t('nt.report_on'))}</label>
      ${fld('ntPer', t('nt.period'), `<select id="ntPer"${dis}>${(d.periods || []).map(v => opt(v, r.period || 'week', t('nt.per_' + v))).join('')}</select>`)}
      ${fld('ntHour', t('nt.hour'), `<select id="ntHour"${dis}>${Array.from({length: 24}, (_, i) => opt(i, r.hour ?? 7, String(i).padStart(2, '0') + ':00')).join('')}</select>`)}
      ${fld('ntRepTo', t('nt.report_to'), `<input id="ntRepTo" value="${esc(r.to || '')}" placeholder="${esc(t('nt.report_to_ph'))}" maxlength="4000"${dis}>`, true)}
    </div>
    <p class="muted" style="margin:0 0 10px;font-size:var(--fs-4)">${esc(t('nt.report_note'))}${rs.last_sent && when(rs.last_sent) ? ' · ' + esc(t('sl.last_sent', {t: when(rs.last_sent)})) : ''}
      ${rs.last_error ? `<br><span class="slerr">${esc(t('sl.last_err', {t: when(rs.last_error_at), e: rs.last_error}))}</span>` : ''}</p>
    ${d.registered ? `<div class="afbtns" style="justify-content:flex-start"><button class="btn primary" id="ntSave">${esc(t('sl.save'))}</button><button class="btn" id="ntTest">${esc(t('sl.test'))}</button><button class="btn" id="ntRepNow">${esc(t('nt.report_now'))}</button><span id="ntMsg" class="slmsg" role="status"></span></div>
    <p class="slstats">${esc(t('nt.stats', {s: nf(st.sent || 0), f: nf(st.failed || 0), w: nf(st.waiting || 0)}))}${st.last_sent && when(st.last_sent) ? ' · ' + esc(t('sl.last_sent', {t: when(st.last_sent)})) : ''}
      ${st.last_error ? `<br><span class="slerr">${esc(t('sl.last_err', {t: when(st.last_error_at), e: st.last_error}))}</span>` : ''}</p>` : ''}`;
  const chat = () => { $('#ntChat').closest('.afield').hidden = $('#ntFmt').value !== 'telegram'; };
  chat();
  $('#ntFmt').onchange = chat;
  // a port nobody typed follows the security chosen
  $('#ntSec').onchange = () => { const p = $('#ntPort'); if (!p.value || ['25', '465', '587'].includes(p.value)) p.value = {starttls: 587, tls: 465, none: 25}[$('#ntSec').value]; };
  if (!d.registered) return;
  const msg = (ok, text) => { const x = $('#ntMsg'); x.className = 'slmsg ' + (ok ? 'ok' : 'bad'); x.textContent = text; };
  const body = () => ({enabled: $('#ntOn').checked, min_sev: +$('#ntSev').value, quiet_min: +$('#ntQuiet').value || 0, base_url: $('#ntBase').value.trim(),
    email: {enabled: $('#ntMail').checked, host: $('#ntHost').value.trim(), port: +$('#ntPort').value || 0, security: $('#ntSec').value,
      user: $('#ntUser').value.trim(), password: $('#ntPass').value, from: $('#ntFrom').value.trim(), to: $('#ntTo').value.trim()},
    webhook: {enabled: $('#ntHook').checked, format: $('#ntFmt').value, url: $('#ntURL').value.trim(), chat_id: $('#ntChat').value.trim()},
    report: {enabled: $('#ntRep').checked, period: $('#ntPer').value, hour: +$('#ntHour').value, to: $('#ntRepTo').value.trim()}});
  const post = async (path, b) => {
    const r = await fetch('/api/notify' + path, {method: 'POST', headers: {'Content-Type': 'application/json'}, body: b ? JSON.stringify(b) : undefined});
    const j = await r.json().catch(() => ({}));
    return r.ok ? null : j.code === 'not_registered' ? t('nt.locked') : failText(r, j);
  };
  $('#ntSave').onclick = async () => {
    const err = await post('', body());
    if (err) { msg(false, err); return; }
    await notifyPanel(el); msg(true, t('sl.saved'));
  };
  // the test sends with what is saved: save first, so what is on screen
  // is what is tried
  $('#ntTest').onclick = async () => {
    $('#ntTest').disabled = true;
    const err = await post('', body()) || await post('/test');
    await notifyPanel(el);
    msg(!err, err || t('sl.test_ok'));
  };
  $('#ntRepNow').onclick = async () => {
    $('#ntRepNow').disabled = true;
    const err = await post('', body()) || await post('/report');
    await notifyPanel(el);
    msg(!err, err || t('nt.report_sent'));
  };
}

// LDAP / AD sign-in: where people are checked and which groups let them
// in. Built only into registered releases (the panel goes when /api/ldap
// is not there); the local administrator alone changes it, and the test
// runs what is on screen, saved or not.
async function ldapPanel(el) {
  const d = await fetch('/api/ldap').then(r => r.ok ? r.json() : null).catch(() => null);
  if (!el.isConnected) return; // the page was drawn again meanwhile
  if (!d || !d.available) { el.remove(); return; }
  const q = sel => el.querySelector(sel);
  const c = d.config || {}, can = d.editable && d.registered, dis = can ? '' : ' disabled';
  const presets = d.presets || {};
  const guess = Object.keys(presets).find(k => presets[k].user_filter === c.user_filter) || (c.user_filter ? '' : 'ad');
  const opt = (v, lab) => `<option value="${v}"${v === guess ? ' selected' : ''}>${esc(lab)}</option>`;
  const fld = (id, lab, val, ph, wide, type) => `<div class="afield${wide ? ' slwide' : ''}"><label for="${id}">${esc(t(lab))}</label><input id="${id}"${type ? ` type="${type}" autocomplete="new-password"` : ''} value="${esc(val || '')}" placeholder="${esc(ph || '')}" maxlength="2048" spellcheck="false"${dis}></div>`;
  el.innerHTML = `<div class="ph"><h2>${esc(t('acct.ldap'))}</h2><span class="sub">${esc(t('ld.sub'))}</span>
      ${d.registered ? `<span class="slstate ${c.enabled ? 'on' : ''}">${esc(t(c.enabled ? 'ld.on' : 'sl.off'))}</span>` : ''}</div>
    ${d.registered ? '' : `<div class="verdict warn" style="margin:0 0 12px">${esc(t('ld.locked'))}</div>`}
    ${d.insecure ? `<div class="verdict warn" style="margin:0 0 12px">${esc(t('ld.insecure'))}</div>` : ''}
    <div class="slform">
      <label class="slchk"><input type="checkbox" id="ldOn"${c.enabled ? ' checked' : ''}${dis}> ${esc(t('ld.enabled'))}</label>
      <div class="afield"><label for="ldPreset">${esc(t('ld.preset'))}</label><select id="ldPreset"${dis}>${opt('ad', t('ld.p_ad'))}${opt('openldap', t('ld.p_openldap'))}${opt('', t('ld.p_custom'))}</select></div>
      ${fld('ldUrl', 'ld.url', c.url, 'ldaps://dc1.corp.example', true)}
      <label class="slchk" style="grid-column:auto"><input type="checkbox" id="ldPlain"${c.allow_plain ? ' checked' : ''}${dis}> ${esc(t('ld.plain'))}</label>
      ${fld('ldBindDN', 'ld.bind_dn', c.bind_dn, 'CN=svc-traffic66,OU=Service,DC=corp,DC=example', true)}
      ${fld('ldBindPw', 'ld.bind_pw', '', d.config.has_password ? t('ld.pw_kept') : '', true, 'password')}
      ${fld('ldBase', 'ld.base', c.base, 'DC=corp,DC=example', true)}
      ${fld('ldUserGroup', 'ld.user_group', c.user_group, 'CN=NetOps,OU=Groups,DC=corp,DC=example', true)}
      ${fld('ldAdminGroup', 'ld.admin_group', c.admin_group, 'CN=NetOps-Admins,OU=Groups,DC=corp,DC=example', true)}
      <details class="slwide" style="grid-column:1/-1"><summary class="muted">${esc(t('ld.advanced'))}</summary><div class="slform" style="margin-top:8px">
        ${fld('ldUserFilter', 'ld.user_filter', c.user_filter, '', true)}
        ${fld('ldGroupFilter', 'ld.group_filter', c.group_filter, '', true)}
        ${fld('ldNameAttr', 'ld.name_attr', c.name_attr, 'sAMAccountName')}
        ${fld('ldTimeout', 'ld.timeout', c.timeout || 5, '5')}
      </div></details>
    </div>
    ${can ? `<div class="afbtns" style="justify-content:flex-start;flex-wrap:wrap;gap:8px"><button class="btn primary" id="ldSave">${esc(t('acct.save'))}</button>
      <input id="ldTestUser" placeholder="${esc(t('ld.test_user'))}" aria-label="${esc(t('ld.test_user'))}" autocomplete="off" spellcheck="false">
      <input id="ldTestPw" type="password" placeholder="${esc(t('ld.test_pw'))}" aria-label="${esc(t('ld.test_pw'))}" autocomplete="new-password">
      <button class="btn" id="ldTest">${esc(t('ld.test'))}</button><span id="ldMsg" class="slmsg" role="status"></span></div>
      <ol id="ldSteps" class="ldsteps"></ol>` : ''}`;
  if (!can) return;
  const msg = (ok, text) => { const m = q('#ldMsg'); m.className = 'slmsg ' + (ok ? 'ok' : 'bad'); m.textContent = text; };
  q('#ldPreset').onchange = () => {
    const p = presets[q('#ldPreset').value];
    if (!p) return;
    q('#ldUserFilter').value = p.user_filter; q('#ldGroupFilter').value = p.group_filter; q('#ldNameAttr').value = p.name_attr;
  };
  if (!c.user_filter) q('#ldPreset').onchange();
  const body = () => {
    const pw = q('#ldBindPw').value;
    return {enabled: q('#ldOn').checked, url: q('#ldUrl').value.trim(), allow_plain: q('#ldPlain').checked,
      bind_dn: q('#ldBindDN').value.trim(), bind_password: pw, keep_password: pw === '',
      base: q('#ldBase').value.trim(), user_filter: q('#ldUserFilter').value.trim(), group_filter: q('#ldGroupFilter').value.trim(),
      name_attr: q('#ldNameAttr').value.trim(), user_group: q('#ldUserGroup').value.trim(), admin_group: q('#ldAdminGroup').value.trim(),
      timeout: +q('#ldTimeout').value || 5};
  };
  const why = (r, j) => j.code === 'not_registered' ? t('ld.locked') : j.code === 'ldap_config' && j.message ? j.message : failText(r, j);
  q('#ldSave').onclick = async () => {
    const r = await fetch('/api/ldap', {method: 'POST', headers: {'Content-Type': 'application/json'}, body: JSON.stringify(body())});
    const j = await r.json().catch(() => ({}));
    if (!r.ok) { msg(false, why(r, j)); return; }
    await ldapPanel(el); msg(true, t('acct.saved'));
  };
  q('#ldTest').onclick = async () => {
    const b = Object.assign(body(), {test_user: q('#ldTestUser').value.trim(), test_password: q('#ldTestPw').value});
    msg(true, '…');
    const r = await fetch('/api/ldap/test', {method: 'POST', headers: {'Content-Type': 'application/json'}, body: JSON.stringify(b)});
    const j = await r.json().catch(() => ({}));
    if (!r.ok) { msg(false, why(r, j)); return; }
    q('#ldSteps').innerHTML = (j.steps || []).map(s => `<li>${status(s.ok ? 'ok' : 'bad', t('ld.step_' + s.step))}${s.detail ? ` <span class="muted">${esc(s.detail)}</span>` : ''}</li>`).join('');
    msg(j.ok, t(j.ok ? 'ld.test_ok' : 'ld.test_bad'));
  };
}

// ------------------------------------------------------------ series charts
// One measure over time, split by a dimension: the top 8 values in the
// fixed colours, the rest as Other. The legend names each value with its
// total and opens the usual menu.
const ifaceNames = new Map(); // "exporter/ifindex" -> "name · device"
function seriesLabel(by, k) {
  if (k === '__other__') return t('other');
  if (by === 'client' || by === 'server') return names.get(k) || k;
  if (by === 'service') { const [p, a] = k.split('\t'), l = portLab(p); return a && a !== l ? l + ' ' + a : l; }
  if (by.startsWith('asn')) { const [n, o] = k.split('\t'); return n === '0' ? t('unknown') : 'AS' + n + (o ? ' ' + o : ''); }
  if (by.startsWith('if_')) return ifaceNames.get(k) || k;
  return appLabel(k);
}
function seriesValue(by, k) {
  if (by === 'client' || by === 'server') return [by, k];
  if (by === 'service') return ['port', k.split('\t')[0]];
  if (by.startsWith('asn')) return ['asn', k.split('\t')[0]];
  if (by.startsWith('if_')) return ['iface', k];
  return ['app', k];
}
const seriesPanel = (id, cls, title, sub = '') => `<div class="panel ${cls}" id="${id}"><div class="ph"><h2>${title}</h2><span class="sub">${sub}</span></div>
  <div class="chart" style="height:200px" aria-label="${esc(title)}"></div><div class="legend"></div></div>`;
function fillSeries(id, d, by, measure, noTotals) {
  const el = document.getElementById(id); if (!el || !d) return;
  const pk = measure === 'pkts';
  if (!d.names.length) { el.querySelector('.chart').innerHTML = `<div class="empty">${emptyText()}</div>`; return; }
  // with thousands of hosts the rest dwarfs the top 8: draw only those and
  // give the rest's total in the legend
  const hideOther = by === 'client' || by === 'server';
  const all = d.names.map((n, i) => ({n, name: seriesLabel(by, n), color: color(i, n), data: d.values[i], tot: d.totals?.[i]}));
  const areas = all.filter(a => !(hideOther && a.n === '__other__'));
  tsChart(el.querySelector('.chart'), {times: d.times, areas, settledTo: d.settled_to, dataFrom: d.data_from, fmtV: pk ? fmtPps : fmtBps});
  el.querySelector('.legend').innerHTML = all.map(a => {
    const [f, v] = seriesValue(by, a.n), tot = a.tot == null || noTotals ? '' : pk ? nf(a.tot) : fmtBytes(a.tot);
    if (a.n === '__other__') return noTotals && hideOther ? '' : `<span>${hideOther ? '' : `<i style="background:${a.color}"></i>`}${esc(hideOther ? t('ch.rest') : a.name)}<span class="muted">${tot}</span></span>`;
    return `<span><i style="background:${a.color}"></i>${V(f, v, a.name)}<span class="muted">${tot}</span></span>`;
  }).join('');
}
async function seriesData(by, measure, filters) {
  const d = await api('series', {by, measure, top: 8}, filters);
  if (by === 'client' || by === 'server') await lookupNames(d.names.filter(n => n !== '__other__'));
  return d;
}
// Bars over time (flow record counts).
function barChart(el, times, values, fmtV, fmtAx = fmtAxisBps) {
  const draw = () => {
    const W = el.clientWidth, H = el.clientHeight; if (W < 120 || !times.length) { el.innerHTML = ''; return; }
    const rtl = document.documentElement.dir === 'rtl', L = rtl ? 8 : 50, R = rtl ? 50 : 8, T = 8, B = 22, n = times.length;
    const Y = niceMax(Math.max(...values) * 1.05), y = v => T + (H - T - B) * (1 - v / Y);
    const bw = (W - L - R) / n, x = i => rtl ? W - R - bw * (i + 1) : L + bw * i, span = times[n - 1] - times[0];
    let s = `<svg viewBox="0 0 ${W} ${H}" height="${H}" role="img" aria-label="${esc(el.getAttribute('aria-label') || el.closest('.panel')?.querySelector('h2,h3')?.textContent || t('nav.' + state.v))}">`;
    for (let k = 0; k <= 4; k++) { const yy = y(Y * k / 4); s += `<line class="gl" x1="${L}" x2="${W - R}" y1="${yy}" y2="${yy}"/><text class="ax" x="${rtl ? W - R + 8 : L - 8}" y="${yy + 4}" text-anchor="${rtl ? 'start' : 'end'}">${fmtAx(Y * k / 4)}</text>`; }
    const ticks = W < 600 ? 4 : 7, step = Math.max(1, Math.round(n / ticks));
    for (let i = 0; i < n; i += step) s += `<text class="ax" x="${x(i) + bw / 2}" y="${H - 5}" text-anchor="middle">${fmtAxisTime(times[i], span)}</text>`;
    values.forEach((v, i) => { if (v > 0) s += `<rect x="${(x(i) + 1).toFixed(1)}" y="${y(v).toFixed(1)}" width="${Math.max(1, bw - 2).toFixed(1)}" height="${(H - B - y(v)).toFixed(1)}" rx="${Math.min(2, bw / 4)}" fill="var(--c1)"/>`; });
    s += `<rect class="hit" x="${L}" y="${T}" width="${W - L - R}" height="${H - T - B}" fill="transparent"/></svg>`;
    el.innerHTML = s;
    const svg = el.querySelector('svg');
    svg.querySelector('.hit').onmousemove = e => {
      const r = svg.getBoundingClientRect(); let fx = (e.clientX - r.left - L) / (W - L - R); if (rtl) fx = 1 - fx;
      const i = Math.max(0, Math.min(n - 1, Math.floor(fx * n)));
      showTip(e, `<div class="t">${fmtTime(times[i], span)}</div><b>${fmtV(values[i])}</b>`);
    };
    svg.querySelector('.hit').onmouseleave = hideTip;
  };
  el._draw = draw; draw();
  if (!el._ro) { el._ro = new ResizeObserver(() => el._draw && el._draw()); el._ro.observe(el); }
}

// Traffic details: clients, servers and services over time, in bits and
// packets per second.
// Traffic details: two two-ring charts. Servers and their clients (or,
// swapped, clients and the servers they use), and services and their
// servers (or servers and their services). Seen from either side, like
// pull and push.
const RING_FIELD = {server: 'server', client: 'client', service: 'port'};
const ringVal = (dim, k) => dim === 'service' ? k.split('\t')[0] : k;
views.traffic = async (el) => {
  const ra = state.ra === 'client' ? ['client', 'server'] : ['server', 'client'];
  const [da, db] = await Promise.all([api('rings', {inner: ra[0], outer: ra[1]}), api('rings', {inner: 'service', outer: 'server'})]);
  await lookupNames([...da.inner, ...da.outer, ...db.inner, ...db.outer].map(r => r.k).filter(k => /^[0-9a-f.:]+$/i.test(k)));
  const swap = (id, cur, opts) => `<div class="seg" role="group">${opts.map(([v, lab]) => `<button data-${id}="${v}" aria-pressed="${cur === v}">${esc(lab)}</button>`).join('')}</div>`;
  // registered: the top clients and servers over time, below the rings
  const tops = lic?.registered ? await Promise.all(['client', 'server'].map(by => seriesData(by, 'wire').catch(() => null))) : null;
  el.innerHTML = `<div class="grid">
    <div class="panel c6"><div class="ph"><h2>${t('rg.hosts')}</h2><div class="tools" style="margin-inline-start:auto">${swap('ra', ra[0], [['server', t('rg.in_server')], ['client', t('rg.in_client')]])}</div></div>
      <div class="sub" style="margin:-4px 0 6px">${esc(t(ra[0] === 'server' ? 'rg.hosts_sub_s' : 'rg.hosts_sub_c'))}</div><div class="rings" id="rgA"></div></div>
    <div class="panel c6"><div class="ph"><h2>${t('rg.svc_title')}</h2></div>
      <div class="sub" style="margin:-4px 0 6px">${esc(t('rg.svc_one'))}</div><div class="rings" id="rgB"></div></div></div>${tops ? `<div class="grid" style="margin-top:16px">${seriesPanel('tsCl', 'c12', `${t('ov.top_clients')} · ${t('ch.bps')}`)}${seriesPanel('tsSv', 'c12', `${t('topn.top_servers')} · ${t('ch.bps')}`)}</div>` : ''}`;
  el.querySelectorAll('[data-ra]').forEach(b => b.onclick = () => { state.ra = b.dataset.ra; render(); });
  if (tops) { fillSeries('tsCl', tops[0], 'client', 'wire', true); fillSeries('tsSv', tops[1], 'server', 'wire', true); }
  drawRings($('#rgA'), da, ra[0], ra[1]);
  drawRings($('#rgB'), db, 'service', null);  // one ring: the services
};
function drawRings(el, d, inDim, outDim) {
  if (!d.total) { el.innerHTML = `<div class="empty">${emptyText()}</div>`; return; }
  const draw = () => {
    const W = el.clientWidth; if (W < 200) return;
    // room for the outer labels on both sides
    const SW = Math.min(W, 600), R = Math.max(80, Math.min(170, SW / 2 - 120)), SH = 2 * R + 60, c = SW / 2, cy = SH / 2, r0 = outDim ? R * .34 : R * .5, r1 = outDim ? R * .70 : R;
    const size = SW;
    const pt = (r, a) => [c + r * Math.sin(a), cy - r * Math.cos(a)];
    const arc = (ri, ro, a0, a1) => {
      a1 = Math.min(a1, a0 + Math.PI * 2 - 1e-4);
      const big = a1 - a0 > Math.PI ? 1 : 0, [x0, y0] = pt(ro, a0), [x1, y1] = pt(ro, a1), [x2, y2] = pt(ri, a1), [x3, y3] = pt(ri, a0);
      return `M${x0.toFixed(2)} ${y0.toFixed(2)}A${ro} ${ro} 0 ${big} 1 ${x1.toFixed(2)} ${y1.toFixed(2)}L${x2.toFixed(2)} ${y2.toFixed(2)}A${ri} ${ri} 0 ${big} 0 ${x3.toFixed(2)} ${y3.toFixed(2)}Z`;
    };
    const short = (v, n) => { const a = [...v]; return a.length > n ? a.slice(0, n - 1).join('') + '…' : v; };
    const col = {}, tot = d.total;
    d.inner.forEach((r, i) => col[r.k] = r.k === '__other__' ? 'var(--other)' : color(i, r.k));
    let s = `<svg viewBox="0 0 ${SW} ${SH}" width="${SW}" height="${SH}" role="img" aria-label="${esc(d.inner.slice(0, 8).map(r => (r.k === '__other__' ? t('other') : seriesLabel(inDim, r.k)) + ' ' + nf(100 * r.v / tot, 1) + '%').join(', '))}">`, a = 0, labels = '';
    const lastY = {l: -1e9, r: -1e9};
    const segs = [];
    d.inner.forEach(r => {
      const a1 = a + r.v / tot * Math.PI * 2;
      segs.push({ring: 0, k: r.k, p: '', v: r.v, a0: a, a1});
      let b = a;
      if (outDim) d.outer.filter(o => o.p === r.k).forEach((o, j) => { const b1 = b + o.v / tot * Math.PI * 2; segs.push({ring: 1, k: o.k, p: r.k, v: o.v, a0: b, a1: b1, j}); b = b1; });
      a = a1;
    });
    segs.forEach((g, n) => {
      const fill = col[g.ring ? g.p : g.k], op = g.ring ? (g.k === '__other__' ? .28 : (g.j % 2 ? .55 : .75)) : 1;
      s += `<path d="${arc(g.ring ? r1 : r0, g.ring ? R : r1, g.a0, g.a1)}" fill="${fill}" fill-opacity="${op}" stroke="var(--surface)" stroke-width="1" data-n="${n}"/>`;
      const mid = (g.a0 + g.a1) / 2, span = g.a1 - g.a0;
      // a horizontal label inside the inner ring: as wide as the band allows at that angle
      // where in the segment the band is widest horizontally: its middle, or the top or bottom of the ring if it spans them
      const rm = (r0 + r1) / 2, room = x => Math.min((r1 - r0) / Math.max(Math.abs(Math.sin(x)), .25), rm * 2 * Math.min(x - g.a0, g.a1 - x));
      let la = mid;
      for (const x of [0, Math.PI, 2 * Math.PI]) if (x > g.a0 + .25 && x < g.a1 - .25 && room(x) > room(la)) la = x;
      const fit = Math.floor((room(la) - 6) / 6.2);
      const inLab = g.ring ? '' : seriesLabel(inDim, g.k), nl = [...inLab].length;
      // whole names only, or a long one cut to at least 8 characters; the legend has the rest
      if (!g.ring && g.k !== '__other__' && (nl <= fit || fit >= 8)) {
        const [x, y] = pt(rm, la);
        labels += `<text x="${x}" y="${y}" text-anchor="middle" dominant-baseline="middle" class="rgin">${esc(short(inLab, Math.min(fit, 16)))}</text>`;
      } else if (g.ring && span > .06 && g.k !== '__other__') {
        // outer labels go down each side; one that would overlap the previous is left to the tooltip
        const [x0, y0] = pt(R + 2, mid), [x1, y1] = pt(R + 14, mid), right = Math.sin(mid) >= 0, side = right ? 'r' : 'l';
        if (Math.abs(y1 - lastY[side]) >= 13) {
          lastY[side] = y1;
          const x2 = x1 + (right ? 6 : -6);
          labels += `<path d="M${x0} ${y0}L${x1} ${y1}L${x2} ${y1}" class="rgline"/><text x="${x2 + (right ? 3 : -3)}" y="${y1}" text-anchor="${right ? 'start' : 'end'}" dominant-baseline="middle" class="rgout">${esc(short(seriesLabel(outDim, g.k), 16))}</text>`;
        }
      }
    });
    s += labels + `<text x="${c}" y="${cy - 4}" text-anchor="middle" class="rgtot">${fmtBytes(tot)}</text><text x="${c}" y="${cy + 14}" text-anchor="middle" class="rgsub">${esc(t('col.traffic'))}</text></svg>`;
    const legend = d.inner.map(r => `<div class="rgleg"><i style="background:${col[r.k]}"></i>${r.k === '__other__' ? `<span>${t('other')}</span>` : V(RING_FIELD[inDim], ringVal(inDim, r.k), seriesLabel(inDim, r.k))}<b>${fmtBytes(r.v)}</b><span class="muted">${nf(100 * r.v / tot, 1)}%</span></div>`).join('');
    el.innerHTML = `<div class="rgwrap">${s}<div class="rglegs">${legend}</div></div>`;
    el.querySelectorAll('path[data-n]').forEach(p => {
      const g = segs[+p.dataset.n];
      p.onmousemove = e => showTip(e, g.ring
        ? `<div class="t">${esc(seriesLabel(inDim, g.p))} → ${esc(seriesLabel(outDim, g.k))}</div><b>${fmtBytes(g.v)}</b> <span class="muted">${nf(100 * g.v / tot, 1)}%</span>`
        : `<div class="t">${esc(seriesLabel(inDim, g.k))}</div><b>${fmtBytes(g.v)}</b> <span class="muted">${nf(100 * g.v / tot, 1)}%</span>`);
      p.onmouseleave = hideTip;
      const dim = g.ring ? outDim : inDim;
      if (g.k !== '__other__') p.onclick = e => { e.stopPropagation(); hideTip(); openPop({k: RING_FIELD[dim], v: ringVal(dim, g.k), label: seriesLabel(dim, g.k)}, {left: e.clientX, right: e.clientX, top: e.clientY, bottom: e.clientY}); };
    });
  };
  draw();
  if (!el._ro) { el._ro = new ResizeObserver(() => draw()); el._ro.observe(el); }
}

const DIMS = ['conv', 'client', 'server', 'app', 'port', 'country', 'asn', 'segment', 'exporter', 'encap', 'vlan'];
// Top-N is one table. It starts with conversations (client, server,
// service, country); the select switches the grouping. Every column heading
// sorts: number columns rank on the server, so "by packets" is the real top
// by packets and not the top by traffic re-ordered; text columns sort the
// rows shown.
const NUMK = ['wire', 'pkts', 'avg', 'flows', 'peers'];
const TEXT_OF = {client: ['key'], server: ['key', 'extra'], conv: ['key', 'key2', 'key3', 'extra'], app: ['key'], port: ['key', 'extra'],
  country: ['key', ''], asn: ['key', 'extra'], segment: ['key'], exporter: ['key'], encap: ['key'], vlan: ['key']};
// The Top 66 page opens on "Talkers": traffic by service over time, and the
// top 33 clients and servers side by side with bytes, packets and flow
// records, over a total row for all traffic. "Table" is the single
// regroupable table of the top 66.
const modeSeg = () => `<div class="seg" role="group"><button data-tm="table" aria-pressed="${state.tm !== 'talkers'}">${t('topn.table')}</button><button data-tm="talkers" aria-pressed="${state.tm === 'talkers'}">${t('topn.talkers')}</button></div>`;
function bindMode(el) { el.querySelectorAll('[data-tm]').forEach(b => b.onclick = () => { state.tm = b.dataset.tm; render(); }); }
views.topn = el => {
  if (!DIMS.includes(state.dim)) state.dim = 'conv';
  return state.tm === 'talkers' ? talkers(el) : topTable(el, state.dim);
};
async function talkers(el) {
  const [cl, srv, ov] = await Promise.all([api('topn', {dim: 'client', limit: 33}), api('topn', {dim: 'server', limit: 33}), api('overview')]);
  const tot = ov.totals || {};
  // registered: each row is shaded by its share of all traffic
  const shade = !!lic?.registered && tot.wire > 0;
  const table = (rows, head, f) => `<table class="talk"><tr><th><span class="vh">#</span></th><th>${t(head)}</th><th class="num">${t('col.traffic')}</th><th class="num">${t('col.pkts')}</th><th class="num">${t('col.flows')}</th></tr>
    ${(rows || []).map((r, i) => `<tr${shade ? ` class="shade" style="--sh:${(100 * r.wire / tot.wire).toFixed(2)}%"` : ''}><td class="rank">${i + 1}</td><td>${ipCell(r.key, f)}</td><td class="num">${fmtBytes(r.wire)}</td><td class="num">${nf(r.pkts)}</td><td class="num">${nf(r.flows)}</td></tr>`).join('') || `<tr><td colspan="5" class="empty">${emptyText()}</td></tr>`}
    <tr class="sum"><td></td><td>${t('topn.all')}</td><td class="num">${fmtBytes(tot.wire)}</td><td class="num">${nf(tot.pkts)}</td><td class="num">${nf(tot.flows)}</td></tr></table>`;
  const srcNote = [cl.source, srv.source].find(x => x && x !== 'detail');
  el.innerHTML = `<div class="grid">
    <div class="c12"><div style="display:inline-block">${modeSeg()}</div></div>
    ${srcNote ? `<div class="c12"><span class="sub">${esc(t(srcNote === 'rollup_day' ? 'topn.src_rollup_day' : 'topn.src_rollup'))}</span></div>` : ''}
    ${panel('c6', t('ov.top_clients'), esc(t('topn.top_n', {n: 33})), table(cl.rows, 'col.client', 'client'))}
    ${panel('c6', t('topn.top_servers'), esc(t('topn.top_n', {n: 33})), table(srv.rows, 'col.server', 'server'))}
  </div>`;
  bindMode(el);
}
async function topTable(el, dim) {
  const sk = state.sort.k, asc = state.sort.asc, num = NUMK.includes(sk);
  const d = await api('topn', num ? {dim, limit: 66, by: sk, asc: asc ? 1 : 0} : {dim, limit: 66});
  let rows = d.rows || [];
  const max = Math.max(1, ...rows.map(r => r.wire)), total = rows.reduce((s, r) => s + r.wire, 0);
  if (!num) {
    const f = TEXT_OF[dim][+sk.slice(1)] || 'key';
    rows.sort((a, b) => (asc ? 1 : -1) * String(a[f] || '').localeCompare(String(b[f] || ''), undefined, {numeric: true}));
  }
  const avg = r => r.pkts ? r.wire / r.pkts : 0;
  const cell = r => {
    switch (dim) {
      case 'client': return [ipCell(r.key)];
      case 'server': return [ipCell(r.key), r.extra ? esc(country(r.extra)) : ''];
      case 'conv': return [ipCell(r.key), ipCell(r.key2), V('port', r.key3, portLab(r.key3)), esc(country(r.extra))];
      case 'app': return [V('app', r.key, r.key)];
      case 'port': return [V('port', r.key, portLab(r.key)), esc(r.extra)];
      case 'country': return [V('country', r.key, country(r.key)), `<span class="muted">${esc(r.key.startsWith('__') ? '' : r.key)}</span>`];
      case 'asn': return [V('asn', r.key, 'AS' + r.key), esc(r.extra)];
      case 'segment': return [V('segment', r.key, r.key)];
      case 'exporter': return [ipCell(r.key, 'exporter')];
      case 'encap': return [r.key === '0' ? `<span class="muted">${t('encap.none')}</span>` : V('encap', r.key, ENCAP[+r.key] || r.key)];
      case 'vlan': return [r.key === '0' ? `<span class="muted">${t('vlan.none')}</span>` : V('vlan', r.key, r.key)];
    }
    return [esc(r.key)];
  };
  const heads = {client: ['col.client'], server: ['col.server', 'col.country'], conv: ['col.client', 'col.server', 'col.service', 'col.country'],
    app: ['col.app'], port: ['col.port', 'col.app'], country: ['col.country', ''], asn: ['col.asn', 'col.org'], segment: ['col.segment'], exporter: ['col.device'], encap: ['col.encap'], vlan: ['col.vlan']}[dim];
  // peer counts exist only for clients and servers over the detail data
  const showPeers = ['client', 'server'].includes(dim) && (rows.some(r => r.peers) || sk === 'peers');
  const sortTh = (k, label, cls = 'num') => {
    if (!label) return '<th><span class="vh">#</span></th>';
    const on = sk === k, ar = on ? (asc ? '▲' : '▼') : '';
    return `<th class="${cls} sk" data-s="${k}" ${on ? `aria-sort="${asc ? 'ascending' : 'descending'}"` : ''}>${label}<span class="ar">${ar}</span></th>`;
  };
  const slow = dim === 'conv' && spanMs() > 216e5 ? ` · ${esc(t('conv.slow'))}` : '';
  // a range the flow records no longer cover is answered from the
  // summaries; the page says so, and which summaries
  const srcNote = d.source === 'rollup' ? ` · ${esc(t('topn.src_rollup'))}` : d.source === 'rollup_day' ? ` · ${esc(t('topn.src_rollup_day'))}` : '';
  el.innerHTML = `<div class="panel">
    <div class="ph"><h2>${t('topn.title')}</h2><span class="sub">${esc(t('topn.hint'))}${slow}${srcNote}</span>
      <div class="tools" style="display:flex;gap:12px;align-items:center">${modeSeg()}<label>${t('topn.group')} <select class="dimsel" id="dimSel">${DIMS.map(k => `<option value="${k}" ${k === dim ? 'selected' : ''}>${t('dim.' + k)}</option>`).join('')}</select></label></div></div>
    <table><tr><th><span class="vh">#</span></th>${heads.map((h, i) => sortTh('t' + i, h && t(h), '')).join('')}${sortTh('wire', t('col.traffic'))}<th class="num">%</th><th style="width:16%">${t('col.share')}</th>${sortTh('pkts', t('col.pkts'))}${sortTh('avg', t('col.avg'))}${showPeers ? sortTh('peers', t('col.peers')) : ''}${sortTh('flows', t('col.flows'))}</tr>
    ${rows.map((r, i) => `<tr><td class="rank">${i + 1}</td>${cell(r).map(c => `<td>${c}</td>`).join('')}<td class="num">${fmtBytes(r.wire)}</td><td class="num muted">${nf(r.wire / Math.max(1, total) * 100, 1)}</td><td>${bar(r.wire, max)}</td><td class="num">${nf(r.pkts)}</td><td class="num">${nf(avg(r))}&nbsp;B</td>${showPeers ? `<td class="num">${nf(r.peers)}</td>` : ''}<td class="num">${nf(r.flows)}</td></tr>`).join('') || `<tr><td colspan="11" class="empty">${emptyText()}</td></tr>`}
    </table></div>`;
  $('#dimSel').onchange = e => { state.dim = e.target.value; state.sort = {k: 'wire', asc: false}; render(); };
  bindMode(el);
  el.querySelectorAll('th[data-s]').forEach(h => h.onclick = () => {
    const k = h.dataset.s;
    // a new column starts at its interesting end: largest first, except the
    // average packet size (small packets: scans, floods) and text (A to Z)
    state.sort = state.sort.k === k ? {k, asc: !state.sort.asc} : {k, asc: k === 'avg' || !NUMK.includes(k)};
    render();
  });
}

// Flow paths start from each internal host (default) or from each network
// segment, through the application to the remote country.
async function lookupNames(ips) {
  const ask = ips.filter(ip => ip && !names.has(ip) && !asked.has(ip));
  if (!ask.length) return;
  ask.forEach(ip => asked.add(ip));
  try {
    const res = await fetch('/api/resolve', {method: 'POST', headers: {'Content-Type': 'application/json'}, body: JSON.stringify({ips: ask})});
    if (res.ok) for (const [ip, n] of Object.entries(await res.json())) names.set(ip, n);
  } catch (e) {}
}
views.sankey = async (el) => {
  // host: host → application → country; segment: network → application →
  // country; conv: client → service → server
  const mode = ['segment', 'conv'].includes(state.sk) ? state.sk : 'host', byHost = mode === 'host', conv = mode === 'conv';
  const d = await api('sankey', {by: mode});
  const ipCols = conv ? [0, 2] : byHost ? [0] : [];
  await lookupNames([...(d.seg_app || []).map(l => l.source), ...(conv ? (d.app_cc || []).map(l => l.target) : [])].filter(k => k !== '__other__'));
  const title = t({host: 'sankey.title_host', segment: 'sankey.title', conv: 'sankey.title_conv'}[mode]);
  el.innerHTML = `<div class="panel"><div class="ph"><h2>${title}</h2><span class="sub">${t('sankey.hint')}</span>
      <div class="tools" style="margin-inline-start:auto"><div class="seg" role="group">${['host', 'conv', 'segment'].map(m => `<button data-sk="${m}" aria-pressed="${m === mode}">${t({host: 'sankey.by_host', conv: 'sankey.by_conv', segment: 'sankey.by_seg'}[m])}</button>`).join('')}</div></div></div>
    <div class="chart sankey" id="chSankey" style="height:${mode === 'segment' ? 550 : 650}px" aria-label="${esc(title)}"></div></div>`;
  el.querySelectorAll('[data-sk]').forEach(b => b.onclick = () => { state.sk = b.dataset.sk; render(); });
  const sEl = $('#chSankey');
  if (!(d.seg_app || []).length) { sEl.innerHTML = `<div class="empty">${emptyText()}</div>`; return; }
  const cols = [[], [], []], ids = [{}, {}, {}];
  const node = (c, k) => { if (!(k in ids[c])) { ids[c][k] = cols[c].length; cols[c].push({k, in: 0, out: 0}); } return cols[c][ids[c][k]]; };
  d.seg_app.forEach(l => { node(0, l.source).out += l.value; node(1, l.target).in += l.value; });
  d.app_cc.forEach(l => { node(1, l.source).out += l.value; node(2, l.target).in += l.value; });
  cols.forEach(c => c.sort((a, b) => (a.k === '__other__') - (b.k === '__other__') || Math.max(b.in, b.out) - Math.max(a.in, a.out)));
  const label = (c, k) => k === '__other__' ? t('other') : ipCols.includes(c) ? (names.get(k) || k) : c === 2 ? country(k) : appLabel(portLab(k));
  // long host names are cut to 22 characters; the full name shows on hover
  const short = v => { const a = [...v]; return a.length > 22 ? a.slice(0, 21).join('') + '…' : v; };
  const field = {host: ['ip', 'app', 'country'], segment: ['segment', 'app', 'country'], conv: ['client', 'port', 'server']}[mode];
  const draw = () => {
    const W = sEl.clientWidth, H = sEl.clientHeight; if (W < 300) return;
    const rtl = document.documentElement.dir === 'rtl';
    const nodeW = 12, pad = 14, lw = mode === 'segment' ? 118 : 200, rw = conv ? 200 : 130, colX = rtl ? [W - lw - 12, 0, rw - 12] : [lw, 0, W - rw];
    // the middle column (service, port) belongs to the server side: two thirds of the way across
    colX[1] = Math.round(colX[0] + (colX[2] - colX[0]) * 0.68);
    const nv = n => Math.max(n.in, n.out);
    const k = Math.min(...cols.map(c => (H - pad * (c.length - 1)) / Math.max(1, c.reduce((s, n) => s + nv(n), 0))));
    cols.forEach((c, ci) => { let yy = 0; c.forEach((n, i) => { n.ci = ci; n.x = colX[ci]; n.y = yy; n.h = nv(n) * k; n.o = 0; n.i = 0; n.color = ci === 0 ? color(i, n.k) : 'var(--ink-2)'; yy += n.h + pad; }); });
    let s = `<svg viewBox="0 0 ${W} ${H}" height="${H}" role="img" aria-label="${esc(title)}">`;
    const link = (A, B, v, col, lab) => {
      const w = v * k, y0 = A.y + A.o + w / 2, y1 = B.y + B.i + w / 2; A.o += w; B.i += w;
      const x0 = rtl ? A.x : A.x + nodeW, x1 = rtl ? B.x + nodeW : B.x, mx = (x0 + x1) / 2;
      return `<path d="M${x0} ${y0}C${mx} ${y0} ${mx} ${y1} ${x1} ${y1}" fill="none" stroke="${col}" stroke-opacity=".3" stroke-width="${Math.max(1, w - 1)}" data-l="${esc(lab)}" data-v="${v}" data-c="${B.ci}" data-k="${esc(B.k)}"/>`;
    };
    const segColor = {}; cols[0].forEach(n => segColor[n.k] = n.color);
    [...d.seg_app].sort((a, b) => ids[0][a.source] - ids[0][b.source] || ids[1][a.target] - ids[1][b.target]).forEach(l => s += link(cols[0][ids[0][l.source]], cols[1][ids[1][l.target]], l.value, segColor[l.source], label(0, l.source) + ' → ' + label(1, l.target)));
    [...d.app_cc].sort((a, b) => ids[1][a.source] - ids[1][b.source] || ids[2][a.target] - ids[2][b.target]).forEach(l => s += link(cols[1][ids[1][l.source]], cols[2][ids[2][l.target]], l.value, 'var(--ink-3)', label(1, l.source) + ' → ' + label(2, l.target)));
    cols.forEach((c, ci) => c.forEach(n => {
      const dk = `data-c="${ci}" data-k="${esc(n.k)}"`;
      s += `<rect x="${n.x}" y="${n.y}" width="${nodeW}" height="${Math.max(2, n.h)}" rx="2" fill="${n.color}" ${dk}><title>${esc(label(ci, n.k))} ${fmtBytes(nv(n))}</title></rect>`;
      s += `<rect class="hit" x="${n.x - 8}" y="${n.y - 2}" width="${nodeW + 16}" height="${Math.max(6, n.h + 4)}" ${dk}/>`;
      const right = (ci === 2) !== rtl, tx = right ? n.x + nodeW + 8 : n.x - 8, anc = right ? 'start' : 'end';
      const full = `<title>${esc(label(ci, n.k))} · ${fmtBytes(nv(n))}</title>`;
      if (n.h >= 26) {
        s += `<text x="${tx}" y="${n.y + n.h / 2 - 6}" text-anchor="${anc}" dominant-baseline="middle" ${dk}>${full}${esc(short(label(ci, n.k)))}</text>`;
        s += `<text class="nv" x="${tx}" y="${n.y + n.h / 2 + 9}" text-anchor="${anc}" dominant-baseline="middle" ${dk}>${fmtBytes(nv(n))}</text>`;
      } else if (n.h >= 9 || ci !== 1) {
        s += `<text x="${tx}" y="${n.y + n.h / 2}" text-anchor="${anc}" dominant-baseline="middle" ${dk}>${full}${esc(short(label(ci, n.k)))} <tspan class="nv">${fmtBytes(nv(n))}</tspan></text>`;
      }
    }));
    sEl.innerHTML = s + '</svg>';
    sEl.querySelectorAll('path[data-l]').forEach(p => { p.onmousemove = e => showTip(e, `<div class="t">${esc(p.dataset.l)}</div><b>${fmtBytes(+p.dataset.v)}</b> <span class="muted">L${+p.dataset.lv + 1} · ${esc(t('sb.avg'))} ${fmtBps(+p.dataset.v * 8 / Math.max(1, spanMs() / 1000))}</span>`); p.onmouseleave = hideTip; });
    sEl.querySelectorAll('[data-k]').forEach(r => r.onclick = e => {
      e.stopPropagation(); const ci = +r.dataset.c, kk = r.dataset.k; if (kk === '__other__') return;
      openPop({k: field[ci], v: kk, label: label(ci, kk)}, r.getBoundingClientRect());
    });
  };
  draw();
  if (!sEl._ro) { sEl._ro = new ResizeObserver(draw); sEl._ro.observe(sEl); }
};

// ------------------------------------------------------------ world map
let WORLD;
const worldMap = () => WORLD || (WORLD = fetch('world.json').then(r => r.json()).catch(e => { WORLD = null; throw e; }));
// five steps of the sequential blue, light to dark; no traffic is grey
const MAP_STEPS = ['var(--m1)', 'var(--m2)', 'var(--m3)', 'var(--m4)', 'var(--m5)'];
function mapBins(vals) {
  const v = vals.filter(x => x > 0).sort((a, b) => a - b);
  if (!v.length) return [];
  // log-spaced edges between the smallest and largest country
  const lo = Math.log10(v[0]), hi = Math.log10(v[v.length - 1]);
  return MAP_STEPS.slice(1).map((_, i) => Math.pow(10, lo + (hi - lo) * (i + 1) / MAP_STEPS.length));
}
const mapStep = (v, edges) => { let i = 0; while (i < edges.length && v >= edges[i]) i++; return i; };
function drawMap(el, w, rows, gl) {
  const by = new Map(rows.map(r => [r.key, r.wire]));
  const edges = mapBins(rows.map(r => r.wire));
  const fill = cc => by.get(cc) > 0 ? MAP_STEPS[mapStep(by.get(cc), edges)] : 'var(--map-none)';
  const dots = Object.entries(w.s).filter(([cc]) => by.get(cc) > 0);
  el.innerHTML = `<svg viewBox="0 0 ${w.w} ${w.h}" class="wmap" role="img" aria-label="${esc(t('geo.map'))}">
    ${Object.entries(w.c).map(([cc, d]) => `<path d="${d}" data-cc="${cc}" fill="${fill(cc)}"/>`).join('')}
    ${dots.map(([cc, [x, y]]) => `<circle cx="${x}" cy="${y}" r="4" data-cc="${cc}" fill="${fill(cc)}"/>`).join('')}${mapLines(w, gl)}</svg>
    <div class="maplegend">${edges.length ? `<span class="muted">${t('geo.map_less')}</span>${MAP_STEPS.map((c, i) => `<i style="background:${c}" title="${esc(i ? '≥ ' + fmtBytes(edges[i - 1]) : '< ' + fmtBytes(edges[0]))}"></i>`).join('')}<span class="muted">${t('geo.map_more')}</span>
      <span class="muted" style="margin-inline-start:12px">${esc(fmtBytes(Math.min(...rows.map(r => r.wire).filter(x => x > 0))))} – ${esc(fmtBytes(Math.max(...rows.map(r => r.wire))))}</span>` : ''}
      <span style="margin-inline-start:12px"><i style="background:var(--map-none)"></i> <span class="muted">${t('geo.map_none')}</span></span></div>${lineLegend(w, gl)}`;
  const total = rows.reduce((a, r) => a + r.wire, 0) || 1;
  el.querySelectorAll('[data-cc]').forEach(p => {
    const cc = p.dataset.cc, v = by.get(cc) || 0;
    p.onmousemove = e => showTip(e, `<div class="t">${esc(country(cc))}</div><b>${v ? fmtBytes(v) : t('geo.map_none')}</b>${v ? ` <span class="muted">${nf(100 * v / total, 1)}%</span>` : ''}`);
    p.onmouseleave = hideTip;
    if (v) p.onclick = e => { e.stopPropagation(); hideTip(); openPop({k: 'country', v: cc, label: country(cc)}, {left: e.clientX, right: e.clientX, top: e.clientY, bottom: e.clientY}); };
    else p.style.cursor = 'default';
  });
  el.querySelectorAll('.mlines path').forEach(p => {
    p.onmousemove = e => showTip(e, `<div class="t">${esc(country(p.dataset.from))} ↔ ${esc(country(p.dataset.to))}</div><b>${fmtBytes(+p.dataset.v)}</b> <span class="muted">L${+p.dataset.lv + 1} · ${esc(t('sb.avg'))} ${fmtBps(+p.dataset.v * 8 / Math.max(1, spanMs() / 1000))}</span>`);
    p.onmouseleave = hideTip;
  });
  const mp = el.querySelector('#mappal');
  if (mp) mp.onchange = () => { try { localStorage.setItem('t66.mappal', mp.value); } catch (e) {} drawMap(el, w, rows, gl); };
  if (gl && !(gl.origins || []).length) el.insertAdjacentHTML('beforeend', `<p class="muted maphint">${esc(t('geo.lines_hint'))}</p>`);
}
// Lines from the countries of the internal networks to the remote
// countries. How much traffic is said twice: five steps of colour and
// three widths. One encoding alone does not carry it — colour has to be
// judged against a choropleth that is itself five steps of colour, and
// width alone runs out of room where the lines cross.
//
// The steps are log-spaced over the lines' own range, the same way the
// map's are over the countries': the quietest line and the busiest are
// usually orders of magnitude apart, and a linear scale would put every
// line but one in the bottom step.
// 15 levels: three widths times five shades, light to dark. A line's level
// is set on a log scale of its share of the busiest line (log10(v/vmax)
// over the lines' own range, cut into 15 equal steps), not by quantiles:
// a few huge flows then do not flatten the rest, and equal traffic always
// gets an equal level. Level l -> width LINE_W[floor(l/5)], shade l%5.
// The three widths are close together on purpose: a widest line several
// times the narrowest one dominated the map and the shades stopped being
// read at all, so the step carries less of the difference than the colour.
// The palette follows the theme unless one is picked in the legend.
const LINE_W = [1.5, 3, 4.5];
const LINE_PAL = {
  gb: ['#7fd6a0', '#3fb8a0', '#1f97b5', '#1f6fb8', '#163f8f'],
  or: ['#ffc266', '#ff9a3c', '#f26a2e', '#d63a2a', '#9e1622'],
  pp: ['#f7a8d0', '#e57ab8', '#c34fa8', '#8e3a9e', '#5a2585']
};
// theme -> palette when the choice is "follow theme"
const THEME_PAL = {light: 'or', black: 'pp', teal: 'gb', orange: 'or', midnight: 'pp'};
const curTheme = () => window.t66Theme ? t66Theme.get() : 'light';
// Black and Midnight have dark backgrounds
const isDarkTheme = () => window.t66Theme && t66Theme.isDark ? t66Theme.isDark() : curTheme() === 'black';
function linePalName() {
  let v = 'auto';
  try { v = localStorage.getItem('t66.mappal') || 'auto'; } catch (e) {}
  return LINE_PAL[v] ? v : THEME_PAL[curTheme()] || 'or';
}
// On a dark background more traffic is brighter, as on the map itself.
// The same hues with their lightness set to five even steps (OKLab L 0.50
// to 0.94), so that neighbouring shades are told apart as easily as on
// a light background and the dimmest still stands off the background.
const LINE_PAL_DARK = {
  gb: ['#345fb2', '#3a87d2', '#47b4d3', '#6bdfc6', '#b7ffd0'],
  or: ['#af2b30', '#e04433', '#fd7840', '#feb57a', '#ffe7c8'],
  pp: ['#7946a7', '#b05bc0', '#e972cc', '#ffa8d8', '#ffe2ef']
};
function linePal() {
  return (isDarkTheme() ? LINE_PAL_DARK : LINE_PAL)[linePalName()];
}
function lineLevel(v, vmin, vmax) {
  if (!(v > 0) || !(vmax > vmin)) return v > 0 ? 14 : 0;
  const lo = Math.log10(vmin), hi = Math.log10(vmax);
  return Math.max(0, Math.min(14, Math.floor(15 * (Math.log10(v) - lo) / (hi - lo))));
}
// lower byte bound of level l (inverse of lineLevel)
const levelFrom = (l, vmin, vmax) => Math.pow(10, Math.log10(vmin) + (Math.log10(vmax) - Math.log10(vmin)) * l / 15);
const lineStyle = l => `--lw:${LINE_W[Math.floor(l / 5)]}px;--lc:${linePal()[l % 5]}`;
const geoLines = (w, gl) => (gl && gl.lines || []).filter(l => w.p[l.from] && w.p[l.to]).slice(0, 60);

// The lines have a scale of their own, over their own range: a line is one
// country pair's traffic and a country's fill is all of its, so the two
// scales do not meet and one legend cannot speak for both.
function lineLegend(w, gl) {
  const vals = geoLines(w, gl).map(l => l.v).filter(x => x > 0);
  if (!vals.length) return '';
  const vmax = Math.max(...vals), vmin = Math.min(...vals), one = !(vmax > vmin);
  const cur = (() => { try { return localStorage.getItem('t66.mappal') || 'auto'; } catch (e) { return 'auto'; } })();
  let g = '<div class="lgrid">';
  for (let l = 0; l < 15; l++) {
    const rng = one ? fmtBytes(vmax) : `${fmtBytes(levelFrom(l, vmin, vmax))} – ${fmtBytes(levelFrom(l + 1, vmin, vmax))}`;
    g += `<span class="lcell" title="L${l + 1}: ${esc(rng)}"><i class="lw" style="${lineStyle(l)}"></i><small>${esc(rng)}</small></span>`;
  }
  g += '</div>';
  return `<div class="maplegend mlegend"><span class="muted">${t('geo.lines_scale')}</span>
    <label class="muted" style="margin-inline-start:auto">${esc(t('geo.line_pal'))} <select id="mappal">${['auto', 'gb', 'or', 'pp'].map(k => `<option value="${k}"${k === cur ? ' selected' : ''}>${esc(t('geo.pal_' + k))}</option>`).join('')}</select></label></div>${g}`;
}
function mapLines(w, gl) {
  const lines = geoLines(w, gl);
  if (!lines.length) return '';
  const pos = lines.map(l => l.v).filter(x => x > 0);
  const vmax = Math.max(0, ...pos), vmin = pos.length ? Math.min(...pos) : 0;
  let s = '<g class="mlines">';
  [...lines].sort((a, b) => a.v - b.v).forEach(l => {
    const [x0, y0] = w.p[l.from], [x1, y1] = w.p[l.to], dx = x1 - x0, dy = y1 - y0, dist = Math.hypot(dx, dy);
    // bend each line upwards by a fifth of its length
    const mx = (x0 + x1) / 2 + dy * .2 * Math.sign(dx || 1) * -1, my = (y0 + y1) / 2 - Math.abs(dx) * .2 - dist * .05;
    const lv = lineLevel(l.v, vmin, vmax), lw = LINE_W[Math.floor(lv / 5)];
    s += `<path d="M${x0} ${y0}Q${mx.toFixed(1)} ${my.toFixed(1)} ${x1} ${y1}" class="lv${lv}" style="${lineStyle(lv)}" data-lv="${lv}" data-from="${l.from}" data-to="${l.to}" data-v="${l.v}"/>`;
    // the dot at the far end is sized from the line's own width
    s += `<circle cx="${x1}" cy="${y1}" r="${(lw / 2 + 1.5).toFixed(1)}" class="mend" style="--lc:${linePal()[lv % 5]}"/>`;
  });
  (gl.origins || []).filter(cc => w.p[cc]).forEach(cc => { const [x, y] = w.p[cc]; s += `<circle cx="${x}" cy="${y}" r="9" class="morigin-ring"/><circle cx="${x}" cy="${y}" r="5" class="morigin"/>`; });
  return s + '</g>';
}
const ATTRIB = {
  dbip: '<a href="https://db-ip.com" target="_blank" rel="noopener">IP Geolocation by DB-IP</a>',
  maxmind: 'This product includes GeoLite2 data created by MaxMind, available from <a href="https://www.maxmind.com" target="_blank" rel="noopener">https://www.maxmind.com</a>',
  ipinfo: '<a href="https://ipinfo.io" target="_blank" rel="noopener">IP address data powered by IPinfo</a>',
  iptoasn: '<a href="https://iptoasn.com" target="_blank" rel="noopener">IPtoASN</a>'
};
const attribution = srcs => [...new Set((srcs || []).map(g => g.vendor).filter(v => ATTRIB[v]))].map(v => ATTRIB[v]).join(' · ');

views.geo = async (el) => {
  const asCharts = [['asn_src', 'wire'], ['asn_dst', 'wire'], ['asn_src', 'pkts'], ['asn_dst', 'pkts']];
  const [c, a, gd, w, gl, ...ad] = await Promise.all([api('topn', {dim: 'country', limit: 300}), api('topn', {dim: 'asn', limit: 66}), api('geo').catch(() => ({})), worldMap().catch(() => null), api('geolines').catch(() => null), ...asCharts.map(([by, m]) => seriesData(by, m))]);
  const all = (c.rows || []).filter(r => r.key !== '__internal__' && r.key), cr = all.slice(0, 66), ar = a.rows || [];
  const cm = Math.max(1, ...cr.map(r => r.wire)), am = Math.max(1, ...ar.map(r => r.wire));
  const attr = attribution(gd.sources);
  el.innerHTML = `<div class="grid" style="margin-bottom:16px">${panel('c12', t('geo.map'), t(isDarkTheme() ? 'geo.map_sub_dark' : 'geo.map_sub', {n: nf(all.length)}), `<div id="wmap"></div>
      <p class="muted attrib">${attr ? `${t('geo.data_from')} ${attr} · ` : ''}${t('geo.map_from')} <a href="https://www.naturalearthdata.com" target="_blank" rel="noopener">Natural Earth</a></p>`)}</div>
    <div class="grid" style="margin-bottom:16px">${asCharts.map(([by, m], i) => seriesPanel('asr' + i, 'c6', `${t(by === 'asn_src' ? 'geo.as_src' : 'geo.as_dst')} · ${t(m === 'wire' ? 'ch.bps' : 'ch.pps')}`, i < 2 ? esc(t(by === 'asn_src' ? 'geo.as_src_sub' : 'geo.as_dst_sub')) : '')).join('')}</div>
    <div class="grid">
    ${panel('c6', t('geo.countries'), t('geo.countries_sub'), `<table><tr><th><span class="vh">#</span></th><th>${t('col.country')}</th><th class="num">${t('col.traffic')}</th><th style="width:40%">${t('col.share')}</th></tr>
      ${cr.map((r, i) => `<tr><td class="rank">${i + 1}</td><td>${V('country', r.key, country(r.key))} <span class="muted">${esc(r.key)}</span></td><td class="num">${fmtBytes(r.wire)}</td><td>${bar(r.wire, cm)}</td></tr>`).join('') || `<tr><td colspan="4" class="empty">${t('geo.no_table')}</td></tr>`}</table>`)}
    ${panel('c6', t('geo.as'), '', `<table><tr><th><span class="vh">#</span></th><th>${t('col.asn')}</th><th>${t('col.org')}</th><th class="num">${t('col.traffic')}</th><th style="width:32%">${t('col.share')}</th></tr>
      ${ar.map((r, i) => `<tr><td class="rank">${i + 1}</td><td class="nw">${r.key === '0' ? `<span class="muted">${t('unknown')}</span>` : V('asn', r.key, 'AS' + r.key)}</td><td>${esc(r.extra)}</td><td class="num">${fmtBytes(r.wire)}</td><td>${bar(r.wire, am)}</td></tr>`).join('') || `<tr><td colspan="5" class="empty">${t('geo.no_table')}</td></tr>`}</table>`)}
  </div>`;
  if (w) drawMap($('#wmap'), w, all, gl); else $('#wmap').innerHTML = `<div class="empty">${emptyText()}</div>`;
  asCharts.forEach(([by, m], i) => fillSeries('asr' + i, ad[i], by, m));
};

// ------------------------------------------------------------ data cleanup
// Deletes flow records, summaries, counters and findings older than a number
// of days, or everything; each shows what it frees and asks first.
views.cleanup = async (el) => {
  // Every control here deletes stored data, so there is nothing of this
  // page to show someone who may not.
  if (!adm()) { el.innerHTML = `<div class="panel"><div class="empty">${esc(t('cl.admin_only'))}</div></div>`; return; }
  const d = await (await fetch('/api/cleanup')).json();
  const opts = d.options || [];
  const row = o => {
    const what = o.days ? t('cl.days', {n: o.days}) : t('cl.all');
    const has = o.rows > 0 || !o.days;
    return `<tr><td class="nw"><b>${esc(what)}</b></td><td class="num">${has && o.rows ? esc(t('cl.rows', {n: nf(o.rows)})) : `<span class="muted">${t('cl.none')}</span>`}</td>
      <td class="num">${o.bytes ? fmtBytes(o.bytes) : '—'}</td>
      <td style="text-align:end"><button class="btn ${o.days ? '' : 'danger'}" data-cl="${o.days}" ${has ? '' : 'disabled'}>${t('cl.run')}</button></td></tr>`;
  };
  el.innerHTML = `<div class="grid">${panel('c12', t('cl.title'), t('cl.sub'), `<p class="muted" style="margin:0 0 12px;font-size:var(--fs-5)">${esc(t('cl.what'))}</p>
    <div class="kpis" style="grid-template-columns:repeat(2,1fr);margin-bottom:14px"><div class="kpi"><div class="lab">${t('cl.disk')}</div><div class="n">${fmtBytes(d.disk_bytes)}</div></div>
      <div class="kpi"><div class="lab">${t('cl.oldest')}</div><div class="n" style="font-size:var(--fs-11)">${d.oldest && !d.oldest.startsWith('0001') ? esc(new Intl.DateTimeFormat(LANG, {dateStyle: 'medium', timeStyle: 'short'}).format(new Date(d.oldest))) : '—'}</div></div></div>
    <table><tr><th><span class="vh">#</span></th><th class="num">${t('cl.col_rows')}</th><th class="num">${t('cl.col_size')}</th><th><span class="vh">#</span></th></tr>${opts.map(row).join('')}</table>
    <div id="clMsg" style="margin-top:10px;font-size:var(--fs-5)"></div>`)}
    ${panel('c12', t('cl.dev_title'), t('cl.dev_sub'), (d.exporters || []).length ? `<div class="tablewrap"><table><tr><th>${esc(t('field.exporter'))}</th><th class="num">${esc(t('cl.col_rows'))}</th><th class="num">${esc(t('col.traffic'))}</th><th><span class="vh">${esc(t('cl.dev_run'))}</span></th></tr>${d.exporters.map(x => `<tr><td>${esc(x.exporter)}</td><td class="num">${nf(x.rows)}</td><td class="num">${fmtBytes(x.wire)}</td><td style="text-align:end"><button class="btn danger" data-cl-dev="${esc(x.exporter)}">${esc(t('cl.dev_run'))}</button></td></tr>`).join('')}</table></div>` : `<div class="empty">${esc(t('cl.dev_none'))}</div>`)}
    <div id="clDevMsg" style="margin-top:10px;font-size:var(--fs-5)"></div>
    ${panel('c12', t('cl.bill_title'), '', `<p class="muted" style="margin:0 0 12px;font-size:var(--fs-5)">${esc(t('cl.bill_sub'))}</p>
      <table><tr><td class="nw"><b>${esc(t('cl.bill_old', {n: 13}))}</b></td><td style="text-align:end"><button class="btn" data-cl-bill="396">${esc(t('cl.run'))}</button></td></tr>
      <tr><td class="nw"><b>${esc(t('cl.bill_all'))}</b></td><td style="text-align:end"><button class="btn danger" data-cl-bill="0">${esc(t('cl.run'))}</button></td></tr></table>
      <div id="clBillMsg" style="margin-top:10px;font-size:var(--fs-5)"></div>`)}</div>`;
  el.querySelectorAll('[data-cl-bill]').forEach(b => b.onclick = async () => {
    const days = +b.dataset.clBill;
    if (!confirm(days ? t('cl.bill_confirm', {n: 13}) : t('cl.bill_confirm_all'))) return;
    if (!days && !confirm(t('cl.confirm_all2'))) return;
    b.disabled = true;
    const res = await fetch('/api/cleanup/billing', {method: 'POST', headers: {'Content-Type': 'application/json'}, body: JSON.stringify(days ? {days, confirm: true} : {days: 0, all: true, confirm: true})});
    const j = await res.json().catch(() => ({}));
    const m = $('#clBillMsg');
    if (!res.ok) { m.style.color = 'var(--crit)'; m.textContent = failText(res, j); b.disabled = false; return; }
    m.style.color = 'var(--good)'; m.textContent = t('cl.bill_done', {n: nf(j.rows || 0)});
    b.disabled = false;
  });
  el.querySelectorAll('[data-cl-dev]').forEach(btn => btn.onclick = async () => {
    const x = btn.dataset.clDev;
    if (!confirm(t('cl.dev_confirm', {x}))) return;
    btn.disabled = true;
    const res = await fetch('/api/cleanup/exporter', {method: 'POST', headers: {'Content-Type': 'application/json'}, body: JSON.stringify({exporter: x, confirm: true})});
    const j = await res.json().catch(() => ({}));
    if (!res.ok) { const m = $('#clDevMsg'); m.style.color = 'var(--crit)'; m.textContent = j.error || res.statusText; btn.disabled = false; return; }
    clDone = t('cl.dev_done', {n: nf(j.rows || 0), x});
    loadStatus(); render();
  });
  el.querySelectorAll('[data-cl]').forEach(b => b.onclick = async () => {
    const days = +b.dataset.cl;
    if (!confirm(days ? t('cl.confirm_days', {n: days}) : t('cl.confirm_all'))) return;
    if (!days && !confirm(t('cl.confirm_all2'))) return;
    b.disabled = true;
    const res = await fetch('/api/cleanup', {method: 'POST', headers: {'Content-Type': 'application/json'}, body: JSON.stringify(days ? {days, confirm: true} : {days: 0, all: true, confirm: true})});
    const j = await res.json().catch(() => ({}));
    if (!res.ok) { const m = $('#clMsg'); m.style.color = 'var(--crit)'; m.textContent = failText(res, j); b.disabled = false; return; }
    clDone = t('cl.done', {n: nf(j.rows || 0), s: fmtBytes(j.bytes || 0)});
    loadStatus(); render();
  });
  if (clDone) { const m = $('#clMsg'); m.style.color = 'var(--good)'; m.textContent = clDone; clDone = ''; }
};
let clDone = '';


// Controls only an administrator gets. The calls behind them are gated
// server-side too (adminAPI, in internal/api/server.go) — this only keeps
// the page from offering a button that would answer 403. Tables and
// everything else worth reading stay visible to everyone.
const adm = () => !!(me && me.admin);
const admOnly = html => adm() ? html : '';

// ------------------------------------------------------------ links for other platforms
// One key per platform. Its links are the same URL with the address put
// in, so an asset platform adds a "traffic" button beside each of its
// service addresses without keeping a secret per address. The key is
// shown once, when it is made or replaced.
async function embedPanel(el) {
  const d = await fetch('/api/embeds').then(r => r.json()).catch(() => null);
  if (!d) { el.remove(); return; }
  const links = d.links || [], reg = d.registered;
  const when = x => x && !x.startsWith('0001') ? ago(Date.parse(x)) : t('emb.never');
  const list = xs => (xs || []).length ? xs.map(x => `<code>${esc(x)}</code>`).join(' ') : `<span class="muted">${esc(t('emb.any'))}</span>`;
  el.innerHTML = `<div class="ph"><h2>${esc(t('emb.title'))}</h2><span class="sub">${esc(t('emb.sub'))}</span>
      ${reg ? `<button class="btn primary" id="embNew" style="margin-inline-start:auto">${esc(t('emb.new'))}</button>` : ''}</div>
    ${reg ? '' : `<div class="verdict warn" style="margin:0 0 12px">${esc(t('emb.locked'))}</div>`}
    ${location.protocol === 'http:' ? `<p class="embnote">${esc(t('emb.http_warn'))}</p>` : ''}
    <div id="embKey"></div>
    ${links.length ? `<table class="embt"><tr><th>${esc(t('emb.col_name'))}</th><th>${esc(t('emb.col_ranges'))}</th><th>${esc(t('emb.col_origins'))}</th><th>${esc(t('emb.col_clients'))}</th><th>${esc(t('emb.col_key'))}</th><th>${esc(t('emb.col_used'))}</th><th><span class="vh">#</span></th></tr>
      ${links.map((x, i) => `<tr><td><b>${esc(x.name)}</b></td><td>${list(x.ranges)}</td><td>${list(x.origins)}</td><td>${list(x.clients)}</td>
        <td class="nw"><code>${esc(x.prefix)}…</code>${x.old_until ? `<br><span class="muted" style="font-size:var(--fs-3)">${esc(t('emb.old_until', {t: new Intl.DateTimeFormat(LANG, {dateStyle: 'short', timeStyle: 'short'}).format(new Date(x.old_until))}))}</span>` : ''}</td>
        <td class="nw">${esc(when(x.last_used))}<br><span class="muted" style="font-size:var(--fs-3)">${esc(t('emb.hits', {n: nf(x.hits || 0)}))}</span></td>
        <td class="nw" style="text-align:end">${reg ? `<button class="btn sm" data-emed="${i}">${esc(t('emb.edit'))}</button> <button class="btn sm" data-emrot="${i}">${esc(t('emb.rotate'))}</button> ` : ''}<button class="btn sm danger" data-emdel="${i}">${esc(t('emb.revoke'))}</button></td></tr>`).join('')}</table>`
      : `<div class="empty">${esc(t('emb.none'))}</div>`}
    <p class="embnote">${esc(t('emb.rate', {n: nf(d.per_minute || 60)}))}</p>`;
  const send = async (method, path, body) => {
    const r = await fetch('/api/embeds' + path, {method, headers: {'Content-Type': 'application/json'}, body: body ? JSON.stringify(body) : undefined});
    const j = await r.json().catch(() => ({}));
    if (!r.ok) { toast(j.code === 'not_registered' ? t('emb.locked') : (failText(r, j))); return null; }
    return j;
  };
  // the key, shown this once, as the link the platform builds
  const showKey = async key => {
    await embedPanel(el);
    const link = `${location.origin}/embed/vip?ip={VIP}&k=${key}`;
    const frame = `<iframe src="${location.origin}/embed/vip?ip={VIP}&k=${key}" width="100%" height="460" style="border:0"></iframe>`;
    $('#embKey').innerHTML = `<div class="embkey"><b>${esc(t('emb.key_once'))}</b>
      <label>${esc(t('emb.link'))}</label><div class="embcopy"><code>${esc(link)}</code><button class="btn sm" data-copy="${esc(link)}">${esc(t('emb.copy'))}</button></div>
      <label>${esc(t('emb.frame'))}</label><div class="embcopy"><code>${esc(frame)}</code><button class="btn sm" data-copy="${esc(frame)}">${esc(t('emb.copy'))}</button></div></div>`;
    el.querySelectorAll('[data-copy]').forEach(b => b.onclick = async () => {
      try { await navigator.clipboard.writeText(b.dataset.copy); toast(t('emb.copied')); } catch (e) { toast(b.dataset.copy); }
    });
  };
  const edit = async x => {
    const v = await embedForm(x || {});
    if (!v) return;
    const j = await send('POST', '', {...v, id: x?.id || ''});
    if (!j) return;
    if (j.key) showKey(j.key); else embedPanel(el);
  };
  if ($('#embNew')) $('#embNew').onclick = () => edit(null);
  el.querySelectorAll('[data-emed]').forEach(b => b.onclick = () => edit(links[+b.dataset.emed]));
  el.querySelectorAll('[data-emrot]').forEach(b => b.onclick = async () => {
    const x = links[+b.dataset.emrot];
    if (!confirm(t('emb.rotate_confirm', {n: x.name}))) return;
    const j = await send('POST', '/rotate', {id: x.id});
    if (j?.key) showKey(j.key);
  });
  el.querySelectorAll('[data-emdel]').forEach(b => b.onclick = async () => {
    const x = links[+b.dataset.emdel];
    if (!confirm(t('emb.revoke_confirm', {n: x.name}))) return;
    if (await send('DELETE', '?id=' + encodeURIComponent(x.id))) embedPanel(el);
  });
}
// embedForm asks for one platform's name and limits; one entry per line.
function embedForm(x) {
  return new Promise(resolve => {
    const area = (k, v, hint, ph) => `<div class="afield afwide"><label for="emf_${k}">${esc(t('emb.f_' + k))}</label>
      <textarea id="emf_${k}" name="${k}" rows="3" placeholder="${esc(ph)}">${esc((v || []).join('\n'))}</textarea><span class="afhint">${esc(t(hint))}</span></div>`;
    const dlg = document.createElement('dialog');
    dlg.className = 'aedit embdlg';
    dlg.innerHTML = `<form method="dialog"><h2>${esc(x.name || t('emb.new'))}</h2><div class="aform">
        <div class="afield afwide"><label for="emf_name">${esc(t('emb.f_name'))}</label><input id="emf_name" name="name" value="${esc(x.name || '')}" maxlength="80"></div>
        ${area('ranges', x.ranges, 'emb.f_ranges_hint', '203.0.113.0/24\n198.51.100.10')}
        ${area('origins', x.origins, 'emb.f_origins_hint', 'assets.example.com')}
        ${area('clients', x.clients, 'emb.f_clients_hint', '192.0.2.0/24')}
      </div><div class="afbtns"><button class="btn" value="cancel">${esc(t('rk.cancel'))}</button><button class="btn primary" value="ok">${esc(t('rk.save'))}</button></div></form>`;
    document.body.appendChild(dlg);
    dlg.addEventListener('close', () => {
      const lines = n => dlg.querySelector(`[name="${n}"]`).value.split(/[\n,]+/).map(s => s.trim()).filter(Boolean);
      const out = {name: dlg.querySelector('[name="name"]').value.trim(), ranges: lines('ranges'), origins: lines('origins'), clients: lines('clients')};
      const ok = dlg.returnValue === 'ok';
      dlg.remove();
      resolve(ok ? out : null);
    });
    dlg.showModal();
    dlg.querySelector('input')?.focus();
  });
}


// ------------------------------------------------------------ billing
// The bill run, grouped the way cost pages group: summary cards, a
// trend, every billing object side by side (by product line, VIP,
// subnet or all objects), a row's daily detail under it, and the same
// figures as a file — grouped, split per group, under a name the
// operator chooses. The counting is the server's, shared with the
// export and the read-only accounts, who see this page and no other,
// narrowed to the one object their account is bound to.
let billObj = null; // {kind, name} drilled into, as picked on the page
let billDrillPending = false; // openBilling asked for one object's detail
let billRange = 'month';
let billGroup = 'product';
let billOffset = 0; // row page of the grouped table
let billTrail = []; // drill path [{kind, name}], for the breadcrumb
let billGran = 'day';
const billRanges = ro => ro ? ['today', '7d', '14d', 'custom'] : ['month', 'lastmonth', '7d', '30d', 'custom'];
const fmtStep = sec => !sec ? '' : sec < 3600 ? t('bill.min', {n: sec / 60}) : sec < 86400 ? t('bill.hour', {n: sec / 3600}) : t('bill.day', {n: sec / 86400});
const fmtDelta = d => d == null ? '—' : (d > 0 ? '+' : '') + nf(d, 1) + '%';
const fmtMoney = (v, cur, dec) => v == null ? '—' : (cur || '¥') + nf(v, dec || 0);
const methodLabel = (m, dir) => !m ? '—' : t(m === '95' ? 'bill.m_95' : 'bill.m_volume') + (dir ? ' · ' + t('bill.dir_' + dir) : '');
// A tier list is long enough to push the amount off the table; the cell
// says "tiered" and carries the whole list as its title (the detail
// page spells it out).
const priceCell = (p, cur) => p.includes('tiers=') ? `<span title="${esc(prettyPrice(p, cur))}">${esc(t('bill.tiered'))}</span>` : esc(prettyPrice(p, cur));
// prettyPrice reads the inventory's price text ("10/GB",
// "tiers=100GB:10,1000GB:8,*:6/GB") as people write prices:
// "¥10/GB", "≤100 GB ¥10 · 100–1000 GB ¥8 · >1000 GB ¥6 /GB".
const prettyPrice = (p, cur) => {
  if (!p) return '';
  const c = cur || '';
  const m = /^tiers=(.*)(\/\w+)$/.exec(p);
  if (!m) return c + p;
  const unit = m[2], sp = v => v.replace(/^([\d.]+)([A-Za-z]+)$/, '$1 $2');
  let prev = '';
  const parts = m[1].split(',').map(x => {
    const [up, price] = x.split(':');
    const band = up === '*' ? (prev ? '>' + prev : '') : (prev ? `${prev.replace(/ \w+$/, '')}–${sp(up)}` : '≤' + sp(up));
    if (up !== '*') prev = sp(up);
    return `${band} ${c}${price}`.trim();
  });
  return parts.join(' · ') + ' ' + unit;
};
// The billing page's tabs: the usage bill, and the customer side that
// belongs to it (customers, contracts, invoices) from billing/.
const BILL_TABS = [['usage', 'bill.tab_usage'], ['inventory', 'src.names'], ['customers', 'bill.tab_customers'], ['contracts', 'bill.tab_contracts'], ['invoices', 'bill.tab_invoices']];
const billTabs = () => `<div class="seg settabs" role="tablist">${BILL_TABS.filter(([k]) => k === 'usage' || adm()).map(([k, n]) =>
  `<button role="tab" data-billtab="${k}" aria-selected="${(state.bt || 'usage') === k}">${esc(t(n))}</button>`).join('')}</div>`;
document.addEventListener('click', e => { const b = e.target.closest('[data-billtab]'); if (b && b.dataset.billtab !== (state.bt || 'usage')) { state.bt = b.dataset.billtab; render(); } });
views.billing = async (el) => {
  if (!paid() && !(me && me.readonly)) return paidPage(el, 'billing');
  const ro = !!(me && me.readonly);
  if (state.bt === 'inventory' && adm()) return views.names(el, billTabs());
  if (state.bt && state.bt !== 'usage' && adm()) {
    el.innerHTML = `${billTabs()}<div class="bp bphost" id="bpHost"></div>`;
    await window.T66Bill.mount($('#bpHost'), state.bt, {lang: LANG, admin: true});
    return;
  }
  state.bt = 'usage';
  if (ro) billObj = {kind: me.kind, name: me.object};
  if (!billRanges(ro).includes(billRange)) billRange = ro ? '7d' : 'month';
  const seg = (id, items, cur, lab) => `<div class="seg" role="group" id="${id}" aria-label="${esc(lab)}">${items.map(([k, text]) => `<button data-k="${k}" aria-pressed="${cur === k}">${esc(text)}</button>`).join('')}</div>`;
  el.innerHTML = `${ro ? '' : billTabs()}
    <div class="bltool">
      ${seg('blRanges', billRanges(ro).map(k => [k, t('bill.r_' + k)]), billRange, t('bill.window'))}
      <span class="blcustom" id="blCustom" ${billRange === 'custom' ? '' : 'hidden'}>
        <input type="date" id="blFrom" aria-label="${esc(t('sh.from'))}"><span class="muted">–</span><input type="date" id="blTo" aria-label="${esc(t('sh.to'))}">
        <button class="btn" id="blGo">${esc(t('sh.apply'))}</button></span>
      <span class="grow"></span>
      ${ro ? '' : `<form class="blfind" id="blFind" role="search"><input id="blQuery" type="search" autocomplete="off" spellcheck="false" placeholder="${esc(t('bill.lookup_ph'))}" aria-label="${esc(t('bill.query'))}"><button class="btn" type="submit">${esc(t('bill.query_go'))}</button></form>
      <button class="btn" id="blExpBtn" aria-expanded="false" aria-controls="blExport">${esc(t('bill.export'))}</button>`}
    </div>
    <div id="blMsg" class="blmsg" role="status"></div>
    <div class="panel blexport" id="blExport" hidden>
      <div class="blctl">
        <label class="bllab">${esc(t('bill.format'))} ${seg('blFmt', [['csv', 'CSV'], ['json', 'JSON']], 'csv', t('bill.format'))}</label>
        <label class="bllab"><input type="checkbox" id="blSplit"> ${esc(t('bill.split_group'))}</label>
        <label class="bllab">${esc(t('bill.filename'))} <input id="blFile" placeholder="{object}-{month}" aria-label="${esc(t('bill.filename'))}"></label>
        <button class="primary" id="blDownload">${esc(t('bill.download'))}</button>
      </div>
      <p class="muted" style="font-size:var(--fs-5);margin:0">${esc(t('bill.filename_hint'))}</p>
      <div id="blExpMsg" style="font-size:var(--fs-5);min-height:1.2em"></div>
    </div>
    <div id="blMain"></div>
    <div class="grid" id="blStmt"></div>`;
  let billFmt = 'csv', billSort = 'bytes';
  const say = (text, bad) => { const m = $('#blMsg'); m.textContent = text || ''; m.classList.toggle('bad', !!bad); };
  const dayStart = s => { const [y, m, d] = s.split('-').map(Number); return new Date(y, m - 1, d).getTime(); };
  const rangeParams = p => {
    const now = new Date(), ym = d => `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}`;
    const span = {'7d': 7, '14d': 14, '30d': 30}[billRange];
    if (billRange === 'month') p.set('month', ym(now));
    else if (billRange === 'lastmonth') p.set('month', ym(new Date(now.getFullYear(), now.getMonth() - 1, 1)));
    else if (billRange === 'today') { const d0 = new Date(now.getFullYear(), now.getMonth(), now.getDate()); p.set('from', String(d0.getTime())); p.set('to', String(now.getTime())); }
    else if (span) { p.set('from', String(now.getTime() - span * 864e5)); p.set('to', String(now.getTime())); }
    else {
      const f = $('#blFrom').value, e = $('#blTo').value;
      if (f && e) { p.set('from', String(dayStart(f))); p.set('to', String(Math.min(now.getTime(), dayStart(e) + 864e5))); }
      else p.set('month', ym(now));
    }
    return p;
  };
  const overviewParams = () => {
    const p = rangeParams(new URLSearchParams({tz: String(-new Date().getTimezoneOffset())}));
    p.set('group_by', ro ? me.kind : billGroup);
    p.set('granularity', billGran);
    const q = ($('#blSearch') || {}).value;
    if (q && q.trim()) p.set('search', q.trim());
    p.set('sort', billSort);
    p.set('limit', '50');
    if (billOffset) p.set('offset', String(billOffset));
    return p;
  };
  const kpi = (lab, n, d) => `<div class="kpi"><div class="lab">${lab}</div><div class="n">${n}</div><div class="d muted">${d || '&nbsp;'}</div></div>`;
  const kindLabel = (kind, name) => t('bill.g_' + (kind === 'vip' ? (String(name).includes(',') ? 'list' : 'ip') : kind));
  const h3 = (text, extra) => `<h3 class="blh3">${esc(text)}${extra ? ` <span class="muted">${esc(extra)}</span>` : ''}</h3>`;
  const showStmt = on => { const s = $('#blStmt'); if (s) s.hidden = !on; };
  const backToList = () => { billObj = null; billTrail = []; load(); };

  // ---- one object's bill: it takes the place of the list
  const loadDetail = async (kind, name, trail) => {
    billObj = {kind, name};
    billTrail = trail || [{kind, name}];
    showStmt(false);
    const box = $('#blMain');
    box.innerHTML = `<div class="panel"><div class="empty">${esc(t('bill.loading'))}</div></div>`;
    const p = rangeParams(new URLSearchParams({tz: String(-new Date().getTimezoneOffset())}));
    p.set(kind === 'product' ? 'product' : kind === 'pool' ? 'pool' : kind === 'subnet' ? 'subnet' : kind === 'group' ? 'group' : 'vip', name);
    const res = await fetch('/api/billing?' + p).catch(() => null);
    const j = res ? await res.json().catch(() => ({})) : {};
    const back = ro ? '' : `<button class="btn blback" id="blBack">‹ ${esc(t('bill.back'))}</button>`;
    if (!res || !res.ok) { box.innerHTML = `${back}<div class="panel"><div class="empty">${esc(res ? failText(res, j) : t('err.network'))}</div></div>`; if (!ro) $('#blBack').onclick = backToList; return; }
    const inside = Math.max(0, j.in_bytes + j.out_bytes - j.bytes);
    const belongs = [j.product, j.host, j.network, j.prefix, j.pool ? t('bill.pool_of', {n: j.pool}) : ''].filter(Boolean).join(' · ');
    const chg = j.charge;
    const money = v => fmtMoney(v, j.currency, j.currency_decimals);
    box.innerHTML = `${back}<div class="panel">
      <div class="blhead"><div><h2>${esc(String(name).split(',').join(', '))}</h2>
        <div class="muted">${esc(kindLabel(kind, name))}${belongs ? ' · ' + esc(belongs) : ''}</div>
        ${billTrail.length > 1 ? `<div class="bltrail">${billTrail.map((x, i) => i === billTrail.length - 1 ? `<b>${esc(x.name)}</b>` : `<a href="#" data-bltrail="${i}">${esc(x.name)}</a>`).join(' › ')}</div>` : ''}</div>
        <button class="btn sm" id="blDetailExport">CSV</button></div>
      <div class="kpis blkpis">
        ${chg ? kpi(esc(t('bill.accrued')), money(chg.amount), esc(methodLabel(chg.method, chg.dir)) + (chg.price_text ? ' · ' + esc(prettyPrice(chg.price_text, j.currency)) : '')) : ''}
        ${kpi(esc(t('bill.total')), fmtBytes(j.bytes), `${esc(t('if.in'))} ${fmtBytes(j.in_bytes)} · ${esc(t('if.out'))} ${fmtBytes(j.out_bytes)}`)}
        ${kpi(esc(t('bill.p95')), fmtBps(j.p95_bps), esc(t('bill.p95_sub', {avg: fmtBps(j.avg_bps), peak: fmtBps(j.peak_bps), step: fmtStep(j.p95_step)})))}
        ${inside ? kpi(esc(t('bill.inside')), fmtBytes(inside), '') : ''}
      </div>
      ${chg ? `<p class="blnote">${esc(t(chg.method === '95' ? 'bill.charge_95' : 'bill.charge_volume', {
        commit: fmtBps(chg.commit_bps), rate: fmtBps(chg.rate95_bps),
        over: chg.method === '95' ? nf(chg.overage, 1) + ' Mbps' : fmtBytes(chg.overage * 1e9),
        price: prettyPrice(chg.price_text || '', j.currency), included: fmtBytes(chg.included_bytes || 0)}))}
        ${chg.samples ? esc(t('bill.samples_note', {n: nf(chg.samples), e: nf(chg.samples_expected)})) : ''}
        ${(chg.dropped || []).length ? esc(t('bill.dropped_note', {n: nf(chg.dropped.length), at: chg.dropped.slice(0, 3).map(x => new Date(x).toLocaleString(LANG)).join(', ')})) : ''}</p>` : ''}
      ${(j.pool_members || []).length ? `<p class="blnote">${esc(t('bill.pool_members', {n: j.pool_members.join(', ')}))}</p>` : ''}
      ${h3(t('bill.rate_title'), t('bill.step', {s: fmtStep(j.step)}))}
      <div class="chart" id="blChart" style="height:220px" aria-label="${esc(t('bill.rate_title'))}"></div>
      <div class="legend" id="blLegend"></div>
      ${(j.members || []).length > 1 ? `${h3(t('bill.members_n', {n: nf(j.members.length)}))}
      <table class="bltab"><tr><th>${esc(t('bill.vip'))}</th><th class="num">${esc(t('if.in'))}</th><th class="num">${esc(t('if.out'))}</th><th class="num">${esc(t('bill.total'))}</th></tr>
      ${j.members.map(m => `<tr data-blmember="${esc(m.addr)}" tabindex="0" class="blclick"><td><code>${esc(m.addr)}</code></td><td class="num">${fmtBytes(m.in_bytes)}</td><td class="num">${fmtBytes(m.out_bytes)}</td><td class="num"><b>${fmtBytes(m.bytes)}</b></td></tr>`).join('')}</table>` : ''}
      ${(j.days || []).length ? `${h3(t('bill.daily_title'))}
      <table class="bltab"><tr><th>${esc(t('st.day'))}</th><th class="num">${esc(t('if.in'))}</th><th class="num">${esc(t('if.out'))}</th><th class="num">${esc(t('bill.inside'))}</th><th class="num">${esc(t('bill.total'))}</th></tr>
      ${j.days.map(d => `<tr><td>${esc(d.day)}</td><td class="num">${fmtBytes(d.in_bytes)}</td><td class="num">${fmtBytes(d.out_bytes)}</td><td class="num">${fmtBytes(Math.max(0, d.in_bytes + d.out_bytes - d.bytes))}</td><td class="num"><b>${fmtBytes(d.bytes)}</b></td></tr>`).join('')}</table>` : ''}
      <div id="blStmtOf"></div>
      <p class="blnote">${esc(t('bill.note'))}</p></div>`;
    tsChart($('#blChart'), {times: j.times, settledTo: j.settled_to, dataFrom: j.data_from, empty: esc(t('empty.nodata')),
      lines: [{name: t('bill.total'), color: 'var(--c5)', data: j.total, fill: true},
        {name: t('if.in'), color: IF_IN, data: j.in}, {name: t('if.out'), color: IF_OUT, data: j.out}]});
    $('#blLegend').innerHTML = [[t('bill.total'), 'var(--c5)'], [t('if.in'), IF_IN], [t('if.out'), IF_OUT]]
      .map(([n, c]) => `<span><i style="background:${c}"></i>${esc(n)}</span>`).join('');
    if (!ro) $('#blBack').onclick = backToList;
    $('#blDetailExport').onclick = () => downloadExport(p, true);
    box.querySelectorAll('[data-bltrail]').forEach(a => a.onclick = e => {
      e.preventDefault();
      const i = +a.dataset.bltrail, x = billTrail[i];
      loadDetail(x.kind, x.name, billTrail.slice(0, i + 1));
    });
    if (!ro) box.querySelectorAll('[data-blmember]').forEach(tr => {
      const open = () => loadDetail('vip', tr.dataset.blmember, [...billTrail, {kind: 'vip', name: tr.dataset.blmember}]);
      tr.onclick = open;
      tr.onkeydown = e => { if (e.key === 'Enter' || e.key === ' ') { e.preventDefault(); open(); } };
    });
    if (kind === 'product' || kind === 'pool') stmtOf($('#blStmtOf'), name);
    window.scrollTo(0, 0);
  };
  const stmtOf = async (box, name) => {
    const r = await fetch('/api/statements').catch(() => null);
    const j = r && r.ok ? await r.json().catch(() => null) : null;
    const rows = (j ? j.statements || [] : []).filter(x => x.group === name);
    if (!rows.length) return;
    box.innerHTML = `${h3(t('bill.statements_of'))}
      <table class="bltab"><tr><th>${esc(t('st.col_month'))}</th><th class="num">${esc(t('bill.total'))}</th><th class="num">${esc(t('bill.p95'))}</th><th class="num">${esc(t('bill.amount'))}</th><th>${esc(t('st.frozen_at'))}</th><th><span class="vh">#</span></th></tr>
      ${rows.map(x => `<tr><td>${esc(x.month)}</td><td class="num">${fmtBytes(x.bytes)}</td><td class="num">${fmtBps(x.p95_bps)}</td>
        <td class="num">${x.amount != null ? '<b>' + esc(fmtMoney(x.amount, x.currency, x.currency_decimals)) + '</b>' : x.pool ? esc(t('bill.pool_of', {n: x.pool})) : '—'}</td>
        <td class="nw">${x.frozen_at ? esc(new Date(x.frozen_at).toLocaleDateString(LANG)) : ''}</td>
        <td class="nw" style="text-align:end"><a class="btn sm" href="/api/statements/file?month=${encodeURIComponent(x.month)}&file=${encodeURIComponent(x.file)}&format=csv">CSV</a>
        <a class="btn sm" href="/api/statements/file?month=${encodeURIComponent(x.month)}&file=${encodeURIComponent(x.file)}">JSON</a></td></tr>`).join('')}</table>`;
  };

  // ---- every billing object of the period
  const sortTh = (key, label, cls) => `<th class="${cls || ''} blsort" data-blsort="${key}" aria-sort="${billSort === key ? (key === 'name' ? 'ascending' : 'descending') : 'none'}"><button type="button">${esc(label)}${billSort === key ? ` <span aria-hidden="true">${key === 'name' ? '▲' : '▼'}</span>` : ''}</button></th>`;
  const load = async () => {
    showStmt(true);
    const box = $('#blMain');
    if (ro) say(`${t('bill.object')}: ${me.object}`); else say('');
    const keepSearch = ($('#blSearch') || {}).value || '';
    const res = await fetch('/api/billing/overview?' + overviewParams()).catch(() => null);
    const j = res ? await res.json().catch(() => ({})) : {};
    if (!res || !res.ok) {
      box.innerHTML = `<div class="panel">${j.code === 'not_registered'
        ? `<div class="verdict warn">${esc(t('bill.locked'))}</div>`
        : `<div class="empty">${esc(res ? failText(res, j) : t('err.network'))}</div>`}</div>`;
      return;
    }
    if (ro) { const r0 = (j.rows || [])[0]; if (r0) return loadDetail(r0.kind, r0.name); }
    const sm = j.summary, rows = j.rows || [];
    const money = v => fmtMoney(v, j.currency, j.currency_decimals);
    const priced = sm.amount != null;
    const maxShare = Math.max(0.0001, ...rows.map(r => r.share || 0));
    const searchOn = keepSearch || (j.total_rows || 0) > 10;
    box.innerHTML = `
      <div class="panel"><div class="kpis blkpis">
        ${priced ? kpi(esc(t('bill.accrued')), money(sm.amount), `${esc(t('bill.vs_prev'))} ${sm.prev_amount ? fmtDelta((sm.amount - sm.prev_amount) / sm.prev_amount * 100) : '—'}`) : ''}
        ${sm.forecast_amount != null ? kpi(esc(t('bill.forecast')), money(sm.forecast_amount), esc(t('bill.forecast_sub'))) : ''}
        ${sm.prev_amount != null ? kpi(esc(t('bill.prev_bill')), money(sm.prev_amount), '') : ''}
        ${kpi(esc(t('bill.total')), fmtBytes(sm.bytes), `${esc(t('if.in'))} ${fmtBytes(sm.in_bytes)} · ${esc(t('if.out'))} ${fmtBytes(sm.out_bytes)}`)}
        ${priced ? '' : kpi(esc(t('bill.objects')), nf(sm.objects), sm.complete ? '' : esc(t('bill.incomplete')))}
      </div></div>
      <div class="panel">
        <div class="blhead"><h2>${esc(t('bill.list_title'))}</h2>
          <span class="grow"></span>
          ${searchOn ? `<input id="blSearch" type="search" placeholder="${esc(t('bill.search'))}" aria-label="${esc(t('bill.search'))}" value="${esc(keepSearch)}">` : ''}
          <label class="bllab">${esc(t('bill.group_by'))} <select id="blGroup">${['product', 'pool', 'group', 'ip', 'subnet', 'object'].map(k => `<option value="${k}" ${billGroup === k ? 'selected' : ''}>${esc(t('bill.g_' + k))}</option>`).join('')}</select></label>
        </div>
        ${rows.length ? `<div class="blwrap"><table class="bltab"><thead><tr>
          ${sortTh('name', t('bill.s_name'))}${sortTh('bytes', t('col.traffic'), 'num')}${sortTh('share', t('bill.share'))}
          <th class="num">${esc(t('bill.p95'))}</th>${priced ? `<th>${esc(t('bill.method'))}</th>` : ''}
          ${sortTh('delta_pct', t('bill.s_delta'), 'num')}${priced ? `<th class="num">${esc(t('bill.amount'))}</th>` : ''}</tr></thead><tbody>
          ${rows.map((r, i) => `<tr data-blrow="${i}" tabindex="0" class="blclick">
            <td><b>${esc(r.name)}</b>${r.label ? ` <span class="muted">${esc(r.label)}</span>` : ''}
              <div class="blsub">${esc(kindLabel(r.kind, r.name))}${r.members > 1 ? ' · ' + esc(t('bill.members_n', {n: nf(r.members)})) : ''}${r.pool ? ' · ' + esc(t('bill.pool_of', {n: r.pool})) : ''}${r.belongs && r.kind === 'vip' ? ' · ' + esc(r.belongs) : ''}</div></td>
            <td class="num"><b>${fmtBytes(r.bytes)}</b><div class="blsub">${esc(t('if.in'))} ${fmtBytes(r.in_bytes)} · ${esc(t('if.out'))} ${fmtBytes(r.out_bytes)}</div></td>
            <td class="blshare">${bar(r.share || 0, maxShare)}<span class="muted">${nf((r.share || 0) * 100, 1)}%</span></td>
            <td class="num">${fmtBps(r.p95_bps)}</td>
            ${priced ? `<td class="blmeth">${r.charge ? `${esc(methodLabel(r.method, r.dir))}<div class="blsub">${priceCell(r.charge.price_text || '', j.currency)}${r.charge.method === '95' && r.charge.commit_bps ? ' · ' + esc(t('bill.commit')) + ' ' + fmtBps(r.charge.commit_bps) : ''}</div>` : '<span class="muted">—</span>'}</td>` : ''}
            <td class="num ${r.delta_pct > 0 ? 'up' : r.delta_pct < 0 ? 'down' : ''}">${fmtDelta(r.delta_pct)}</td>
            ${priced ? `<td class="num"><b>${r.charge ? money(r.charge.amount) : '—'}</b></td>` : ''}</tr>`).join('')}
          </tbody><tfoot><tr><td><b>${esc(t('bill.sum'))}</b></td><td class="num"><b>${fmtBytes(sm.bytes)}</b></td><td></td><td></td>${priced ? '<td></td>' : ''}
            <td class="num"><b>${fmtDelta(sm.delta_pct)}</b></td>${priced ? `<td class="num"><b>${money(sm.amount)}</b></td>` : ''}</tr></tfoot>
        </table></div>` : `<div class="empty">${esc(t('bill.no_objects'))}</div>`}
        ${(j.total_rows || 0) > 50 ? `<div class="blctl" style="margin-top:8px">
          <button class="btn sm" id="blPrevPage" ${billOffset ? '' : 'disabled'}>${esc(t('bill.prev_page'))}</button>
          <span class="muted">${esc(t('bill.page_info', {a: nf(billOffset + 1), b: nf(billOffset + rows.length), n: nf(j.total_rows)}))}</span>
          <button class="btn sm" id="blNextPage" ${billOffset + rows.length < j.total_rows ? '' : 'disabled'}>${esc(t('bill.next_page'))}</button>
        </div>` : ''}
        <p class="blnote">${esc(t('bill.note'))}</p>
      </div>
      ${(j.trend || []).length >= 2 && sm.bytes > 0 ? `<div class="panel"><div class="blhead"><h2>${esc(t('bill.trend'))}</h2><span class="grow"></span>
        ${seg('blGran', [['day', t('bill.gran_day')], ['month', t('bill.gran_month')]], billGran, t('bill.granularity'))}</div>
        <div class="chart" id="blTrend" style="height:180px" aria-label="${esc(t('bill.trend'))}"></div></div>` : ''}`;
    if ((j.trend || []).length >= 2 && sm.bytes > 0) {
      const times = j.trend.map(p => {
        const [y, m, d] = p.period.split('-').map(Number);
        return new Date(y, m - 1, d || 1).getTime();
      });
      barChart($('#blTrend'), times, j.trend.map(p => p.bytes), fmtBytes, fmtBytes);
      wireSeg('#blGran', k => { billGran = k; load(); });
    }
    box.querySelectorAll('[data-blrow]').forEach(tr => {
      const open = () => { const r = rows[+tr.dataset.blrow]; loadDetail(r.kind, r.name); };
      tr.onclick = open;
      tr.onkeydown = e => { if (e.key === 'Enter' || e.key === ' ') { e.preventDefault(); open(); } };
    });
    box.querySelectorAll('[data-blsort] button').forEach(b => b.onclick = () => { billSort = b.parentElement.dataset.blsort; billOffset = 0; load(); });
    $('#blGroup').onchange = e => { billGroup = e.target.value; billOffset = 0; load(); };
    const pp = $('#blPrevPage'), np = $('#blNextPage');
    if (pp) pp.onclick = () => { billOffset = Math.max(0, billOffset - 50); load(); };
    if (np) np.onclick = () => { billOffset += 50; load(); };
    const sb = $('#blSearch');
    if (sb) {
      let timer = 0;
      sb.oninput = () => { clearTimeout(timer); timer = setTimeout(async () => { billOffset = 0; await load(); const n = $('#blSearch'); if (n) { n.focus(); n.setSelectionRange(n.value.length, n.value.length); } }, 350); };
    }
  };
  const downloadExport = async (singleParams, single) => {
    const msg = $('#blExpMsg');
    if (msg) msg.textContent = '';
    const p = single ? new URLSearchParams(singleParams) : overviewParams();
    p.delete('limit'); p.delete('offset'); // the file is the whole scope, not the page shown
    p.set('format', single ? 'csv' : billFmt);
    if (!single && $('#blSplit').checked) p.set('split', 'group');
    const fn = single ? '' : $('#blFile').value.trim();
    if (fn) p.set('filename', fn);
    const res = await fetch('/api/billing/export?' + p).catch(() => null);
    const fail = text => { if (msg && !single) msg.textContent = text; else say(text, true); };
    if (!res) { fail(t('err.network')); return; }
    if (!res.ok) {
      const j = await res.json().catch(() => ({}));
      if (!single && j.code === 'bad_filename' && j.suggestion) {
        msg.innerHTML = `${esc(t('bill.bad_filename', {s: j.suggestion}))} <button class="btn sm" id="blUseSug">${esc(t('bill.apply_suggestion'))}</button>`;
        $('#blUseSug').onclick = () => { $('#blFile').value = j.suggestion.replace(/\.(csv|json|zip)$/, ''); msg.textContent = ''; };
      } else {
        fail(failText(res, j));
      }
      return;
    }
    const blob = await res.blob();
    const cd = res.headers.get('Content-Disposition') || '';
    const m = cd.match(/filename\*=UTF-8''([^;]+)/) || cd.match(/filename="([^"]+)"/);
    const a = document.createElement('a');
    a.href = URL.createObjectURL(blob);
    a.download = m ? decodeURIComponent(m[1]) : 'billing.' + billFmt;
    a.click();
    setTimeout(() => URL.revokeObjectURL(a.href), 2000);
  };
  function wireSeg(id, fn) {
    const box = $(id);
    if (!box) return;
    box.querySelectorAll('button').forEach(b => b.onclick = () => {
      box.querySelectorAll('button').forEach(x => x.setAttribute('aria-pressed', String(x === b)));
      fn(b.dataset.k);
    });
  }
  const reload = () => billObj && billTrail.length ? loadDetail(billObj.kind, billObj.name, billTrail) : load();
  wireSeg('#blRanges', k => {
    billRange = k;
    $('#blCustom').hidden = billRange !== 'custom';
    if (billRange !== 'custom') reload();
  });
  wireSeg('#blFmt', k => { billFmt = k; });
  $('#blGo').onclick = reload;
  if (!ro) {
    $('#blExpBtn').onclick = () => { const x = $('#blExport'); x.hidden = !x.hidden; $('#blExpBtn').setAttribute('aria-expanded', String(!x.hidden)); };
    $('#blDownload').onclick = () => downloadExport(null, false);
    $('#blFind').onsubmit = async e => {
      e.preventDefault();
      const q = $('#blQuery').value.trim();
      if (!q) return;
      const res = await fetch('/api/billing/lookup?q=' + encodeURIComponent(q)).catch(() => null);
      const j = res ? await res.json().catch(() => ({})) : {};
      if (!res || !res.ok) {
        if (j.code === 'bad_ip' && j.suggestion) {
          $('#blMsg').innerHTML = `${esc(t('bill.bad_ip', {s: j.suggestion}))} <button class="btn sm" id="blUseQ">${esc(t('bill.apply_suggestion'))}</button>`;
          $('#blUseQ').onclick = () => { $('#blQuery').value = j.suggestion; say(''); $('#blFind').requestSubmit(); };
        } else say(res ? failText(res, j) : t('err.network'), true);
        return;
      }
      say('');
      loadDetail(j.kind, j.name);
    };
  }
  if (paid() || ro) {
    const box = document.createElement('div');
    box.className = 'panel c12'; box.id = 'stPanel';
    $('#blStmt').appendChild(box);
    stmtPanel(box);
  }
  if (billDrillPending && billObj && !ro) { billDrillPending = false; await loadDetail(billObj.kind, billObj.name); return; }
  billObj = null; billTrail = [];
  await load();
};

// ------------------------------------------------------------ monthly statements
// A finished month is frozen per product line: hourly figures in a file of
// its own, with its SHA-256, never rewritten. Here they are listed,
// downloaded (JSON, CSV), printed (a page the browser prints or saves as
// PDF) and checked against their checksums.
function stmtHTML(j, sum) {
  const tz = (j.tz_seconds < 0 ? '-' : '+') + String(Math.floor(Math.abs(j.tz_seconds) / 3600)).padStart(2, '0') + ':' + String(Math.floor(Math.abs(j.tz_seconds) % 3600 / 60)).padStart(2, '0');
  const day = d => d.day;
  const row = (a, b) => `<tr><th>${esc(a)}</th><td>${b}</td></tr>`;
  return `<!doctype html><html lang="${esc(LANG)}" dir="${document.documentElement.dir || 'ltr'}"><head><meta charset="utf-8"><title>${esc(t('st.doc', {m: j.month, g: j.group}))}</title>
<style>body{font:14px/1.5 system-ui,"Noto Sans CJK SC","PingFang SC","Hiragino Sans","Malgun Gothic","Microsoft YaHei",sans-serif;color:#111;max-width:820px;margin:24px auto;padding:0 16px}
h1{font-size:22px;margin:0 0 4px}h2{font-size:16px;margin:22px 0 6px}table{border-collapse:collapse;width:100%}th,td{border-bottom:1px solid #ccc;padding:5px 8px;text-align:start}td.n,th.n{text-align:end;font-variant-numeric:tabular-nums}
code{font:12px ui-monospace,monospace;word-break:break-all}.m{color:#555;font-size:12px}@media print{body{margin:0}}</style></head><body>
<h1>${esc(t('st.doc', {m: j.month, g: j.group}))}</h1>
<div class="m">${esc(t('st.frozen_at'))}: ${esc(new Date(j.frozen_at).toLocaleString(LANG))} · UTC${tz} · traffic66 ${esc(j.version || '')}</div>
${j.complete ? '' : `<p><b>${esc(t('st.partial'))}</b></p>`}
<h2>${esc(t('st.figures'))}</h2><table>
${row(t('bill.vip'), (j.vips || []).map(v => `<code>${esc(v)}</code>`).join(', '))}
${row(t('if.in'), esc(fmtBytes(j.in_bytes)))}${row(t('if.out'), esc(fmtBytes(j.out_bytes)))}${row(t('bill.total'), `<b>${esc(fmtBytes(j.bytes))}</b>`)}
${row(t('bill.p95'), esc(fmtBps(j.p95_bps)) + ' <span class="m">(' + esc(fmtStep(j.p95_step)) + ')</span>')}
${j.charge ? row(t('bill.amount'), '<b>' + esc(fmtMoney(j.charge.amount, j.currency, j.currency_decimals)) + '</b> <span class="m">' + esc(methodLabel(j.charge.method, j.charge.dir)) + ' · ' + esc(j.charge.price_text || '') + '</span>') : ''}
${j.pool ? row(t('bill.method'), esc(t('bill.pool_of', {n: j.pool}))) : ''}
${row(t('st.avg'), esc(fmtBps(j.avg_bps)))}${row(t('st.peak'), esc(fmtBps(j.peak_bps)) + (j.peak_at ? ' <span class="m">' + esc(new Date(j.peak_at).toLocaleString(LANG)) + '</span>' : ''))}</table>
${(j.days || []).length ? `<h2>${esc(t('bill.daily_title'))}</h2><table><tr><th>${esc(t('st.day'))}</th><th class="n">${esc(t('if.in'))}</th><th class="n">${esc(t('if.out'))}</th><th class="n">${esc(t('bill.total'))}</th></tr>
${j.days.map(d => `<tr><td>${esc(day(d))}</td><td class="n">${esc(fmtBytes(d.in_bytes))}</td><td class="n">${esc(fmtBytes(d.out_bytes))}</td><td class="n">${esc(fmtBytes(d.bytes))}</td></tr>`).join('')}</table>` : ''}
${(j.members || []).length > 1 ? `<h2>${esc(t('bill.vip'))}</h2><table>${j.members.map(m => `<tr><td><code>${esc(m.addr)}</code></td><td class="n">${esc(fmtBytes(m.in_bytes))}</td><td class="n">${esc(fmtBytes(m.out_bytes))}</td><td class="n">${esc(fmtBytes(m.bytes))}</td></tr>`).join('')}</table>` : ''}
<h2>${esc(t('st.hash'))}</h2><code>${esc(sum || '')}</code>
<p class="m">${esc(t('st.note'))}</p></body></html>`;
}

async function stmtPanel(box) {
  const load = async () => {
    const r = await fetch('/api/statements').catch(() => null);
    const j = r && r.ok ? await r.json().catch(() => null) : null;
    return j ? (j.statements || []) : [];
  };
  const draw = async (verify) => {
    const rows = verify || await load();
    box.innerHTML = `<div class="ph"><h2>${esc(t('st.title'))}</h2><span class="sub">${esc(t('st.sub'))}</span>
      <span style="margin-inline-start:auto;display:flex;gap:6px">${adm() ? `<button class="btn sm" id="stFreeze">${esc(t('st.freeze'))}</button>` : ''}${me && me.readonly ? '' : `<button class="btn sm" id="stVerify">${esc(t('st.verify'))}</button>`}</span></div>
      <div id="stMsg" style="font-size:var(--fs-5);min-height:1.2em;margin:4px 0"></div>
      ${rows.length ? `<table><tr><th>${esc(t('st.col_month'))}</th><th>${esc(t('bill.product'))}</th><th class="num">${esc(t('bill.total'))}</th><th class="num">${esc(t('bill.p95'))}</th><th class="num">${esc(t('bill.amount'))}</th><th>${esc(t('st.frozen_at'))}</th><th><span class="vh">#</span></th></tr>
      ${rows.map((x, i) => `<tr><td>${esc(x.month)}</td><td>${esc(x.group || x.file)} ${x.ok === false ? `<b style="color:var(--crit)">${esc(t('st.bad_one'))}</b>` : x.ok ? '✓' : ''}</td><td class="num">${fmtBytes(x.bytes)}</td><td class="num">${fmtBps(x.p95_bps)}</td><td class="num">${x.amount != null ? '<b>' + esc(fmtMoney(x.amount, x.currency, x.currency_decimals)) + '</b>' : x.pool ? esc(t('bill.pool_of', {n: x.pool})) : '—'}</td><td class="nw">${x.frozen_at ? esc(new Date(x.frozen_at).toLocaleDateString(LANG)) : ''}</td>
        <td class="nw" style="text-align:end"><button class="btn sm" data-stp="${i}">${esc(t('st.print'))}</button> <button class="btn sm" data-sth="${i}">HTML</button> <a class="btn sm" href="/api/statements/file?month=${encodeURIComponent(x.month)}&file=${encodeURIComponent(x.file)}&format=csv">CSV</a> <a class="btn sm" href="/api/statements/file?month=${encodeURIComponent(x.month)}&file=${encodeURIComponent(x.file)}">JSON</a></td></tr>`).join('')}</table>`
      : `<div class="empty">${esc(t('st.none'))}</div>`}
      <p class="muted" style="font-size:var(--fs-5)">${esc(t('st.note'))}</p>`;
    const msg = box.querySelector('#stMsg');
    const doc = async x => {
      const r = await fetch(`/api/statements/file?month=${encodeURIComponent(x.month)}&file=${encodeURIComponent(x.file)}`);
      return r.ok ? stmtHTML(await r.json(), x.sha256) : null;
    };
    box.querySelectorAll('[data-stp]').forEach(b => b.onclick = async () => {
      const html = await doc(rows[+b.dataset.stp]); if (!html) return;
      const w = window.open('', '_blank'); if (!w) { toast(t('st.popup')); return; }
      w.document.open(); w.document.write(html); w.document.close(); w.focus(); setTimeout(() => w.print(), 300);
    });
    box.querySelectorAll('[data-sth]').forEach(b => b.onclick = async () => {
      const x = rows[+b.dataset.sth], html = await doc(x); if (!html) return;
      const a = document.createElement('a');
      a.href = URL.createObjectURL(new Blob([html], {type: 'text/html'})); a.download = x.file.replace(/\.json$/, '') + '-' + x.month + '.html';
      a.click(); setTimeout(() => URL.revokeObjectURL(a.href), 2000);
    });
    const fz = box.querySelector('#stFreeze');
    if (fz) fz.onclick = async () => {
      const d = new Date(), last = new Date(d.getFullYear(), d.getMonth() - 1, 1);
      const m = `${last.getFullYear()}-${String(last.getMonth() + 1).padStart(2, '0')}`;
      const r = await fetch('/api/statements?' + new URLSearchParams({month: m, tz: String(-d.getTimezoneOffset())}), {method: 'POST'});
      const j = await r.json().catch(() => ({}));
      if (!r.ok) { msg.style.color = 'var(--crit)'; msg.textContent = failText(r, j); return; }
      await draw();
      box.querySelector('#stMsg').textContent = (j.frozen || []).length ? t('st.frozen', {n: (j.frozen || []).length}) : t('st.nothing');
    };
    const vfy = box.querySelector('#stVerify');
    if (vfy) vfy.onclick = async () => {
      const r = await fetch('/api/statements/verify'); const j = await r.json().catch(() => null);
      if (!r.ok || !j) return;
      await draw(j.statements || []);
      const m2 = box.querySelector('#stMsg'); m2.style.color = j.changed ? 'var(--crit)' : '';
      m2.textContent = j.changed ? t('st.bad', {n: j.changed}) : t('st.ok_all', {n: j.checked});
    };
  };
  await draw();
}

// ------------------------------------------------------------ read-only accounts
// One account per business, bound to one VIP or one product line. The
// account signs in with a password like everyone else; what it can then
// reach is only that object's traffic statistics. Managed here, beside
// the platform links, because an administrator hands out both from the
// same place.
async function roPanel(el) {
  const d = await fetch('/api/readonly').then(r => r.json()).catch(() => null);
  if (!d) { el.remove(); return; }
  const accts = d.accounts || [], reg = d.registered;
  el.innerHTML = `<div class="ph"><h2>${esc(t('ro.title'))}</h2><span class="sub">${esc(t('ro.sub'))}</span>
      ${reg ? `<button class="btn primary" id="roNew" style="margin-inline-start:auto">${esc(t('ro.new'))}</button>` : ''}</div>
    ${reg ? '' : `<div class="verdict warn" style="margin:0 0 12px">${esc(t('ro.locked'))}</div>`}
    ${accts.length ? `<table class="embt"><tr><th>${esc(t('ro.col_user'))}</th><th>${esc(t('bill.object'))}</th><th>${esc(t('ro.col_state'))}</th><th><span class="vh">#</span></th></tr>
      ${accts.map((x, i) => `<tr><td><b>${esc(x.user)}</b></td><td>${esc(x.kind === 'product' ? t('bill.product') : t('bill.vip'))}: ${esc(x.object)}</td>
        <td>${x.disabled ? esc(t('ro.off')) : esc(t('ro.on'))}</td>
        <td class="nw" style="text-align:end">${reg ? `<button class="btn sm" data-roed="${i}">${esc(t('emb.edit'))}</button> <button class="btn sm" data-ropw="${i}">${esc(t('ro.resetpw'))}</button> ` : ''}<button class="btn sm danger" data-rodel="${i}">${esc(t('ro.delete'))}</button></td></tr>`).join('')}</table>`
      : `<div class="empty">${esc(t('ro.none'))}</div>`}
    <p class="embnote">${esc(t('ro.rate', {n: nf(d.per_minute || 60)}))}</p>`;
  const send = async (method, path, body) => {
    const r = await fetch('/api/readonly' + path, {method, headers: {'Content-Type': 'application/json'}, body: body ? JSON.stringify(body) : undefined});
    const j = await r.json().catch(() => ({}));
    if (!r.ok) { toast(j.code === 'not_registered' ? t('ro.locked') : failText(r, j)); return null; }
    return j;
  };
  const create = async () => {
    const v = await roForm(null);
    if (!v) return;
    if (await send('POST', '', v)) roPanel(el);
  };
  if ($('#roNew')) $('#roNew').onclick = create;
  el.querySelectorAll('[data-roed]').forEach(b => b.onclick = async () => {
    const x = accts[+b.dataset.roed];
    const v = await roForm(x);
    if (!v) return;
    if (await send('POST', '/update', {user: x.user, kind: v.kind, object: v.object, disabled: v.disabled})) roPanel(el);
  });
  el.querySelectorAll('[data-ropw]').forEach(b => b.onclick = async () => {
    const x = accts[+b.dataset.ropw];
    const pw = prompt(t('ro.f_password'));
    if (!pw) return;
    if (await send('POST', '/password', {user: x.user, password: pw})) toast(t('ro.reset_done'));
  });
  el.querySelectorAll('[data-rodel]').forEach(b => b.onclick = async () => {
    const x = accts[+b.dataset.rodel];
    if (!confirm(t('ro.delete_confirm', {n: x.user}))) return;
    if (await send('DELETE', '?user=' + encodeURIComponent(x.user))) roPanel(el);
  });
}
// roForm asks for a new account's name, password and binding, or for an
// existing account's new binding and state.
function roForm(x) {
  return new Promise(resolve => {
    const dlg = document.createElement('dialog');
    dlg.className = 'aedit embdlg';
    dlg.innerHTML = `<form method="dialog"><h2>${esc(x ? x.user : t('ro.new'))}</h2><div class="aform">
        ${x ? '' : `<div class="afield"><label for="rof_user">${esc(t('ro.f_user'))}</label><input id="rof_user" name="user" maxlength="64"></div>
        <div class="afield"><label for="rof_pw">${esc(t('ro.f_password'))}</label><input id="rof_pw" name="password" type="text" autocomplete="off"></div>`}
        <div class="afield"><label for="rof_kind">${esc(t('bill.object'))}</label>
          <select id="rof_kind" name="kind"><option value="product" ${x && x.kind !== 'vip' ? 'selected' : ''}>${esc(t('bill.product'))}</option><option value="vip" ${x && x.kind === 'vip' ? 'selected' : ''}>${esc(t('bill.vip'))}</option></select></div>
        <div class="afield afwide"><label for="rof_object">${esc(t('ro.f_object'))}</label><input id="rof_object" name="object" value="${esc(x ? x.object : '')}"><span class="afhint">${esc(t('ro.f_object_hint'))}</span></div>
        ${x ? `<div class="afield"><label for="rof_dis">${esc(t('ro.col_state'))}</label>
          <select id="rof_dis" name="disabled"><option value="" ${x.disabled ? '' : 'selected'}>${esc(t('ro.on'))}</option><option value="1" ${x.disabled ? 'selected' : ''}>${esc(t('ro.off'))}</option></select></div>` : ''}
      </div><div class="afbtns"><button class="btn" value="cancel">${esc(t('rk.cancel'))}</button><button class="btn primary" value="ok">${esc(t('rk.save'))}</button></div></form>`;
    document.body.appendChild(dlg);
    dlg.addEventListener('close', () => {
      const q = n => dlg.querySelector(`[name="${n}"]`);
      const out = {kind: q('kind').value, object: q('object').value.trim()};
      if (!x) { out.user = q('user').value.trim(); out.password = q('password').value; }
      if (x) out.disabled = q('disabled').value === '1';
      const ok = dlg.returnValue === 'ok';
      dlg.remove();
      resolve(ok ? out : null);
    });
    dlg.showModal();
    dlg.querySelector('input')?.focus();
  });
}

// ------------------------------------------------------------ offline analysis
// Capture files are imported into a database of their own; "Analyse" shows
// them on all the other pages, apart from the live data.
let sbMsg = '';
views.sandbox = async (el) => {
  await loadSB();
  const fs = sbInfo.files || [], own = fs.filter(f => !f.sample).length, mb = Math.round(sbInfo.max_file_size / 1048576);
  const df = new Intl.DateTimeFormat(LANG, {dateStyle: 'short', timeStyle: 'medium'});
  const pending = fs.some(f => f.status !== 'done' && f.status !== 'error') || sbInfo.busy;
  const rows = fs.map(f => `<tr><td>${esc(f.name)}${f.sample ? ` <span class="tag">${t('sb.sample')}</span>` : ''}</td><td class="num">${fmtBytes(f.size)}</td>
      <td class="num">${f.packets ? nf(f.packets) : '—'}</td><td class="num">${f.flows ? nf(f.flows) : '—'}</td>
      <td class="nw muted">${f.flows ? esc(df.format(new Date(f.first))) + ' – ' + esc(df.format(new Date(f.last))) : ''}</td>
      <td>${f.status === 'error' ? status('bad', f.error || t('sb.st_error')) : f.status === 'done' ? status('ok', t('sb.st_done')) : `<span class="muted">${t('sb.st_' + f.status)}…</span>`}</td>
      <td class="nw"><button class="${f.name === sbInfo.active ? 'primary' : 'btn'}" data-sbgo="${esc(f.name)}" ${f.status === 'done' ? '' : 'disabled'}>${t('sb.analyze')}</button> ${admOnly(`<button class="btn" data-sbdel="${esc(f.name)}">${t('sb.delete')}</button>`)}</td></tr>`).join('');
  el.innerHTML = `<div class="grid">${panel('c12', t('sb.title'), t('sb.sub'), `<p class="sbexplain">${esc(t('sb.explain'))}</p>
    <table><tr><th>${t('sb.col_file')}</th><th class="num">${t('sb.col_size')}</th><th class="num">${t('sb.col_packets')}</th><th class="num">${t('sb.col_flows')}</th><th>${t('sb.col_span')}</th><th>${t('sb.col_status')}</th><th><span class="vh">#</span></th></tr>
    ${rows || `<tr><td colspan="7" class="empty">${t('sb.empty')}</td></tr>`}</table>
    <div class="sbactions"><label class="btn ${own >= sbInfo.max_files ? 'disabled' : ''}" style="cursor:pointer">${t('sb.upload')}<input type="file" id="sbFile" accept=".pcap,.pcapng,.cap" multiple hidden ${own >= sbInfo.max_files ? 'disabled' : ''}></label>
      ${fs.length && adm() ? `<button class="btn" id="sbAll">${t('sb.delete_all')}</button>` : ''}<span id="sbMsg" style="font-size:var(--fs-5)"></span></div>
    <p class="muted" style="font-size:var(--fs-4);margin:10px 0 0">${esc(sbInfo.max_total >= sbInfo.max_file_size * sbInfo.max_files ? t('sb.limits', {n: sbInfo.max_files, mb}) : sbInfo.max_total <= sbInfo.max_file_size ? t('sb.limits_total', {n: sbInfo.max_files, gb: fmtBytes(sbInfo.max_total)}) : t('sb.limits', {n: sbInfo.max_files, mb}) + ' ' + t('sb.limits_total', {n: sbInfo.max_files, gb: fmtBytes(sbInfo.max_total)}))} ${esc(t('sb.formats'))}</p>`)}</div>`;
  // the last upload problem stays shown after the page refreshes
  const msg = (ok, text) => { sbMsg = ok === false ? text : ''; const m = $('#sbMsg'); m.style.color = ok === null ? 'var(--ink-3)' : ok ? 'var(--good)' : 'var(--crit)'; m.textContent = text; };
  if (sbMsg) msg(false, sbMsg);
  el.querySelectorAll('[data-sbgo]').forEach(b => b.onclick = async () => { if (await sbSelect(b.dataset.sbgo)) { state.ds = 'sb'; go('overview'); } });
  el.querySelectorAll('[data-sbdel]').forEach(b => b.onclick = async () => {
    if (!confirm(t('sb.confirm', {f: b.dataset.sbdel}))) return;
    await fetch('/api/sandbox/files?name=' + encodeURIComponent(b.dataset.sbdel), {method: 'DELETE'});
    render();
  });
  if ($('#sbAll')) $('#sbAll').onclick = async () => {
    if (!confirm(t('sb.confirm_all'))) return;
    await fetch('/api/sandbox/files', {method: 'DELETE'});
    state.ds = ''; render();
  };
  $('#sbFile').onchange = async e => {
    const files = [...e.target.files];
    msg(null, '');
    let left = sbInfo.max_files - own;
    for (const f of files) {
      if (left <= 0) { msg(false, t('sb.too_many', {n: sbInfo.max_files})); break; }
      if (f.size > sbInfo.max_file_size) { msg(false, t('sb.too_big', {f: f.name, mb})); continue; }
      const ok = await new Promise(done => {
        const x = new XMLHttpRequest();
        x.open('POST', '/api/sandbox/files?name=' + encodeURIComponent(f.name));
        x.upload.onprogress = ev => ev.lengthComputable && msg(null, t('sb.uploading', {f: f.name, p: Math.round(100 * ev.loaded / ev.total)}));
        x.onload = () => {
          if (x.status === 200) return done(true);
          let j = {}; try { j = JSON.parse(x.responseText); } catch (err) {}
          msg(false, x.status === 413 ? (j.code === 'too_many_files' ? t('sb.too_many', {n: j.max_files || sbInfo.max_files}) : t('sb.too_big', {f: f.name, mb})) : j.code === 'not_capture' ? t('sb.not_capture', {f: f.name}) : (j.error || x.statusText)); done(false);
        };
        x.onerror = () => { msg(false, t('sb.failed')); done(false); };
        x.send(f);
      });
      if (ok) left--;
    }
    render();
  };
  if (pending) { setTimeout(() => { if (state.v === 'sandbox') render(); }, 1500); sbWaited = true; }
  else if (offlineMode && sbInfo.ready && sbWaited) { sbWaited = false; state.ds = 'sb'; go('overview'); }
};
// in offline mode the first visit goes on to the overview once the files are in
let sbWaited = true;

// Account: one's own password; for the administrator also the users and
// the API tokens. Directory sign-in has its own tab (views.auth).
views.account = async (el) => {
  await loadMe();
  const m = me || {};
  const tokPage = state.v === 'tokens';
  const pwForm = m.ldap ? `<p class="muted">${esc(t('ld.yours'))}</p>` : m.fixed ? `<p class="muted">${esc(t('acct.fixed'))}</p>` : `
    ${m.must_change ? `<p class="acctmust">${esc(t('acct.must'))}</p>` : ''}
    <form class="acctform" id="pwForm" autocomplete="off">
      <label ${m.must_change ? 'hidden' : ''}><span>${t('acct.old')}</span><input type="password" name="old" autocomplete="current-password"></label>
      <label><span>${t('acct.new')}</span><input type="password" name="new" autocomplete="new-password" required></label>
      <label><span>${t('acct.confirm')}</span><input type="password" name="again" autocomplete="new-password" required></label>
      <p class="muted" style="font-size:var(--fs-4);margin:0">${esc(t(whiteHidden() ? 'acct.rule_short' : 'acct.rule'))}</p>
      <div><button class="primary" type="submit">${t('acct.save')}</button> <span id="pwMsg"></span></div>
    </form>`;
  let users = null;
  if (m.admin && !m.fixed && !m.must_change) {
    const r = await fetch('/api/users');
    if (r.ok) users = await r.json();
  }
  let toks = null;
  if (users) {
    const r = await fetch('/api/tokens');
    if (r.ok) toks = (await r.json()).tokens || [];
  }
  const userRows = users ? users.users.map(u => `<tr><td><b>${esc(u)}</b>${u === users.admin ? ` <span class="tag">${t('acct.admin_tag')}</span>` : ''}</td>
      <td class="nw"><button class="btn" data-reset="${esc(u)}">${t('acct.reset')}</button>${u === users.admin ? '' : ` <button class="btn" data-udel="${esc(u)}">${t('acct.delete')}</button>`}</td></tr>
      <tr data-resetrow="${esc(u)}" hidden><td colspan="2"><form class="acctinline" data-resetform="${esc(u)}"><input type="password" name="pw" placeholder="${esc(t('acct.new'))}" autocomplete="new-password" required> <button class="primary" type="submit">${t('acct.save')}</button></form></td></tr>`).join('') : '';
  el.innerHTML = `${setTabs(tokPage ? 'tokens' : 'account')}<div class="grid">
    ${tokPage ? '' : panel(users ? 'c6' : 'c12', t('acct.title_pw'), esc(m.user || ''), pwForm)}
    ${users && !tokPage ? panel('c6', t('acct.users'), t('acct.users_sub'), `<table class="accttable">${userRows}</table>
      <form class="acctinline" id="addUser" autocomplete="off"><input name="user" placeholder="${esc(t('acct.user'))}" required> <input type="password" name="pw" placeholder="${esc(t('acct.new'))}" autocomplete="new-password" required> <button class="primary" type="submit">${t('acct.add')}</button></form>
      ${users.limit ? `<p class="muted" style="font-size:var(--fs-4);margin:8px 0 0">${esc(t('acct.count', {n: nf(users.users.length), max: nf(users.limit)}))}</p>` : ''}
      <p id="userMsg" style="font-size:var(--fs-5);margin:8px 0 0"></p>`) : ''}
    ${toks && tokPage ? panel('c12', t('acct.tok_title'), t('acct.tok_sub'), `<div id="tokList"></div>
      <form class="acctinline" id="tokForm" autocomplete="off" style="margin-top:10px"><input id="tokName" placeholder="${esc(t('acct.tok_name'))}" aria-label="${esc(t('acct.tok_name'))}" maxlength="64" required> <select id="tokUser" aria-label="${esc(t('acct.user'))}">${users.users.map(u => `<option value="${esc(u)}">${esc(u)}</option>`).join('')}</select> <select id="tokScope" aria-label="${esc(t('acct.tok_scope'))}"><option value="read">${t('acct.tok_read')}</option><option value="write">${t('acct.tok_write')}</option></select> <button class="primary" type="submit">${t('acct.tok_make')}</button></form>
      <p id="tokMsg" style="font-size:var(--fs-5);margin:8px 0 0"></p><div id="tokOnce"></div>`) : ''}
  </div>`;
  const errText = c => t('acct.err_' + c) !== 'acct.err_' + c ? t('acct.err_' + c) : c;
  const say = (id, ok, text) => { const n = $(id); if (n) { n.style.color = ok ? 'var(--good)' : 'var(--crit)'; n.textContent = text; } };
  const pf = $('#pwForm');
  if (pf) pf.onsubmit = async e => {
    e.preventDefault();
    const old = m.must_change ? (sessionStorage.getItem('t66.old') || 'traffic66') : pf.old.value;
    if (pf.new.value !== pf.again.value) return say('#pwMsg', false, t('acct.err_mismatch'));
    const r = await fetch('/api/password', {method: 'POST', headers: {'Content-Type': 'application/json'}, body: JSON.stringify({old, new: pf.new.value})});
    const j = await r.json().catch(() => ({}));
    if (!r.ok) return say('#pwMsg', false, errText(j.code));
    sessionStorage.removeItem('t66.old');
    toast(t('acct.saved'));
    if (m.must_change) { me.must_change = false; go('overview'); } else render();
  };
  const putUser = async (user, password, reset = false) => {
    const r = await fetch('/api/users', {method: 'POST', headers: {'Content-Type': 'application/json'}, body: JSON.stringify({user, password, reset})});
    const j = await r.json().catch(() => ({}));
    if (!r.ok) { say('#userMsg', false, j.code === 'user_limit' ? t('acct.err_user_limit', {n: nf(j.limit)}) : errText(j.code)); return false; }
    toast(t('acct.added')); render(); return true;
  };
  const au = $('#addUser');
  if (au) au.onsubmit = e => { e.preventDefault(); putUser(au.user.value.trim(), au.pw.value); };
  el.querySelectorAll('[data-reset]').forEach(b => b.onclick = () => { const row = el.querySelector(`[data-resetrow="${CSS.escape(b.dataset.reset)}"]`); row.hidden = !row.hidden; });
  el.querySelectorAll('[data-resetform]').forEach(f => f.onsubmit = e => { e.preventDefault(); putUser(f.dataset.resetform, f.pw.value, true); });
  el.querySelectorAll('[data-udel]').forEach(b => b.onclick = async () => {
    if (!confirm(t('acct.confirm_del', {u: b.dataset.udel}))) return;
    const r = await fetch('/api/users?user=' + encodeURIComponent(b.dataset.udel), {method: 'DELETE'});
    const j = await r.json().catch(() => ({}));
    if (!r.ok) return say('#userMsg', false, errText(j.code));
    render();
  });
  const paintToks = list => {
    const n = $('#tokList');
    if (!n) return;
    n.innerHTML = list && list.length ? `<table class="accttable">${list.map(x => `<tr><td><b>${esc(x.name)}</b><br><span class="muted" style="font-size:var(--fs-4)">${esc(x.user)} · ${t(x.scope === 'write' ? 'acct.tok_write' : 'acct.tok_read')} · ${esc(t('acct.tok_created'))} ${esc(x.created)}${x.last_used ? ' · ' + esc(t('acct.tok_last')) + ' ' + esc(x.last_used) : ' · ' + esc(t('acct.tok_never'))}</span></td><td class="nw"><button class="btn" data-tokrev="${esc(x.id)}">${t('acct.tok_revoke')}</button></td></tr>`).join('')}</table>` : `<p class="muted" style="margin:0">${t('acct.tok_none')}</p>`;
    n.querySelectorAll('[data-tokrev]').forEach(b => b.onclick = async () => {
      const r = await fetch('/api/tokens?id=' + encodeURIComponent(b.dataset.tokrev), {method: 'DELETE'});
      const j = await r.json().catch(() => ({}));
      if (!r.ok) return say('#tokMsg', false, errText(j.code));
      say('#tokMsg', true, t('acct.tok_revoked'));
      const r2 = await fetch('/api/tokens');
      if (r2.ok) paintToks((await r2.json()).tokens || []);
    });
  };
  const tf = $('#tokForm');
  if (tf) {
    paintToks(toks);
    tf.onsubmit = async e => {
      e.preventDefault();
      const r = await fetch('/api/tokens', {method: 'POST', headers: {'Content-Type': 'application/json'}, body: JSON.stringify({name: $('#tokName').value.trim(), user: $('#tokUser').value, scope: $('#tokScope').value})});
      const j = await r.json().catch(() => ({}));
      if (!r.ok) return say('#tokMsg', false, errText(j.code));
      say('#tokMsg', true, t('acct.tok_made'));
      $('#tokOnce').innerHTML = `<p style="font-size:var(--fs-5);margin:8px 0 4px">${esc(t('acct.tok_once'))}</p><input readonly value="${esc(j.token)}" size="52" aria-label="${esc(t('acct.tok_once'))}">`;
      const ti = $('#tokOnce input');
      if (ti) ti.onclick = () => ti.select();
      $('#tokName').value = '';
      const r2 = await fetch('/api/tokens');
      if (r2.ok) paintToks((await r2.json()).tokens || []);
    };
  }
};

// Third-party authentication: signing people in from a directory (LDAP /
// Active Directory). A tab of the settings for administrators, present
// only in the builds that carry it (authAvail, from /api/ldap).
views.auth = async (el) => {
  if (!authAvail) { go('account'); return; }
  el.innerHTML = `${setTabs('auth')}<div class="grid"><div class="panel c12" id="ldapPanel"></div></div>`;
  await ldapPanel($('#ldapPanel'));
};

// Public lists an administrator can download and upload here. traffic66
// never fetches them itself: these are only the addresses, shown so nobody
// has to look them up. Checked to load as published (enrich/feeds_test.go).
const FEEDS = [
  ['Spamhaus DROP', 'https://www.spamhaus.org/drop/drop_v4.json', 'hijacked'],
  ['Spamhaus DROP IPv6', 'https://www.spamhaus.org/drop/drop_v6.json', 'hijacked'],
  ['Spamhaus ASN-DROP', 'https://www.spamhaus.org/drop/asndrop.json', 'hijacked'],
  ['abuse.ch Feodo Tracker', 'https://feodotracker.abuse.ch/downloads/ipblocklist_recommended.txt', 'c2'],
  ['FireHOL level 1', 'https://raw.githubusercontent.com/firehol/blocklist-ipsets/master/firehol_level1.netset', 'mixed'],
  ['Emerging Threats', 'https://rules.emergingthreats.net/blockrules/compromised-ips.txt', 'attack'],
  ['CINS Army', 'https://cinsscore.com/list/ci-badguys.txt', 'attack'],
  ['blocklist.de', 'https://lists.blocklist.de/lists/all.txt', 'attack'],
  ['DShield', 'https://feeds.dshield.org/block.txt', 'attack'],
  ['Tor exit nodes', 'https://check.torproject.org/torbulkexitlist', 'tor'],
];
function feedHints() {
  return `<details class="feeds" style="margin:0 0 12px"><summary>${esc(t('thr.feeds'))}</summary>
    <p class="muted" style="font-size:var(--fs-4);margin:6px 0">${esc(t('thr.feeds_note'))}</p>
    <table><tr><th>${esc(t('thr.col_name'))}</th><th>${esc(t('thr.col_cat'))}</th><th>${esc(t('thr.col_url'))}</th></tr>
    ${FEEDS.map(([n, u, c]) => `<tr><td class="nw">${esc(n)}</td><td class="nw">${esc(t('thr.cat.' + c))}</td><td style="word-break:break-all"><a href="${esc(u)}" target="_blank" rel="noopener noreferrer">${esc(u)}</a></td></tr>`).join('')}</table></details>`;
}
views.threats = async (el) => {
  const d = await api('threats', {limit: 66});
  const rows = d.rows || [], lists = d.lists || {};
  const outRows = rows.filter(r => r.extra.split('|')[1] === '1');
  const hosts = new Set(rows.map(r => r.extra.split('|')[1] === '2' ? r.key3 : r.key2));
  const sent = outRows.reduce((s, r) => s + r.wire, 0);
  const active = (d.list_info || []).filter(l => !l.expired);
  const nLists = active.length, nEntries = active.reduce((a, l) => a + l.entries, 0);
  const manage = admOnly(`<button class="btn sm" data-settab="geodb">${esc(t('thr.manage_link'))}</button>`);
  const where = t('nav.sources') + ' → ' + t('nav.geodb');
  el.innerHTML = `<div class="grid">
    <div class="panel c12"><div class="kpis" style="grid-template-columns:repeat(4,1fr)">
      <div class="kpi"><div class="lab">${t('thr.hosts')}</div><div class="n">${nf(hosts.size)}</div></div>
      <div class="kpi"><div class="lab">${t('thr.upload')}</div><div class="n ${sent ? 'up' : ''}">${fmtBytes(sent)}</div></div>
      <div class="kpi"><div class="lab">${t('thr.flows')}</div><div class="n">${nf(rows.reduce((s, r) => s + r.flows, 0))}</div></div>
      <div class="kpi"><div class="lab">${t('thr.lists')}</div><div class="n">${nf(nLists)}</div><div class="d muted">${esc(t('thr.entries', {n: nf(nEntries)}))} ${manage}</div></div>
    </div></div>
    ${panel('c12', t('thr.table'), t('thr.sub'), Object.keys(lists).length === 0 ? `<div class="empty">${esc(t('thr.no_lists', {where}))}</div>` : `<table><tr><th>${t('col.list')}</th><th>${t('col.client')}</th><th>${t('col.server')}</th><th>${t('col.country')}</th><th>${t('col.asn')}</th><th>${t('col.direction')}</th><th class="num">${t('col.traffic')}</th><th class="num">${t('col.flows')}</th></tr>
      ${rows.map(r => { const [cc, dir] = r.extra.split('|'); const out = dir === '1'; return `<tr><td>${status(out ? 'bad' : 'warn', r.key)}</td><td>${ipCell(r.key2)}</td><td>${ipCell(r.key3)}</td><td>${cc ? V('country', cc, country(cc)) : ''}</td><td>${r.asn ? `AS${r.asn}${r.org ? ` <span class="muted">${esc(r.org)}</span>` : ''}` : ''}</td><td class="${out ? 'up' : ''}">${t('dir.' + dir)}</td><td class="num ${out ? 'up' : ''}">${fmtBytes(r.wire)}</td><td class="num">${nf(r.flows)}</td></tr>`; }).join('') || `<tr><td colspan="8" class="empty">${t('thr.none')}</td></tr>`}</table>`)}
  </div>`;
};

// retroSearch runs one list over the stored flow records and shows the
// contacts it finds in box.
async function retroSearch(box, name) {
  box.hidden = false;
  box.innerHTML = `<div class="ph"><h2>${esc(t('thr.retro_title', {x: name}))}</h2></div><div class="empty">${esc(t('thr.retro_running'))}</div>`;
  box.scrollIntoView({block: 'nearest'});
  const r = await fetch('/api/threats/retro', {method: 'POST', headers: {'Content-Type': 'application/json'}, body: JSON.stringify({name})});
  const j = await r.json().catch(() => ({}));
  if (!box.isConnected) return;
  if (!r.ok) {
    box.innerHTML = `<div class="ph"><h2>${esc(t('thr.retro_title', {x: name}))}</h2></div><div class="verdict warn" style="margin:0">${esc(j.code === 'not_registered' ? t('pay.note') : failText(r, j))}</div>`;
    return;
  }
  const day = v => new Intl.DateTimeFormat(LANG, {dateStyle: 'medium'}).format(new Date(v));
  const at = v => new Intl.DateTimeFormat(LANG, {dateStyle: 'short', timeStyle: 'short'}).format(new Date(v));
  const rows = j.rows || [];
  box.innerHTML = `<div class="ph"><h2>${esc(t('thr.retro_title', {x: name}))}</h2><span class="sub">${esc(t('thr.retro_sub', {from: day(j.from)}))}</span></div>
    <p class="muted" style="font-size:var(--fs-4);margin:0 0 8px">${esc(t('thr.retro_sum', {n: nf(j.scanned), m: nf(j.listed)}))}${j.truncated ? ' ' + esc(t('thr.retro_trunc', {n: nf(j.listed)})) : ''}</p>
    ${rows.length ? `<table><tr><th>${t('col.client')}</th><th>${t('col.server')}</th><th>${t('col.country')}</th><th>${t('col.asn')}</th><th>${t('col.direction')}</th><th class="num">${t('col.traffic')}</th><th class="num">${t('col.flows')}</th><th>${t('thr.col_first')}</th><th>${t('thr.col_last')}</th></tr>
      ${rows.map(c => { const out = c.dir === 1; return `<tr><td>${ipCell(c.client)}</td><td>${ipCell(c.server)}</td><td>${c.cc ? V('country', c.cc, country(c.cc)) : ''}</td><td>${c.asn ? `AS${c.asn}${c.org ? ` <span class="muted">${esc(c.org)}</span>` : ''}` : ''}</td><td class="${out ? 'up' : ''}">${t('dir.' + c.dir)}</td><td class="num ${out ? 'up' : ''}">${fmtBytes(c.wire)}</td><td class="num">${nf(c.flows)}</td><td class="nw">${esc(at(c.first))}</td><td class="nw">${esc(at(c.last))}</td></tr>`; }).join('')}</table>`
    : `<div class="empty">${esc(t('thr.retro_none'))}</div>`}`;
}

// The threat lists and the trusted addresses, on the intelligence sources
// page beside the geo database.
async function threatPanels(host) {
  const [d, gp] = await Promise.all([fetch('/api/threats/lists').then(r => r.ok ? r.json() : null).catch(() => null),
    fetch('/api/geopolicy').then(r => r.ok ? r.json() : null).catch(() => null)]);
  if (!host.isConnected || !d) return;
  const q = sel => host.querySelector(sel);
  const lists = d.lists || [];
  const dt = v => v && !v.startsWith('0001') ? new Intl.DateTimeFormat(LANG, {dateStyle: 'medium', timeStyle: 'short'}).format(new Date(v)) : '';
  // an expiry is kept as the moment the last day is over
  const lastDay = v => { if (!v || v.startsWith('0001')) return ''; const x = new Date(new Date(v).getTime() - 1); return `${x.getFullYear()}-${String(x.getMonth() + 1).padStart(2, '0')}-${String(x.getDate()).padStart(2, '0')}`; };
  const dayFmt = v => { const s = lastDay(v); return s ? new Intl.DateTimeFormat(LANG, {dateStyle: 'medium'}).format(new Date(s + 'T00:00:00')) : ''; };
  const can = d.editable && adm();
  host.innerHTML = `${panel('c12', t('thr.manage'), t('thr.manage_sub'), `<p class="muted" style="font-size:var(--fs-4);margin:0 0 8px">${esc(t('thr.manual'))}</p>${can ? feedHints() : ''}
      <table><tr><th>${t('thr.col_name')}</th><th class="num">${t('thr.col_entries')}</th><th>${t('thr.col_uploaded')}</th><th>${t('thr.col_expires')}</th><th>${t('thr.col_state')}</th><th>${t('thr.col_note')}</th><th><span class="vh">#</span></th></tr>
      ${lists.map(l => `<tr><td>${esc(l.name)}${l.file ? ` <span class="muted">${esc(l.file)}</span>` : ''}</td><td class="num">${nf(l.entries)}</td><td class="nw">${esc(dt(l.uploaded))}</td><td class="nw">${esc(dayFmt(l.expires))}</td><td>${status(l.expired ? 'warn' : 'ok', t(l.expired ? 'thr.expired' : 'thr.active'))}</td><td>${esc(l.note || '')}</td>
        <td class="nw" style="text-align:end">${can ? `<button class="btn sm" data-thretro="${esc(l.name)}">${esc(t('thr.retro'))}</button> <button class="btn sm" data-thred="${esc(l.name)}">${esc(t('thr.edit'))}</button> <button class="btn sm danger" data-thrm="${esc(l.name)}">${esc(t('thr.remove'))}</button>` : ''}</td></tr>`).join('') || `<tr><td colspan="7" class="empty">${esc(t('thr.no_lists', {where: t('nav.sources') + ' → ' + t('nav.geodb')}))}</td></tr>`}</table>
      ${can ? `<div class="afbtns" style="justify-content:flex-start;margin-top:12px" id="thrOpenRow"><button class="primary" id="thrOpen">${esc(t('thr.import'))}</button></div>
      <div id="thrForm" hidden><h3 class="subhead">${esc(t('thr.import'))}</h3>
        <div class="slform">
          <div class="afield"><label for="thrName">${esc(t('thr.col_name'))}</label><input id="thrName" maxlength="40" placeholder="${esc(t('thr.name_ph'))}" spellcheck="false"></div>
          <div class="afield"><label for="thrExp">${esc(t('thr.expires_lab'))}</label><input type="date" id="thrExp"></div>
          <div class="afield slwide"><label for="thrNote">${esc(t('thr.col_note'))}</label><input id="thrNote" maxlength="200" placeholder="${esc(t('thr.note_ph'))}"></div>
        </div>
        <textarea class="inv thrtext" id="thrText" rows="4" spellcheck="false" placeholder="${esc(t('thr.paste_ph'))}"></textarea>
        <div style="display:flex;gap:10px;align-items:center;flex-wrap:wrap;margin-top:8px">
          <label class="btn" style="cursor:pointer">${esc(t('thr.file'))}<input type="file" id="thrFile" accept=".txt,.csv,.tsv,.netset,.list,text/plain,text/csv" hidden></label><span id="thrFileName" class="muted" style="font-size:var(--fs-4)"></span>
          <span style="flex:1"></span>
          <button class="btn" id="thrCancel">${esc(t('nm.cancel'))}</button><button class="primary" id="thrGo">${esc(t('thr.import_btn'))}</button></div>
        <div style="display:flex;justify-content:space-between;gap:10px;margin-top:6px"><span class="muted" style="font-size:var(--fs-4)">${esc(t('thr.edit_hint'))}</span><span id="thrMsg" style="font-size:var(--fs-5)"></span></div>
      </div>` : ''}`)}
    <div class="panel c12" id="thrRetro" hidden></div>
    ${panel('c6', t('thr.trusted'), '', `<p class="muted" style="font-size:var(--fs-4);margin:0 0 8px">${esc(t('thr.trusted_sub'))}</p><textarea class="inv thrtext" id="trText" rows="3" spellcheck="false" placeholder="${esc(t('thr.trusted_ph'))}"${can ? '' : ' readonly'}>${esc(d.trusted || '')}</textarea>
      ${can ? `<div style="display:flex;gap:10px;align-items:center;justify-content:flex-end;margin-top:8px"><span id="trMsg" style="font-size:var(--fs-5)"></span><button class="primary" id="trGo">${esc(t('acct.save'))}</button></div>` : ''}`)}
    ${gp ? panel('c6', t('geo.policy'), '', `<p class="muted" style="font-size:var(--fs-4);margin:0 0 8px">${esc(t('geo.policy_sub'))}</p>
      ${paid() ? '' : `<div class="verdict warn" style="margin:0 0 8px">${esc(t('pay.note'))}</div>`}
      <div class="afield"><input id="gpText" value="${esc((gp.countries || []).join(', '))}" placeholder="${esc(t('geo.policy_ph'))}" spellcheck="false"${can && paid() && gp.editable ? '' : ' disabled'}></div>
      <p class="muted" id="gpNames" style="font-size:var(--fs-4);margin:6px 0 0"></p>
      ${can && paid() && gp.editable ? `<div style="display:flex;gap:10px;align-items:center;justify-content:flex-end;margin-top:8px"><span id="gpMsg" style="font-size:var(--fs-5)"></span><button class="primary" id="gpGo">${esc(t('acct.save'))}</button></div>` : ''}`) : ''}`;
  const gpNames = () => { const i = q('#gpText'), o = q('#gpNames'); if (!i || !o) return;
    const cs = i.value.split(/[\s,;]+/).map(x => x.trim().toUpperCase()).filter(Boolean);
    o.textContent = cs.length ? cs.map(c => /^[A-Z]{2}$/.test(c) ? country(c) : c).join('、') : t('geo.policy_none'); };
  gpNames();
  if (q('#gpText')) q('#gpText').oninput = gpNames;
  if (q('#gpGo')) q('#gpGo').onclick = async () => {
    const msg = q('#gpMsg');
    const r = await fetch('/api/geopolicy', {method: 'POST', headers: {'Content-Type': 'application/json'}, body: JSON.stringify({countries: [q('#gpText').value]})});
    const j = await r.json().catch(() => ({}));
    if (!r.ok) { msg.style.color = 'var(--crit)'; msg.textContent = j.code === 'not_registered' ? t('pay.note') : failText(r, j); return; }
    q('#gpText').value = (j.countries || []).join(', '); gpNames();
    msg.style.color = 'var(--good)'; msg.textContent = t('geo.policy_saved', {n: nf((j.countries || []).length)});
  };
  if (!can) return;
  const again = () => threatPanels(host);
  host.querySelectorAll('[data-thretro]').forEach(b => b.onclick = () => retroSearch(q('#thrRetro'), b.dataset.thretro));
  host.querySelectorAll('[data-thrm]').forEach(b => b.onclick = async () => {
    if (!confirm(t('thr.confirm_rm', {x: b.dataset.thrm}))) return;
    const r = await fetch('/api/threats/lists?name=' + encodeURIComponent(b.dataset.thrm), {method: 'DELETE'});
    if (!r.ok) { const j = await r.json().catch(() => ({})); toast(failText(r, j)); return; }
    again();
  });
  const openForm = on => { q('#thrForm').hidden = !on; q('#thrOpenRow').hidden = on; };
  q('#thrOpen').onclick = () => { openForm(true); q('#thrName').focus(); };
  q('#thrCancel').onclick = () => openForm(false);
  host.querySelectorAll('[data-thred]').forEach(b => b.onclick = () => {
    const l = lists.find(x => x.name === b.dataset.thred); if (!l) return;
    openForm(true);
    q('#thrName').value = l.name; q('#thrNote').value = l.note || ''; q('#thrExp').value = lastDay(l.expires);
    q('#thrName').scrollIntoView({block: 'center'}); q('#thrNote').focus();
  });
  let fromFile = '', fileName = '';
  q('#thrFile').onchange = async () => {
    const f = q('#thrFile').files[0]; if (!f) return;
    fromFile = await f.text(); fileName = f.name;
    q('#thrFileName').textContent = f.name;
    // a list is usually called what its file is called
    if (!q('#thrName').value) q('#thrName').value = f.name.replace(/\.[^.]*$/, '').replace(/[^A-Za-z0-9._-]+/g, '-').replace(/^[^A-Za-z0-9]+/, '').slice(0, 40);
  };
  q('#thrGo').onclick = async () => {
    const msg = q('#thrMsg'), pasted = q('#thrText').value.trim();
    const text = pasted || fromFile;
    const r = await fetch('/api/threats/lists', {method: 'POST', headers: {'Content-Type': 'application/json'},
      body: JSON.stringify({name: q('#thrName').value.trim(), text, note: q('#thrNote').value, expires: q('#thrExp').value, file: pasted ? '' : fileName})});
    const j = await r.json().catch(() => ({}));
    if (!r.ok) { msg.style.color = 'var(--crit)'; msg.textContent = failText(r, j); return; }
    toast(text ? t('thr.imported', {n: nf(j.entries), x: j.name}) + (j.skipped ? ' ' + t('thr.skipped', {n: nf(j.skipped)}) : '') : t('acct.saved'));
    await again();
    // a new list is run over what is already stored
    if (text && paid()) { const box = host.querySelector('#thrRetro'); if (box) retroSearch(box, j.name); }
  };
  q('#trGo').onclick = async () => {
    const msg = q('#trMsg');
    const r = await fetch('/api/threats/trusted', {method: 'POST', headers: {'Content-Type': 'application/json'}, body: JSON.stringify({text: q('#trText').value})});
    const j = await r.json().catch(() => ({}));
    if (!r.ok) { msg.style.color = 'var(--crit)'; msg.textContent = failText(r, j); return; }
    msg.style.color = 'var(--good)'; msg.textContent = t('thr.trusted_saved', {n: nf(j.trusted_entries)});
  };
}

const REC_COLS = [['time', 1], ['client', 1], ['cport', 1], ['server', 1], ['port', 1], ['proto', 1], ['app', 1], ['country', 1], ['encap', 1], ['traffic', 1], ['packets', 1], ['device', 1],
  ['in_if', 0], ['out_if', 0], ['vlan', 0], ['flags', 0], ['sampling', 0], ['asn', 0], ['direction', 0], ['list', 0]];
function recCols() {
  try { const s = JSON.parse(localStorage.getItem('t66.cols') || 'null'); if (Array.isArray(s)) return new Set(s); } catch (e) {}
  return new Set(REC_COLS.filter(c => c[1]).map(c => c[0]));
}
const tcpFlags = f => ['FIN', 'SYN', 'RST', 'PSH', 'ACK', 'URG'].filter((_, i) => f & (1 << i)).join(' ');
views.records = async (el) => {
  const key = state.r + JSON.stringify(state.f);
  if (state.rk !== key) { state.rk = key; state.rp = 0; }
  const per = state.rps || 50, page = state.rp || 0;
  const live = state.rl && !inSB();
  const d = await api('records', {limit: per, offset: page * per, stats: 1, ...(live ? {range: '15m'} : {})});
  const rows = d.rows || [], on = recCols(), total = d.total || 0, flows = d.flows ?? total, pages = Math.max(1, Math.ceil(total / per));
  const cols = REC_COLS.filter(c => on.has(c[0])).map(c => c[0]);
  const cell = (c, r) => ({
    time: `<span class="muted nw">${new Intl.DateTimeFormat(LANG, {hour: '2-digit', minute: '2-digit', second: '2-digit'}).format(new Date(r.ts))}</span>`,
    client: ipCell(r.client), cport: `<span class="muted">${r.cport || ''}</span>`, server: ipCell(r.server),
    port: r.port ? V('port', r.port + '/' + (r.proto === 6 ? 'tcp' : r.proto === 17 ? 'udp' : r.proto), r.port) : '—', proto: V('proto', r.proto, proto(r.proto)), app: V('app', r.app, r.app),
    country: r.dir === 3 ? `<span class="muted">${t('internal')}</span>` : (r.cc ? V('country', r.cc, country(r.cc)) : '—'),
    encap: r.encap ? V('encap', r.encap, ENCAP[r.encap]) : '<span class="muted">—</span>', traffic: fmtBytes(r.wire), packets: nf(r.pkts),
    device: ipCell(r.exporter, 'exporter'), in_if: r.in_if || '', out_if: r.out_if || '', vlan: r.vlan ? V('vlan', r.vlan, r.vlan) : '',
    flags: r.proto === 6 ? `<span class="muted">${tcpFlags(r.tcp_flags)}</span>` : '', sampling: r.mult > 1 ? '1:' + nf(r.mult) : '1:1',
    asn: r.asn ? V('asn', r.asn, 'AS' + r.asn) : '', direction: t('dir.' + r.dir), list: r.threat ? status('bad', r.threat) : ''
  })[c];
  const num = new Set(['cport', 'port', 'traffic', 'packets', 'in_if', 'out_if', 'sampling']);
  const pager = `<div class="pager"><label>${t('rec.per_page')} <select id="recPer">${[50, 100, 200].map(n => `<option ${n === per ? 'selected' : ''}>${n}</option>`).join('')}</select></label>
      <span>${esc(t('rec.range', {a: nf(total ? page * per + 1 : 0), b: nf(Math.min(total, page * per + rows.length)), n: nf(total)}))}</span>
      <button class="btn" id="recPrev" ${page ? '' : 'disabled'}>‹ ${t('rec.prev')}</button><button class="btn" id="recNext" ${page + 1 < pages ? '' : 'disabled'}>${t('rec.next')} ›</button></div>`;
  el.innerHTML = `<div class="panel" style="margin-bottom:16px"><div class="rechead"><div class="kpi"><div class="lab">${t('rec.flows')}</div><div class="n big">${nf(flows)}</div><div class="d muted">${esc(t('rec.in', {r: live ? t('range.15m') : rangeLabel()}))}${live ? ' · ' + esc(t('rec.live')) : ''}${flows !== total ? '<br>' + esc(t('rec.rows', {n: nf(total)})) : ''}</div>${!live && !inSB() ? `<button class="btn" id="recLive" style="margin-top:8px">${t('rec.go_live')}</button>` : ''}</div>
      <div class="chart" id="chRec" style="height:150px" aria-label="${esc(t('rec.title'))}"></div></div></div>
    <div class="panel"><div class="ph"><h2>${t('rec.title')}</h2><span class="sub">${esc(t('rec.sorted'))}${d.source === 'rollup_only' ? ` · ${esc(t('rec.rollup_only'))}` : d.detail_from ? ` · ${esc(t('rec.detail_from', {d: new Intl.DateTimeFormat(LANG, {month: '2-digit', day: '2-digit', hour: '2-digit', minute: '2-digit'}).format(new Date(d.detail_from))}))}` : ''}</span>
      <div class="cols"><button class="btn" id="colBtn">${t('rec.columns')}</button><div class="menu" id="colMenu" hidden>${REC_COLS.map(c => `<label><input type="checkbox" value="${c[0]}" ${on.has(c[0]) ? 'checked' : ''}>${t('rc.' + c[0])}</label>`).join('')}</div></div></div>
    <div style="overflow-x:auto"><table><tr>${cols.map(c => `<th class="${num.has(c) ? 'num' : ''}">${t('rc.' + c)}</th>`).join('')}</tr>
    ${rows.map(r => `<tr>${cols.map(c => `<td class="${num.has(c) ? 'num' : ''}">${cell(c, r)}</td>`).join('')}</tr>`).join('') || `<tr><td colspan="${cols.length}" class="empty">${emptyText()}</td></tr>`}</table></div>${pager}</div>`;
  if (d.hist) barChart($('#chRec'), d.hist.times, d.hist.values[0], v => t('rec.n_flows', {n: nf(v)}));
  $('#recPer').onchange = e => { state.rps = +e.target.value; state.rp = 0; render(); };
  if ($('#recLive')) $('#recLive').onclick = () => { state.rl = true; state.rp = 0; render(); };
  $('#recPrev').onclick = () => { state.rp = Math.max(0, page - 1); render(); };
  $('#recNext').onclick = () => { state.rp = page + 1; render(); };
  $('#colBtn').onclick = e => { e.stopPropagation(); $('#colMenu').hidden = !$('#colMenu').hidden; };
  $('#colMenu').onchange = () => {
    const sel = [...$('#colMenu').querySelectorAll('input:checked')].map(i => i.value);
    try { localStorage.setItem('t66.cols', JSON.stringify(sel)); } catch (e) {}
    render();
  };
};

function ifName(f) { return f.name || ((f.device || f.exporter) + ' #' + f.ifindex); }
// ifDev is an interface's worst deviation over the directions that have
// flows to compare, or null when no direction has any.
function ifDev(f) {
  const d = [f.in_no_flow ? null : Math.abs(f.in_dev), f.out_no_flow ? null : Math.abs(f.out_dev)].filter(v => v != null);
  return d.length ? Math.max(...d) : null;
}
// ok, warn, noflow (counters but no flows: an export problem, not a
// deviation, and not ranked as one), or null without counters
function devKind(f) {
  if (!f.has_counters) return null;
  const dv = ifDev(f);
  if (dv != null && dv > Math.max(0.02, 2 * (f.stat_err || 0))) return 'warn';
  if (f.in_no_flow || f.out_no_flow) return 'noflow';
  return 'ok';
}
// Interface check: the selected interface's traffic in both directions
// (ingress green, egress blue) in bits/s and packets/s, the list of
// interfaces, and flow numbers next to the interface counters.
const IF_IN = 'var(--c3)', IF_OUT = 'var(--c1)';
function ifVerdict(r, rc, dirIn) {
  const dev = dirIn ? r.in_dev : r.out_dev, err = dirIn ? r.in_stat_err : r.out_stat_err;
  if (!r.has_counters) return {text: t('if.no_counters'), kind: 'none', dev, err};
  if (dirIn ? r.in_no_flow : r.out_no_flow) return {text: t('if.no_flow'), kind: 'noflow', dev, err};
  if (Math.abs(dev) <= Math.max(0.02, 2 * err)) return {text: t('if.ok', {dev: fmtPct(dev), err: '±' + nf(err * 100, 1) + '%'}), kind: 'ok', dev, err};
  const causes = [], src = rc.source;
  if (src && src.lost_pct >= 0.5) causes.push(t('cause.loss', {p: nf(src.lost_pct, 1) + '%'}));
  if (src && src.sampling_state === 'waiting') causes.push(t('cause.sampling'));
  if (dev < 0) causes.push(t('cause.unsampled_iface'));
  if (dev > 0) causes.push(t('cause.dup'));
  return {text: t(dev < 0 ? 'if.low' : 'if.high', {dev: nf(Math.abs(dev) * 100, 1) + '%', causes: causes.join('; ')}), kind: 'warn', dev, err};
}
views.ifaces = async (el) => {
  if (!paid()) return paidPage(el, 'ifaces');
  const d = await api('ifaces');
  (d.ifaces || []).forEach(f => ifaceNames.set(f.exporter + '/' + f.ifindex, ifName(f) + ' · ' + (f.device || f.exporter)));
  // only the interfaces flows were sampled on: the other ends of those
  // flows hold no more than what passed the sampled ones, and listing them
  // reads as interfaces that were not configured
  const sampled = (d.ifaces || []).filter(f => !f.peer);
  const list = (sampled.length ? sampled : d.ifaces || []).slice().sort((a, b) => (!!a.peer - !!b.peer) || (!!b.has_counters - !!a.has_counters) || ((devKind(b) === 'warn') - (devKind(a) === 'warn')));
  const keyOf = f => f.exporter + '/' + f.ifindex;
  // with several devices the list groups by device (a stable sort: the
  // problems-first order above holds inside each device)
  const multiDev = new Set(list.map(f => f.device || f.exporter)).size > 1;
  if (multiDev) list.sort((a, b) => String(a.device || a.exporter).localeCompare(String(b.device || b.exporter)));
  if (!list.length) {
    // local capture has no device interfaces or counters to compare with
    const src = await api('sources').catch(() => ({}));
    const capOnly = (src.captures || []).length && !(src.sources || []).length;
    el.innerHTML = `<div class="panel"><div class="empty">${esc(t(capOnly ? 'if.capture_only' : 'empty.nodata'))}</div></div>`;
    return;
  }
  if (!state.ifc || !list.some(f => f.exporter === state.ifc.exporter && f.ifindex === state.ifc.ifindex)) { const d = list.find(f => f.default) || list.find(f => !f.peer) || list[0]; state.ifc = {exporter: d.exporter, ifindex: d.ifindex}; }
  const key = state.ifc.exporter + '/' + state.ifc.ifindex, sel = list.find(f => f.exporter === state.ifc.exporter && f.ifindex === state.ifc.ifindex);
  // one device's interface: count everything it saw, also traffic another device reported too
  const fil = [...state.f, {f: 'iface', v: key, neg: false}];
  // The subtraction scope: interfaces a checkbox took out of the
  // selection. The selection's figures are computed from the included
  // set, so what is left out is exactly what is not counted — and rows
  // with no interface on either side belong to no interface and drop
  // out of a scoped view entirely.
  const excl = new Set((state.ifx || []).filter(k => list.some(f => keyOf(f) === k)));
  const incl = list.filter(f => !excl.has(keyOf(f)));
  // The selection's chart is there whenever the device has several
  // interfaces, merged (one line in, one out: the sum of the selection) or
  // separate (one line for each interface). Separate lines are drawn for
  // up to SPLIT_MAX interfaces; the merged line is always the sum of them.
  const SPLIT_MAX = 20;
  const showScope = list.length > 1 && incl.length > 0;
  const canSplit = incl.length > 1 && incl.length <= SPLIT_MAX;
  const split = !!state.ifsplit && canSplit;
  let scopeData = null;
  if (showScope) {
    const sf = [...state.f, {f: 'ifscope', v: incl.map(keyOf).join(','), neg: false}];
    const none = Promise.resolve(null);
    const [load, sin, sout, sov, tapps, tcli] = await Promise.all([
      split ? none : api('series', {by: 'ifload'}, sf).catch(() => null),
      split ? api('series', {by: 'ifsplit', dir: 'in'}, sf).catch(() => null) : none,
      split ? api('series', {by: 'ifsplit', dir: 'out'}, sf).catch(() => null) : none,
      excl.size ? api('overview', {}, sf).catch(() => null) : none,
      excl.size ? api('topn', {dim: 'app', limit: 8}, sf).catch(() => null) : none,
      excl.size ? api('topn', {dim: 'client', limit: 8}, sf).catch(() => null) : none]);
    scopeData = {load, sin, sout, sov, tapps, tcli};
  }
  const topTable = (rows, cell) => `<table class="talk"><tr><th><span class="vh">#</span></th><th></th><th class="num">${t('col.traffic')}</th><th class="num">${t('col.pkts')}</th><th class="num">${t('col.flows')}</th></tr>
    ${(rows || []).map((r, i) => `<tr><td class="rank">${i + 1}</td><td>${cell(r.key)}</td><td class="num">${fmtBytes(r.wire)}</td><td class="num">${nf(r.pkts)}</td><td class="num">${nf(r.flows)}</td></tr>`).join('') || `<tr><td colspan="5" class="empty">${esc(t('empty.nodata'))}</td></tr>`}</table>`;
  const [ri, ro, pi, po, rc] = await Promise.all([['if_in', 'wire'], ['if_out', 'wire'], ['if_in', 'pkts'], ['if_out', 'pkts']].map(([by, measure]) => api('series', {by, measure, top: 20, dup: 1}, fil))
    .concat([api('recon', {exporter: state.ifc.exporter, ifindex: state.ifc.ifindex})]));
  // the overview's bandwidth chart, on top of the page, with the same
  // total / inbound / outbound switch the overview itself has
  const ov = await api('overview').catch(() => null);
  const ifod = ['inbound', 'outbound'].includes(state.ifod) ? state.ifod : '';
  let os = ov?.series || {times: [], names: [], values: []};
  if (ifod) {
    // in and out of the interface being inspected, the way the overview
    // reads them: the address-based direction is empty on a network whose
    // own ranges are not in the inventory, and then the chart said
    // "not yet" for ever
    const ds = await api('series', {by: 'app', measure: 'wire', top: 8, dup: 1}, [...state.f, {f: ifod === 'inbound' ? 'iface_in' : 'iface_out', v: key, neg: false}]).catch(() => null);
    if (ds) os = ds;
  }
  const oAreas = os.names.map((n, i) => ({name: appLabel(n), color: color(i, n), data: os.values[i]}));
  const oLines = !ifod && ov?.baseline && ov.basis ? [{name: baseText(ov, 'line'), color: 'var(--base)', dash: true, keep: true, data: ov.baseline}] : [];
  const pick = s => { const i = (s.names || []).indexOf(key); return i < 0 ? (s.times || []).map(() => 0) : s.values[i]; };
  const name = `${ifName(sel)} · ${sel.device || sel.exporter}`;
  const r = rc.recon || {}, ctr = !!r.has_counters;
  const leg = withCtr => `<div class="legend"><span><i style="background:${IF_IN}"></i>${t('if.in')}</span><span><i style="background:${IF_OUT}"></i>${t('if.out')}</span>${withCtr ? `<span><i class="line dash" style="border-top:2px dashed var(--ink-2);background:none"></i>${t('if.counter')}</span>` : ''}</div>`;
  el.innerHTML = `<div class="grid" style="margin-bottom:16px"><div class="panel c12"><div class="ph"><h2>${t({'': 'ov.bw_all', inbound: 'ov.bw_in', outbound: 'ov.bw_out'}[ifod])}</h2><span class="sub">${ifod ? esc(name) : oLines.length ? esc(baseText(ov, 'sub')) : ''}</span>
      <div class="seg" role="group" style="margin-inline-start:auto">${[['', 'ov.dir_total'], ['inbound', 'if.in'], ['outbound', 'if.out']].map(([k, l]) => `<button data-ifod="${k}" aria-pressed="${ifod === k}">${t(l)}</button>`).join('')}</div></div>
      <div class="chart" id="ifTot" style="height:250px" aria-label="${esc(t('ov.bw_title'))}"></div>
      <div class="legend">${oAreas.map((a, i) => `<span><i style="background:${a.color}"></i>${os.names[i] === '__other__' ? esc(a.name) : V('app', os.names[i], a.name)}</span>`).join('')}</div></div></div>
    <div class="grid" style="margin-bottom:16px">
    ${panel('c12', `${esc(name)} · ${t('ch.bps')}`, sel.peer ? esc(t('if.peer_note')) : '', `<div class="chart" id="ifB" style="height:270px" aria-label="${esc(t('ch.bps'))}"></div>${leg(ctr)}`)}
    ${panel('c12', `${esc(name)} · ${t('ch.pps')}`, '', `<div class="chart" id="ifP" style="height:270px" aria-label="${esc(t('ch.pps'))}"></div>${leg(false)}`)}</div>
    <div class="grid">
    ${panel('c4', t('if.title'), t('if.sub'), `<div class="iflist">${list.map((f, i) => {
      const k = devKind(f), cur = f.exporter === state.ifc.exporter && f.ifindex === state.ifc.ifindex, id = esc(f.exporter + '/' + f.ifindex);
      const head = f.peer && !list[i - 1]?.peer ? `<div class="ifpeers">${esc(t('if.peers'))}</div>` : '';
      const devHead = multiDev && (i === 0 || (list[i - 1].device || list[i - 1].exporter) !== (f.device || f.exporter)) ? `<div class="ifdev">${esc(f.device || f.exporter)}</div>` : '';
      return `${devHead}${head}<div class="ifrow${f.peer ? ' peer' : ''}"><input type="checkbox" class="ifpick" data-pick="${id}" ${excl.has(keyOf(f)) ? '' : 'checked'} aria-label="${esc(t('if.scope_pick'))} ${esc(ifName(f))}"><button data-e="${esc(f.exporter)}" data-i="${f.ifindex}" aria-current="${cur}"><span>${esc(ifName(f))}${f.tag ? `<span class="iftag">${esc(f.tag)}</span>` : ''}<br><span class="muted" style="font-size:var(--fs-4)">${esc(f.device || f.exporter)} · ${f.ifindex}</span></span>${k === 'noflow' && ifDev(f) == null ? `<span class="muted" style="font-size:var(--fs-4)">${t('if.no_flow_short')}</span>` : k ? status(k === 'noflow' ? 'ok' : k, nf(ifDev(f) * 100, 1) + '%') : `<span class="muted" style="font-size:var(--fs-4)">${t('if.no_ctr_short')}</span>`}</button>
        ${f.peer && !f.default || !adm() ? '' : `<button class="ifstar ${f.default ? 'on' : ''}" data-star="${id}" title="${esc(t(f.default ? 'if.is_default' : 'if.set_default'))}" aria-label="${esc(t('if.set_default'))}">${f.default ? '★' : '☆'}</button>`}${admOnly(`<button class="ifedit" data-edit="${id}" title="${esc(t('if.rename'))}" aria-label="${esc(t('if.rename'))}">✎</button>`)}</div>
        ${admOnly(`<form class="ifform" data-form="${id}" hidden><input name="name" value="${esc(f.name || '')}" placeholder="${esc(t('if.name_ph'))}"><input name="tag" value="${esc(f.tag || '')}" placeholder="${esc(t('if.tag_ph'))}"><button class="btn primary" type="submit">${t('if.save')}</button><button class="btn" type="button" data-cancel>${t('nm.cancel')}</button></form>`)}`;
    }).join('')}</div>`)}
    <div class="panel c8" id="recon"></div></div>
    ${showScope || excl.size ? `<div class="grid" style="margin-top:16px">
    ${panel('c12', t('if.scope_title'), t('if.scope_sel', {x: incl.length, y: list.length}), incl.length ? `
      <div class="seg" role="group" style="margin-bottom:10px">${[['0', 'if.merged'], ['1', 'if.split']].map(([k, l]) => `<button data-ifsplit="${k}" aria-pressed="${(k === '1') === split}"${k === '1' && !canSplit ? ' disabled' : ''}>${t(l)}</button>`).join('')}</div>
      ${state.ifsplit && incl.length > SPLIT_MAX ? `<p class="muted" style="font-size:var(--fs-4);margin:0 0 8px">${esc(t('if.split_many', {n: SPLIT_MAX}))}</p>` : ''}
      ${split ? `<div class="sub" style="margin:0 0 4px"><i style="display:inline-block;width:10px;height:10px;border-radius:50%;background:${IF_IN};margin-inline-end:6px"></i>${esc(t('if.in'))}</div>
        <div class="chart" id="ifLoadIn" style="height:230px" aria-label="${esc(t('if.in'))}"></div>
        <div class="sub" style="margin:10px 0 4px"><i style="display:inline-block;width:10px;height:10px;border-radius:50%;background:${IF_OUT};margin-inline-end:6px"></i>${esc(t('if.out'))}</div>
        <div class="chart" id="ifLoadOut" style="height:230px" aria-label="${esc(t('if.out'))}"></div>
        <div class="legend">${incl.map((f, i) => `<span><i style="background:${color(i)}"></i>${esc(ifName(f))}${multiDev ? ' · ' + esc(f.device || f.exporter) : ''}</span>`).join('')}</div>`
      : `<div class="chart" id="ifLoad" style="height:250px" aria-label="${esc(t('if.scope_title'))}"></div>${leg(false)}`}
      <div class="scopebar"><span class="muted">${scopeData?.sov ? `${fmtBytes(scopeData.sov.totals.wire)} · ${nf(scopeData.sov.totals.pkts)} ${t('col.pkts')} · ${nf(scopeData.sov.totals.flows)} ${t('col.flows')}` : ''}</span><span class="scopebtns">${excl.size ? `<button class="btn sm" data-scope-solo>${t('if.scope_solo')}</button> <button class="btn sm" data-scope-all>${t('if.scope_all')}</button>` : `<button class="btn sm" data-scope-solo>${t('if.scope_solo')}</button>`}</span></div>` : `<div class="empty">${esc(t('empty.nodata'))}</div><div class="scopebar"><span class="scopebtns"><button class="btn sm" data-scope-all>${t('if.scope_all')}</button></span></div>`)}
    ${excl.size && incl.length ? panel('c6', t('dim.app'), '', topTable(scopeData?.tapps?.rows, k => esc(appLabel(k)))) + panel('c6', t('dim.client'), '', topTable(scopeData?.tcli?.rows, k => ipCell(k, 'client'))) : ''}
    </div>` : ''}`;
  // the device counters as dashed lines over the flow estimate: each counter
  // interval holds until the next one
  const onTimes = (times, vals) => { let j = -1; return times.map(x => { while (j + 1 < r.times.length && r.times[j + 1] <= x) j++; return j < 0 || vals == null ? null : vals[j]; }); };
  const lb = [{name: t('if.in'), color: IF_IN, data: pick(ri), fill: true}, {name: t('if.out'), color: IF_OUT, data: pick(ro), fill: true}];
  if (ctr && r.times && r.times.length) lb.push({name: t('if.in') + ' · ' + t('if.counter'), color: IF_IN, dash: true, keep: true, data: onTimes(ri.times, r.in_counter)},
    {name: t('if.out') + ' · ' + t('if.counter'), color: IF_OUT, dash: true, keep: true, data: onTimes(ri.times, r.out_counter)});
  tsChart($('#ifTot'), {times: os.times, areas: oAreas, lines: oLines, settledTo: os.settled_to, dataFrom: os.data_from,
    empty: ifod ? esc(t('ov.dir_empty', {if: ifName(sel), d: t(ifod === 'inbound' ? 'if.in' : 'if.out')})) : ''});
  tsChart($('#ifB'), {times: ri.times, settledTo: ri.settled_to, dataFrom: ri.data_from, lines: lb});
  tsChart($('#ifP'), {times: pi.times, settledTo: pi.settled_to, dataFrom: pi.data_from, fmtY: fmtAxisBps, fmtV: fmtPps, lines: [{name: t('if.in'), color: IF_IN, data: pick(pi), fill: true}, {name: t('if.out'), color: IF_OUT, data: pick(po), fill: true}]});
  el.querySelectorAll('[data-ifod]').forEach(b => b.onclick = () => { state.ifod = b.dataset.ifod; render(); });
  el.querySelectorAll('.iflist button[data-e]').forEach(b => b.onclick = () => { state.ifc = {exporter: b.dataset.e, ifindex: +b.dataset.i}; render(); });
  // name, tag and default: written to the names (iface line) at once
  const saveIf = async (id, body) => {
    const [exporter, idx] = [id.slice(0, id.lastIndexOf('/')), +id.slice(id.lastIndexOf('/') + 1)];
    const res = await fetch('/api/iface', {method: 'POST', headers: {'Content-Type': 'application/json'}, body: JSON.stringify({exporter, ifindex: idx, ...body})});
    if (!res.ok) { const j = await res.json().catch(() => ({})); toast(failText(res, j)); return; }
    ifList = null; render();
  };
  const ifOf = id => list.find(f => f.exporter + '/' + f.ifindex === id) || {};
  el.querySelectorAll('[data-star]').forEach(b => b.onclick = () => { const f = ifOf(b.dataset.star); saveIf(b.dataset.star, {name: f.name || '', tag: f.tag || '', default: !f.default}); });
  el.querySelectorAll('[data-edit]').forEach(b => b.onclick = () => { const fm = el.querySelector(`[data-form="${b.dataset.edit}"]`); fm.hidden = !fm.hidden; if (!fm.hidden) fm.name.focus(); });
  el.querySelectorAll('[data-form]').forEach(fm => {
    fm.querySelector('[data-cancel]').onclick = () => { fm.hidden = true; };
    fm.onsubmit = e => { e.preventDefault(); const f = ifOf(fm.dataset.form); saveIf(fm.dataset.form, {name: fm.name.value, tag: fm.tag.value, default: !!f.default}); };
  });

  // the selection's load: what came in through the included interfaces
  // and what went out through them — the traversal sums the counters
  // keep, so the line can be compared with them
  if (showScope && !split && scopeData?.load) {
    const ld = scopeData.load;
    tsChart($('#ifLoad'), {times: ld.times, settledTo: ld.settled_to, dataFrom: ld.data_from, lines: [{name: t('if.in'), color: IF_IN, data: ld.values[0], fill: true}, {name: t('if.out'), color: IF_OUT, data: ld.values[1], fill: true}]});
  }
  // separate: one line for each interface, the same color in both charts
  if (showScope && split) {
    const lineOf = (sd, f, i) => ({name: ifName(f) + (multiDev ? ' · ' + (f.device || f.exporter) : ''), color: color(i), data: sd.values[sd.names.indexOf(keyOf(f))]});
    [['#ifLoadIn', scopeData.sin], ['#ifLoadOut', scopeData.sout]].forEach(([id, sd]) => {
      if (!sd || !$(id)) return;
      tsChart($(id), {times: sd.times, settledTo: sd.settled_to, dataFrom: sd.data_from,
        lines: incl.map((f, i) => lineOf(sd, f, i)).filter(l => l.data)});
    });
  }
  el.querySelectorAll('[data-ifsplit]').forEach(b => b.onclick = () => { state.ifsplit = b.dataset.ifsplit === '1'; render(); });
  el.querySelectorAll('[data-pick]').forEach(cb => cb.onchange = () => { const s = new Set(state.ifx || []); if (cb.checked) s.delete(cb.dataset.pick); else s.add(cb.dataset.pick); state.ifx = [...s]; render(); });
  const allBtn = el.querySelector('[data-scope-all]');
  if (allBtn) allBtn.onclick = () => { state.ifx = []; render(); };
  const soloBtn = el.querySelector('[data-scope-solo]');
  if (soloBtn) soloBtn.onclick = () => { state.ifx = list.filter(f => keyOf(f) !== key).map(keyOf); render(); };

  const vin = ifVerdict(r, rc, true), vout = ifVerdict(r, rc, false);
  const head = v => ctr && v.kind !== 'noflow' ? t('if.dev', {v: fmtPct(v.dev)}) : '—';
  const vk = [vin, vout].some(v => v.kind === 'warn') ? 'warn' : [vin, vout].some(v => v.kind === 'noflow') ? 'noflow' : [vin, vout].every(v => v.kind === 'none') ? 'none' : '';
  $('#recon').innerHTML = `<div class="ph"><div><div class="sub">${esc(name)} · ${t('if.flow')} / ${t('if.counter')}</div>
      <div style="font-size:var(--fs-11);font-weight:650"><span><i style="display:inline-block;width:10px;height:10px;border-radius:50%;background:${IF_IN};margin-inline-end:6px;vertical-align:middle"></i>${t('if.in')}</span> ${head(vin)} · <span><i style="display:inline-block;width:10px;height:10px;border-radius:50%;background:${IF_OUT};margin-inline-end:6px;vertical-align:middle"></i>${t('if.out')}</span> ${head(vout)}</div></div></div>
    <div class="verdict ${vk}"><b>${t('if.in')}</b>: ${vin.text}<br><b>${t('if.out')}</b>: ${vout.text}</div>`;
};

// ------------------------------------------------------ 95th percentile
views.sources = async (el) => {
  const d = await api('sources');
  const blocked = d.blocked || [];
  const srcs = d.sources || [];
  const ifd = await loadIfaces().catch(() => ({})), sampledIf = new Map();
  (ifd.ifaces || []).filter(f => !f.peer && (f.in_wire || f.out_wire)).forEach(f => { if (!sampledIf.has(f.exporter)) sampledIf.set(f.exporter, []); sampledIf.get(f.exporter).push(ifName(f)); });
  const obsLine = s => { const l = sampledIf.get(s.exporter), dir = s.dir_field ? t('src.dir_' + s.dir_field) : ''; return l || dir ? `<br><span class="muted" style="font-size:var(--fs-3)">${l ? esc(t('src.sampled_if', {v: l.join(', ')})) : ''}${l && dir ? ' · ' : ''}${esc(dir)}</span>` : ''; };
  const issueText = (code, s) => t('issue.' + code, {a: s.exporter, n: nf(s.pending), p: nf(code === 'agent_drops' ? s.drop_pct : code === 'loss' ? (s.transit_pct ?? s.lost_pct) : s.lost_pct, 1) + '%', s: shiftText(s.clock_skew_ns || 0), m: nf(s.no_address || 0)});
  const rows = srcs.map(s => {
    const kind = s.status;
    return `<tr class="${s.issues?.length ? 'has-fix' : ''}"><td class="devcell">${s.name ? esc(s.name) + ' ' : ''}<span class="muted" style="font-size:var(--fs-4)">${esc(s.exporter)}${s.domain ? ' / ' + s.domain : ''}</span>${obsLine(s)}</td>
      <td class="nw">${esc(s.proto)}</td><td class="num">${nf(s.rec_per_sec, 1)}</td>
      <td class="nw">${s.sampling ? esc(s.sampling) : (s.sampling_state === 'waiting' ? '<span class="muted">?</span>' : '1:1')}${s.effective ? ` <span class="muted">(${esc(t('src.effective', {v: '1:' + nf(s.effective)}))})</span>` : ''}${s.wait_step ? `<br><span class="muted" style="font-size:var(--fs-3)">${esc(t('src.wait_' + s.wait_step))}${s.first_seen ? ' · ' + esc(t('wait.elapsed', {m: Math.max(1, Math.floor((Date.now() - Date.parse(s.first_seen)) / 60000))})) : ''}</span>` : ''}</td>
      <td class="num">${nf(s.lost_pct, 2)}%</td><td class="nw muted">${s.last_seen ? ago(Date.parse(s.last_seen)) : ''}</td>
      <td>${status(kind, t('st.' + kind))}</td>
      ${admOnly(`<td class="nw" style="text-align:end">${s.blocked
        ? `<span class="tag">${esc(t('blk.on'))}</span>`
        : `<button class="btn sm danger" data-block="${esc(s.exporter)}">${esc(t('blk.block'))}</button>`}</td>`)}</tr>
      ${s.issues?.length ? `<tr><td colspan="${adm() ? 8 : 7}" style="padding-top:0">${s.issues.map(c => `<div class="issue">${esc(issueText(c, s))}</div>`).join('')}${s.clock_fix_ns ? `<div class="issue muted">${esc(t('src.clock_fixed', {c: shiftText(s.clock_fix_ns)}))}</div>` : ''}${(['assumed1', 'waiting'].includes(s.sampling_state) || s.issues.includes('no_address') || s.issues.includes('no_records')) && s.template_info?.length ? `<div class="issue muted" style="font-family:var(--mono);font-size:var(--fs-3)">${esc(t('src.templates'))} ${s.template_info.map(esc).join(' · ')}</div>` : ''}</td></tr>` : ''}`;
  }).join('');
  const lis = (d.listeners || []).map(l => `<span class="tag">UDP ${esc(l.addr)} · ${esc(l.proto)} · ${nf(l.packets)}</span>`).join(' ');
  const caps = (d.captures || []).map(c => `<span class="tag">${esc(c.iface)} · ${esc(c.method)} · ${nf(c.packets)}${c.error ? ' · ' + esc(c.error) : ''}</span>`).join(' ');
  const snmp = (d.snmp || []).map(x => `<span class="tag" title="${esc(x.error || '')}">${esc(x.name ? x.name + " " + x.exporter : x.exporter)} · ${x.ok
    ? '<span style="color:var(--good)">✔</span> ' + esc(t('src.snmp_ok', {n: nf(x.interfaces)}))
    : '<span style="color:var(--crit)">✖</span> ' + esc(t('src.snmp_fail'))}</span>`).join(' ');
  el.innerHTML = `${setTabs('sources')}<div class="grid">
    ${panel('c12', t('src.title'), t('src.sub'), `<table><tr><th>${t('col.device')}</th><th>${t('col.proto')}</th><th class="num">${t('col.rate')}</th><th>${t('col.sampling')}</th><th class="num">${t('col.lost')}</th><th>${t('col.last')}</th><th>${t('col.status')}</th>${admOnly('<th><span class="vh">#</span></th>')}</tr>
      ${rows || `<tr><td colspan="${adm() ? 8 : 7}" class="empty">${waitHint(firstText())}</td></tr>`}</table>
      <p style="margin:12px 0 0;font-size:var(--fs-4)"><span class="muted">${t('src.listeners')}</span> ${lis || '—'} ${caps}</p>
      ${selfStatus ? `<p style="margin:6px 0 0;font-size:var(--fs-4)"><span class="muted">${t('src.checked')}</span> <span${selfStatus.implausible ? ' style="color:var(--warn-ink)"' : ''}>${esc(t('src.refused', {n: nf(selfStatus.implausible || 0)}))}</span> · ${esc(t('src.skewed', {n: nf(selfStatus.skewed || 0)}))}</p>` : ''}
      ${(d.stale || []).length ? `<p style="margin:6px 0 0;font-size:var(--fs-4)"><span class="muted">${t('src.stale')}</span> ${d.stale.map(x => `<span class="tag">${esc(x.name || x.exporter)} / ${x.domain} · ${esc(x.proto)} · ${esc(ago(Date.parse(x.last_seen)))}</span>`).join(' ')}</p>` : ''}
      ${snmp ? `<p style="margin:6px 0 0;font-size:var(--fs-4)"><span class="muted">${t('src.snmp')}</span> ${snmp}</p>` : ''}`)}
    ${admOnly(blocked.length ? panel('c12', t('blk.title'), t('blk.sub'), `<table><tr><th>${t('blk.col_addr')}</th><th>${t('blk.col_since')}</th><th class="num">${t('blk.col_dropped')}</th><th>${t('blk.col_note')}</th><th><span class="vh">#</span></th></tr>
      ${blocked.map(b => `<tr><td class="nw"><code>${esc(b.address)}</code></td>
        <td class="nw muted">${b.since ? esc(new Intl.DateTimeFormat(LANG, {dateStyle: 'short', timeStyle: 'short'}).format(new Date(b.since))) : ''}</td>
        <td class="num">${nf(b.dropped || 0)}</td><td>${esc(b.note || '')}</td>
        <td class="nw" style="text-align:end"><button class="btn sm" data-unblock="${esc(b.address)}">${esc(t('blk.unblock'))}</button></td></tr>`).join('')}</table>
      <p class="muted" style="font-size:var(--fs-4);margin:10px 0 0">${esc(t('blk.firewall'))}</p>`) : '')}
  </div>`;
  if (adm()) {
  const reblock = async (method, path, okMsg) => {
    const res = await fetch(path, {method});
    const j = await res.json().catch(() => ({}));
    if (!res.ok) { toast(j.code === 'no_collector' ? t('blk.no_collector') : (failText(res, j))); return; }
    toast(okMsg);
    render();
  };
  el.querySelectorAll('[data-block]').forEach(b => b.onclick = async () => {
    const a = b.dataset.block;
    if (!confirm(t('blk.confirm', {a}))) return;
    const res = await fetch('/api/sources/block', {method: 'POST', headers: {'Content-Type': 'application/json'}, body: JSON.stringify({exporter: a})});
    const j = await res.json().catch(() => ({}));
    if (!res.ok) { toast(j.code === 'no_collector' ? t('blk.no_collector') : (failText(res, j))); return; }
    // The honest part: this stops a known nuisance, not somebody who does
    // not want to be stopped, so the message says where the real fix is.
    toast(t('blk.done_firewall', {a}));
    render();
  });
  el.querySelectorAll('[data-unblock]').forEach(b => b.onclick = () =>
    reblock('DELETE', '/api/sources/block?exporter=' + encodeURIComponent(b.dataset.unblock), t('blk.unblocked', {a: b.dataset.unblock})));
  }
};

// The IP databases (country/region and operator) have their own settings
// tab, before registration: they decide what the geo page can say about
// every address, which is a subject of its own rather than a corner of
// the data-source list.
views.geodb = async (el) => {
  const gd = await api('geo').catch(() => ({sources: []}));
  const dfmt = d => d && !d.startsWith('0001') ? new Intl.DateTimeFormat(LANG, {dateStyle: 'medium'}).format(new Date(d)) : '';
  const VENDOR = {dbip: 'DB-IP Lite', maxmind: 'MaxMind GeoLite2', ipinfo: 'IPinfo Lite', iptoasn: 'IPtoASN'};
  const geoRows = (gd.sources || []).map(g => `<tr><td>${status('ok', t('geo.kind_' + g.kind))}</td>
      <td>${esc(VENDOR[g.vendor] || g.type)} <span class="muted">${esc(g.file === 'built-in' ? t('geo.builtin') : g.file)}${g.entries ? ' · ' + esc(t('geo.entries', {n: nf(g.entries)})) : ''}</span></td>
      <td class="nw">${esc(dfmt(g.built))}</td><td class="muted">${t(g.fallback ? 'geo.role_fallback' : 'geo.role_main')}</td>
      <td>${adm() && g.file !== 'built-in' ? `<button class="btn" data-geodel="${esc(g.file)}">${t('geo.remove')}</button>` : ''}</td></tr>`).join('');
  const FREE = [
    ['DB-IP Lite', 'geo.f_dbip', 'CC BY 4.0', 'https://db-ip.com/db/lite.php'],
    ['MaxMind GeoLite2', 'geo.f_maxmind', 'GeoLite2 EULA', 'https://www.maxmind.com/en/geolite2/signup'],
    ['IPinfo Lite', 'geo.f_ipinfo', 'CC BY-SA 4.0', 'https://ipinfo.io/lite'],
    ['IPtoASN', 'geo.f_iptoasn', 'PDDL 1.0', 'https://iptoasn.com']];
  const freeRows = FREE.map(([n, k, lic, url]) => `<tr><td class="nw"><a href="${url}" target="_blank" rel="noopener">${n}</a></td><td>${esc(t(k))}</td><td class="nw muted">${lic}</td></tr>`).join('');
  el.innerHTML = `${setTabs('geodb')}<div class="grid" id="thrPanels" style="margin-bottom:14px"></div><div class="grid">
    ${panel('c12', t('geo.title'), t('geo.sub'), `<table><tr><th>${t('geo.col_holds')}</th><th>${t('geo.col_db')}</th><th>${t('geo.col_built')}</th><th>${t('geo.col_use')}</th><th><span class="vh">#</span></th></tr>${geoRows}</table>
      ${admOnly(`<div style="display:flex;gap:10px;align-items:center;flex-wrap:wrap;margin-top:12px"><button class="primary" id="geoDbip">${t('geo.update')}</button><label class="btn" style="cursor:pointer">${t('geo.upload')}<input type="file" id="geoFile" accept=".mmdb,.tsv,.gz,.txt,.csv" hidden></label><span id="geoMsg" class="muted" style="font-size:var(--fs-5)"></span></div>`)}
      <h3 class="subhead">${t('geo.free')}</h3><p class="muted" style="font-size:var(--fs-4);margin:0 0 6px">${t('geo.free_sub')}</p>
      <table><tr><th>${t('geo.col_db')}</th><th>${t('geo.col_holds')}</th><th>${t('geo.col_lic')}</th></tr>${freeRows}</table>
      <p class="muted" style="font-size:var(--fs-4);margin:10px 0 0">${t('geo.where')}</p>`)}
  </div>`;
  threatPanels($('#thrPanels'));
  const geoMsg = (ok, text) => { const m = $('#geoMsg'); if (m) { m.style.color = ok === null ? '' : ok ? 'var(--good)' : 'var(--crit)'; m.textContent = text; } };
  if (adm()) {
  $('#geoDbip').onclick = async e => {
    e.target.disabled = true; geoMsg(null, t('geo.updating'));
    try {
      const res = await fetch('/api/geo/dbip', {method: 'POST'});
      const j = await res.json().catch(() => ({}));
      if (!res.ok) { geoMsg(false, t('geo.update_failed', {e: failText(res, j)})); e.target.disabled = false; return; }
      geoMsg(true, t('geo.updated')); setTimeout(render, 1500);
    } catch (err) { geoMsg(false, String(err.message || err)); e.target.disabled = false; }
  };
  el.querySelectorAll('[data-geodel]').forEach(b => b.onclick = async () => {
    if (!confirm(t('geo.remove_confirm', {f: b.dataset.geodel}))) return;
    const res = await fetch('/api/geo?file=' + encodeURIComponent(b.dataset.geodel), {method: 'DELETE'});
    if (!res.ok) { const j = await res.json().catch(() => ({})); geoMsg(false, failText(res, j)); return; }
    render();
  });
  $('#geoFile').onchange = async e => {
    const f = e.target.files[0]; if (!f) return;
    const msg = $('#geoMsg'); msg.style.color = ''; msg.textContent = t('geo.uploading');
    try {
      const res = await fetch('/api/geo', {method: 'POST', body: f});
      const j = await res.json().catch(() => ({}));
      if (!res.ok) { msg.style.color = 'var(--crit)'; msg.textContent = failText(res, j); return; }
      msg.style.color = 'var(--good)'; msg.textContent = t('geo.installed', {f: j.installed});
      setTimeout(render, 1500);
    } catch (err) { msg.style.color = 'var(--crit)'; msg.textContent = String(err.message || err); }
  };
  }
};

// Names: which addresses are what. It lives under asset management, next
// to the racks, and is open on every installation.
// Settings has three tabs: the settings themselves, the inventory (the
// names of addresses) and one's account. Capture files and offline mode
// have only the account.
const SET_TABS = [['sources', 'nav.sources'], ['account', 'nav.account'], ['tokens', 'acct.tok_title'], ['auth', 'nav.auth'], ['geodb', 'nav.geodb'], ['ssl', 'nav.ssl'], ['license', 'nav.license']];
const SET_VIEWS = new Set(['sources', 'account', 'tokens', 'auth', 'geodb', 'ssl', 'license']);
const setTabs = cur => {
  const tabs = SET_TABS.filter(([v]) => (v === 'account' || v === 'license' || !(inSB() || offlineMode)) && !(v === 'license' && whiteHidden()) && (v !== 'auth' || authAvail) && (v !== 'tokens' || !!(me && me.admin && !me.fixed && !me.must_change)) && (v !== 'ssl' || !!(me && me.admin)));
  return `<div class="seg settabs" role="tablist">${tabs.map(([v, k]) =>
    `<button role="tab" data-settab="${v}" aria-selected="${cur === v}">${esc(t(k))}</button>`).join('')}</div>`;
};
document.addEventListener('click', e => { const b = e.target.closest('[data-settab]'); if (b) go(b.dataset.settab); });
// Integrations: where traffic66 hands its results to other systems — the
// findings to a SIEM over syslog, dashboards embedded in other pages.
// Registration and purchase: installing a licence, and the logo a
// registered installation shows.
// White label: the product's name and a web address of the customer's in
// place of traffic66. Built only into registered releases (the panel goes
// when /api/brand is not there), and shown only with a licence that
// grants it.
async function brandPanel(el) {
  const d = await fetch('/api/brand').then(r => r.ok ? r.json() : null).catch(() => null);
  if (!el.isConnected) return;
  if (!d || !d.available) { el.remove(); return; }
  const q = sel => el.querySelector(sel), c = d.config || {}, dis = d.registered ? '' : ' disabled';
  el.innerHTML = `<div class="ph"><h2>${esc(t('wl.title'))}</h2><span class="sub">${esc(t('wl.sub'))}</span></div>
    ${d.registered ? '' : `<div class="verdict warn" style="margin:0 0 12px">${esc(t('wl.locked'))}</div>`}
    <div class="slform">
      <div class="afield slwide"><label for="wlName">${esc(t('wl.name'))}</label><input id="wlName" value="${esc(c.name || '')}" maxlength="40" placeholder="${esc(t('wl.name_ph'))}"${dis}></div>
      <div class="afield slwide"><label for="wlLink">${esc(t('wl.link'))}</label><input id="wlLink" value="${esc(c.link || '')}" maxlength="255" placeholder="https://support.example.com" spellcheck="false"${dis}></div>
    </div>
    <p class="muted" style="font-size:var(--fs-4);margin:0 0 10px">${esc(t('wl.what'))}</p>
    ${d.registered ? `<div class="afbtns" style="justify-content:flex-start"><button class="btn primary" id="wlSave">${esc(t('acct.save'))}</button><span id="wlMsg" class="slmsg" role="status"></span></div>` : ''}`;
  if (!d.registered) return;
  q('#wlSave').onclick = async () => {
    const r = await fetch('/api/brand', {method: 'POST', headers: {'Content-Type': 'application/json'}, body: JSON.stringify({name: q('#wlName').value.trim(), link: q('#wlLink').value.trim()})});
    const j = await r.json().catch(() => ({}));
    const m = q('#wlMsg');
    if (!r.ok) { m.className = 'slmsg bad'; m.textContent = j.code === 'not_registered' ? t('wl.locked') : j.message || failText(r, j); return; }
    await loadStatus();
    const v = Date.now(), dk = isDarkTheme() ? 1 : 0;
    document.querySelectorAll('img.logo').forEach(i => { i.src = `/logo?dark=${dk}&v=${v}`; });
    if ($('#logoPrev')) $('#logoPrev').src = '/logo?v=' + v;
    await brandPanel(el);
    const m2 = el.querySelector('#wlMsg'); if (m2) { m2.className = 'slmsg ok'; m2.textContent = t('acct.saved'); }
  };
}

// whiteHidden: on a white labelled installation, what names the product
// (the licence page, the manual) is not shown to people who do not run it.
const whiteHidden = () => BRAND.white && !(me && me.admin);

views.ssl = async (el) => {
  if (!(me && me.admin)) { go('overview'); return; }
  el.innerHTML = `${setTabs('ssl')}<div class="grid"><div class="panel c12" id="sslPanel"><div class="empty">${esc(t('loading'))}</div></div></div>`;
  const res = await fetch('/api/ssl');
  const st = await res.json().catch(() => ({}));
  if (!el.isConnected) return;
  const box = $('#sslPanel');
  if (!res.ok) {
    box.innerHTML = `<div class="ph"><h2>${esc(t('ssl.title'))}</h2></div><div class="verdict bad">${esc(failText(res, st))}</div>`;
    return;
  }
  const locked = !!st.cli_locked;
  const dis = locked ? ' disabled' : '';
  const fmtExp = s => s ? String(s).slice(0, 10) : '—';
  const acmeOK = paid();
  const modeOpts = [
    ['off', t('ssl.mode_off')],
    ['self', t('ssl.mode_self')],
    ['upload', t('ssl.mode_upload')],
    ['acme', t('ssl.mode_acme') + (acmeOK ? '' : ' — ' + t('ssl.acme_registered'))],
  ];
  box.innerHTML = `<div class="ph"><h2>${esc(t('ssl.title'))}</h2><span class="sub">${esc(t('ssl.sub'))}</span>
    <span class="tag ${st.active ? (st.plain_http ? 'warn' : 'ok') : ''}" style="margin-inline-start:auto">${esc(!st.active ? t('ssl.status_off') : st.plain_http ? t('ssl.status_mixed') : t('ssl.status_strict'))}</span></div>
    ${st.active && st.plain_http ? `<div class="verdict warn" style="margin:0 0 12px">${esc(t('ssl.mixed_note'))}</div>` : ''}
    ${locked ? `<div class="verdict warn" style="margin:0 0 12px">${esc(t(st.cli_http ? 'ssl.cli_http_locked' : 'ssl.cli_locked'))}</div>` : ''}
    <div class="verdict warn" id="sslPlainWarn" style="margin:0 0 12px;display:none">${esc(t('ssl.plain_warn'))}</div>
    ${st.error ? `<div class="verdict bad" style="margin:0 0 12px">${esc(st.error)}</div>` : ''}
    ${st.active ? `<div class="slform" style="margin-bottom:14px">
      <div class="afield"><label>${esc(t('ssl.names'))}</label><div>${esc((st.names || []).join(', ') || '—')}</div></div>
      <div class="afield"><label>${esc(t('ssl.expires'))}</label><div>${esc(fmtExp(st.not_after))}</div></div>
      ${st.fingerprint ? `<div class="afield slwide"><label>${esc(t('ssl.fingerprint'))}</label><div class="mono" style="word-break:break-all">${esc(st.fingerprint)}</div></div>` : ''}
    </div>` : ''}
    <div class="slform">
      <div class="afield slwide"><label for="sslMode">${esc(t('ssl.mode'))}</label>
        <select id="sslMode"${dis}>${modeOpts.map(([v, l]) => `<option value="${v}"${st.mode === v ? ' selected' : ''}${v === 'acme' && !acmeOK && st.mode !== 'acme' ? ' disabled' : ''}>${esc(l)}</option>`).join('')}</select></div>
      <div class="afield slwide" id="sslSelfRow"><label for="sslSANs">${esc(t('ssl.sans'))}</label>
        <input id="sslSANs" value="${esc((st.sans || []).join(', '))}" placeholder="${esc(t('ssl.sans_ph'))}" spellcheck="false"${dis}></div>
      <div class="afield slwide" id="sslUploadCertRow"><label for="sslCert">${esc(t('ssl.cert_pem'))}</label>
        <textarea class="inv" id="sslCert" spellcheck="false" placeholder="-----BEGIN CERTIFICATE-----"${dis}></textarea>
        <div style="margin-top:6px"><label class="btn" style="cursor:pointer"><input type="file" id="sslCertFile" accept=".pem,.crt,.cer" hidden${dis}>${esc(t('lic.choose'))}</label></div></div>
      <div class="afield slwide" id="sslUploadKeyRow"><label for="sslKey">${esc(t('ssl.key_pem'))}</label>
        <textarea class="inv" id="sslKey" spellcheck="false" placeholder="-----BEGIN PRIVATE KEY-----"${dis}></textarea>
        <div style="margin-top:6px"><label class="btn" style="cursor:pointer"><input type="file" id="sslKeyFile" accept=".pem,.key" hidden${dis}>${esc(t('lic.choose'))}</label></div></div>
      <div class="afield" id="sslAcmeDomRow"><label for="sslDomains">${esc(t('ssl.domains'))}</label>
        <input id="sslDomains" value="${esc((st.domains || []).join(', '))}" placeholder="monitor.example.com" spellcheck="false"${dis}></div>
      <div class="afield" id="sslAcmeEmailRow"><label for="sslEmail">${esc(t('ssl.email'))}</label>
        <input id="sslEmail" type="email" value="${esc(st.email || '')}" placeholder="admin@example.com" spellcheck="false"${dis}></div>
      <div class="afield slwide" id="sslAcmeNoteRow"><div class="muted" style="font-size:var(--fs-4)">${esc(t('ssl.acme_note'))}</div></div>
      <div class="afield slwide" id="sslRedirRow"><label style="display:flex;align-items:center;gap:8px;cursor:pointer">
        <input type="checkbox" id="sslRedirect"${st.redirect ? ' checked' : ''}${dis}><span>${esc(t('ssl.redirect'))}</span></label></div>
    </div>
    <div class="afbtns" style="justify-content:flex-start;margin-top:12px;gap:10px">
      ${!locked ? `<button class="btn primary" id="sslSave">${esc(t('acct.save'))}</button>` : ''}
      ${(st.mode === 'self' || st.mode === 'upload') && st.active ? `<button class="btn" id="sslDl">${esc(t('ssl.download_cert'))}</button>` : ''}
      <span id="sslMsg" class="slmsg" role="status"></span>
    </div>`;

  const modeEl = $('#sslMode');
  const syncMode = () => {
    const m = modeEl.value;
    $('#sslSelfRow').style.display = m === 'self' ? '' : 'none';
    $('#sslUploadCertRow').style.display = m === 'upload' ? '' : 'none';
    $('#sslUploadKeyRow').style.display = m === 'upload' ? '' : 'none';
    $('#sslAcmeDomRow').style.display = m === 'acme' ? '' : 'none';
    $('#sslAcmeEmailRow').style.display = m === 'acme' ? '' : 'none';
    $('#sslAcmeNoteRow').style.display = m === 'acme' ? '' : 'none';
    $('#sslRedirRow').style.display = m === 'off' ? 'none' : '';
    $('#sslPlainWarn').style.display = m === 'off' ? '' : 'none';
  };
  modeEl.onchange = syncMode;
  syncMode();

  if ($('#sslCertFile')) $('#sslCertFile').onchange = async e => {
    const f = e.target.files[0]; if (f) $('#sslCert').value = await f.text(); e.target.value = '';
  };
  if ($('#sslKeyFile')) $('#sslKeyFile').onchange = async e => {
    const f = e.target.files[0]; if (f) $('#sslKey').value = await f.text(); e.target.value = '';
  };
  if ($('#sslDl')) $('#sslDl').onclick = async () => {
    const r = await fetch('/api/ssl/cert');
    const j = await r.json().catch(() => ({}));
    if (!r.ok || !j.pem) { const m = $('#sslMsg'); m.className = 'slmsg bad'; m.textContent = failText(r, j); return; }
    const blob = new Blob([j.pem], {type: 'application/x-pem-file'});
    const a = document.createElement('a');
    a.href = URL.createObjectURL(blob);
    a.download = j.filename || 'traffic66.crt';
    a.click();
    URL.revokeObjectURL(a.href);
  };
  if ($('#sslSave')) $('#sslSave').onclick = async () => {
    const m = $('#sslMsg');
    const split = v => v.split(/[\s,]+/).map(x => x.trim()).filter(Boolean);
    const body = {
      mode: modeEl.value,
      redirect: !!$('#sslRedirect').checked,
      sans: split($('#sslSANs').value),
      domains: split($('#sslDomains').value),
      email: $('#sslEmail').value.trim(),
      cert_pem: $('#sslCert').value,
      key_pem: $('#sslKey').value,
    };
    const r = await fetch('/api/ssl', {method: 'POST', headers: {'Content-Type': 'application/json'}, body: JSON.stringify(body)});
    const j = await r.json().catch(() => ({}));
    if (!r.ok) { m.className = 'slmsg bad'; m.textContent = j.detail || failText(r, j); return; }
    await loadStatus();
    await views.ssl(el);
    const m2 = $('#sslMsg');
    if (m2) { m2.className = 'slmsg ok'; m2.textContent = t('acct.saved'); }
  };
};

views.license = async (el) => {
  if (whiteHidden()) { go('overview'); return; }
  el.innerHTML = `${setTabs('license')}<div class="grid">
    ${admOnly(panel('c12', t('lic.install'), t('lic.install_sub'), `<div class="licbox">
      ${lic?.registered ? `<p style="margin:0 0 4px"><b>${esc(t('lic.who'))}: ${esc(lic.customer || '—')}</b> <span class="tag">${esc(licenseeText(lic))}</span>${lic.tier ? ` <span class="tag">${esc(lic.tier)}</span>` : ''}</p>` : ''}
      <p class="muted" style="margin:0 0 8px;font-size:var(--fs-5)">${esc(t('lic.id', {id: lic?.installation_id || '—'}))}</p>
      <textarea class="inv" id="licText" spellcheck="false" placeholder="${esc(t('lic.paste'))}"></textarea>
      <div style="display:flex;gap:10px;align-items:center;margin-top:8px;flex-wrap:wrap">
        <label class="btn" style="cursor:pointer"><input type="file" id="licFile" accept=".json,application/json" hidden>${t('lic.choose')}</label>
        <button class="primary" id="licSave">${t('lic.install_btn')}</button>
        <span id="licMsg" style="font-size:var(--fs-5)"></span></div></div>`))}
    ${panel('c12', t('logo.title'), t('logo.sub'), `<div class="logoprev"><img id="logoPrev" src="/logo?v=${Date.now()}" alt="logo">
      <div style="display:grid;gap:8px">${paid() ? '' : `<span class="muted" style="font-size:var(--fs-5)">${esc(t('logo.locked'))}</span>`}${paid() ? admOnly(`<div style="display:flex;gap:10px;align-items:center;flex-wrap:wrap"><label class="primary" style="cursor:pointer;display:inline-block;padding:6px 14px;border-radius:6px;background:var(--accent-fill);color:var(--on-accent);font-weight:600">${t('logo.upload')}<input type="file" id="logoFile" accept=".png,.svg,.jpg,.jpeg,.webp,.gif,image/*" hidden></label><button class="btn" id="logoReset">${t('logo.reset')}</button></div>`) : ''}
      ${paid() ? admOnly(`<span class="muted" style="font-size:var(--fs-4)">${t('logo.hint')}</span>`) : ''}<span id="logoMsg" style="font-size:var(--fs-5)"></span></div></div>`)}
    ${admOnly('<div class="panel c12" id="brandPanel"></div>')}
  </div>`;
  if ($('#brandPanel')) brandPanel($('#brandPanel'));
  if (adm()) {
    const licMsg = (ok, text) => { const m = $('#licMsg'); m.style.color = ok ? 'var(--good)' : 'var(--crit)'; m.textContent = text; };
    $('#licFile').onchange = async e => {
      const f = e.target.files[0];
      if (f) $('#licText').value = await f.text();
      e.target.value = '';
    };
    $('#licSave').onclick = async () => {
      const text = $('#licText').value.trim();
      if (!text) { licMsg(false, t('lic.paste')); return; }
      const res = await fetch('/api/license', {method: 'POST', headers: {'Content-Type': 'application/json'}, body: JSON.stringify({text})});
      const j = await res.json().catch(() => ({}));
      if (!res.ok) { licMsg(false, failText(res, j)); return; }
      licMsg(true, t('src.saved'));
      $('#licText').value = '';
      loadStatus(); // the badge, the footer and the watermark all follow from it
    };
  }
  if (adm()) {
  const logoDone = (ok, text) => {
    const m = $('#logoMsg'); m.style.color = ok ? 'var(--good)' : 'var(--crit)'; m.textContent = text;
    if (ok) { const v = Date.now(), dk = isDarkTheme() ? 1 : 0; $('#logoPrev').src = '/logo?v=' + v; document.querySelectorAll('img.logo').forEach(i => i.src = `/logo?dark=${dk}&v=${v}`); }
  };
  if ($('#logoFile')) $('#logoFile').onchange = async e => {
    const f = e.target.files[0]; if (!f) return;
    const res = await fetch('/api/logo', {method: 'POST', body: f});
    const j = await res.json().catch(() => ({}));
    logoDone(res.ok, res.ok ? t('logo.saved') : (failText(res, j)));
  };
  if ($('#logoReset')) $('#logoReset').onclick = async () => {
    const res = await fetch('/api/logo', {method: 'DELETE'});
    logoDone(res.ok, res.ok ? t('logo.saved') : failText(res));
  };
  }
};
// Integrations: what traffic66 hands to other systems (syslog,
// notifications, embedded charts, read-only accounts), and the traffic
// limits, each a tab of its own.
views.tokens = el => views.account(el);
views.integrations = async (el) => {
  const ITABS = [['syslog', 'sl.title'], ...(adm() ? [['notify', 'nt.title'], ['embed', 'emb.title'], ['ro', 'ro.title']] : []), ['limits', 'lm.title']];
  const tab = ITABS.some(([v]) => v === state.it) ? state.it : 'syslog';
  const tabs = `<div class="seg settabs" role="tablist">${ITABS.map(([v, k]) =>
    `<button role="tab" data-ittab="${v}" aria-selected="${tab === v}">${esc(t(k))}</button>`).join('')}</div>`;
  if (tab === 'limits') {
    el.innerHTML = `${tabs}<div class="grid"><div class="panel c12" id="wlPanel"></div></div>`;
    bindItTabs(el);
    if (!paid()) {
      $('#wlPanel').innerHTML = `<div class="paywall"><h2>${esc(t('lm.title'))}</h2><p>${esc(t('lm.sub'))}</p><p class="muted">${esc(t('pay.note'))}</p><a class="btn primary" href="#v=license">${esc(t('pay.btn'))}</a></div>`;
      return;
    }
    const box = $('#wlPanel');
    await window.T66.watchPanel?.(box);
    if (!box.isConnected) el.querySelector('.grid').innerHTML = `<div class="panel c12"><div class="empty">${t('integ.none')}</div></div>`;
    return;
  }
  el.innerHTML = `${tabs}<div class="grid"><div class="panel c12" id="itPanel"></div></div>`;
  bindItTabs(el);
  const box = $('#itPanel');
  await (tab === 'syslog' ? syslogPanel : tab === 'notify' ? notifyPanel : tab === 'embed' ? embedPanel : roPanel)(box);
  if (!box.isConnected) el.querySelector('.grid').innerHTML = `<div class="panel c12"><div class="empty">${t('integ.none')}</div></div>`;
};
function bindItTabs(el) {
  el.querySelectorAll('[data-ittab]').forEach(b => b.onclick = () => { state.it = b.dataset.ittab; render(); });
}
views.names = async (el, tabsHtml) => {
  const tabs = tabsHtml ?? billTabs();
  if (!paid()) { el.innerHTML = tabs; const d = document.createElement('div'); el.appendChild(d); return paidPage(d, 'names'); }
  const inv = await api('inventory').catch(() => ({text: ''}));
  el.innerHTML = `${tabs}<div class="grid">
    ${panel('c12', t('src.names'), t('src.names_sub'), `${admOnly(`<div class="nmform" id="nmForm">
        <select id="nmK" aria-label="${esc(t('nm.type'))}">${NM_KINDS.filter(k => k !== 'pool').map(k => `<option value="${k}">${t('nm.k_' + k)}</option>`).join('')}</select>
        <input id="nmA" aria-label="${esc(t('nm.address'))}" autocomplete="off" spellcheck="false"><input id="nmI" aria-label="${esc(t('nm.ifindex'))}" autocomplete="off" inputmode="numeric" placeholder="${esc(t('nm.ifindex'))}" hidden>
        <input id="nmN" aria-label="${esc(t('nm.name'))}" autocomplete="off" spellcheck="false"><select id="nmC" aria-label="${esc(t('nm.community'))}" hidden></select>
        <button class="primary" id="nmAdd">${t('nm.add')}</button><button class="btn" id="nmCancel" hidden>${t('nm.cancel')}</button></div>
      <div id="nmMsg" style="font-size:var(--fs-5);min-height:1.2em;margin:4px 0 6px"></div>`)}
      <table class="nmtab" id="nmTab"></table>
      <details class="nmadv"><summary>${t('nm.advanced')}</summary><div class="helpbox">${esc(t('src.names_help'))}<pre>host   192.168.3.28    ${esc(t('src.ex_host'))}
net    192.168.3.0/24  ${esc(t('src.ex_net'))}
device 192.168.1.1     ${esc(t('src.ex_device'))}
iface  192.168.1.1 3   ${esc(t('src.ex_iface'))}
snmp   192.168.1.1     public
product Shop           vip=203.0.113.10,203.0.113.11
product Public web     vip=203.0.113.5 billing=95 commit=300Mbps price=3000/Mbps
pool All services      members=Shop,Public_web billing=volume included=1TB price=10/GB
currency ¥</pre></div><textarea class="inv" id="inv" spellcheck="false" ${adm() ? '' : 'readonly'}>${esc(inv.text || '')}</textarea>
      ${admOnly(`<div style="display:flex;gap:10px;align-items:center;margin-top:8px"><button class="primary" id="invSave">${t('src.save')}</button><span id="invMsg" class="muted" style="font-size:var(--fs-5)"></span></div>`)}</details>`)}
  </div>`;
  if (adm()) {
    $('#invSave').onclick = async () => {
      const res = await fetch('/api/inventory', {method: 'POST', headers: {'Content-Type': 'application/json'}, body: JSON.stringify({text: $('#inv').value})});
      const j = await res.json().catch(() => ({}));
      $('#invMsg').textContent = res.ok ? t('src.saved') : (failText(res, j));
      $('#invMsg').style.color = res.ok ? 'var(--good)' : 'var(--crit)';
      if (res.ok) { loadStatus(); namesForm(); }
    };
  }
  namesForm();
};

// Names: the inventory as a form and a table. Each row is one line of the
// inventory text; comments and other lines are kept as they are.
const NM_KINDS = ['host', 'net', 'device', 'iface', 'snmp', 'product', 'pool'];
function nmParse(text) {
  return text.split('\n').map((line, i) => {
    const f = line.trim().split(/\s+/), k = (f[0] || '').toLowerCase();
    if (!NM_KINDS.includes(k)) return null;
    if (k === 'product' || k === 'pool') {
      const vi = f.findIndex(w => w.startsWith(k === 'product' ? 'vip=' : 'members='));
      if (vi < 1) return null;
      // the pricing fields after vip=/members= ride along untouched:
      // editing the addresses must not silently unprice the line
      return {i, k, a: f.slice(1, vi).join(' '), x: '', n: f[vi].slice(k === 'product' ? 4 : 8), c: '', extra: f.slice(vi + 1).join(' ')};
    }
    let words = f.slice(k === 'iface' ? 3 : 2), c = '';
    if (k === 'net') words = words.filter(w => { const m = /^country=(\w\w)$/i.exec(w); if (m) c = m[1].toUpperCase(); return !m; });
    return {i, k, a: f[1] || '', x: k === 'iface' ? (f[2] || '') : '', n: words.join(' '), c};
  }).filter(Boolean);
}
const nmLine = r => r.k === 'product' || r.k === 'pool' ? `${r.k} ${r.a} ${r.k === 'product' ? 'vip' : 'members'}=${r.n.replace(/[，、;；\s]+/g, ',').replace(/,+/g, ',').replace(/^,|,$/g, '')}${r.extra ? ' ' + r.extra : ''}` : [r.k, r.a, r.k === 'iface' ? r.x : '', r.n, r.k === 'net' && r.c ? 'country=' + r.c : ''].filter(Boolean).join(' ');
function namesForm() {
  const tab = $('#nmTab'); if (!tab) return;
  let editing = null;
  const form = !!$('#nmForm');
  const rows = nmParse($('#inv').value);
  const sync = () => {
    const k = $('#nmK').value;
    $('#nmI').hidden = k !== 'iface';
    $('#nmA').placeholder = t(k === 'net' ? 'nm.ph_net' : k === 'product' ? 'nm.ph_group' : 'nm.ph_addr');
    $('#nmN').placeholder = t(k === 'snmp' ? 'nm.community' : k === 'product' ? 'nm.ph_vips' : 'nm.name');
    $('#nmA').setAttribute('aria-label', t(k === 'product' ? 'nm.group_name' : 'nm.address'));
    $('#nmN').setAttribute('aria-label', t(k === 'product' ? 'nm.group_vips' : 'nm.name'));
    $('#nmN').style.minWidth = k === 'product' ? '22em' : '';
    $('#nmC').hidden = k !== 'net';
  };
  // countries for networks, named in the reader's language
  if (form) worldMap().then(w => {
    const cur = $('#nmC').value;
    $('#nmC').innerHTML = `<option value="">${esc(t('nm.country_none'))}</option>` + Object.keys(w.c).map(cc => [cc, country(cc)]).sort((x, y) => x[1].localeCompare(y[1], LANG)).map(([cc, n]) => `<option value="${cc}">${esc(n)}</option>`).join('');
    $('#nmC').value = cur;
  }).catch(() => {});
  tab.innerHTML = `<tr><th>${t('nm.type')}</th><th>${t('nm.address')}</th><th>${t('nm.name')}</th><th><span class="vh">#</span></th></tr>` + (rows.map(r => `<tr><td class="nw">${t('nm.k_' + r.k)}</td>
      <td class="nw">${r.k === 'product' || r.k === 'pool' ? `<b>${esc(r.a)}</b>` : `<code>${esc(r.a)}${r.k === 'iface' ? ' #' + esc(r.x) : ''}</code>`}</td><td>${r.k === 'product' || r.k === 'pool' ? `<code>${esc(r.n.split(',').join(', '))}</code>${r.extra ? ` <span class="muted">${esc(r.extra)}</span>` : ''}` : `${r.c ? `<span class="tag">${esc(country(r.c))}</span> ` : ''}${r.k === 'snmp' ? `<span class="muted">${esc(t('nm.community'))}:</span> ` : ''}${esc(r.n.replace(/\s*\bspeed=\d+/, ''))}${/\bspeed=(\d+)/.test(r.n) ? ` <span class="muted">${fmtBps(+r.n.match(/\bspeed=(\d+)/)[1])}</span>` : ''}`}</td>
      <td class="nw" style="text-align:end">${admOnly(`${r.k === 'pool' ? '' : `<button class="btn" data-nme="${r.i}">${t('nm.edit')}</button> `}<button class="btn" data-nmd="${r.i}">${t('nm.delete')}</button>`)}</td></tr>`).join('') ||
    `<tr><td colspan="4" class="empty">${t('nm.empty')}</td></tr>`);
  const msg = (ok, text) => { const m = $('#nmMsg'); m.style.color = ok ? 'var(--good)' : 'var(--crit)'; m.textContent = text; };
  const save = async lines => {
    const text = lines.join('\n');
    const res = await fetch('/api/inventory', {method: 'POST', headers: {'Content-Type': 'application/json'}, body: JSON.stringify({text})});
    const j = await res.json().catch(() => ({}));
    if (!res.ok) { msg(false, failText(res, j)); return false; }
    $('#inv').value = text; msg(true, t('src.saved')); loadStatus(); namesForm(); return true;
  };
  const lines = () => $('#inv').value.split('\n');
  const reset = () => { editing = null; $('#nmAdd').textContent = t('nm.add'); $('#nmCancel').hidden = true; ['#nmA', '#nmI', '#nmN', '#nmC'].forEach(x => $(x).value = ''); };
  // The table above is for everyone; the rest of this wires the form,
  // which is only on the page for an administrator.
  if (!form) return;
  $('#nmK').onchange = sync; sync();
  $('#nmCancel').onclick = reset;
  $('#nmAdd').onclick = async () => {
    const r = {k: $('#nmK').value, a: $('#nmA').value.trim(), x: $('#nmI').value.trim(), n: $('#nmN').value.trim().replace(/\s+/g, ' '), c: $('#nmC').value,
      extra: editing != null ? (rows.find(x => x.i === editing) || {}).extra || '' : ''};
    if (!r.a || !r.n || (r.k === 'iface' && !r.x)) { msg(false, t('nm.missing')); return; }
    const ip = /^(\d{1,3}(\.\d{1,3}){3}|[0-9a-fA-F:]*:[0-9a-fA-F:.]*)$/;
    if (r.k === 'product') {
      // commas, full-width commas, 、 or spaces all separate VIPs
      r.n = r.n.split(/[,，、;；\s]+/).filter(Boolean).join(',');
      if (!r.n || !r.n.split(',').every(x => ip.test(x))) { msg(false, t('nm.bad_vips', {a: r.n})); return; }
    } else if (r.k === 'net' ? !(r.a.includes('/') && ip.test(r.a.split('/')[0]) && /^\d{1,3}$/.test(r.a.split('/')[1])) : !ip.test(r.a)) { msg(false, t(r.k === 'net' ? 'nm.bad_net' : 'nm.bad_addr', {a: r.a})); return; }
    if (r.k === 'iface' && !/^\d+$/.test(r.x)) { msg(false, t('nm.bad_index', {x: r.x})); return; }
    const ls = lines();
    // a name for something already named replaces the old one
    const same = rows.find(x => x.k === r.k && x.a === r.a && x.x === r.x && x.i !== editing);
    if (editing != null) { ls[editing] = nmLine(r); if (same) ls.splice(same.i, 1); }
    else if (same) ls[same.i] = nmLine(r);
    else { while (ls.length && ls[ls.length - 1].trim() === '') ls.pop(); ls.push(nmLine(r)); }
    if (await save(ls)) reset();
  };
  tab.querySelectorAll('[data-nmd]').forEach(b => b.onclick = async () => {
    const i = +b.dataset.nmd, r = rows.find(x => x.i === i);
    if (!confirm(t('nm.confirm', {x: nmLine(r)}))) return;
    const ls = lines(); ls.splice(i, 1); save(ls);
  });
  tab.querySelectorAll('[data-nme]').forEach(b => b.onclick = () => {
    const r = rows.find(x => x.i === +b.dataset.nme);
    editing = r.i; $('#nmK').value = r.k; sync();
    $('#nmA').value = r.a; $('#nmI').value = r.x; $('#nmN').value = r.n; $('#nmC').value = r.c || '';
    $('#nmAdd').textContent = t('nm.save_edit'); $('#nmCancel').hidden = false; $('#nmA').focus();
  });
}

// Drill-down: one host or one service, everything about it on one page.
// Every value on it opens the same menu, so one can keep drilling.
views.detail = async (el) => {
  const det = state.det;
  if (!det) { go('overview'); return; }
  const isIP = det.f === 'ip';
  // an address can be looked at as the client, as the server, or both
  const role = isIP && ['client', 'server'].includes(det.role) ? det.role : '';
  const fs = [...state.f.filter(x => !(x.f === det.f && x.v === det.v)), {f: role || det.f, v: det.v, neg: false}];
  const [d, conv, side1, side2, rec, fd] = await Promise.all([
    api('overview', {}, fs), api('topn', {dim: 'conv', limit: 30}, fs),
    api('topn', {dim: isIP ? 'port' : 'client', limit: 15}, fs), api('topn', {dim: isIP ? 'country' : 'server', limit: 15}, fs),
    api('records', {limit: 50}, fs), isIP ? api('findings', {status: 'all', ip: det.v}, []).catch(() => null) : null]);
  const title = isIP ? (names.get(det.v) ? `${esc(names.get(det.v))} <span class="sub">${esc(det.v)}</span>` : esc(det.v)) : esc(det.v);
  $('#title').textContent = t('nav.detail') + ': ' + (isIP ? (names.get(det.v) || det.v) : det.v);
  const tot = d.totals, series = d.series || {times: [], names: [], values: []};
  const areas = series.names.map((n, i) => ({name: appLabel(n), color: color(i, n), data: series.values[i]}));
  const lines = d.baseline && d.basis ? [{name: baseText(d, 'line'), color: 'var(--base)', dash: true, keep: true, data: d.baseline}] : [];
  const table = (rows, heads, cell) => { const m = Math.max(1, ...rows.map(r => r.wire)); return `<table><tr><th><span class="vh">#</span></th>${heads.map(h => `<th>${t(h)}</th>`).join('')}<th class="num">${t('col.traffic')}</th><th style="width:26%">${t('col.share')}</th></tr>
    ${rows.map((r, i) => `<tr><td class="rank">${i + 1}</td>${cell(r).map(c => `<td>${c}</td>`).join('')}<td class="num">${fmtBytes(r.wire)}</td><td>${bar(r.wire, m)}</td></tr>`).join('') || `<tr><td colspan="${heads.length + 3}" class="empty">${emptyText()}</td></tr>`}</table>`; };
  const s1 = side1.rows || [], s2 = side2.rows || [], cv = conv.rows || [], rr = rec.rows || [];
  el.innerHTML = `<div class="grid">
    <div class="panel c12"><div class="dhead"><h2>${title}</h2>
      ${isIP ? `<div class="seg" role="group" style="margin-inline-start:auto">${[['', 'det.role_both'], ['client', 'det.role_cli'], ['server', 'det.role_srv']].map(([k, l]) => `<button data-drole="${k}" aria-pressed="${role === k}">${esc(t(l))}</button>`).join('')}</div>` : ''}
      <button class="v btn" data-k="${isIP ? 'ip' : 'port'}" data-val="${esc(det.v)}" data-label="${esc(isIP ? (names.get(det.v) || det.v) : det.v)}" aria-haspopup="menu">${esc(t('pop.actions'))} ▾</button></div>
      <div class="kpis" style="grid-template-columns:repeat(4,1fr);margin-top:10px">
        <div class="kpi"><div class="lab">${t('kpi.total', {r: rangeLabel()})}</div><div class="n">${fmtBytes(tot.wire)}</div><div class="d muted">${d.peak_at ? esc(t('kpi.peak', {v: fmtBps(d.peak_bps), t: fmtTime(d.peak_at, spanMs())})) : '&nbsp;'}</div></div>
        <div class="kpi"><div class="lab">${t(inSB() ? 'sb.avg' : 'kpi.now')}</div><div class="n">${fmtBps(inSB() ? tot.wire * 8 / (spanMs() / 1000) : d.now_bps)}</div><div class="d">&nbsp;</div></div>
        <div class="kpi"><div class="lab">${t(isIP ? 'det.peers' : 'det.clients')}</div><div class="n">${nf(isIP ? tot.peers + tot.hosts - 1 : tot.hosts)}</div><div class="d">&nbsp;</div></div>
        <div class="kpi"><div class="lab">${t('kpi.peers')}</div><div class="n">${tot.peers_at_least ? '≥ ' : ''}${nf(tot.peers)}</div><div class="d muted">${esc(t('kpi.countries', {n: nf(tot.countries)}))}</div></div>
      </div></div>
    ${fd && (fd.findings || []).length ? panel('c12', t('det.findings'), '', `<table class="fd">${findingRows(fd.findings, true, det.v)}</table>`) : ''}
    <div class="panel c12"><div class="ph"><h2>${t('ov.bw_title')}</h2><span class="sub">${lines.length ? esc(baseText(d, 'sub')) : ''}</span></div>
      <div class="chart" id="chDet" style="height:220px" aria-label="${esc(t('ov.bw_title'))}"></div>
      <div class="legend">${areas.map((a, i) => `<span><i style="background:${a.color}"></i>${series.names[i] === '__other__' ? esc(a.name) : V('app', series.names[i], a.name)}</span>`).join('')}</div></div>
    ${isIP ? panel('c12', t('det.top_peers'), '', '<div id="peersBox"></div>') : ''}
    ${panel('c12', t('det.conv'), '', table(cv, ['col.client', 'col.server', 'col.service', 'col.country'], r => [ipCell(r.key), ipCell(r.key2), V('port', r.key3, portLab(r.key3)), esc(country(r.extra))]))}
    ${isIP
      ? panel('c6', t('det.services'), '', table(s1, ['col.port', 'col.app'], r => [V('port', r.key, portLab(r.key)), esc(r.extra)])) + panel('c6', t('ov.country'), '', table(s2, ['col.country'], r => [V('country', r.key, country(r.key))]))
      : panel('c6', t('det.clients'), '', table(s1, ['col.client'], r => [ipCell(r.key)])) + panel('c6', t('det.servers'), '', table(s2, ['col.server', 'col.country'], r => [ipCell(r.key), r.extra ? esc(country(r.extra)) : '']))}
    ${panel('c12', t('det.flows'), esc(t('rec.latest', {n: rr.length})), `<div style="overflow-x:auto"><table><tr><th>${t('rc.time')}</th><th>${t('rc.client')}</th><th>${t('rc.server')}</th><th class="num">${t('rc.port')}</th><th>${t('rc.app')}</th><th>${t('rc.country')}</th><th class="num">${t('rc.traffic')}</th></tr>
      ${rr.map(r => `<tr><td class="muted nw">${new Intl.DateTimeFormat(LANG, {hour: '2-digit', minute: '2-digit', second: '2-digit'}).format(new Date(r.ts))}</td><td>${ipCell(r.client)}</td><td>${ipCell(r.server)}</td><td class="num">${r.port ? V('port', r.port + '/' + (r.proto === 6 ? 'tcp' : r.proto === 17 ? 'udp' : r.proto), r.port) : '—'}</td><td>${V('app', r.app, r.app)}</td><td>${r.dir === 3 ? `<span class="muted">${t('internal')}</span>` : (r.cc ? V('country', r.cc, country(r.cc)) : '—')}</td><td class="num">${fmtBytes(r.wire)}</td></tr>`).join('') || `<tr><td colspan="7" class="empty">${emptyText()}</td></tr>`}</table></div>`)}
  </div>`;
  tsChart($('#chDet'), {times: series.times, areas, lines, settledTo: series.settled_to, dataFrom: series.data_from});
  el.querySelectorAll('[data-drole]').forEach(b => b.onclick = () => { state.det = {...det, role: b.dataset.drole}; render(); });
  if (isIP) peersBox(el.querySelector('#peersBox'), table, fs, role, JSON.stringify([state.r, state.cf, state.ct, det.v, fs]), det.v);
  bindFindings(el);
};

// Who an address talks to most: one more scan of the records, so it runs
// on a click and not with the page. What was loaded stays while the same
// range, filters and address are shown, so a refresh does not run it again.
let peersCache = null;
function peersBox(box, table, fs, role, key, self) {
  if (!box) return;
  const show = rows => {
    box.innerHTML = table(rows, ['det.peers', 'col.country', 'col.asn'], r => {
      const [cc, asn, org] = (r.extra || '').split('|');
      return [ipCell(r.key), cc ? esc(country(cc)) : '', asn && asn !== '0' ? `${esc('AS' + asn)} <span class="muted">${esc(org || '')}</span>` : ''];
    });
  };
  if (peersCache && peersCache.key === key) { show(peersCache.rows); return; }
  const ask = async () => {
    box.innerHTML = `<div class="empty">${esc(t('det.loading'))}</div>`;
    try {
      // as the client its peers are the servers it reached, as the server the clients that came;
      // both: the two lists added up by address
      const dims = role === 'client' ? ['peer_srv'] : role === 'server' ? ['peer_cli'] : ['peer_srv', 'peer_cli'];
      const got = await Promise.all(dims.map(d => api('topn', {dim: d, limit: 30}, fs)));
      const m = new Map();
      got.forEach(g => (g.rows || []).filter(r => r.key !== self).forEach(r => { const o = m.get(r.key); if (o) o.wire += r.wire; else m.set(r.key, {...r}); }));
      const rows = [...m.values()].sort((a, b) => b.wire - a.wire).slice(0, 15);
      peersCache = {key, rows};
      show(rows);
    } catch (e) {
      box.innerHTML = `<div class="empty">${esc(errMsg(e))} <button class="btn sm" id="peersGo">${esc(t('det.retry'))}</button></div>`;
      box.querySelector('#peersGo').onclick = ask;
    }
  };
  box.innerHTML = `<button class="btn" id="peersGo">${esc(t('det.load'))}</button>`;
  box.querySelector('#peersGo').onclick = ask;
}

// ------------------------------------------------------------ shell
// Settings, data cleanup, offline analysis and live flow records have no use
// for the time range, refresh and copy link.
const NOBAR_VIEWS = new Set(['help', 'sources', 'cleanup', 'sandbox', 'account', 'tokens', 'auth', 'names', 'geodb', 'license', 'integrations', 'billing']);
function renderBar() {
  const off = NOBAR_VIEWS.has(state.v) || (state.v === 'records' && state.rl);
  if (off) $('#range').hidden = true;
  $('#refresh').hidden = off || $('#range').hidden || !REFRESH_MS[state.r];
  refreshLabel();
  $('#share').hidden = off;
}
// The label says the beat this range actually redraws on, rather than one
// number for every range; a range that ends in the past has no beat and
// the label is hidden with it.
function refreshLabel() {
  const beat = REFRESH_MS[state.r];
  $('#refresh').textContent = beat ? t('top.refresh', {n: beat / 1000}) : '';
}
// The sandbox bar replaces the time range while capture files are shown.
function renderSB() {
  const on = inSB() && !['ifaces', 'sources'].includes(state.v);
  $('#sbbar').hidden = !on;
  $('#range').hidden = on;
  $('#refresh').hidden = on;
  document.querySelectorAll('#nav [data-v=ifaces], #nav [data-v=cleanup]').forEach(b => b.hidden = inSB() || offlineMode);
  if (!on) return;
  const r = sbRange(), span = r.to - r.from;
  const df = new Intl.DateTimeFormat(LANG, {dateStyle: 'medium', timeStyle: 'short'}), tf = new Intl.DateTimeFormat(LANG, {timeStyle: 'short'});
  const sameDay = new Date(r.from).toDateString() === new Date(r.to).toDateString();
  // one file at a time; the others are a click away
  const done = sbInfo.files.filter(f => f.status === 'done');
  const pick = done.length > 1 ? `<select id="sbPick" aria-label="${esc(t('sb.col_file'))}">${done.map(f => `<option${f.name === sbInfo.active ? ' selected' : ''}>${esc(f.name)}</option>`).join('')}</select>` : `<span class="sbfiles">${esc(sbInfo.active)}</span>`;
  $('#sbbar').innerHTML = `<span class="sbtag">${t('sb.banner')}</span>${pick}
    <span class="muted nw">${esc(df.format(r.from))} – ${esc(sameDay ? tf.format(r.to) : df.format(r.to))} (${esc(fmtDur(span))})</span>
    ${offlineMode ? '' : `<button class="btn" id="sbBack">${t('sb.back')}</button>`}`;
  if ($('#sbBack')) $('#sbBack').onclick = () => { state.ds = ''; render(); };
  if ($('#sbPick')) $('#sbPick').onchange = async e => { if (await sbSelect(e.target.value)) render(); };
}
// sbSelect makes one capture file the one every page shows.
async function sbSelect(name) {
  if (name === sbInfo.active && sbInfo.ready) return true;
  const res = await fetch('/api/sandbox/active?name=' + encodeURIComponent(name), {method: 'POST'});
  const j = await res.json().catch(() => ({}));
  if (!res.ok) { toast(failText(res, j)); return false; }
  sbInfo = j;
  return true;
}
function fmtDur(ms) {
  const m = Math.round(ms / 6e4);
  return m < 120 ? t('sb.min', {n: nf(m)}) : t('sb.hours', {n: nf(m / 60, 1)});
}
async function loadSB() {
  try { const res = await fetch('/api/sandbox'); if (res.ok) sbInfo = await res.json(); } catch (e) {}
  if (state.ds && !sbInfo.ready) state.ds = '';
  if (offlineMode && sbInfo.ready) state.ds = 'sb';  // nothing else to show
}

// When the page on screen was last drawn, for the refresh beat below.
let drawnAt = 0;
async function render(push) {
  // the default password of a new installation is changed before anything else
  if (me?.must_change) state.v = 'account';
  document.body.classList.toggle('mustchange', !!me?.must_change);
  renderSB();
  renderBar();
  renderFilters();
  renderFbar();
  writeHash(push);
  // the inventory and the account are tabs of the settings, and light its entry
  const navV = SET_VIEWS.has(state.v) ? 'sources' : state.v;
  $('#title').textContent = t(navKey(state.v));  // the detail view refines it
  document.title = t(navKey(state.v)) + ' · ' + BRAND.name;
  document.querySelectorAll('#nav button, #help').forEach(b => b.dataset.v === navV ? b.setAttribute('aria-current', 'page') : b.removeAttribute('aria-current'));
  renderRange();
  await renderIfsel();
  writeHash(false);
  document.querySelectorAll('.view').forEach(s => s.classList.toggle('on', s.id === 'v-' + state.v));
  applyMark();
  const el = $('#v-' + state.v), seq = ++loadSeq;
  partialFrom = 0;
  try {
    await views[state.v](el);
    if (seq === loadSeq) partialNote(el);
  } catch (e) {
    if (e.message !== 'login' && seq === loadSeq) el.innerHTML = errorBox(e);
  }
  if (seq === loadSeq) { drawnAt = Date.now(); resolveNames(); focusableScroll(el); }
}
function go(v) {
  // a read-only account has exactly one page; every other destination
  // folds back to it (the server refuses the data in any case)
  if (me && me.readonly && v !== 'billing') v = 'billing';
  if (v === 'names') { v = 'billing'; state.bt = 'inventory'; }
  state.v = v; render(true); window.scrollTo(0, 0);
}

// What a licence says it is made out to: a person, an organisation, or —
// for one issued before licences carried it — nothing, which is said as
// "not stated" rather than guessed at.
function licenseeText(L) {
  return t(L.licensee === 'individual' ? 'lic.as_ind' : L.licensee === 'organization' ? 'lic.as_org' : 'lic.as_unknown');
}
async function loadStatus() {
  try {
    const res = await fetch('/api/status');
    if (res.status === 401) { showLogin(); return; }
    const s = await res.json();
    for (const [ip, n] of Object.entries(s.hosts || {})) names.set(ip, n);
    $('#demo').hidden = !s.demo; $('#demo').textContent = t('demo.badge');
    offlineMode = !!s.offline;
    waiting = s.waiting || null;
    setup = s;
    setBrand(s.brand);
    const L = lic = s.license || null;
    if (L) {
      const id = `<span class="muted">${esc(t('lic.id', {id: L.installation_id}))}</span>`;
      let head;
      if (L.registered) head = t(L.days < 0 ? 'lic.perp' : 'lic.ok', {c: L.customer, n: L.days});
      else if (L.kind === 'expired') head = t('lic.exp', {c: L.customer, d: L.expires});
      else head = t('lic.unreg');
      const tail = L.registered ? '' : ` ${esc(t('lic.mark'))} `;
      // registered to whom, and as what: a licence bought by one person is
      // not a company's, and the footer is where a screenshot shows it
      const as = L.registered ? ` <span class="tag">${esc(licenseeText(L))}</span>` : '';
      $('#licText').innerHTML = `<b>${esc(head)}</b>${as}${tail ? tail : ' '}${id}`;
      $('#lic').className = 'lic ' + L.kind; $('#licText').hidden = false;

      marked = !!L.watermark;
      markNotice = L.notice || '';
      applyMark();
    }
    { const m = $('#brandMeta'), st = !L ? '' : L.registered ? 'reg' : L.kind === 'expired' ? 'exp' : 'unreg';
      const who = L?.registered && L.customer ? ' · ' + L.customer : '';
      m.innerHTML = `<div class="bm-ver">v${esc(s.version)}</div>${st ? `<div class="bm-st bm-${st}" title="${esc(t('lic.short_' + st) + who)}">${esc(t('lic.short_' + st) + who)}</div>` : ''}`; }
    $('#verNo').textContent = 'v' + s.version + (s.build && s.build !== 'official' ? ' · ' + s.build : '');
    if (s.now) clockSkew = s.now - Date.now();
    selfStatus = s;
    fillSelf();
    $('#srcBadge').hidden = !s.source_warnings; $('#srcBadge').textContent = s.source_warnings;
    clockBar(s.clock_skews || []);
    $('#findBadge').hidden = !s.findings_open; $('#findBadge').textContent = s.findings_open;
    paidFlag = !!s.paid;
    markPaidNav();
  } catch (e) {}
}

// How collection is going, at the foot of the overview: whether records
// are arriving, how fast, what was dropped and how the disk stands.
let selfStatus = null;
function fillSelf() {
  const el = $('#self'), s = selfStatus;
  if (!el || !s) return;
  const live = s.records_per_sec > 0.2;
  const it = (k, v, attrs = '') => `<div class="it"><span class="k">${k}</span><span class="val" ${attrs}>${v}</span></div>`;
  el.innerHTML = `<div class="live ${live ? 'ok' : 'idle'}"><i></i>${t(live ? 'self.receiving' : 'self.idle')}</div>
    ${it(t('self.ingest'), esc(t('self.per_sec', {n: nf(s.records_per_sec, s.records_per_sec < 10 ? 1 : 0)})))}
    ${it(t('self.dropped'), nf(s.dropped), s.dropped ? 'style="color:var(--crit)"' : '')}
    ${s.dropped_counters ? it(t('self.dropped_counters'), nf(s.dropped_counters), 'style="color:var(--crit)"') : ''}
    ${it(t('self.disk'), fmtBytes(s.disk_bytes))}
    ${it(t('self.free'), fmtBytes(s.disk_free), `${s.disk_need > s.disk_free ? 'style="color:var(--crit)"' : ''} title="${esc(s.disk_need >= 0 ? t('self.need', {d: nf(s.retention_days), n: fmtBytes(s.disk_need)}) : t('self.need_later', {d: nf(s.retention_days)}))}"`)}
    ${s.disk_guard && s.disk_guard.min_free && (s.disk_guard.files || s.disk_guard.low) ? it(t('self.guard'), s.disk_guard.low ? t('self.guard_low') : nf(s.disk_guard.files), `style="color:var(--${s.disk_guard.low ? 'crit' : 'warn-ink'})" title="${esc(t('self.guard_tip', {f: nf(s.disk_guard.files), b: fmtBytes(s.disk_guard.bytes), m: fmtBytes(s.disk_guard.min_free)}))}"`) : ''}
    ${s.write_error_recent ? it('!', nf(s.write_errors), `style="color:var(--crit)" title="${esc(s.last_error)}"`) : ''}`;
}

function showLogin() {
  $('#app').hidden = true; $('#login').hidden = false;
  $('#loginForm [name=user]').focus();
  // the default password, while a new installation (or the demo) still has it
  fetch('/api/loginhint').then(r => r.json()).then(h => {
    setBrand(h.brand);
    document.title = BRAND.name;
    const el = $('#loginHint');
    el.hidden = !h.default;
    // The demo hands out its credentials on purpose and says them here. A
    // real installation does not send them, so the hint says where to read
    // them instead: on the console, where the first start printed them.
    if (h.default) {
      el.textContent = h.demo ? t('login.hint_demo', {u: h.user, p: h.password}) : t('login.hint');
      if (h.user && !$('#loginForm [name=user]').value) $('#loginForm [name=user]').value = h.user;
    }
  }).catch(() => {});
}
// me: the signed-in user (see /api/me)
let me = null;
let authAvail = false; // the third-party authentication tab is there (see loadMe)
async function loadMe() {
  try { const r = await fetch('/api/me'); if (r.ok) me = await r.json(); } catch (e) {}
  // the third-party authentication tab: administrators, in builds that have it
  authAvail = false;
  if (me && me.admin) {
    try { const r = await fetch('/api/ldap'); if (r.ok) authAvail = !!(await r.json()).available; } catch (e) {}
  }
  document.body.classList.toggle('wadmin', !!(me && me.admin));
  setBrand(BRAND);
  if (me && me.readonly) {
    // the shell narrows to the one page this account may open
    document.querySelectorAll('#nav [data-v]').forEach(b => { if (b.dataset.v !== 'billing') b.hidden = true; });
    const sh = $('#share');
    if (sh) sh.hidden = true;
    if (state.v !== 'billing') state.v = 'billing';
  }
}
$('#loginForm').addEventListener('submit', async e => {
  e.preventDefault();
  const f = new FormData(e.target);
  let res;
  try { res = await fetch('/api/login', {method: 'POST', headers: {'Content-Type': 'application/json'}, body: JSON.stringify({user: f.get('user'), password: f.get('password')})}); }
  catch (err) { $('#loginErr').hidden = false; $('#loginErr').textContent = t('err.network'); return; }
  if (!res.ok) { $('#loginErr').hidden = false; $('#loginErr').textContent = await loginError(res); return; }
  const j = await res.json().catch(() => ({}));
  $('#login').hidden = true; $('#app').hidden = false;
  if (j.must_change) sessionStorage.setItem('t66.old', f.get('password'));
  await Promise.all([loadStatus(), loadSB(), loadMe()]);
  // A new installation has minutes of data, a sliver at the edge of a day's
  // chart: it opens on the last hour until it has two hours of history.
  // A range in the link still wins.
  if (!new URLSearchParams(location.hash.slice(1)).get('r') && setup && !setup.demo && !setup.offline && !(setup.oldest > 0 && Date.now() - setup.oldest > 2 * 3600e3)) state.r = '1h';
  render();
  startTimers();
});
// The refresh timers start once, whether the page opened signed in or after
// signing in (before, signing in left the page without automatic refresh).
let timers = false;
function startTimers() {
  if (timers) return;
  timers = true;
  setInterval(loadStatus, 10000);
  // live flow records: every 5 seconds
  setInterval(() => {
    if (state.v !== 'records' || !state.rl || document.hidden || pop.style.display === 'block' || (state.rp || 0) > 0) return;
    if (document.activeElement?.closest?.('.cols, #recPer')) return;
    render();
  }, 5000);
  // Every live page, on a beat that follows the range. The old rule named
  // four pages and two ranges, which left the traffic, Top 66, flow paths,
  // geo and interface pages standing still on a 6-hour or a 24-hour range
  // until somebody clicked something: the records were arriving and the
  // numbers were right, and the page was simply old.
  //
  // The beat is checked every few seconds and a page is redrawn once what
  // is on it is older than its range's beat, so changing the range takes
  // effect at once instead of at the end of a cycle somebody cannot see.
  setInterval(() => {
    // not while something is being typed or picked (the names form, filters)
    if (document.hidden || pop.style.display === 'block' || ['TEXTAREA', 'INPUT', 'SELECT'].includes(document.activeElement?.tagName)) return;
    if (state.v === 'records' && state.rl) return;  // its own, faster beat
    if (!LIVE_VIEWS.has(state.v)) return;
    const beat = REFRESH_MS[state.r];
    if (!beat || Date.now() - drawnAt < beat) return;  // a range in the past never moves
    render();
  }, 5000);
}
$('#logout').onclick = async () => { await fetch('/api/logout', {method: 'POST'}); me = null; showLogin(); };
$('#help').onclick = () => {
  // white labelled, help is the customer's own page when they gave one
  if (BRAND.white && BRAND.link && !(me && me.admin)) { window.open(BRAND.link, '_blank', 'noopener'); return; }
  go('help');
};

async function init() {
  $('#lang').innerHTML = LANGS.map(([c, n]) => `<option value="${c}">${n}</option>`).join('');
  const lang = pickLang();
  await loadLang(lang);
  $('#lang').value = lang;
  $('#ifsel').onchange = () => { state.ifv = $('#ifsel').value; render(); };
  $('#theme').onclick = () => { if (window.t66Theme) t66Theme.next(); themeLabel(); render(); };
  $('#lang').onchange = async () => {
    await loadLang($('#lang').value);
    loadStatus(); render();
  };
  $('#range').onclick = e => {
    const b = e.target.closest('[data-r]'); if (!b) return;
    if (b.dataset.r === 'custom') { e.stopPropagation(); openRangePop(b); return; }
    state.r = b.dataset.r; render();
  };
  document.addEventListener('click', e => { const p = $('#rangePop'); if (p && !p.hidden && !e.target.closest('#rangePop')) p.hidden = true; });
  $('#nav').onclick = e => {
    const h = e.target.closest('[data-href]');
    if (h) { location.href = h.dataset.href; return; }
    const b = e.target.closest('[data-v]');
    if (!b) return;
    if (b.dataset.v === 'records') state.rl = true;
    // with capture files or offline, the settings have only the account
    if (b.dataset.v === 'sources' && (inSB() || offlineMode)) { go('account'); return; }
    go(b.dataset.v);
  };
  $('#share').onclick = () => { navigator.clipboard?.writeText(location.href).then(() => toast(t('top.copied')), () => toast(location.href)); };
  document.addEventListener('click', e => { if (!e.target.closest('.cols')) { const m = $('#colMenu'); if (m) m.hidden = true; } });
  readHash();
  window.addEventListener('hashchange', () => { const before = location.hash; readHash(); if (before) render(); });
  // Back and Forward return to the previous page, e.g. out of a drill-down
  window.addEventListener('popstate', () => { state.f = []; state.det = null; readHash(); render(); });
  const res = await fetch('/api/status');
  if (res.status === 401) { showLogin(); return; }
  $('#app').hidden = false;
  await Promise.all([loadStatus(), loadSB(), loadMe()]);
  render();
  startTimers();
}

// An area that scrolls sideways must be reachable with the keyboard to be
// scrolled at all.
function focusableScroll(root) {
  root.querySelectorAll('.panel, .tablewrap, .mdcode pre').forEach(p => {
    if (p.scrollWidth > p.clientWidth + 1) {
      p.tabIndex = 0;
      if (!p.getAttribute('aria-label')) p.setAttribute('aria-label', p.querySelector('h2,h3')?.textContent || t('nav.' + state.v));
    } else if (p.tabIndex === 0) p.removeAttribute('tabindex');
  });
}

init();
// What limits.js (the traffic limits panel) uses of this file.
window.T66 = {esc, t, nf, fmtBps, ipCell, adm, failText, get LANG() { return LANG; }, openBilling: (kind, name) => { billObj = {kind, name}; billRange = '7d'; billDrillPending = true; go('billing'); }};
})();
