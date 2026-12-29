import { ConnectionBadge } from '../components/ConnectionBadge';
import { formatDelta, formatScore, verdictLabel, winners } from '../format';
import type { GameView } from '../types';

interface FinishedScreenProps {
  view: GameView;
  connected: boolean;
}

/** Финальный экран: победитель, итоговый счёт и, если финал игрался, его разбор. */
export function FinishedScreen({ view, connected }: FinishedScreenProps) {
  const players = view.players ?? [];
  const champions = winners(view);
  const final = view.final;

  return (
    <div className="screen finished-screen screen--scroll">
      <div className="finished-card">
        <span className="final-kicker">Игра окончена</span>
        <h1 className="finished-title">
          {champions.length > 1 ? 'Победители' : 'Победитель'}:{' '}
          <span>{champions.map((player) => player.name).join(' и ')}</span>
        </h1>

        <div className="podium">
          {players.map((player) => {
            const isWinner = champions.some((champion) => champion.id === player.id);
            const finalResult = final?.results?.[player.id];
            return (
              <div
                key={player.id}
                className={`podium-row ${isWinner ? 'podium-row--winner' : ''}`}
              >
                <span className="podium-row__name">{player.name}</span>
                {final && (
                  <span className="podium-row__final">
                    {finalResult
                      ? `${verdictLabel(finalResult.verdict)}${
                          finalResult.verdict !== 'skipped' ? ` (${formatDelta(finalResult.delta)})` : ''
                        }`
                      : `ставка ${formatScore(final.wagers?.[player.id] ?? 0)}`}
                  </span>
                )}
                <span className="podium-row__score">{formatScore(player.score)}</span>
              </div>
            );
          })}
        </div>

        {final?.question && (
          <div className="finished-final">
            <div className="finished-final__theme">Финал · {final.theme}</div>
            <p className="finished-final__question">{final.question}</p>
            {final.answer && (
              <p className="finished-final__answer">
                Ответ: <strong>{final.answer}</strong>
              </p>
            )}
          </div>
        )}
      </div>

      <ConnectionBadge connected={connected} />
    </div>
  );
}
