import { api, ApiError } from './api.js';

const $ = (id) => document.getElementById(id);

// SVG-иконки (тонкий stroke, currentColor).
const ICONS = {
  pencil: '<path d="M4 20h4l10-10-4-4L4 16v4z"/><path d="M13.5 6.5l4 4"/>',
  trash: '<path d="M4 7h16M9 7V4h6v3M6 7l1 13h10l1-13"/><path d="M10 11v6M14 11v6"/>',
  note: '<path d="M7 3h7l5 5v13H7z"/><path d="M14 3v5h5"/><path d="M10 13h6M10 17h6"/>',
  plus: '<path d="M12 5v14M5 12h14"/>',
  history: '<path d="M3 12a9 9 0 1 0 3-6.7"/><path d="M3 4v5h5"/><path d="M12 8v4l3 2"/>',
  users: '<circle cx="9" cy="8" r="3"/><path d="M3 20a6 6 0 0 1 12 0"/><path d="M16 6a3 3 0 0 1 0 6"/><path d="M18 20a6 6 0 0 0-3-5"/>',
  shield: '<path d="M12 3l7 3v6c0 4.5-3 7.5-7 9-4-1.5-7-4.5-7-9V6z"/><path d="M9 12l2 2 4-4"/>',
  logout: '<path d="M15 4h4v16h-4"/><path d="M10 12h9"/><path d="M13 8l4 4-4 4"/>',
  folder: '<path d="M3 7a2 2 0 0 1 2-2h4l2 2h8a2 2 0 0 1 2 2v8a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2z"/>',
  grid: '<rect x="4" y="4" width="7" height="7"/><rect x="13" y="4" width="7" height="7"/><rect x="4" y="13" width="7" height="7"/><rect x="13" y="13" width="7" height="7"/>',
  heart: '<path d="M12 20s-7-4.5-7-10a4 4 0 0 1 7-2.6A4 4 0 0 1 19 10c0 5.5-7 10-7 10Z"/>',
  focus: '<circle cx="12" cy="12" r="7"/><circle cx="12" cy="12" r="2.5"/>',
  check: '<path d="M5 12l4 4L19 6"/>',
  ban: '<circle cx="12" cy="12" r="8"/><path d="M6 6l12 12"/>',
  sun: '<circle cx="12" cy="12" r="4"/><path d="M12 2v2M12 20v2M4.9 4.9l1.4 1.4M17.7 17.7l1.4 1.4M2 12h2M20 12h2M4.9 19.1l1.4-1.4M17.7 6.3l1.4-1.4"/>',
  search: '<circle cx="11" cy="11" r="7"/><path d="M21 21l-4.3-4.3"/>',
};
function icon(name) {
  return `<svg class="svg-icon" viewBox="0 0 24 24">${ICONS[name] || ''}</svg>`;
}

const state = {
  user: null,
  folders: [],
  tags: [],
  notes: [],
  selectedNoteId: null,
  selectedNote: null,
  filters: { scope: '', status: '', tag: '', q: '', folderId: null },
  moderatorView: false,
};

// ---------- utils ----------
function escapeHtml(s) {
  return String(s ?? '').replace(/[&<>"']/g, (c) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' }[c]));
}

function setMessage(el, text, isError = false) {
  if (!el) return;
  el.textContent = text || '';
  el.classList.toggle('error', isError);
}

let toastTimer = null;
function toast(text, kind = '') {
  const t = $('toast');
  if (!t) return;
  t.textContent = text;
  t.className = 'toast ' + kind;
  t.classList.remove('hidden');
  clearTimeout(toastTimer);
  toastTimer = setTimeout(() => t.classList.add('hidden'), 3000);
}

// ---------- theme ----------
function initTheme() {
  const saved = localStorage.getItem('theme');
  if (saved === 'light') document.body.classList.add('light-theme');
}
function toggleTheme() {
  document.body.classList.toggle('light-theme');
  localStorage.setItem('theme', document.body.classList.contains('light-theme') ? 'light' : 'dark');
}

// ---------- auth ----------
async function doLogin() {
  const nick = $('auth-nickname').value.trim();
  const pass = $('auth-password').value;
  if (!nick || !pass) { setMessage($('auth-message'), 'Введите логин и пароль', true); return; }
  try {
    const user = await api.login(nick, pass);
    state.user = user;
    setMessage($('auth-message'), '');
    enterWorkspace();
  } catch (e) {
    setMessage($('auth-message'), e.message, true);
  }
}

async function doRegister() {
  const nick = $('auth-nickname').value.trim();
  const email = $('auth-email').value.trim();
  const pass = $('auth-password').value;
  if (!nick || !email || !pass) { setMessage($('auth-message'), 'Заполните логин, email и пароль', true); return; }
  try {
    await api.register(nick, email, pass);
    toast('Регистрация успешна, войдите', 'ok');
    await doLogin();
  } catch (e) {
    setMessage($('auth-message'), e.message, true);
  }
}

async function doLogout() {
  try { await api.logout(); } catch { /* ignore */ }
  state.user = null;
  state.selectedNoteId = null;
  state.selectedNote = null;
  state.notes = [];
  leaveWorkspace();
}

function enterWorkspace() {
  $('auth-box').classList.add('hidden');
  $('workspace').classList.remove('hidden');
  $('whoami').textContent = state.user ? `${state.user.nickname} (${state.user.role})` : '';
  if (state.user && state.user.role === 'moderator') showModeratorTab();
  loadFolders();
  loadTags();
  loadNotes();
}

function leaveWorkspace() {
  $('auth-box').classList.remove('hidden');
  $('workspace').classList.add('hidden');
  $('whoami').textContent = '';
  $('moderator-panel').classList.add('hidden');
  $('editor').classList.add('hidden');
  $('empty-state').classList.remove('hidden');
  $('note-list').innerHTML = '';
  $('folder-list').innerHTML = '';
}

async function checkAuth() {
  try {
    const user = await api.me();
    state.user = user;
    enterWorkspace();
  } catch {
    state.user = null;
  }
}

// ---------- folders ----------
async function loadFolders() {
  try {
    state.folders = await api.listFolders();
    renderFolders();
    renderFolderSelect();
  } catch (e) { toast(e.message, 'error'); }
}

function renderFolders() {
  const ul = $('folder-list');
  ul.innerHTML = '';
  const all = document.createElement('li');
  all.innerHTML = '<span class="folder-name' + (state.filters.folderId === null ? ' active' : '') + '">' + icon('grid') + 'Все заметки</span>';
  all.querySelector('.folder-name').onclick = () => selectFolder(null);
  ul.appendChild(all);
  for (const f of state.folders) {
    const li = document.createElement('li');
    const active = state.filters.folderId === f.id ? ' active' : '';
    li.innerHTML = `<span class="folder-name${active}">${escapeHtml(f.name)}</span>
      <span class="folder-actions">
        <button class="icon-btn" title="Переименовать">${icon("pencil")}</button>
        <button class="icon-btn" title="Удалить">${icon("trash")}</button>
      </span>`;
    li.querySelector('.folder-name').onclick = () => selectFolder(f.id);
    const btns = li.querySelectorAll('.icon-btn');
    btns[0].onclick = () => renameFolder(f);
    btns[1].onclick = () => deleteFolder(f);
    ul.appendChild(li);
  }
}

function renderFolderSelect() {
  const sel = $('note-folder');
  if (!sel) return;
  sel.innerHTML = '<option value="">— Без папки —</option>' + state.folders.map(f => `<option value="${f.id}">${escapeHtml(f.name)}</option>`).join('');
}

function selectFolder(id) {
  state.filters.folderId = id;
  renderFolders();
  loadNotes();
}

async function createFolder() {
  const name = $('new-folder-name').value.trim();
  if (!name) return;
  try {
    await api.createFolder(name);
    $('new-folder-name').value = '';
    await loadFolders();
  } catch (e) { toast(e.message, 'error'); }
}

async function renameFolder(f) {
  const name = prompt('Новое имя папки', f.name);
  if (!name || name.trim() === '' || name === f.name) return;
  try { await api.renameFolder(f.id, name.trim()); await loadFolders(); }
  catch (e) { toast(e.message, 'error'); }
}

async function deleteFolder(f) {
  if (!confirm(`Удалить папку "${f.name}" вместе со всеми заметками?`)) return;
  try {
    await api.deleteFolder(f.id);
    if (state.filters.folderId === f.id) state.filters.folderId = null;
    await loadFolders();
    await loadNotes();
  } catch (e) { toast(e.message, 'error'); }
}

// ---------- tags ----------
async function loadTags() {
  try {
    state.tags = await api.listTags();
    const sel = $('filter-tag');
    sel.innerHTML = '<option value="">Любой тег</option>' + state.tags.map(t => `<option value="${escapeHtml(t.name)}">${escapeHtml(t.name)}</option>`).join('');
  } catch (e) { /* ignore */ }
}

// ---------- notes ----------
async function loadNotes() {
  try {
    const params = {};
    if (state.filters.scope) params.scope = state.filters.scope;
    if (state.filters.status) params.status = state.filters.status;
    if (state.filters.tag) params.tag = state.filters.tag;
    if (state.filters.q) params.q = state.filters.q;
    if (state.filters.folderId !== null) params.folder_id = state.filters.folderId;
    state.notes = await api.listNotes(params);
    renderNotes();
  } catch (e) { toast(e.message, 'error'); }
}

function statusBadge(status, verified) {
  let cls = status;
  let text = status;
  if (status === 'shared') {
    cls = verified ? 'verified' : 'unverified';
    text = verified ? 'проверено' : 'на проверке';
  } else if (status === 'blocked') {
    text = 'заблокировано';
  } else if (status === 'private') {
    text = 'приватная';
  }
  return `<span class="badge ${cls}">${text}</span>`;
}

function renderNotes() {
  const ul = $('note-list');
  ul.innerHTML = '';
  if (state.notes.length === 0) {
    ul.innerHTML = '<li class="note-item"><span class="note-item-meta">Заметок нет</span></li>';
    return;
  }
  for (const n of state.notes) {
    const li = document.createElement('li');
    li.className = 'note-item' + (n.id === state.selectedNoteId ? ' active' : '');
    li.innerHTML = `<span class="note-item-title">${escapeHtml(n.title || 'Без названия')}</span>
      <span class="note-item-meta">${statusBadge(n.status, n.isVerified)}</span>`;
    li.onclick = () => selectNote(n.id);
    ul.appendChild(li);
  }
}

async function selectNote(id) {
  try {
    const note = await api.getNote(id);
    state.selectedNoteId = id;
    state.selectedNote = note;
    renderNotes();
    renderEditor();
  } catch (e) { toast(e.message, 'error'); }
}

function renderEditor() {
  const n = state.selectedNote;
  $('empty-state').classList.add('hidden');
  $('moderator-panel').classList.add('hidden');
  $('editor').classList.remove('hidden');
  $('note-title').value = n.title || '';
  $('note-content').value = n.content || '';
  $('note-tags').value = (n.tags || []).join(', ');
  $('note-folder').value = n.folderId ? String(n.folderId) : '';
  $('note-status-badge').outerHTML = `<span id="note-status-badge">${statusBadge(n.status, n.isVerified)}</span>`;
  const br = $('block-reason');
  if (n.status === 'blocked' && n.blockReason) {
    br.textContent = 'Причина блокировки: ' + n.blockReason;
    br.classList.remove('hidden');
  } else {
    br.classList.add('hidden');
  }
  setMessage($('editor-message'), '');
}

function newNote() {
  state.selectedNoteId = null;
  state.selectedNote = null;
  renderNotes();
  $('empty-state').classList.add('hidden');
  $('moderator-panel').classList.add('hidden');
  $('editor').classList.remove('hidden');
  $('note-title').value = '';
  $('note-content').value = '';
  $('note-tags').value = '';
  $('note-folder').value = state.filters.folderId ? String(state.filters.folderId) : '';
  $('note-status-badge').outerHTML = '<span id="note-status-badge"></span>';
  $('block-reason').classList.add('hidden');
  setMessage($('editor-message'), 'Новая заметка');
}

async function saveNote() {
  const title = $('note-title').value.trim();
  const content = $('note-content').value;
  const folderVal = $('note-folder').value;
  const folderId = folderVal ? Number(folderVal) : null;
  const tagsRaw = $('note-tags').value.trim();
  const tags = tagsRaw ? tagsRaw.split(',').map(s => s.trim()).filter(Boolean) : [];
  if (!title) { setMessage($('editor-message'), 'Введите заголовок', true); return; }
  try {
    if (state.selectedNoteId) {
      // tags передаём только автору: коллаборатору с правом edit менять теги нельзя (ТЗ),
      // иначе бэк вернёт 403 и не даст сохранить даже текст.
      const isAuthor = state.user && state.selectedNote && state.user.id === state.selectedNote.authorId;
      const payload = isAuthor ? { title, content, tags } : { title, content };
      const updated = await api.updateNote(state.selectedNoteId, payload);
      state.selectedNote = updated;
      setMessage($('editor-message'), 'Сохранено');
    } else {
      const created = await api.createNote({ title, content, folderId, tags });
      state.selectedNoteId = created.id;
      state.selectedNote = created;
      setMessage($('editor-message'), 'Заметка создана');
    }
    await loadNotes();
    await loadTags();
    if (state.selectedNoteId) {
      const full = await api.getNote(state.selectedNoteId);
      state.selectedNote = full;
      renderEditor();
    }
  } catch (e) {
    setMessage($('editor-message'), e.message, true);
  }
}

async function deleteNote() {
  if (!state.selectedNoteId) return;
  if (!confirm('Удалить заметку?')) return;
  try {
    await api.deleteNote(state.selectedNoteId);
    state.selectedNoteId = null;
    state.selectedNote = null;
    $('editor').classList.add('hidden');
    $('empty-state').classList.remove('hidden');
    await loadNotes();
  } catch (e) { setMessage($('editor-message'), e.message, true); }
}

// ---------- versions ----------
async function openVersions() {
  if (!state.selectedNoteId) return;
  try {
    const versions = await api.listVersions(state.selectedNoteId);
    const list = $('versions-list');
    list.innerHTML = '';
    if (!versions || versions.length === 0) {
      list.innerHTML = '<p class="version-item-preview">Версий пока нет</p>';
    } else {
      for (const v of versions) {
        const div = document.createElement('div');
        div.className = 'version-item';
        const date = new Date(v.CreatedAt || v.createdAt).toLocaleString('ru-RU');
        div.innerHTML = `<div class="version-item-head">
          <strong>v${v.VersionNumber ?? v.versionNumber}</strong>
          <span class="version-item-preview">${date}</span>
          <button class="btn btn-small btn-secondary">Восстановить</button>
        </div>
        <div class="version-item-preview">${escapeHtml(v.TitlePrev ?? v.titlePrev ?? '')}</div>
        <div class="version-item-preview">${escapeHtml(v.ContentPrev ?? v.contentPrev ?? '')}</div>`;
        div.querySelector('button').onclick = () => restoreVersion(v.VersionNumber ?? v.versionNumber);
        list.appendChild(div);
      }
    }
    $('versions-modal').classList.remove('hidden');
  } catch (e) { toast(e.message, 'error'); }
}

async function restoreVersion(ver) {
  if (!state.selectedNoteId) return;
  if (!confirm(`Откатить заметку к версии v${ver}?`)) return;
  try {
    const updated = await api.restoreVersion(state.selectedNoteId, ver);
    state.selectedNote = updated;
    renderEditor();
    $('versions-modal').classList.add('hidden');
    await loadNotes();
    toast('Версия восстановлена', 'ok');
  } catch (e) { toast(e.message, 'error'); }
}

// ---------- access (collaborators) ----------
async function openAccess() {
  if (!state.selectedNoteId) return;
  try {
    const list = await api.listCollaborators(state.selectedNoteId);
    renderCollaborators(list);
    $('access-modal').classList.remove('hidden');
  } catch (e) { toast(e.message, 'error'); }
}

function renderCollaborators(list) {
  const box = $('collaborators-list');
  box.innerHTML = '';
  if (!list || list.length === 0) {
    box.innerHTML = '<p class="version-item-preview">Нет приглашённых пользователей</p>';
    return;
  }
  for (const c of list) {
    const div = document.createElement('div');
    div.className = 'collab-item';
    div.innerHTML = `<span>Пользователь #${c.UserID ?? c.userId} — <strong>${escapeHtml(c.Permission ?? c.permission)}</strong></span>
      <button class="btn btn-small btn-danger">Убрать</button>`;
    div.querySelector('button').onclick = () => removeCollaborator(c.UserID ?? c.userId);
    box.appendChild(div);
  }
}

async function addCollaborator() {
  if (!state.selectedNoteId) return;
  const nickname = $('collab-nickname').value.trim();
  const permission = $('collab-permission').value;
  if (!nickname) { setMessage($('access-message'), 'Введите никнейм', true); return; }
  try {
    await api.addCollaborator(state.selectedNoteId, nickname, permission);
    $('collab-nickname').value = '';
    setMessage($('access-message'), 'Пользователь добавлен');
    const list = await api.listCollaborators(state.selectedNoteId);
    renderCollaborators(list);
    await loadNotes();
  } catch (e) { setMessage($('access-message'), e.message, true); }
}

async function removeCollaborator(userId) {
  if (!state.selectedNoteId) return;
  try {
    await api.removeCollaborator(state.selectedNoteId, userId);
    const list = await api.listCollaborators(state.selectedNoteId);
    renderCollaborators(list);
    await loadNotes();
  } catch (e) { setMessage($('access-message'), e.message, true); }
}

async function makePrivate() {
  if (!state.selectedNoteId) return;
  if (!confirm('Закрыть доступ всем и вернуть заметку в private?')) return;
  try {
    await api.makePrivate(state.selectedNoteId);
    $('access-modal').classList.add('hidden');
    const note = await api.getNote(state.selectedNoteId);
    state.selectedNote = note;
    renderEditor();
    await loadNotes();
  } catch (e) { setMessage($('access-message'), e.message, true); }
}

// ---------- moderator ----------
function showModeratorTab() {
  if ($('mod-tab-link')) return;
  const ws = $('workspace');
  const div = document.createElement('div');
  div.className = 'side-section';
  div.innerHTML = '<button id="mod-tab-link" class="btn btn-secondary btn-small btn-with-icon" style="width:100%">' + icon('shield') + 'Модерация</button>';
  ws.insertBefore(div, ws.firstChild);
  $('mod-tab-link').onclick = showModeratorPanel;
}

async function showModeratorPanel() {
  $('editor').classList.add('hidden');
  $('empty-state').classList.add('hidden');
  $('moderator-panel').classList.remove('hidden');
  await loadModNotes();
}

async function loadModNotes() {
  try {
    const res = await api.modListNotes({ limit: 50 });
    renderModNotes(res.items || res);
  } catch (e) { toast(e.message, 'error'); }
}

function renderModNotes(items) {
  const box = $('mod-notes');
  if (!items || items.length === 0) {
    box.innerHTML = '<p class="version-item-preview">Очередь пуста</p>';
    return;
  }
  let html = '<table class="mod-table"><thead><tr><th>ID</th><th>Автор</th><th>Заголовок</th><th>Текст</th><th>Статус</th><th>Действия</th></tr></thead><tbody>';
  for (const n of items) {
    html += `<tr>
      <td>${n.id}</td><td>${n.authorId}</td>
      <td>${escapeHtml(n.title)}</td>
      <td><div class="mod-content-preview">${escapeHtml(n.content)}</div></td>
      <td>${statusBadge(n.status, n.isVerified)}${n.blockReason ? '<div class="version-item-preview">' + escapeHtml(n.blockReason) + '</div>' : ''}</td>
      <td><div class="mod-row-actions">
        ${n.status === 'shared' && !n.isVerified ? `<button class="btn btn-small btn-secondary" data-act="verify" data-id="${n.id}">Проверить</button>` : ''}
        ${n.status === 'shared' ? `<button class="btn btn-small btn-danger" data-act="block" data-id="${n.id}">Блок</button>` : ''}
        ${n.status === 'blocked' ? `<button class="btn btn-small btn-secondary" data-act="unblock" data-id="${n.id}">Разблок</button>` : ''}
      </div></td>
    </tr>`;
  }
  html += '</tbody></table>';
  box.innerHTML = html;
  box.querySelectorAll('button[data-act]').forEach(btn => {
    btn.onclick = () => modAction(btn.dataset.act, Number(btn.dataset.id));
  });
}

async function modAction(act, id) {
  try {
    if (act === 'verify') await api.modVerify(id);
    else if (act === 'unblock') await api.modUnblock(id);
    else if (act === 'block') {
      const reason = prompt('Причина блокировки:');
      if (!reason || !reason.trim()) return;
      await api.modBlock(id, reason.trim());
    }
    await loadModNotes();
  } catch (e) { toast(e.message, 'error'); }
}

async function loadModUsers() {
  try {
    const res = await api.modListUsers();
    renderModUsers(res.items || res);
  } catch (e) { toast(e.message, 'error'); }
}

function renderModUsers(items) {
  const box = $('mod-users');
  if (!items || items.length === 0) { box.innerHTML = '<p class="version-item-preview">Пользователей нет</p>'; return; }
  let html = '<table class="mod-table"><thead><tr><th>ID</th><th>Ник</th><th>Email</th><th>Роль</th><th>Страйки</th><th>Бан</th><th>IP</th><th>Действие</th></tr></thead><tbody>';
  for (const u of items) {
    html += `<tr>
      <td>${u.id}</td><td>${escapeHtml(u.nickname)}</td><td>${escapeHtml(u.email)}</td><td>${u.role}</td>
      <td>${u.strikesCount ?? 0}</td><td>${u.isBanned ? 'да' : 'нет'}</td>
      <td>${escapeHtml(u.registrationIp || '')}</td>
      <td><button class="btn btn-small ${u.isBanned ? 'btn-secondary' : 'btn-danger'}" data-ban="${u.isBanned ? '0' : '1'}" data-id="${u.id}">${u.isBanned ? 'Разбанить' : 'Забанить'}</button></td>
    </tr>`;
  }
  html += '</tbody></table>';
  box.innerHTML = html;
  box.querySelectorAll('button[data-ban]').forEach(btn => {
    btn.onclick = async () => {
      try { await api.modBan(Number(btn.dataset.id), btn.dataset.ban === '1'); await loadModUsers(); }
      catch (e) { toast(e.message, 'error'); }
    };
  });
}

// ---------- events ----------
function bindEvents() {
  $('theme-toggle').onclick = toggleTheme;
  $('auth-form').onsubmit = (e) => { e.preventDefault(); doLogin(); };
  $('register-btn').onclick = doRegister;
  $('logout-btn').onclick = doLogout;
  $('new-folder-btn').onclick = createFolder;
  $('new-folder-name').addEventListener('keydown', (e) => { if (e.key === 'Enter') createFolder(); });
  $('new-note-btn').onclick = newNote;
  $('save-note-btn').onclick = saveNote;
  $('delete-note-btn').onclick = deleteNote;
  $('versions-btn').onclick = openVersions;
  $('access-btn').onclick = openAccess;
  $('add-collab-btn').onclick = addCollaborator;
  $('make-private-btn').onclick = makePrivate;
  $('filter-scope').onchange = (e) => { state.filters.scope = e.target.value; loadNotes(); };
  $('filter-status').onchange = (e) => { state.filters.status = e.target.value; loadNotes(); };
  $('filter-tag').onchange = (e) => { state.filters.tag = e.target.value; loadNotes(); };
  let searchTimer;
  $('filter-q').oninput = (e) => {
    clearTimeout(searchTimer);
    searchTimer = setTimeout(() => { state.filters.q = e.target.value.trim(); loadNotes(); }, 300);
  };
  $('mod-tab-notes').onclick = () => {
    $('mod-tab-notes').classList.add('active'); $('mod-tab-users').classList.remove('active');
    $('mod-notes').classList.remove('hidden'); $('mod-users').classList.add('hidden');
    loadModNotes();
  };
  $('mod-tab-users').onclick = () => {
    $('mod-tab-users').classList.add('active'); $('mod-tab-notes').classList.remove('active');
    $('mod-users').classList.remove('hidden'); $('mod-notes').classList.add('hidden');
    loadModUsers();
  };
  document.querySelectorAll('.modal-close').forEach(btn => {
    btn.onclick = () => { $('versions-modal').classList.add('hidden'); $('access-modal').classList.add('hidden'); };
  });
  document.querySelectorAll('.modal').forEach(m => {
    m.onclick = (e) => { if (e.target === m) m.classList.add('hidden'); };
  });
}

// Кастомный dropdown поверх нативного <select> (единый стиль, без системного меню macOS).
function makeDropdown(selectEl) {
  if (selectEl.dataset.ddReady === '1') return;
  selectEl.dataset.ddReady = '1';

  const wrap = document.createElement('div');
  wrap.className = 'dropdown';
  selectEl.parentNode.insertBefore(wrap, selectEl);
  wrap.appendChild(selectEl);
  selectEl.classList.add('dropdown-native');

  const toggle = document.createElement('button');
  toggle.type = 'button';
  toggle.className = 'dropdown-toggle';
  const label = document.createElement('span');
  const arrow = document.createElementNS('http://www.w3.org/2000/svg', 'svg');
  arrow.setAttribute('class', 'dd-arrow');
  arrow.setAttribute('viewBox', '0 0 24 24');
  arrow.innerHTML = '<path d="M6 9l6 6 6-6" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"/>';
  toggle.appendChild(label);
  toggle.appendChild(arrow);

  const menu = document.createElement('div');
  menu.className = 'dropdown-menu';

  wrap.appendChild(toggle);
  wrap.appendChild(menu);

  function selectedText() {
    const opt = selectEl.options[selectEl.selectedIndex];
    return opt ? opt.textContent : '';
  }
  function rebuild() {
    label.textContent = selectedText();
    menu.innerHTML = '';
    Array.from(selectEl.options).forEach((opt, i) => {
      const item = document.createElement('div');
      item.className = 'dropdown-item' + (i === selectEl.selectedIndex ? ' selected' : '');
      item.textContent = opt.textContent;
      item.onclick = () => {
        selectEl.selectedIndex = i;
        label.textContent = selectedText();
        wrap.classList.remove('open');
        selectEl.dispatchEvent(new Event('change', { bubbles: true }));
      };
      menu.appendChild(item);
    });
  }
  rebuild();

  toggle.onclick = (e) => {
    e.stopPropagation();
    document.querySelectorAll('.dropdown.open').forEach(d => { if (d !== wrap) d.classList.remove('open'); });
    wrap.classList.toggle('open');
  };
  document.addEventListener('click', () => wrap.classList.remove('open'));
  document.addEventListener('keydown', (e) => { if (e.key === 'Escape') wrap.classList.remove('open'); });

  // Опции могут меняться динамически (папки, теги) — пересобираем меню.
  const obs = new MutationObserver(() => rebuild());
  obs.observe(selectEl, { childList: true });
  // Программная смена значения (напр. при открытии заметки) — синхронизируем подпись.
  selectEl.addEventListener('change', () => { label.textContent = selectedText(); });
}

function enhanceSelects() {
  document.querySelectorAll('select').forEach(makeDropdown);
}

export function initApp() {
  initTheme();
  bindEvents();
  enhanceSelects();
  checkAuth();
}

