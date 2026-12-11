import React from 'react';
import { Button, DataTable, StatusPill } from '../../ui';
import type { DataTableColumn, StatusPillTone } from '../../ui';
import { CheckIcon } from '../../ui/icons/Icons';
import { voteCell } from '../../../domain/manage';
import type { VoteCell } from '../../../domain/manage';
import { useT } from '../../../i18n';
import type { TranslationKey } from '../../../i18n';
import type { Attachment, EventParticipant, EventStage } from '../../../types';
import './ParticipantsTable.css';

export interface ParticipantsTableProps {
  rows: EventParticipant[];
  caption: string;
  loading?: boolean;
  stage: EventStage;
  attachments: Attachment[];
  /** `participant_voting_status` de las estadísticas: quien no figura no participa. */
  votingStatus?: Record<string, boolean>;
  /** Las estadísticas fallaron: la columna Voto muestra "—". */
  voteUnavailable?: boolean;
  onDownload?: (attachment: Attachment) => void;
}

/** Celda vacía del DS (data-table: "—" para vacío). */
const EMPTY_CELL = '—';

const VOTE_PILL: Record<VoteCell, { tone: StatusPillTone; key: TranslationKey }> = {
  sent: { tone: 'success', key: 'manage.participants.voteSent' },
  pending: { tone: 'warning', key: 'manage.participants.votePending' },
  notParticipating: { tone: 'neutral', key: 'manage.participants.voteNotParticipating' },
};

/** The author's table: name with the email below it, file and, by stage, sign-up date or vote. */
const ParticipantsTable: React.FC<ParticipantsTableProps> = ({
  rows,
  caption,
  loading = false,
  stage,
  attachments,
  votingStatus,
  voteUnavailable = false,
  onDownload,
}) => {
  const { t, fmt } = useT();
  const byParticipant = new Map(attachments.map((a) => [a.participant_id, a]));

  const fileColumn: DataTableColumn<EventParticipant> = {
    key: 'file',
    header: t('manage.participants.file'),
    render: (row) => {
      const attachment = byParticipant.get(row.id);
      if (!attachment) {
        return (
          <StatusPill tone="warning" size="sm">
            {t('manage.participants.fileMissing')}
          </StatusPill>
        );
      }
      return (
        <Button
          variant="tertiary"
          size="sm"
          iconStart={<CheckIcon width={16} height={16} />}
          aria-label={t('manage.participants.download', { name: attachment.original_name })}
          title={attachment.original_name}
          onClick={() => onDownload?.(attachment)}
          className="ev-participants-table__file"
        >
          {attachment.original_name}
        </Button>
      );
    },
  };

  const voteColumn: DataTableColumn<EventParticipant> = {
    key: 'vote',
    header: t('manage.participants.vote'),
    render: (row) => {
      if (voteUnavailable) return <span>{EMPTY_CELL}</span>;
      const pill = VOTE_PILL[voteCell(row.id, votingStatus)];
      return (
        <StatusPill tone={pill.tone} size="sm">
          {t(pill.key)}
        </StatusPill>
      );
    },
  };

  // El email va debajo del nombre, no en su propia columna: con cuatro columnas la tabla no
  // entraba en la tarjeta de gestión y el nombre y el email quedaban de ~75 px.
  const nameColumn: DataTableColumn<EventParticipant> = {
    key: 'name',
    header: t('manage.participants.name'),
    render: (row) => {
      const at = row.email.indexOf('@');
      return (
        <span className="ev-participants-table__person">
          <span className="ev-participants-table__name">{row.name}</span>
          <span className="ev-participants-table__email">
            {/* Si no entra, corta después de la arroba y no en cualquier letra. */}
            {at < 0 ? row.email : <>{row.email.slice(0, at + 1)}<wbr />{row.email.slice(at + 1)}</>}
          </span>
        </span>
      );
    },
  };

  const registeredAtColumn: DataTableColumn<EventParticipant> = {
    key: 'registered_at',
    header: t('manage.participants.registeredAt'),
    // La fecha en que se inscribió en el evento, no la de alta de su cuenta (INS-04).
    render: (row) => <span>{fmt.date(row.registered_at.slice(0, 10))}</span>,
  };

  const columns = [nameColumn, fileColumn, stage === 'voting' ? voteColumn : registeredAtColumn];

  return (
    <div className="ev-participants-table">
      <DataTable
        columns={columns}
        rows={rows}
        rowKey={(row) => row.id}
        caption={caption}
        captionHidden
        loading={loading}
        skeletonRows={4}
      />
    </div>
  );
};

export default ParticipantsTable;
