package web

const AppJS = `(function() {
  'use strict';

  // ── State ─────────────────────────────────────────────────────────

  let tasks = new Map();      // id (string ref) -> task object
  let milestones = [];        // sorted by order
  let filters = { product: '', status: '', hideDone: true };

  // ── API helpers ───────────────────────────────────────────────────

  async function api(path, opts) {
    const res = await fetch('/api/' + path, opts);
    if (!res.ok) {
      const text = await res.text();
      throw new Error(text);
    }
    return res.json();
  }

  function apiGet(path) { return api(path); }

  function apiPost(path, body) {
    return api(path, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(body)
    });
  }

  function apiPatch(path, body) {
    return api(path, {
      method: 'PATCH',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(body)
    });
  }

  function apiPut(path, body) {
    return api(path, {
      method: 'PUT',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(body)
    });
  }

  function apiDelete(path) {
    return api(path, { method: 'DELETE' });
  }

  // ── Data loading ──────────────────────────────────────────────────

  async function loadAll() {
    const [taskList, msList] = await Promise.all([
      apiGet('tasks'),
      apiGet('milestones')
    ]);

    tasks.clear();
    for (const t of taskList) {
      indexTask(t);
    }

    milestones = msList.sort((a, b) => a.order - b.order);
    return { tasks, milestones };
  }

  function indexTask(t) {
    tasks.set(t.ref, t);
    if (t.children) {
      for (const c of t.children) {
        indexTask(c);
      }
    }
  }

  // ── Rendering ─────────────────────────────────────────────────────

  function render() {
    const board = document.getElementById('board');
    board.innerHTML = '';

    // Collect products for filter
    updateProductFilter();
    updateStatusBar();

    // Group top-level tasks by milestone
    const groups = new Map();
    groups.set('__backlog', []);

    for (const ms of milestones) {
      groups.set(ms.name, []);
    }

    for (const [ref, t] of tasks) {
      if (ref.includes('/')) continue; // skip subtasks
      if (!matchesFilters(t)) continue;

      const msName = t.milestone || '';
      if (groups.has(msName)) {
        groups.get(msName).push(t);
      } else {
        groups.get('__backlog').push(t);
      }
    }

    // Sort tasks within each group by order, then priority, then id
    for (const [, list] of groups) {
      list.sort(taskSortFn);
    }

    // Render milestone columns
    for (const ms of milestones) {
      const tasksInMs = groups.get(ms.name) || [];
      board.appendChild(renderColumn(ms.name, ms.description, tasksInMs, ms));
    }

    // Backlog column (always visible)
    const backlog = groups.get('__backlog') || [];
    board.appendChild(renderColumn('Backlog', 'No milestone assigned', backlog, null));

    // Add milestone button column
    board.appendChild(renderAddMilestoneCol());
  }

  function renderColumn(name, description, taskList, ms) {
    const col = document.createElement('div');
    col.className = 'milestone-col bg-surface-1 border border-white/5 rounded-xl';

    // Count stats from visible (filtered) tasks
    const total = taskList.length;
    const done = taskList.filter(t => t.status === 'done').length;
    const blocked = taskList.filter(t => t.blocked).length;

    // Count unfiltered totals for this milestone
    let unfilteredTotal = 0;
    for (const [ref, t] of tasks) {
      if (ref.includes('/')) continue;
      const msName = t.milestone || '';
      const match = name === 'Backlog' ? (msName === '' || !milestones.some(m => m.name === msName)) : msName === name;
      if (match) unfilteredTotal++;
    }

    const countLabel = total === unfilteredTotal ? done + '/' + total : done + '/' + total + ' shown (' + unfilteredTotal + ' total)';

    const header = document.createElement('div');
    header.className = 'milestone-header';
    if (ms) {
      header.draggable = true;
      header.style.cursor = 'grab';
      header.dataset.milestoneName = name;

      header.addEventListener('dragstart', function(e) {
        e.dataTransfer.setData('application/x-cairn-milestone', name);
        col.classList.add('dragging');
      });
      header.addEventListener('dragend', function() {
        col.classList.remove('dragging');
      });

      header.addEventListener('click', function(e) {
        if (e.defaultPrevented) return;
        openMilestoneModal(ms);
      });
    }

    header.innerHTML =
      '<div class="flex items-center justify-between">' +
        '<h2 class="font-medium text-white text-sm">' + esc(name) + '</h2>' +
        '<span class="text-xs text-gray-500">' + countLabel + '</span>' +
      '</div>' +
      (description ? '<p class="text-xs text-gray-500 mt-1">' + esc(description) + '</p>' : '') +
      (blocked > 0 ? '<p class="text-xs text-red-400 mt-1">' + blocked + ' blocked</p>' : '');

    col.appendChild(header);

    // Column-level drop target for milestone reordering
    if (ms) {
      col.addEventListener('dragover', function(e) {
        if (e.dataTransfer.types.includes('application/x-cairn-milestone')) {
          e.preventDefault();
          col.classList.add('milestone-drop-target');
        }
      });
      col.addEventListener('dragleave', function() {
        col.classList.remove('milestone-drop-target');
      });
      col.addEventListener('drop', function(e) {
        if (!e.dataTransfer.types.includes('application/x-cairn-milestone')) return;
        e.preventDefault();
        col.classList.remove('milestone-drop-target');
        const draggedName = e.dataTransfer.getData('application/x-cairn-milestone');
        if (draggedName !== name) {
          handleMilestoneDrop(draggedName, name);
        }
      });
    }

    const tasksDiv = document.createElement('div');
    tasksDiv.className = 'milestone-tasks';
    tasksDiv.dataset.milestone = name === 'Backlog' ? '' : name;

    // Drag-and-drop target with insertion indicator
    tasksDiv.addEventListener('dragover', function(e) {
      if (e.dataTransfer.types.includes('application/x-cairn-milestone')) return;
      e.preventDefault();
      updateDropIndicator(tasksDiv, e.clientY);
    });
    tasksDiv.addEventListener('dragleave', function(e) {
      // Only remove if actually leaving the container
      if (!tasksDiv.contains(e.relatedTarget)) {
        removeDropIndicator(tasksDiv);
      }
    });
    tasksDiv.addEventListener('drop', function(e) {
      if (e.dataTransfer.types.includes('application/x-cairn-milestone')) return;
      e.preventDefault();
      removeDropIndicator(tasksDiv);
      const ref = e.dataTransfer.getData('text/plain');
      const newMs = tasksDiv.dataset.milestone;
      handleDrop(ref, newMs, e, tasksDiv);
    });

    for (const t of taskList) {
      tasksDiv.appendChild(renderCard(t));
    }

    col.appendChild(tasksDiv);
    return col;
  }

  function renderAddMilestoneCol() {
    const col = document.createElement('div');
    col.className = 'milestone-col flex-shrink-0 flex items-start justify-center pt-4';
    col.style.minWidth = '200px';
    col.innerHTML =
      '<div class="text-center">' +
        '<button id="btn-add-milestone" class="text-gray-600 hover:text-gray-400 border border-dashed border-gray-700 hover:border-gray-500 rounded-lg px-6 py-3 text-sm transition-colors">' +
          '+ Milestone' +
        '</button>' +
      '</div>';

    col.querySelector('#btn-add-milestone').addEventListener('click', function() {
      const name = prompt('Milestone name:');
      if (!name) return;
      const desc = prompt('Description (optional):') || '';
      apiPost('milestones', { name: name, description: desc }).then(refresh);
    });

    return col;
  }

  function openMilestoneModal(ms) {
    // Remove existing modal if any
    var existing = document.getElementById('ms-modal-overlay');
    if (existing) existing.remove();
    existing = document.getElementById('ms-modal');
    if (existing) existing.remove();

    const overlay = document.createElement('div');
    overlay.id = 'ms-modal-overlay';
    overlay.className = 'fixed inset-0 bg-black/50 z-40';

    const modal = document.createElement('div');
    modal.id = 'ms-modal';
    modal.className = 'fixed top-1/2 left-1/2 -translate-x-1/2 -translate-y-1/2 bg-gray-900 border border-gray-700 rounded-lg p-6 w-[400px] z-50';

    modal.innerHTML =
      '<h2 class="text-lg font-semibold text-white mb-4">Edit Milestone</h2>' +
      '<form id="ms-form" class="space-y-3">' +
        '<div>' +
          '<label class="text-xs text-gray-500">Name</label>' +
          '<input name="name" value="' + escAttr(ms.name) + '" class="w-full bg-gray-800 border border-gray-700 rounded px-3 py-2 text-sm text-white">' +
        '</div>' +
        '<div>' +
          '<label class="text-xs text-gray-500">Description</label>' +
          '<input name="description" value="' + escAttr(ms.description || '') + '" class="w-full bg-gray-800 border border-gray-700 rounded px-3 py-2 text-sm text-white">' +
        '</div>' +
        '<div>' +
          '<label class="text-xs text-gray-500">Status</label>' +
          '<select name="status" class="w-full bg-gray-800 border border-gray-700 rounded px-3 py-2 text-sm text-gray-300">' +
            '<option value="open"' + (ms.status === 'open' ? ' selected' : '') + '>Open</option>' +
            '<option value="closed"' + (ms.status === 'closed' ? ' selected' : '') + '>Closed</option>' +
          '</select>' +
        '</div>' +
        '<div class="flex justify-between items-center pt-2">' +
          '<button type="button" id="ms-delete" class="text-xs text-red-400 hover:text-red-300">Delete milestone</button>' +
          '<div class="flex gap-2">' +
            '<button type="button" id="ms-cancel" class="px-3 py-1.5 text-sm text-gray-400 hover:text-white">Cancel</button>' +
            '<button type="submit" class="bg-blue-600 hover:bg-blue-500 text-white text-sm px-4 py-1.5 rounded">Save</button>' +
          '</div>' +
        '</div>' +
      '</form>';

    document.body.appendChild(overlay);
    document.body.appendChild(modal);

    function closeModal() {
      overlay.remove();
      modal.remove();
    }

    overlay.addEventListener('click', closeModal);
    modal.querySelector('#ms-cancel').addEventListener('click', closeModal);

    modal.querySelector('#ms-form').addEventListener('submit', function(e) {
      e.preventDefault();
      const form = new FormData(this);
      const update = {
        description: form.get('description'),
        status: form.get('status')
      };
      // If name changed, we need to delete old + create new
      const newName = form.get('name');
      if (newName !== ms.name) {
        // Rename: update all tasks pointing to old name, create new, delete old
        // For now, just update description/status (rename is complex)
        update.name = newName;
      }
      apiPatch('milestones/' + encodeURIComponent(ms.name), update).then(function() {
        closeModal();
        refresh();
      });
    });

    modal.querySelector('#ms-delete').addEventListener('click', function() {
      if (confirm('Delete milestone "' + ms.name + '"? Tasks will move to Backlog.')) {
        apiDelete('milestones/' + encodeURIComponent(ms.name)).then(function() {
          closeModal();
          refresh();
        });
      }
    });

    // Close on Escape
    function onKey(e) {
      if (e.key === 'Escape') { closeModal(); document.removeEventListener('keydown', onKey); }
    }
    document.addEventListener('keydown', onKey);
  }

  async function handleMilestoneDrop(draggedName, targetName) {
    // Find current positions
    const draggedMs = milestones.find(m => m.name === draggedName);
    const targetMs = milestones.find(m => m.name === targetName);
    if (!draggedMs || !targetMs) return;

    // Calculate new order: place dragged just before target
    const targetIdx = milestones.indexOf(targetMs);
    let newOrder;
    if (targetIdx === 0) {
      newOrder = targetMs.order - 1;
    } else {
      const prevMs = milestones[targetIdx - 1];
      if (prevMs.name === draggedName) {
        // Dragged forward: place after target instead
        if (targetIdx + 1 < milestones.length) {
          newOrder = Math.floor((targetMs.order + milestones[targetIdx + 1].order) / 2);
        } else {
          newOrder = targetMs.order + 1;
        }
      } else {
        newOrder = Math.floor((prevMs.order + targetMs.order) / 2);
      }
    }

    try {
      await apiPatch('milestones/' + encodeURIComponent(draggedName), { order: newOrder });
      await refresh();
    } catch(e) {
      console.error('milestone reorder failed:', e);
    }
  }

  function renderCard(t) {
    const card = document.createElement('div');
    const displayStatus = t.blocked ? 'blocked' : t.status;
    card.className = 'task-card status-' + displayStatus;
    card.draggable = true;
    card.dataset.ref = t.ref;

    card.addEventListener('dragstart', function(e) {
      e.dataTransfer.setData('text/plain', t.ref);
      card.classList.add('dragging');
    });
    card.addEventListener('dragend', function() {
      card.classList.remove('dragging');
    });
    card.addEventListener('click', function() {
      openDetail(t.ref);
    });

    let meta = '';
    if (t.product) {
      meta += '<span class="card-meta-tag">' + esc(t.product) + '</span>';
    }
    if (t.priority !== null && t.priority !== undefined) {
      meta += '<span class="card-meta-tag priority">P' + t.priority + '</span>';
    }
    if (t.depends_on && t.depends_on.length > 0 && t.blocked) {
      meta += '<span class="card-meta-tag blocked">\u229b blocked</span>';
    }

    let subtaskInfo = '';
    if (t.children && t.children.length > 0) {
      const childDone = t.children.filter(c => c.status === 'done').length;
      subtaskInfo = '<div class="card-subtasks">' +
        '<svg width="12" height="12" viewBox="0 0 16 16" fill="currentColor" style="flex-shrink:0"><path d="M2 4h12v1H2V4zm2 3h10v1H4V7zm2 3h8v1H6v-1z"/></svg>' +
        childDone + '/' + t.children.length +
      '</div>';
    }

    card.innerHTML =
      '<div class="card-header">' +
        '<span class="card-title">' + esc(t.title) + '</span>' +
        '<span class="card-id">#' + t.id + '</span>' +
      '</div>' +
      (meta || subtaskInfo ? '<div class="card-footer">' +
        '<div class="card-meta">' + meta + '</div>' +
        subtaskInfo +
      '</div>' : '');

    return card;
  }

  function taskSortFn(a, b) {
    // Order first (null sorts last)
    const oa = a.order !== null && a.order !== undefined ? a.order : 999999;
    const ob = b.order !== null && b.order !== undefined ? b.order : 999999;
    if (oa !== ob) return oa - ob;

    // Then priority (null sorts last)
    const pa = a.priority !== null && a.priority !== undefined ? a.priority : 999999;
    const pb = b.priority !== null && b.priority !== undefined ? b.priority : 999999;
    if (pa !== pb) return pa - pb;

    return a.id - b.id;
  }

  // ── Filtering ─────────────────────────────────────────────────────

  function matchesFilters(t) {
    if (filters.product && t.product !== filters.product) return false;
    if (filters.status === 'blocked') {
      if (!t.blocked) return false;
    } else if (filters.status && t.status !== filters.status) {
      return false;
    }
    if (filters.hideDone && t.status === 'done') return false;
    return true;
  }

  function updateProductFilter() {
    const select = document.getElementById('filter-product');
    const current = select.value;
    const products = new Set();
    for (const [ref, t] of tasks) {
      if (!ref.includes('/') && t.product) products.add(t.product);
    }
    select.innerHTML = '<option value="">All products</option>';
    for (const p of [...products].sort()) {
      const opt = document.createElement('option');
      opt.value = p;
      opt.textContent = p;
      if (p === current) opt.selected = true;
      select.appendChild(opt);
    }
  }

  function updateStatusBar() {
    let total = 0, done = 0, active = 0, blocked = 0;
    for (const [ref, t] of tasks) {
      if (ref.includes('/')) continue;
      total++;
      if (t.status === 'done') done++;
      if (t.status === 'active') active++;
      if (t.blocked) blocked++;
    }
    document.getElementById('status-bar').textContent =
      total + ' tasks \u00b7 ' + active + ' active \u00b7 ' +
      blocked + ' blocked \u00b7 ' + done + ' done';
  }

  // ── Drag and drop ─────────────────────────────────────────────────

  function updateDropIndicator(container, clientY) {
    removeDropIndicator(container);
    const cards = container.querySelectorAll('.task-card:not(.dragging)');
    let insertBefore = null;

    for (const card of cards) {
      const rect = card.getBoundingClientRect();
      const mid = rect.top + rect.height / 2;
      if (clientY < mid) {
        insertBefore = card;
        break;
      }
    }

    const indicator = document.createElement('div');
    indicator.className = 'drop-indicator';

    if (insertBefore) {
      container.insertBefore(indicator, insertBefore);
    } else {
      container.appendChild(indicator);
    }
  }

  function removeDropIndicator(container) {
    const existing = container.querySelectorAll('.drop-indicator');
    existing.forEach(function(el) { el.remove(); });
  }

  async function handleDrop(ref, newMilestone, event, container) {
    const t = tasks.get(ref);
    if (!t) return;

    // Calculate order based on drop position
    const cards = container.querySelectorAll('.task-card');
    let newOrder = null;

    if (cards.length === 0) {
      newOrder = 1000;
    } else {
      // Find the card closest to the drop position
      const dropY = event.clientY;
      let insertBefore = null;
      for (const card of cards) {
        const rect = card.getBoundingClientRect();
        const mid = rect.top + rect.height / 2;
        if (dropY < mid) {
          insertBefore = card;
          break;
        }
      }

      if (!insertBefore) {
        // Dropped at the bottom
        const lastRef = cards[cards.length - 1].dataset.ref;
        const lastTask = tasks.get(lastRef);
        const lastOrder = (lastTask && lastTask.order !== null && lastTask.order !== undefined) ? lastTask.order : 1000;
        newOrder = lastOrder + 1000;
      } else {
        const beforeRef = insertBefore.dataset.ref;
        const beforeTask = tasks.get(beforeRef);
        const beforeOrder = (beforeTask && beforeTask.order !== null && beforeTask.order !== undefined) ? beforeTask.order : 1000;

        const prevCard = insertBefore.previousElementSibling;
        if (prevCard && prevCard.classList.contains('task-card')) {
          const prevRef = prevCard.dataset.ref;
          const prevTask = tasks.get(prevRef);
          const prevOrder = (prevTask && prevTask.order !== null && prevTask.order !== undefined) ? prevTask.order : 0;

          if (beforeOrder - prevOrder > 1) {
            newOrder = Math.floor((prevOrder + beforeOrder) / 2);
          } else {
            // No gap — just put it before and let the server handle renumbering
            newOrder = beforeOrder - 1;
          }
        } else {
          newOrder = beforeOrder - 1000;
          if (newOrder < 0) newOrder = beforeOrder > 0 ? Math.floor(beforeOrder / 2) : 0;
        }
      }
    }

    try {
      const update = { milestone: newMilestone };
      if (newOrder !== null) update.order = newOrder;
      await apiPatch('tasks/' + ref, update);
      await refresh();
    } catch (e) {
      console.error('drop failed:', e);
    }
  }

  // ── Detail panel ──────────────────────────────────────────────────

  function openDetail(ref) {
    const t = tasks.get(ref);
    if (!t) return;

    const panel = document.getElementById('detail-panel');
    const overlay = document.getElementById('detail-overlay');
    panel.classList.remove('hidden');
    overlay.classList.remove('hidden');

    const displayStatus = t.blocked ? 'blocked' : t.status;

    let depsListHtml = '';
    if (t.depends_on && t.depends_on.length > 0) {
      depsListHtml = t.depends_on.map(function(id) {
        let depTitle = '(not found)';
        let depStatus = '';
        for (const [r, dt] of tasks) {
          if (!r.includes('/') && dt.id === id) {
            depTitle = esc(dt.title);
            depStatus = dt.blocked ? 'blocked' : dt.status;
            break;
          }
        }
        return '<div class="flex items-center gap-2 py-1">' +
          (depStatus ? '<span class="badge badge-' + depStatus + '" style="font-size:10px">' + depStatus + '</span>' : '') +
          '<span class="text-sm text-gray-300 flex-1">#' + id + ' ' + depTitle + '</span>' +
          '<button class="dep-remove text-gray-600 hover:text-red-400 text-sm px-1" data-dep-id="' + id + '">\u2715</button>' +
        '</div>';
      }).join('');
    }
    const dependsHtml = '<div class="detail-field">' +
      '<div class="detail-label">Depends on</div>' +
      '<div id="deps-list">' + depsListHtml + '</div>' +
      '<div class="relative mt-1">' +
        '<input id="dep-search" placeholder="Add dependency\u2026 type # or title" class="detail-value-edit text-sm" autocomplete="off">' +
        '<div id="dep-suggestions" class="hidden absolute left-0 right-0 top-full mt-1 bg-gray-800 border border-gray-700 rounded shadow-lg z-10 max-h-48 overflow-y-auto"></div>' +
      '</div>' +
    '</div>';

    var nextStatus = { todo: 'active', active: 'done', done: 'todo' };
    let childrenHtml = '<div class="detail-field">' +
      '<div class="detail-label">Subtasks</div>' +
      '<div id="subtask-list" class="mt-1">';
    if (t.children && t.children.length > 0) {
      childrenHtml += t.children.map(function(c) {
        const cStatus = c.blocked ? 'blocked' : c.status;
        const canCycle = !c.blocked;
        return '<div class="subtask-item" style="justify-content:space-between">' +
          '<div style="display:flex;align-items:center;gap:8px;flex:1;min-width:0">' +
            '<button class="subtask-status badge badge-' + cStatus + '" data-ref="' + c.ref + '" data-next="' + (nextStatus[c.status] || 'todo') + '" style="font-size:10px;border:none;' + (canCycle ? 'cursor:pointer' : '') + '" title="' + (canCycle ? 'Click to cycle status' : 'Blocked') + '">' + cStatus + '</button>' +
            '<span class="subtask-title" data-ref="' + c.ref + '" style="color:rgb(203 213 225);cursor:pointer;overflow:hidden;text-overflow:ellipsis;white-space:nowrap" title="Click to open">' + esc(c.title) + '</span>' +
          '</div>' +
          '<div style="display:flex;align-items:center;gap:6px;flex-shrink:0">' +
            '<span style="color:rgb(71 85 105);font-size:11px">' + c.ref + '</span>' +
            '<button class="subtask-delete" data-ref="' + c.ref + '" style="color:rgb(100 116 139);cursor:pointer;border:none;background:none;font-size:13px;padding:0 2px" title="Delete">\u2715</button>' +
          '</div>' +
        '</div>';
      }).join('');
    }
    childrenHtml += '</div>' +
      '<div class="mt-2">' +
        '<input id="new-subtask-title" placeholder="Add subtask..." class="detail-value-edit text-sm" style="font-size:13px">' +
      '</div>' +
    '</div>';

    panel.innerHTML =
      '<div class="p-6">' +
        '<div class="flex items-center justify-between mb-4">' +
          '<span class="text-gray-500 text-sm">#' + t.id + ' \u00b7 ' + t.ref + '</span>' +
          '<button onclick="closeDetail()" class="text-gray-500 hover:text-white text-lg">\u2715</button>' +
        '</div>' +

        '<input id="detail-title" value="' + escAttr(t.title) + '" class="text-lg font-semibold text-white bg-transparent border-b border-transparent hover:border-gray-700 focus:border-blue-500 focus:outline-none w-full mb-4 pb-1">' +

        '<div class="flex gap-2 mb-4">' +
          '<button data-status="todo" class="status-btn badge badge-todo' + (displayStatus === 'todo' ? ' ring-1 ring-gray-400' : '') + '">todo</button>' +
          '<button data-status="active" class="status-btn badge badge-active' + (displayStatus === 'active' ? ' ring-1 ring-blue-400' : '') + '">active</button>' +
          '<button data-status="done" class="status-btn badge badge-done' + (displayStatus === 'done' ? ' ring-1 ring-green-400' : '') + '">done</button>' +
          (t.blocked ? '<span class="badge badge-blocked">blocked</span>' : '') +
        '</div>' +

        '<div class="detail-field">' +
          '<div class="detail-label">Milestone</div>' +
          '<select id="detail-milestone" class="detail-value-edit">' +
            '<option value="">None</option>' +
            milestones.map(function(ms) {
              return '<option value="' + escAttr(ms.name) + '"' + (t.milestone === ms.name ? ' selected' : '') + '>' + esc(ms.name) + '</option>';
            }).join('') +
          '</select>' +
        '</div>' +

        '<div class="grid grid-cols-3 gap-2">' +
          '<div class="detail-field">' +
            '<div class="detail-label">Product</div>' +
            '<input id="detail-product" value="' + escAttr(t.product || '') + '" class="detail-value-edit">' +
          '</div>' +
          '<div class="detail-field">' +
            '<div class="detail-label">Priority</div>' +
            '<input id="detail-priority" type="number" value="' + (t.priority !== null && t.priority !== undefined ? t.priority : '') + '" class="detail-value-edit">' +
          '</div>' +
          '<div class="detail-field">' +
            '<div class="detail-label">Source</div>' +
            '<input id="detail-source" value="' + escAttr(t.source || '') + '" class="detail-value-edit">' +
          '</div>' +
        '</div>' +

        '<div class="detail-field">' +
          '<div class="detail-label">Spec</div>' +
          '<input id="detail-spec" value="' + escAttr(t.spec || '') + '" class="detail-value-edit">' +
        '</div>' +

        '<div class="detail-field">' +
          '<div class="detail-label">Description</div>' +
          '<textarea id="detail-description" rows="4" class="detail-value-edit">' + esc(t.description || '') + '</textarea>' +
        '</div>' +

        dependsHtml +
        childrenHtml +

        '<div class="flex justify-between items-center mt-6 pt-4 border-t border-gray-800">' +
          '<span class="text-xs text-gray-600">Created ' + t.created + (t.updated ? ' \u00b7 Updated ' + t.updated : '') + '</span>' +
          '<button id="detail-delete" class="text-xs text-red-400 hover:text-red-300">Delete task</button>' +
        '</div>' +
      '</div>';

    // Bind detail panel events
    bindDetailEvents(ref, t);
  }

  var refreshLock = false;

  // Helper: update task, refresh data, reopen detail panel
  async function updateAndReopen(ref, patchFn) {
    try {
      refreshLock = true;
      await patchFn();
      var data = await Promise.all([apiGet('tasks'), apiGet('milestones')]);
      tasks.clear();
      for (var t of data[0]) indexTask(t);
      milestones = data[1].sort(function(a, b) { return a.order - b.order; });
      render();
      openDetail(ref);
    } catch(e) {
      console.error('updateAndReopen failed:', e);
    } finally {
      refreshLock = false;
    }
  }

  // Helper: update task and refresh (no reopen)
  async function updateAndRefresh(patchFn) {
    try {
      refreshLock = true;
      await patchFn();
      var data = await Promise.all([apiGet('tasks'), apiGet('milestones')]);
      tasks.clear();
      for (var t of data[0]) indexTask(t);
      milestones = data[1].sort(function(a, b) { return a.order - b.order; });
      render();
    } catch(e) {
      console.error('updateAndRefresh failed:', e);
    } finally {
      refreshLock = false;
    }
  }

  function bindDetailEvents(ref, t) {
    // Title
    document.getElementById('detail-title').addEventListener('change', function() {
      var val = this.value;
      updateAndRefresh(function() { return apiPatch('tasks/' + ref, { title: val }); });
    });

    // Status buttons
    document.querySelectorAll('.status-btn').forEach(function(btn) {
      btn.addEventListener('click', function() {
        updateAndReopen(ref, function() { return apiPatch('tasks/' + ref, { status: btn.dataset.status }); });
      });
    });

    // Milestone
    document.getElementById('detail-milestone').addEventListener('change', function() {
      var val = this.value;
      updateAndReopen(ref, function() { return apiPatch('tasks/' + ref, { milestone: val }); });
    });

    // Fields
    ['product', 'source', 'spec'].forEach(function(field) {
      var el = document.getElementById('detail-' + field);
      if (el) {
        el.addEventListener('change', function() {
          var update = {};
          update[field] = this.value;
          updateAndRefresh(function() { return apiPatch('tasks/' + ref, update); });
        });
      }
    });

    // Priority
    document.getElementById('detail-priority').addEventListener('change', function() {
      const val = this.value === '' ? null : parseInt(this.value);
      updateAndRefresh(function() { return apiPatch('tasks/' + ref, { priority: val }); });
    });

    // Description
    document.getElementById('detail-description').addEventListener('change', function() {
      var val = this.value;
      updateAndRefresh(function() { return apiPut('tasks/' + ref + '/description', { description: val }); });
    });

    // New subtask
    var subtaskInput = document.getElementById('new-subtask-title');
    if (subtaskInput) {
      subtaskInput.addEventListener('keydown', function(e) {
        if (e.key === 'Enter' && this.value.trim()) {
          var title = this.value.trim();
          updateAndReopen(ref, function() { return apiPost('tasks/' + ref + '/subtasks', { title: title }); });
        }
      });
    }

    // Subtask status cycling
    document.querySelectorAll('.subtask-status').forEach(function(btn) {
      btn.addEventListener('click', function(e) {
        e.stopPropagation();
        var subRef = btn.dataset.ref;
        var nextSt = btn.dataset.next;
        updateAndReopen(ref, function() { return apiPatch('tasks/' + subRef, { status: nextSt }); });
      });
    });

    // Subtask title click → open subtask detail
    document.querySelectorAll('.subtask-title').forEach(function(el) {
      el.addEventListener('click', function() {
        openDetail(el.dataset.ref);
      });
    });

    // Subtask delete
    document.querySelectorAll('.subtask-delete').forEach(function(btn) {
      btn.addEventListener('click', function(e) {
        e.stopPropagation();
        var subRef = btn.dataset.ref;
        updateAndReopen(ref, function() { return apiDelete('tasks/' + subRef); });
      });
    });

    // Dependency removal
    document.querySelectorAll('.dep-remove').forEach(function(btn) {
      btn.addEventListener('click', function() {
        const depId = parseInt(btn.dataset.depId);
        const newDeps = (t.depends_on || []).filter(function(d) { return d !== depId; });
        updateAndReopen(ref, function() { return apiPatch('tasks/' + ref, { depends_on: newDeps }); });
      });
    });

    // Dependency search + autocomplete
    var depSearch = document.getElementById('dep-search');
    var depSuggestions = document.getElementById('dep-suggestions');
    if (depSearch) {
      depSearch.addEventListener('input', function() {
        const query = this.value.trim().toLowerCase();
        if (query.length === 0) {
          depSuggestions.classList.add('hidden');
          return;
        }

        const currentDeps = new Set(t.depends_on || []);
        const matches = [];

        for (const [r, candidate] of tasks) {
          if (r.includes('/')) continue; // skip subtasks
          if (candidate.id === t.id) continue; // can't depend on self
          if (currentDeps.has(candidate.id)) continue; // already a dep

          const idMatch = query.startsWith('#') && String(candidate.id).startsWith(query.slice(1));
          const titleMatch = candidate.title.toLowerCase().includes(query);
          if (idMatch || titleMatch) {
            matches.push(candidate);
          }
          if (matches.length >= 8) break;
        }

        if (matches.length === 0) {
          depSuggestions.classList.add('hidden');
          return;
        }

        depSuggestions.innerHTML = matches.map(function(m) {
          const mStatus = m.blocked ? 'blocked' : m.status;
          return '<div class="dep-suggestion flex items-center gap-2 px-3 py-2 hover:bg-gray-700 cursor-pointer" data-id="' + m.id + '">' +
            '<span class="badge badge-' + mStatus + '" style="font-size:10px">' + mStatus + '</span>' +
            '<span class="text-sm text-gray-300">#' + m.id + ' ' + esc(m.title) + '</span>' +
          '</div>';
        }).join('');
        depSuggestions.classList.remove('hidden');

        // Bind click on suggestions
        depSuggestions.querySelectorAll('.dep-suggestion').forEach(function(el) {
          el.addEventListener('click', function() {
            const depId = parseInt(el.dataset.id);
            const newDeps = (t.depends_on || []).concat([depId]);
            updateAndReopen(ref, function() { return apiPatch('tasks/' + ref, { depends_on: newDeps }); });
          });
        });
      });

      depSearch.addEventListener('keydown', function(e) {
        if (e.key === 'Escape') {
          depSuggestions.classList.add('hidden');
          e.stopPropagation();
        }
      });

      // Hide suggestions when clicking outside
      document.getElementById('detail-panel').addEventListener('click', function(e) {
        if (!depSearch.contains(e.target) && !depSuggestions.contains(e.target)) {
          depSuggestions.classList.add('hidden');
        }
      });
    }

    // Delete
    document.getElementById('detail-delete').addEventListener('click', async function() {
      if (confirm('Delete task #' + t.id + '?')) {
        await apiDelete('tasks/' + ref);
        closeDetail();
        await loadAll();
        render();
      }
    });
  }

  window.closeDetail = function() {
    document.getElementById('detail-panel').classList.add('hidden');
    document.getElementById('detail-overlay').classList.add('hidden');
  };

  // ── Add task (uses detail panel) ──────────────────────────────────

  window.closeAddModal = function() { closeDetail(); };

  function openAddModal() {
    const panel = document.getElementById('detail-panel');
    const overlay = document.getElementById('detail-overlay');
    panel.classList.remove('hidden');
    overlay.classList.remove('hidden');

    panel.innerHTML =
      '<div class="p-6">' +
        '<div class="flex items-center justify-between mb-4">' +
          '<span class="text-gray-500 text-sm">New task</span>' +
          '<button onclick="closeDetail()" class="text-gray-500 hover:text-white text-lg">\u2715</button>' +
        '</div>' +

        '<input id="new-title" placeholder="Title" class="text-lg font-semibold text-white bg-transparent border-b border-gray-700 focus:border-blue-500 focus:outline-none w-full mb-4 pb-1">' +

        '<div class="detail-field">' +
          '<div class="detail-label">Milestone</div>' +
          '<select id="new-milestone" class="detail-value-edit">' +
            '<option value="">None</option>' +
            milestones.map(function(ms) {
              if (ms.status === 'closed') return '';
              return '<option value="' + escAttr(ms.name) + '">' + esc(ms.name) + '</option>';
            }).join('') +
          '</select>' +
        '</div>' +

        '<div class="grid grid-cols-3 gap-2">' +
          '<div class="detail-field">' +
            '<div class="detail-label">Product</div>' +
            '<input id="new-product" placeholder="" class="detail-value-edit">' +
          '</div>' +
          '<div class="detail-field">' +
            '<div class="detail-label">Priority</div>' +
            '<input id="new-priority" type="number" placeholder="" class="detail-value-edit">' +
          '</div>' +
          '<div class="detail-field">' +
            '<div class="detail-label">Source</div>' +
            '<input id="new-source" placeholder="" class="detail-value-edit">' +
          '</div>' +
        '</div>' +

        '<div class="detail-field">' +
          '<div class="detail-label">Spec</div>' +
          '<input id="new-spec" placeholder="" class="detail-value-edit">' +
        '</div>' +

        '<div class="detail-field">' +
          '<div class="detail-label">Description</div>' +
          '<textarea id="new-description" rows="4" class="detail-value-edit" placeholder=""></textarea>' +
        '</div>' +

        '<div class="detail-field">' +
          '<div class="detail-label">Depends on</div>' +
          '<div id="new-deps-list"></div>' +
          '<div class="relative mt-1">' +
            '<input id="new-dep-search" placeholder="Add dependency\u2026 type # or title" class="detail-value-edit text-sm" autocomplete="off">' +
            '<div id="new-dep-suggestions" class="hidden absolute left-0 right-0 top-full mt-1 bg-gray-800 border border-gray-700 rounded shadow-lg z-10 max-h-48 overflow-y-auto"></div>' +
          '</div>' +
        '</div>' +

        '<div class="detail-field">' +
          '<div class="detail-label">Subtasks</div>' +
          '<div style="font-size:12px;color:rgb(71 85 105);padding:4px 0">Available after creation</div>' +
        '</div>' +

        '<div class="mt-6 pt-4 border-t border-gray-800 flex justify-end gap-2">' +
          '<button id="new-cancel" class="text-xs text-gray-500 hover:text-white px-3 py-1.5">Cancel</button>' +
          '<button id="new-create" class="bg-indigo-600 hover:bg-indigo-500 text-white text-xs font-medium px-4 py-1.5 rounded-md">Create</button>' +
        '</div>' +
      '</div>';

    document.getElementById('new-title').focus();

    var pendingDeps = [];

    // Dependency search for new task
    var newDepSearch = document.getElementById('new-dep-search');
    var newDepSuggestions = document.getElementById('new-dep-suggestions');

    function renderPendingDeps() {
      var list = document.getElementById('new-deps-list');
      if (pendingDeps.length === 0) { list.innerHTML = ''; return; }
      list.innerHTML = pendingDeps.map(function(depId) {
        var depTitle = '#' + depId;
        for (var [r, dt] of tasks) {
          if (!r.includes('/') && dt.id === depId) { depTitle = '#' + depId + ' ' + esc(dt.title); break; }
        }
        return '<div style="display:flex;align-items:center;gap:8px;padding:4px 0">' +
          '<span style="font-size:13px;color:rgb(203 213 225)">' + depTitle + '</span>' +
          '<button class="new-dep-remove" data-dep-id="' + depId + '" style="color:rgb(100 116 139);cursor:pointer;border:none;background:none;font-size:13px">\u2715</button>' +
        '</div>';
      }).join('');
      list.querySelectorAll('.new-dep-remove').forEach(function(btn) {
        btn.addEventListener('click', function() {
          pendingDeps = pendingDeps.filter(function(d) { return d !== parseInt(btn.dataset.depId); });
          renderPendingDeps();
        });
      });
    }

    newDepSearch.addEventListener('input', function() {
      var query = this.value.trim().toLowerCase();
      if (query.length === 0) { newDepSuggestions.classList.add('hidden'); return; }

      var depSet = new Set(pendingDeps);
      var matches = [];
      for (var [r, candidate] of tasks) {
        if (r.includes('/')) continue;
        if (depSet.has(candidate.id)) continue;
        var idMatch = query.startsWith('#') && String(candidate.id).startsWith(query.slice(1));
        var titleMatch = candidate.title.toLowerCase().includes(query);
        if (idMatch || titleMatch) matches.push(candidate);
        if (matches.length >= 8) break;
      }

      if (matches.length === 0) { newDepSuggestions.classList.add('hidden'); return; }

      newDepSuggestions.innerHTML = matches.map(function(m) {
        var mStatus = m.blocked ? 'blocked' : m.status;
        return '<div class="dep-suggestion" data-id="' + m.id + '" style="display:flex;align-items:center;gap:8px;padding:8px 12px;cursor:pointer">' +
          '<span class="badge badge-' + mStatus + '" style="font-size:10px">' + mStatus + '</span>' +
          '<span style="font-size:13px;color:rgb(203 213 225)">#' + m.id + ' ' + esc(m.title) + '</span>' +
        '</div>';
      }).join('');
      newDepSuggestions.classList.remove('hidden');

      newDepSuggestions.querySelectorAll('.dep-suggestion').forEach(function(el) {
        el.addEventListener('click', function() {
          pendingDeps.push(parseInt(el.dataset.id));
          renderPendingDeps();
          newDepSearch.value = '';
          newDepSuggestions.classList.add('hidden');
        });
      });
    });

    newDepSearch.addEventListener('keydown', function(e) {
      if (e.key === 'Escape') { newDepSuggestions.classList.add('hidden'); e.stopPropagation(); }
    });

    document.getElementById('new-cancel').addEventListener('click', closeDetail);

    document.getElementById('new-create').addEventListener('click', async function() {
      const title = document.getElementById('new-title').value.trim();
      if (!title) {
        document.getElementById('new-title').focus();
        return;
      }

      const body = { title: title };
      const milestone = document.getElementById('new-milestone').value;
      const product = document.getElementById('new-product').value.trim();
      const source = document.getElementById('new-source').value.trim();
      const spec = document.getElementById('new-spec').value.trim();
      const priority = document.getElementById('new-priority').value;
      const description = document.getElementById('new-description').value.trim();

      if (milestone) body.milestone = milestone;
      if (product) body.product = product;
      if (source) body.source = source;
      if (spec) body.spec = spec;
      if (priority) body.priority = parseInt(priority);
      if (description) body.description = description;
      if (pendingDeps.length > 0) body.depends_on = pendingDeps;

      try {
        const result = await apiPost('tasks', body);
        closeDetail();
        await refresh();
        openDetail(String(result.id));
      } catch (e) {
        alert('Failed: ' + e.message);
      }
    });

    // Enter on title creates
    document.getElementById('new-title').addEventListener('keydown', function(e) {
      if (e.key === 'Enter') {
        e.preventDefault();
        document.getElementById('new-create').click();
      }
    });
  }

  // ── SSE live reload ───────────────────────────────────────────────

  function connectSSE() {
    const source = new EventSource('/api/events');
    source.onmessage = function() {
      refresh();
    };
    source.onerror = function() {
      source.close();
      setTimeout(connectSSE, 2000);
    };
  }

  async function refresh() {
    if (refreshLock) return;
    await loadAll();
    render();
  }

  // ── Helpers ───────────────────────────────────────────────────────

  function esc(str) {
    if (!str) return '';
    return str.replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;').replace(/"/g, '&quot;');
  }

  function escAttr(str) {
    return esc(str).replace(/'/g, '&#39;');
  }

  // ── Init ──────────────────────────────────────────────────────────

  async function init() {
    // Filter events
    document.getElementById('filter-product').addEventListener('change', function() {
      filters.product = this.value;
      render();
    });
    document.getElementById('filter-status').addEventListener('change', function() {
      filters.status = this.value;
      render();
    });
    document.getElementById('filter-hide-done').addEventListener('change', function() {
      filters.hideDone = this.checked;
      render();
    });

    // Add task button
    document.getElementById('btn-add-task').addEventListener('click', openAddModal);

    // Keyboard shortcuts
    document.addEventListener('keydown', function(e) {
      if (e.key === 'Escape') {
        closeDetail();
        closeAddModal();
      }
    });

    await loadAll();
    render();
    connectSSE();
  }

  init();
})();`
