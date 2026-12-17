/* Project views: list, board, timeline, calendar, overview, cycles, initiatives, docs, notes, dashboards, agents, settings. */
(function () {
  'use strict';
  const IP = window.IP;
  const S = IP.S;
  const { esc, ic, api, toast, avatar, issueRow } = IP;

  const P = (IP.project = { data: null, issues: [], tab: 'list', query: {}, board: null });

  async function loadProject(key) {
    const d = await api('/projects/' + encodeURIComponent(key));
    P.data = d;
    S.project = d.project;
    if (S.projects.some((p) => p.id === d.project.id)) {
      S.projects = S.projects.map((p) => (p.id === d.project.id ? Object.assign(p, d.project) : p));
    }
    return d;
  }

  function stateDot(color) {
    return '<span class="dot" style="background:' + esc(color || '#9aa0aa') + '"></span>';
  }
  function stateName(c) {
    return c ? c.name : 'No state';
  }
  function columnByID(id) {
    return P.data ? (P.data.columns || []).find((c) => c.id === id) : null;
  }
  function memberByID(id) {
    return P.data ? (P.data.members || []).find((m) => m.id === id) : null;
  }

  // ---------------- issues list ----------------
  function filtersHTML() {
    const d = P.data;
    const q = P.query;
    return `<div class="list-toolbar">
      <div class="row" style="flex:1;gap:6px">
        <span class="search-btn" style="min-width:210px;height:28px" data-focus-search>${ic('search', 'sm')}<input id="issue-search" placeholder="Filter issues…" value="${esc(q.q || '')}" style="border:0;background:transparent;outline:0;flex:1;min-width:0"></span>
        <select class="select" id="f-state" style="width:auto;height:28px;padding:2px 8px;font-size:12px"><option value="">All states</option>${(d.columns || []).map((c) => `<option value="${c.id}" ${String(q.columnId) === String(c.id) ? 'selected' : ''}>${esc(c.name)}</option>`).join('')}</select>
        <select class="select" id="f-assignee" style="width:auto;height:28px;padding:2px 8px;font-size:12px"><option value="">Anyone</option><option value="none" ${q.assignee === 'none' ? 'selected' : ''}>Unassigned</option>${(d.members || []).map((m) => `<option value="${esc(m.id)}" ${q.assignee === m.id ? 'selected' : ''}>${esc(m.name)}</option>`).join('')}</select>
        <select class="select" id="f-priority" style="width:auto;height:28px;padding:2px 8px;font-size:12px"><option value="">Any priority</option>${['urgent', 'high', 'medium', 'low', 'none'].map((p) => `<option value="${p}" ${q.priority === p ? 'selected' : ''}>${p[0].toUpperCase() + p.slice(1)}</option>`).join('')}</select>
        <div class="grow"></div>
        <span class="small muted" id="issue-count">${P.issues.length} issues</span>
      </div>
    </div>`;
  }

  function filterIssues() {
    const q = P.query;
    let list = P.issues.slice();
    if (q.columnId) list = list.filter((x) => String(x.columnId) === String(q.columnId));
    if (q.assignee === 'none') list = list.filter((x) => !x.assigneeUserId);
    else if (q.assignee) list = list.filter((x) => x.assigneeUserId === q.assignee);
    if (q.priority) list = list.filter((x) => (x.priority || 'none') === q.priority);
    if (q.q) {
      const t = q.q.toLowerCase();
      list = list.filter((x) => (x.title + ' ' + x.key).toLowerCase().includes(t));
    }
    return list;
  }

  function listView() {
    const list = filterIssues();
    return `<div>${filtersHTML()}<div id="issue-list">${list.length ? IP.groupIssues(list) : `<div class="empty"><div class="icon-wrap">${ic('issues')}</div><div class="big">No issues match</div><div>Try clearing filters or create a new issue.</div></div>`}</div></div>`;
  }

  function bindList(root) {
    const search = root.querySelector('#issue-search');
    let t;
    search.addEventListener('input', () => {
      clearTimeout(t);
      t = setTimeout(() => { P.query.q = search.value; root.querySelector('#issue-list').innerHTML = filterIssues().length ? IP.groupIssues(filterIssues()) : '<div class="empty"><div class="big">No issues match</div></div>'; root.querySelector('#issue-count').textContent = filterIssues().length + ' issues'; IP.bindIssueRows(root); }, 160);
    });
    [['#f-state', 'columnId'], ['#f-assignee', 'assignee'], ['#f-priority', 'priority']].forEach(([sel, key]) => {
      const el = root.querySelector(sel);
      if (el) el.addEventListener('change', () => { P.query[key] = el.value; IP.renderProject(root.closest('.content'), P.data.project.key, 'list'); });
    });
    IP.bindIssueRows(root);
  }

  // ---------------- board ----------------
  function boardView() {
    const data = P.board || { columns: [], issues: {} };
    const cols = data.columns || [];
    return `<div class="board" style="padding:14px">${cols.map((c) => {
      const items = data.issues && data.issues[c.id] ? data.issues[c.id] : (data.issues && data.issues[String(c.id)]) || [];
      return `<div class="bcol" data-col="${c.id}">
        <div class="bcol-head">${stateDot(c.color)}<span>${esc(c.name)}</span><span class="cnt">${items.length}</span><span class="add" data-add-col="${c.id}" title="Add issue">${ic('plus', 'sm')}</span></div>
        <div class="bcol-body" data-drop="${c.id}">${items.map((x) => cardHTML(x)).join('')}</div>
      </div>`;
    }).join('')}</div>`;
  }

  function cardHTML(x) {
    const over = x.dueDate && new Date(x.dueDate) < new Date() && x.stateType !== 'completed' && x.stateType !== 'canceled';
    return `<div class="bcard" draggable="true" data-card="${x.id}">
      <div class="top">${IP.priorityBadge(x.priority)}<span class="mono muted">${esc(x.key)}</span><div class="grow"></div>${x.assigneeName ? avatar({ name: x.assigneeName }, 'sm') : ''}</div>
      <div class="t">${esc(x.title)}</div>
      <div class="foot">${(x.labels || []).slice(0, 2).map((l) => IP.labelPill(l)).join('')}<div class="grow"></div>${x.dueDate ? `<span class="due${over ? ' over' : ''}">${esc(IP.fmtDate(x.dueDate))}</span>` : ''}</div>
    </div>`;
  }

  function bindBoard(root) {
    let dragId = null;
    root.querySelectorAll('[data-card]').forEach((el) => {
      el.addEventListener('dragstart', (e) => { dragId = +el.dataset.card; el.classList.add('dragging'); e.dataTransfer.setData('text/plain', String(dragId)); });
      el.addEventListener('dragend', () => { el.classList.remove('dragging'); });
      el.addEventListener('click', (e) => { if (e.target.closest('a')) return; IP.openIssue(+el.dataset.card); });
    });
    root.querySelectorAll('[data-drop]').forEach((zone) => {
      zone.addEventListener('dragover', (e) => { e.preventDefault(); zone.parentElement.classList.add('drop'); });
      zone.addEventListener('dragleave', () => zone.parentElement.classList.remove('drop'));
      zone.addEventListener('drop', async (e) => {
        e.preventDefault();
        zone.parentElement.classList.remove('drop');
        const id = dragId || +e.dataTransfer.getData('text/plain');
        if (!id) return;
        try {
          await api('/issues/' + id, { method: 'PATCH', body: { column_id: +zone.dataset.drop } });
          toast('Moved');
          await IP.renderProject(root.closest('.content'), P.data.project.key, 'board');
        } catch (err) { toast(err.message, true); }
      });
    });
    root.querySelectorAll('[data-add-col]').forEach((el) => el.addEventListener('click', () => {
      IP.openCreateIssue(P.data.project.key);
    }));
  }

  // ---------------- timeline ----------------
  function timelineView() {
    const items = P.issues.filter((x) => x.startDate || x.dueDate);
    if (!items.length) {
      return `<div class="empty"><div class="icon-wrap">${ic('timeline')}</div><div class="big">Nothing on the timeline</div><div>Give issues a start or due date to see them here.</div></div>`;
    }
    let min = Infinity, max = -Infinity;
    items.forEach((x) => {
      const a = new Date(x.startDate || x.dueDate).getTime();
      const b = new Date(x.dueDate || x.startDate).getTime();
      min = Math.min(min, a); max = Math.max(max, b);
    });
    const day = 86400000;
    const pad = 2 * day;
    min -= pad; max += pad;
    const span = Math.max(max - min, day);
    const days = Math.round(span / day);
    const todayPct = ((Date.now() - min) / span) * 100;
    return `<div class="tl"><div style="display:grid;grid-template-columns:250px 1fr;gap:10px;margin-bottom:6px"><div class="small muted">${new Date(min).toLocaleDateString(undefined, { month: 'short', day: 'numeric' })}</div><div class="small muted" style="position:relative;height:16px">${todayPct >= 0 && todayPct <= 100 ? `<span style="position:absolute;left:${todayPct}%;top:0;bottom:0;border-left:1px dashed var(--violet)"></span>` : ''}<span style="position:absolute;right:0">${new Date(max).toLocaleDateString(undefined, { month: 'short', day: 'numeric' })} · ${days} days</span></div></div>
    ${items.map((x) => {
      const a = new Date(x.startDate || x.dueDate).getTime();
      const b = new Date(x.dueDate || x.startDate).getTime();
      const left = ((a - min) / span) * 100;
      const width = Math.max(((b - a) / span) * 100, 0.6);
      const col = columnByID(x.columnId);
      const color = col ? col.color : '#8b5cf6';
      return `<div class="tl-row"><div class="tl-name" data-open="${x.id}" style="cursor:pointer">${IP.priorityBadge(x.priority)} ${esc(x.title)}</div><div class="tl-track">${todayPct >= 0 && todayPct <= 100 ? `<span style="position:absolute;left:${todayPct}%;top:0;bottom:0;border-left:1px dashed color-mix(in oklab,var(--violet) 50%,transparent)"></span>` : ''}<div class="tl-bar" data-open="${x.id}" title="${esc(x.key)} · ${esc(IP.fmtDate(x.startDate))} → ${esc(IP.fmtDate(x.dueDate))}" style="left:${left}%;width:${width}%;background:${esc(color)};cursor:pointer"></div></div></div>`;
    }).join('')}</div>`;
  }

  // ---------------- calendar ----------------
  function calendarView() {
    const params = new URLSearchParams(location.search);
    const base = params.get('month') ? new Date(params.get('month') + '-01T00:00:00') : new Date();
    const year = base.getFullYear(), month = base.getMonth();
    const first = new Date(year, month, 1);
    const startDow = first.getDay();
    const start = new Date(year, month, 1 - startDow);
    const byDay = {};
    P.issues.forEach((x) => {
      if (!x.dueDate) return;
      const d = new Date(x.dueDate);
      const k = d.getFullYear() + '-' + (d.getMonth() + 1) + '-' + d.getDate();
      (byDay[k] = byDay[k] || []).push(x);
    });
    const cells = [];
    for (let i = 0; i < 42; i++) {
      const d = new Date(start.getFullYear(), start.getMonth(), start.getDate() + i);
      const k = d.getFullYear() + '-' + (d.getMonth() + 1) + '-' + d.getDate();
      const isOut = d.getMonth() !== month;
      const isToday = d.toDateString() === new Date().toDateString();
      cells.push(`<div class="cal-cell${isOut ? ' out' : ''}" ${isToday ? 'style="box-shadow:inset 0 0 0 2px var(--violet)"' : ''}><div class="d">${d.getDate()}</div>${(byDay[k] || []).slice(0, 4).map((x) => `<span class="cal-ev" data-open="${x.id}" title="${esc(x.title)}">${esc(x.key)} ${esc(x.title)}</span>`).join('')}${(byDay[k] || []).length > 4 ? `<span class="small muted">+${(byDay[k] || []).length - 4} more</span>` : ''}</div>`);
    }
    const prev = new Date(year, month - 1, 1), next = new Date(year, month + 1, 1);
    const fmt = (d) => d.getFullYear() + '-' + String(d.getMonth() + 1).padStart(2, '0');
    return `<div class="cal"><div class="spread" style="margin-bottom:12px"><h3 style="margin:0;font-size:15px">${base.toLocaleDateString(undefined, { month: 'long', year: 'numeric' })}</h3><div class="row"><button class="btn sm" data-nav="/p/${esc(P.data.project.key)}/calendar?month=${fmt(prev)}">${ic('chevron', 'sm')}</button><button class="btn sm" data-nav="/p/${esc(P.data.project.key)}/calendar">Today</button><button class="btn sm" data-nav="/p/${esc(P.data.project.key)}/calendar?month=${fmt(next)}">${ic('chevron', 'sm')}</button></div></div>
      <div class="cal-grid">${['Sun', 'Mon', 'Tue', 'Wed', 'Thu', 'Fri', 'Sat'].map((d) => `<div class="cal-dow">${d}</div>`).join('')}${cells.join('')}</div></div>`;
  }

  // ---------------- overview ----------------
  async function overviewView(root) {
    const key = P.data.project.key;
    const st = await api('/projects/' + key + '/stats').catch(() => null);
    if (!st) return '<div class="empty">Stats unavailable.</div>';
    const bars = (arr) => {
      const max = Math.max.apply(null, arr.map((x) => x.count).concat([1]));
      return arr.map((x) => `<div style="margin:7px 0"><div class="spread small" style="margin-bottom:3px"><span>${esc(x.name)}</span><span class="muted">${x.count}</span></div><div class="progress"><span style="width:${(x.count / max) * 100}%;background:${esc(x.color || 'var(--violet)')}"></span></div></div>`).join('') || '<div class="small muted">No data</div>';
    };
    return `<div class="page"><div class="page-head"><div><h2>${esc(P.data.project.name)}</h2><p>${esc(P.data.project.description || 'Project overview and health.')}</p></div><button class="btn primary" data-act="new-issue" data-project="${esc(key)}">${ic('plus', 'sm')} New issue</button></div>
      <div class="metric-strip"><div class="metric"><div class="n">${st.total}</div><div class="t">Total</div></div><div class="metric"><div class="n">${st.open}</div><div class="t">Open</div></div><div class="metric"><div class="n">${st.completed}</div><div class="t">Completed</div></div><div class="metric"><div class="n">${st.overdue}</div><div class="t">Overdue</div></div><div class="metric"><div class="n">${st.unassigned}</div><div class="t">Unassigned</div></div></div>
      <div class="two-col"><div class="section"><div class="section-head"><h3>By state</h3></div><div class="section-body">${bars(st.byState || [])}</div></div>
      <div class="section"><div class="section-head"><h3>By priority</h3></div><div class="section-body">${bars(st.byPriority || [])}</div></div>
      <div class="section"><div class="section-head"><h3>By assignee</h3></div><div class="section-body">${bars(st.byAssignee || [])}</div></div>
      <div class="section"><div class="section-head"><h3>By label</h3></div><div class="section-body">${bars(st.byLabel || [])}</div></div></div></div>`;
  }

  // ---------------- project main ----------------
  IP.renderProject = async function (root, key, tab) {
    const d = await loadProject(key);
    P.tab = tab;
    P.query = {};
    const params = new URLSearchParams(location.search);
    ['columnId', 'assignee', 'priority', 'q'].forEach((k) => { if (params.get(k)) P.query[k] = params.get(k); });
    const title = d.project.name;

    if (tab === 'settings') return renderProjectSettings(root, key);
    if (tab === 'overview') { root.innerHTML = await overviewView(root); return; }
    if (tab === 'cycles') return renderCyclesIndex(root, key);
    if (tab === 'initiatives') return renderInitiativesIndex(root, key);
    if (tab === 'docs') return renderDocsIndex(root, key);
    if (tab === 'notes') return renderNotesIndex(root, key);
    if (tab === 'dashboards') return renderDashboardsIndex(root, key);
    if (tab === 'agents') return renderProjectAgents(root, key);

    if (tab === 'board') {
      P.board = await api('/projects/' + key + '/issues/board?limit=400');
      root.innerHTML = boardView();
      bindBoard(root);
      return;
    }
    P.issues = await api('/projects/' + key + '/issues?limit=400');
    if (tab === 'timeline') { root.innerHTML = timelineView(); IP.bindIssueRows(root); return; }
    if (tab === 'calendar') { root.innerHTML = calendarView(); IP.bindIssueRows(root); return; }
    root.innerHTML = listView();
    bindList(root);
  };

  // ---------------- cycles ----------------
  async function renderCyclesIndex(root, key) {
    const cycles = await api('/projects/' + key + '/cycles').catch(() => []);
    const active = cycles.filter((c) => !c.completedAt);
    const past = cycles.filter((c) => c.completedAt);
    const card = (c) => {
      const done = c.progress?.completed ?? c.completed ?? 0;
      const total = c.progress?.total ?? c.total ?? 0;
      const status = c.status || (c.completedAt ? 'completed' : 'active');
      return `<div class="card click" data-cycle="${c.id}">
      <div class="spread" style="margin-bottom:8px"><span class="badge ${status === 'completed' ? '' : 'violet'}">${status}</span><span class="small muted">${esc(IP.fmtDate(c.startDate))} → ${esc(IP.fmtDate(c.endDate))}</span></div>
      <div style="font-weight:600;font-size:13.5px;margin-bottom:4px">${esc(c.name)}</div>
      <div class="small muted" style="margin-bottom:8px">${esc(c.goal || 'No goal set.')}</div>
      <div class="progress"><span style="width:${total ? Math.round((done / total) * 100) : 0}%"></span></div>
      <div class="small muted" style="margin-top:4px">${done}/${total} completed</div>
    </div>`;
    };
    root.innerHTML = `<div class="page"><div class="page-head"><div><h2>Cycles</h2><p>Time-boxed sprints of work.</p></div><button class="btn primary" data-act="new-cycle" data-key="${esc(key)}">${ic('plus', 'sm')} New cycle</button></div>
      ${active.length ? `<div class="grid-cards" style="margin-bottom:20px">${active.map(card).join('')}</div>` : '<div class="section"><div class="empty"><div class="big">No active cycle</div><div>Start a cycle to focus the team on a short horizon.</div></div></div>'}
      ${past.length ? `<h3 style="font-size:14px;margin:18px 0 10px">Completed</h3><div class="grid-cards">${past.map(card).join('')}</div>` : ''}</div>`;
    root.querySelectorAll('[data-cycle]').forEach((el) => el.addEventListener('click', () => IP.go('/p/' + key + '/cycle/' + el.dataset.cycle)));
    IP.actions['new-cycle'] = async () => {
      IP.modal({ title: 'New cycle', submit: 'Create cycle', body: `<div class="field"><label>Name</label><input class="input" name="name" placeholder="Cycle 12"></div><div class="field"><label>Goal</label><textarea class="textarea" name="goal" placeholder="What should this cycle achieve?"></textarea></div><div class="row" style="gap:10px"><div class="field grow"><label>Start</label><input class="input" type="date" name="startDate"></div><div class="field grow"><label>End</label><input class="input" type="date" name="endDate"></div></div>`, onSubmit: async (fd) => {
        await api('/projects/' + key + '/cycles', { method: 'POST', body: { name: fd.get('name'), goal: fd.get('goal'), startDate: fd.get('startDate'), endDate: fd.get('endDate') } });
        toast('Cycle created'); IP.renderProject(root, key, 'cycles');
      } });
    };
  }

  IP.renderCycle = async function (root, key, id) {
    await loadProject(key);
    const d = await api('/cycles/' + id);
    const c = d.cycle ?? d;
    const issues = d.issues || await api('/cycles/' + id + '/issues').catch(() => []);
    const done = issues.filter((x) => x.stateType === 'completed').length;
    root.innerHTML = `<div class="page"><div class="page-head"><div><div class="small muted" style="margin-bottom:2px">${esc(IP.fmtDate(c.startDate))} → ${esc(IP.fmtDate(c.endDate))}</div><h2>${esc(c.name)}</h2><p>${esc(c.goal || 'No goal set for this cycle.')}</p></div><button class="btn" data-nav="/p/${esc(key)}/cycles">Back to cycles</button></div>
      <div class="metric-strip"><div class="metric"><div class="n">${issues.length}</div><div class="t">Issues</div></div><div class="metric"><div class="n">${done}</div><div class="t">Completed</div></div><div class="metric"><div class="n">${issues.length ? Math.round((done / issues.length) * 100) : 0}%</div><div class="t">Progress</div></div></div>
      <div class="section">${issues.length ? IP.groupIssues(issues) : '<div class="empty"><div class="big">No issues in this cycle</div><div>Add issues from the list view.</div></div>'}</div></div>`;
    IP.bindIssueRows(root);
  };

  // ---------------- initiatives ----------------
  async function renderInitiativesIndex(root, key) {
    const resp = await api('/projects/' + key + '/initiatives').catch(() => []);
    const list = Array.isArray(resp) ? resp : (resp.items || []);
    const statuses = ['planned', 'in_progress', 'paused', 'completed', 'canceled'];
    root.innerHTML = `<div class="page"><div class="page-head"><div><h2>Initiatives</h2><p>Bigger bets that group many issues.</p></div><button class="btn primary" data-act="new-initiative" data-key="${esc(key)}">${ic('plus', 'sm')} New initiative</button></div>
      ${statuses.map((s) => {
        const items = list.filter((x) => (x.status || 'planned') === s);
        if (!items.length) return '';
        return `<div class="group-head" style="position:static;padding-left:0">${esc(s.replace('_', ' '))}<span class="cnt">${items.length}</span></div>
        <div class="grid-cards" style="margin-bottom:16px">${items.map((x) => { const done = x.progress?.completed ?? x.completed ?? 0; const total = x.progress?.total ?? x.total ?? 0; return `<div class="card click" data-initiative="${x.id}"><div class="spread" style="margin-bottom:6px"><span style="font-weight:600;font-size:13.5px">${esc(x.title)}</span>${IP.priorityBadge(x.priority)}</div><div class="small muted" style="margin-bottom:8px">${esc((x.description || 'No description').slice(0, 110))}</div><div class="progress"><span style="width:${total ? Math.round((done / total) * 100) : 0}%"></span></div><div class="small muted" style="margin-top:4px">${done}/${total} issues</div></div>`; }).join('')}</div>`;
      }).join('') || '<div class="section"><div class="empty"><div class="big">No initiatives yet</div><div>Group related issues under a larger outcome.</div></div></div>'}</div>`;
    root.querySelectorAll('[data-initiative]').forEach((el) => el.addEventListener('click', () => IP.go('/p/' + key + '/initiative/' + el.dataset.initiative)));
    IP.actions['new-initiative'] = () => IP.modal({ title: 'New initiative', submit: 'Create', body: `<div class="field"><label>Title</label><input class="input" name="title" required placeholder="Launch mobile app"></div><div class="field"><label>Description</label><textarea class="textarea" name="description"></textarea></div><div class="row" style="gap:10px"><div class="field grow"><label>Status</label><select class="select" name="status"><option value="planned">Planned</option><option value="in_progress">In progress</option><option value="completed">Completed</option></select></div><div class="field grow"><label>Target date</label><input class="input" type="date" name="targetDate"></div></div>`, onSubmit: async (fd) => {
      await api('/projects/' + key + '/initiatives', { method: 'POST', body: { title: fd.get('title'), description: fd.get('description'), status: fd.get('status'), targetDate: fd.get('targetDate') || null } });
      toast('Initiative created'); IP.renderProject(root, key, 'initiatives');
    } });
  }

  IP.renderInitiative = async function (root, key, id) {
    await loadProject(key);
    const d = await api('/initiatives/' + id);
    const x = d.initiative ?? d;
    const issues = d.issues || await api('/initiatives/' + id + '/issues').catch(() => []);
    const done = x.progress?.completed ?? x.completed ?? 0;
    root.innerHTML = `<div class="page"><div class="page-head"><div><div class="row" style="gap:8px;margin-bottom:4px"><span class="badge violet">${esc((x.status || 'planned').replace('_', ' '))}</span>${IP.priorityBadge(x.priority)}${x.targetDate ? `<span class="small muted">Target ${esc(IP.fmtDate(x.targetDate))}</span>` : ''}</div><h2>${esc(x.title)}</h2><p>${esc(x.description || 'No description.')}</p></div><div class="row"><button class="btn" data-act="init-fav">${ic('star', 'sm')}</button><button class="btn" data-nav="/p/${esc(key)}/initiatives">All initiatives</button></div></div>
      <div class="metric-strip"><div class="metric"><div class="n">${issues.length}</div><div class="t">Issues</div></div><div class="metric"><div class="n">${done}</div><div class="t">Completed</div></div><div class="metric"><div class="n">${issues.length ? Math.round((done / issues.length) * 100) : 0}%</div><div class="t">Progress</div></div></div>
      <div class="section">${issues.length ? IP.groupIssues(issues) : '<div class="empty"><div class="big">No issues linked</div><div>Assign issues to this initiative from the issue sheet.</div></div>'}</div></div>`;
    IP.bindIssueRows(root);
    IP.actions['init-fav'] = async () => {
      try { await api('/initiatives/' + id + '/favorite', { method: x.favorite ? 'DELETE' : 'PUT' }); toast(x.favorite ? 'Removed' : 'Favorited'); } catch (e) { toast(e.message, true); }
    };
  };

  // ---------------- docs ----------------
  async function renderDocsIndex(root, key) {
    const docs = await api('/projects/' + key + '/documents').catch(() => []);
    root.innerHTML = `<div class="page"><div class="page-head"><div><h2>Docs</h2><p>Specs, notes and decisions that live next to the work.</p></div><button class="btn primary" data-act="new-doc" data-key="${esc(key)}">${ic('plus', 'sm')} New doc</button></div>
      ${docs.length ? `<div class="doc-grid">${docs.map((d) => `<div class="doc-card" data-doc="${d.id}"><div class="ic">${ic('docs', 'sm')}</div><h4>${esc(d.title)}</h4><p>${esc((d.content || 'Empty document').slice(0, 140))}</p><div class="small muted" style="margin-top:8px">Updated ${esc(IP.timeAgo(d.updatedAt))}</div></div>`).join('')}</div>` : `<div class="section"><div class="empty"><div class="icon-wrap">${ic('book')}</div><div class="big">No docs yet</div><div>Write the spec before the code.</div></div></div>`}</div>`;
    root.querySelectorAll('[data-doc]').forEach((el) => el.addEventListener('click', () => IP.go('/p/' + key + '/doc/' + el.dataset.doc)));
    IP.actions['new-doc'] = () => IP.modal({ title: 'New doc', submit: 'Create doc', body: `<div class="field"><label>Title</label><input class="input" name="title" required placeholder="Technical design"></div>`, onSubmit: async (fd) => {
      const d = await api('/projects/' + key + '/documents', { method: 'POST', body: { title: fd.get('title'), content: '' } });
      IP.go('/p/' + key + '/doc/' + d.id);
    } });
  }

  IP.renderDoc = async function (root, key, id) {
    await loadProject(key);
    const d = await api('/projects/' + key + '/documents/' + id);
    const doc = d.document;
    root.innerHTML = `<div class="doc-page"><div class="row" style="gap:8px;margin-bottom:14px"><button class="btn ghost sm" data-nav="/p/${esc(key)}/docs">${ic('chevron', 'sm')} Docs</button><div class="grow"></div><button class="btn ghost sm" data-act="doc-copy">${ic('link', 'sm')} Copy link</button><button class="btn ghost sm" data-act="doc-delete">${ic('trash', 'sm')}</button></div>
      <input class="input" id="doc-title" value="${esc(doc.title)}" style="border:0;background:transparent;font-size:30px;font-weight:650;letter-spacing:-.02em;padding:0;margin-bottom:14px;height:auto">
      <div class="row" style="gap:8px;margin-bottom:14px"><span class="small muted">Updated ${esc(IP.timeAgo(doc.updatedAt))}</span>${doc.isPrivate ? '<span class="badge">Private</span>' : ''}${doc.isLocked ? '<span class="badge">Locked</span>' : ''}</div>
      <div class="doc-body" id="doc-body">${IP.md(doc.content || '')}</div>
      <div class="row" style="margin-top:20px;gap:8px"><button class="btn sm" data-act="doc-edit">${ic('edit', 'sm')} Edit</button></div></div>`;
    const save = async () => {
      const title = root.querySelector('#doc-title').value.trim() || 'Untitled';
      const content = root.querySelector('#doc-edit-area') ? root.querySelector('#doc-edit-area').value : doc.content;
      try { await api('/projects/' + key + '/documents/' + id, { method: 'PATCH', body: { title, content } }); toast('Saved'); IP.renderDoc(root, key, id); } catch (e) { toast(e.message, true); }
    };
    root.querySelector('#doc-title').addEventListener('blur', save);
    IP.actions['doc-copy'] = async () => { await navigator.clipboard.writeText(location.origin + '/p/' + key + '/doc/' + id); toast('Link copied'); };
    IP.actions['doc-delete'] = async () => {
      if (!confirm('Delete this doc?')) return;
      try { await api('/projects/' + key + '/documents/' + id, { method: 'DELETE' }); toast('Deleted'); IP.go('/p/' + key + '/docs'); } catch (e) { toast(e.message, true); }
    };
    IP.actions['doc-edit'] = () => {
      const body = root.querySelector('#doc-body');
      body.innerHTML = `<textarea class="textarea" id="doc-edit-area" style="min-height:400px;font-family:ui-monospace,monospace;font-size:12.5px">${esc(doc.content || '')}</textarea><div class="row" style="justify-content:flex-end;gap:8px;margin-top:8px"><button class="btn sm" data-act="doc-cancel">Cancel</button><button class="btn primary sm" data-act="doc-save">Save</button></div>`;
      IP.actions['doc-cancel'] = () => IP.renderDoc(root, key, id);
      IP.actions['doc-save'] = save;
    };
  };

  // ---------------- notes ----------------
  async function renderNotesIndex(root, key) {
    const boards = await api('/projects/' + key + '/note-boards').catch(() => []);
    root.innerHTML = `<div class="page"><div class="page-head"><div><h2>Notes</h2><p>Freeform boards for brainstorming and retros.</p></div><button class="btn primary" data-act="new-note" data-key="${esc(key)}">${ic('plus', 'sm')} New board</button></div>
      ${boards.length ? `<div class="grid-cards">${boards.map((b) => `<div class="card click" data-board="${b.id}"><div class="row" style="margin-bottom:8px"><span class="avatar">${ic('notes', 'sm')}</span><div class="grow"><div style="font-weight:600;font-size:13px">${esc(b.name)}</div><div class="small muted">Updated ${esc(IP.timeAgo(b.updatedAt))}</div></div></div><div class="noteboard"><div class="note-card" style="min-height:80px"><p>${esc(JSON.stringify(b.canvas || {}).slice(0, 100))}</p></div></div></div>`).join('')}</div>` : `<div class="section"><div class="empty"><div class="icon-wrap">${ic('notes')}</div><div class="big">No note boards</div><div>Start a board for your next retro.</div></div></div>`}</div>`;
    root.querySelectorAll('[data-board]').forEach((el) => el.addEventListener('click', () => IP.go('/p/' + key + '/notes/' + el.dataset.board)));
    IP.actions['new-note'] = () => IP.modal({ title: 'New note board', submit: 'Create board', body: `<div class="field"><label>Name</label><input class="input" name="name" required placeholder="Sprint retro"></div>`, onSubmit: async (fd) => {
      const b = await api('/projects/' + key + '/note-boards', { method: 'POST', body: { name: fd.get('name'), canvas: { notes: [] } } });
      toast('Board created'); IP.go('/p/' + key + '/notes/' + b.id);
    } });
  }

  IP.renderNote = async function (root, key, id) {
    await loadProject(key);
    const board = await api('/projects/' + key + '/note-boards/' + id);
    const canvas = Object.assign({ connections: [], notes: [] }, board.canvas || {});
    let notes = (canvas.notes || []).map((n, i) => (typeof n === 'string' ? { id: 'n' + i, text: n } : Object.assign({ id: 'n' + i }, n)));
    const colors = [{ n: 'violet', c: '#8b5cf6' }, { n: 'blue', c: '#3b82f6' }, { n: 'green', c: '#22c55e' }, { n: 'amber', c: '#f59e0b' }, { n: 'rose', c: '#f43f5e' }];
    const paint = () => {
      const grid = root.querySelector('#note-grid');
      grid.innerHTML = notes.map((n, i) => `<div class="note-card" data-note="${i}" style="position:relative;min-height:120px;box-shadow:inset 3px 0 0 ${(colors.find((x) => x.n === (n.color || 'violet')) || colors[0]).c}">
        <div class="row" style="gap:4px;margin-bottom:6px">${colors.map((c) => `<button class="dot" data-color="${i}:${c.n}" title="${c.n}" style="background:${c.c};border:2px solid ${(n.color || 'violet') === c.n ? 'var(--foreground)' : 'transparent'};width:12px;height:12px;border-radius:50%"></button>`).join('')}<div class="grow"></div><button class="btn ghost sm" data-del-note="${i}">${ic('close', 'sm')}</button></div>
        <textarea class="textarea" data-note-text="${i}" style="border:0;background:transparent;min-height:74px;padding:0;resize:vertical">${esc(n.text || '')}</textarea>
      </div>`).join('') || '<div class="empty" style="grid-column:1/-1"><div class="big">Blank canvas</div><div>Add a sticky note to start.</div></div>';
      grid.querySelectorAll('[data-note-text]').forEach((ta) => ta.addEventListener('input', () => { notes[+ta.dataset.noteText].text = ta.value; }));
      grid.querySelectorAll('[data-del-note]').forEach((b) => b.addEventListener('click', () => { notes.splice(+b.dataset.delNote, 1); paint(); }));
      grid.querySelectorAll('[data-color]').forEach((b) => b.addEventListener('click', () => { const [i, c] = b.dataset.color.split(':'); notes[+i].color = c; paint(); }));
    };
    root.innerHTML = `<div class="page"><div class="page-head"><div><div class="row" style="gap:8px;margin-bottom:2px"><button class="btn ghost sm" data-nav="/p/${esc(key)}/notes">${ic('chevron', 'sm')} Notes</button></div><input class="input" id="board-name" value="${esc(board.name)}" style="border:0;background:transparent;font-size:26px;font-weight:650;letter-spacing:-.02em;padding:0;height:auto"></div><div class="row"><button class="btn" data-act="note-add">${ic('plus', 'sm')} Add note</button><button class="btn" data-act="note-delete">${ic('trash', 'sm')}</button><button class="btn primary" data-act="note-save">Save board</button></div></div>
      <div id="note-grid" style="display:grid;grid-template-columns:repeat(auto-fill,minmax(230px,1fr));gap:14px"></div></div>`;
    paint();
    IP.actions['note-add'] = () => { notes.push({ id: 'n' + Date.now(), text: '', color: colors[notes.length % colors.length].n }); paint(); };
    IP.actions['note-save'] = async () => {
      const name = root.querySelector('#board-name').value.trim() || 'Untitled board';
      try { await api('/projects/' + key + '/note-boards/' + id, { method: 'PATCH', body: { name, canvas: Object.assign({}, canvas, { notes }) } }); toast('Board saved'); } catch (e) { toast(e.message, true); }
    };
    IP.actions['note-delete'] = async () => {
      if (!confirm('Delete this board?')) return;
      try { await api('/projects/' + key + '/note-boards/' + id, { method: 'DELETE' }); toast('Deleted'); IP.go('/p/' + key + '/notes'); } catch (e) { toast(e.message, true); }
    };
  };

  // ---------------- dashboards ----------------
  async function renderDashboardsIndex(root, key) {
    let list = await api('/projects/' + key + '/dashboards').catch(() => []);
    if (!list.length) {
      root.innerHTML = `<div class="page"><div class="page-head"><div><h2>Dashboards</h2><p>Custom views of project health.</p></div><button class="btn primary" data-act="new-dashboard">${ic('plus', 'sm')} New dashboard</button></div><div class="section"><div class="empty"><div class="icon-wrap">${ic('dashboard')}</div><div class="big">No dashboards yet</div><div>Build a dashboard from project stats.</div></div></div></div>`;
    } else {
      const first = list[0];
      const d = await api('/dashboards/' + first.id);
      const stats = (d.data && d.data.stats) || {};
      const velocity = (d.data && d.data.velocity) || [];
      const throughput = (d.data && d.data.throughput) || [];
      const maxT = Math.max.apply(null, throughput.map((x) => x.count).concat([1]));
      const maxV = Math.max.apply(null, velocity.map((x) => x.total).concat([1]));
      root.innerHTML = `<div class="page"><div class="page-head"><div><h2>${esc(first.name)}</h2><p>Project health at a glance.</p></div><div class="row"><select class="select" id="dash-switch" style="width:auto">${list.map((x) => `<option value="${x.id}" ${x.id === first.id ? 'selected' : ''}>${esc(x.name)}</option>`).join('')}</select><button class="btn" data-act="new-dashboard">${ic('plus', 'sm')} New dashboard</button></div></div>
        <div class="metric-strip"><div class="metric"><div class="n">${stats.total || 0}</div><div class="t">Total</div></div><div class="metric"><div class="n">${stats.open || 0}</div><div class="t">Open</div></div><div class="metric"><div class="n">${stats.completed || 0}</div><div class="t">Completed</div></div><div class="metric"><div class="n">${stats.overdue || 0}</div><div class="t">Overdue</div></div></div>
        <div class="two-col"><div class="section"><div class="section-head"><h3>Throughput · 30 days</h3><span class="badge">${throughput.reduce((a, b) => a + b.count, 0)} done</span></div><div class="section-body"><div style="display:flex;align-items:flex-end;gap:2px;height:120px">${throughput.map((x) => `<div title="${esc(x.day)}: ${x.count}" style="flex:1;background:var(--violet);opacity:.8;border-radius:2px 2px 0 0;height:${Math.max((x.count / maxT) * 100, 2)}%"></div>`).join('')}</div></div></div>
        <div class="section"><div class="section-head"><h3>Velocity by cycle</h3></div><div class="section-body">${velocity.map((v) => `<div style="margin-bottom:9px"><div class="spread small"><span>${esc(v.name)}</span><span class="muted">${v.completed}/${v.total}</span></div><div class="progress"><span style="width:${(v.completed / (v.total || 1)) * 100}%"></span></div></div>`).join('') || '<div class="small muted">No cycle data.</div>'}</div></div></div></div>`;
      root.querySelector('#dash-switch').addEventListener('change', async (e) => {
        const d2 = await api('/dashboards/' + e.target.value);
        const s2 = (d2.data && d2.data.stats) || {};
        const th = (d2.data && d2.data.throughput) || [];
        root.querySelectorAll('.metric .n')[0].textContent = s2.total || 0;
        root.querySelectorAll('.metric .n')[1].textContent = s2.open || 0;
        root.querySelectorAll('.metric .n')[2].textContent = s2.completed || 0;
        root.querySelectorAll('.metric .n')[3].textContent = s2.overdue || 0;
      });
    }
    IP.actions['new-dashboard'] = () => IP.modal({ title: 'New dashboard', submit: 'Create', body: `<div class="field"><label>Name</label><input class="input" name="name" required placeholder="Engineering health"></div>`, onSubmit: async (fd) => {
      await api('/projects/' + key + '/dashboards', { method: 'POST', body: { name: fd.get('name'), layout: [] } });
      toast('Dashboard created'); IP.renderProject(root, key, 'dashboards');
    } });
  }

  // ---------------- project agents ----------------
  async function renderProjectAgents(root, key) {
    const opts = await api('/projects/' + key + '/ai-agents/options').catch(() => []);
    const runs = await api('/projects/' + key + '/agent-runs/queue').catch(() => []);
    const agents = opts.map((o) => o.agent);
    root.innerHTML = `<div class="page"><div class="page-head"><div><h2>Agents</h2><p>Agents available in ${esc(P.data.project.name)}.</p></div><button class="btn primary" data-nav="/agents">${ic('agents', 'sm')} Agent console</button></div>
      <div class="two-col"><div class="grid-cards">${agents.length ? agents.map((a) => `<div class="card agent-card"><div class="top"><span class="ws-logo" style="background:${esc(a.color || 'linear-gradient(135deg,#a78bfa,#6d28d9)')}">${esc((a.name || 'A').slice(0, 1))}</span><div class="grow"><h4>${esc(a.name)}</h4><div class="small muted">@${esc(a.username || 'agent')}</div></div><span class="badge ${a.isActive === false ? '' : 'violet'}">${a.isActive === false ? 'paused' : 'active'}</span></div><p>${esc(a.description || 'No description.')}</p><div class="row" style="margin-top:10px"><span class="small muted">${esc(a.model || 'default model')}</span><div class="grow"></div><button class="btn sm" data-run-agent="${a.id}">${ic('play', 'sm')} Run</button></div></div>`).join('') : `<div class="empty"><div class="icon-wrap">${ic('agents')}</div><div class="big">No agents in this project</div><div>Assign an agent to the project from team settings.</div></div>`}</div>
      <div class="section"><div class="section-head"><h3>Run queue</h3><span class="badge">${runs.length}</span></div><div class="section-body">${runs.length ? runs.slice(0, 15).map((r) => `<div class="run-row"><span class="status-pill st-${esc(r.status || 'queued')}">${esc(r.status || 'queued')}</span><span class="grow">${esc(r.issueTitle || r.agentName || 'Run #' + r.id)}</span><span class="muted">${esc(IP.timeAgo(r.createdAt))}</span></div>`).join('') : '<div class="small muted">Nothing queued.</div>'}</div></div></div></div>`;
    root.querySelectorAll('[data-run-agent]').forEach((el) => el.addEventListener('click', async () => {
      try { await api('/projects/' + key + '/ai-agents/' + el.dataset.runAgent + '/run', { method: 'POST', body: { prompt: 'Review the project and pick up the highest priority unassigned issue.' } }); toast('Run queued'); IP.renderProject(root, key, 'agents'); } catch (e) { toast(e.message, true); }
    }));
  }

  // ---------------- project settings ----------------
  async function renderProjectSettings(root, key) {
    const d = P.data;
    const p = d.project;
    const mgr = d.canManage;
    const arr = (x) => (Array.isArray(x) ? x : (x && Array.isArray(x.data) ? x.data : []));
    const [hooks, fields, templates, imports, views] = (await Promise.all([
      api('/projects/' + key + '/webhooks').catch(() => []),
      api('/projects/' + key + '/custom-fields').catch(() => []),
      api('/projects/' + key + '/issue-templates').catch(() => []),
      api('/projects/' + key + '/import-jobs').catch(() => []),
      api('/projects/' + key + '/views').catch(() => []),
    ])).map(arr);
    const toggle = (name, label, hint) => `<div class="list-item"><div class="grow"><div class="nm">${label}</div><div class="em">${hint}</div></div><button class="switch ${p[name] ? 'on' : ''}" data-feature="${name}" ${mgr ? '' : 'disabled'}></button></div>`;
    root.innerHTML = `<div class="page"><div class="page-head"><div><h2>Project settings</h2><p>${esc(p.key)} · ${esc(p.name)}</p></div></div>
      <div class="two-col"><div class="stack" style="gap:16px">
        <div class="section"><div class="section-head"><h3>General</h3></div><div class="section-body">
          <div class="field"><label>Name</label><input class="input" id="ps-name" value="${esc(p.name)}" ${mgr ? '' : 'disabled'}></div>
          <div class="row" style="gap:10px"><div class="field grow"><label>Key</label><input class="input" id="ps-key" value="${esc(p.key)}" maxlength="10" ${mgr ? '' : 'disabled'}></div><div class="field" style="width:110px"><label>Color</label><input class="input" type="color" id="ps-color" value="${esc(p.color || '#8b5cf6')}" ${mgr ? '' : 'disabled'}></div></div>
          <div class="field"><label>Description</label><textarea class="textarea" id="ps-desc" ${mgr ? '' : 'disabled'}>${esc(p.description)}</textarea></div>
          <button class="btn primary" id="ps-save" ${mgr ? '' : 'disabled'}>Save changes</button>
        </div></div>
        <div class="section"><div class="section-head"><h3>Features</h3></div><div class="section-body">${toggle('initiativesEnabled', 'Initiatives', 'Group issues under larger outcomes.')}${toggle('cyclesEnabled', 'Cycles', 'Time-boxed sprints.')}${toggle('documentsEnabled', 'Docs', 'Long-form documents.')}${toggle('notesEnabled', 'Notes', 'Freeform note boards.')}${toggle('dashboardsEnabled', 'Dashboards', 'Custom charts and stats.')}${toggle('subtasksEnabled', 'Sub-issues', 'Nest work under parent issues.')}${toggle('checklistsEnabled', 'Checklists', 'Checklist items inside issues.')}${toggle('mcpEnabled', 'MCP', 'Expose this project over MCP.')}</div></div>
      </div><div class="stack" style="gap:16px">
        <div class="section"><div class="section-head"><h3>Members</h3><span class="badge">${(d.members || []).length}</span></div>${(d.members || []).map((m) => `<div class="list-item" style="padding:9px 14px">${avatar(m)}<div class="grow"><div class="nm">${esc(m.name)}</div><div class="em">${esc(m.email || '')}</div></div><span class="badge">${esc(m.role || 'member')}</span></div>`).join('') || '<div class="empty small">No members.</div>'}</div>
        <div class="section"><div class="section-head"><h3>Workflow states</h3></div><div class="section-body">${(d.columns || []).map((c) => `<div class="spread" style="padding:5px 0">${stateDot(c.color)}<span class="grow" style="margin-left:8px;font-size:12.5px">${esc(c.name)}</span><span class="badge">${esc(c.stateType)}</span></div>`).join('')}</div></div>
        <div class="section"><div class="section-head"><h3>Labels</h3></div><div class="section-body"><div class="row wrap" style="gap:6px">${(d.labels || []).map((l) => IP.labelPill(l)).join('') || '<span class="small muted">No labels.</span>'}</div></div></div>
        <div class="section"><div class="section-head"><h3>Saved views</h3><button class="btn ghost sm" data-act="new-view">${ic('plus', 'sm')} New view</button></div><div class="section-body">${views.length ? views.map((v) => `<div class="list-item" style="padding:6px 0"><div class="grow"><div class="nm">${esc(v.name)}</div><div class="em">${esc((v.filters && Object.keys(v.filters).join(', ')) || 'No filters')}</div></div><button class="btn ghost sm danger" data-del-view="${v.id}">${ic('trash', 'sm')}</button></div>`).join('') : '<div class="small muted">No saved views.</div>'}</div></div>
        <div class="section"><div class="section-head"><h3>Webhooks</h3><button class="btn ghost sm" data-act="new-hook">${ic('plus', 'sm')} Add</button></div><div class="section-body">${hooks.length ? hooks.map((h) => `<div class="list-item" style="padding:6px 0"><div class="grow"><div class="nm mono" style="font-size:11.5px">${esc(h.url)}</div><div class="em">${esc((h.events || []).join(', ') || 'all events')} · ${h.isActive === false ? 'paused' : 'active'}</div></div><button class="btn ghost sm danger" data-del-hook="${h.id}">${ic('trash', 'sm')}</button></div>`).join('') : '<div class="small muted">No webhooks.</div>'}</div></div>
        <div class="section"><div class="section-head"><h3>Custom fields</h3><button class="btn ghost sm" data-act="new-field">${ic('plus', 'sm')} Add</button></div><div class="section-body">${fields.length ? fields.map((f) => `<div class="list-item" style="padding:6px 0"><div class="grow"><div class="nm">${esc(f.name)}</div><div class="em">${esc(f.fieldType || 'text')}</div></div><button class="btn ghost sm danger" data-del-field="${f.id}">${ic('trash', 'sm')}</button></div>`).join('') : '<div class="small muted">No custom fields.</div>'}</div></div>
        <div class="section"><div class="section-head"><h3>Issue templates</h3><button class="btn ghost sm" data-act="new-template">${ic('plus', 'sm')} Add</button></div><div class="section-body">${templates.length ? templates.map((t) => `<div class="list-item" style="padding:6px 0"><div class="grow"><div class="nm">${esc(t.name)}</div><div class="em">${esc((t.data && t.data.title) || 'Blank template')}</div></div><button class="btn ghost sm danger" data-del-template="${t.id}">${ic('trash', 'sm')}</button></div>`).join('') : '<div class="small muted">No templates.</div>'}</div></div>
        <div class="section"><div class="section-head"><h3>Imports</h3><button class="btn ghost sm" data-act="new-import">${ic('plus', 'sm')} Start</button></div><div class="section-body">${imports.length ? imports.map((j) => `<div class="list-item" style="padding:6px 0"><span class="status-pill st-${esc(j.status || 'queued')}">${esc(j.status || 'queued')}</span><div class="grow"><div class="nm">${esc(j.source || 'import')}</div><div class="em">created ${esc(IP.timeAgo(j.createdAt))}</div></div></div>`).join('') : '<div class="small muted">No imports yet.</div>'}</div></div>
      </div></div></div>`;
    if (mgr) {
      root.querySelector('#ps-save').addEventListener('click', async () => {
        try {
          const upd = await api('/projects/' + key, { method: 'PATCH', body: { name: root.querySelector('#ps-name').value, key: root.querySelector('#ps-key').value.toUpperCase(), description: root.querySelector('#ps-desc').value, color: root.querySelector('#ps-color').value } });
          await IP.loadProjects(); toast('Project saved'); IP.go('/p/' + (upd.key || key) + '/settings', true);
        } catch (e) { toast(e.message, true); }
      });
      root.querySelectorAll('[data-feature]').forEach((b) => b.addEventListener('click', async () => {
        const on = b.classList.toggle('on');
        try { await api('/projects/' + key, { method: 'PATCH', body: { [b.dataset.feature]: on } }); p[b.dataset.feature] = on; toast('Updated'); } catch (e) { toast(e.message, true); }
      }));
    }
    const reload = () => IP.renderProject(root, key, 'settings');
    root.querySelectorAll('[data-del-hook]').forEach((b) => b.addEventListener('click', async () => {
      if (!confirm('Delete this webhook?')) return;
      try { await api('/webhooks/' + b.dataset.delHook, { method: 'DELETE' }); reload(); } catch (e) { toast(e.message, true); }
    }));
    root.querySelectorAll('[data-del-field]').forEach((b) => b.addEventListener('click', async () => {
      if (!confirm('Delete this custom field?')) return;
      try { await api('/projects/' + key + '/custom-fields/' + b.dataset.delField, { method: 'DELETE' }); reload(); } catch (e) { toast(e.message, true); }
    }));
    root.querySelectorAll('[data-del-template]').forEach((b) => b.addEventListener('click', async () => {
      if (!confirm('Delete this template?')) return;
      try { await api('/projects/' + key + '/issue-templates/' + b.dataset.delTemplate, { method: 'DELETE' }); reload(); } catch (e) { toast(e.message, true); }
    }));
    root.querySelectorAll('[data-del-view]').forEach((b) => b.addEventListener('click', async () => {
      if (!confirm('Delete this view?')) return;
      try { await api('/views/' + b.dataset.delView, { method: 'DELETE' }); reload(); } catch (e) { toast(e.message, true); }
    }));
    IP.actions['new-hook'] = () => IP.modal({ title: 'Add webhook', submit: 'Create webhook', body: `<div class="field"><label>Endpoint URL</label><input class="input" name="url" required placeholder="https://example.com/hooks/itsaplan"></div><div class="field"><label>Events (comma separated)</label><input class="input" name="events" placeholder="issue.created, issue.updated"></div>`, onSubmit: async (fd) => {
      const events = String(fd.get('events') || '').split(',').map((x) => x.trim()).filter(Boolean);
      const res = await api('/projects/' + key + '/webhooks', { method: 'POST', body: { url: fd.get('url'), events } });
      toast('Webhook created. Secret: ' + (res.secret || 'hidden')); reload();
    } });
    IP.actions['new-field'] = () => IP.modal({ title: 'Add custom field', submit: 'Create field', body: `<div class="field"><label>Name</label><input class="input" name="name" required placeholder="Customer"></div><div class="field"><label>Type</label><select class="select" name="fieldType"><option value="text">Text</option><option value="number">Number</option><option value="select">Select</option><option value="date">Date</option><option value="checkbox">Checkbox</option></select></div>`, onSubmit: async (fd) => {
      await api('/projects/' + key + '/custom-fields', { method: 'POST', body: { name: fd.get('name'), fieldType: fd.get('fieldType') } });
      toast('Field added'); reload();
    } });
    IP.actions['new-template'] = () => IP.modal({ title: 'New issue template', submit: 'Create template', body: `<div class="field"><label>Template name</label><input class="input" name="name" required placeholder="Bug report"></div><div class="field"><label>Default title</label><input class="input" name="title" placeholder="[Bug] "></div><div class="field"><label>Default description</label><textarea class="textarea" name="description" placeholder="Steps to reproduce..."></textarea></div>`, onSubmit: async (fd) => {
      await api('/projects/' + key + '/issue-templates', { method: 'POST', body: { name: fd.get('name'), data: { title: fd.get('title'), description: fd.get('description') } } });
      toast('Template created'); reload();
    } });
    IP.actions['new-view'] = () => IP.modal({ title: 'New saved view', submit: 'Create view', body: `<div class="field"><label>Name</label><input class="input" name="name" required placeholder="High priority"></div><div class="field"><label>Priority filter</label><select class="select" name="priority"><option value="">Any</option><option value="urgent">Urgent</option><option value="high">High</option><option value="medium">Medium</option><option value="low">Low</option></select></div>`, onSubmit: async (fd) => {
      const filters = {}; if (fd.get('priority')) filters.priority = [fd.get('priority')];
      await api('/projects/' + key + '/views', { method: 'POST', body: { name: fd.get('name'), filters } });
      toast('View saved'); reload();
    } });
    IP.actions['new-import'] = () => IP.modal({ title: 'Start an import', submit: 'Create import', body: `<div class="field"><label>Source</label><select class="select" name="source"><option value="linear">Linear</option><option value="jira">Jira</option><option value="trello">Trello</option><option value="plane">Plane</option><option value="github">GitHub</option><option value="asana">Asana</option></select></div><div class="field"><label>Notes / config</label><textarea class="textarea" name="notes" placeholder="Token, board URL, or mapping notes"></textarea></div>`, onSubmit: async (fd) => {
      await api('/projects/' + key + '/import-jobs', { method: 'POST', body: { source: fd.get('source'), config: { notes: fd.get('notes') } } });
      toast('Import job created'); reload();
    } });
  }
})();
