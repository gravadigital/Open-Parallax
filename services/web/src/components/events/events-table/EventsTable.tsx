import React from 'react';
import { useNavigate } from 'react-router-dom';
import DataTable from '../../ui/data-table/DataTable';
import type { DataTableColumn } from '../../ui/data-table/DataTable';
import StatusPill from '../../ui/status-pill/StatusPill';
import CategoryIcon from '../category-icon/CategoryIcon';
import EventStagePill from '../event-stage-pill/EventStagePill';
import { useT } from '../../../i18n';
import { useCategoryNames } from '../../../hooks/useCategoryNames';
import { categoryColorVars } from '../../../domain/categories';
import { myStatusLabel, rowAction } from '../../../domain/events';
import { isPrivateEvent } from '../../../domain/invitations';
import type { EventListItem, MyEvent } from '../../../types';
import EventCapacity from './EventCapacity';
import EventDeadline from './EventDeadline';
import './EventsTable.css';

type Row = EventListItem | MyEvent;

export interface EventsTableProps {
  /** `participant` suma el estado del participante bajo la etapa (EXP-12). */
  variant: 'public' | 'organizer' | 'participant';
  caption: string;
  captionHidden?: boolean;
  rows: EventListItem[] | MyEvent[];
  userId: string | null;
  /** Solo `public`: el ítem de `scope=all` con el mismo id, para resolver la acción. */
  myEventsById?: Record<string, MyEvent>;
  loading?: boolean;
  skeletonRows?: number;
  /** Una última fila de la tarjeta, fuera de la tabla (p. ej. «+ Crear un evento nuevo»). */
  footer?: React.ReactNode;
}

const isMyEvent = (row: Row): row is MyEvent => 'role' in row;

/**
 * La fila de los listados de eventos (EXP-11): la misma en Eventos y en Mis eventos (EXP-12).
 * En un teléfono cada fila es una tarjeta.
 */
const EventsTable: React.FC<EventsTableProps> = ({
  variant,
  caption,
  captionHidden,
  rows,
  userId,
  myEventsById,
  loading,
  skeletonRows,
  footer,
}) => {
  const { t } = useT();
  const navigate = useNavigate();
  const categoryNames = useCategoryNames();

  const eventCell = (row: Row): React.ReactNode => (
    <div className="ev-events-table__event">
      <CategoryIcon category={row.category} size="sm" />
      <div className="ev-events-table__text">
        <span className="ev-events-table__name">{row.name}</span>
        {isPrivateEvent(row) && (
          <span className="ev-events-table__private">
            <StatusPill tone="neutral" size="sm">
              {t('events.private')}
            </StatusPill>
          </span>
        )}
        <span className="ev-events-table__meta">
          {row.organizer && <span className="ev-events-table__org">{row.organizer} · </span>}
          <span
            className="ev-events-table__category"
            style={{ color: categoryColorVars(row.category).fg }}
          >
            {categoryNames[row.category]}
          </span>
        </span>
      </div>
    </div>
  );

  const stageCell = (row: Row): React.ReactNode => {
    const status = variant === 'participant' && isMyEvent(row) ? myStatusLabel(row) : null;
    return (
      <div className="ev-events-table__stage">
        <EventStagePill event={row} />
        {status && (
          <span className="ev-events-table__status">{t(status.key, status.params)}</span>
        )}
      </div>
    );
  };

  const columns: DataTableColumn<Row>[] = [
    { key: 'event', header: t('events.table.event'), render: eventCell },
    { key: 'stage', header: t('events.table.stage'), render: stageCell },
    {
      key: 'participants',
      header: t('events.table.participants'),
      render: (row) => <EventCapacity event={row} />,
    },
    {
      key: 'date',
      header: t('events.table.date'),
      render: (row) => <EventDeadline event={row} />,
    },
  ];

  return (
    <div className="ev-events-table">
      <DataTable<Row>
        caption={caption}
        captionHidden={captionHidden}
        columns={columns}
        rows={rows as Row[]}
        rowKey={(row) => row.id}
        actionHeader={t('events.table.action')}
        loading={loading}
        skeletonRows={skeletonRows}
        rowAction={(row) => {
          const myEvent = isMyEvent(row) ? row : myEventsById?.[row.id];
          const action = rowAction({ event: row, userId, myEvent });
          const label = t(`events.actions.${action.kind}` as const);
          return {
            label,
            accessibleLabel: t('events.actions.accessibleName', { action: label, name: row.name }),
            variant: action.variant,
            onClick: () => navigate(action.to),
          };
        }}
      />
      {footer && <div className="ev-events-table__footer">{footer}</div>}
    </div>
  );
};

export default EventsTable;
