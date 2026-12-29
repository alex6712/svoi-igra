import { useEffect, useState } from 'react';
import { api } from '../api';
import { Modal } from '../components/Modal';
import type { PackFull } from '../types';

interface PackPreviewProps {
  token: string;
  packId: string;
  onClose: () => void;
}

/** Предпросмотр пакета: все темы, вопросы, ответы и «коты в мешке». */
export function PackPreview({ token, packId, onClose }: PackPreviewProps) {
  const [pack, setPack] = useState<PackFull | null>(null);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    let cancelled = false;
    api
      .getPack(token, packId)
      .then((loaded) => {
        if (!cancelled) {
          setPack(loaded);
        }
      })
      .catch((cause: unknown) => {
        if (!cancelled) {
          setError(cause instanceof Error ? cause.message : 'Не удалось загрузить пакет');
        }
      });
    return () => {
      cancelled = true;
    };
  }, [token, packId]);

  const about = pack
    ? [pack.author ? `Автор: ${pack.author}` : '', pack.description ?? ''].filter(Boolean).join(' · ')
    : '';

  return (
    <Modal title={pack ? `Пакет «${pack.title}»` : 'Пакет'} onClose={onClose} wide>
      {error && <div className="form-error">{error}</div>}
      {!pack && !error && <p className="muted">Загрузка…</p>}

      {pack && (
        <div className="preview">
          {about && <p className="preview__about">{about}</p>}

          {pack.themes.map((theme) => (
            <section key={theme.name} className="preview__theme">
              <h3>{theme.name}</h3>
              <ul>
                {theme.questions.map((question, index) => (
                  <li key={index}>
                    <span className="preview__value">{question.value}</span>
                    <div className="preview__content">
                      {question.type === 'cat_in_bag' && (
                        <span className="badge badge--cat">Кот в мешке</span>
                      )}
                      <div className="preview__question">{question.text}</div>
                      <div className="preview__answer">Ответ: {question.answer}</div>
                    </div>
                  </li>
                ))}
              </ul>
            </section>
          ))}

          {pack.final && (
            <section className="preview__theme preview__theme--final">
              <h3>Финал · {pack.final.theme}</h3>
              <div className="preview__question">{pack.final.text}</div>
              <div className="preview__answer">Ответ: {pack.final.answer}</div>
            </section>
          )}
        </div>
      )}
    </Modal>
  );
}
