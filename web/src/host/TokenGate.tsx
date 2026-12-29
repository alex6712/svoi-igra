import { useState, type FormEvent } from 'react';

interface TokenGateProps {
  onLogin: (token: string) => void | Promise<void>;
  busy: boolean;
  error: string | null;
}

/** Экран входа: просит токен ведущего, пока пульт не авторизован. */
export function TokenGate({ onLogin, busy, error }: TokenGateProps) {
  const [value, setValue] = useState('');

  const submit = (event: FormEvent) => {
    event.preventDefault();
    void onLogin(value);
  };

  return (
    <div className="gate">
      <form className="gate-card" onSubmit={submit}>
        <div className="gate-mark" aria-hidden="true">
          СИ
        </div>
        <h1 className="gate-title">Пульт ведущего</h1>
        <p className="gate-hint">
          Введите токен, который сервер напечатал при запуске. Табло для телевизора открывается
          по адресу <code>/board</code> и токен не требует.
        </p>

        <label className="field">
          <span className="field__label">Токен ведущего</span>
          <input
            className="input"
            autoFocus
            value={value}
            onChange={(event) => setValue(event.target.value)}
            placeholder="например, 3f9a1c…"
            spellCheck={false}
            autoComplete="off"
          />
        </label>

        {error && (
          <div className="form-error" role="alert">
            {error}
          </div>
        )}

        <button type="submit" className="btn btn--primary btn--block btn--lg" disabled={busy}>
          {busy ? 'Проверяем…' : 'Войти'}
        </button>
      </form>
    </div>
  );
}
