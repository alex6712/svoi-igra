import { useCallback, useEffect, useState } from 'react';
import { ApiError, api } from '../api';
import { ConnectionBadge } from '../components/ConnectionBadge';
import { formatScore } from '../format';
import { useGameStream } from '../hooks';
import type { GameView } from '../types';

const PLAYER_TOKEN_KEY = 'svoi-igra.player-token';

/** Возвращает подпись статуса и главную надпись кнопки под текущую фазу. */
function buzzButtonLabel(
  view: GameView,
  isRace: boolean,
  hasBuzzed: boolean,
  isFirst: boolean,
  order: number,
  taken: boolean,
): string {
  if (isRace) {
    if (hasBuzzed) {
      return isFirst ? 'Вы первый!' : `Нажали №${order}`;
    }
    return taken ? 'Не успели' : 'Нажать!';
  }
  switch (view.phase) {
    case 'question':
      return 'Кот в мешке';
    case 'board':
      return 'Ждём вопрос';
    case 'result':
      return 'Вопрос закрыт';
    case 'final_wager':
      return 'Ставки финала';
    case 'final_question':
      return 'Финал';
    case 'finished':
      return 'Игра окончена';
    default:
      return 'Ожидание';
  }
}

function playStatus(
  view: GameView,
  playerId: string,
  playerName: (id: string) => string,
  isRace: boolean,
  hasBuzzed: boolean,
  isFirst: boolean,
  buzzes: string[],
): string {
  if (isRace) {
    if (isFirst) {
      return 'Вы нажали первым. Ведущий оценит ваш ответ.';
    }
    if (hasBuzzed) {
      return `Первым нажал(а) ${playerName(buzzes[0])}. Вы были ${buzzes.indexOf(playerId) + 1}-м.`;
    }
    if (buzzes.length > 0) {
      return `Первым нажал(а) ${playerName(buzzes[0])}. Вы не успели.`;
    }
    return 'Вопрос открыт — жмите кнопку!';
  }
  switch (view.phase) {
    case 'question':
      return 'На вопрос «Кот в мешке» отвечает назначенный игрок.';
    case 'board':
      return 'Смотрите на табло: ведущий выбирает вопрос.';
    case 'result':
      return 'Ответ уже разыгран. Кнопка заработает на следующем вопросе.';
    case 'final_wager':
      return 'Финал: ведущий собирает ставки.';
    case 'final_question':
      return 'Финал: кнопка не используется.';
    case 'finished':
      return 'Игра окончена. Спасибо за игру!';
    default:
      return 'Игра ещё не начата.';
  }
}

/** Страница игрока на телефоне (/play): выбор имени и одна большая кнопка. */
export function PlayApp() {
  const { view, connected } = useGameStream();
  const [token, setToken] = useState<string | null>(() => localStorage.getItem(PLAYER_TOKEN_KEY));
  const [playerId, setPlayerId] = useState<string | null>(null);
  const [checking, setChecking] = useState(Boolean(token));
  const [checkNonce, setCheckNonce] = useState(0);
  const [joiningId, setJoiningId] = useState<string | null>(null);
  const [buzzing, setBuzzing] = useState(false);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    document.title = 'Своя игра — кнопка игрока';
  }, []);

  // Проверяем сохранённый токен: после перезагрузки страницы телефон должен
  // помнить, за какого игрока он подключён.
  useEffect(() => {
    if (!token || playerId) {
      setChecking(false);
      return;
    }
    let cancelled = false;
    setChecking(true);
    api
      .playerMe(token)
      .then((result) => {
        if (cancelled) {
          return;
        }
        setPlayerId(result.playerId);
        setError(null);
      })
      .catch((err: unknown) => {
        if (cancelled) {
          return;
        }
        if (err instanceof ApiError && err.status === 401) {
          localStorage.removeItem(PLAYER_TOKEN_KEY);
          setToken(null);
          setError(null);
        } else {
          setError(err instanceof Error ? err.message : 'Не удалось проверить подключение');
        }
      })
      .finally(() => {
        if (!cancelled) {
          setChecking(false);
        }
      });
    return () => {
      cancelled = true;
    };
  }, [token, playerId, checkNonce]);

  const resetIdentity = useCallback(() => {
    localStorage.removeItem(PLAYER_TOKEN_KEY);
    setToken(null);
    setPlayerId(null);
    setError(null);
  }, []);

  // Если началась новая игра или партию сбросили, старое подключение больше не действует.
  useEffect(() => {
    if (!playerId || !view) {
      return;
    }
    if (view.phase === 'idle' || !view.players?.some((player) => player.id === playerId)) {
      resetIdentity();
    }
  }, [view, playerId, resetIdentity]);

  // Ошибка нажатия относится к конкретному вопросу — при смене вопроса убираем её.
  const questionKey = view ? `${view.phase}:${view.currentQuestion?.cell ?? ''}` : '';
  useEffect(() => {
    setError(null);
  }, [questionKey]);

  const join = useCallback(async (id: string) => {
    setJoiningId(id);
    setError(null);
    try {
      const result = await api.joinPlayer(id);
      localStorage.setItem(PLAYER_TOKEN_KEY, result.token);
      setToken(result.token);
      setPlayerId(result.playerId);
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Не удалось подключиться к игре');
    } finally {
      setJoiningId(null);
    }
  }, []);

  const buzz = useCallback(async () => {
    if (!token) {
      return;
    }
    setBuzzing(true);
    setError(null);
    try {
      await api.buzz(token);
    } catch (err) {
      if (err instanceof ApiError && err.status === 401) {
        resetIdentity();
        setError('Подключение устарело — выберите своё имя заново.');
      } else {
        setError(err instanceof Error ? err.message : 'Не удалось нажать кнопку');
      }
    } finally {
      setBuzzing(false);
    }
  }, [token, resetIdentity]);

  if (!view) {
    return (
      <div className="play play--center">
        <div className="title-logo play-logo">Своя игра</div>
        <p className="play-hint">{connected ? 'Загрузка…' : 'Подключение к серверу…'}</p>
        <ConnectionBadge connected={connected} />
      </div>
    );
  }

  const players = view.players ?? [];
  const player = playerId ? players.find((item) => item.id === playerId) : undefined;
  const question = view.currentQuestion;
  const isCat = Boolean(question && (question.type === 'cat_in_bag' || question.responder));
  const isRace = view.phase === 'question' && Boolean(question) && !isCat;
  const buzzes = question?.buzzes ?? [];
  const hasBuzzed = Boolean(playerId && buzzes.includes(playerId));
  const isFirst = Boolean(playerId && buzzes[0] === playerId);
  const canBuzz = Boolean(token && player && connected && isRace && !hasBuzzed && !buzzing);
  const nameOf = (id: string) => players.find((item) => item.id === id)?.name ?? id;

  if (checking) {
    return (
      <div className="play play--center">
        <div className="title-logo play-logo">Своя игра</div>
        <p className="play-hint">Проверяем подключение…</p>
        <ConnectionBadge connected={connected} />
      </div>
    );
  }

  // Токен есть, но проверить его не удалось (например, пропала сеть).
  if (token && !playerId) {
    return (
      <div className="play play--center">
        <div className="title-logo play-logo">Своя игра</div>
        <p className="play-hint">{error ?? 'Не удалось проверить подключение'}</p>
        <div className="button-row play-center-actions">
          <button type="button" className="btn btn--primary" onClick={() => setCheckNonce((n) => n + 1)}>
            Повторить
          </button>
          <button type="button" className="btn btn--secondary" onClick={resetIdentity}>
            Выбрать игрока
          </button>
        </div>
        <ConnectionBadge connected={connected} />
      </div>
    );
  }

  if (!playerId || !player) {
    const canChoose = view.phase !== 'idle' && players.length > 0;
    return (
      <div className="play">
        <header className="play-header">
          <div className="play-brand">
            <span className="play-brand__mark" aria-hidden="true">
              СИ
            </span>
            <div>
              <div className="play-brand__title">Своя игра</div>
              <div className="play-brand__subtitle">кнопка игрока</div>
            </div>
          </div>
        </header>
        <main className="play-main">
          <section className="play-join">
            <h1 className="play-join__title">{canChoose ? 'Кто вы?' : 'Игра скоро начнётся'}</h1>
            <p className="play-join__hint">
              {canChoose
                ? 'Выберите своё имя — телефон запомнит выбор и превратится в кнопку.'
                : 'Подождите, пока ведущий запустит партию на большом экране.'}
            </p>
            {canChoose && (
              <ul className="play-join__players">
                {players.map((item) => (
                  <li key={item.id}>
                    <button
                      type="button"
                      className="play-join__player"
                      disabled={joiningId !== null}
                      onClick={() => void join(item.id)}
                    >
                      <span>{item.name}</span>
                      <span className="play-join__arrow">{joiningId === item.id ? '…' : '→'}</span>
                    </button>
                  </li>
                ))}
              </ul>
            )}
            {error && <div className="form-error">{error}</div>}
            {!canChoose && <div className="play-waiting-dots" aria-hidden="true"><span /><span /><span /></div>}
          </section>
        </main>
        <ConnectionBadge connected={connected} />
      </div>
    );
  }

  const order = playerId ? buzzes.indexOf(playerId) + 1 : 0;
  const label = buzzButtonLabel(view, isRace, hasBuzzed, isFirst, order, buzzes.length > 0);
  const winnerNote = isRace ? firstIdNote(view, playerId) : null;
  const buttonClass = [
    'buzz-button',
    isRace && !hasBuzzed && canBuzz ? 'buzz-button--ready' : '',
    isFirst ? 'buzz-button--first' : '',
    hasBuzzed && !isFirst ? 'buzz-button--pressed' : '',
    isRace && !hasBuzzed && buzzes.length > 0 ? 'buzz-button--late' : '',
  ]
    .filter(Boolean)
    .join(' ');

  return (
    <div className="play">
      <header className="play-header">
        <div className="play-brand">
          <span className="play-brand__mark" aria-hidden="true">
            СИ
          </span>
          <div>
            <div className="play-brand__title">{player.name}</div>
            <div className="play-brand__subtitle">кнопка игрока</div>
          </div>
        </div>
        <span className="play-score">{formatScore(player.score)}</span>
      </header>

      <main className="play-main">
        {question && (
          <div className="play-question-meta">
            <span className="play-question-theme">{question.theme}</span>
            {question.type === 'normal' && (
              <span className="play-question-stake">{formatScore(question.stake)}</span>
            )}
          </div>
        )}

        <div className="play-status">{playStatus(view, playerId, nameOf, isRace, hasBuzzed, isFirst, buzzes)}</div>

        {error && <div className="form-error play-error">{error}</div>}

        <button type="button" className={buttonClass} disabled={!canBuzz} onClick={() => void buzz()}>
          <span className="buzz-button__label">{buzzing ? '…' : label}</span>
          {isRace && !hasBuzzed && buzzes.length === 0 && (
            <span className="buzz-button__hint">{connected ? 'Нажми, когда готов' : 'Нет связи с сервером'}</span>
          )}
        </button>

        {winnerNote && <div className="play-winner-note">{winnerNote}</div>}

        <button type="button" className="btn btn--ghost btn--sm play-switch" onClick={resetIdentity}>
          Это не я — сменить игрока
        </button>
      </main>

      <ConnectionBadge connected={connected} />
    </div>
  );
}

/** Короткая подпись под кнопкой, если первый уже определился. */
function firstIdNote(view: GameView, playerId: string): string | null {
  const question = view.currentQuestion;
  if (!question || view.phase !== 'question') {
    return null;
  }
  const buzzes = question.buzzes ?? [];
  if (buzzes.length === 0) {
    return null;
  }
  const first = view.players?.find((player) => player.id === buzzes[0])?.name ?? buzzes[0];
  if (buzzes[0] === playerId) {
    return 'Ваше нажатие засчитано первым.';
  }
  return `Первое нажатие: ${first}`;
}
