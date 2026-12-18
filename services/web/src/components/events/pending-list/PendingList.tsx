import React from 'react';
import { Link } from 'react-router-dom';
import { useT } from '../../../i18n';
import type { PendingTask } from '../../../domain/events';
import './PendingList.css';

export interface PendingListProps {
  tasks: PendingTask[];
  /** Nombre accesible de la lista. */
  label: string;
}

/** Lo que el usuario tiene pendiente en sus eventos, una fila por tarea (EXP-05, EXP-12). */
const PendingList: React.FC<PendingListProps> = ({ tasks, label }) => {
  const { t, fmt } = useT();
  return (
    <ul className="ev-pending-list" aria-label={label}>
      {tasks.map((task) => {
        const { kind, event, deadline } = task;
        let detail: string | null = null;
        if (kind === 'results') {
          detail = t('events.pending.resultsPosition', {
            position: task.position ?? 0,
            total: task.total ?? 0,
          });
        } else if (deadline) {
          detail = t('events.pending.closes', { date: fmt.date(deadline) });
        }
        // Votar es la acción principal; subir el archivo y ver el ranking, secundarias.
        const variant = kind === 'vote' ? 'ui-button--primary' : 'ui-button--secondary';
        return (
          <li key={`${kind}-${event.id}`} className={`ev-pending-list__item ev-pending-list__item--${kind}`}>
            <span className="ev-pending-list__mark" aria-hidden="true" />
            <div className="ev-pending-list__body">
              <p className="ev-pending-list__title">{t(`events.pending.${kind}Title` as const)}</p>
              <p className="ev-pending-list__detail">
                {event.name}
                {detail && ` · ${detail}`}
              </p>
            </div>
            <Link to={`/events/${event.id}`} className={`ui-button ui-button--sm ${variant} ev-pending-list__action`}>
              {t(`events.pending.${kind}Action` as const)}
            </Link>
          </li>
        );
      })}
    </ul>
  );
};

export default PendingList;
