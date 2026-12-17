// api.js — обёртка над REST API NoteByNote.
// Все запросы идут с cookie-сессией (credentials: 'include').

export const API_BASE = 'http://localhost:8080';

/** Ошибка API с кодом/статусом. */
export class ApiError extends Error {
  constructor(status, code, message) {
    super(message || 'Ошибка запроса');
    this.status = status;
    this.code = code;
  }
}

async function request(method, path, body) {
  const opts = {
    method,
    credentials: 'include',
    headers: {},
  };
  if (body !== undefined) {
    opts.headers['Content-Type'] = 'application/json';
    opts.body = JSON.stringify(body);
  }
  let resp;
  try {
    resp = await fetch(API_BASE + path, opts);
  } catch (e) {
    throw new ApiError(0, 'network', 'Нет соединения с сервером');
  }
  // 204 No Content
  if (resp.status === 204) return null;

  const text = await resp.text();
  let data = null;
  if (text) {
    try { data = JSON.parse(text); } catch { data = text; }
  }
  if (!resp.ok) {
    const code = (data && data.code) || 'error';
    const message = (data && data.message) || `Ошибка ${resp.status}`;
    throw new ApiError(resp.status, code, message);
  }
  return data;
}

export const api = {
  // --- auth ---
  register: (nickname, email, password) => request('POST', '/api/auth/register', { nickname, email, password }),
  login: (nickname, password) => request('POST', '/api/auth/login', { nickname, password }),
  logout: () => request('POST', '/api/auth/logout'),
  me: () => request('GET', '/api/me'),

  // --- folders ---
  listFolders: () => request('GET', '/api/folders'),
  createFolder: (name) => request('POST', '/api/folders', { name }),
  renameFolder: (id, name) => request('PATCH', `/api/folders/${id}`, { name }),
  deleteFolder: (id) => request('DELETE', `/api/folders/${id}`),

  // --- notes ---
  listNotes: (params = {}) => {
    const q = new URLSearchParams();
    for (const [k, v] of Object.entries(params)) {
      if (v !== undefined && v !== null && v !== '') q.set(k, v);
    }
    const qs = q.toString();
    return request('GET', '/api/notes' + (qs ? '?' + qs : ''));
  },
  createNote: (payload) => request('POST', '/api/notes', payload),
  getNote: (id) => request('GET', `/api/notes/${id}`),
  updateNote: (id, payload) => request('PATCH', `/api/notes/${id}`, payload),
  deleteNote: (id) => request('DELETE', `/api/notes/${id}`),
  listVersions: (id) => request('GET', `/api/notes/${id}/versions`),
  restoreVersion: (id, ver) => request('POST', `/api/notes/${id}/versions/${ver}/restore`),

  // --- collaborators ---
  listCollaborators: (id) => request('GET', `/api/notes/${id}/collaborators`),
  addCollaborator: (id, nickname, permission) => request('POST', `/api/notes/${id}/collaborators`, { nickname, permission }),
  removeCollaborator: (id, userId) => request('DELETE', `/api/notes/${id}/collaborators/${userId}`),
  makePrivate: (id) => request('POST', `/api/notes/${id}/make-private`),

  // --- tags ---
  listTags: () => request('GET', '/api/tags'),

  // --- moderation ---
  modListNotes: (params = {}) => {
    const q = new URLSearchParams();
    for (const [k, v] of Object.entries(params)) {
      if (v !== undefined && v !== null && v !== '') q.set(k, v);
    }
    const qs = q.toString();
    return request('GET', '/api/moderator/notes' + (qs ? '?' + qs : ''));
  },
  modVerify: (id) => request('POST', `/api/moderator/notes/${id}/verify`),
  modBlock: (id, reason) => request('POST', `/api/moderator/notes/${id}/block`, { reason }),
  modUnblock: (id) => request('POST', `/api/moderator/notes/${id}/unblock`),
  modListUsers: () => request('GET', '/api/moderator/users'),
  modBan: (id, banned) => request('POST', `/api/moderator/users/${id}/ban`, { banned }),
};