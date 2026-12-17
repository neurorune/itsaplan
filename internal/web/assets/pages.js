/* Home, inbox, my issues, search, agents, settings, invites. */
(function () {
  'use strict';
  const IP = window.IP;
  const { esc, ic, api, toast, avatar } = IP;
  const S = IP.S;

  // ---------- tiny markdown ----------
  IP.md = function (src) {
    if (!src) return '';
    let out = esc(src);
    const codeBlocks = [];
    out = out.replace(/```([\s\S]*?)```/g, (_, code) => {
      codeBlocks.push('<pre><code>' + code.replace(/^\w*\n/, '') + '</code></pre>');
      return '\u0000CB' + (codeBlocks.length - 1) + '\u0000';
    });
    out = out.replace(/^### (.+)$/gm, '<h3>$1</h3>')
      .replace(/^## (.+)$/gm, '<h2>$1</h2>')
      .replace(/^# (.+)$/gm, '<h1>$1</h1>')
      .replace(/^> (.+)$/gm, '<blockquote>$1</blockquote>')
      .replace(/^[-*] (.+)$/gm, '<li>$1</li>')
      .replace(/^\d+\. (.+)$/gm, '<li>$1</li>')
      .replace(/\*\*([^*]+)\*\*/g, '<strong>$1</strong>')
      .replace(/\*([^*]+)\*/g, '<em>$1</em>')
      .replace(/`([^`]+)`/g, '<code>$1</code>')
      .replace(/\[([^\]]+)\]\((https?:[^)]+)\)/g, '<a href="$2" target="_blank" rel="noopener">$1</a>')
      .replace(/\n/g, '<br>');
    out = out.replace(/(<li>[\s\S]*?<\/li>)(?!\s*<li>)/g, (m) => '<ul>' + m + '</ul>');
    out = out.replace(/\u0000CB(\d+)\u0000/g, (_, i) => codeBlocks[+i]);
    return out;
  };

  // ---------- shared bits ----------
  function greeting() {
    const h = new Date().getHours();
    return h < 5 ? 'Working late' : h < 12 ? 'Good morning' : h < 18 ? 'Good afternoon' : 'Good evening';
  }
  function issueRow(x) {
    const over = x.dueDate && new Date(x.dueDate) < new Date() && x.stateType !== 'completed' && x.stateType !== 'canceled';
    return `<div class="issue-row" data-open="${x.id}">
      ${IP.priorityBadge(x.priority)}
      <span class="key">${esc(x.key)}</span>
      <span class="title">${esc(x.title)}</span>
      <span class="meta">
        ${x.columnName ? `<span class="badge">${esc(x.columnName)}</span>` : ''}
        ${(x.labels || []).slice(0, 2).map((l) => IP.labelPill(l)).join('')}
        ${x.dueDate ? `<span class="due${over ? ' over' : ''}">${esc(IP.fmtDate(x.dueDate))}</span>` : ''}
        ${x.assigneeName ? avatar({ name: x.assigneeName }, 'sm') : '<span class="avatar sm" style="opacity:.35">?</span>'}
      </span>
    </div>`;
  }
  IP.issueRow = issueRow;
  function bindIssueRows(root) {
    root.querySelectorAll('[data-open]').forEach((el) => {
      el.addEventListener('click', (e) => {
        if (e.target.closest('a,button,select,input')) return;
        IP.openIssue(+el.dataset.open);
      });
    });
  }
  IP.bindIssueRows = bindIssueRows;

  function groupIssues(issues) {
    const groups = {};
    (issues || []).forEach((x) => {
      const k = x.stateType || 'unstarted';
      (groups[k] = groups[k] || []).push(x);
    });
    const order = ['backlog', 'unstarted', 'started', 'completed', 'canceled'];
    const names = { backlog: 'Backlog', unstarted: 'Todo', started: 'In progress', completed: 'Done', canceled: 'Canceled' };
    return order.filter((k) => groups[k] && groups[k].length).map((k) => {
      const items = groups[k];
      return `<div class="group-head">${ic(k === 'completed' ? 'check' : 'board', 'sm')}<span>${names[k]}</span><span class="cnt">${items.length}</span></div>${items.map(issueRow).join('')}`;
    }).join('');
  }
  IP.groupIssues = groupIssues;

  // ---------- home ----------
  IP.renderHome = async function (root) {
    const [counts, issues, notes] = await Promise.all([
      api('/me/home/counts').catch(() => ({})),
      api('/issues?limit=9').catch(() => []),
      api('/notifications?limit=6').catch(() => ({ notifications: [] })),
    ]);
    S.unread = notes.unread || S.unread;
    const projCards = S.projects.slice(0, 8).map((p) => `<div class="card click" data-proj="${esc(p.key)}">
      <div class="row" style="margin-bottom:10px"><span class="dot" style="width:22px;height:22px;border-radius:7px;background:${esc(p.color || '#8b5cf6')}"></span><div class="grow"><div style="font-weight:600;font-size:13px">${esc(p.name)}</div><div class="small muted">${esc(p.key)}</div></div>${ic('chevron', 'sm')}</div>
      <div class="small muted">${esc((p.description || 'No description yet').slice(0, 90))}</div>
    </div>`).join('');

    root.innerHTML = `<div class="page">
      <div class="home-hero"><div class="spread" style="align-items:flex-end"><div><h2>${greeting()}, ${esc((S.user.name || '').split(' ')[0])}</h2><p>Here's what's moving across ${esc(S.ws ? S.ws.name : 'your workspace')}.</p></div><button class="btn" data-act="cmdk">${ic('search', 'sm')} Jump to anything <span class="kbd">⌘K</span></button></div></div>
      <div class="metric-strip">
        <div class="metric"><div class="n">${counts.assigned || 0}</div><div class="t">Assigned to you</div></div>
        <div class="metric"><div class="n">${counts.overdue || 0}</div><div class="t">Overdue</div></div>
        <div class="metric"><div class="n">${counts.created || 0}</div><div class="t">Created by you</div></div>
        <div class="metric"><div class="n">${counts.watching || 0}</div><div class="t">Watching</div></div>
        <div class="metric"><div class="n">${S.projects.length}</div><div class="t">Projects</div></div>
      </div>
      <div class="two-col">
        <div class="stack" style="gap:18px">
          <div class="section"><div class="section-head"><h3>Your issues</h3><button class="btn ghost sm" data-nav="/my-issues">View all ${ic('chevron', 'sm')}</button></div>
            ${(issues || []).length ? issues.map(issueRow).join('') : '<div class="empty"><div class="big">Nothing assigned</div><div>You are all caught up.</div></div>'}
          </div>
          <div><div class="spread" style="margin-bottom:10px"><h3 style="margin:0;font-size:14px">Projects</h3><button class="btn sm" data-act="new-project">${ic('plus', 'sm')} New project</button></div>
          <div class="grid-cards">${projCards || '<div class="card muted">No projects yet. Create one to get started.</div>'}</div></div>
        </div>
        <div class="section"><div class="section-head"><h3>Inbox</h3><button class="btn ghost sm" data-nav="/inbox">Open ${ic('chevron', 'sm')}</button></div>
          ${(notes.notifications || []).length ? notes.notifications.map((n) => `<div class="list-item" style="padding:9px 12px;cursor:pointer" data-notif="${n.id}">${avatar({ name: n.actorName || 'System' }, 'sm')}<div class="grow"><div class="nm">${esc(notificationTitle(n))}</div><div class="em">${esc(n.issueTitle || n.projectName || '')} · ${esc(IP.timeAgo(n.createdAt))}</div></div>${!n.readAt ? '<span class="dot" style="background:var(--violet)"></span>' : ''}</div>`).join('') : '<div class="empty"><div class="big">Inbox zero</div><div>Notifications about your issues land here.</div></div>'}
        </div>
      </div>
    </div>`;
    root.querySelectorAll('[data-proj]').forEach((el) => el.addEventListener('click', () => IP.go('/p/' + el.dataset.proj)));
    root.querySelectorAll('[data-notif]').forEach((el) => el.addEventListener('click', () => openNotification(+el.dataset.notif)));
    bindIssueRows(root);
  };

  function notificationTitle(n) {
    const who = n.actorName || 'Someone';
    switch (n.type) {
      case 'issue.created': return who + ' created an issue';
      case 'issue.updated': return who + ' updated an issue';
      case 'issue.commented': case 'issue.comment': return who + ' commented';
      case 'issue.assigned': return who + ' assigned you an issue';
      case 'issue.status_changed': return who + ' changed the status';
      case 'run.completed': return 'An agent finished a run';
      case 'run.failed': return 'An agent run failed';
      default: return who + ' · ' + String(n.type || 'notification').replace(/[._]/g, ' ');
    }
  }

  async function openNotification(id) {
    try {
      await api('/notifications/' + id + '/read', { method: 'POST', body: { read: true } });
      const res = await api('/notifications?limit=100');
      const n = (res.notifications || []).find((x) => x.id === id);
      if (n && n.issueId) IP.openIssue(n.issueId);
      else if (n && n.projectKey) IP.go('/p/' + n.projectKey);
    } catch (e) { toast(e.message, true); }
  }

  // ---------- inbox ----------
  IP.renderInbox = async function (root) {
    const showAll = new URLSearchParams(location.search).get('all') === '1';
    const res = await api('/notifications?limit=100' + (showAll ? '' : '&unread=1'));
    const items = res.notifications || [];
    root.innerHTML = `<div class="page">
      <div class="page-head"><div><h2>Inbox</h2><p>${showAll ? 'Everything that happened, newest first.' : 'Only unread notifications.'}</p></div>
        <div class="row"><button class="btn sm" data-nav="/inbox${showAll ? '' : '?all=1'}">${showAll ? 'Unread only' : 'Show all'}</button><button class="btn sm" data-act="read-all">${ic('check', 'sm')} Mark all read</button></div></div>
      <div class="section">${items.length ? items.map((n) => `<div class="list-item" style="padding:10px 14px;cursor:pointer" data-notif="${n.id}">
        ${avatar({ name: n.actorName || 'System' }, 'sm')}
        <div class="grow"><div class="nm">${esc(notificationTitle(n))}${n.issueKey ? ` <span class="mono muted">${esc(n.issueKey)}</span>` : ''}</div>
        <div class="em">${esc(n.issueTitle || '')}${n.projectName ? ' · ' + esc(n.projectName) : ''} · ${esc(IP.timeAgo(n.createdAt))}</div></div>
        ${!n.readAt ? '<span class="dot" style="background:var(--violet)"></span>' : ''}
        <button class="btn ghost sm" data-del-notif="${n.id}" title="Remove">${ic('close', 'sm')}</button>
      </div>`).join('') : `<div class="empty"><div class="icon-wrap">${ic('inbox')}</div><div class="big">Inbox zero</div><div>You're all caught up.</div></div>`}</div></div>`;
    root.querySelectorAll('[data-notif]').forEach((el) => el.addEventListener('click', (e) => {
      if (e.target.closest('[data-del-notif]')) return;
      openNotification(+el.dataset.notif);
    }));
    root.querySelectorAll('[data-del-notif]').forEach((el) => el.addEventListener('click', async (e) => {
      e.stopPropagation();
      try { await api('/notifications/' + el.dataset.delNotif, { method: 'DELETE' }); el.closest('.list-item').remove(); } catch (err) { toast(err.message, true); }
    }));
    IP.actions['read-all'] = async () => {
      try { await api('/notifications/read-all', { method: 'POST' }); S.unread = 0; toast('All caught up'); IP.render(); } catch (e) { toast(e.message, true); }
    };
  };

  // ---------- my issues ----------
  IP.renderMyIssues = async function (root) {
    const tab = new URLSearchParams(location.search).get('tab') || 'assigned';
    const all = await api('/issues?all=1&limit=300');
    const uid = S.user.id;
    let list = all || [];
    if (tab === 'assigned') list = list.filter((x) => x.assigneeUserId === uid);
    else if (tab === 'created') list = list.filter((x) => x.createdByUserId === uid);
    else if (tab === 'watching') list = (await api('/issues?all=1&limit=300')).filter((x) => x.watching);
    else if (tab === 'favorites') list = await api('/issues/favorites').catch(() => []);
    root.innerHTML = `<div class="page">
      <div class="page-head"><div><h2>My issues</h2><p>Everything that needs your attention, across projects.</p></div><button class="btn primary" data-act="new-issue">${ic('plus', 'sm')} New issue</button></div>
      <div class="tabs">${[['assigned', 'Assigned'], ['created', 'Created'], ['favorites', 'Favorites']].map(([k, l]) => `<div class="tab${tab === k ? ' active' : ''}" data-nav="/my-issues?tab=${k}">${l}</div>`).join('')}</div>
      <div class="section">${list.length ? list.map(issueRow).join('') : `<div class="empty"><div class="icon-wrap">${ic('issues')}</div><div class="big">Nothing here</div><div>Issues assigned to you will show up here.</div></div>`}</div>
    </div>`;
    bindIssueRows(root);
  };

  // ---------- search ----------
  IP.renderSearch = async function (root, q) {
    let issues = [], docs = [], initiatives = [];
    if (q) {
      [issues, docs, initiatives] = await Promise.all([
        api('/issues/search?q=' + encodeURIComponent(q) + '&limit=30').catch(() => []),
        api('/projects/documents/search?q=' + encodeURIComponent(q)).catch(() => []),
        api('/initiatives/search?q=' + encodeURIComponent(q)).catch(() => []),
      ]);
    }
    root.innerHTML = `<div class="page">
      <div class="page-head"><div><h2>Search</h2><p>${q ? 'Results for “' + esc(q) + '”' : 'Search across issues, docs, initiatives and projects.'}</p></div></div>
      <div class="field" style="max-width:520px"><input class="input" id="search-input" placeholder="Search everything…" value="${esc(q)}" autofocus></div>
      ${q ? `
      <div class="section" style="margin-bottom:14px"><div class="section-head"><h3>Issues</h3><span class="badge">${issues.length}</span></div>${issues.length ? issues.map(issueRow).join('') : '<div class="empty">No issues matched.</div>'}</div>
      ${docs.length ? `<div class="section" style="margin-bottom:14px"><div class="section-head"><h3>Docs</h3><span class="badge">${docs.length}</span></div>${docs.map((d) => `<div class="list-item" style="padding:9px 14px;cursor:pointer" data-doc="${d.id}">${ic('docs', 'sm')}<div class="grow"><div class="nm">${esc(d.title)}</div><div class="em">${esc(d.projectKey || '')}</div></div></div>`).join('')}</div>` : ''}
      ${initiatives.length ? `<div class="section"><div class="section-head"><h3>Initiatives</h3><span class="badge">${initiatives.length}</span></div>${initiatives.map((i) => `<div class="list-item" style="padding:9px 14px">${ic('initiative', 'sm')}<div class="grow"><div class="nm">${esc(i.title)}</div><div class="em">${esc(i.status)}</div></div></div>`).join('')}</div>` : ''}
      ` : '<div class="empty"><div class="icon-wrap">' + ic('search') + '</div><div class="big">Search your workspace</div><div>Try a project key, an issue title, or an author.</div></div>'}
    </div>`;
    const inp = root.querySelector('#search-input');
    let t;
    inp.addEventListener('input', () => {
      clearTimeout(t);
      t = setTimeout(() => { history.replaceState({}, '', '/search?q=' + encodeURIComponent(inp.value)); IP.renderSearch(root, inp.value); }, 280);
    });
    bindIssueRows(root);
    root.querySelectorAll('[data-doc]').forEach((el) => el.addEventListener('click', async () => {
      try {
        const d = await api('/documents/' + el.dataset.doc + '/location');
        IP.go('/p/' + d.projectKey + '/doc/' + d.id);
      } catch (e) { toast(e.message, true); }
    }));
  };

  // ---------- agents page ----------
  IP.renderAgentsPage = async function (root) {
    const teams = S.teams || [];
    const lists = await Promise.all(teams.map((t) => api('/teams/' + t.id + '/ai-agents').catch(() => [])));
    const agents = [].concat.apply([], lists).map((x) => (x && x.agent) ? Object.assign({}, x.agent, { projectIds: x.projectIds }) : x);
    const runs = await Promise.all(teams.map((t) => api('/teams/' + t.id + '/agent-runs/queue').catch(() => [])));
    const allRuns = [].concat.apply([], runs);
    root.innerHTML = `<div class="page">
      <div class="page-head"><div><h2>Agents</h2><p>Autonomous teammates that claim issues and work in the background.</p></div><span class="badge violet">${agents.length} agents</span></div>
      <div class="two-col">
        <div class="grid-cards">${agents.length ? agents.map((a) => `<div class="card agent-card">
          <div class="top"><span class="ws-logo" style="background:${a.color || 'linear-gradient(135deg,#a78bfa,#6d28d9)'}">${esc((a.name || 'A').slice(0, 1))}</span><div class="grow"><h4>${esc(a.name)}</h4><div class="small muted">@${esc(a.username || 'agent')} · ${esc(a.kind || 'agent')}</div></div><span class="badge ${a.isActive === false ? '' : 'violet'}">${a.isActive === false ? 'paused' : 'active'}</span></div>
          <p>${esc(a.description || 'No description.')}</p>
          <div class="row" style="margin-top:10px;gap:8px"><span class="small muted">${esc(a.model || 'default model')}</span><div class="grow"></div><button class="btn sm" data-agent="${a.id}" data-team="${a.teamId}">Open</button></div>
        </div>`).join('') : `<div class="empty"><div class="icon-wrap">${ic('agents')}</div><div class="big">No agents yet</div><div>Create an agent from a project to get started.</div></div>`}</div>
        <div class="section"><div class="section-head"><h3>Run queue</h3><span class="badge">${allRuns.length}</span></div><div class="section-body">${allRuns.length ? allRuns.slice(0, 12).map((r) => `<div class="run-row"><span class="status-pill st-${esc(r.status || 'queued')}">${esc(r.status || 'queued')}</span><span class="grow">${esc(r.issueTitle || r.agentName || 'Run #' + r.id)}</span><span class="muted">${esc(IP.timeAgo(r.createdAt))}</span></div>`).join('') : '<div class="small muted">The queue is empty.</div>'}</div></div>
      </div>
    </div>`;
    root.querySelectorAll('[data-agent]').forEach((el) => el.addEventListener('click', () => {
      const agent = agents.find((a) => a.id === +el.dataset.agent);
      const proj = S.projects.find((p) => p.teamId === +el.dataset.team);
      if (proj) IP.go('/p/' + proj.key + '/agents');
    }));
  };

  // ---------- settings ----------
  IP.renderSettings = async function (root, tab) {
    const tabs = [['profile', 'Profile'], ['appearance', 'Appearance'], ['notifications', 'Notifications'], ['api', 'API keys'], ['workspace', 'Workspace'], ['about', 'About']];
    root.innerHTML = `<div class="page"><div class="page-head"><div><h2>Settings</h2><p>Your account and workspace preferences.</p></div></div>
      <div class="settings-grid"><div class="settings-nav">${tabs.map(([k, l]) => `<a class="${tab === k ? 'active' : ''}" data-nav="/settings?tab=${k}">${l}</a>`).join('')}</div><div class="settings-body" id="settings-body"><div class="loading-block"><div class="spinner"></div></div></div></div></div>`;
    const body = root.querySelector('#settings-body');
    if (tab === 'profile') {
      body.innerHTML = `<h3>Profile</h3><p class="hint">How you appear to teammates.</p>
        <div class="avatar-pick" style="margin-bottom:18px">${avatar(S.user, 'lg')}<div><button class="btn sm" data-act="upload-avatar">${ic('disk', 'sm')} Upload photo</button><div class="small muted" style="margin-top:4px">PNG, JPG or GIF up to 5 MB.</div></div><input type="file" id="avatar-file" class="hidden" accept="image/*"></div>
        <form id="profile-form"><div class="field"><label>Name</label><input class="input" name="name" value="${esc(S.user.name)}"></div>
        <div class="field"><label>Username</label><input class="input" name="username" value="${esc(S.user.username || '')}"></div>
        <div class="field"><label>Email</label><input class="input" value="${esc(S.user.email)}" disabled></div>
        <button class="btn primary">Save profile</button></form>
        <hr class="sep"><h3>Password</h3><p class="hint">Use at least 8 characters.</p>
        <form id="password-form"><div class="field"><label>Current password</label><input class="input" type="password" name="current" autocomplete="current-password"></div><div class="field"><label>New password</label><input class="input" type="password" name="next" autocomplete="new-password"></div><button class="btn">Change password</button></form>`;
      body.querySelector('#profile-form').addEventListener('submit', async (e) => {
        e.preventDefault();
        const fd = new FormData(e.target);
        try {
          const r = await api('/me', { method: 'PATCH', body: { name: fd.get('name'), username: fd.get('username') } });
          S.user = r.user; S.me.user = r.user; toast('Profile saved'); IP.render();
        } catch (err) { toast(err.message, true); }
      });
      body.querySelector('#password-form').addEventListener('submit', async (e) => {
        e.preventDefault();
        const fd = new FormData(e.target);
        try { await api('/me/password', { method: 'PATCH', body: { currentPassword: fd.get('current'), newPassword: fd.get('next') } }); toast('Password changed'); e.target.reset(); } catch (err) { toast(err.message, true); }
      });
      const file = body.querySelector('#avatar-file');
      body.querySelector('[data-act="upload-avatar"]').addEventListener('click', () => file.click());
      file.addEventListener('change', async () => {
        if (!file.files[0]) return;
        const fd = new FormData(); fd.append('file', file.files[0]);
        try { await api('/me/avatar', { method: 'POST', body: fd }); toast('Avatar updated'); S.user.image = '/avatars/' + S.user.id + '/raw?' + Date.now(); body.querySelector('.avatar').innerHTML = '<img src="' + S.user.image + '" alt="">'; } catch (err) { toast(err.message, true); }
      });
    } else if (tab === 'appearance') {
      body.innerHTML = `<h3>Appearance</h3><p class="hint">The UI follows your preference on this device.</p>
        <div class="row" style="gap:10px"><button class="btn ${S.theme === 'dark' ? 'primary' : ''}" data-act="set-dark">Dark</button><button class="btn ${S.theme === 'light' ? 'primary' : ''}" data-act="set-light">Light</button></div>
        <hr class="sep"><h3>Work item layout</h3><p class="hint">Used when you open a project.</p>
        <select class="select" style="max-width:260px" id="default-view">${[['list', 'List'], ['board', 'Board'], ['timeline', 'Timeline'], ['calendar', 'Calendar']].map(([v, l]) => `<option ${(S.user.preferences && S.user.preferences.defaultView) === v ? 'selected' : ''}>${l}</option>`).join('')}</select>`;
      body.querySelector('[data-act="set-dark"]').addEventListener('click', () => { if (!document.documentElement.classList.contains('dark')) IP.toggleTheme(); IP.render(); });
      body.querySelector('[data-act="set-light"]').addEventListener('click', () => { if (document.documentElement.classList.contains('dark')) IP.toggleTheme(); IP.render(); });
      body.querySelector('#default-view').addEventListener('change', async (e) => {
        try { await api('/me/preferences', { method: 'PATCH', body: { defaultView: e.target.value.toLowerCase() } }); toast('Saved'); } catch (err) { toast(err.message, true); }
      });
    } else if (tab === 'notifications') {
      const prefs = await api('/account/notification-preferences').catch(() => ({}));
      const rows = [['inApp', 'In-app notifications', 'Show notifications in the inbox.'], ['email', 'Email notifications', 'Send a summary by email.'], ['mentions', 'Mentions', 'When someone @mentions you.'], ['assignments', 'Assignments', 'When an issue is assigned to you.']];
      body.innerHTML = `<h3>Notifications</h3><p class="hint">Choose what reaches you.</p>${rows.map(([k, l, d]) => `<div class="list-item"><div class="grow"><div class="nm">${l}</div><div class="em">${d}</div></div><button class="switch ${prefs[k] !== false ? 'on' : ''}" data-pref="${k}"></button></div>`).join('')}`;
      body.querySelectorAll('[data-pref]').forEach((b) => b.addEventListener('click', async () => {
        const on = b.classList.toggle('on');
        const next = Object.assign({}, prefs, { [b.dataset.pref]: on });
        try { await api('/account/notification-preferences', { method: 'PATCH', body: next }); } catch (e) { toast(e.message, true); }
      }));
    } else if (tab === 'api') {
      const keys = await api('/me/api-keys').catch(() => []);
      body.innerHTML = `<h3>API keys</h3><p class="hint">Use keys with the REST API and integrations. Keys are shown once.</p>
        <div class="section"><div class="section-body">${keys.length ? keys.map((k) => `<div class="list-item"><span class="dot" style="background:var(--violet)"></span><div class="grow"><div class="nm">${esc(k.name || 'Untitled key')}</div><div class="em mono">${esc(k.prefix)}… · created ${esc(IP.fmtDate(k.createdAt))}</div></div><button class="btn ghost sm danger" data-del-key="${esc(k.id)}">${ic('trash', 'sm')}</button></div>`).join('') : '<div class="small muted">No API keys yet.</div>'}</div></div>
        <form id="key-form" class="row" style="margin-top:14px;gap:8px"><input class="input" name="name" placeholder="Key name (e.g. CI)" style="max-width:280px"><button class="btn primary">${ic('plus', 'sm')} Create key</button></form>
        <div id="new-key"></div>`;
      body.querySelector('#key-form').addEventListener('submit', async (e) => {
        e.preventDefault();
        const fd = new FormData(e.target);
        try {
          const k = await api('/me/api-keys', { method: 'POST', body: { name: fd.get('name') || 'API key' } });
          body.querySelector('#new-key').innerHTML = `<div class="card" style="margin-top:12px"><div class="small muted" style="margin-bottom:6px">Copy your new key now — it will not be shown again.</div><div class="row"><input class="input mono" value="${esc(k.key)}" readonly><button class="btn sm" id="copy-key">${ic('copy', 'sm')}</button></div></div>`;
          body.querySelector('#copy-key').onclick = () => { navigator.clipboard.writeText(k.key); toast('Copied'); };
          e.target.reset();
        } catch (err) { toast(err.message, true); }
      });
      body.querySelectorAll('[data-del-key]').forEach((b) => b.addEventListener('click', async () => {
        if (!confirm('Revoke this API key?')) return;
        try { await api('/me/api-keys/' + b.dataset.delKey, { method: 'DELETE' }); IP.renderSettings(root, 'api'); } catch (e) { toast(e.message, true); }
      }));
    } else if (tab === 'workspace') {
      const members = await api('/workspaces/' + S.ws.id + '/members').catch(() => ({}));
      const list = (members.members || members || []).map((m) => (m && m.user) ? Object.assign({ role: m.role }, m.user) : m);
      body.innerHTML = `<h3>Workspace</h3><p class="hint">${esc(S.ws.name)} · ${esc(S.ws.slug)}</p>
        <div class="section"><div class="section-head"><h3>Members</h3><span class="badge">${list.length}</span></div>${list.map((m) => `<div class="list-item" style="padding:9px 14px">${avatar(m)}<div class="grow"><div class="nm">${esc(m.name)}</div><div class="em">${esc(m.email)}</div></div><span class="badge">${esc(m.role || 'member')}</span></div>`).join('')}</div>
        <div class="row" style="margin-top:12px;gap:8px"><button class="btn" data-act="new-team">${ic('plus', 'sm')} New team</button><button class="btn" data-act="new-workspace">${ic('plus', 'sm')} New workspace</button></div>`;
    } else {
      body.innerHTML = `<h3>About</h3><p class="hint">It's a Plan, Go edition.</p>
        <div class="section"><div class="section-body"><div class="spread" style="padding:5px 0"><span class="muted">Version</span><span class="mono">${esc(IP.B.version)}</span></div><div class="spread" style="padding:5px 0"><span class="muted">License</span><span>AGPL-3.0-only</span></div><div class="spread" style="padding:5px 0"><span class="muted">API</span><a href="/docs" target="_blank" style="color:var(--violet)">Open API docs</a></div><div class="spread" style="padding:5px 0"><span class="muted">Keyboard</span><button class="btn sm" data-act="shortcuts">Shortcuts</button></div></div></div>`;
    }
  };

  IP.renderTeamSettings = async function (root, id) {
    const [team, members, roles, invites] = await Promise.all([
      api('/teams/' + id), api('/teams/' + id + '/members').catch(() => []), api('/teams/' + id + '/roles').catch(() => []), api('/teams/' + id + '/invites').catch(() => []),
    ]);
    const roleList = Array.isArray(roles) ? roles : (roles.items || []);
    const settings = await api('/teams/' + id + '/notification-settings').catch(() => ({}));
    const agentRows = await api('/teams/' + id + '/ai-agents').catch(() => []);
    const agents = (agentRows || []).map((x) => x.agent || x);
    const teamProjects = await api('/teams/' + id + '/projects').catch(() => []);
    root.innerHTML = `<div class="page"><div class="page-head"><div><h2>${esc(team.name)}</h2><p>Team settings, members and roles.</p></div><button class="btn primary" data-act="invite-team">${ic('plus', 'sm')} Invite people</button></div>
      <div class="two-col"><div class="stack" style="gap:16px">
        <div class="section"><div class="section-head"><h3>Members</h3><span class="badge">${members.length}</span></div>${members.map((m) => `<div class="list-item" style="padding:9px 14px">${avatar(m)}<div class="grow"><div class="nm">${esc(m.name)}</div><div class="em">${esc(m.email)}</div></div><span class="badge">${esc(m.MemberRole || m.role || 'member')}</span><button class="btn ghost sm" data-rm-member="${esc(m.id)}">${ic('close', 'sm')}</button></div>`).join('')}</div>
        <div class="section"><div class="section-head"><h3>Roles</h3><button class="btn ghost sm" data-act="new-role" data-team="${id}">${ic('plus', 'sm')} New role</button></div>${roleList.length ? roleList.map((r) => `<div class="list-item" style="padding:9px 14px"><span class="dot" style="background:var(--violet)"></span><div class="grow"><div class="nm">${esc(r.name)}</div><div class="em">${esc(Object.keys(r.permissions || {}).join(', ') || 'No permissions')}</div></div></div>`).join('') : '<div class="empty small">No custom roles. Membership roles cover most cases.</div>'}</div>
        <div class="section"><div class="section-head"><h3>AI agents</h3><button class="btn ghost sm" data-act="new-agent">${ic('plus', 'sm')} New agent</button></div>${agents.length ? agents.map((a) => `<div class="list-item" style="padding:9px 14px"><span class="ws-logo" style="width:26px;height:26px;font-size:11px;background:${esc(a.color || 'linear-gradient(135deg,#a78bfa,#6d28d9)')}">${esc((a.name || 'A').slice(0, 1))}</span><div class="grow"><div class="nm">${esc(a.name)}</div><div class="em">@${esc(a.username || 'agent')} · ${esc(a.model || 'default model')}${(a.projectIds || []).length ? ' · ' + (a.projectIds || []).length + ' projects' : ''}</div></div><span class="badge ${a.isActive === false ? '' : 'violet'}">${a.isActive === false ? 'paused' : 'active'}</span></div>`).join('') : '<div class="empty small">No agents yet. Create one to work issues in the background.</div>'}</div>
      </div><div class="stack" style="gap:16px">
        <div class="section"><div class="section-head"><h3>Invites</h3><span class="badge">${invites.length}</span></div>${invites.length ? invites.map((v) => `<div class="list-item" style="padding:9px 14px"><div class="grow"><div class="nm">${esc(v.email)}</div><div class="em">${esc(v.status || 'pending')} · ${esc(v.role || 'member')}</div></div><button class="btn ghost sm" data-rm-invite="${v.id}">${ic('close', 'sm')}</button></div>`).join('') : '<div class="empty small">No pending invites.</div>'}</div>
        <div class="section"><div class="section-head"><h3>Notifications</h3></div><div class="section-body">${[['inApp', 'In-app'], ['email', 'Email']].map(([k, l]) => `<div class="spread" style="padding:6px 0"><span>${l}</span><button class="switch ${settings[k] !== false ? 'on' : ''}" data-team-pref="${k}"></button></div>`).join('')}</div></div>
      </div></div></div>`;
    root.querySelectorAll('[data-rm-member]').forEach((b) => b.addEventListener('click', async () => {
      if (!confirm('Remove this member?')) return;
      try { await api('/teams/' + id + '/members/' + b.dataset.rmMember, { method: 'DELETE' }); IP.renderTeamSettings(root, id); } catch (e) { toast(e.message, true); }
    }));
    root.querySelectorAll('[data-rm-invite]').forEach((b) => b.addEventListener('click', async () => {
      try { await api('/teams/' + id + '/invites/' + b.dataset.rmInvite, { method: 'DELETE' }); IP.renderTeamSettings(root, id); } catch (e) { toast(e.message, true); }
    }));
    root.querySelectorAll('[data-team-pref]').forEach((b) => b.addEventListener('click', async () => {
      const on = b.classList.toggle('on');
      try { await api('/teams/' + id + '/notification-settings', { method: 'PUT', body: Object.assign({}, settings, { [b.dataset.teamPref]: on }) }); toast('Saved'); } catch (e) { toast(e.message, true); }
    }));
    IP.actions['new-agent'] = () => IP.modal({ title: 'New AI agent', submit: 'Create agent', body: `<div class="field"><label>Name</label><input class="input" name="name" required placeholder="Triage bot"></div><div class="field"><label>Username</label><input class="input" name="username" placeholder="triage"></div><div class="row" style="gap:10px"><div class="field grow"><label>Model</label><input class="input" name="model" placeholder="gpt-4o-mini"></div><div class="field grow"><label>Kind</label><select class="select" name="kind"><option value="internal">Internal</option><option value="external">External</option></select></div></div><div class="field"><label>Instructions</label><textarea class="textarea" name="instructions" placeholder="You are a careful engineer. Pick up unassigned issues and leave a plan."></textarea></div><div class="field"><label>Projects</label><div class="stack" style="gap:6px">${teamProjects.map((t) => `<label class="row" style="gap:8px;font-size:12.5px"><input type="checkbox" name="projects" value="${t.id}"> ${esc(t.name)} <span class="small muted">${esc(t.key)}</span></label>`).join('') || '<span class="small muted">No projects in this team yet.</span>'}</div></div>`, onSubmit: async (fd) => {
      const projectIds = fd.getAll('projects').map((x) => +x);
      await api('/teams/' + id + '/ai-agents', { method: 'POST', body: { name: fd.get('name'), username: fd.get('username'), model: fd.get('model') || null, kind: fd.get('kind'), instructions: fd.get('instructions'), projectIds } });
      toast('Agent created'); IP.renderTeamSettings(root, id);
    } });
    IP.actions['invite-team'] = () => IP.modal({ title: 'Invite people', submit: 'Send invite', body: `<div class="field"><label>Email</label><input class="input" name="email" type="email" required placeholder="teammate@company.com"></div><div class="field"><label>Role</label><select class="select" name="role"><option value="member">Member</option><option value="admin">Admin</option></select></div>`, onSubmit: async (fd) => {
      await api('/teams/' + id + '/invites', { method: 'POST', body: { email: fd.get('email'), role: fd.get('role') } });
      toast('Invite sent'); IP.renderTeamSettings(root, id);
    } });
    IP.actions['new-role'] = (el) => IP.modal({ title: 'New role', submit: 'Create role', body: `<div class="field"><label>Name</label><input class="input" name="name" required placeholder="Reviewer"></div><div class="field"><label>Permissions (comma separated)</label><input class="input" name="perms" placeholder="project.read, project.write"></div>`, onSubmit: async (fd) => {
      const perms = {};
      String(fd.get('perms') || '').split(',').map((s) => s.trim()).filter(Boolean).forEach((p) => (perms[p] = true));
      await api('/teams/' + el.dataset.team + '/roles', { method: 'POST', body: { name: fd.get('name'), permissions: perms } });
      toast('Role created'); IP.renderTeamSettings(root, id);
    } });
  };

  IP.renderWorkspaceSettings = async function (root, id) {
    const [ws, members, managers] = await Promise.all([
      api('/workspaces/' + id), api('/workspaces/' + id + '/members').catch(() => ({})), api('/workspaces/' + id + '/managers').catch(() => []),
    ]);
    const list = members.members || members || [];
    root.innerHTML = `<div class="page"><div class="page-head"><div><h2>${esc(ws.name)}</h2><p>Workspace settings and administration.</p></div></div>
      <div class="two-col"><div class="section"><div class="section-head"><h3>Members</h3><span class="badge">${list.length}</span></div>${list.map((m) => `<div class="list-item" style="padding:9px 14px">${avatar(m)}<div class="grow"><div class="nm">${esc(m.name)}</div><div class="em">${esc(m.email)}</div></div></div>`).join('')}</div>
      <div class="section"><div class="section-head"><h3>Managers</h3><button class="btn ghost sm" data-act="add-manager">${ic('plus', 'sm')} Add</button></div>${managers.length ? managers.map((m) => `<div class="list-item" style="padding:9px 14px">${avatar(m)}<div class="grow"><div class="nm">${esc(m.name)}</div><div class="em">${esc(m.email)}</div></div><button class="btn ghost sm" data-rm-manager="${esc(m.id)}">${ic('close', 'sm')}</button></div>`).join('') : '<div class="empty small">No explicit managers.</div>'}</div></div></div>`;
    root.querySelectorAll('[data-rm-manager]').forEach((b) => b.addEventListener('click', async () => {
      try { await api('/workspaces/' + id + '/managers/' + b.dataset.rmManager, { method: 'DELETE' }); IP.renderWorkspaceSettings(root, id); } catch (e) { toast(e.message, true); }
    }));
    IP.actions['add-manager'] = async () => {
      try {
        const cands = await api('/workspaces/' + id + '/managers/candidates').catch(() => []);
        IP.modal({ title: 'Add workspace manager', submit: 'Add', body: `<div class="field"><label>Person</label><select class="select" name="userId">${cands.map((c) => `<option value="${esc(c.id)}">${esc(c.name)} · ${esc(c.email)}</option>`).join('')}</select></div>`, onSubmit: async (fd) => {
          await api('/workspaces/' + id + '/managers', { method: 'POST', body: { userId: fd.get('userId') } });
          toast('Manager added'); IP.renderWorkspaceSettings(root, id);
        } });
      } catch (e) { toast(e.message, true); }
    };
  };

  // ---------- invites ----------
  IP.renderInvite = async function (token) {
    const root = document.getElementById('root');
    try {
      const info = await api('/auth/invite/' + token);
      root.innerHTML = `<div class="auth-main" style="min-height:100vh"><div class="auth-card">
        <div class="auth-brand" style="margin-bottom:22px"><span class="logo">P</span>${esc(IP.B.appName)}</div>
        <h1>You've been invited</h1>
        <p class="sub">Join <b>${esc(info.teamName || info.workspaceName || 'the team')}</b>${info.inviterName ? ' — invited by ' + esc(info.inviterName) : ''}.</p>
        <div class="section" style="padding:14px;margin-bottom:16px"><div class="spread"><span class="muted">Email</span><span>${esc(info.email || '')}</span></div><div class="spread" style="margin-top:6px"><span class="muted">Role</span><span class="badge">${esc(info.role || 'member')}</span></div></div>
        <button class="btn primary block" id="accept">Accept invite</button>
        <div class="auth-foot">${info.userExists ? 'Sign in with the invited email first, then accept.' : 'You will create an account for this email.'}</div>
      </div></div>`;
      root.querySelector('#accept').addEventListener('click', async () => {
        try {
          const me = await api('/me', { silent: true }).catch(() => null);
          if (!me) { location.href = '/login?next=' + encodeURIComponent('/invite/' + token); return; }
          await api('/auth/invite/' + token, { method: 'POST' });
          toast('Welcome to the team');
          location.href = '/';
        } catch (e) { toast(e.message, true); }
      });
    } catch (e) {
      root.innerHTML = '<div class="boot" style="flex-direction:column"><div class="empty"><div class="icon-wrap">' + ic('alert') + '</div><div class="big">Invite not available</div><div>' + esc(e.message) + '</div><div style="margin-top:14px"><a class="btn" href="/login">Sign in</a></div></div></div>';
    }
  };

  // global actions used across pages
  IP.actions['intercept'] = () => {};
  document.addEventListener('click', (e) => {
    if (e.target.closest('[data-act="shortcuts"]')) IP.showHotkeys();
    if (e.target.closest('[data-act="new-team"]')) {
      IP.modal({ title: 'New team', submit: 'Create team', body: `<div class="field"><label>Name</label><input class="input" name="name" required placeholder="Platform"></div>`, onSubmit: async (fd) => {
        await api('/teams', { method: 'POST', body: { name: fd.get('name') } });
        await IP.loadProjects(); toast('Team created'); IP.render();
      } });
    }
    if (e.target.closest('[data-act="new-workspace"]')) {
      IP.modal({ title: 'New workspace', submit: 'Create workspace', body: `<div class="field"><label>Name</label><input class="input" name="name" required placeholder="Acme Inc."></div><div class="field"><label>URL slug</label><input class="input" name="slug" placeholder="acme"></div>`, onSubmit: async (fd) => {
        const w = await api('/workspaces', { method: 'POST', body: { name: fd.get('name'), slug: fd.get('slug') } });
        S.workspaces.push(w); S.ws = w; await IP.loadProjects(); toast('Workspace created'); IP.go('/');
      } });
    }
  });
})();
