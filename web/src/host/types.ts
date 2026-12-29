import type { ActionPayload } from '../types';

export type ToastKind = 'ok' | 'error';

/** Показать всплывающее уведомление в углу пульта. */
export type Notify = (text: string, kind?: ToastKind) => void;

/**
 * Отправить действие ведущему. Возвращает true при успехе;
 * ошибку сервера функция показывает тостом сама.
 */
export type RunAction = (action: ActionPayload) => Promise<boolean>;
