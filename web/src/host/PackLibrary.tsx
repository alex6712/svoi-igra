import { useRef, useState, type ChangeEvent, type FormEvent } from 'react';
import { api } from '../api';
import { originLabel, plural } from '../format';
import { IconEye, IconRefresh, IconTrash, IconUpload } from '../icons';
import type { PackSummary } from '../types';
import { PackPreview } from './PackPreview';
import type { Notify } from './types';

interface PackLibraryProps {
  token: string;
  packs: PackSummary[];
  selectedId: string | null;
  onSelect: (id: string) => void;
  onPacksChange: (packs: PackSummary[]) => void;
  notify: Notify;
}

/**
 * Библиотека пакетов: выбор, предпросмотр, удаление и три способа импорта —
 * файл, ссылка и перечитывание папки packs на сервере.
 */
export function PackLibrary({
  token,
  packs,
  selectedId,
  onSelect,
  onPacksChange,
  notify,
}: PackLibraryProps) {
  const [working, setWorking] = useState(false);
  const [url, setUrl] = useState('');
  const [problems, setProblems] = useState<string[]>([]);
  const [previewId, setPreviewId] = useState<string | null>(null);
  const fileInput = useRef<HTMLInputElement>(null);

  // runOperation блокирует кнопки на время запроса и показывает ошибку тостом.
  const runOperation = async (operation: () => Promise<void>) => {
    setWorking(true);
    try {
      await operation();
    } catch (error) {
      notify(error instanceof Error ? error.message : 'Не удалось выполнить операцию', 'error');
    } finally {
      setWorking(false);
    }
  };

  const refreshList = async () => {
    onPacksChange(await api.listPacks());
  };

  const reloadFromFolder = () =>
    runOperation(async () => {
      const result = await api.reloadPacks(token);
      onPacksChange(result.packs);
      setProblems(result.problems);

      const changes = [
        result.added > 0 ? `добавлено ${result.added}` : '',
        result.updated > 0 ? `обновлено ${result.updated}` : '',
        result.removed > 0 ? `удалено ${result.removed}` : '',
      ]
        .filter(Boolean)
        .join(', ');
      if (result.problems.length > 0) {
        notify('Папка перечитана, но часть файлов пропущена — подробности под кнопками', 'error');
      } else {
        notify(changes ? `Папка packs перечитана: ${changes}` : 'Папка packs перечитана, изменений нет');
      }
    });

  const onFilePicked = (event: ChangeEvent<HTMLInputElement>) => {
    const file = event.target.files?.[0];
    event.target.value = ''; // позволяет выбрать тот же файл ещё раз
    if (!file) {
      return;
    }
    void runOperation(async () => {
      const imported = await api.importPackFile(token, file);
      await refreshList();
      onSelect(imported.id);
      setProblems([]);
      notify(`Пакет «${imported.title}» загружен из файла`);
    });
  };

  const importFromURL = (event: FormEvent) => {
    event.preventDefault();
    const value = url.trim();
    if (!value) {
      return;
    }
    void runOperation(async () => {
      const imported = await api.importPackURL(token, value);
      await refreshList();
      onSelect(imported.id);
      setUrl('');
      setProblems([]);
      notify(`Пакет «${imported.title}» загружен по ссылке`);
    });
  };

  const removePack = (pack: PackSummary) => {
    const fromFolder = pack.origin?.startsWith('file:') ?? false;
    const question = fromFolder
      ? `Пакет «${pack.title}» взят из папки packs. Удалить его из библиотеки? При следующей синхронизации он вернётся, если файл останется на месте.`
      : `Удалить пакет «${pack.title}» из библиотеки?`;
    if (!window.confirm(question)) {
      return;
    }
    void runOperation(async () => {
      await api.deletePack(token, pack.id);
      await refreshList();
      notify(`Пакет «${pack.title}» удалён из библиотеки`);
    });
  };

  return (
    <div className="pack-library">
      <div className="pack-toolbar">
        <button
          type="button"
          className="btn btn--secondary btn--sm"
          disabled={working}
          onClick={() => void reloadFromFolder()}
          title="Перечитать JSON-файлы из папки packs рядом с сервером"
        >
          <IconRefresh /> Перечитать папку packs
        </button>
        <button
          type="button"
          className="btn btn--secondary btn--sm"
          disabled={working}
          onClick={() => fileInput.current?.click()}
        >
          <IconUpload /> Загрузить файл
        </button>
        <input
          ref={fileInput}
          type="file"
          accept=".json,application/json"
          hidden
          onChange={onFilePicked}
        />
        <form className="pack-url" onSubmit={importFromURL}>
          <input
            className="input input--sm"
            value={url}
            onChange={(event) => setUrl(event.target.value)}
            placeholder="https://…/pack.json"
            aria-label="Ссылка на JSON-пакет"
            spellCheck={false}
          />
          <button
            type="submit"
            className="btn btn--secondary btn--sm"
            disabled={working || !url.trim()}
          >
            Загрузить по ссылке
          </button>
        </form>
      </div>

      {problems.length > 0 && (
        <div className="form-error form-error--list" role="alert">
          <strong>Пропущенные файлы:</strong>
          <ul>
            {problems.map((problem, index) => (
              <li key={index}>{problem}</li>
            ))}
          </ul>
        </div>
      )}

      <ul className="pack-list">
        {packs.length === 0 && (
          <li className="pack-empty">
            Пакетов пока нет. Положите JSON-файлы в папку <code>packs</code> рядом с сервером и
            нажмите «Перечитать папку packs» или загрузите файл кнопкой выше.
          </li>
        )}

        {packs.map((pack) => {
          const selected = pack.id === selectedId;
          const source = originLabel(pack.origin);
          return (
            <li key={pack.id} className={`pack-card ${selected ? 'pack-card--selected' : ''}`}>
              <button
                type="button"
                className="pack-card__main"
                onClick={() => onSelect(pack.id)}
                aria-pressed={selected}
              >
                <span className="pack-card__radio" aria-hidden="true" />
                <span className="pack-card__body">
                  <span className="pack-card__title">{pack.title}</span>
                  <span className="pack-card__meta">
                    {pack.author ? `${pack.author} · ` : ''}
                    {pack.themeCount} {plural(pack.themeCount, 'тема', 'темы', 'тем')} ·{' '}
                    {pack.questionCount} {plural(pack.questionCount, 'вопрос', 'вопроса', 'вопросов')}
                  </span>
                  <span className="pack-card__badges">
                    {pack.hasFinal && <span className="badge badge--final">Финал</span>}
                    {pack.catInBagCount > 0 && (
                      <span className="badge badge--cat">Кот в мешке × {pack.catInBagCount}</span>
                    )}
                    {source && <span className="badge badge--muted">{source}</span>}
                  </span>
                </span>
              </button>
              <div className="pack-card__actions">
                <button
                  type="button"
                  className="icon-btn"
                  title="Посмотреть вопросы и ответы"
                  aria-label={`Посмотреть пакет «${pack.title}»`}
                  onClick={() => setPreviewId(pack.id)}
                >
                  <IconEye size={18} />
                </button>
                <button
                  type="button"
                  className="icon-btn icon-btn--danger"
                  title="Удалить пакет из библиотеки"
                  aria-label={`Удалить пакет «${pack.title}»`}
                  disabled={working}
                  onClick={() => removePack(pack)}
                >
                  <IconTrash size={18} />
                </button>
              </div>
            </li>
          );
        })}
      </ul>

      {previewId && (
        <PackPreview token={token} packId={previewId} onClose={() => setPreviewId(null)} />
      )}
    </div>
  );
}
