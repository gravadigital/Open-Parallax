import React from 'react';
import { useT } from '../../../i18n';
import { currentDeadline } from '../../../domain/events';
import type { EventListItem } from '../../../types';

export interface EventDeadlineProps {
  event: Pick<
    EventListItem,
    'stage' | 'participation_estimated_end_date' | 'voting_estimated_end_date'
  >;
  /** `stacked` (fila): la etiqueta sobre la fecha; `inline` (tarjeta): en una línea. */
  layout?: 'stacked' | 'inline';
}

/** Cierre estimado de la etapa en curso (EXP-11); nada en Resultados ni sin cierre. */
const EventDeadline: React.FC<EventDeadlineProps> = ({ event, layout = 'stacked' }) => {
  const { t, fmt } = useT();
  const date = currentDeadline(event);
  if (!date) return null;
  const label = t(
    event.stage === 'voting' ? 'events.table.closesVoting' : 'events.table.closesParticipation'
  );
  return (
    <span className={`ev-deadline ev-deadline--${layout}`}>
      <span className="ev-deadline__label">{label}</span>{' '}
      <b className="ev-deadline__date">{fmt.dayMonth(date)}</b>
    </span>
  );
};

export default EventDeadline;
