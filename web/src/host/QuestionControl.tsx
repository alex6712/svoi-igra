import { formatScore } from '../format';
import type { GameView } from '../types';
import type { RunAction } from './types';

interface QuestionControlProps {
  view: GameView;
  busy: boolean;
  run: RunAction;
}

/**
 * Пульт в фазе открытого вопроса. Для обычного вопроса ведущий выбирает,
 * кто ответил верно (или что никто не ответил); для «Кота в мешке» —
 * оценивает ответ назначенного игрока.
 */
export function QuestionControl({ view, busy, run }: QuestionControlProps) {
  const question = view.currentQuestion;
  if (!question) {
    return null;
  }

  const players = view.players ?? [];
  const cat = question.type === 'cat_in_bag' && Boolean(question.responder);
  const responder = players.find((player) => player.id === question.responder);

  return (
    <section className="panel action-panel">
      <div className="action-meta">
        <span className="action-theme">{question.theme}</span>
        {cat && <span className="badge badge--cat">Кот в мешке</span>}
        <span className="action-stake">{formatScore(question.stake)}</span>
      </div>

      <p className="action-question">{question.text}</p>

      <div className="answer-reveal">
        <span className="answer-reveal__label">Правильный ответ (видит только ведущий)</span>
        <span className="answer-reveal__text">{question.answer}</span>
      </div>

      {cat ? (
        <div className="answer-actions">
          <p className="action-sub">
            Отвечает <strong>{responder?.name ?? question.responder}</strong>. Ставка:{' '}
            <strong>{formatScore(question.stake)}</strong>.
          </p>
          <div className="button-row">
            <button
              type="button"
              className="btn btn--success btn--lg"
              disabled={busy}
              onClick={() => void run({ type: 'judge_cat', correct: true })}
            >
              Ответил верно <span className="btn__delta">+{formatScore(question.stake)}</span>
            </button>
            <button
              type="button"
              className="btn btn--danger btn--lg"
              disabled={busy}
              onClick={() => void run({ type: 'judge_cat', correct: false })}
            >
              Ответил неверно <span className="btn__delta">−{formatScore(question.stake)}</span>
            </button>
          </div>
        </div>
      ) : (
        <div className="answer-actions">
          <p className="action-sub">Кто ответил верно? Выбранный игрок получит:</p>
          <div className="award-grid">
            {players.map((player) => (
              <button
                key={player.id}
                type="button"
                className="btn btn--player"
                disabled={busy}
                onClick={() => void run({ type: 'award_answer', playerId: player.id })}
              >
                <span className="btn__name">{player.name}</span>
                <span className="btn__delta">+{formatScore(question.stake)}</span>
              </button>
            ))}
          </div>
          <button
            type="button"
            className="btn btn--secondary"
            disabled={busy}
            onClick={() => void run({ type: 'no_answer' })}
          >
            Никто не ответил
          </button>
        </div>
      )}
    </section>
  );
}
