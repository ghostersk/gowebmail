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

// ---- Users page (admin) ----

async function loadUsersPage() {
  const res = await secApi('GET', '/admin/users');
  const el = document.getElementById('usr-table');
  if (!res || !res.ok) { el.innerHTML = '<div style="color:var(--muted);font-size:13px">Only administrators can manage users.</div>'; return; }
  const users = res.data || [];
  el.innerHTML = '<table style="width:100%;border-collapse:collapse;font-size:13px"><thead><tr style="text-align:left;color:var(--muted);font-size:11px">' +
    '<th style="padding:6px 8px">User</th><th style="padding:6px 8px">Role</th><th style="padding:6px 8px">Status</th><th style="padding:6px 8px">2FA</th><th style="padding:6px 8px">Actions</th></tr></thead><tbody>' +
    users.map(u => {
      const self = S.me && S.me.id === u.id;
      return '<tr style="border-top:1px solid var(--border)">' +
        `<td style="padding:6px 8px"><b>${esc(u.username)}</b><br><span style="color:var(--muted);font-size:11px">${esc(u.email || '')}</span></td>` +
        '<td style="padding:6px 8px"><select onchange="usrSetRole(' + u.id + ', this.value)" style="background:var(--bg);color:var(--text);border:1px solid var(--border);border-radius:6px;padding:3px 6px">' +
        `<option value="user"${u.role === 'user' ? ' selected' : ''}>user</option><option value="admin"${u.role === 'admin' ? ' selected' : ''}>admin</option></select></td>` +
        `<td style="padding:6px 8px">${u.is_active ? '<span style="color:var(--accent)">active</span>' : '<span style="color:var(--danger, #e5534b)">disabled</span>'}</td>` +
        `<td style="padding:6px 8px">${u.mfa_enabled ? 'on' : 'off'}</td>` +
        '<td style="padding:6px 8px;white-space:nowrap">' +
        `<button class="btn-secondary" onclick="usrToggleActive(${u.id}, ${!u.is_active})">${u.is_active ? 'Disable' : 'Enable'}</button> ` +
        `<button class="btn-secondary" onclick="usrResetPassword(${u.id})">Password</button> ` +
        (u.mfa_enabled ? `<button class="btn-secondary" onclick="usrDisableMfa(${u.id})">Reset 2FA</button> ` : '') +
        (self ? '' : `<button class="btn-secondary" onclick="usrDelete(${u.id}, '${esc(u.username)}')">Delete</button>`) +
        '</td></tr>';
    }).join('') + '</tbody></table>';
}

async function usrCreate() {
  const username = document.getElementById('usr-new-username').value.trim();
  const email = document.getElementById('usr-new-email').value.trim();
  const password = document.getElementById('usr-new-password').value;
  const role = document.getElementById('usr-new-role').value;
  if (!username || !email || password.length < 8) { toast('Username, email and a password of at least 8 characters are required', 'error'); return; }
  const res = await secApi('POST', '/admin/users', { username, email, password, role });
  if (!res || !res.ok) { toast((res && res.data && res.data.error) || 'Could not create user', 'error'); return; }
  ['usr-new-username', 'usr-new-email', 'usr-new-password'].forEach(id => { document.getElementById(id).value = ''; });
  toast('User created', 'success');
  loadUsersPage();
}

async function usrUpdate(id, body) {
  const res = await secApi('PUT', '/admin/users/' + id, body);
  if (!res || !res.ok) { toast((res && res.data && res.data.error) || 'Update failed', 'error'); return; }
  loadUsersPage();
}

function usrToggleActive(id, active) { usrUpdate(id, { is_active: active }); }
function usrSetRole(id, role) { usrUpdate(id, { role }); }

async function usrResetPassword(id) {
  const pw = prompt('New password (min 8 characters):');
  if (!pw) return;
  if (pw.length < 8) { toast('Password must be at least 8 characters', 'error'); return; }
  usrUpdate(id, { password: pw });
}

async function usrDisableMfa(id) {
  if (!confirm('Reset two-factor authentication for this user? They will be prompted to set it up again.')) return;
  usrUpdate(id, { disable_mfa: true });
}

async function usrDelete(id, username) {
  if (!confirm(`Delete user "${username}"? This cannot be undone.`)) return;
  const res = await secApi('DELETE', '/admin/users/' + id);
  if (!res || !res.ok) { toast((res && res.data && res.data.error) || 'Delete failed', 'error'); return; }
  toast('User deleted');
  loadUsersPage();
}