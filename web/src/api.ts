import type {
  ActionPayload,
  GameView,
  PackFull,
  PackSummary,
  ReloadResponse,
} from './types';

/** Ошибка API: код и сообщение приходят с сервера в едином формате. */
export class ApiError extends Error {
  readonly status: number;
  readonly code: string;

  constructor(status: number, code: string, message: string) {
    super(message);
    this.name = 'ApiError';
    this.status = status;
    this.code = code;
  }
}

interface RequestOptions {
  method?: string;
  body?: unknown;
  formData?: FormData;
  token?: string;
}

async function request<T>(path: string, options: RequestOptions = {}): Promise<T> {
  const headers: Record<string, string> = {};
  if (options.token) {
    headers.Authorization = `Bearer ${options.token}`;
  }

  let body: BodyInit | undefined;
  if (options.formData) {
    body = options.formData;
  } else if (options.body !== undefined) {
    headers['Content-Type'] = 'application/json';
    body = JSON.stringify(options.body);
  }

  let response: Response;
  try {
    response = await fetch(path, { method: options.method ?? 'GET', headers, body });
  } catch {
    throw new ApiError(0, 'network', 'Нет связи с сервером. Проверьте, что он запущен.');
  }

  if (response.status === 204) {
    return undefined as T;
  }

  const text = await response.text();
  let data: unknown;
  if (text) {
    try {
      data = JSON.parse(text);
    } catch {
      // Не JSON — обработаем ниже как некорректный ответ.
    }
  }

  if (!response.ok) {
    const serverError = (data as { error?: { code?: string; message?: string } } | undefined)?.error;
    throw new ApiError(
      response.status,
      serverError?.code ?? 'unknown',
      serverError?.message ?? `Ошибка сервера (${response.status})`,
    );
  }
  if (data === undefined) {
    throw new ApiError(response.status, 'bad_response', 'Сервер вернул некорректный ответ');
  }
  return data as T;
}

export interface JoinPlayerResponse {
  playerId: string;
  token: string;
}

export const api = {
  hostState: (token: string) => request<GameView>('/api/host/state', { token }),

  joinPlayer: (playerId: string) =>
    request<JoinPlayerResponse>('/api/players/join', {
      method: 'POST',
      body: { playerId },
    }),

  playerMe: (token: string) =>
    request<{ playerId: string }>('/api/players/me', { token }),

  buzz: (token: string) =>
    request<GameView>('/api/play/buzz', { method: 'POST', token, body: {} }),

  action: (token: string, action: ActionPayload) =>
    request<GameView>('/api/game/actions', { method: 'POST', token, body: action }),

  listPacks: () => request<PackSummary[]>('/api/packs'),

  getPack: (token: string, id: string) =>
    request<PackFull>(`/api/packs/${encodeURIComponent(id)}`, { token }),

  deletePack: (token: string, id: string) =>
    request<void>(`/api/packs/${encodeURIComponent(id)}`, { method: 'DELETE', token }),

  importPackFile: (token: string, file: File) => {
    const form = new FormData();
    form.append('file', file, file.name);
    return request<PackSummary>('/api/packs/import', { method: 'POST', token, formData: form });
  },

  importPackURL: (token: string, url: string) =>
    request<PackSummary>('/api/packs/import-url', { method: 'POST', token, body: { url } }),

  reloadPacks: (token: string) =>
    request<ReloadResponse>('/api/packs/reload', { method: 'POST', token }),
};

/**
 * Адрес потока событий SSE. Токен передаётся только пульту ведущего:
 * с ним сервер отдаёт состояние вместе с правильными ответами.
 */
export function eventsUrl(token?: string): string {
  return token ? `/api/events?token=${encodeURIComponent(token)}` : '/api/events';
}
