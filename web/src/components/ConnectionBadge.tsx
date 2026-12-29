/** Плашка поверх табло, если связь с сервером потеряна. При связи ничего не рисует. */
export function ConnectionBadge({ connected }: { connected: boolean }) {
  if (connected) {
    return null;
  }
  return (
    <div className="connection-badge" role="status">
      Нет связи с сервером… Переподключаемся
    </div>
  );
}
