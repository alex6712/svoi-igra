import { ConnectionBadge } from '../components/ConnectionBadge';

/** Заставка табло: игра ещё не начата или сброшена. */
export function IdleScreen({ connected }: { connected: boolean }) {
  return (
    <div className="screen screen--center idle-screen">
      <div className="title-logo">Своя игра</div>
      <p className="idle-hint">
        {connected
          ? 'Игра скоро начнётся — ведущий выбирает пакет вопросов и игроков'
          : 'Подключение к серверу…'}
      </p>
      <ConnectionBadge connected={connected} />
    </div>
  );
}
