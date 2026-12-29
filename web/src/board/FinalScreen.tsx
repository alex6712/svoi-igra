import { ConnectionBadge } from '../components/ConnectionBadge';
import { ScoreBar } from '../components/ScoreBar';
import { formatDelta, formatScore, verdictLabel } from '../format';
import type { GameView } from '../types';

interface FinalScreenProps {
  view: GameView;
  connected: boolean;
}

/**
 * Финальный раунд на табло. В фазе final_wager видна только тема,
 * в final_question — вопрос, ставки и появляющиеся по ходу оценки вердикты.
 */
export function FinalScreen({ view, connected }: FinalScreenProps) {
  const final = view.final;
  if (!final) {
    return null;
  }

  const wagerPhase = view.phase === 'final_wager';
  const players = view.players ?? [];
  const wagers = final.wagers ?? {};

  return (
    <div className="screen final-screen">
      <div className="final-card">
        <div className="final-heading">
          <span className="final-kicker">Финальный раунд</span>
          <span className="question-theme question-theme--big">{final.theme}</span>
        </div>

        {wagerPhase ? (
          <div className="final-wait">
            <div className="final-wait__dots" aria-hidden="true">
              <span />
              <span />
              <span />
            </div>
            <p className="final-wait__text">Игроки делают ставки…</p>
          </div>
        ) : (
          <>
            <p className="question-text">{final.question}</p>

            {final.answerRevealed && final.answer && (
              <div className="answer-box">
                <span className="answer-box__label">Правильный ответ</span>
                <span className="answer-box__text">{final.answer}</span>
              </div>
            )}

            <div className="final-players">
              {players.map((player) => {
                const result = final.results?.[player.id];
                return (
                  <div key={player.id} className="final-player">
                    <div className="final-player__name">{player.name}</div>
                    <div className="final-player__wager">
                      Ставка: {formatScore(wagers[player.id] ?? 0)}
                    </div>
                    {result && (
                      <div className={`final-player__verdict final-player__verdict--${result.verdict}`}>
                        {verdictLabel(result.verdict)}
                        {result.verdict !== 'skipped' ? ` ${formatDelta(result.delta)}` : ''}
                      </div>
                    )}
                  </div>
                );
              })}
            </div>
          </>
        )}
      </div>

      <ScoreBar players={players} />
      <ConnectionBadge connected={connected} />
    </div>
  );
}
