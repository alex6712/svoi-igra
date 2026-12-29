import { ConnectionBadge } from '../components/ConnectionBadge';
import { ScoreBar } from '../components/ScoreBar';
import { formatDelta, formatScore, playerName } from '../format';
import type { GameView } from '../types';

interface ResultScreenProps {
  view: GameView;
  connected: boolean;
}

/** Итог разыгранного вопроса: правильный ответ, кто отвечал и на сколько изменился счёт. */
export function ResultScreen({ view, connected }: ResultScreenProps) {
  const result = view.result;
  if (!result) {
    return null;
  }

  const answered = Boolean(result.playerId);
  const tone = result.delta > 0 ? 'positive' : result.delta < 0 ? 'negative' : 'neutral';

  return (
    <div className="screen result-screen">
      <div className="result-card">
        <div className="question-meta">
          <span className="question-theme">{result.theme}</span>
          {result.catInBag && <span className="badge badge--cat">Кот в мешке</span>}
          <span className="question-stake">{formatScore(result.stake)}</span>
        </div>

        <p className="result-question">{result.text}</p>

        <div className="answer-box">
          <span className="answer-box__label">Правильный ответ</span>
          <span className="answer-box__text">{result.answer}</span>
        </div>

        <div className={`result-outcome result-outcome--${tone}`}>
          {answered ? (
            <>
              <span className="result-outcome__who">{playerName(view, result.playerId)}</span>
              <span className="result-outcome__verdict">
                {result.delta > 0 ? 'отвечает верно' : 'отвечает неверно'}
              </span>
              <span className="result-outcome__delta">{formatDelta(result.delta)}</span>
            </>
          ) : (
            <span className="result-outcome__verdict">Никто не ответил</span>
          )}
        </div>
      </div>

      <ScoreBar players={view.players ?? []} highlightId={result.playerId} />
      <ConnectionBadge connected={connected} />
    </div>
  );
}
