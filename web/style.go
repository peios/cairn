package web

const StyleCSS = `
/* Board layout */
.milestone-col {
  min-width: 300px;
  max-width: 340px;
  flex-shrink: 0;
  display: flex;
  flex-direction: column;
  max-height: 100%;
}

.milestone-header {
  padding: 14px 16px 12px;
  flex-shrink: 0;
}

.milestone-header h2 {
  font-size: 13px;
  font-weight: 600;
  color: rgb(226 232 240);
}

.milestone-header p {
  font-size: 11px;
  color: rgb(100 116 139);
  margin-top: 2px;
}

.milestone-tasks {
  padding: 4px 8px 8px;
  overflow-y: auto;
  flex: 1;
  min-height: 60px;
}

.drop-indicator {
  height: 2px;
  background: rgb(99 102 241);
  border-radius: 1px;
  margin: 3px 0;
  pointer-events: none;
}

.milestone-col.milestone-drop-target {
  outline: 2px dashed rgb(99 102 241);
  outline-offset: -2px;
  border-radius: 8px;
}

.milestone-col.dragging {
  opacity: 0.4;
}

.milestone-header[draggable="true"] {
  cursor: grab;
}

.milestone-header[draggable="true"]:active {
  cursor: grabbing;
}

/* Task cards */
.task-card {
  padding: 12px 14px;
  margin-bottom: 8px;
  border-radius: 8px;
  background: rgb(24 27 33);
  border: 1px solid rgba(255 255 255 / 0.06);
  border-left: 3px solid transparent;
  cursor: pointer;
  transition: background 0.15s, border-color 0.15s;
  user-select: none;
}

.task-card:hover {
  background: rgb(30 34 42);
  border-color: rgba(255 255 255 / 0.1);
}

.task-card.dragging {
  opacity: 0.4;
}

.task-card.status-todo {
  border-left-color: rgb(75 85 99);
}

.task-card.status-active {
  border-left-color: rgb(99 102 241);
}

.task-card.status-done {
  border-left-color: rgb(52 211 153);
  opacity: 0.55;
}

.task-card.status-blocked {
  border-left-color: rgb(244 63 94);
}

.card-header {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 8px;
}

.card-title {
  font-size: 13px;
  font-weight: 500;
  color: rgb(226 232 240);
  line-height: 1.4;
}

.card-id {
  font-size: 11px;
  color: rgb(71 85 105);
  flex-shrink: 0;
  font-variant-numeric: tabular-nums;
}

.card-footer {
  display: flex;
  align-items: center;
  justify-content: space-between;
  margin-top: 8px;
  gap: 6px;
}

.card-meta {
  display: flex;
  flex-wrap: wrap;
  gap: 4px;
}

.card-meta-tag {
  font-size: 11px;
  padding: 1px 6px;
  border-radius: 3px;
  background: rgba(255 255 255 / 0.06);
  color: rgb(148 163 184);
}

.card-meta-tag.priority {
  color: rgb(251 191 36);
  background: rgba(251, 191, 36, 0.1);
}

.card-meta-tag.blocked {
  color: rgb(251 113 133);
  background: rgba(244, 63, 94, 0.1);
}

.card-subtasks {
  display: flex;
  align-items: center;
  gap: 4px;
  font-size: 11px;
  color: rgb(100 116 139);
  flex-shrink: 0;
}

/* Status badges (detail panel only) */
.badge {
  display: inline-block;
  font-size: 11px;
  font-weight: 500;
  padding: 2px 8px;
  border-radius: 4px;
  line-height: 1.4;
  cursor: pointer;
}

.badge-todo { background: rgba(255 255 255 / 0.06); color: rgb(148 163 184); }
.badge-active { background: rgba(99, 102, 241, 0.15); color: rgb(129 140 248); }
.badge-done { background: rgba(52, 211, 153, 0.15); color: rgb(52 211 153); }
.badge-blocked { background: rgba(244, 63, 94, 0.15); color: rgb(251 113 133); }

.badge-product {
  background: rgba(168, 85, 247, 0.12);
  color: rgb(192 132 252);
}

.badge-priority {
  background: rgba(251, 191, 36, 0.12);
  color: rgb(251 191 36);
}

/* Detail panel */
.detail-field {
  padding: 10px 0;
  border-bottom: 1px solid rgba(255 255 255 / 0.06);
}

.detail-label {
  font-size: 11px;
  font-weight: 500;
  color: rgb(100 116 139);
  margin-bottom: 4px;
}

.detail-value {
  font-size: 14px;
  color: rgb(226 232 240);
}

.detail-value-edit {
  background: rgb(15 18 23);
  border: 1px solid rgba(255 255 255 / 0.08);
  border-radius: 6px;
  padding: 6px 10px;
  color: rgb(226 232 240);
  font-size: 13px;
  width: 100%;
  transition: border-color 0.15s;
}

.detail-value-edit:focus {
  outline: none;
  border-color: rgb(99 102 241);
}

/* Subtask list */
.subtask-item {
  padding: 6px 8px;
  border-radius: 6px;
  font-size: 13px;
  display: flex;
  align-items: center;
  gap: 8px;
}

.subtask-item:hover {
  background: rgba(255 255 255 / 0.04);
}

/* Scrollbar */
::-webkit-scrollbar {
  width: 5px;
  height: 5px;
}

::-webkit-scrollbar-track {
  background: transparent;
}

::-webkit-scrollbar-thumb {
  background: rgba(255 255 255 / 0.08);
  border-radius: 3px;
}

::-webkit-scrollbar-thumb:hover {
  background: rgba(255 255 255 / 0.15);
}
`
