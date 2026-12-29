import { ConnectionBadge } from '../components/ConnectionBadge';
import { ScoreBar } from '../components/ScoreBar';
import type { GameView } from '../types';

interface BoardScreenProps {
  view: GameView;
  connected: boolean;
}

/**
 * Основной экран табло: темы, номиналы и счета. Колонки строятся через
 * grid-auto-flow: column — каждая тема занимает одну колонку сверху вниз.
 */
export function BoardScreen({ view, connected }: BoardScreenProps) {
  const themes = view.themes ?? [];
  const maxQuestions = Math.max(0, ...themes.map((theme) => theme.questions.length));

  return (
    <div className="screen board-screen">
      <header className="board-header">
        <h1 className="board-title">{view.pack?.title ?? 'Своя игра'}</h1>
        {view.pack?.author && <span className="board-author">Автор: {view.pack.author}</span>}
      </header>

      <main
        className="board-grid"
        style={{ gridTemplateRows: `auto repeat(${maxQuestions}, minmax(0, 1fr))` }}
      >
        {themes.flatMap((theme, themeIndex) => [
          <div key={`theme-${themeIndex}`} className="board-theme">
            {theme.name}
          </div>,
          ...Array.from({ length: maxQuestions }, (_, questionIndex) => {
            const cell = theme.questions[questionIndex];
            if (!cell) {
              return (
                <div
                  key={`empty-${themeIndex}-${questionIndex}`}
                  className="board-cell board-cell--empty"
                />
              );
            }
            return (
              <div
                key={`cell-${cell.cell}`}
                className={`board-cell ${cell.closed ? 'board-cell--closed' : ''}`}
              >
                {cell.closed ? '' : cell.value}
              </div>
            );
          }),
        ])}
      </main>

      <ScoreBar players={view.players ?? []} />
      <ConnectionBadge connected={connected} />
    </div>
  );
}
