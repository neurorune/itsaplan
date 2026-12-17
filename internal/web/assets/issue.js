/* Issue sheet, composer, comments and properties. */
(function () {
  'use strict';
  const IP = window.IP;
  const { esc, ic, api, toast } = IP;
  const S = IP.S;
  const state = { data: null, members: [], labels: [], columns: [] };

  function issueKey(issue) { return issue.key || (issue.projectKey ? issue.projectKey + '-' + issue.sequenceNumber : ''); }

  // ----- create issue -----
  IP.openCreateIssue = function (projectKey) {
    const projects = S.projects;
    const current = projectKey ? projects.find((p) => p.key === projectKey) : (S.route && S.route.key ? projects.find((p) => p.key === S.route.key) : projects[0]);
    if (!projects.length) { toast('Create a project before adding issues', true); return; }
    IP.modal({
      title: 'New issue',
      submit: 'Create issue',
      body: `
        <div class="field"><label>Project</label>
          <select class="select" name="project" required>
            ${projects.map((p) => `<option value="${esc(p.key)}" ${current && p.key === current.key ? 'selected' : ''}>${esc(p.key)} · ${esc(p.name)}</option>`).join('')}
          </select>
        </div>
        <div class="field"><label>Title</label><input class="input" name="title" required autofocus placeholder="What needs to be done?"></div>
        <div class="field"><label>Description</label><textarea class="textarea" name="description" placeholder="Add context, acceptance criteria, links…"></textarea></div>
        <div class="row" style="gap:10px">
          <div class="field grow"><label>Priority</label><select class="select" name="priority">
            <option value="">No priority</option><option value="urgent">Urgent</option><option value="high">High</option><option value="medium">Medium</option><option value="low">Low</option>
          </select></div>
          <div class="field grow"><label>Due date</label><input class="input" type="date" name="dueDate"></div>
        </div>
        <div class="field"><label>Assignee</label><select class="select" name="assigneeUserId"><option value="">Unassigned</option></select></div>
        <label style="display:flex;align-items:center;gap:8px;font-size:12.5px;margin-top:4px"><input type="checkbox" name="more"> Add to the top of the backlog</label>`,
      onSubmit: async (fd) => {
        const key = fd.get('project');
        const body = {
          title: fd.get('title'),
          description: fd.get('description') || '',
          priority: fd.get('priority') || null,
          dueDate: fd.get('dueDate') || null,
          assigneeUserId: fd.get('assigneeUserId') || null,
        };
        const created = await api('/projects/' + encodeURIComponent(key) + '/issues', { method: 'POST', body });
        S.route = null;
        if (location.pathname !== '/p/' + key && !location.pathname.startsWith('/p/' + key + '/')) {
          IP.go('/p/' + key);
        }
        setTimeout(() => IP.openIssue(created.id), 80);
        toast('Created ' + (created.key || 'issue'));
      },
    });
    // populate members after modal is in DOM
    setTimeout(async () => {
      const sel = document.querySelector('#modal-form select[name=assigneeUserId]');
      if (!sel) return;
      try {
        const members = await api('/projects/' + encodeURIComponent(current.key) + '/members');
        state.members = members || [];
        state.members.forEach((m) => {
          const o = document.createElement('option');
          o.value = m.id; o.textContent = m.name;
          sel.appendChild(o);
        });
      } catch (_) {}
    }, 30);
  };

  // ----- issue sheet -----
  IP.openIssue = function (id, fromRoute) {
    loadIssue(id, fromRoute);
  };

  function closeSheet(fromRoute) {
    const el = document.getElementById('issue-sheet');
    if (el) el.remove();
    if (fromRoute) {
      const r = S.route;
      if (r && r.name === 'project') IP.go('/p/' + r.key + '/' + (r.tab === 'issue' ? 'list' : r.tab), true);
      else if (r && r.name === 'issuepage') IP.go('/', true);
      else if (location.pathname.startsWith('/issue/')) {
        const key = state.data && state.data.project ? state.data.project.key : null;
        IP.go(key ? '/p/' + key : '/', true);
      }
    }
  }

  async function loadIssue(id, fromRoute) {
    let data;
    try { data = await api('/issues/' + id); }
    catch (e) { toast(e.message, true); return; }
    state.data = data;
    const p = data.project;
    let members = [];
    try { members = await api('/projects/' + encodeURIComponent(p.key) + '/members'); } catch (_) {}
    state.members = members || [];
    let labels = [];
    try {
      const res = await api('/projects/' + encodeURIComponent(p.key) + '/labels');
      labels = Array.isArray(res) ? res : ((res && res.labels) || []);
    } catch (_) {}
    state.labels = labels || [];
    state.columns = data.columns || [];
    renderSheet(data, fromRoute);
  }

  function propRow(label, value) {
    return `<div class="drow"><span class="label">${esc(label)}</span><div>${value}</div></div>`;
  }

  function selectFor(issue, field, options, current, extraClass) {
    return `<select class="select" data-field="${esc(field)}" style="height:28px;padding:2px 8px;width:auto;min-width:120px;border-color:transparent;background:transparent;font-size:12.5px;${extraClass || ''}">${options.map(([v, l]) => `<option value="${esc(v)}" ${String(current || '') === String(v) ? 'selected' : ''}>${esc(l)}</option>`).join('')}</select>`;
  }

  function renderSheet(data, fromRoute) {
    const x = data.issue;
    const p = data.project;
    const labelsById = {};
    state.labels.forEach((l) => (labelsById[l.id] = l));
    const selectedLabels = (x.labels && x.labels.length ? x.labels : (x.labelIds || []).map((id) => labelsById[id])).filter(Boolean);
    const others = state.labels.filter((l) => !selectedLabels.some((s) => s.id === l.id));

    const colOpts = state.columns.map((c) => [c.id, c.name]);
    const memOpts = [['', 'Unassigned']].concat(state.members.map((m) => [m.id, m.name]));
    const priOpts = [['', 'No priority'], ['urgent', 'Urgent'], ['high', 'High'], ['medium', 'Medium'], ['low', 'Low']];
    const dueDate = x.dueDate ? String(x.dueDate).slice(0, 10) : '';
    const startDate = x.startDate ? String(x.startDate).slice(0, 10) : '';

    const feed = (data.feed || []).slice().reverse().map((a) => {
      if (a.kind === 'comment' || a.body) {
        return `<div class="feed-item">${IP.avatar({ name: a.actorName || 'Someone' })}<div class="body"><div><span class="who">${esc(a.actorName || 'Someone')}</span><span class="when">${esc(IP.timeAgo(a.createdAt))}</span></div><div class="feed-comment">${esc(a.body || '')}</div></div></div>`;
      }
      const action = (a.action || 'updated the issue').replace(/^issue\./, '').replace(/_/g, ' ');
      return `<div class="feed-item">${IP.avatar({ name: a.actorName || 'Someone' })}<div class="body"><span class="who">${esc(a.actorName || 'Someone')}</span> <span class="activity-line">${esc(action)}</span><span class="when">${esc(IP.timeAgo(a.createdAt))}</span></div></div>`;
    }).join('');

    const subs = (data.subtasks || []).map((s) => `<div class="issue-row" data-open-issue="${s.id}" style="padding-left:0;padding-right:0"><span class="key">${esc(issueKey(s))}</span><span class="title">${esc(s.title)}</span><span class="meta">${IP.priorityBadge(s.priority)}</span></div>`).join('');

    const checklists = (data.checklists || []).map((c) => {
      const items = c.items || [];
      const done = items.filter((i) => i.done || i.completed).length;
      return `<div style="margin:8px 0"><div class="spread"><span style="font-size:12.5px;font-weight:600">${esc(c.title)}</span><span class="small muted">${done}/${items.length}</span></div>
        ${items.map((i) => `<label style="display:flex;gap:8px;align-items:center;padding:3px 0;font-size:12.5px"><input type="checkbox" ${(i.done || i.completed) ? 'checked' : ''} data-check="${i.id}"> ${esc(i.title)}</label>`).join('')}</div>`;
    }).join('');

    const attachments = (data.attachments || []).map((a) => `<div class="row" style="padding:4px 0;font-size:12.5px">${ic('attach', 'sm')}<a href="/api/attachments/${esc(a.publicId)}/raw" target="_blank" style="color:var(--violet)">${esc(a.filename)}</a><span class="muted small">${a.sizeBytes ? Math.round(a.sizeBytes / 1024) + ' KB' : ''}</span></div>`).join('');

    const links = (data.links || []).map((l) => `<div class="row" style="padding:3px 0;font-size:12.5px">${ic('link', 'sm')}<span>${esc(l.kind || 'link')}</span><span class="muted">${esc(l.url || l.title || '')}</span></div>`).join('');

    const html = `
      <div class="sheet-backdrop" id="issue-sheet">
        <div class="sheet" role="dialog" aria-modal="true">
          <div class="sheet-head">
            <span class="badge outline mono">${esc(issueKey(x))}</span>
            ${x.favorite ? '<span style="color:var(--violet)">' + ic('star', 'sm') + '</span>' : ''}
            <div class="grow"></div>
            <button class="btn ghost sm" data-sheet-act="copy" title="Copy link">${ic('link', 'sm')}</button>
            <button class="btn ghost sm" data-sheet-act="star" title="Favorite">${ic('star', 'sm')}</button>
            <button class="btn ghost sm" data-sheet-act="delete" title="Delete issue">${ic('trash', 'sm')}</button>
            <button class="btn ghost sm" data-sheet-act="close">${ic('close', 'sm')}</button>
          </div>
          <div class="sheet-body">
            <h2 contenteditable="true" id="issue-title">${esc(x.title)}</h2>
            <div class="detail-grid">
              ${propRow('State', `<select class="select" data-field="column_id" style="height:28px;padding:2px 8px;width:auto;min-width:130px;border-color:transparent;background:transparent;font-size:12.5px"><option value="">No state</option>${state.columns.map((c) => `<option value="${c.id}" ${c.id === x.columnId ? 'selected' : ''}>${esc(c.name)}</option>`).join('')}</select>`)}
              ${propRow('Assignee', selectFor(x, 'assignee_user_id', memOpts, x.assigneeUserId))}
              ${propRow('Priority', selectFor(x, 'priority', priOpts, x.priority))}
              ${propRow('Due date', `<input class="input" type="date" data-field="dueDate" value="${dueDate}" style="height:28px;padding:2px 8px;width:auto;border-color:transparent;background:transparent;font-size:12.5px">`)}
              ${propRow('Start date', `<input class="input" type="date" data-field="startDate" value="${startDate}" style="height:28px;padding:2px 8px;width:auto;border-color:transparent;background:transparent;font-size:12.5px">`)}
              ${propRow('Project', `<span class="small">${esc(p.key)} · ${esc(p.name)}</span>`)}
              ${propRow('Created', `<span class="small muted">${esc(IP.fmtDate(x.createdAt))}</span>`)}
            </div>
            <div class="row wrap" style="gap:5px;margin-bottom:14px">
              ${selectedLabels.map((l) => `<span class="label-pill" data-remove-label="${l.id}" style="cursor:pointer"><span class="ld" style="background:${esc(l.color || '#8b5cf6')}"></span>${esc(l.name)} ${ic('close', 'sm')}</span>`).join('')}
              <select class="select" id="add-label" style="height:24px;padding:0 6px;width:auto;font-size:11px;border-radius:999px">
                <option value="">+ Label</option>
                ${others.map((l) => `<option value="${l.id}">${esc(l.name)}</option>`).join('')}
              </select>
            </div>
            <div class="desc" id="issue-desc">${x.description ? esc(x.description) : '<span class="muted">Add a description…</span>'}</div>
            ${subs ? `<div style="margin-bottom:14px"><div class="label" style="margin-bottom:4px">Sub-issues</div>${subs}</div>` : ''}
            ${checklists ? `<div style="margin-bottom:14px">${checklists}</div>` : ''}
            ${attachments ? `<div style="margin-bottom:14px"><div class="label">Attachments</div>${attachments}</div>` : ''}
            ${links ? `<div style="margin-bottom:14px"><div class="label">Links</div>${links}</div>` : ''}
            <div class="spread" style="margin:6px 0 4px"><span class="label">Activity</span><span class="small muted">${data.feed ? data.feed.length : 0} entries</span></div>
            <div id="issue-feed">${feed || '<div class="small muted">No activity yet.</div>'}</div>
            <div class="comment-box">
              <textarea class="textarea" id="comment-body" placeholder="Leave a comment… use @ to mention"></textarea>
              <div class="bar"><button class="btn primary sm" data-sheet-act="comment">${ic('send', 'sm')} Comment</button></div>
            </div>
            <div class="row" style="margin-top:12px;gap:8px">
              <input type="file" id="issue-file" class="hidden">
              <button class="btn sm" data-sheet-act="attach">${ic('attach', 'sm')} Attach file</button>
              <button class="btn sm" data-sheet-act="subtask">${ic('plus', 'sm')} Sub-issue</button>
              <button class="btn sm" data-sheet-act="share">${ic('globe', 'sm')} Share</button>
            </div>
          </div>
        </div>
      </div>`;
    const existing = document.getElementById('issue-sheet');
    if (existing) existing.remove();
    document.getElementById('modal-root').insertAdjacentHTML('beforeend', html);
    bindSheet(fromRoute);
  }

  function updateIssue(field, value) {
    const id = state.data.issue.id;
    const body = {};
    body[field] = value;
    return api('/issues/' + id, { method: 'PATCH', body }).then((full) => {
      state.data.issue = Object.assign(state.data.issue, full);
      return full;
    });
  }

  function refreshSheet() { renderSheet(state.data, false); }

  function bindSheet(fromRoute) {
    const sheet = document.getElementById('issue-sheet');
    if (!sheet) return;
    sheet.addEventListener('mousedown', (e) => { if (e.target === sheet) closeSheet(fromRoute); });

    sheet.querySelectorAll('[data-sheet-act]').forEach((btn) => {
      btn.addEventListener('click', async () => {
        const a = btn.dataset.sheetAct;
        const id = state.data.issue.id;
        try {
          if (a === 'close') return closeSheet(fromRoute);
          if (a === 'copy') {
            await navigator.clipboard.writeText(location.origin + '/issue/' + id);
            return toast('Link copied');
          }
          if (a === 'star') {
            const on = !state.data.favorite;
            await api('/issues/' + id + '/favorite', { method: on ? 'PUT' : 'DELETE' });
            state.data.favorite = on;
            toast(on ? 'Added to favorites' : 'Removed from favorites');
            refreshSheet();
            return;
          }
          if (a === 'delete') {
            if (!confirm('Delete this issue?')) return;
            await api('/issues/' + id, { method: 'DELETE' });
            toast('Issue deleted');
            const p = state.data.project;
            closeSheet(false);
            if (location.pathname.startsWith('/issue/')) IP.go('/p/' + p.key, true);
            else IP.go(location.pathname, true);
            return;
          }
          if (a === 'comment') {
            const body = document.getElementById('comment-body').value.trim();
            if (!body) return;
            await api('/issues/' + id + '/comments', { method: 'POST', body: { body } });
            document.getElementById('comment-body').value = '';
            await refreshData();
            return;
          }
          if (a === 'attach') return document.getElementById('issue-file').click();
          if (a === 'subtask') {
            return IP.openCreateIssue(state.data.project.key);
          }
          if (a === 'share') {
            const res = await api('/issues/' + id + '/share', { method: 'POST' });
            const url = location.origin + '/share/issue/' + res.token;
            await navigator.clipboard.writeText(url);
            toast('Public link copied');
            return;
          }
        } catch (err) { toast(err.message, true); }
      });
    });

    const titleEl = sheet.querySelector('#issue-title');
    titleEl.addEventListener('blur', async () => {
      const v = titleEl.textContent.trim();
      if (!v || v === state.data.issue.title) return;
      try { await updateIssue('title', v); toast('Saved'); } catch (e) { toast(e.message, true); }
    });
    titleEl.addEventListener('keydown', (e) => { if (e.key === 'Enter') { e.preventDefault(); titleEl.blur(); } });

    sheet.querySelectorAll('select[data-field]').forEach((sel) => {
      sel.addEventListener('change', async () => {
        const field = sel.dataset.field;
        let v = sel.value;
        if (field === 'column_id') v = +v;
        if (v === '') v = null;
        try {
          await updateIssue(field, v);
          toast('Updated');
          if (field === 'column_id') await refreshData();
        } catch (e) { toast(e.message, true); }
      });
    });
    sheet.querySelectorAll('input[type=date][data-field]').forEach((inp) => {
      inp.addEventListener('change', async () => {
        try {
          await updateIssue(inp.dataset.field, inp.value || null);
          toast('Updated');
          const iss = state.data.issue;
          if (inp.dataset.field === 'dueDate') iss.dueDate = inp.value || null;
          if (inp.dataset.field === 'startDate') iss.startDate = inp.value || null;
        } catch (e) { toast(e.message, true); }
      });
    });

    sheet.querySelectorAll('[data-remove-label]').forEach((el) => {
      el.addEventListener('click', async () => {
        const lid = +el.dataset.removeLabel;
        const ids = (state.data.issue.labelIds || []).filter((i) => i !== lid);
        try { await updateIssue('labelIds', ids); await refreshData(); } catch (e) { toast(e.message, true); }
      });
    });
    const addLabel = sheet.querySelector('#add-label');
    if (addLabel) addLabel.addEventListener('change', async () => {
      if (!addLabel.value) return;
      const ids = (state.data.issue.labelIds || []).concat([+addLabel.value]);
      try { await updateIssue('labelIds', ids); await refreshData(); } catch (e) { toast(e.message, true); }
    });

    const desc = sheet.querySelector('#issue-desc');
    desc.addEventListener('click', () => {
      if (desc.dataset.editing) return;
      desc.dataset.editing = '1';
      const v = state.data.issue.description || '';
      desc.innerHTML = `<textarea class="textarea" id="desc-edit" style="border:0;background:transparent;padding:0;min-height:90px">${esc(v)}</textarea>
        <div class="row" style="justify-content:flex-end;gap:6px"><button class="btn sm" id="desc-cancel">Cancel</button><button class="btn primary sm" id="desc-save">Save</button></div>`;
      const ta = sheet.querySelector('#desc-edit');
      ta.focus();
      const cancel = menuCancel();
      function menuCancel() {
        sheet.querySelector('#desc-cancel').onclick = () => refreshSheet();
        sheet.querySelector('#desc-save').onclick = async () => {
          try { await updateIssue('description', ta.value); toast('Description saved'); refreshSheet(); } catch (e) { toast(e.message, true); }
        };
      }
    });

    sheet.querySelectorAll('[data-check]').forEach((cb) => {
      cb.addEventListener('change', async () => {
        try {
          await api('/checklists/items/' + cb.dataset.check, { method: 'PATCH', body: { completed: cb.checked } });
          await refreshData();
        } catch (e) { toast(e.message, true); }
      });
    });

    sheet.querySelectorAll('[data-open-issue]').forEach((row) => {
      row.addEventListener('click', () => loadIssue(+row.dataset.openIssue, false));
    });

    const file = sheet.querySelector('#issue-file');
    file.addEventListener('change', async () => {
      if (!file.files[0]) return;
      const fd = new FormData();
      fd.append('file', file.files[0]);
      try {
        const res = await api('/issues/' + state.data.issue.id + '/attachments', { method: 'POST', body: fd });
        toast('Attached ' + (res.filename || file.files[0].name));
        await refreshData();
      } catch (e) { toast(e.message, true); }
    });

    const cb = sheet.querySelector('#comment-body');
    cb.addEventListener('keydown', (e) => {
      if ((e.metaKey || e.ctrlKey) && e.key === 'Enter') {
        e.preventDefault();
        sheet.querySelector('[data-sheet-act=comment]').click();
      }
    });
  }

  async function refreshData() {
    const data = await api('/issues/' + state.data.issue.id);
    state.data = data;
    renderSheet(data, false);
  }
  IP.refreshIssue = refreshData;

  // Public share pages
  IP.renderShare = async function (kind, token) {
    const root = document.getElementById('root');
    try {
      if (kind === 'issue') {
        const d = await api('/share/issue/' + token);
        const x = d.issue;
        root.innerHTML = `<div class="page" style="max-width:820px;margin-top:30px">
          <div class="auth-brand" style="margin-bottom:18px"><span class="logo">P</span>${esc(IP.S.ws ? IP.S.ws.name : 'Shared issue')}</div>
          <div class="small muted" style="margin-bottom:6px">${esc(x.identifier || x.key)} · ${esc(d.project?.project?.name || x.projectName || '')}</div>
          <h2 style="font-size:24px;letter-spacing:-.02em;margin:0 0 12px">${esc(x.title)}</h2>
          <div class="row" style="gap:8px;margin-bottom:16px">${x.columnName || x.column?.name ? `<span class="badge">${esc(x.columnName || x.column.name)}</span>` : ''}${IP.priorityBadge(x.priority)}${x.dueDate ? `<span class="small muted">Due ${esc(IP.fmtDate(x.dueDate))}</span>` : ''}</div>
          <div class="desc" style="border:0">${esc(x.description || 'No description')}</div>
          <div class="sep"></div>
          <div class="label" style="margin-bottom:8px">Comments</div>
          ${(d.comments || d.feed || []).filter((c) => c.body).map((c) => `<div class="feed-item">${IP.avatar({ name: c.actorName })}<div class="body"><span class="who">${esc(c.actorName || 'Someone')}</span><span class="when">${esc(IP.timeAgo(c.createdAt))}</span><div class="feed-comment">${esc(c.body)}</div></div></div>`).join('') || '<div class="small muted">No comments.</div>'}
          <div class="small muted" style="margin-top:24px">Shared with you from ${esc(IP.B.appName || "It's a Plan")}.</div>
        </div>`;
      } else if (kind === 'view') {
        const d = await api('/share/view/' + token);
        root.innerHTML = `<div class="page" style="margin-top:24px"><h2 style="margin-bottom:4px">${esc(d.view.name)}</h2><p class="small muted" style="margin:0 0 16px">${esc(d.project?.project?.name || d.project?.name || '')} · shared view</p>
          <div class="section">${(d.issues || []).map((x) => `<div class="issue-row" onclick="IP.openIssue(${x.id})"><span class="key">${esc(x.identifier || x.key)}</span><span class="title">${esc(x.title)}</span><span class="meta">${x.columnName || x.column?.name ? `<span class="badge">${esc(x.columnName || x.column.name)}</span>` : ''}${IP.priorityBadge(x.priority)}</span></div>`).join('') || '<div class="empty">Nothing here yet</div>'}</div></div>`;
      }
    } catch (e) {
      root.innerHTML = '<div class="boot" style="flex-direction:column"><div class="empty"><div class="icon-wrap">' + ic('alert') + '</div><div class="big">This shared page is unavailable</div><div>' + esc(e.message) + '</div></div></div>';
    }
  };
})();
