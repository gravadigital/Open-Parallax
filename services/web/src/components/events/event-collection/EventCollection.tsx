import React from 'react';
import EventsTable from '../events-table/EventsTable';
import type { EventsTableProps } from '../events-table/EventsTable';
import EventCard from '../event-card/EventCard';
import type { EventListItem, MyEvent } from '../../../types';
import { useIsPhone } from '../../../hooks/useIsPhone';
import './EventCollection.css';

export type EventView = 'list' | 'grid';

export interface EventCollectionProps extends EventsTableProps {
  /** Lista (por defecto) o cuadrícula (EXP-11). */
  view?: EventView;
}

const isMyEvent = (row: EventListItem | MyEvent): row is MyEvent => 'role' in row;

/**
 * Un listado de eventos en lista o en cuadrícula. La fila y la tarjeta muestran lo mismo; las usan
 * Eventos (EXP-11) y Mis eventos (EXP-12). En un teléfono las dos vistas son la misma tarjeta, en
 * una columna.
 */
const EventCollection: React.FC<EventCollectionProps> = ({ view = 'list', ...table }) => {
  const phone = useIsPhone();
  if (table.loading || (view === 'list' && !phone)) return <EventsTable {...table} />;
  const rows = table.rows as Array<EventListItem | MyEvent>;
  return (
    <>
    <div className="ev-collection__grid">
      {rows.map((row) => (
        <EventCard
          key={row.id}
          event={row}
          userId={table.userId}
          myEvent={isMyEvent(row) ? row : table.myEventsById?.[row.id]}
          showMyStatus={table.variant === 'participant'}
        />
      ))}
    </div>
    {table.footer && <div className="ev-collection__footer">{table.footer}</div>}
    </>
  );
};

export default EventCollection;
