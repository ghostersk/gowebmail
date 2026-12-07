// Security (TOTP + passkeys) and Users (admin) Backstage pages.

// ---- small helpers ----

// secApi is like api() but keeps the status so callers can show server errors.
async function secApi(method, path, body) {
  const opts = { method, headers: { 'Content-Type': 'application/json' } };
  if (body !== undefined) opts.body = JSON.stringify(body);
  const r = await fetch('/api' + path, opts);
  const data = await r.json().catch(() => null);
  if (r.status === 401) { location.href = '/auth/login'; return null; }
  return { ok: r.ok, status: r.status, data };
}

function b64urlFromBytes(buf) {
  let s = '';
  const b = new Uint8Array(buf);
  for (let i = 0; i < b.length; i++) s += String.fromCharCode(b[i]);
  return btoa(s).replace(/\+/g, '-').replace(/\//g, '_').replace(/=+$/, '');
}

function b64urlToBytes(str) {
  str = str.replace(/-/g, '+').replace(/_/g, '/');
  while (str.length % 4) str += '=';
  const s = atob(str);
  const b = new Uint8Array(s.length);
  for (let i = 0; i < s.length; i++) b[i] = s.charCodeAt(i);
  return b;
}

// ---- Security page ----

async function loadSecurityPage() {
  const me = await secApi('GET', '/me');
  if (!me) return;
  const state = document.getElementById('sec-totp-state');
  const actions = document.getElementById('sec-totp-actions');
  document.getElementById('sec-totp-setup').style.display = 'none';
  if (me.data && me.data.mfa_enabled) {
    state.textContent = 'Two-factor authentication is ON.';
    actions.innerHTML = '<button class="btn-secondary" onclick="secTotpDisable()">Disable…</button>';
  } else {
    state.textContent = 'Two-factor authentication is off. Scan the QR with your authenticator app to enable it.';
    actions.innerHTML = '<button class="btn-primary" onclick="secTotpEnable()">Enable TOTP…</button>';
  }
  await secRenderPasskeys();
}

async function secTotpEnable() {
  const res = await secApi('POST', '/mfa/setup');
  if (!res || !res.ok) { toast((res && res.data && res.data.error) || 'Could not start TOTP setup', 'error'); return; }
  document.getElementById('sec-totp-secret').value = res.data.secret || '';
  document.getElementById('sec-totp-qr').src = '/api/mfa/qr.png?t=' + Date.now();
  document.getElementById('sec-totp-code').value = '';
  document.getElementById('sec-totp-setup').style.display = '';
  document.getElementById('sec-totp-actions').style.display = 'none';
}

function secTotpCancel() {
  document.getElementById('sec-totp-setup').style.display = 'none';
  document.getElementById('sec-totp-actions').style.display = '';
}

async function secTotpConfirm() {
  const code = document.getElementById('sec-totp-code').value.trim();
  const res = await secApi('POST', '/mfa/confirm', { code });
  if (!res || !res.ok) { toast((res && res.data && res.data.error) || 'Verification failed', 'error'); return; }
  toast('Two-factor authentication enabled', 'success');
  loadSecurityPage();
}

async function secTotpDisable() {
  const code = prompt('Enter a code from your authenticator app to disable 2FA:');
  if (!code) return;
  const res = await secApi('POST', '/mfa/disable', { code });
  if (!res || !res.ok) { toast((res && res.data && res.data.error) || 'Invalid code', 'error'); return; }
  toast('Two-factor authentication disabled');
  loadSecurityPage();
}

async function secRenderPasskeys() {
  const res = await secApi('GET', '/passkeys');
  const el = document.getElementById('sec-passkey-list');
  const list = (res && res.data && res.data.passkeys) || [];
  if (!list.length) { el.innerHTML = '<div style="font-size:12px;color:var(--muted)">No passkeys yet.</div>'; return; }
  el.innerHTML = list.map(p =>
    `<div style="display:flex;align-items:center;gap:10px;padding:6px 0;border-bottom:1px solid var(--border)">` +
    `<span style="flex:1;font-size:13px">${esc(p.name)}</span>` +
    `<span style="font-size:11px;color:var(--muted)">${esc(p.created_at || '')}</span>` +
    `<button class="btn-secondary" onclick="secPasskeyDelete(${p.id})">Remove</button></div>`).join('');
}

async function secPasskeyAdd() {
  const name = document.getElementById('sec-passkey-name').value.trim() || 'Passkey';
  const res = await secApi('POST', '/passkeys/register/begin');
  if (!res || !res.ok || !res.data) { toast((res && res.data && res.data.error) || 'Passkey setup failed', 'error'); return; }
  const opts = res.data.publicKey || {};
  try {
    if (opts.challenge) opts.challenge = b64urlToBytes(opts.challenge);
    if (opts.user && opts.user.id) opts.user.id = b64urlToBytes(opts.user.id);
    (opts.excludeCredentials || []).forEach(c => { c.id = b64urlToBytes(c.id); });
    const cred = await navigator.credentials.create({ publicKey: opts });
    if (!cred) { toast('Passkey creation cancelled', 'error'); return; }
    const finish = await fetch('/api/passkeys/register/finish?token=' + encodeURIComponent(res.data.token) + '&name=' + encodeURIComponent(name), {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({
        id: cred.id,
        rawId: b64urlFromBytes(cred.getRawId ? cred.getRawId() : cred.id),
        type: cred.type,
        response: {
          attestationObject: b64urlFromBytes(cred.response.attestationObject),
          clientDataJSON: b64urlFromBytes(cred.response.clientDataJSON),
        },
        clientExtensionResults: cred.getClientExtensionResults ? cred.getClientExtensionResults() : {},
      }),
    });
    if (!finish.ok) {
      const e = await finish.json().catch(() => ({}));
      toast(e.error || 'Passkey registration failed', 'error');
      return;
    }
    document.getElementById('sec-passkey-name').value = '';
    toast('Passkey added', 'success');
    secRenderPasskeys();
  } catch (err) {
    toast('Passkey error: ' + (err && err.message ? err.message : err), 'error');
  }
}

async function secPasskeyDelete(id) {
  if (!confirm('Remove this passkey?')) return;
  const res = await secApi('DELETE', '/passkeys/' + id);
  if (!res || !res.ok) { toast((res && res.data && res.data.error) || 'Delete failed', 'error'); return; }
  secRenderPasskeys();
}
// ---- Sessions page ----

function sessRowHTML(s) {
  const ua = s.user_agent || '';
  return '<div style="display:flex;align-items:center;gap:10px;padding:8px 0;border-bottom:1px solid var(--border);flex-wrap:wrap">' +
    '<div style="flex:1;min-width:220px">' +
    '<div style="font-size:13px">' + esc(s.ip || '?') + (s.location ? ' &middot; ' + esc(s.location) : '') +
    (s.current ? ' <span style="color:var(--accent);font-size:11px">(this device)</span>' : '') + '</div>' +
    '<div style="font-size:11px;color:var(--muted)" title="' + esc(ua) + '">' + esc(ua.slice(0, 60)) + (ua.length > 60 ? '…' : '') + '</div>' +
    '<div style="font-size:11px;color:var(--muted)">created ' + esc(s.created_at || '') + ' &middot; last seen ' + esc(s.last_seen_at || s.created_at || '') + ' &middot; expires ' + esc(s.expires_at || '') + '</div>' +
    '</div>' +
    '<button class="btn-secondary" onclick="sessRevoke(' + s.id + ',' + (s.current ? 'true' : 'false') + ')">Revoke</button></div>';
}

async function loadSessionsPage() {
  const mine = document.getElementById('sess-mine');
  const othersWrap = document.getElementById('sess-others-wrap');
  const others = document.getElementById('sess-others');
  const res = await secApi('GET', '/sessions');
  if (!res || !res.ok) {
    mine.innerHTML = '<div style="color:var(--muted);font-size:13px">Could not load sessions.</div>';
    othersWrap.style.display = 'none';
    return;
  }
  const list = (res.data && res.data.sessions) || [];
  const myId = S.me && S.me.id;
  const myRows = list.filter(s => s.user_id === myId);
  const rest = list.filter(s => s.user_id !== myId);
  mine.innerHTML = myRows.map(sessRowHTML).join('') || '<div style="color:var(--muted);font-size:13px">No active sessions.</div>';
  if (rest.length) {
    othersWrap.style.display = '';
    let html = '', lastUser = null;
    rest.forEach(s => {
      if (s.user_id !== lastUser) {
        html += '<div style="font-size:11px;color:var(--muted);margin:8px 0 2px">' + esc(s.username || s.email) + '</div>';
        lastUser = s.user_id;
      }
      html += sessRowHTML(s);
    });
    others.innerHTML = html;
  } else {
    othersWrap.style.display = 'none';
  }
}

async function sessRevoke(id, isCurrent) {
  if (!confirm('Revoke this session?')) return;
  const res = await secApi('DELETE', '/sessions/' + id);
  if (!res || !res.ok) { toast((res && res.data && res.data.error) || 'Revoke failed', 'error'); return; }
  if (isCurrent) { location.href = '/auth/login'; return; }
  loadSessionsPage();
}

async function sessRevokeOthers() {
  if (!confirm('Revoke all your other sessions?')) return;
  const res = await secApi('DELETE', '/sessions?others=1');
  if (!res || !res.ok) { toast((res && res.data && res.data.error) || 'Revoke failed', 'error'); return; }
  toast('Other sessions revoked');
  loadSessionsPage();
}
