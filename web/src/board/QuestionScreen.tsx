import { ConnectionBadge } from '../components/ConnectionBadge';
import { ScoreBar } from '../components/ScoreBar';
import { formatScore, playerName } from '../format';
import type { GameView } from '../types';

interface QuestionScreenProps {
  view: GameView;
  connected: boolean;
}

/**
 * Открытый вопрос крупным планом. Три варианта:
 * обычный вопрос, «Кот в мешке» до назначения (текст скрыт) и «Кот в мешке» после назначения.
 */
export function QuestionScreen({ view, connected }: QuestionScreenProps) {
  const question = view.currentQuestion;
  if (!question) {
    return null;
  }

  const catPending = question.type === 'cat_in_bag' && !question.responder;
  const catAssigned = question.type === 'cat_in_bag' && Boolean(question.responder);

  return (
    <div className={`screen question-screen ${question.type === 'cat_in_bag' ? 'question-screen--cat' : ''}`}>
      <div className="question-card">
        <div className="question-meta">
          <span className="question-theme">{question.theme}</span>
          {catPending ? (
            <span className="question-stake question-stake--cat">Кот в мешке</span>
          ) : (
            <span className="question-stake">{formatScore(question.stake)}</span>
          )}
        </div>

        {catPending ? (
          <div className="cat-bag">
            <div className="cat-bag__emoji" aria-hidden="true">
              🐱
            </div>
            <h2 className="cat-bag__title">Кот в мешке!</h2>
            <p className="cat-bag__hint">
              Ведущий решает, кому достанется вопрос и какой будет ставка
            </p>
          </div>
        ) : (
          <>
            {catAssigned && (
              <div className="question-responder">
                <span className="badge badge--cat">Кот в мешке</span>
                <span>
                  Отвечает: <strong>{playerName(view, question.responder)}</strong>
                </span>
                <span>
                  Ставка: <strong>{formatScore(question.stake)}</strong>
                </span>
              </div>
            )}
            <p className="question-text">{question.text}</p>
          </>
        )}
      </div>

      <ScoreBar players={view.players ?? []} highlightId={question.responder} />
      <ConnectionBadge connected={connected} />
    </div>
  );
}
