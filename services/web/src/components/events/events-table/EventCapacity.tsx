import React from 'react';
import ProgressBar from '../../ui/progress-bar/ProgressBar';
import { useT } from '../../../i18n';
import type { EventListItem } from '../../../types';

export interface EventCapacityProps {
  event: Pick<EventListItem, 'participants_count' | 'max_participants' | 'stage'>;
  /** `stacked` (fila): la cifra sobre la barra; `labelled` (tarjeta): «Participantes» a la izquierda. */
  layout?: 'stacked' | 'labelled';
}

/** Participantes del evento con su barra de cupo (EXP-11). */
const EventCapacity: React.FC<EventCapacityProps> = ({ event, layout = 'stacked' }) => {
  const { t } = useT();
  const count = event.participants_count;
  const max = event.max_participants;
  const figure =
    max === null ? (
      <span className="ev-capacity__figure">{t('events.table.registered', { count })}</span>
    ) : (
      <span className="ev-capacity__figure">
        <b className="ev-capacity__count">{count}</b>
        <span className="ev-capacity__max"> / {max}</span>
      </span>
    );
  return (
    <div className={`ev-capacity ev-capacity--${layout}`}>
      {layout === 'labelled' ? (
        <div className="ev-capacity__row">
          <span className="ev-capacity__label">{t('events.list.participants')}</span>
          {figure}
        </div>
      ) : (
        <>
          {/* En el teléfono la fila es una tarjeta sin cabeceras: la etiqueta va con la cifra. */}
          <span className="ev-capacity__label ev-capacity__label--phone" aria-hidden="true">
            {t('events.list.participants')}
          </span>
          {figure}
        </>
      )}
      {max !== null && (
        <div className={`ev-capacity__bar${event.stage === 'results' ? ' ev-capacity__bar--done' : ''}`}>
          <ProgressBar
            size="sm"
            value={count}
            max={max}
            valueText={t('events.table.capacityText', { count, max })}
          />
        </div>
      )}
    </div>
  );
};

export default EventCapacity;
