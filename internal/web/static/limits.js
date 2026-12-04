// The traffic limits panel of the Findings page (called from the findings view of app.js):
// the watch lines of the inventory, where each stands, and a place to try one
// on the last days before it is written down. Uses the helpers of app.js.
(() => {
'use strict';
const {esc, t, nf, fmtBps, ipCell, adm, failText, openBilling} = window.T66;
function limitsText(w) {
  const p = [];
  if (w.max_bps) p.push(`${t('lm.rule.max')} ${fmtBps(w.max_bps)}`);
  if (w.min_bps) p.push(`${t('lm.rule.min')} ${fmtBps(w.min_bps)}`);
  if (w.surge_pct) p.push(`${t('lm.rule.surge')} +${nf(w.surge_pct)}%`);
  if (w.drop_pct) p.push(`${t('lm.rule.drop')} −${nf(w.drop_pct)}%`);
  return p.join(' · ') + ' · ' + t('fd.min', {n: nf(w.for)});
}
function watchRows(ws) {
  const ST = {ok: 'ok', hold: 'warn', broken: 'bad', unknown: 'muted'};
  return ws.map(w => {
    const cur = (w.rules || []).find(r => r.status !== 'unknown') || (w.rules || [])[0];
    const usual = (w.rules || []).find(r => r.base_bps);
    const chips = (w.rules || []).map(r => `<span class="wchip ${ST[r.status] || 'muted'}" title="${esc(r.reason ? t('lm.r.' + r.reason) : '')}">${esc(t('lm.rule.' + r.rule))}: ${esc(t('lm.st.' + r.status))}${r.reason ? ` <span class="muted">(${esc(t('lm.r.' + r.reason))})</span>` : ''}</span>`).join(' ');
    const dirLab = w.dir === 'total' ? '' : ` <span class="muted">(${esc(t('lm.dir.' + w.dir))})</span>`;
    const now = cur && cur.status !== 'unknown' ? `${esc(t('lm.now', {a: fmtBps(cur.cur_bps)}))}${usual ? ` · ${esc(t('lm.usual', {a: fmtBps(usual.base_bps), w: nf(usual.base_weeks)}))}` : ''}` : '<span class="muted">—</span>';
    const obj = w.product ? 'p:' + w.product : 'v:' + w.target;
    return `<tr><td>${w.product ? esc(w.product) : ipCell(w.target)}${dirLab}${w.addrs > 1 ? ` <span class="muted">· ${esc(t('fd.e.vol_vips', {n: nf(w.addrs)}))}</span>` : ''}</td>
      <td>${esc(limitsText(w))}</td><td class="num">${now}</td><td>${chips}</td>
      <td class="acts"><button class="btn" data-wl-bill="${esc(obj)}">${esc(t('nav.billing'))}</button></td></tr>`;
  }).join('');
}
async function watchPanel(box) {
  const d = await fetch('/api/watches').then(r => r.ok ? r.json() : null).catch(() => null);
  if (!d) { box.remove(); return; }
  const ws = d.watches || [];
  const prods = (await fetch('/api/inventory').then(r => r.ok ? r.json() : null).catch(() => null)) || {};
  const names = [...(prods.text || '').matchAll(/^\s*product\s+(.+?)\s+vip=/gim)].map(m => m[1]);
  box.innerHTML = `<div class="ph"><h2>${esc(t('lm.title'))}</h2><span class="sub">${esc(t('lm.sub'))}</span></div>
    ${ws.length ? `<table class="wl"><tr><th>${esc(t('lm.col_target'))}</th><th>${esc(t('lm.col_limits'))}</th><th class="num">${esc(t('lm.col_now'))}</th><th>${esc(t('lm.col_state'))}</th><th><span class="vh">#</span></th></tr>${watchRows(ws)}</table>` : `<div class="empty">${esc(t('lm.none'))}</div>`}
    <h3 style="margin:16px 0 6px;font-size:var(--fs-5)">${esc(t('lm.try'))}</h3>
    <div class="nmform wlform" style="flex-wrap:wrap;align-items:flex-end">
      <label>${esc(t('lm.target'))}<input id="wlTarget" list="wlNames" placeholder="${esc(names[0] || '203.0.113.10')}" style="min-width:14em" maxlength="120"></label>
      <datalist id="wlNames">${names.map(n => `<option value="${esc(n)}">`).join('')}</datalist>
      <label>${esc(t('lm.dir'))}<select id="wlDir">${['total', 'in', 'out'].map(k => `<option value="${k}">${esc(t('lm.dir.' + k))}</option>`).join('')}</select></label>
      <label>${esc(t('lm.rule.max'))}<input id="wlMax" placeholder="20M" size="7" maxlength="12"></label>
      <label>${esc(t('lm.rule.min'))}<input id="wlMin" placeholder="2M" size="7" maxlength="12"></label>
      <label>${esc(t('lm.rule.surge'))} %<input id="wlSurge" placeholder="100" size="5" maxlength="6" inputmode="numeric"></label>
      <label>${esc(t('lm.rule.drop'))} %<input id="wlDrop" placeholder="50" size="5" maxlength="6" inputmode="numeric"></label>
      <label>${esc(t('lm.for'))}<input id="wlFor" value="10" size="4" maxlength="3" inputmode="numeric"></label>
      <button class="btn" id="wlSuggest">${esc(t('lm.suggest'))}</button><button class="btn primary" id="wlTest">${esc(t('lm.test'))}</button>${adm() ? `<button class="btn" id="wlAdd">${esc(t('lm.add'))}</button>` : ''}
    </div>
    <div id="wlOut" role="status" style="margin-top:10px"></div>`;
  box.querySelectorAll('[data-wl-bill]').forEach(b => b.onclick = () => {
    const [k, v] = [b.dataset.wlBill.slice(0, 1), b.dataset.wlBill.slice(2)];
    openBilling(k === 'p' ? 'product' : 'vip', v);
  });
  const out = box.querySelector('#wlOut');
  const g = id => box.querySelector(id);
  const line = () => {
    const tg = g('#wlTarget').value.trim();
    if (!tg) return '';
    const p = [tg];
    if (g('#wlDir').value !== 'total') p.push('dir=' + g('#wlDir').value);
    if (g('#wlMax').value.trim()) p.push('max=' + g('#wlMax').value.trim());
    if (g('#wlMin').value.trim()) p.push('min=' + g('#wlMin').value.trim());
    if (g('#wlSurge').value.trim()) p.push('surge=' + g('#wlSurge').value.trim().replace(/%$/, '') + '%');
    if (g('#wlDrop').value.trim()) p.push('drop=' + g('#wlDrop').value.trim().replace(/%$/, '') + '%');
    const f = g('#wlFor').value.trim();
    if (f && f !== '10') p.push('for=' + f + 'm');
    return p.join(' ');
  };
  const say = (ok, html) => { out.className = ok ? '' : 'slmsg bad'; out.innerHTML = html; };
  g('#wlSuggest').onclick = async () => {
    const tg = g('#wlTarget').value.trim();
    if (!tg) { say(false, esc(t('lm.need_target'))); return; }
    const r = await fetch('/api/watches/suggest?' + new URLSearchParams({target: tg, dir: g('#wlDir').value, days: '30'}));
    const j = await r.json().catch(() => ({}));
    if (!r.ok) { say(false, esc(j.message || failText(r, j))); return; }
    if (!j.max_bps) { say(false, esc(t('lm.suggest_none'))); return; }
    g('#wlMax').value = j.max;
    g('#wlMin').value = j.min || '';
    say(true, esc(t('lm.suggested', {d: nf(j.days), h: nf(j.hours), a: fmtBps(j.p50_bps), b: fmtBps(j.p95_bps), c: fmtBps(j.p99_bps)})));
  };
  g('#wlTest').onclick = async () => {
    const l = line();
    if (!l) { say(false, esc(t('lm.need_target'))); return; }
    say(true, '…');
    const r = await fetch('/api/watches/test', {method: 'POST', headers: {'Content-Type': 'application/json'}, body: JSON.stringify({line: l, days: 7})});
    const j = await r.json().catch(() => ({}));
    if (!r.ok) { say(false, esc(j.message || failText(r, j))); return; }
    const res = j.result, eps = res.episodes || [];
    const fmt = new Intl.DateTimeFormat(window.T66.LANG, {month: 'numeric', day: 'numeric', hour: '2-digit', minute: '2-digit'});
    const rows = eps.map(e => `<tr><td>${esc(t('lm.rule.' + e.rule))}</td><td>${esc(fmt.format(new Date(e.from)))} – ${esc(fmt.format(new Date(e.to)))}</td><td class="num">${esc(t('fd.min', {n: nf(Math.max(1, Math.round(e.mins)))}))}</td><td class="num">${esc(fmtBps(e.extreme_bps))}</td></tr>`).join('');
    say(true, `<div><b>${esc(eps.length ? t('lm.res_n', {n: nf(eps.length), d: nf(res.days)}) : t('lm.res_none', {d: nf(res.days)}))}</b> <span class="muted">· ${esc(t('lm.res_judged', {j: nf(res.judged), w: nf(res.windows)}))}${res.note ? ' · ' + esc(t('lm.note_' + res.note)) : ''}</span></div>
      ${rows ? `<table class="wl" style="margin-top:6px">${rows}</table>` : ''}<div class="muted" style="margin-top:6px"><code>watch ${esc(l)}</code></div>`);
  };
  const add = g('#wlAdd');
  if (add) add.onclick = async () => {
    const l = line();
    if (!l) { say(false, esc(t('lm.need_target'))); return; }
    const cur = await fetch('/api/inventory').then(r => r.json()).catch(() => null);
    if (!cur) return;
    const text = (cur.text || '').replace(/\s*$/, '\n') + 'watch ' + l + '\n';
    const r = await fetch('/api/inventory', {method: 'POST', headers: {'Content-Type': 'application/json'}, body: JSON.stringify({text})});
    const j = await r.json().catch(() => ({}));
    if (!r.ok) { say(false, esc(j.message || failText(r, j))); return; }
    await watchPanel(box);
    box.querySelector('#wlOut').textContent = t('lm.added');
  };
}
window.T66.watchPanel = watchPanel;
})();
