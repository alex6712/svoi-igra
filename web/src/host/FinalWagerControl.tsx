import { useState } from 'react';
import { formatScore } from '../format';
import type { GameView } from '../types';
import type { RunAction } from './types';

interface FinalWagerControlProps {
  view: GameView;
  busy: boolean;
  run: RunAction;
}

/**
 * Финал, сбор ставок. Ведущий вводит ставки по словам игроков (не больше
 * текущего счёта; при неположительном счёте — только 0), затем открывает вопрос.
 */
export function FinalWagerControl({ view, busy, run }: FinalWagerControlProps) {
  const final = view.final;
  const players = view.players ?? [];

  const [wagers, setWagers] = useState<Record<string, string>>(() => {
    const initial: Record<string, string> = {};
    for (const player of players) {
      const saved = final?.wagers?.[player.id];
      initial[player.id] = saved !== undefined ? String(saved) : player.score > 0 ? '' : '0';
    }
    return initial;
  });

  if (!final) {
    return null;
  }

  const rows = players.map((player) => {
    const limit = Math.max(player.score, 0);
    const raw = wagers[player.id] ?? '';
    const value = Number(raw);
    const valid = raw.trim() !== '' && Number.isInteger(value) && value >= 0 && value <= limit;
    return { player, limit, raw, value, valid };
  });
  const allValid = rows.every((row) => row.valid);

  const setWager = (playerId: string, value: string) => {
    setWagers((current) => ({ ...current, [playerId]: value }));
  };

  const submit = async () => {
    if (!allValid) {
      return;
    }
    const payload: Record<string, number> = {};
    for (const row of rows) {
      payload[row.player.id] = row.value;
    }
    // Два действия подряд: сначала сохраняем ставки, затем открываем вопрос.
    if (await run({ type: 'set_final_wagers', wagers: payload })) {
      await run({ type: 'reveal_final_question' });
    }
  };

  return (
    <section className="panel action-panel action-panel--final">
      <div className="action-meta">
        <span className="badge badge--final">Финал</span>
        <h2 className="action-theme">{final.theme}</h2>
      </div>

      <div className="host-only">
        <span className="host-only__label">Видит только ведущий</span>
        <p className="host-only__question">{final.question}</p>
        <p className="host-only__answer">Ответ: {final.answer}</p>
      </div>

      <p className="action-sub">
        Игроки называют ставки — введите их. Максимум для каждого — его текущий счёт. Игрок с
        неположительным счётом ставит 0.
      </p>

      <ul className="wager-list">
        {rows.map((row) => (
          <li key={row.player.id} className="wager-row">
            <div className="wager-row__info">
              <span className="wager-row__name">{row.player.name}</span>
              <span className="wager-row__score">счёт: {formatScore(row.player.score)}</span>
            </div>
            <div className="wager-row__control">
              <input
                className="input input--wager"
                type="number"
                inputMode="numeric"
                min={0}
                max={row.limit}
                step={1}
                value={row.raw}
                disabled={row.limit === 0 || busy}
                placeholder="ставка"
                aria-label={`Ставка игрока ${row.player.name}`}
                onChange={(event) => setWager(row.player.id, event.target.value)}
              />
              <span className="wager-row__limit">
                {row.limit === 0 ? 'не участвует (0)' : `макс. ${formatScore(row.limit)}`}
              </span>
            </div>
            {!row.valid && row.limit > 0 && row.raw.trim() !== '' && (
              <span className="form-hint form-hint--warn">
                Целое число от 0 до {formatScore(row.limit)}
              </span>
            )}
          </li>
        ))}
      </ul>

      <button
        type="button"
        className="btn btn--primary btn--lg"
        disabled={!allValid || busy}
        onClick={() => void submit()}
      >
        Показать вопрос на табло
      </button>
      <p className="form-hint">
        После показа вопроса изменить ставки будет нельзя. Не торопитесь: вопрос появится на
        табло сразу после нажатия.
      </p>
    </section>
  );
}
