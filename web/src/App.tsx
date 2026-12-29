import { BoardApp } from './board/BoardApp';
import { HostApp } from './host/HostApp';
import { PlayApp } from './play/PlayApp';

/**
 * Маршрутизация без библиотеки: /host — пульт ведущего,
 * /play — кнопка игрока на телефоне, всё остальное (/) — табло для телевизора.
 */
export function App() {
  const path = window.location.pathname;
  if (path === '/host' || path.startsWith('/host/')) {
    return <HostApp />;
  }
  if (path === '/play' || path.startsWith('/play/')) {
    return <PlayApp />;
  }
  return <BoardApp />;
}
