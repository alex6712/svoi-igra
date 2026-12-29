import { formatDelta, formatScore, verdictLabel } from '../format';
import type { GameView } from '../types';
import type { RunAction } from './types';

interface FinalQuestionControlProps {
  view: GameView;
  busy: boolean;
  run: RunAction;
}

/** Финал, оценка ответов: показать ответ на табло, отметить каждого игрока и подвести итоги. */
export function FinalQuestionControl({ view, busy, run }: FinalQuestionControlProps) {
  const final = view.final;
  const players = view.players ?? [];

  if (!final) {
    return null;
  }

  const wagers = final.wagers ?? {};
  const results = final.results ?? {};
  const judged = players.filter((player) => results[player.id]).length;
  const allJudged = players.length > 0 && judged === players.length;

  return (
    <section className="panel action-panel action-panel--final">
      <div className="action-meta">
        <span className="badge badge--final">Финал</span>
        <span className="action-theme">{final.theme}</span>
        <span className="action-stake action-stake--muted">
          оценено {judged} из {players.length}
        </span>
      </div>

      <p className="action-question">{final.question}</p>

      <div className="answer-reveal">
        <span className="answer-reveal__label">Правильный ответ (видит только ведущий)</span>
        <span className="answer-reveal__text">{final.answer}</span>
      </div>

      {final.answerRevealed ? (
        <p className="form-hint">Ответ уже показан на табло.</p>
      ) : (
        <button
          type="button"
          className="btn btn--secondary"
          disabled={busy}
          onClick={() => void run({ type: 'reveal_final_answer' })}
        >
          Показать ответ на табло
        </button>
      )}

      <h3 className="section-title">Ответы игроков</h3>
      <ul className="judge-list">
        {players.map((player) => {
          const wager = wagers[player.id] ?? 0;
          const result = results[player.id];
          return (
            <li key={player.id} className="judge-row">
              <div className="judge-row__info">
                <span className="judge-row__name">{player.name}</span>
                <span className="judge-row__wager">ставка {formatScore(wager)}</span>
              </div>

              {result ? (
                <div className={`judge-row__result judge-row__result--${result.verdict}`}>
                  {verdictLabel(result.verdict)}
                  {result.verdict !== 'skipped' && <strong> {formatDelta(result.delta)}</strong>}
                </div>
              ) : (
                <div className="judge-row__buttons">
                  <button
                    type="button"
                    className="btn btn--success btn--sm"
                    disabled={busy}
                    onClick={() =>
                      void run({ type: 'judge_final', playerId: player.id, verdict: 'correct' })
                    }
                  >
                    Верно {wager > 0 && <span className="btn__delta">+{formatScore(wager)}</span>}
                  </button>
                  <button
                    type="button"
                    className="btn btn--danger btn--sm"
                    disabled={busy}
                    onClick={() =>
                      void run({ type: 'judge_final', playerId: player.id, verdict: 'wrong' })
                    }
                  >
                    Неверно {wager > 0 && <span className="btn__delta">−{formatScore(wager)}</span>}
                  </button>
                  <button
                    type="button"
                    className="btn btn--secondary btn--sm"
                    disabled={busy}
                    onClick={() =>
                      void run({ type: 'judge_final', playerId: player.id, verdict: 'skipped' })
                    }
                  >
                    Не отвечал
                  </button>
                </div>
              )}
            </li>
          );
        })}
      </ul>

      <button
        type="button"
        className="btn btn--primary btn--lg"
        disabled={!allJudged || busy}
        onClick={() => void run({ type: 'finish_game' })}
      >
        Показать итоги игры
      </button>
      {!allJudged && (
        <p className="form-hint">Оцените ответы всех игроков, чтобы показать итоги.</p>
      )}
    </section>
  );
}
