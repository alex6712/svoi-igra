import { useEffect, useState } from 'react';
import { api } from '../api';
import { IconClose, IconPlus } from '../icons';
import type { PackSummary } from '../types';
import { PackLibrary } from './PackLibrary';
import type { Notify, RunAction } from './types';

interface SetupScreenProps {
  token: string;
  busy: boolean;
  run: RunAction;
  notify: Notify;
}

const LAST_PACK_KEY = 'svoi-igra.last-pack';
const LAST_PLAYERS_KEY = 'svoi-igra.last-players';
const MIN_PLAYERS = 2;
const MAX_PLAYERS = 20;
const MAX_NAME_LENGTH = 60;

/** Игроки прошлой игры — чтобы не вводить имена заново. */
function loadLastPlayers(): string[] {
  try {
    const raw = localStorage.getItem(LAST_PLAYERS_KEY);
    const parsed: unknown = raw ? JSON.parse(raw) : null;
    if (Array.isArray(parsed)) {
      const names = parsed.filter((value): value is string => typeof value === 'string');
      if (names.length >= MIN_PLAYERS) {
        return names.slice(0, MAX_PLAYERS);
      }
    }
  } catch {
    // Испорченное значение в localStorage просто игнорируем.
  }
  return ['', '', ''];
}

/** Адрес страницы игрока для подсказки на пульте. */
function joinHint(): string {
  const localHosts = new Set(['localhost', '127.0.0.1', '::1', '[::1]']);
  if (localHosts.has(window.location.hostname)) {
    const port = window.location.port || '8080';
    return `http://<IP-компьютера>:${port}/play`;
  }
  return `${window.location.origin}/play`;
}

/** Стартовый экран пульта: выбор пакета, состав игроков и запуск игры. */
export function SetupScreen({ token, busy, run, notify }: SetupScreenProps) {
  const [packs, setPacks] = useState<PackSummary[] | null>(null);
  const [loadError, setLoadError] = useState<string | null>(null);
  const [selectedId, setSelectedId] = useState<string | null>(null);
  const [players, setPlayers] = useState<string[]>(loadLastPlayers);

  useEffect(() => {
    let cancelled = false;
    api
      .listPacks()
      .then((list) => {
        if (cancelled) {
          return;
        }
        setPacks(list);
        const remembered = localStorage.getItem(LAST_PACK_KEY);
        if (remembered && list.some((pack) => pack.id === remembered)) {
          setSelectedId(remembered);
        } else if (list.length === 1) {
          setSelectedId(list[0].id);
        }
      })
      .catch((error: unknown) => {
        if (cancelled) {
          return;
        }
        setLoadError(error instanceof Error ? error.message : 'Не удалось загрузить пакеты');
        setPacks([]);
      });
    return () => {
      cancelled = true;
    };
  }, []);

  // Если выбранный пакет удалили из библиотеки, снимаем выбор.
  useEffect(() => {
    if (packs && selectedId && !packs.some((pack) => pack.id === selectedId)) {
      setSelectedId(null);
    }
  }, [packs, selectedId]);

  const filled = players.map((name) => name.trim()).filter((name) => name.length > 0);
  const uniqueNames = new Set(filled.map((name) => name.toLowerCase())).size === filled.length;
  const tooLong = filled.some((name) => name.length > MAX_NAME_LENGTH);
  const playersError =
    filled.length < MIN_PLAYERS
      ? 'Нужно минимум два игрока'
      : !uniqueNames
        ? 'Имена игроков не должны повторяться'
        : tooLong
          ? `Имя игрока длиннее ${MAX_NAME_LENGTH} символов`
          : null;
  const canStart = Boolean(selectedId) && !playersError && !busy;

  const updatePlayer = (index: number, value: string) => {
    setPlayers((current) => current.map((name, i) => (i === index ? value : name)));
  };

  const addPlayer = () => {
    setPlayers((current) => (current.length >= MAX_PLAYERS ? current : [...current, '']));
  };

  const removePlayer = (index: number) => {
    setPlayers((current) =>
      current.length <= MIN_PLAYERS ? current : current.filter((_, i) => i !== index),
    );
  };

  const startGame = async () => {
    if (!selectedId || playersError) {
      return;
    }
    localStorage.setItem(LAST_PACK_KEY, selectedId);
    localStorage.setItem(LAST_PLAYERS_KEY, JSON.stringify(filled));
    await run({ type: 'start_game', packId: selectedId, players: filled });
  };

  return (
    <div className="setup">
      <section className="panel setup__packs">
        <header className="panel__header">
          <h2>1. Пакет вопросов</h2>
          <p>Выберите пакет из библиотеки или добавьте новый — из файла, по ссылке или из папки packs.</p>
        </header>

        {loadError && <div className="form-error">{loadError}</div>}
        {packs === null ? (
          <p className="muted">Загрузка пакетов…</p>
        ) : (
          <PackLibrary
            token={token}
            packs={packs}
            selectedId={selectedId}
            onSelect={setSelectedId}
            onPacksChange={setPacks}
            notify={notify}
          />
        )}
      </section>

      <section className="panel setup__players">
        <header className="panel__header">
          <h2>2. Игроки</h2>
          <p>
            От {MIN_PLAYERS} до {MAX_PLAYERS}. Порядок в списке — порядок карточек на табло.
          </p>
        </header>

        <ol className="player-inputs">
          {players.map((name, index) => (
            <li key={index} className="player-input">
              <span className="player-input__num">{index + 1}</span>
              <input
                className="input"
                value={name}
                maxLength={MAX_NAME_LENGTH + 10}
                placeholder={`Имя игрока ${index + 1}`}
                aria-label={`Имя игрока ${index + 1}`}
                onChange={(event) => updatePlayer(index, event.target.value)}
              />
              <button
                type="button"
                className="icon-btn"
                aria-label="Убрать игрока"
                title="Убрать игрока"
                disabled={players.length <= MIN_PLAYERS}
                onClick={() => removePlayer(index)}
              >
                <IconClose />
              </button>
            </li>
          ))}
        </ol>

        <button
          type="button"
          className="btn btn--ghost btn--sm"
          disabled={players.length >= MAX_PLAYERS}
          onClick={addPlayer}
        >
          <IconPlus /> Добавить игрока
        </button>

        <p className="form-hint">
          Чтобы игроки нажимали кнопку с телефонов, откройте на них{' '}
          <code>{joinHint()}</code>. Если этот адрес не открывается с телефона, запустите сервер с
          флагом <code>-addr 0.0.0.0:8080</code>.
        </p>

        {playersError && filled.length > 0 && (
          <div className="form-hint form-hint--warn">{playersError}</div>
        )}

        <div className="setup__start">
          <button
            type="button"
            className="btn btn--primary btn--lg"
            disabled={!canStart}
            onClick={() => void startGame()}
          >
            {busy ? 'Запускаем…' : 'Начать игру'}
          </button>
          {!selectedId && <span className="form-hint">Сначала выберите пакет вопросов</span>}
          {playersError && filled.length === 0 && (
            <span className="form-hint">Впишите имена игроков</span>
          )}
        </div>
      </section>
    </div>
  );
}
