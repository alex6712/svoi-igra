import { useState } from 'react';
import type { GameView } from '../types';
import type { RunAction } from './types';

interface CatInBagControlProps {
  view: GameView;
  busy: boolean;
  run: RunAction;
}

/**
 * «Кот в мешке» до назначения: ведущий выбирает игрока и ставку в пределах
 * номиналов на табло, после чего на табло открывается вопрос.
 */
export function CatInBagControl({ view, busy, run }: CatInBagControlProps) {
  const question = view.currentQuestion;
  const players = view.players ?? [];
  const [recipient, setRecipient] = useState<string | null>(null);
  const [stake, setStake] = useState<string>(() => String(question?.value ?? ''));

  if (!question) {
    return null;
  }

  const minStake = question.minStake ?? 0;
  const maxStake = question.maxStake ?? 0;
  const stakeNumber = Number(stake);
  const stakeValid =
    stake.trim() !== '' &&
    Number.isInteger(stakeNumber) &&
    stakeNumber >= minStake &&
    stakeNumber <= maxStake;
  const canShow = Boolean(recipient) && stakeValid && !busy;

  const submit = async () => {
    if (!recipient || !stakeValid) {
      return;
    }
    await run({ type: 'assign_cat', playerId: recipient, stake: stakeNumber });
  };

  return (
    <section className="panel action-panel action-panel--cat">
      <div className="action-kicker action-kicker--cat">Кот в мешке</div>
      <h2 className="action-theme action-theme--big">{question.theme}</h2>
      <p className="action-sub">
        Номинал клетки — {question.value}. Ведущий выбирает, кому достанется вопрос, и вводит
        ставку, которую назвал этот игрок.
      </p>

      <div className="form-block">
        <span className="field__label">Кому достанется вопрос?</span>
        <div className="choice-row">
          {players.map((player) => (
            <button
              key={player.id}
              type="button"
              className={`choice ${recipient === player.id ? 'choice--selected' : ''}`}
              aria-pressed={recipient === player.id}
              onClick={() => setRecipient(player.id)}
            >
              {player.name}
            </button>
          ))}
        </div>
      </div>

      <div className="form-block">
        <label className="field field--inline">
          <span className="field__label">
            Ставка игрока — целое число от {minStake} до {maxStake}
          </span>
          <input
            className="input input--stake"
            type="number"
            min={minStake}
            max={maxStake}
            step={1}
            value={stake}
            onChange={(event) => setStake(event.target.value)}
          />
        </label>
        {!stakeValid && stake.trim() !== '' && (
          <span className="form-hint form-hint--warn">
            Введите целое число от {minStake} до {maxStake}
          </span>
        )}
      </div>

      <button
        type="button"
        className="btn btn--primary btn--lg"
        disabled={!canShow}
        onClick={() => void submit()}
      >
        Показать вопрос
      </button>
      <p className="form-hint">
        Верный ответ принесёт игроку ставку, неверный — спишет её (счёт может уйти в минус).
      </p>
    </section>
  );
}
