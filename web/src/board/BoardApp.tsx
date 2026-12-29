import { useEffect } from 'react';
import { ConnectionBadge } from '../components/ConnectionBadge';
import { useGameStream } from '../hooks';
import { BoardScreen } from './BoardScreen';
import { FinalScreen } from './FinalScreen';
import { FinishedScreen } from './FinishedScreen';
import { IdleScreen } from './IdleScreen';
import { QuestionScreen } from './QuestionScreen';
import { ResultScreen } from './ResultScreen';

/** Табло для телевизора: только показывает состояние игры, ничего не меняет. */
export function BoardApp() {
  const { view, connected } = useGameStream();

  useEffect(() => {
    document.title = 'Своя игра — табло';
  }, []);

  if (!view) {
    return (
      <div className="screen screen--center idle-screen">
        <div className="title-logo">Своя игра</div>
        <p className="idle-hint">{connected ? 'Загрузка…' : 'Подключение к серверу…'}</p>
        <ConnectionBadge connected={connected} />
      </div>
    );
  }

  switch (view.phase) {
    case 'idle':
      return <IdleScreen connected={connected} />;
    case 'board':
      return <BoardScreen view={view} connected={connected} />;
    case 'question':
    case 'cat_in_bag':
      return <QuestionScreen view={view} connected={connected} />;
    case 'result':
      return <ResultScreen view={view} connected={connected} />;
    case 'final_wager':
    case 'final_question':
      return <FinalScreen view={view} connected={connected} />;
    case 'finished':
      return <FinishedScreen view={view} connected={connected} />;
  }
}
