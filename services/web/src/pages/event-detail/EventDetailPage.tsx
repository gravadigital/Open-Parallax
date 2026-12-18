import React from 'react';
import { Link, Navigate, useNavigate, useParams } from 'react-router-dom';
import { Button, Callout, Card, FileDropzone, StatusPill, TextField } from '../../components/ui';
import { ShareIcon } from '../../components/ui/icons/Icons';
import EventHero from '../../components/events/event-hero/EventHero';
import StageTimeline from '../../components/events/stage-timeline/StageTimeline';
import NextStepCard from '../../components/events/next-step-card/NextStepCard';
import ProgressChecklist from '../../components/events/progress-checklist/ProgressChecklist';
import ShareDialog from '../../components/events/share-dialog/ShareDialog';
import EventResults from '../../components/voting/event-results/EventResults';
import SortableRankList from '../../components/voting/sortable-rank-list/SortableRankList';
import ConflictDialog from '../../components/voting/conflict-dialog/ConflictDialog';
import Countdown from '../../components/events/countdown/Countdown';
import NotFoundPage from '../not-found/NotFoundPage';
import EmailVerificationCallout from '../../components/auth/email-verification-callout/EmailVerificationCallout';
import { useAuth } from '../../context/AuthContext';
import { ApiError, getErrorCode } from '../../config/api';
import {
  COMMENT_MAX,
  SUCCESS_NOTICE_MS,
  capacityOf,
  detailPill,
  isRegistered,
  nextStepState,
  progressSteps,
} from '../../domain/eventDetail';
import type { AssignmentStatus, NextStepState } from '../../domain/eventDetail';
import { currentDeadline, endOfDay } from '../../domain';
import type { FileRejection } from '../../domain/files';
import { loginPathFor } from '../../domain/redirect';
import { isPrivateEvent } from '../../domain/invitations';
import { storeInvitationCode, useInvitationCode } from '../../hooks/useInvitationCode';
import { STAGE_ORDER, stageNameKey } from '../../domain/stages';
import { scopedMessageKeyForError, useT } from '../../i18n';
import { useRankingVote } from './useRankingVote';
import type { TranslationKey } from '../../i18n';
import {
  AttachmentService,
  DistributedVotingService,
  EventService,
  VoteDraftService,
} from '../../services/api';
import type { VoteDraftResponse } from '../../services/api';
import type {
  AnonymousAssignment,
  AssignedAttachment,
  Attachment,
  ConflictReason,
  Event,
  EventStage,
  VotingResults,
} from '../../types';
import '../../components/ui/visually-hidden.css';
import './EventDetailPage.css';

const REGISTER_ERROR_CODES = [
  'MAX_PARTICIPANTS_REACHED',
  'EVENT_PAUSED',
  'INVALID_REGISTRATION_STAGE',
  'ALREADY_REGISTERED',
  'NOT_INVITED',
] as const;

const UPLOAD_ERROR_CODES = [
  'FILE_TOO_LARGE',
  'INVALID_FILE_TYPE',
  'EVENT_PAUSED',
  'INVALID_EVENT_STAGE',
  'DUPLICATE_ATTACHMENT',
  'DESCRIPTION_TOO_LONG',
] as const;

const NOT_FOUND_CODES = ['EVENT_NOT_FOUND', 'INVALID_EVENT_ID', 'MISSING_EVENT_ID'];

// Errores de declarar un conflicto de interés con su propio mensaje (VOT-E23 a VOT-E26).
const CONFLICT_ERROR_CODES = [
  'CONFLICT_LIMIT_REACHED',
  'RANKING_ALREADY_SUBMITTED',
  'ATTACHMENT_NOT_ASSIGNED',
  'CONFLICT_NOT_ALLOWED',
] as const;

// Tras estos errores la asignación de la pantalla ya no es la de la api: se recarga.
const CONFLICT_RELOAD_CODES = ['RANKING_ALREADY_SUBMITTED', 'ATTACHMENT_NOT_ASSIGNED', 'NO_ASSIGNMENT'];

type ConflictNotice = { kind: 'replaced'; proposal: string } | { kind: 'removed'; count: number };

const REJECTION_KEYS: Record<FileRejection, TranslationKey> = {
  too_large: 'eventDetail.upload.tooLarge',
  invalid_type: 'eventDetail.upload.invalidType',
  name_too_long: 'eventDetail.upload.nameTooLong',
  multiple: 'eventDetail.upload.multiple',
};

type LoadStatus = 'loading' | 'ready' | 'notFound' | 'error';

const EventDetailPage: React.FC = () => {
  const { t, locale, fmt } = useT();
  const { eventId } = useParams<{ eventId: string }>();
  const { user, loading: authLoading, joinEvent } = useAuth();
  const navigate = useNavigate();
  const userId = user?.id ?? null;

  // The code of the invitation link (`#invite=…`, or the one kept in this tab for the event) goes
  // with the page's requests to the api (EXP-09, INS-02).
  const invitationCode = useInvitationCode(eventId);


  const [loadStatus, setLoadStatus] = React.useState<LoadStatus>('loading');
  const [event, setEvent] = React.useState<Event | null>(null);
  const [myAttachment, setMyAttachment] = React.useState<Attachment | null>(null);
  const [assignment, setAssignment] = React.useState<AnonymousAssignment | null | undefined>(undefined);
  const [draft, setDraft] = React.useState<VoteDraftResponse | null>(null);
  const [assignmentFailed, setAssignmentFailed] = React.useState(false);
  const [results, setResults] = React.useState<VotingResults | null>(null);
  const [openEvents, setOpenEvents] = React.useState(0);
  const [shareOpen, setShareOpen] = React.useState(false);

  // Acciones del bloque "Tu próximo paso".
  const [registering, setRegistering] = React.useState(false);
  const [sending, setSending] = React.useState(false);
  const [selectedFile, setSelectedFile] = React.useState<File | null>(null);
  const [comment, setComment] = React.useState('');
  const [replacing, setReplacing] = React.useState(false);
  const [fileError, setFileError] = React.useState<TranslationKey | null>(null);
  const [actionError, setActionError] = React.useState<TranslationKey | null>(null);
  const [notice, setNotice] = React.useState(false);
  // INS-10: la api rechazó la inscripción porque la cuenta no verificó su email.
  const [needsVerification, setNeedsVerification] = React.useState(false);

  const requestRef = React.useRef(0);
  const noticeTimer = React.useRef<number | undefined>(undefined);

  const clearNotice = React.useCallback((): void => {
    if (noticeTimer.current !== undefined) {
      window.clearTimeout(noticeTimer.current);
      noticeTimer.current = undefined;
    }
    setNotice(false);
  }, []);

  React.useEffect(
    () => () => {
      if (noticeTimer.current !== undefined) window.clearTimeout(noticeTimer.current);
    },
    []
  );

  // ---------- Carga ----------
  const loadAll = React.useCallback(
    async (silent: boolean): Promise<void> => {
      if (!eventId) {
        setLoadStatus('notFound');
        return;
      }
      const request = ++requestRef.current;
      if (!silent) setLoadStatus('loading');
      try {
        const loaded = await EventService.getEventById(eventId, invitationCode);
        if (request !== requestRef.current) return;
        // Un evento en Creación no existe para quien no es su autor (el autor ya fue redirigido).
        if (!loaded || (loaded.stage === 'creation' && loaded.creator_id !== userId)) {
          setLoadStatus('notFound');
          return;
        }

        let attachment: Attachment | null = null;
        let nextAssignment: AnonymousAssignment | null | undefined;
        let nextDraft: VoteDraftResponse | null = null;
        let failedAssignment = false;
        const mine = userId !== null && loaded.creator_id !== userId && isRegistered(loaded, userId);
        if (mine && !loaded.is_cancelled) {
          if (loaded.stage === 'participation') {
            const attachments = await AttachmentService.getEventAttachments(loaded.id);
            attachment = attachments.find((a) => a.participant_id === userId) ?? null;
          } else if (loaded.stage === 'voting' || loaded.stage === 'results') {
            try {
              nextAssignment = await DistributedVotingService.getParticipantAssignment(loaded.id, userId!);
            } catch {
              // En resultados la asignación es un extra: su falla no bloquea ni se muestra.
              failedAssignment = loaded.stage === 'voting';
            }
            if (nextAssignment && (loaded.stage === 'voting' || nextAssignment.is_completed)) {
              try {
                nextDraft = (await VoteDraftService.getDraft(loaded.id, userId!)) ?? null;
              } catch {
                nextDraft = null; // el borrador es opcional: no bloquea la pantalla
              }
            }
          }
        }
        if (request !== requestRef.current) return;
        setEvent(loaded);
        setMyAttachment(attachment);
        setAssignment(nextAssignment);
        setDraft(nextDraft);
        setAssignmentFailed(failedAssignment);
        setLoadStatus('ready');
      } catch (err) {
        if (request !== requestRef.current) return;
        const notFound =
          (err instanceof ApiError && err.status === 404) ||
          NOT_FOUND_CODES.includes(getErrorCode(err) ?? '');
        setLoadStatus(notFound ? 'notFound' : 'error');
      }
    },
    [eventId, userId, invitationCode]
  );

  React.useEffect(() => {
    if (authLoading) return;
    setResults(null);
    setSelectedFile(null);
    setComment('');
    setReplacing(false);
    setFileError(null);
    setActionError(null);
    loadAll(false);
    return () => {
      requestRef.current += 1;
    };
  }, [authLoading, loadAll]);

  const isResultsStage = event?.stage === 'results';
  React.useEffect(() => {
    if (!isResultsStage) return;
    let cancelled = false;
    EventService.listEvents({ stage: 'participation', limit: 1 })
      .then((page) => {
        if (!cancelled) setOpenEvents(page.stageCounts.participation);
      })
      .catch(() => {
        if (!cancelled) setOpenEvents(0);
      });
    return () => {
      cancelled = true;
    };
  }, [isResultsStage]);

  // ---------- Ranking (S-017) ----------
  const rankingSource = React.useMemo(
    () => (assignment ? { assignment, draft } : null),
    [assignment, draft]
  );
  const ranking = useRankingVote({
    eventId: event?.id,
    userId,
    source: rankingSource,
    onVotingClosed: () => {
      void loadAll(true);
    },
  });

  const handleOpenFile = async (attachment: AssignedAttachment, number: number): Promise<void> => {
    ranking.setError(null);
    // La pestaña se abre en el click (sincrónico) para que el navegador no la bloquee.
    const target = window.open('', '_blank');
    try {
      await AttachmentService.openAssignedAttachment(attachment.id, number, attachment.mime_type, target ?? null);
    } catch {
      ranking.setError('eventDetail.errors.openFile');
    }
  };

  // ---------- Conflicto de interés (VOT-15, VOT-18) ----------
  const [conflictTarget, setConflictTarget] = React.useState<{ attachment: AssignedAttachment; number: number } | null>(
    null
  );
  const [conflictBusy, setConflictBusy] = React.useState(false);
  const [conflictError, setConflictError] = React.useState<TranslationKey | null>(null);
  const [conflictNotice, setConflictNotice] = React.useState<ConflictNotice | null>(null);
  const conflictsRemaining =
    assignment && assignment.conflict_limit !== undefined
      ? Math.max(assignment.conflict_limit - (assignment.conflicts_declared ?? 0), 0)
      : null;

  const openConflict = (attachment: AssignedAttachment, number: number): void => {
    setConflictError(null);
    setConflictNotice(null);
    setConflictTarget({ attachment, number });
  };

  const handleDeclareConflict = async (reason: ConflictReason): Promise<void> => {
    if (!event || !userId || !conflictTarget || conflictBusy) return;
    setConflictBusy(true);
    setConflictError(null);
    try {
      const result = await DistributedVotingService.declareConflict(
        event.id,
        userId,
        conflictTarget.attachment.id,
        reason
      );
      setConflictTarget(null);
      setConflictNotice(
        result.replaced
          ? { kind: 'replaced', proposal: t('ranking.proposal', { number: conflictTarget.number }) }
          : { kind: 'removed', count: result.assignment.attachments.length }
      );
      // La api ya cambió la asignación y el borrador: se vuelven a leer los dos.
      await loadAll(true);
    } catch (err) {
      const code = getErrorCode(err) ?? '';
      if (code === 'INVALID_EVENT_STAGE') {
        setConflictError('eventDetail.conflict.errors.closed');
        void loadAll(true);
      } else {
        setConflictError(scopedMessageKeyForError(err, CONFLICT_ERROR_CODES, 'eventDetail.conflict.errors.generic'));
        if (CONFLICT_RELOAD_CODES.includes(code)) void loadAll(true);
      }
    } finally {
      setConflictBusy(false);
    }
  };

  // ---------- Acciones ----------
  const handleRegister = async (): Promise<void> => {
    if (!event) return;
    if (!user) {
      // `next` never carries the code: it stays in this tab's storage (already kept by
      // `useInvitationCode`) and the page sends it again on its return (INS-02).
      if (invitationCode) storeInvitationCode(event.id, invitationCode);
      navigate(loginPathFor(`/events/${event.id}`));
      return;
    }
    clearNotice();
    setActionError(null);
    setNeedsVerification(false);
    setRegistering(true);
    try {
      await EventService.registerForEvent(event.id, invitationCode);
      joinEvent(event.id);
      await loadAll(true);
    } catch (err) {
      const code = getErrorCode(err);
      if (code === 'EMAIL_NOT_VERIFIED') {
        setNeedsVerification(true);
        return;
      }
      if (code === 'EVENT_NOT_FOUND') {
        // The invitation link was regenerated meanwhile: the event no longer exists for this account.
        setLoadStatus('notFound');
        return;
      }
      setActionError(scopedMessageKeyForError(err, REGISTER_ERROR_CODES, 'eventDetail.errors.register'));
      if (code === 'ALREADY_REGISTERED' || code === 'MAX_PARTICIPANTS_REACHED') {
        await loadAll(true);
      }
    } finally {
      setRegistering(false);
    }
  };

  const handleSelect = (file: File): void => {
    setSelectedFile(file);
    setFileError(null);
    setActionError(null);
  };

  const handleReject = (reason: FileRejection): void => {
    setFileError(REJECTION_KEYS[reason]);
  };

  const handleClear = (): void => {
    setSelectedFile(null);
    setFileError(null);
  };

  const handleReplace = (): void => {
    setReplacing(true);
    setComment(myAttachment?.description ?? '');
    setActionError(null);
    clearNotice();
  };

  const handleSend = async (): Promise<void> => {
    if (!event || !user || !selectedFile || sending) return;
    clearNotice();
    setActionError(null);
    setSending(true);
    let deletedPrevious = false;
    try {
      // La api admite una sola propuesta por participante: reemplazar es borrar y volver a subir.
      if (myAttachment) {
        try {
          await AttachmentService.deleteAttachment(myAttachment.id);
          deletedPrevious = true;
        } catch (err) {
          setActionError(scopedMessageKeyForError(err, [], 'eventDetail.errors.replace'));
          return;
        }
      }
      const uploaded = await AttachmentService.uploadAttachment(
        event.id,
        user.id,
        selectedFile,
        comment.trim()
      );
      setMyAttachment(uploaded);
      setSelectedFile(null);
      setComment('');
      setReplacing(false);
      setNotice(true);
      noticeTimer.current = window.setTimeout(() => {
        noticeTimer.current = undefined;
        setNotice(false);
      }, SUCCESS_NOTICE_MS);
    } catch (err) {
      if (deletedPrevious) {
        // Sin propuesta vigente: se vuelve a "Sube tu propuesta" con lo elegido conservado.
        setMyAttachment(null);
        setReplacing(false);
      }
      setActionError(scopedMessageKeyForError(err, UPLOAD_ERROR_CODES, 'eventDetail.errors.upload'));
      if (getErrorCode(err) === 'DUPLICATE_ATTACHMENT') {
        // The participant already has a proposal (e.g. uploaded from another tab): show it instead of the form.
        setSelectedFile(null);
        setComment('');
        setReplacing(false);
        await loadAll(true);
      }
    } finally {
      setSending(false);
    }
  };

  // ---------- Render ----------
  if (loadStatus === 'loading') {
    return (
      <div className="edp-page">
        <p role="status" className="ui-visually-hidden">
          {t('eventDetail.loading')}
        </p>
        <div className="edp-skeleton edp-skeleton--hero" aria-hidden="true" />
        <div className="edp-container">
          <div className="edp-skeleton edp-skeleton--block" aria-hidden="true" />
          <div className="edp-skeleton edp-skeleton--block" aria-hidden="true" />
        </div>
      </div>
    );
  }

  if (loadStatus === 'notFound') {
    // Without a session the event may be private: it offers to sign in and come back here (EXP-10).
    // `next` is the common link: the invitation code, if any, stays stored in this tab.
    const loginPath = !userId && eventId ? loginPathFor(`/events/${eventId}`) : undefined;
    return <NotFoundPage loginPath={loginPath} />;
  }

  if (loadStatus === 'error' || !event) {
    return (
      <div className="edp-page">
        <div className="edp-container edp-load-error">
          <Callout tone="error" action={{ label: t('common.retry'), onClick: () => loadAll(false) }}>
            {t('eventDetail.loadError')}
          </Callout>
          <Link to="/events" className="edp-load-error__link">
            {t('eventDetail.goToEvents')}
          </Link>
        </div>
      </div>
    );
  }

  if (userId && event.creator_id === userId) {
    return <Navigate to={`/events/${event.id}/manage`} replace />;
  }

  const isPrivate = isPrivateEvent(event);
  // In a private event only its author and the admins share it, with the invitation link (EXP-09).
  const canShare = !isPrivate || Boolean(event.invitation_code);

  const assignmentStatus: AssignmentStatus =
    assignment === undefined ? null : assignment === null ? 'none' : ranking.completed ? 'completed' : 'pending';
  const state: NextStepState = nextStepState(event, userId, myAttachment, assignmentStatus);
  const pill = detailPill(state, event);
  const deadline = currentDeadline({
    stage: event.stage,
    participation_estimated_end_date: event.participation_estimated_end_date ?? null,
    voting_estimated_end_date: event.voting_estimated_end_date ?? null,
  });
  const deadlineText = deadline ? fmt.date(deadline) : null;
  const participantCount = event.participant_ids?.length ?? 0;
  const capacity = capacityOf(event);
  const meta = [
    t('eventDetail.meta', { organizer: event.organizer ?? '', count: participantCount, max: capacity }),
    isResultsStage && results ? t('eventDetail.metaFinished', { date: fmt.date(results.calculated_at.slice(0, 10)) }) : null,
  ]
    .filter(Boolean)
    .join(' · ');

  const stageLabels = Object.fromEntries(
    STAGE_ORDER.map((s) => [s, t(stageNameKey(s))])
  ) as Record<EventStage, string>;
  const subtitles = Object.fromEntries(
    STAGE_ORDER.map((s) => [
      s,
      s === event.stage && deadlineText
        ? t('eventDetail.timeline.closes', { date: deadlineText })
        : t(`eventDetail.timeline.${s}` as TranslationKey),
    ])
  ) as Record<EventStage, string>;

  const steps = progressSteps(state, event);
  const hasAside =
    state === 'vote' || state === 'rankingSent' || Boolean(steps) || (isResultsStage && openEvents > 0);

  const uploadText = (kind: 'upload' | 'submitted'): string =>
    deadlineText
      ? t(`eventDetail.nextStep.${kind}.text` as TranslationKey, { date: deadlineText })
      : t(`eventDetail.nextStep.${kind}.textNoDate` as TranslationKey);

  const fileZone = (): React.ReactNode => (
    <>
      <FileDropzone
        key={myAttachment?.id ?? 'none'}
        file={selectedFile}
        submitted={
          myAttachment
            ? {
                name: myAttachment.original_name,
                size: myAttachment.file_size,
                date: myAttachment.uploaded_at.slice(0, 10),
              }
            : undefined
        }
        error={fileError ? t(fileError) : undefined}
        uploading={sending}
        locale={locale}
        labels={{
          prompt: t('eventDetail.upload.prompt'),
          promptAction: t('eventDetail.upload.promptAction'),
          formats: t('eventDetail.upload.formats'),
          ready: t('eventDetail.upload.ready'),
          change: t('eventDetail.upload.change'),
          changeAccessible: t('eventDetail.upload.changeAccessible', { name: '{name}' }),
          submittedOn: t('eventDetail.upload.submittedOn', { date: '{date}' }),
          replace: t('eventDetail.upload.replace'),
        }}
        onSelect={handleSelect}
        onReject={handleReject}
        onClear={handleClear}
        onReplace={handleReplace}
      />
      {selectedFile && (
        <TextField
          variant="multiline"
          label={t('eventDetail.comment.label')}
          optional
          optionalLabel={t('eventDetail.comment.optional')}
          help={t('eventDetail.comment.help')}
          maxLength={COMMENT_MAX}
          name="comment"
          value={comment}
          disabled={sending}
          onChange={(e) => setComment(e.target.value)}
        />
      )}
      {(state === 'upload' || replacing) && (
        <div className="edp-submit">
          <Button
            size="lg"
            disabled={!selectedFile}
            loading={sending}
            loadingLabel={t('eventDetail.submitting')}
            onClick={handleSend}
          >
            {myAttachment ? t('eventDetail.submitReplace') : t('eventDetail.submit')}
          </Button>
          <p className="edp-submit__help">
            {selectedFile ? t('eventDetail.submitHelpReady') : t('eventDetail.submitHelpEmpty')}
          </p>
        </div>
      )}
    </>
  );

  const feedback = (
    <>
      <div role="status" aria-live="polite">
        {notice && <Callout tone="success">{t('eventDetail.received')}</Callout>}
      </div>
      {actionError && <Callout tone="error">{t(actionError)}</Callout>}
    </>
  );

  const nextStep = (): React.ReactNode => {
    const common = { eyebrow: t('eventDetail.nextStep.eyebrow') };
    switch (state) {
      case 'default':
        return (
          <NextStepCard
            {...common}
            title={t('eventDetail.nextStep.default.title')}
            description={t('eventDetail.nextStep.default.text')}
            primaryAction={{
              label: t('eventDetail.register'),
              onClick: handleRegister,
              loading: registering,
              loadingLabel: t('eventDetail.registering'),
            }}
          >
            <ul className="edp-requirements" aria-label={t('eventDetail.requirements.label')}>
              <li>{t('eventDetail.requirements.formats')}</li>
              <li>{t('eventDetail.requirements.size')}</li>
              {deadlineText && <li>{t('eventDetail.requirements.closes', { date: deadlineText })}</li>}
            </ul>
            {needsVerification && user && (
              <EmailVerificationCallout email={user.email} message="auth.emailVerification.required" />
            )}
            {feedback}
          </NextStepCard>
        );
      case 'upload':
      case 'submitted':
        return (
          <NextStepCard
            {...common}
            title={t(`eventDetail.nextStep.${state}.title` as TranslationKey)}
            description={uploadText(state)}
          >
            {fileZone()}
            {feedback}
          </NextStepCard>
        );
      case 'paused':
      case 'full':
      case 'noProposalInVoting':
        return (
          <NextStepCard {...common} title={t(`eventDetail.nextStep.${state}.title` as TranslationKey)}>
            <Callout tone="warning">{t(`eventDetail.nextStep.${state}.text` as TranslationKey)}</Callout>
            {feedback}
          </NextStepCard>
        );
      case 'vote':
      case 'rankingSent':
        return (
          <NextStepCard
            {...common}
            title={
              assignment
                ? t(`eventDetail.nextStep.${state}.title` as TranslationKey, {
                    count: assignment.attachments.length,
                  })
                : t('eventDetail.pill.vote')
            }
            description={assignment ? t(`eventDetail.nextStep.${state}.text` as TranslationKey) : undefined}
            primaryVariant={state === 'rankingSent' ? 'secondary' : 'primary'}
            primaryAction={
              assignment && user
                ? {
                    label: t(state === 'rankingSent' ? 'eventDetail.ranking.resubmit' : 'eventDetail.ranking.submit'),
                    onClick: ranking.submit,
                    disabled: state === 'rankingSent' && !ranking.canResubmit,
                    loading: ranking.submitting,
                    loadingLabel: t('eventDetail.ranking.submitting'),
                  }
                : undefined
            }
          >
            {assignmentFailed && (
              <Callout tone="error" action={{ label: t('common.retry'), onClick: () => loadAll(true) }}>
                {t('eventDetail.errors.assignment')}
              </Callout>
            )}
            {assignment && user && (
              <>
                <SortableRankList
                  mode="editable"
                  attachments={assignment.attachments}
                  order={ranking.order}
                  disabled={ranking.submitting || conflictBusy}
                  onChange={ranking.change}
                  onOpenFile={handleOpenFile}
                  onDeclareConflict={
                    state === 'vote' && conflictsRemaining !== null && conflictsRemaining > 0 ? openConflict : undefined
                  }
                />
                <p className="edp-ranking__help">{t('eventDetail.ranking.help')}</p>
                {state === 'vote' && conflictsRemaining === 0 && (
                  <p className="edp-ranking__help">{t('eventDetail.conflict.limitReached')}</p>
                )}
                {!conflictTarget && conflictError && <Callout tone="error">{t(conflictError)}</Callout>}
                <div role="status" aria-live="polite">
                  {ranking.draftSaved && <p className="edp-ranking__saved">{t('eventDetail.ranking.draftSaved')}</p>}
                  {ranking.received && <Callout tone="success">{t('eventDetail.rankingReceived')}</Callout>}
                  {conflictNotice && (
                    <Callout tone="success">
                      {conflictNotice.kind === 'replaced'
                        ? t('eventDetail.conflict.replaced', { proposal: conflictNotice.proposal })
                        : t('eventDetail.conflict.removed', { count: conflictNotice.count })}
                    </Callout>
                  )}
                </div>
                {ranking.error && <Callout tone="error">{t(ranking.error)}</Callout>}
              </>
            )}
          </NextStepCard>
        );
      case 'votingNotRegistered':
      case 'cancelled':
        return (
          <NextStepCard
            {...common}
            title={t(`eventDetail.nextStep.${state}.title` as TranslationKey)}
            description={t(`eventDetail.nextStep.${state}.text` as TranslationKey)}
          />
        );
      case 'results':
        return (
          <>
            {assignment && ranking.completed && (
              <section className="edp-ranking-readonly">
                <h3 className="edp-ranking-readonly__title">{t('ranking.readonlyTitle')}</h3>
                {ranking.error && <Callout tone="error">{t(ranking.error)}</Callout>}
                <SortableRankList
                  mode="readonly"
                  attachments={assignment.attachments}
                  order={ranking.submitted ?? ranking.order}
                  onOpenFile={handleOpenFile}
                />
              </section>
            )}
            <EventResults
              eventId={event.id}
              currentUserId={userId}
              invitationCode={invitationCode}
              onLoaded={setResults}
            />
          </>
        );
    }
  };

  const countdownScope = event.stage === 'voting' ? 'voting' : 'registration';
  const countdown = deadline ? (
    <Countdown
      title={t(`manage.countdown.${countdownScope}.title` as TranslationKey)}
      expiredText={t(`manage.countdown.${countdownScope}.expired` as TranslationKey)}
      units={{
        days: t(`manage.countdown.${countdownScope}.days` as TranslationKey),
        hours: t(`manage.countdown.${countdownScope}.hours` as TranslationKey),
        minutes: t(`manage.countdown.${countdownScope}.minutes` as TranslationKey),
        seconds: t(`manage.countdown.${countdownScope}.seconds` as TranslationKey),
      }}
      target={endOfDay(deadline)}
      footer={t(`manage.countdown.${countdownScope}.footer` as TranslationKey, { date: fmt.date(deadline) })}
      tone="light"
    />
  ) : undefined;

  return (
    <div className="edp-page">
      <EventHero
        back={{ label: t('eventDetail.back'), to: '/events' }}
        coverColor={event.cover_color}
        pills={
          <>
            <StatusPill tone={pill.tone}>{t(pill.key, pill.params)}</StatusPill>
            {isPrivate && <StatusPill tone="neutral">{t('events.private')}</StatusPill>}
          </>
        }
        title={event.title}
        meta={meta}
        actions={
          <div className="edp-hero-actions">
            {canShare && (
              <Button variant="secondary" iconStart={<ShareIcon />} onClick={() => setShareOpen(true)}>
                {t('eventDetail.share')}
              </Button>
            )}
            {countdown}
          </div>
        }
      />

      <div className="edp-container">
        <StageTimeline
          current={event.stage}
          stageLabels={stageLabels}
          subtitles={subtitles}
          nowLabel={t('events.timeline.now')}
          completedLabel={t('events.timeline.completed')}
          pendingLabel={t('events.timeline.pending')}
          stepOfLabel={t('events.timeline.stepOf', { number: STAGE_ORDER.indexOf(event.stage) + 1 })}
          stageLabel={t('events.timeline.stage')}
          upcomingLabel={t('events.timeline.upcoming')}
          summaryDetail={deadlineText ? t('eventDetail.timeline.closes', { date: deadlineText }) : undefined}
        />

        <div className={`edp-body${event.stage === 'voting' ? ' edp-body--voting' : ''}`}>
          <div className="edp-main">
            <div className="edp-item edp-item--next">{nextStep()}</div>
          </div>

          {hasAside && <aside className="edp-aside" aria-label={t('eventDetail.progress.title')}>
            {(state === 'vote' || state === 'rankingSent') && (
              <div className="edp-item edp-item--how">
                <Callout tone="info" title={t('eventDetail.howVoteCounts.title')}>
                  {t('eventDetail.howVoteCounts.text')}
                </Callout>
              </div>
            )}
            {steps && (
              <div className="edp-item edp-item--progress">
                <ProgressChecklist
                  title={t('eventDetail.progress.title')}
                  headingLevel={event.stage === 'voting' ? 4 : 2}
                  doneLabel={t('eventDetail.progress.done')}
                  steps={steps.map((step) => ({
                    label: t(step.labelKey),
                    detail: step.detailKey ? t(step.detailKey, step.params) : undefined,
                    status: step.status,
                  }))}
                />
              </div>
            )}
            {isResultsStage && openEvents > 0 && (
              <Card variant="feature" padding="compact" className="edp-item edp-item--open-events edp-open-events">
                <p className="edp-open-events__text">
                  {t('eventDetail.openEvents.text', {
                    count: openEvents,
                    formattedCount: fmt.number(openEvents),
                  })}
                </p>
                <Link to="/events" className="ui-button ui-button--secondary edp-open-events__link">
                  {t('eventDetail.openEvents.cta')}
                </Link>
              </Card>
            )}
          </aside>}
        </div>

      </div>

      <ConflictDialog
        open={conflictTarget !== null}
        proposal={conflictTarget ? t('ranking.proposal', { number: conflictTarget.number }) : ''}
        remaining={conflictsRemaining ?? 0}
        busy={conflictBusy}
        error={conflictError}
        onConfirm={(reason) => void handleDeclareConflict(reason)}
        onClose={() => {
          setConflictTarget(null);
          setConflictError(null);
        }}
      />
      {canShare && (
        <ShareDialog
          open={shareOpen}
          eventId={event.id}
          eventName={event.title}
          stage={event.stage}
          invitationCode={isPrivate ? event.invitation_code : undefined}
          onClose={() => setShareOpen(false)}
        />
      )}
    </div>
  );
};

export default EventDetailPage;
