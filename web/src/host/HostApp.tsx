import { useCallback, useEffect, useState } from 'react';
import { ApiError, api } from '../api';
import { useGameStream } from '../hooks';
import { IconExternal, IconUndo } from '../icons';
import type { ActionPayload, GameView } from '../types';
import { BoardControl } from './BoardControl';
import { CatInBagControl } from './CatInBagControl';
import { FinalQuestionControl } from './FinalQuestionControl';
import { FinalWagerControl } from './FinalWagerControl';
import { FinishedControl } from './FinishedControl';
import { QuestionControl } from './QuestionControl';
import { ResultControl } from './ResultControl';
import { SetupScreen } from './SetupScreen';
import { TokenGate } from './TokenGate';
import type { Notify, RunAction, ToastKind } from './types';

const TOKEN_STORAGE_KEY = 'svoi-igra.host-token';

/**
 * Если пульт открыт по ссылке с токеном в хеше (#token=…), забираем токен
 * и сразу убираем его из адресной строки. Хеш не отправляется на сервер.
 */
function takeTokenFromHash(): string | null {
  const hash = window.location.hash;
  if (!hash.startsWith('#token=')) {
    return null;
  }
  const token = decodeURIComponent(hash.slice('#token='.length));
  window.history.replaceState(null, '', window.location.pathname + window.location.search);
  return token || null;
}

/** Корень пульта ведущего: проверка токена, затем рабочее место с состоянием игры. */
export function HostApp() {
  const [token, setToken] = useState<string | null>(null);
  const [initialView, setInitialView] = useState<GameView | null>(null);
  const [gateBusy, setGateBusy] = useState(false);
  const [gateError, setGateError] = useState<string | null>(null);

  useEffect(() => {
    document.title = 'Своя игра — пульт ведущего';
  }, []);

  // login проверяет токен запросом состояния: только после успеха пускаем в пульт.
  const login = useCallback(async (candidate: string) => {
    const value = candidate.trim();
    if (!value) {
      setGateError('Введите токен ведущего');
      return;
    }
    setGateBusy(true);
    setGateError(null);
    try {
      const view = await api.hostState(value);
      localStorage.setItem(TOKEN_STORAGE_KEY, value);
      setInitialView(view);
      setToken(value);
    } catch (error) {
      if (error instanceof ApiError && error.status === 401) {
        localStorage.removeItem(TOKEN_STORAGE_KEY);
        setGateError('Токен не подошёл. Посмотрите актуальный токен в окне сервера.');
      } else {
        setGateError(error instanceof Error ? error.message : 'Не удалось подключиться к серверу');
      }
    } finally {
      setGateBusy(false);
    }
  }, []);

  // При открытии страницы пробуем токен из адресной строки, затем из localStorage.
  useEffect(() => {
    const candidate = takeTokenFromHash() ?? localStorage.getItem(TOKEN_STORAGE_KEY);
    if (candidate) {
      void login(candidate);
    }
  }, [login]);

  const logout = useCallback(() => {
    localStorage.removeItem(TOKEN_STORAGE_KEY);
    setToken(null);
    setInitialView(null);
    setGateError(null);
  }, []);

  if (!token) {
    return <TokenGate onLogin={login} busy={gateBusy} error={gateError} />;
  }
  return (
    <HostWorkspace token={token} initialView={initialView} onLogout={logout} />
  );
}

interface HostWorkspaceProps {
  token: string;
  initialView: GameView | null;
  onLogout: () => void;
}

/** Рабочее место ведущего: шапка, тосты об ошибках и экран под текущую фазу игры. */
function HostWorkspace({ token, initialView, onLogout }: HostWorkspaceProps) {
  const { view, connected } = useGameStream(token, initialView);
  const [busy, setBusy] = useState(false);
  const [toast, setToast] = useState<{ kind: ToastKind; text: string } | null>(null);

  useEffect(() => {
    if (!toast) {
      return;
    }
    const timer = window.setTimeout(() => setToast(null), toast.kind === 'error' ? 6500 : 4000);
    return () => window.clearTimeout(timer);
  }, [toast]);

  // run отправляет действие и показывает ошибку тостом. Если сервер отверг токен
  // (например, его перегенерировали), возвращаем к экрану входа.
  const run: RunAction = useCallback(
    async (action: ActionPayload) => {
      setBusy(true);
      try {
        await api.action(token, action);
        return true;
      } catch (error) {
        if (error instanceof ApiError && error.status === 401) {
          onLogout();
          return false;
        }
        setToast({
          kind: 'error',
          text: error instanceof Error ? error.message : 'Не удалось выполнить действие',
        });
        return false;
      } finally {
        setBusy(false);
      }
    },
    [token, onLogout],
  );

  const notify: Notify = useCallback((text, kind = 'ok') => {
    setToast({ kind, text });
  }, []);

  if (!view) {
    return null; // initialView уже получен при входе, так что сюда не попадаем
  }

  return (
    <div className="host">
      <header className="host-header">
        <div className="host-brand">
          <span className="host-brand__mark" aria-hidden="true">
            СИ
          </span>
          <div>
            <div className="host-brand__title">Своя игра</div>
            <div className="host-brand__subtitle">пульт ведущего</div>
          </div>
        </div>

        <div className="host-header__actions">
          <span
            className={`conn-status ${connected ? 'conn-status--online' : 'conn-status--offline'}`}
            title={connected ? 'Поток событий с сервером активен' : 'Связь с сервером потеряна, переподключаемся'}
          >
            <span className="conn-status__dot" />
            {connected ? 'на связи' : 'нет связи'}
          </span>

          <a className="btn btn--ghost btn--sm" href="/board" target="_blank" rel="noreferrer">
            Открыть табло <IconExternal />
          </a>

          {view.phase !== 'idle' && (
            <button
              type="button"
              className="btn btn--ghost btn--sm"
              disabled={!view.canUndo || busy}
              title={
                view.canUndo
                  ? 'Отменить последнее действие'
                  : 'Отменять нечего: предыдущего действия нет'
              }
              onClick={() => void run({ type: 'undo' })}
            >
              <IconUndo /> Отменить
            </button>
          )}

          <button type="button" className="btn btn--ghost btn--sm" onClick={onLogout}>
            Выйти
          </button>
        </div>
      </header>

      <main className="host-main">
        <HostScreen view={view} token={token} busy={busy} run={run} notify={notify} />
      </main>

      {toast && (
        <div className={`toast toast--${toast.kind}`} role="status">
          {toast.text}
        </div>
      )}
    </div>
  );
}

interface HostScreenProps {
  view: GameView;
  token: string;
  busy: boolean;
  run: RunAction;
  notify: Notify;
}

/** Выбирает экран пульта по фазе игры. */
function HostScreen({ view, token, busy, run, notify }: HostScreenProps) {
  switch (view.phase) {
    case 'idle':
      return <SetupScreen token={token} busy={busy} run={run} notify={notify} />;
    case 'board':
      return <BoardControl view={view} busy={busy} run={run} />;
    case 'cat_in_bag':
      return <CatInBagControl view={view} busy={busy} run={run} />;
    case 'question':
      return <QuestionControl view={view} busy={busy} run={run} />;
    case 'result':
      return <ResultControl view={view} busy={busy} run={run} />;
    case 'final_wager':
      return <FinalWagerControl view={view} busy={busy} run={run} />;
    case 'final_question':
      return <FinalQuestionControl view={view} busy={busy} run={run} />;
    case 'finished':
      return <FinishedControl view={view} busy={busy} run={run} />;
  }
}
