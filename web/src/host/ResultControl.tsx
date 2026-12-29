import { formatDelta, formatScore, playerName } from '../format';
import type { GameView } from '../types';
import type { RunAction } from './types';

interface ResultControlProps {
  view: GameView;
  busy: boolean;
  run: RunAction;
}

/** Пульт в фазе результата: показать итог и вернуться к табло. */
export function ResultControl({ view, busy, run }: ResultControlProps) {
  const result = view.result;
  if (!result) {
    return null;
  }

  const answered = Boolean(result.playerId);
  const tone = result.delta > 0 ? 'positive' : result.delta < 0 ? 'negative' : 'neutral';

  return (
    <section className="panel action-panel">
      <div className="action-meta">
        <span className="action-theme">{result.theme}</span>
        {result.catInBag && <span className="badge badge--cat">Кот в мешке</span>}
        <span className="action-stake">{formatScore(result.stake)}</span>
      </div>

      <p className="action-question action-question--small">{result.text}</p>

      <div className="answer-reveal">
        <span className="answer-reveal__label">Правильный ответ</span>
        <span className="answer-reveal__text">{result.answer}</span>
      </div>

      <div className={`result-banner result-banner--${tone}`}>
        {answered ? (
          <>
            <strong>{playerName(view, result.playerId)}</strong>
            {result.delta > 0 ? ' отвечает верно' : ' отвечает неверно'}
            <span className="result-banner__delta">{formatDelta(result.delta)}</span>
          </>
        ) : (
          <>Никто не ответил — очки не изменились</>
        )}
      </div>

      <button
        type="button"
        className="btn btn--primary btn--lg"
        disabled={busy}
        onClick={() => void run({ type: 'next_question' })}
      >
        Вернуться к табло
      </button>
    </section>
  );
}
