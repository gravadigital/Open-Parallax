import React from 'react';
import { Button, Callout, Dialog } from '../../ui';
import { useT } from '../../../i18n';
import type { TranslationKey } from '../../../i18n';
import type { ConflictReason } from '../../../types';
import './ConflictDialog.css';

export interface ConflictDialogProps {
  open: boolean;
  /** «Propuesta N» de la propuesta del conflicto. */
  proposal: string;
  /** Conflictos que le quedan, contando este. */
  remaining: number;
  busy: boolean;
  error: TranslationKey | null;
  onConfirm: (reason: ConflictReason) => void;
  onClose: () => void;
}

const REASONS: ConflictReason[] = ['institutional', 'personal'];

/**
 * Declarar un conflicto de interés con una propuesta asignada (VOT-18): explica que se reemplaza
 * y que no se puede deshacer, pide el motivo y dice cuántos conflictos le quedan.
 */
const ConflictDialog: React.FC<ConflictDialogProps> = ({ open, proposal, remaining, busy, error, onConfirm, onClose }) => {
  const { t } = useT();
  const [reason, setReason] = React.useState<ConflictReason | null>(null);
  const name = React.useId();
  const textId = React.useId();
  const cancelRef = React.useRef<HTMLButtonElement>(null);

  React.useEffect(() => {
    if (open) setReason(null);
  }, [open, proposal]);

  return (
    <Dialog
      open={open}
      onClose={onClose}
      title={t('eventDetail.conflict.title', { proposal })}
      busy={busy}
      closeLabel={t('eventDetail.conflict.close')}
      describedBy={textId}
      initialFocusRef={cancelRef}
      actions={
        <>
          <Button ref={cancelRef} variant="secondary" disabled={busy} onClick={onClose}>
            {t('eventDetail.conflict.cancel')}
          </Button>
          <Button loading={busy} disabled={reason === null} onClick={() => reason && onConfirm(reason)}>
            {t('eventDetail.conflict.confirm')}
          </Button>
        </>
      }
    >
      <p id={textId} className="vt-cfd-text">
        {t('eventDetail.conflict.text')}
      </p>
      <fieldset className="vt-cfd-reasons" disabled={busy}>
        <legend className="vt-cfd-legend">{t('eventDetail.conflict.reasonLegend')}</legend>
        {REASONS.map((option) => (
          <label key={option} className="vt-cfd-option">
            <input
              type="radio"
              name={name}
              value={option}
              checked={reason === option}
              onChange={() => setReason(option)}
            />
            <span className="vt-cfd-option__copy">
              <span className="vt-cfd-option__title">{t(`eventDetail.conflict.${option}`)}</span>
              <span className="vt-cfd-option__help">{t(`eventDetail.conflict.${option}Help`)}</span>
            </span>
          </label>
        ))}
      </fieldset>
      <p className="vt-cfd-remaining">{t('eventDetail.conflict.remaining', { count: remaining })}</p>
      {error && <Callout tone="error">{t(error)}</Callout>}
    </Dialog>
  );
};

export default ConflictDialog;
