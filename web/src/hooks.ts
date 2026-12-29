import { useEffect, useState } from 'react';
import { eventsUrl } from './api';
import type { GameView } from './types';

export interface GameStream {
  view: GameView | null;
  connected: boolean;
}

/**
 * useGameStream подписывается на поток состояний по SSE.
 * initialView нужен пульту ведущего: он уже получил состояние при проверке токена,
 * а табло ждёт первое событие, которое сервер шлёт сразу после подключения.
 */
export function useGameStream(token?: string, initialView: GameView | null = null): GameStream {
  const [view, setView] = useState<GameView | null>(initialView);
  const [connected, setConnected] = useState(false);

  useEffect(() => {
    const source = new EventSource(eventsUrl(token));

    source.addEventListener('state', (event) => {
      try {
        setView(JSON.parse((event as MessageEvent<string>).data) as GameView);
      } catch {
        // Повреждённое событие пропускаем: актуальное состояние придёт со следующим.
      }
    });
    source.onopen = () => setConnected(true);
    source.onerror = () => setConnected(false);

    return () => {
      source.close();
      setConnected(false);
    };
  }, [token]);

  return { view, connected };
}
