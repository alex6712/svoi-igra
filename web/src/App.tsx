import { BoardApp } from './board/BoardApp';
import { HostApp } from './host/HostApp';

/**
 * Маршрутизация без библиотеки: /host — пульт ведущего,
 * всё остальное (/) — табло для телевизора.
 */
export function App() {
  const isHost = window.location.pathname === '/host' || window.location.pathname.startsWith('/host/');
  return isHost ? <HostApp /> : <BoardApp />;
}
