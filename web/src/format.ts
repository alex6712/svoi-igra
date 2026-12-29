import type { FinalVerdict, GameView, Player } from './types';

/** formatScore(1200) → «1 200», formatScore(-50) → «−50». */
export function formatScore(value: number): string {
  const sign = value < 0 ? '−' : '';
  const digits = Math.abs(value)
    .toString()
    .replace(/\B(?=(\d{3})+(?!\d))/g, '\u00A0');
  return sign + digits;
}

/** formatDelta(200) → «+200», formatDelta(-200) → «−200», formatDelta(0) → «0». */
export function formatDelta(delta: number): string {
  const sign = delta > 0 ? '+' : delta < 0 ? '−' : '';
  return sign + formatScore(Math.abs(delta));
}

export function playerName(view: GameView, playerId?: string): string {
  if (!playerId) {
    return '';
  }
  return view.players?.find((player) => player.id === playerId)?.name ?? playerId;
}

/** Русское склонение: plural(3, 'вопрос', 'вопроса', 'вопросов') → «вопроса». */
export function plural(count: number, one: string, few: string, many: string): string {
  const mod10 = count % 10;
  const mod100 = count % 100;
  if (mod10 === 1 && mod100 !== 11) {
    return one;
  }
  if (mod10 >= 2 && mod10 <= 4 && (mod100 < 12 || mod100 > 14)) {
    return few;
  }
  return many;
}

export function verdictLabel(verdict: FinalVerdict): string {
  switch (verdict) {
    case 'correct':
      return 'Верно';
    case 'wrong':
      return 'Неверно';
    case 'skipped':
      return 'Не отвечал';
  }
}

/** Победители — все игроки с максимальным счётом (ничья возможна). */
export function winners(view: GameView): Player[] {
  const players = view.players ?? [];
  if (players.length === 0) {
    return [];
  }
  const best = Math.max(...players.map((player) => player.score));
  return players.filter((player) => player.score === best);
}

/** Подпись источника пакета для карточки в библиотеке. */
export function originLabel(origin?: string): string | null {
  if (!origin) {
    return null;
  }
  if (origin.startsWith('file:')) {
    return `папка packs · ${origin.slice('file:'.length)}`;
  }
  if (origin.startsWith('url:')) {
    return 'по ссылке';
  }
  return origin;
}
