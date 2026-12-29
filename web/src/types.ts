// Типы повторяют JSON-структуры Go-сервера (internal/game/view.go и internal/server/packs.go).

export type Phase =
  | 'idle'
  | 'board'
  | 'question'
  | 'cat_in_bag'
  | 'result'
  | 'final_wager'
  | 'final_question'
  | 'finished';

export type QuestionType = 'normal' | 'cat_in_bag';
export type FinalVerdict = 'correct' | 'wrong' | 'skipped';

export interface Player {
  id: string;
  name: string;
  score: number;
}

export interface PackInfo {
  title: string;
  author?: string;
  description?: string;
}

export interface CellView {
  cell: number;
  value: number;
  closed: boolean;
}

export interface ThemeView {
  name: string;
  questions: CellView[];
}

export interface QuestionView {
  cell: number;
  theme: string;
  value: number;
  text?: string;
  type: QuestionType;
  stake: number;
  responder?: string;
  /** Идентификаторы нажавших кнопку в порядке нажатия; первый — победитель. */
  buzzes?: string[];
  /** Правильный ответ приходит только в состоянии для ведущего. */
  answer?: string;
  minStake?: number;
  maxStake?: number;
}

export interface ResultView {
  cell: number;
  theme: string;
  text: string;
  answer: string;
  playerId?: string;
  stake: number;
  delta: number;
  catInBag?: boolean;
}

export interface FinalResultView {
  verdict: FinalVerdict;
  delta: number;
}

export interface FinalView {
  theme: string;
  question?: string;
  answer?: string;
  answerRevealed: boolean;
  wagers?: Record<string, number>;
  results?: Record<string, FinalResultView>;
}

export interface GameView {
  phase: Phase;
  pack?: PackInfo;
  players?: Player[];
  themes?: ThemeView[];
  currentQuestion?: QuestionView;
  result?: ResultView;
  final?: FinalView;
  finalAvailable?: boolean;
  canUndo?: boolean;
}

export interface PackSummary {
  id: string;
  title: string;
  author?: string;
  description?: string;
  themeCount: number;
  questionCount: number;
  catInBagCount: number;
  hasFinal: boolean;
  origin?: string;
  createdAt: string;
  updatedAt: string;
}

export interface PackQuestion {
  value: number;
  type?: QuestionType;
  text: string;
  answer: string;
}

export interface PackTheme {
  name: string;
  questions: PackQuestion[];
}

export interface PackFinal {
  theme: string;
  text: string;
  answer: string;
}

export interface PackFull {
  id: string;
  origin?: string;
  title: string;
  author?: string;
  description?: string;
  themes: PackTheme[];
  final?: PackFinal;
}

export interface ReloadResponse {
  packs: PackSummary[];
  added: number;
  updated: number;
  removed: number;
  unchanged: number;
  problems: string[];
}

/** Действие ведущего: POST /api/game/actions. */
export type ActionPayload =
  | { type: 'start_game'; packId: string; players: string[] }
  | { type: 'reset_game' }
  | { type: 'undo' }
  | { type: 'open_question'; cell: number }
  | { type: 'assign_cat'; playerId: string; stake: number }
  | { type: 'award_answer'; playerId: string }
  | { type: 'judge_cat'; correct: boolean }
  | { type: 'reset_buzzes' }
  | { type: 'no_answer' }
  | { type: 'next_question' }
  | { type: 'start_final' }
  | { type: 'set_final_wagers'; wagers: Record<string, number> }
  | { type: 'reveal_final_question' }
  | { type: 'reveal_final_answer' }
  | { type: 'judge_final'; playerId: string; verdict: FinalVerdict }
  | { type: 'finish_game' }
  | { type: 'adjust_score'; playerId: string; delta: number };
