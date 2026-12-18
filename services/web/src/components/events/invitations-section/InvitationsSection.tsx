import React from 'react';
import { Button, Callout, Dialog, StatusPill, TextField } from '../../ui';
import { LinkIcon } from '../../ui/icons/Icons';
import { copyText } from '../../ui/clipboard';
import { ApiError, getErrorCode } from '../../../config/api';
import { COPY_FEEDBACK_MS } from '../../../domain/eventDetail';
import { canEditInvitations, invitationLink, newInvitees, parseEmailList } from '../../../domain/invitations';
import { scopedMessageKeyForError, useT } from '../../../i18n';
import type { Params, TranslationKey } from '../../../i18n';
import { InvitationService } from '../../../services/api';
import type { EventStage, Invitation, InvitationList } from '../../../types';
import '../../ui/visually-hidden.css';
import './InvitationsSection.css';

export interface InvitationsSectionProps {
  eventId: string;
  stage: EventStage;
  isCancelled?: boolean;
  /** The current invitation code: the api gives it only to the author and the admins. */
  invitationCode?: string;
  onCodeRegenerated: (code: string) => void;
  /** The api answered that the list can no longer change: the management reloads the event. */
  onStageChanged: () => void;
}

type ListState = { status: 'loading' } | { status: 'error' } | { status: 'ready'; list: InvitationList };

interface Message {
  key: TranslationKey;
  params?: Params;
}

// Codes of the invitees list with their own message; any other uses the section's.
const LIST_ERROR_CODES = ['INVITATION_NOT_FOUND', 'INVALID_INVITATION_STAGE', 'EVENT_NOT_PRIVATE'] as const;

/**
 * «Invitaciones» of a private event in its management (EVE-19): the invitation link to copy and
 * regenerate, and the invitees list, editable in Creación and Participación.
 */
const InvitationsSection: React.FC<InvitationsSectionProps> = ({
  eventId,
  stage,
  isCancelled,
  invitationCode,
  onCodeRegenerated,
  onStageChanged,
}) => {
  const { t, fmt } = useT();
  const editable = canEditInvitations({ stage, is_cancelled: isCancelled });

  const [state, setState] = React.useState<ListState>({ status: 'loading' });
  const [attempt, setAttempt] = React.useState(0);
  const [text, setText] = React.useState('');
  const [formError, setFormError] = React.useState<Message | null>(null);
  const [adding, setAdding] = React.useState(false);
  const [removing, setRemoving] = React.useState<string | null>(null);
  const [listError, setListError] = React.useState<TranslationKey | null>(null);
  const [notice, setNotice] = React.useState<Message | null>(null);
  const [copied, setCopied] = React.useState(false);
  const [copyFailed, setCopyFailed] = React.useState(false);
  const [confirmOpen, setConfirmOpen] = React.useState(false);
  const [regenerating, setRegenerating] = React.useState(false);
  const [regenerateError, setRegenerateError] = React.useState(false);

  const linkRef = React.useRef<HTMLInputElement | HTMLTextAreaElement>(null);
  const emailsRef = React.useRef<HTMLInputElement | HTMLTextAreaElement>(null);
  const cancelRef = React.useRef<HTMLButtonElement>(null);
  const copyTimer = React.useRef<number | undefined>(undefined);

  React.useEffect(
    () => () => {
      if (copyTimer.current !== undefined) window.clearTimeout(copyTimer.current);
    },
    []
  );

  React.useEffect(() => {
    let cancelled = false;
    setState({ status: 'loading' });
    InvitationService.list(eventId)
      .then((list) => {
        if (!cancelled) setState({ status: 'ready', list });
      })
      .catch(() => {
        if (!cancelled) setState({ status: 'error' });
      });
    return () => {
      cancelled = true;
    };
  }, [eventId, attempt]);

  const link = invitationCode ? invitationLink(window.location.origin, eventId, invitationCode) : null;

  const handleCopy = async (): Promise<void> => {
    if (!link) return;
    if (copyTimer.current !== undefined) window.clearTimeout(copyTimer.current);
    if (await copyText(link)) {
      setCopyFailed(false);
      setCopied(true);
      copyTimer.current = window.setTimeout(() => setCopied(false), COPY_FEEDBACK_MS);
    } else {
      setCopied(false);
      setCopyFailed(true);
      linkRef.current?.focus();
      linkRef.current?.select();
    }
  };

  const openConfirm = (): void => {
    setRegenerateError(false);
    setConfirmOpen(true);
  };

  const handleRegenerate = async (): Promise<void> => {
    if (regenerating) return;
    setRegenerating(true);
    setRegenerateError(false);
    try {
      const code = await InvitationService.regenerateCode(eventId);
      setConfirmOpen(false);
      setCopied(false);
      setCopyFailed(false);
      setNotice({ key: 'manage.invitations.regenerated' });
      onCodeRegenerated(code);
    } catch {
      setRegenerateError(true);
    } finally {
      setRegenerating(false);
    }
  };

  /** Errors of adding or removing: the limit carries its numbers; a closed stage reloads the event. */
  const updateError = (err: unknown): Message => {
    const code = getErrorCode(err);
    if (code === 'INVITATION_LIMIT_EXCEEDED' && err instanceof ApiError) {
      const max = Number(err.details.max);
      const count = Number(err.details.current_count);
      if (Number.isFinite(max) && Number.isFinite(count)) {
        return { key: 'manage.invitations.validation.limit', params: { max: fmt.number(max), count: fmt.number(count) } };
      }
    }
    if (code === 'INVALID_INVITATION_STAGE') onStageChanged();
    return {
      key: scopedMessageKeyForError(
        err,
        [...LIST_ERROR_CODES, 'INVITATION_LIMIT_EXCEEDED'],
        'manage.invitations.errors.update'
      ),
    };
  };

  const handleAdd = async (e: React.FormEvent<HTMLFormElement>): Promise<void> => {
    e.preventDefault();
    if (adding || state.status !== 'ready') return;
    setNotice(null);
    setListError(null);
    const { emails, invalid } = parseEmailList(text);
    if (invalid.length > 0) {
      setFormError({ key: 'manage.invitations.validation.invalid', params: { list: invalid.join(', ') } });
      emailsRef.current?.focus();
      return;
    }
    if (emails.length === 0) {
      setFormError({ key: 'manage.invitations.validation.empty' });
      emailsRef.current?.focus();
      return;
    }
    const current = state.list.invitations;
    const fresh = newInvitees(emails, current);
    if (current.length + fresh.length > state.list.max) {
      setFormError({
        key: 'manage.invitations.validation.limit',
        params: { max: fmt.number(state.list.max), count: fmt.number(current.length) },
      });
      emailsRef.current?.focus();
      return;
    }
    setFormError(null);
    setAdding(true);
    try {
      const list = await InvitationService.add(eventId, emails);
      setState({ status: 'ready', list });
      setText('');
      setNotice(
        fresh.length > 0
          ? { key: 'manage.invitations.added', params: { count: fresh.length } }
          : { key: 'manage.invitations.alreadyListed' }
      );
    } catch (err) {
      setFormError(updateError(err));
    } finally {
      setAdding(false);
    }
  };

  const handleRemove = async (invitation: Invitation): Promise<void> => {
    if (removing) return;
    setNotice(null);
    setListError(null);
    setRemoving(invitation.id);
    try {
      const list = await InvitationService.remove(eventId, invitation.id);
      setState({ status: 'ready', list });
      setNotice({ key: 'manage.invitations.removed', params: { email: invitation.email } });
    } catch (err) {
      const message = updateError(err);
      setListError(message.key);
      // Someone else already took it out: the list shown is no longer the api's.
      if (getErrorCode(err) === 'INVITATION_NOT_FOUND') setAttempt((n) => n + 1);
    } finally {
      setRemoving(null);
    }
  };

  const listContent = ((): React.ReactNode => {
    if (state.status === 'loading') {
      return (
        <p role="status" className="ev-invitations__muted">
          {t('manage.invitations.loading')}
        </p>
      );
    }
    if (state.status === 'error') {
      return (
        <Callout tone="error" action={{ label: t('common.retry'), onClick: () => setAttempt((n) => n + 1) }}>
          {t('manage.invitations.errors.load')}
        </Callout>
      );
    }
    const { invitations } = state.list;
    if (invitations.length === 0) {
      return <p className="ev-invitations__muted">{t('manage.invitations.empty')}</p>;
    }
    return (
      <ul className="ev-invitations__list" aria-label={t('manage.invitations.listLabel')}>
        {invitations.map((invitation) => (
          <li key={invitation.id} className="ev-invitations__row">
            <span className="ev-invitations__email">{invitation.email}</span>
            <span className="ev-invitations__row-end">
              <StatusPill tone={invitation.notified ? 'success' : 'neutral'} size="sm">
                {t(invitation.notified ? 'manage.invitations.notified' : 'manage.invitations.pending')}
              </StatusPill>
              {editable && (
                <Button
                  variant="tertiary"
                  size="sm"
                  aria-label={t('manage.invitations.removeAccessible', { email: invitation.email })}
                  loading={removing === invitation.id}
                  disabled={removing !== null && removing !== invitation.id}
                  onClick={() => void handleRemove(invitation)}
                >
                  {t('manage.invitations.remove')}
                </Button>
              )}
            </span>
          </li>
        ))}
      </ul>
    );
  })();

  return (
    <section className="ev-invitations" aria-labelledby="ev-invitations-title">
      <h2 id="ev-invitations-title" className="ev-invitations__title">
        {t('manage.invitations.title')}
      </h2>
      <p className="ev-invitations__intro">{t('manage.invitations.intro')}</p>

      {link && (
        <div className="ev-invitations__link">
          <div className="ev-invitations__field">
            <TextField
              ref={linkRef}
              variant="multiline"
              label={t('manage.invitations.linkLabel')}
              value={link}
              onChange={() => undefined}
              readOnly
            />
          </div>
          <div className="ev-invitations__link-actions">
            <Button variant="primary" iconStart={<LinkIcon />} onClick={() => void handleCopy()}>
              {copied ? t('manage.invitations.copied') : t('manage.invitations.copy')}
            </Button>
            <Button variant="secondary" onClick={openConfirm}>
              {t('manage.invitations.regenerate')}
            </Button>
          </div>
        </div>
      )}

      <div role="status" aria-live="polite" className="ev-invitations__status">
        {copied && <span className="ui-visually-hidden">{t('manage.invitations.copied')}</span>}
        {copyFailed && <Callout tone="warning">{t('manage.invitations.copyFailed')}</Callout>}
        {notice && <Callout tone="success">{t(notice.key, notice.params)}</Callout>}
      </div>

      <div className="ev-invitations__list-header">
        <h3 className="ev-invitations__subtitle">{t('manage.invitations.listTitle')}</h3>
        {state.status === 'ready' && (
          <span
            className="ev-invitations__count"
            aria-label={t('manage.invitations.countA11y', {
              count: fmt.number(state.list.invitations.length),
              max: fmt.number(state.list.max),
            })}
          >
            {t('manage.invitations.count', {
              count: fmt.number(state.list.invitations.length),
              max: fmt.number(state.list.max),
            })}
          </span>
        )}
      </div>

      {editable ? (
        <form className="ev-invitations__form" onSubmit={(e) => void handleAdd(e)} noValidate>
          <TextField
            ref={emailsRef}
            variant="multiline"
            name="emails"
            label={t('manage.invitations.addLabel')}
            help={t('manage.invitations.addHelp')}
            error={formError ? t(formError.key, formError.params) : undefined}
            value={text}
            disabled={adding}
            onChange={(e) => {
              setText(e.target.value);
              setFormError(null);
            }}
          />
          <div className="ev-invitations__form-actions">
            <Button
              type="submit"
              variant="secondary"
              loading={adding}
              loadingLabel={t('manage.invitations.adding')}
              disabled={state.status !== 'ready'}
            >
              {t('manage.invitations.add')}
            </Button>
          </div>
        </form>
      ) : (
        <p className="ev-invitations__muted">{t('manage.invitations.readonly')}</p>
      )}

      {listError && <Callout tone="error">{t(listError)}</Callout>}
      {listContent}

      <Dialog
        open={confirmOpen}
        onClose={() => setConfirmOpen(false)}
        variant="alert"
        size="sm"
        title={t('manage.invitations.regenerateDialog.title')}
        busy={regenerating}
        closeLabel={t('manage.invitations.regenerateDialog.close')}
        describedBy="ev-invitations-regenerate-text"
        initialFocusRef={cancelRef}
        actions={
          <>
            <Button ref={cancelRef} variant="secondary" disabled={regenerating} onClick={() => setConfirmOpen(false)}>
              {t('manage.invitations.regenerateDialog.cancel')}
            </Button>
            <Button loading={regenerating} onClick={() => void handleRegenerate()}>
              {t('manage.invitations.regenerateDialog.confirm')}
            </Button>
          </>
        }
      >
        <p id="ev-invitations-regenerate-text" className="ev-invitations__dialog-text">
          {t('manage.invitations.regenerateDialog.text')}
        </p>
        {regenerateError && <Callout tone="error">{t('manage.invitations.regenerateError')}</Callout>}
      </Dialog>
    </section>
  );
};

export default InvitationsSection;
