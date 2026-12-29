import { formatScore } from '../format';
import type { Player } from '../types';

interface ScoreBarProps {
  players: Player[];
  /** Игрок, которого стоит подсветить (например, отвечающий на «Кота в мешке»). */
  highlightId?: string;
}

/** Табло игроков внизу экрана: имя и счёт крупными цифрами. */
export function ScoreBar({ players, highlightId }: ScoreBarProps) {
  return (
    <div className="score-bar">
      {players.map((player) => {
        const className = [
          'score-chip',
          player.id === highlightId ? 'score-chip--highlight' : '',
          player.score < 0 ? 'score-chip--negative' : '',
        ]
          .filter(Boolean)
          .join(' ');
        return (
          <div key={player.id} className={className}>
            <span className="score-chip__name">{player.name}</span>
            <span className="score-chip__value">{formatScore(player.score)}</span>
          </div>
        );
      })}
    </div>
  );
}
