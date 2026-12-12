/* It's a Plan (Go port) — core shell, router, auth, helpers. */
(function () {
  'use strict';
  const B = window.__BOOT__ || {};
  const IP = (window.IP = {});
  IP.actions = {};
  IP.B = B;

  // ---------- dom ----------
  const $ = (sel, root) => (root || document).querySelector(sel);
  const $$ = (sel, root) => Array.from((root || document).querySelectorAll(sel));
  const esc = (v) => String(v == null ? '' : v).replace(/[&<>"']/g, (c) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' }[c]));
  const cls = (...a) => a.filter(Boolean).join(' ');
  IP.esc = esc;

  const ICONS = {
    inbox: '<path d="M22 12h-6l-2 3h-4l-2-3H2"/><path d="M5.45 5.11 2 12v6a2 2 0 0 0 2 2h16a2 2 0 0 0 2-2v-6l-3.45-6.89A2 2 0 0 0 16.76 4H7.24a2 2 0 0 0-1.79 1.11z"/>',
    issues: '<rect x="3" y="4" width="18" height="16" rx="2"/><path d="M7 8h10M7 12h10M7 16h6"/>',
    board: '<rect x="3" y="3" width="7" height="18" rx="1"/><rect x="14" y="3" width="7" height="10" rx="1"/>',
    timeline: '<path d="M3 6h10M7 12h12M3 18h8"/><circle cx="15" cy="6" r="2"/><circle cx="5" cy="12" r="2"/><circle cx="13" cy="18" r="2"/>',
    calendar: '<rect x="3" y="4" width="18" height="18" rx="2"/><path d="M16 2v4M8 2v4M3 10h18"/>',
    cycles: '<path d="M21 12a9 9 0 1 1-3-6.7"/><path d="M21 3v6h-6"/>',
    initiative: '<path d="M3 11l18-8-8 18-2-8-8-2z"/>',
    docs: '<path d="M14 2H6a2 2 0 0 0-2 2v16a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V8z"/><path d="M14 2v6h6M8 13h8M8 17h8"/>',
    notes: '<path d="M14 2H6a2 2 0 0 0-2 2v16a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V8z"/><path d="M14 2v6h6"/>',
    dashboard: '<rect x="3" y="3" width="7" height="9" rx="1"/><rect x="14" y="3" width="7" height="5" rx="1"/><rect x="14" y="12" width="7" height="9" rx="1"/><rect x="3" y="16" width="7" height="5" rx="1"/>',
    agents: '<rect x="4" y="8" width="16" height="12" rx="3"/><path d="M12 8V4M9 4h6"/><circle cx="9" cy="14" r="1"/><circle cx="15" cy="14" r="1"/>',
    settings: '<circle cx="12" cy="12" r="3"/><path d="M19.4 15a1.7 1.7 0 0 0 .34 1.87l.06.06a2 2 0 1 1-2.83 2.83l-.06-.06a1.7 1.7 0 0 0-1.87-.34 1.7 1.7 0 0 0-1 1.55V21a2 2 0 1 1-4 0v-.09A1.7 1.7 0 0 0 9 19.4a1.7 1.7 0 0 0-1.87.34l-.06.06a2 2 0 1 1-2.83-2.83l.06-.06A1.7 1.7 0 0 0 4.6 15a1.7 1.7 0 0 0-1.55-1H3a2 2 0 1 1 0-4h.09A1.7 1.7 0 0 0 4.6 9a1.7 1.7 0 0 0-.34-1.87l-.06-.06a2 2 0 1 1 2.83-2.83l.06.06A1.7 1.7 0 0 0 9 4.6a1.7 1.7 0 0 0 1-1.55V3a2 2 0 1 1 4 0v.09a1.7 1.7 0 0 0 1 1.55 1.7 1.7 0 0 0 1.87-.34l.06-.06a2 2 0 1 1 2.83 2.83l-.06.06A1.7 1.7 0 0 0 19.4 9v.09a1.7 1.7 0 0 0 1.55 1H21a2 2 0 1 1 0 4h-.09a1.7 1.7 0 0 0-1.51 1z"/>',
    plus: '<path d="M12 5v14M5 12h14"/>',
    search: '<circle cx="11" cy="11" r="7"/><path d="m20 20-3.5-3.5"/>',
    close: '<path d="M18 6 6 18M6 6l12 12"/>',
    chevron: '<path d="m9 18 6-6-6-6"/>',
    chevronDown: '<path d="m6 9 6 6 6-6"/>',
    check: '<path d="m5 12 5 5L20 7"/>',
    more: '<circle cx="5" cy="12" r="1"/><circle cx="12" cy="12" r="1"/><circle cx="19" cy="12" r="1"/>',
    star: '<path d="m12 3 2.9 5.9 6.5.9-4.7 4.6 1.1 6.5L12 17.8 6.2 21l1.1-6.5L2.6 9.8l6.5-.9z"/>',
    home: '<path d="m3 10 9-7 9 7v10a1 1 0 0 1-1 1h-5v-7H9v7H4a1 1 0 0 1-1-1z"/>',
    logout: '<path d="M9 21H5a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h4"/><path d="m16 17 5-5-5-5M21 12H9"/>',
    user: '<circle cx="12" cy="8" r="4"/><path d="M4 21a8 8 0 0 1 16 0"/>',
    users: '<circle cx="9" cy="8" r="3.5"/><path d="M2.5 20a6.5 6.5 0 0 1 13 0"/><path d="M17 8.5a3 3 0 1 1 0 5.5M18 20a5.5 5.5 0 0 0-2-4.3"/>',
    team: '<rect x="3" y="3" width="18" height="18" rx="3"/><path d="M8 12h8M12 8v8"/>',
    tag: '<path d="M20.6 13.4 12 22 2 12V2h10l8.6 8.6a2 2 0 0 1 0 2.8z"/><circle cx="7" cy="7" r="1.2"/>',
    clock: '<circle cx="12" cy="12" r="9"/><path d="M12 7v5l3 2"/>',
    attach: '<path d="m21 11-9 9a5.5 5.5 0 0 1-7.8-7.8l9-9a3.7 3.7 0 0 1 5.2 5.2l-8.8 8.9a1.9 1.9 0 0 1-2.6-2.6l8.5-8.5"/>',
    send: '<path d="m22 2-7 20-4-9-9-4z"/><path d="M22 2 11 13"/>',
    filter: '<path d="M3 5h18l-7 8v6l-4-2v-4z"/>',
    sort: '<path d="M7 4v16M3 8l4-4 4 4M17 20V4M13 16l4 4 4-4"/>',
    link: '<path d="M10 13a5 5 0 0 0 7 0l2-2a5 5 0 0 0-7-7l-1 1"/><path d="M14 11a5 5 0 0 0-7 0l-2 2a5 5 0 0 0 7 7l1-1"/>',
    trash: '<path d="M3 6h18M8 6V4h8v2M6 6l1 15h10l1-15"/>',
    edit: '<path d="M12 20h9"/><path d="M16.5 3.5a2.1 2.1 0 0 1 3 3L7 19l-4 1 1-4z"/>',
    refresh: '<path d="M21 12a9 9 0 0 1-15 6.7L3 16"/><path d="M3 12a9 9 0 0 1 15-6.7L21 8"/><path d="M3 4v4h4M21 20v-4h-4"/>',
    bolt: '<path d="M13 2 3 14h7l-1 8 10-12h-7z"/>',
    rocket: '<path d="M5 15c-1 2-1 5-1 5s3 0 5-1"/><path d="M9 19 5 15 8 12l4 4z"/><path d="M12 8c3-3 6-4 9-4 0 3-1 6-4 9l-3 3-5-5z"/><circle cx="15" cy="9" r="1.5"/>',
    book: '<path d="M4 19.5A2.5 2.5 0 0 1 6.5 17H20V4a2 2 0 0 0-2-2H6.5A2.5 2.5 0 0 0 4 4.5z"/>',
    grid: '<rect x="3" y="3" width="7" height="7" rx="1"/><rect x="14" y="3" width="7" height="7" rx="1"/><rect x="3" y="14" width="7" height="7" rx="1"/><rect x="14" y="14" width="7" height="7" rx="1"/>',
    alert: '<path d="M12 9v5M12 18h.01"/><circle cx="12" cy="12" r="9"/>',
    archive: '<rect x="3" y="4" width="18" height="4" rx="1"/><path d="M5 8v12h14V8M10 12h4"/>',
    folder: '<path d="M3 7a2 2 0 0 1 2-2h4l2 2h8a2 2 0 0 1 2 2v10a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2z"/>',
    sparkle: '<path d="M12 3v4M12 17v4M3 12h4M17 12h4M5.6 5.6l2.8 2.8M15.6 15.6l2.8 2.8M18.4 5.6l-2.8 2.8M8.4 15.6l-2.8 2.8"/>',
    keyboard: '<rect x="2" y="6" width="20" height="12" rx="2"/><path d="M6 10h.01M10 10h.01M14 10h.01M18 10h.01M6 14h.01M18 14h.01M9 14h6"/>',
    globe: '<circle cx="12" cy="12" r="9"/><path d="M3 12h18M12 3a15 15 0 0 1 0 18 15 15 0 0 1 0-18"/>',
    key: '<circle cx="8" cy="15" r="4"/><path d="m11 12 9-9M17 6l3 3M14 9l3 3"/>',
    bell: '<path d="M18 8a6 6 0 1 0-12 0c0 7-3 8-3 8h18s-3-1-3-8"/><path d="M10 21a2 2 0 0 0 4 0"/>',
    eye: '<path d="M2 12s3.5-7 10-7 10 7 10 7-3.5 7-10 7-10-7-10-7z"/><circle cx="12" cy="12" r="3"/>',
    disk: '<path d="M12 3v12M7 10l5 5 5-5"/><path d="M4 17v3h16v-3"/>',
    play: '<path d="M6 4l14 8-14 8z"/>',
    pause: '<path d="M7 4v16M17 4v16"/>',
    copy: '<rect x="9" y="9" width="12" height="12" rx="2"/><path d="M5 15V5a2 2 0 0 1 2-2h10"/>',
  };
  IP.ic = (name, extra) => '<svg class="icon ' + (extra || '') + '" viewBox="0 0 24 24" aria-hidden="true">' + (ICONS[name] || ICONS.issues) + '</svg>';

  // ---------- utils ----------
  const pad = (n) => String(n).padStart(2, '0');
  const fmtDate = (v) => {
    if (!v) return '';
    const d = new Date(v);
    if (isNaN(d)) return '';
    return d.toLocaleDateString(undefined, { month: 'short', day: 'numeric' });
  };
  const fmtDateTime = (v) => {
    if (!v) return '';
    const d = new Date(v);
    return d.toLocaleString(undefined, { month: 'short', day: 'numeric', hour: 'numeric', minute: '2-digit' });
  };
  const dayKey = (d) => d.getFullYear() + '-' + pad(d.getMonth() + 1) + '-' + pad(d.getDate());
  const timeAgo = (v) => {
    if (!v) return '';
    const s = Math.floor((Date.now() - new Date(v).getTime()) / 1000);
    if (s < 45) return 'just now';
    if (s < 3600) return Math.floor(s / 60) + 'm ago';
    if (s < 86400) return Math.floor(s / 3600) + 'h ago';
    if (s < 2592000) return Math.floor(s / 86400) + 'd ago';
    return fmtDate(v);
  };
  const initials = (name) => String(name || '?').trim().split(/\s+/).slice(0, 2).map((p) => p[0]).join('').toUpperCase();
  const avatar = (u, extra) => {
    if (!u) return '<span class="avatar ' + (extra || '') + '">?</span>';
    const name = u.name || u.userName || u.assigneeName || '';
    const img = u.image || u.avatarImage;
    const inner = img && (img.startsWith('data:') || img.startsWith('http') || img.startsWith('/'))
      ? '<img src="' + esc(img) + '" alt="">'
      : esc(initials(name));
    return '<span class="avatar ' + (extra || '') + '" title="' + esc(name) + '">' + inner + '</span>';
  };
  IP.fmtDate = fmtDate; IP.timeAgo = timeAgo; IP.avatar = avatar;
  IP.priorityColor = (p) => (p || 'none');

  const PRIORITY_LABEL = { urgent: 'Urgent', high: 'High', medium: 'Medium', low: 'Low' };
  IP.priorityBadge = (p) => {
    if (!p) return '<span class="pri none">–</span>';
    return '<span class="pri ' + esc(p) + '" title="' + esc(PRIORITY_LABEL[p] || p) + '">' + esc((PRIORITY_LABEL[p] || p)[0]) + '</span>';
  };
  IP.labelPill = (l) => '<span class="label-pill"><span class="ld" style="background:' + esc(l.color || '#8b5cf6') + '"></span>' + esc(l.name) + '</span>';

  // ---------- state ----------
  const S = (IP.S = {
    me: null, user: null, ws: null, workspaces: [], teams: [], projects: [],
    route: null, unread: 0, project: null, projectData: null, view: 'list',
    filters: { search: '', columnId: '', assignee: '', priority: '' },
    cmdIndex: [], theme: localStorage.getItem('ip-theme') || 'dark',
  });
  if (S.theme === 'light') document.documentElement.classList.remove('dark');

  // ---------- api ----------
  function apiError(msg, status) { const e = new Error(msg); e.status = status; return e; }
  IP.api = async function (path, opts) {
    opts = opts || {};
    const headers = Object.assign({ 'Accept': 'application/json' }, opts.headers || {});
    if (S.ws) headers['X-Workspace-ID'] = String(S.ws.id);
    let body = opts.body;
    if (body != null && !(body instanceof FormData)) {
      headers['Content-Type'] = 'application/json';
      body = JSON.stringify(body);
    }
    const res = await fetch('/api' + path, { method: opts.method || 'GET', headers, body, credentials: 'same-origin' });
    if (res.status === 204) return null;
    const text = await res.text();
    let data = null;
    if (text) { try { data = JSON.parse(text); } catch (_) { data = text; } }
    if (!res.ok) {
      const msg = (data && data.error) || res.statusText || 'Request failed';
      if (res.status === 401 && !opts.silent) { logout(false); }
      throw apiError(msg, res.status);
    }
    return data;
  };

  // ---------- toasts ----------
  IP.toast = function (msg, isErr) {
    const wrap = $('#toasts');
    if (!wrap) return;
    const el = document.createElement('div');
    el.className = 'toast' + (isErr ? ' err' : '');
    el.innerHTML = '<span class="dot"></span><span>' + esc(msg) + '</span>';
    wrap.appendChild(el);
    setTimeout(() => { el.style.opacity = '0'; el.style.transition = 'opacity .2s'; }, 3200);
    setTimeout(() => el.remove(), 3600);
  };

  // ---------- routing ----------
  IP.go = function (path, replace) {
    if (replace) history.replaceState({}, '', path);
    else history.pushState({}, '', path);
    render();
  };
  window.addEventListener('popstate', render);

  function parseRoute(pathname) {
    const parts = pathname.split('/').filter(Boolean);
    const r = { name: 'home', parts };
    if (!parts.length) return r;
    if (parts[0] === 'login') return { name: 'login' };
    if (parts[0] === 'setup') return { name: 'setup' };
    if (parts[0] === 'invite') return { name: 'invite', token: parts[1] };
    if (parts[0] === 'share') return { name: 'share', kind: parts[1], token: parts[2] };
    if (parts[0] === 'inbox') return { name: 'inbox' };
    if (parts[0] === 'my-issues') return { name: 'myissues' };
    if (parts[0] === 'search') return { name: 'search', q: new URLSearchParams(location.search).get('q') || '' };
    if (parts[0] === 'agents') return { name: 'agents' };
    if (parts[0] === 'settings') return { name: 'settings', tab: new URLSearchParams(location.search).get('tab') || 'profile' };
    if (parts[0] === 'team' && parts[2] === 'settings') return { name: 'team-settings', id: +parts[1] };
    if (parts[0] === 'workspace' && parts[2] === 'settings') return { name: 'workspace-settings', id: +parts[1] };
    if (parts[0] === 'issue') return { name: 'issuepage', id: +parts[1] };
    if (parts[0] === 'p') {
      const rr = { name: 'project', key: parts[1], tab: parts[2] || 'list' };
      if (parts[2] === 'doc') { rr.name = 'doc'; rr.id = +parts[3]; }
      else if (parts[2] === 'cycle') { rr.name = 'cycle'; rr.id = +parts[3]; }
      else if (parts[2] === 'initiative') { rr.name = 'initiative'; rr.id = +parts[3]; }
      else if (parts[2] === 'notes' && parts[3]) { rr.name = 'note'; rr.id = +parts[3]; }
      else if (parts[2] === 'issue') { rr.name = 'project'; rr.issueId = +parts[3]; }
      return rr;
    }
    return r;
  }

  // ---------- boot ----------
  async function boot() {
    try {
      const cfg = await IP.api('/auth-config', { silent: true });
      if (cfg && cfg.setupRequired) { renderAuth('setup'); return; }
      const me = await IP.api('/me', { silent: true });
      S.me = me;
      S.user = me.user;
      S.ws = me.workspace;
      S.workspaces = me.workspaces || [];
      S.teams = me.teams || [];
      S.unread = me.unread || 0;
      await loadProjects();
      render();
    } catch (e) {
      if (e.status === 401) renderAuth('login');
      else {
        $('#root').innerHTML = errorScreen(e.message);
      }
    }
  }

  async function loadProjects() {
    const data = await IP.api('/projects');
    S.projects = data.projects || [];
    S.teams = data.teams || S.teams;
    S.ws = data.workspace || S.ws;
  }
  IP.loadProjects = loadProjects;

  function errorScreen(msg) {
    return '<div class="boot" style="flex-direction:column"><div class="empty"><div class="icon-wrap">' + IP.ic('alert') + '</div><div class="big">Something went wrong</div><div>' + esc(msg) + '</div><div style="margin-top:14px"><button class="btn" onclick="location.reload()">Reload</button></div></div></div>';
  }

  // ---------- auth screen ----------
  function renderAuth(mode) {
    const setup = mode === 'setup';
    $('#root').innerHTML = `
      <div class="auth-wrap">
        <aside class="auth-aside">
          <div class="auth-brand"><span class="logo">P</span>${esc(B.appName || "It's a Plan")}</div>
          <div>
            <h2>${setup ? 'Set up your workspace in a minute.' : 'Planning that keeps up with your team.'}</h2>
            <p>${setup ? 'Create the first account and start planning. Everything runs on your own infrastructure.' : 'Issues, cycles, initiatives and AI agents in one calm, fast workspace.'}</p>
            <div class="auth-features">
              <div class="auth-feature"><span class="ico">${IP.ic('board')}</span><div><b>Boards, lists, timelines</b><span>Four ways to look at the same work.</span></div></div>
              <div class="auth-feature"><span class="ico">${IP.ic('agents')}</span><div><b>Agents that do the work</b><span>Give an agent an issue and watch the run.</span></div></div>
              <div class="auth-feature"><span class="ico">${IP.ic('book')}</span><div><b>Docs and notes included</b><span>Specs live next to the issues they describe.</span></div></div>
            </div>
          </div>
          <div class="small" style="color:rgb(255 255 255 / .45)">${esc(B.appName || 'Itsaplan')} · v${esc(B.version || '')} · AGPL-3.0</div>
        </aside>
        <main class="auth-main">
          <div class="auth-card">
            <h1>${setup ? 'Create your account' : 'Welcome back'}</h1>
            <p class="sub">${setup ? 'The first account becomes the workspace admin.' : 'Sign in to continue to your workspace.'}</p>
            <div id="auth-error" class="auth-error hidden"></div>
            <form id="auth-form" autocomplete="on">
              ${setup ? `
              <div class="field"><label for="a-name">Your name</label><input class="input" id="a-name" name="name" required placeholder="Ada Lovelace" autocomplete="name"></div>` : ''}
              <div class="field"><label for="a-email">${setup ? 'Email' : 'Email or username'}</label><input class="input" id="a-email" name="email" required placeholder="${setup ? 'you@company.com' : 'you@company.com'}" autocomplete="username"></div>
              <div class="field"><label for="a-pass">Password</label><input class="input" id="a-pass" name="password" type="password" required placeholder="${setup ? 'At least 8 characters' : '••••••••'}" autocomplete="${setup ? 'new-password' : 'current-password'}"></div>
              ${setup ? `
              <div class="field"><label for="a-ws">Workspace name</label><input class="input" id="a-ws" name="workspaceName" placeholder="Acme Inc."></div>` : ''}
              <button class="btn primary block" type="submit" style="margin-top:8px">${setup ? 'Create workspace' : 'Sign in'}</button>
            </form>
            <div class="auth-foot">${setup ? 'Already set up?' : 'New here?'} <a style="color:var(--violet)" href="${setup ? '/login' : '/setup'}">${setup ? 'Sign in' : 'Create an account'}</a></div>
          </div>
        </main>
      </div>`;
    const form = $('#auth-form');
    form.addEventListener('submit', async (ev) => {
      ev.preventDefault();
      const err = $('#auth-error');
      err.classList.add('hidden');
      const btn = form.querySelector('button[type=submit]');
      btn.disabled = true;
      const fd = new FormData(form);
      try {
        if (setup) {
          await IP.api('/auth/setup', { method: 'POST', body: {
            name: fd.get('name'), email: fd.get('email'), password: fd.get('password'),
            workspaceName: fd.get('workspaceName') || undefined,
          }, silent: true });
        } else {
          await IP.api('/auth/login', { method: 'POST', body: { login: fd.get('email'), password: fd.get('password') }, silent: true });
        }
        S.ws = null;
        location.href = '/';
      } catch (e) {
        err.textContent = e.message;
        err.classList.remove('hidden');
        btn.disabled = false;
      }
    });
  }
  IP.renderAuth = renderAuth;

  // ---------- logout ----------
  async function logout(redirect) {
    try { await IP.api('/auth/logout', { method: 'POST', silent: true }); } catch (_) {}
    S.user = null; S.me = null;
    if (redirect !== false) renderAuth('login');
  }
  IP.logout = logout;

  // ---------- theme ----------
  IP.toggleTheme = function () {
    const dark = document.documentElement.classList.toggle('dark');
    S.theme = dark ? 'dark' : 'light';
    localStorage.setItem('ip-theme', S.theme);
  };

  // ---------- modal ----------
  IP.modal = function (opts) {
    const root = $('#modal-root');
    root.innerHTML = `
      <div class="modal-back" data-close="1">
        <form class="modal" id="modal-form">
          <div class="modal-head"><h3>${esc(opts.title || '')}</h3><button type="button" class="btn ghost sm" data-close="1">${IP.ic('close')}</button></div>
          <div class="modal-body">${opts.body || ''}</div>
          <div class="modal-foot">
            <button type="button" class="btn" data-close="1">Cancel</button>
            <button type="submit" class="btn primary">${esc(opts.submit || 'Save')}</button>
          </div>
        </form>
      </div>`;
    const back = root.firstElementChild;
    const close = () => { root.innerHTML = ''; };
    back.addEventListener('mousedown', (e) => { if (e.target.dataset.close) close(); });
    $$('[data-close]', back).forEach((b) => b.addEventListener('click', close));
    const form = $('#modal-form');
    form.addEventListener('submit', async (e) => {
      e.preventDefault();
      const btns = $$('button', form);
      btns.forEach((b) => (b.disabled = true));
      try {
        const fd = new FormData(form);
        const keep = await opts.onSubmit(fd);
        close();
        if (opts.onDone) opts.onDone(keep);
      } catch (err) {
        IP.toast(err.message, true);
        btns.forEach((b) => (b.disabled = false));
      }
    });
    const first = form.querySelector('input,textarea,select');
    if (first) setTimeout(() => first.focus(), 40);
    return { close };
  };

  // ---------- command palette ----------
  let cmdOpen = false;
  IP.openCommand = function () {
    if (cmdOpen) return;
    cmdOpen = true;
    const root = $('#modal-root');
    const wrap = document.createElement('div');
    wrap.className = 'cmdk';
    wrap.innerHTML = `<div class="cmdk-panel"><input id="cmdk-input" placeholder="Search issues, projects, actions…" autocomplete="off"><div class="cmdk-list" id="cmdk-list"></div></div>`;
    root.appendChild(wrap);
    const input = $('#cmdk-input');
    const list = $('#cmdk-list');
    let items = [];
    const base = [
      { label: 'Create issue', hint: 'C', run: () => { close(); IP.openCreateIssue(); } },
      { label: 'Go home', hint: 'G H', run: () => { close(); IP.go('/'); } },
      { label: 'Inbox', hint: 'G I', run: () => { close(); IP.go('/inbox'); } },
      { label: 'My issues', hint: 'G M', run: () => { close(); IP.go('/my-issues'); } },
      { label: 'Settings', hint: '', run: () => { close(); IP.go('/settings'); } },
    ];
    S.projects.forEach((p) => base.push({ label: 'Project · ' + p.name, hint: p.key, run: () => { close(); IP.go('/p/' + p.key); } }));
    const renderList = async (q) => {
      items = base.filter((b) => b.label.toLowerCase().includes(q.toLowerCase()));
      let issues = [];
      if (q.trim().length > 0) {
        try { issues = await IP.api('/issues/search?q=' + encodeURIComponent(q) + '&limit=8'); } catch (_) {}
        (issues || []).slice(0, 8).forEach((x) => {
          items.push({ label: x.key + '  ' + x.title, hint: x.projectKey, run: () => { close(); IP.openIssue(x.id); } });
        });
      }
      list.innerHTML = items.length ? items.map((it, i) => `<div class="cmdk-item${i === 0 ? ' sel' : ''}" data-i="${i}">${IP.ic('issues', 'sm')}<span>${esc(it.label)}</span><span class="hint">${esc(it.hint || '')}</span></div>`).join('') : '<div style="padding:18px;color:var(--muted-foreground)">No results</div>';
      $$('.cmdk-item', list).forEach((el) => el.addEventListener('click', () => items[+el.dataset.i].run()));
    };
    const close = () => { wrap.remove(); cmdOpen = false; document.removeEventListener('keydown', onKey); };
    const onKey = (e) => {
      if (e.key === 'Escape') { close(); }
      if (e.key === 'Enter') { const sel = $('.cmdk-item.sel', list); if (sel) items[+sel.dataset.i].run(); }
      if (e.key === 'ArrowDown' || e.key === 'ArrowUp') {
        e.preventDefault();
        const all = $$('.cmdk-item', list);
        if (!all.length) return;
        let idx = all.findIndex((x) => x.classList.contains('sel'));
        idx = e.key === 'ArrowDown' ? Math.min(all.length - 1, idx + 1) : Math.max(0, idx - 1);
        all.forEach((x) => x.classList.remove('sel'));
        all[idx].classList.add('sel');
        all[idx].scrollIntoView({ block: 'nearest' });
      }
    };
    wrap.addEventListener('mousedown', (e) => { if (e.target === wrap) close(); });
    document.addEventListener('keydown', onKey);
    input.addEventListener('input', () => renderList(input.value));
    input.focus();
    renderList('');
  };

  // ---------- keyboard ----------
  document.addEventListener('keydown', (e) => {
    if (e.defaultPrevented) return;
    const tag = (e.target.tagName || '').toLowerCase();
    const typing = tag === 'input' || tag === 'textarea' || tag === 'select' || e.target.isContentEditable;
    if ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === 'k') { e.preventDefault(); IP.openCommand(); return; }
    if (typing || e.metaKey || e.ctrlKey || e.altKey) return;
    if (e.key === '?') { e.preventDefault(); IP.showHotkeys(); }
    if (e.key === 'c') { e.preventDefault(); IP.openCreateIssue(); }
    if (e.key === '/') { e.preventDefault(); IP.openCommand(); }
  });

  IP.showHotkeys = function () {
    IP.modal({ title: 'Keyboard shortcuts', submit: 'Done', body: `<div class="stack">${[
      ['C', 'Create issue'], ['⌘K', 'Command palette'], ['/', 'Search'], ['G then H', 'Home'], ['G then I', 'Inbox'], ['Esc', 'Close panels'], ['?', 'This dialog'],
    ].map(([k, v]) => `<div class="spread" style="padding:6px 0"><span>${v}</span><span class="kbd">${k}</span></div>`).join('')}</div>`, onSubmit: async () => {} });
  };

  // ---------- shell ----------
  function navItem(label, icon, active, opts) {
    opts = opts || {};
    const attrs = opts.href ? 'data-nav="' + esc(opts.href) + '"' : '';
    return `<div class="nav-item${active ? ' active' : ''}" ${attrs} ${opts.act ? 'data-act="' + opts.act + '"' : ''}>
      ${icon ? (opts.dot ? '<span class="dot" style="background:' + opts.dot + '"></span>' : IP.ic(icon, 'sm')) : ''}
      <span>${esc(label)}</span>${opts.count != null ? '<span class="count">' + opts.count + '</span>' : ''}</div>`;
  }

  function renderShell(route) {
    const projectKey = route.name === 'project' || route.name === 'doc' || route.name === 'cycle' || route.name === 'initiative' || route.name === 'note' ? route.key : null;
    const activeProject = S.projects.find((p) => p.key === projectKey) || null;
    const inProject = !!activeProject;
    const projectTabs = [
      ['list', 'Issues', 'issues'], ['board', 'Board', 'board'], ['timeline', 'Timeline', 'timeline'], ['calendar', 'Calendar', 'calendar'],
    ];
    const topbar = inProject ? `
      <div class="crumbs">
        <span class="proj-icon" style="width:20px;height:20px;border-radius:6px;background:${esc(activeProject.color || '#8b5cf6')};display:grid;place-items:center;font-size:9px;font-weight:700;color:#fff">${esc(activeProject.key.slice(0, 2))}</span>
        <span class="pkey">${esc(activeProject.key)}</span>
        <h1>${esc(activeProject.name)}</h1>
      </div>
      <div class="grow"></div>
      <div class="view-tabs">${projectTabs.map(([id, label, icon]) => `<button class="view-tab${(route.tab || 'list') === id ? ' active' : ''}" data-nav="/p/${esc(activeProject.key)}/${id}">${IP.ic(icon, 'sm')}<span>${label}</span></button>`).join('')}</div>
      <button class="search-btn" data-act="cmdk">${IP.ic('search', 'sm')}<span>Search</span><span class="grow"></span><span class="kbd">⌘K</span></button>
      <button class="btn primary" data-act="new-issue">${IP.ic('plus', 'sm')}<span>New issue</span></button>
    ` : `
      <div class="crumbs"><h1>${esc(B.appName || "It's a Plan")}</h1></div>
      <div class="grow"></div>
      <button class="search-btn" data-act="cmdk">${IP.ic('search', 'sm')}<span>Search</span><span class="grow"></span><span class="kbd">⌘K</span></button>
      <button class="btn" data-act="new-issue">${IP.ic('plus', 'sm')}<span>New issue</span></button>
    `;

    const projItems = S.projects.map((p) => navItem(p.name, null, p.key === projectKey, { href: '/p/' + p.key, dot: p.color || '#8b5cf6', count: p.openIssueCount != null ? p.openIssueCount : undefined })).join('');
    const scoped = inProject ? [
      ['overview', 'Overview', 'grid'], ['cycles', 'Cycles', 'cycles'], ['initiatives', 'Initiatives', 'initiative'],
      ['docs', 'Docs', 'docs'], ['notes', 'Notes', 'notes'], ['dashboards', 'Dashboards', 'dashboard'],
      ['agents', 'Agents', 'agents'], ['settings', 'Project settings', 'settings'],
    ].filter(([id]) => {
      if (!activeProject) return false;
      if (id === 'cycles') return activeProject.cyclesEnabled !== false;
      if (id === 'initiatives') return activeProject.initiativesEnabled !== false;
      if (id === 'docs') return activeProject.documentsEnabled !== false;
      if (id === 'notes') return activeProject.notesEnabled !== false;
      if (id === 'dashboards') return activeProject.dashboardsEnabled !== false;
      return true;
    }).map(([id, label, icon]) => navItem(label, icon, route.tab === id, { href: '/p/' + activeProject.key + '/' + id })).join('') : '';

    const teamLinks = (S.teams || []).slice(0, 4).map((t) => navItem(t.name, 'team', false, { href: '/team/' + t.id + '/settings' })).join('');

    return `
      <div class="app">
        <aside class="sidebar">
          <div class="ws-switch" data-act="ws-switch">
            <span class="ws-logo">${esc((S.ws && S.ws.name || 'W').slice(0, 1).toUpperCase())}</span>
            <span class="grow txt"><div class="ws-name">${esc(S.ws ? S.ws.name : 'Workspace')}</div><div class="ws-sub">${S.workspaces.length > 1 ? S.workspaces.length + ' workspaces' : 'Free plan'}</div></span>
            ${IP.ic('chevronDown', 'sm')}
          </div>
          <div class="side-scroll">
            ${navItem('Home', 'home', route.name === 'home', { href: '/' })}
            ${navItem('Inbox', 'inbox', route.name === 'inbox', { href: '/inbox', count: S.unread || undefined })}
            ${navItem('My issues', 'issues', route.name === 'myissues', { href: '/my-issues' })}
            ${navItem('Agents', 'agents', route.name === 'agents', { href: '/agents' })}
            <div class="nav-group">
              <div class="nav-label"><span>Projects</span><span class="act" data-act="new-project" style="cursor:pointer">${IP.ic('plus', 'sm')}</span></div>
              ${projItems || '<div class="small muted" style="padding:4px 8px">No projects yet</div>'}
            </div>
            ${scoped ? `<div class="nav-group"><div class="nav-label"><span>${esc(activeProject.key)}</span></div>${scoped}</div>` : ''}
            ${teamLinks ? `<div class="nav-group"><div class="nav-label"><span>Teams</span></div>${teamLinks}</div>` : ''}
          </div>
          <div class="side-foot">
            <div class="nav-item" data-nav="/settings">${IP.ic('settings', 'sm')}<span class="txt">Settings</span></div>
            <div class="nav-item" data-act="theme">${IP.ic('sparkle', 'sm')}<span class="txt">Toggle theme</span></div>
            <div class="user-row" data-nav="/settings">
              ${avatar(S.user, 'lg')}
              <span class="grow txt"><div class="nm">${esc(S.user ? S.user.name : '')}</div><div class="em">${esc(S.user ? S.user.email : '')}</div></span>
              <span data-act="logout" title="Sign out" style="cursor:pointer;color:var(--muted-foreground)">${IP.ic('logout', 'sm')}</span>
            </div>
          </div>
        </aside>
        <div class="main">
          <div class="topbar">${topbar}</div>
          <div class="content" id="content"><div class="loading-block"><div class="spinner"></div></div></div>
        </div>
      </div>`;
  }

  // ---------- global click delegation ----------
  document.addEventListener('click', (e) => {
    const nav = e.target.closest('[data-nav]');
    if (nav) { e.preventDefault(); IP.go(nav.dataset.nav); return; }
    const actEl = e.target.closest('[data-act]');
    if (actEl) {
      const act = actEl.dataset.act;
      if (act === 'cmd') return;
      if (act === 'cmdk') return IP.openCommand();
      if (act === 'theme') return IP.toggleTheme();
      if (act === 'logout') { e.stopPropagation(); return logout(true); }
      if (act === 'new-issue') return IP.openCreateIssue(actEl.dataset.project);
      if (act === 'new-project') return IP.openNewProject();
      if (act === 'ws-switch') return IP.openWorkspaceSwitcher();
      if (act && IP.actions && IP.actions[act]) return IP.actions[act](actEl);
      return;
    }
  });

  // ---------- render ----------
  async function render() {
    const route = parseRoute(location.pathname);
    S.route = route;
    if (route.name === 'login') { renderAuth('login'); return; }
    if (route.name === 'setup') { renderAuth('setup'); return; }
    if (route.name === 'invite') return IP.renderInvite(route.token);
    if (route.name === 'share') return IP.renderShare(route.kind, route.token);
    if (!S.user) { await boot(); return; }
    if (route.name === 'issuepage') {
      $('#root').innerHTML = renderShell({ name: 'home' });
      await IP.renderHome($('#content'));
      IP.openIssue(route.id, true);
      return;
    }
    $('#root').innerHTML = renderShell(route);
    const content = $('#content');
    try {
      switch (route.name) {
        case 'home': await IP.renderHome(content); break;
        case 'inbox': await IP.renderInbox(content); break;
        case 'myissues': await IP.renderMyIssues(content); break;
        case 'search': await IP.renderSearch(content, route.q); break;
        case 'agents': await IP.renderAgentsPage(content); break;
        case 'settings': await IP.renderSettings(content, route.tab); break;
        case 'team-settings': await IP.renderTeamSettings(content, route.id); break;
        case 'workspace-settings': await IP.renderWorkspaceSettings(content, route.id); break;
        case 'project': await IP.renderProject(content, route.key, route.tab); break;
        case 'doc': await IP.renderDoc(content, route.key, route.id); break;
        case 'cycle': await IP.renderCycle(content, route.key, route.id); break;
        case 'initiative': await IP.renderInitiative(content, route.key, route.id); break;
        case 'note': await IP.renderNote(content, route.key, route.id); break;
        default: await IP.renderHome(content);
      }
    } catch (err) {
      content.innerHTML = '<div class="page"><div class="empty"><div class="icon-wrap">' + IP.ic('alert') + '</div><div class="big">Could not load this page</div><div>' + esc(err.message) + '</div><div style="margin-top:14px"><button class="btn" data-act="reload">Try again</button></div></div></div>';
      IP.actions.reload = () => render();
    }
    if (route.tab === 'issue' && route.issueId) IP.openIssue(route.issueId, true);
    if (route.tab === 'list') {
      // no-op; list loaded above
    }
    if (route.name === 'project' && route.tab === 'settings') {
      // settings handles itself
    }
  }
  IP.render = render;
  IP.boot = boot;

  // Workspace switcher
  IP.openWorkspaceSwitcher = function () {
    const body = `<div class="stack">${S.workspaces.map((w) => `<div class="list-item" data-ws="${w.id}" style="cursor:pointer">${avatar({ name: w.name })}<div><div class="nm">${esc(w.name)}</div><div class="em">${esc(w.slug)}</div></div>${S.ws && S.ws.id === w.id ? '<span style="margin-left:auto;color:var(--violet)">' + IP.ic('check', 'sm') + '</span>' : ''}</div>`).join('')}</div>`;
    const m = IP.modal({ title: 'Switch workspace', submit: 'Done', body, onSubmit: async () => {} });
    $$('#modal-form [data-ws]').forEach((el) => el.addEventListener('click', async () => {
      S.ws = S.workspaces.find((w) => w.id === +el.dataset.ws);
      await loadProjects();
      m.close();
      IP.go('/');
    }));
  };

  // New project
  IP.openNewProject = function () {
    const teamOpts = (S.teams || []).map((t) => `<option value="${t.id}">${esc(t.name)}</option>`).join('');
    IP.modal({
      title: 'New project',
      submit: 'Create project',
      body: `
        <div class="field"><label>Team</label><select class="select" name="teamId" required>${teamOpts || '<option value="">No teams</option>'}</select></div>
        <div class="row" style="gap:10px"><div class="field grow"><label>Name</label><input class="input" name="name" required placeholder="Product roadmap"></div>
        <div class="field" style="width:120px"><label>Key</label><input class="input" name="key" placeholder="PRD" maxlength="5" style="text-transform:uppercase"></div></div>
        <div class="field"><label>Description</label><textarea class="textarea" name="description" placeholder="What is this project for?"></textarea></div>`,
      onSubmit: async (fd) => {
        const teamId = fd.get('teamId');
        if (!teamId) throw new Error('Create a team first');
        const p = await IP.api('/teams/' + teamId + '/projects', { method: 'POST', body: {
          name: fd.get('name'), key: (fd.get('key') || '').toUpperCase() || undefined, description: fd.get('description'),
        } });
        await loadProjects();
        IP.go('/p/' + p.key);
      },
    });
  };

  // resume
  if (document.readyState === 'complete') boot();
  else document.addEventListener('DOMContentLoaded', boot);
})();
