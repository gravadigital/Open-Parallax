import React from 'react';
import { Card } from '../../ui';
import { useT } from '../../../i18n';
import type { Attachment, EventParticipant, ProposalConflicts } from '../../../types';
import './ConflictsSummary.css';

export interface ConflictsSummaryProps {
  total: number;
  byProposal: ProposalConflicts[];
  /** Las propuestas del evento y los inscritos, para nombrar cada propuesta y su autor. */
  proposals: Attachment[];
  participants: EventParticipant[];
}

/**
 * Los conflictos de interés declarados durante la votación, para el autor del evento (VOT-17): el
 * total y, por propuesta, cuántos y con qué motivo. Nunca quién los declaró (DEC-52).
 */
const ConflictsSummary: React.FC<ConflictsSummaryProps> = ({ total, byProposal, proposals, participants }) => {
  const { t } = useT();
  const proposalById = new Map(proposals.map((p) => [p.id, p]));
  const nameById = new Map(participants.map((p) => [p.id, p.name]));

  return (
    <Card padding="compact" className="vt-cfs-card" title={t('manage.conflicts.title')} headingLevel={2}>
      <p className="vt-cfs-total">{t('manage.conflicts.count', { count: total })}</p>
      {total === 0 ? (
        <p className="vt-cfs-help">{t('manage.conflicts.none')}</p>
      ) : (
        <>
          <ul className="vt-cfs-list" aria-label={t('manage.conflicts.listLabel')}>
            {byProposal.map((row) => {
              const proposal = proposalById.get(row.attachment_id);
              const author = proposal ? nameById.get(proposal.participant_id) : undefined;
              return (
                <li key={row.attachment_id} className="vt-cfs-row">
                  <span className="vt-cfs-row__name">
                    {proposal && author
                      ? t('manage.conflicts.proposal', { name: proposal.original_name, author })
                      : proposal?.original_name ?? t('manage.conflicts.unknownProposal')}
                  </span>
                  <span className="vt-cfs-row__count">{t('manage.conflicts.rowCount', { count: row.count })}</span>
                  <span className="vt-cfs-row__reasons">
                    {t('manage.conflicts.reasons', { institutional: row.institutional, personal: row.personal })}
                  </span>
                </li>
              );
            })}
          </ul>
          <p className="vt-cfs-help">{t('manage.conflicts.help')}</p>
        </>
      )}
    </Card>
  );
};

export default ConflictsSummary;
