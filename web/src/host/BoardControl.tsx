import { plural } from '../format';
import type { CellView, GameView } from '../types';
import { PlayerScores } from './PlayerScores';
import type { RunAction } from './types';

interface BoardControlProps {
  view: GameView;
  busy: boolean;
  run: RunAction;
}

/** Пульт в фазе табло: выбор вопроса, старт финала, завершение и сброс игры. */
export function BoardControl({ view, busy, run }: BoardControlProps) {
  const themes = view.themes ?? [];
  const maxQuestions = Math.max(0, ...themes.map((theme) => theme.questions.length));
  const remaining = themes.reduce(
    (sum, theme) => sum + theme.questions.filter((question) => !question.closed).length,
    0,
  );

  const openCell = (cell: CellView) => {
    if (busy || cell.closed) {
      return;
    }
    void run({ type: 'open_question', cell: cell.cell });
  };

  const startFinal = () => {
    const question =
      remaining > 0
        ? `На табло ещё ${remaining} ${plural(remaining, 'вопрос', 'вопроса', 'вопросов')}. Начать финал, не разыграв их?`
        : 'Начать финальный раунд?';
    if (window.confirm(question)) {
      void run({ type: 'start_final' });
    }
  };

  const finishGame = () => {
    if (window.confirm('Завершить игру и показать итоговый счёт?')) {
      void run({ type: 'finish_game' });
    }
  };

  const resetGame = () => {
    if (
      window.confirm('Сбросить игру? Текущие результаты и несыгранные вопросы будут потеряны.')
    ) {
      void run({ type: 'reset_game' });
    }
  };

  return (
    <div className="control control--board">
      <section className="panel control__main">
        <header className="panel__header">
          <h2>Табло</h2>
          <p>
            {remaining > 0
              ? `Нажмите на клетку, чтобы открыть вопрос. Осталось ${remaining} ${plural(remaining, 'вопрос', 'вопроса', 'вопросов')}.`
              : 'Все вопросы сыграны — можно начинать финал или подводить итоги.'}
          </p>
        </header>

        <div
          className="host-board"
          style={{ gridTemplateRows: `auto repeat(${maxQuestions}, minmax(64px, 1fr))` }}
        >
          {themes.flatMap((theme, themeIndex) => [
            <div key={`theme-${themeIndex}`} className="host-board__theme">
              {theme.name}
            </div>,
            ...Array.from({ length: maxQuestions }, (_, questionIndex) => {
              const cell = theme.questions[questionIndex];
              if (!cell) {
                return (
                  <div
                    key={`empty-${themeIndex}-${questionIndex}`}
                    className="host-board__cell host-board__cell--empty"
                  />
                );
              }
              return (
                <button
                  key={`cell-${cell.cell}`}
                  type="button"
                  className={`host-board__cell ${cell.closed ? 'host-board__cell--closed' : ''}`}
                  disabled={cell.closed || busy}
                  title={cell.closed ? 'Вопрос уже сыгран' : `Открыть вопрос за ${cell.value}`}
                  onClick={() => openCell(cell)}
                >
                  {cell.closed ? '—' : cell.value}
                </button>
              );
            }),
          ])}
        </div>

        <footer className="control__footer">
          {view.finalAvailable && (
            <button type="button" className="btn btn--primary" disabled={busy} onClick={startFinal}>
              Начать финал
            </button>
          )}
          <button type="button" className="btn btn--secondary" disabled={busy} onClick={finishGame}>
            Завершить игру
          </button>
          <button
            type="button"
            className="btn btn--danger-ghost"
            disabled={busy}
            onClick={resetGame}
          >
            Сбросить игру
          </button>
          {!view.finalAvailable && !view.final && remaining === 0 && (
            <span className="form-hint">Все вопросы сыграны — нажмите «Завершить игру».</span>
          )}
        </footer>
      </section>

      <aside className="control__side">
        <PlayerScores view={view} busy={busy} run={run} />
      </aside>
    </div>
  );
}
