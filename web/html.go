package web

const IndexHTML = `<!DOCTYPE html>
<html lang="en">
<head>
  <meta charset="utf-8">
  <meta name="viewport" content="width=device-width, initial-scale=1">
  <title>Cairn</title>
  <script src="https://cdn.tailwindcss.com"></script>
  <script>tailwind.config = { theme: { extend: { colors: {
    surface: { 0: '#0f1117', 1: '#151820', 2: '#1a1e28', 3: '#1f2430' }
  }}}}</script>
  <link rel="preconnect" href="https://fonts.googleapis.com">
  <link rel="preconnect" href="https://fonts.gstatic.com" crossorigin>
  <link href="https://fonts.googleapis.com/css2?family=Inter:wght@400;500;600&display=swap" rel="stylesheet">
  <link href="/style.css" rel="stylesheet">
  <style>body { font-family: 'Inter', -apple-system, sans-serif; -webkit-font-smoothing: antialiased; }</style>
</head>
<body class="bg-surface-0 text-slate-300 min-h-screen">

  <!-- Header -->
  <header class="border-b border-white/5 px-6 py-3 flex items-center justify-between bg-surface-1">
    <div class="flex items-center gap-4">
      <h1 class="text-sm font-semibold text-slate-200 tracking-wide uppercase">Cairn</h1>
      <div id="status-bar" class="text-xs text-slate-500"></div>
    </div>
    <div class="flex items-center gap-3">
      <select id="filter-product" class="bg-surface-0 border border-white/8 text-xs rounded-md px-2.5 py-1.5 text-slate-400 focus:border-indigo-500 focus:outline-none">
        <option value="">All products</option>
      </select>
      <select id="filter-status" class="bg-surface-0 border border-white/8 text-xs rounded-md px-2.5 py-1.5 text-slate-400 focus:border-indigo-500 focus:outline-none">
        <option value="">All statuses</option>
        <option value="todo">Todo</option>
        <option value="active">Active</option>
        <option value="done">Done</option>
        <option value="blocked">Blocked</option>
      </select>
      <label class="text-xs text-slate-500 flex items-center gap-1.5 select-none">
        <input type="checkbox" id="filter-hide-done" checked class="rounded bg-surface-0 border-white/10 text-indigo-500 focus:ring-indigo-500/20">
        Hide done
      </label>
      <button id="btn-add-task" class="bg-indigo-600 hover:bg-indigo-500 text-white text-xs font-medium px-3 py-1.5 rounded-md transition-colors">
        + Task
      </button>
    </div>
  </header>

  <!-- Board -->
  <main id="board" class="flex gap-3 p-4 overflow-x-auto min-h-0" style="height: calc(100vh - 53px)">
  </main>

  <!-- Detail panel -->
  <div id="detail-overlay" class="hidden fixed inset-0 bg-black/60 z-40 backdrop-blur-sm" onclick="closeDetail()"></div>
  <aside id="detail-panel" class="hidden fixed top-0 right-0 h-full w-[480px] bg-surface-1 border-l border-white/5 z-50 overflow-y-auto">
  </aside>

  <script src="/app.js"></script>
</body>
</html>`
