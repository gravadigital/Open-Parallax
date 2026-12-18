import React from 'react';
import { useT } from '../../../i18n';
import { stagePill } from '../../../domain/events';
import type { EventListItem } from '../../../types';
import './EventStagePill.css';

export interface EventStagePillProps {
  event: Pick<EventListItem, 'stage' | 'is_paused' | 'is_cancelled'>;
}

/** Etiqueta de la etapa en los listados de eventos (EXP-11), con el punto de la propuesta visual. */
const EventStagePill: React.FC<EventStagePillProps> = ({ event }) => {
  const { t } = useT();
  const pill = stagePill(event);
  const state = event.is_cancelled
    ? 'cancelled'
    : event.is_paused
      ? 'paused'
      : event.stage;
  return (
    <span className={`ev-stage-pill ev-stage-pill--${state}`}>
      <i className="ev-stage-pill__dot" aria-hidden="true" />
      {t(pill.key)}
    </span>
  );
};

export default EventStagePill;
