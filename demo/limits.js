// The traffic limits panel, on its own tab of the Integrations page (called from app.js):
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

// The traffic alerts, on their own tab of the Integrations page: when to
// send (a rise or a fall of a busy single VIP), where (email, webhook),
// how often at most, and the addresses watched now. Administrators only.
function parseRate(v) {
  const m = /^\s*([\d.]+)\s*([kKmMgGtT]?)\s*(?:bit\/s|bps|b)?\s*$/.exec(v || '');
  if (!m) return NaN;
  return parseFloat(m[1]) * ({'': 1, k: 1e3, m: 1e6, g: 1e9, t: 1e12})[m[2].toLowerCase()];
}
function rateText(v) {
  for (const [d, u] of [[1e12, 'T'], [1e9, 'G'], [1e6, 'M'], [1e3, 'k']]) if (v >= d) return String(Math.round(v / d * 100) / 100) + u;
  return String(v);
}
async function notifyPanel(box) {
  const d = await fetch('/api/notify').then(r => r.ok ? r.json() : null).catch(() => null);
  if (!d) { box.remove(); return; }
  const c = d.config || {}, st = d.stats || {}, ws = d.watching || [];
  const opt = (v, cur, lab) => `<option value="${v}"${v === cur ? ' selected' : ''}>${esc(lab)}</option>`;
  const fmtLab = {json: t('nt.fmt_json'), wecom: 'WeCom (企业微信)', dingtalk: 'DingTalk (钉钉)', feishu: 'Feishu / Lark (飞书)', slack: 'Slack'};
  const when = x => x && !x.startsWith('0001') ? new Intl.DateTimeFormat(window.T66.LANG, {month: 'numeric', day: 'numeric', hour: '2-digit', minute: '2-digit'}).format(new Date(x)) : '';
  const fld = (id, lab, val, attrs = '', wide = false) => `<div class="afield${wide ? ' slwide' : ''}"><label for="${id}">${esc(lab)}</label><input id="${id}" value="${esc(val)}" ${attrs}></div>`;
  box.innerHTML = `<div class="ph"><h2>${esc(t('nt.title'))}</h2><span class="sub">${esc(t('nt.sub'))}</span>
      <span class="slstate ${c.enabled ? 'on' : ''}">${esc(t(c.enabled ? 'sl.on' : 'sl.off'))}</span></div>
    <div class="slform">
      <label class="slchk"><input type="checkbox" id="ntOn"${c.enabled ? ' checked' : ''}> ${esc(t('nt.enabled'))}</label>
      ${fld('ntBase', t('nt.min_base'), rateText(c.min_base_bps || 3e9), 'placeholder="3G" maxlength="12"')}
      ${fld('ntSurge', t('nt.surge'), c.surge_pct ?? 100, 'inputmode="numeric" maxlength="6"')}
      ${fld('ntDrop', t('nt.drop'), c.drop_pct ?? 50, 'inputmode="numeric" maxlength="3"')}
      ${fld('ntFor', t('nt.for'), c.for_min || 10, 'inputmode="numeric" maxlength="2"')}
      ${fld('ntCap', t('nt.per_hour'), c.per_hour || 30, 'inputmode="numeric" maxlength="4"')}
      <p class="muted slwide" style="grid-column:span 3;margin:0;font-size:var(--fs-4)">${esc(t('nt.help'))}</p>
      <h3 class="slchk" style="margin:8px 0 0;font-size:var(--fs-5)">${esc(t('nt.email'))}</h3>
      ${fld('ntSmtp', t('nt.smtp'), c.smtp || '', 'placeholder="smtp.example.com:587" maxlength="255"')}
      <div class="afield"><label for="ntTls">${esc(t('nt.tls'))}</label><select id="ntTls">${opt('starttls', c.smtp_tls || 'starttls', 'STARTTLS')}${opt('tls', c.smtp_tls, 'TLS')}${opt('none', c.smtp_tls, t('nt.none'))}</select></div>
      ${fld('ntUser', t('nt.user'), c.smtp_user || '', 'autocomplete="off" maxlength="255"')}
      <div class="afield"><label for="ntPass">${esc(t('nt.pass'))}</label><input id="ntPass" type="password" autocomplete="new-password" placeholder="${esc(d.has_pass ? t('nt.pass_kept') : '')}" maxlength="255"></div>
      ${fld('ntFrom', t('nt.from'), c.from || '', 'placeholder="traffic66@example.com" maxlength="255"', true)}
      ${fld('ntTo', t('nt.to'), (c.to || []).join(', '), 'placeholder="noc@example.com" maxlength="2000"', true)}
      <h3 class="slchk" style="margin:8px 0 0;font-size:var(--fs-5)">Webhook</h3>
      ${fld('ntHook', t('nt.webhook'), c.webhook || '', 'placeholder="https://" maxlength="1000"', true)}
      <div class="afield"><label for="ntFmt">${esc(t('nt.format'))}</label><select id="ntFmt">${(d.formats || ['json']).map(v => opt(v, c.webhook_format || 'json', fmtLab[v] || v)).join('')}</select></div>
    </div>
    <div class="afbtns" style="justify-content:flex-start"><button class="btn primary" id="ntSave">${esc(t('sl.save'))}</button><button class="btn" id="ntTest">${esc(t('sl.test'))}</button><span id="ntMsg" class="slmsg" role="status"></span></div>
    <p class="slstats">${esc(t('nt.stats', {s: nf(st.sent || 0), f: nf(st.failed || 0), h: nf(st.held || 0)}))}${when(st.last_sent) ? ' · ' + esc(t('sl.last_sent', {t: when(st.last_sent)})) : ''}
      ${st.last_error ? `<br><span class="slerr">${esc(t('sl.last_err', {t: when(st.last_error_at), e: st.last_error}))}</span>` : ''}</p>
    <h3 style="margin:16px 0 6px;font-size:var(--fs-5)">${esc(ws.length ? t('nt.watching', {n: nf(ws.length)}) : t('nt.watching_none'))}</h3>
    ${ws.length ? `<table class="wl">${ws.map(w => `<tr><td>${ipCell(w.addr)}</td><td>${esc(w.product || '')}</td><td class="num">${esc(fmtBps(w.peak_bps))}</td></tr>`).join('')}</table>` : ''}`;
  const g = id => box.querySelector(id);
  const msg = (ok, text) => { const m = g('#ntMsg'); m.className = 'slmsg ' + (ok ? 'ok' : 'bad'); m.textContent = text; };
  const body = () => ({enabled: g('#ntOn').checked, min_base_bps: parseRate(g('#ntBase').value), surge_pct: +g('#ntSurge').value || 0,
    drop_pct: +g('#ntDrop').value || 0, for_min: +g('#ntFor').value || 0, per_hour: +g('#ntCap').value || 0,
    smtp: g('#ntSmtp').value.trim(), smtp_tls: g('#ntTls').value, smtp_user: g('#ntUser').value.trim(), smtp_pass: g('#ntPass').value,
    from: g('#ntFrom').value.trim(), to: [g('#ntTo').value], webhook: g('#ntHook').value.trim(), webhook_format: g('#ntFmt').value});
  const post = async (path, b) => {
    const r = await fetch('/api/notify' + path, {method: 'POST', headers: {'Content-Type': 'application/json'}, body: b ? JSON.stringify(b) : undefined});
    const j = await r.json().catch(() => ({}));
    return r.ok ? null : (j.message || failText(r, j));
  };
  const save = async () => {
    const b = body();
    if (!(b.min_base_bps > 0)) return t('nt.bad_rate');
    return post('', b);
  };
  g('#ntSave').onclick = async () => {
    const err = await save();
    if (err) { msg(false, err); return; }
    await notifyPanel(box); box.querySelector('#ntMsg') && msg(true, t('sl.saved'));
  };
  // a test sends with what is saved: save first, so what is on screen is
  // what is tried
  g('#ntTest').onclick = async () => {
    msg(true, '…');
    const err = await save() || await post('/test');
    await notifyPanel(box);
    if (box.querySelector('#ntMsg')) msg(!err, err || t('sl.test_ok'));
  };
}
window.T66.notifyPanel = notifyPanel;

// The scheduled report, on its own tab of the Integrations page: the
// report page of the day, week or month before, sent by email through the
// mail server of the traffic alerts. Administrators only.
async function reportMailPanel(box) {
  const d = await fetch('/api/report/mail').then(r => r.ok ? r.json() : null).catch(() => null);
  if (!d) { box.remove(); return; }
  const c = d.config || {}, st = d.state || {};
  const when = x => x && !x.startsWith('0001') ? new Intl.DateTimeFormat(window.T66.LANG, {month: 'numeric', day: 'numeric', hour: '2-digit', minute: '2-digit'}).format(new Date(x)) : '';
  const opt = (v, cur, lab) => `<option value="${v}"${v === cur ? ' selected' : ''}>${esc(lab)}</option>`;
  const hours = Array.from({length: 24}, (_, h) => opt(String(h), String(c.hour ?? 7), String(h).padStart(2, '0') + ':00')).join('');
  box.innerHTML = `<div class="ph"><h2>${esc(t('rp.title'))}</h2><span class="sub">${esc(t('rp.sub'))}</span>
      <span class="slstate ${c.enabled ? 'on' : ''}">${esc(t(c.enabled ? 'sl.on' : 'sl.off'))}</span></div>
    ${d.mail_set ? '' : `<p class="slerr">${esc(t('rp.no_mail', {tab: t('nt.title')}))}</p>`}
    <div class="slform">
      <label class="slchk"><input type="checkbox" id="rpOn"${c.enabled ? ' checked' : ''}> ${esc(t('rp.enabled'))}</label>
      <div class="afield"><label for="rpPeriod">${esc(t('rp.period'))}</label><select id="rpPeriod">${(d.periods || ['day', 'week', 'month']).map(v => opt(v, c.period || 'week', t('rp.' + v))).join('')}</select></div>
      <div class="afield"><label for="rpHour">${esc(t('rp.hour'))}</label><select id="rpHour">${hours}</select></div>
      <div class="afield slwide"><label for="rpTo">${esc(t('rp.to'))}</label><input id="rpTo" value="${esc((c.to || []).join(', '))}" placeholder="${esc((d.alert_to || []).join(', '))}" maxlength="2000"></div>
      <p class="muted slwide" style="grid-column:span 3;margin:0;font-size:var(--fs-4)">${esc(t('rp.help'))}</p>
    </div>
    <div class="afbtns" style="justify-content:flex-start"><button class="btn primary" id="rpSave">${esc(t('sl.save'))}</button><button class="btn" id="rpNow"${d.mail_set ? '' : ' disabled'}>${esc(t('rp.send_now'))}</button><span id="rpMsg" class="slmsg" role="status"></span></div>
    <p class="slstats">${when(st.last_sent) ? esc(t('sl.last_sent', {t: when(st.last_sent)})) : ''}
      ${st.last_error ? `<br><span class="slerr">${esc(t('sl.last_err', {t: when(st.last_error_at), e: st.last_error}))}</span>` : ''}</p>`;
  const g = id => box.querySelector(id);
  const msg = (ok, text) => { const m = g('#rpMsg'); m.className = 'slmsg ' + (ok ? 'ok' : 'bad'); m.textContent = text; };
  const post = async (path, b) => {
    const r = await fetch('/api/report/mail' + path, {method: 'POST', headers: {'Content-Type': 'application/json'}, body: b ? JSON.stringify(b) : undefined});
    const j = await r.json().catch(() => ({}));
    return r.ok ? [null, j] : [j.message || failText(r, j), j];
  };
  const save = async () => (await post('', {enabled: g('#rpOn').checked, period: g('#rpPeriod').value, hour: +g('#rpHour').value, to: [g('#rpTo').value]}))[0];
  g('#rpSave').onclick = async () => {
    const err = await save();
    if (err) { msg(false, err); return; }
    await reportMailPanel(box); box.querySelector('#rpMsg') && msg(true, t('sl.saved'));
  };
  // sends with what is saved: save first, so what is on screen is what is sent
  g('#rpNow').onclick = async () => {
    msg(true, '…');
    let err = await save(), j = {};
    if (!err) [err, j] = await post('/send');
    await reportMailPanel(box);
    if (box.querySelector('#rpMsg')) msg(!err, err || t('rp.sent', {p: j.period || ''}));
  };
}
window.T66.reportMailPanel = reportMailPanel;
})();
