import React from 'react';
import { Link } from 'react-router-dom';
import StatusPill from '../../ui/status-pill/StatusPill';
import CategoryIcon from '../category-icon/CategoryIcon';
import EventStagePill from '../event-stage-pill/EventStagePill';
import EventCapacity from '../events-table/EventCapacity';
import EventDeadline from '../events-table/EventDeadline';
import { useT } from '../../../i18n';
import { useCategoryNames } from '../../../hooks/useCategoryNames';
import { categoryColorVars } from '../../../domain/categories';
import { currentDeadline, myStatusLabel, rowAction } from '../../../domain/events';
import { isPrivateEvent } from '../../../domain/invitations';
import type { EventListItem, MyEvent } from '../../../types';
import './EventCard.css';

export interface EventCardProps {
  event: EventListItem | MyEvent;
  userId: string | null;
  /** El ítem de «mis eventos» con el mismo id, para resolver la acción (EXP-06). */
  myEvent?: MyEvent;
  /** Suma el estado del participante junto a la etapa (EXP-12). */
  showMyStatus?: boolean;
  /** Vista previa decorativa (asistente de creación): la acción no es un enlace y nada recibe foco. */
  preview?: boolean;
  /** El nombre es un texto de ejemplo, en el color de los placeholders. */
  namePlaceholder?: boolean;
}

/** Tarjeta de un evento en la vista de cuadrícula (EXP-11): los mismos datos que la fila. */
const EventCard: React.FC<EventCardProps> = ({
  event,
  userId,
  myEvent,
  showMyStatus,
  preview = false,
  namePlaceholder = false,
}) => {
  const { t } = useT();
  const categoryNames = useCategoryNames();
  const action = rowAction({ event, userId, myEvent });
  const label = t(`events.actions.${action.kind}` as const);
  const status = showMyStatus && myEvent ? myStatusLabel(myEvent) : null;

  return (
    <article className={`ev-card${preview ? ' ev-card--preview' : ''}`} aria-label={preview ? undefined : event.name}>
      <div className="ev-card__head">
        <CategoryIcon category={event.category} />
        <div className="ev-card__title">
          <h3 className={`ev-card__name${namePlaceholder ? ' ev-card__name--placeholder' : ''}`}>{event.name}</h3>
          {event.organizer && <p className="ev-card__org">{event.organizer}</p>}
        </div>
      </div>
      <div className="ev-card__meta">
        <span className="ev-card__pills">
          <EventStagePill event={event} />
          {isPrivateEvent(event) && (
            <StatusPill tone="neutral" size="sm">
              {t('events.private')}
            </StatusPill>
          )}
          {status && <span className="ev-card__status">{t(status.key, status.params)}</span>}
        </span>
        <span className="ev-card__category" style={{ color: categoryColorVars(event.category).fg }}>
          {categoryNames[event.category]}
        </span>
      </div>
      <div className="ev-card__bottom">
        <EventCapacity event={event} layout="labelled" />
        {/* La vista previa todavía no tiene cierre: sin fecha, sin esa fila. */}
        {!(preview && !currentDeadline(event)) && (
          <div className="ev-card__foot">
            <EventDeadline event={event} layout="inline" />
          </div>
        )}
        {preview ? (
          <span className={`ui-button ui-button--sm ui-button--${action.variant} ev-card__action`}>{label}</span>
        ) : (
          <Link
            to={action.to}
            className={`ui-button ui-button--sm ui-button--${action.variant} ev-card__action`}
            aria-label={t('events.actions.accessibleName', { action: label, name: event.name })}
          >
            {label}
          </Link>
        )}
      </div>
    </article>
  );
};

export default EventCard;
