import { useState, type FormEvent } from 'react';
import { formatScore } from '../format';
import type { GameView } from '../types';
import type { RunAction } from './types';

interface PlayerScoresProps {
  view: GameView;
  busy: boolean;
  run: RunAction;
}

/** Разбирает введённое изменение счёта: «200», «-100», «+50». */
function parseDelta(raw: string): number | null {
  const normalized = raw.trim().replace(',', '.');
  if (!/^[+-]?\d+$/.test(normalized)) {
    return null;
  }
  const value = Number(normalized);
  return Number.isInteger(value) && value !== 0 ? value : null;
}

/** Список игроков на пульте: текущие счета и ручная корректировка на случай ошибки ведущего. */
export function PlayerScores({ view, busy, run }: PlayerScoresProps) {
  const [editingId, setEditingId] = useState<string | null>(null);
  const [delta, setDelta] = useState('');
  const players = view.players ?? [];
  const parsed = parseDelta(delta);

  const startEditing = (playerId: string) => {
    setEditingId(playerId);
    setDelta('');
  };

  const apply = async (event: FormEvent, playerId: string) => {
    event.preventDefault();
    if (parsed === null) {
      return;
    }
    const ok = await run({ type: 'adjust_score', playerId, delta: parsed });
    if (ok) {
      setEditingId(null);
      setDelta('');
    }
  };

  return (
    <section className="panel scores-panel">
      <header className="panel__header">
        <h2>Игроки</h2>
        <p>Счёт можно поправить вручную, если ведущий ошибся.</p>
      </header>

      <ul className="host-scores">
        {players.map((player) => (
          <li key={player.id} className="host-score">
            <div className="host-score__row">
              <span className="host-score__name">{player.name}</span>
              <span className={`host-score__value ${player.score < 0 ? 'negative' : ''}`}>
                {formatScore(player.score)}
              </span>
              {view.phase !== 'finished' && editingId !== player.id && (
                <button
                  type="button"
                  className="btn btn--ghost btn--xs"
                  disabled={busy}
                  title="Изменить счёт вручную"
                  onClick={() => startEditing(player.id)}
                >
                  ± счёт
                </button>
              )}
            </div>

            {editingId === player.id && (
              <form className="host-score__edit" onSubmit={(event) => void apply(event, player.id)}>
                <input
                  className="input input--sm"
                  autoFocus
                  value={delta}
                  onChange={(event) => setDelta(event.target.value)}
                  placeholder="например, 100 или -200"
                  aria-label="Изменение счёта"
                />
                <button type="submit" className="btn btn--primary btn--sm" disabled={parsed === null || busy}>
                  Применить
                </button>
                <button
                  type="button"
                  className="btn btn--ghost btn--sm"
                  onClick={() => setEditingId(null)}
                >
                  Отмена
                </button>
              </form>
            )}
          </li>
        ))}
      </ul>

      {view.phase === 'finished' && (
        <p className="form-hint">Игра завершена — счета больше не меняются.</p>
      )}
    </section>
  );
}
