import React from 'react';
import EventCard from '../event-card/EventCard';
import { useT } from '../../../i18n';
import type { CategoryId } from '../../../domain/categories';
import type { EventListItem, EventVisibility } from '../../../types';
import './EventPreview.css';

interface EventPreviewProps {
  name: string;
  organizer: string;
  capacity: number;
  category: CategoryId;
  visibility: EventVisibility;
  /** Se muestra cuando el organizador está vacío (nombre del usuario en sesión). */
  fallbackOrganizer: string;
}

/**
 * Cómo se verá el evento en el listado de Eventos cuando abra la inscripción: la misma tarjeta del
 * listado (EXP-11), sin inscritos ni cierre todavía. Decorativa: no recibe foco.
 */
const EventPreview: React.FC<EventPreviewProps> = ({
  name,
  organizer,
  capacity,
  category,
  visibility,
  fallbackOrganizer,
}) => {
  const { t } = useT();
  const trimmedName = name.trim();
  const event: EventListItem = {
    id: 'preview',
    name: trimmedName || t('createEvent.preview.namePlaceholder'),
    description: '',
    stage: 'participation',
    author_id: '',
    organizer: organizer.trim() || fallbackOrganizer,
    category,
    max_participants: capacity,
    participants_count: 0,
    participant_ids: [],
    participation_estimated_end_date: null,
    voting_estimated_end_date: null,
    is_paused: false,
    is_cancelled: false,
    created_at: '',
    visibility,
  };

  return (
    <div className="ev-event-preview" aria-hidden="true">
      <EventCard event={event} userId={null} preview namePlaceholder={!trimmedName} />
    </div>
  );
};

export default EventPreview;
