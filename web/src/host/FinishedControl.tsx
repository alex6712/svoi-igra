import { formatScore, winners } from '../format';
import type { GameView } from '../types';
import type { RunAction } from './types';

interface FinishedControlProps {
  view: GameView;
  busy: boolean;
  run: RunAction;
}

/** Пульт после окончания игры: итоговый протокол и переход к новой игре. */
export function FinishedControl({ view, busy, run }: FinishedControlProps) {
  const players = [...(view.players ?? [])].sort((a, b) => b.score - a.score);
  const champions = winners(view);

  return (
    <section className="panel action-panel action-panel--finished">
      <div className="action-kicker">Игра окончена</div>
      <h2 className="finished-control__title">
        {champions.length > 1 ? 'Победители' : 'Победитель'}:{' '}
        {champions.map((player) => player.name).join(' и ')}
      </h2>

      <ol className="final-standings">
        {players.map((player, index) => {
          const isWinner = champions.some((champion) => champion.id === player.id);
          return (
            <li key={player.id} className={isWinner ? 'is-winner' : ''}>
              <span className="final-standings__place">{index + 1}</span>
              <span className="final-standings__name">{player.name}</span>
              <span className="final-standings__score">{formatScore(player.score)}</span>
            </li>
          );
        })}
      </ol>

      {view.final && (
        <p className="form-hint">
          Финал «{view.final.theme}» · ответ: {view.final.answer}
        </p>
      )}

      <button
        type="button"
        className="btn btn--primary btn--lg"
        disabled={busy}
        onClick={() => void run({ type: 'reset_game' })}
      >
        Новая игра
      </button>
      <p className="form-hint">
        Табло вернётся к заставке, а пульт предложит выбрать пакет и игроков.
      </p>
    </section>
  );
}
