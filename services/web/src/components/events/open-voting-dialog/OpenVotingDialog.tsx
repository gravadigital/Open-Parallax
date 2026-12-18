import React, { useEffect, useMemo, useState } from 'react';
import { Button, Callout, Dialog, HelpTip, NumberStepper, StatTile } from '../../ui';
import { CalendarIcon } from '../../ui/icons/Icons';
import {
  ADJUSTMENT_MIN,
  DEFAULT_DURATION_DAYS,
  PENALTY_MAX,
  PENALTY_MIN,
  addDays,
  defaultPenaltyFor,
  formatDateCompact,
  initialVotingDraft,
  isBelowRecommendedM,
  qualityLevelOptions,
  recommendedAdjustmentFor,
  recommendedMinEvaluations,
  todayISO,
  validateNewDeadline,
  validateVotingDraft,
} from '../../../domain';
import type { VotingConfigDraft, VotingConfigPreview } from '../../../domain';
import type { NonEvaluatorSanction, QualityLevel } from '../../../types';
import { scopedMessageKeyForError, useT } from '../../../i18n';
import type { TranslationKey } from '../../../i18n';
import { DistributedVotingService, EventService } from '../../../services/api';
import '../../ui/visually-hidden.css';
import './OpenVotingDialog.css';

export interface OpenVotingDialogProps {
  open: boolean;
  eventId: string;
  /** Hoy en ISO `YYYY-MM-DD`; inyectable para tests. */
  today?: string;
  onClose: () => void;
  onDone: () => void;
}

const ERROR_CODES = [
  'INSUFFICIENT_ATTACHMENTS',
  'M_EXCEEDS_EVALUABLE',
  'INVALID_THRESHOLDS',
  'INVALID_SANCTION',
  'MATH_CONSTRAINT_VIOLATION',
  'INVALID_ESTIMATED_DATE',
  'INVALID_TRANSITION',
  'MISSING_VOTING_CONFIG',
  'FORBIDDEN',
  'ATTACHMENTS_ERROR',
  'DB_UPDATE_ERROR',
  'VOTING_SETUP_ERROR',
  'RETRIEVAL_ERROR',
] as const;

const QUALITY_LEVEL_TITLE: Record<QualityLevel, TranslationKey> = {
  flexible: 'manage.openVoting.qualityLevelFlexible',
  balanced: 'manage.openVoting.qualityLevelBalanced',
  strict: 'manage.openVoting.qualityLevelStrict',
};

const QUALITY_LEVEL_HELP: Record<QualityLevel, TranslationKey> = {
  flexible: 'manage.openVoting.qualityLevelHelpFlexible',
  balanced: 'manage.openVoting.qualityLevelHelpBalanced',
  strict: 'manage.openVoting.qualityLevelHelpStrict',
};

type PreviewState =
  | { status: 'loading' }
  | { status: 'error' }
  | { status: 'ready'; data: VotingConfigPreview };

type ContentProps = Omit<OpenVotingDialogProps, 'open'>;

/** Se monta solo con el diálogo abierto: cada apertura pide el reparto y empieza sin errores. */
const OpenVotingContent: React.FC<ContentProps> = ({ eventId, today, onClose, onDone }) => {
  const { t, locale } = useT();
  const base = useMemo(() => today ?? todayISO(), [today]);
  const [preview, setPreview] = useState<PreviewState>({ status: 'loading' });
  const [attempt, setAttempt] = useState(0);
  const [date, setDate] = useState(() => addDays(base, DEFAULT_DURATION_DAYS));
  const [draft, setDraft] = useState<VotingConfigDraft | null>(null);
  // Mientras el autor no los cambia, n sigue a la recomendada para m y la penalización a
  // max(10, 2n) (VOT-14).
  const [adjustmentChosen, setAdjustmentChosen] = useState(false);
  const [penaltyChosen, setPenaltyChosen] = useState(false);
  const [advancedOpen, setAdvancedOpen] = useState(false);
  const [submitting, setSubmitting] = useState(false);
  const [submitError, setSubmitError] = useState<TranslationKey | null>(null);

  useEffect(() => {
    let active = true;
    setPreview({ status: 'loading' });
    DistributedVotingService.getVotingConfigPreview(eventId).then(
      (data) => {
        if (!active) return;
        setPreview({ status: 'ready', data });
        setDraft(initialVotingDraft(data));
        setAdjustmentChosen(false);
        setPenaltyChosen(false);
      },
      () => {
        if (active) setPreview({ status: 'error' });
      }
    );
    return () => {
      active = false;
    };
  }, [eventId, attempt]);

  const data = preview.status === 'ready' ? preview.data : null;
  const canOpen = Boolean(data?.can_open_voting && draft);

  const dateId = React.useId();
  const dateErrorId = `${dateId}-error`;
  const advancedId = React.useId();
  const sanctionName = React.useId();
  const levelName = React.useId();

  const dateIssue = validateNewDeadline(date, base);
  const maxAdjustment = data?.max_adjustment_magnitude ?? ADJUSTMENT_MIN;
  const levels = data ? qualityLevelOptions(data) : [];
  const draftIssue = draft ? validateVotingDraft(draft, maxAdjustment) : null;
  const adjustmentError =
    draftIssue === 'adjustment_out_of_range'
      ? t('manage.openVoting.adjustmentRange', { max: maxAdjustment })
      : undefined;
  const penaltyError =
    draftIssue === 'penalty_out_of_range' ? t('manage.openVoting.penaltyRange') : undefined;
  const confirmDisabled = !canOpen || Boolean(dateIssue) || Boolean(draftIssue);

  const updateDraft = (patch: Partial<VotingConfigDraft>): void => {
    setDraft((current) => (current ? { ...current, ...patch } : current));
    setSubmitError(null);
  };

  /** n y la penalización que siguen a sus valores por defecto mientras el autor no los elige. */
  const followDefaults = (adjustment: number): Partial<VotingConfigDraft> => ({
    adjustment_magnitude: adjustment,
    ...(penaltyChosen ? {} : { non_evaluator_penalty: defaultPenaltyFor(adjustment) }),
  });

  const changePerReviewer = (m: number): void => {
    if (!draft || !data) return;
    // Cada propuesta recibe exactamente m evaluaciones; el mínimo se envía solo por compatibilidad.
    updateDraft({
      attachments_per_evaluator: m,
      min_evaluations_per_file: recommendedMinEvaluations(m),
      ...(adjustmentChosen ? {} : followDefaults(recommendedAdjustmentFor(data, m))),
    });
  };

  const changeAdjustment = (value: number): void => {
    setAdjustmentChosen(true);
    updateDraft(followDefaults(value));
  };

  const changePenalty = (value: number): void => {
    setPenaltyChosen(true);
    updateDraft({ non_evaluator_penalty: value });
  };

  const handleConfirm = async (): Promise<void> => {
    if (submitting || confirmDisabled || !draft) return;
    setSubmitError(null);
    setSubmitting(true);
    try {
      await EventService.updateEventStage(eventId, 'voting', date, {
        attachments_per_evaluator: draft.attachments_per_evaluator,
        min_evaluations_per_file: draft.min_evaluations_per_file,
        adjustment_magnitude: draft.adjustment_magnitude,
        quality_level: draft.quality_level,
        non_evaluator_sanction: draft.non_evaluator_sanction,
        non_evaluator_penalty: draft.non_evaluator_penalty,
      });
      onDone();
    } catch (err) {
      setSubmitError(scopedMessageKeyForError(err, ERROR_CODES, 'manage.openVoting.error'));
      setSubmitting(false);
    }
  };

  const stepperLabels = (label: string) => ({
    label,
    decrementLabel: t('manage.openVoting.stepperDecrement', { label }),
    incrementLabel: t('manage.openVoting.stepperIncrement', { label }),
  });

  const actions = (
    <div className="ev-open-voting__actions">
      {canOpen && (
        <p className="ev-open-voting__irreversible">{t('manage.openVoting.irreversible')}</p>
      )}
      <div className="ev-open-voting__actions-buttons">
        <Button variant="secondary" disabled={submitting} onClick={onClose}>
          {t('manage.dialog.cancel')}
        </Button>
        <Button
          disabled={confirmDisabled}
          loading={submitting}
          loadingLabel={t('manage.openVoting.loading')}
          onClick={() => void handleConfirm()}
        >
          {t('manage.openVoting.confirm')}
        </Button>
      </div>
    </div>
  );

  const leftOut = data ? data.participants_count - data.participants_with_proposal : 0;
  const advancedVisible = Boolean(data && canOpen && draft);

  return (
    <Dialog
      open
      size="lg"
      scroll="page"
      eyebrow={t('manage.openVoting.eyebrow')}
      title={t('manage.openVoting.title')}
      closeLabel={t('manage.dialog.close')}
      busy={submitting}
      onClose={onClose}
      actions={actions}
    >
      <div className="ev-open-voting">
        <div className="ev-open-voting__main">
          <p className="ev-open-voting__text">{t('manage.openVoting.text')}</p>

          {preview.status === 'loading' && (
            <>
              <p role="status" className="ui-visually-hidden">
                {t('manage.openVoting.previewLoading')}
              </p>
              <div className="ev-open-voting__summary" aria-hidden="true">
                <div className="ev-open-voting__skeleton" />
                <div className="ev-open-voting__skeleton" />
                <div className="ev-open-voting__skeleton" />
              </div>
            </>
          )}

          {preview.status === 'error' && (
            <Callout
              tone="error"
              action={{ label: t('common.retry'), onClick: () => setAttempt((n) => n + 1) }}
            >
              {t('manage.openVoting.previewError')}
            </Callout>
          )}

          {data && (
            <>
              <div className="ev-open-voting__summary">
                <StatTile
                  variant="compact"
                  label={t('manage.openVoting.proposals')}
                  value={data.participants_with_proposal}
                />
                <StatTile
                  variant="compact"
                  label={t('manage.openVoting.reviewers')}
                  value={data.participants_with_proposal}
                />
                {canOpen && draft && (
                  <div
                    role="status"
                    aria-live="polite"
                    aria-atomic="true"
                    className="ev-open-voting__live"
                  >
                    <StatTile
                      variant="compact"
                      label={t('manage.openVoting.perFile')}
                      value={draft.attachments_per_evaluator}
                    />
                  </div>
                )}
              </div>

              {leftOut > 0 && (
                <Callout tone="warning">{t('manage.openVoting.leftOut', { count: leftOut })}</Callout>
              )}

              {!data.can_open_voting && (
                <Callout tone="error">
                  {t('manage.openVoting.minimum', { count: data.participants_with_proposal })}
                </Callout>
              )}
            </>
          )}

          {data && canOpen && draft && (
            <div className="ev-open-voting__fields">
              <div className="ev-open-voting__field">
                <label htmlFor={dateId} className="ev-open-voting__label">
                  {t('manage.openVoting.dateLabel')}
                  <span aria-hidden="true" className="ev-open-voting__required">
                    {' *'}
                  </span>
                </label>
                <div className={`ev-open-voting__date${dateIssue ? ' ev-open-voting__date--error' : ''}`}>
                  <span className="ev-open-voting__date-value" aria-hidden="true">
                    {formatDateCompact(date, locale)}
                  </span>
                  <CalendarIcon className="ev-open-voting__date-icon" />
                  <input
                    id={dateId}
                    type="date"
                    className="ev-open-voting__date-input"
                    value={date}
                    min={addDays(base, 1)}
                    disabled={submitting}
                    aria-invalid={dateIssue ? true : undefined}
                    aria-describedby={dateIssue ? dateErrorId : undefined}
                    onChange={(event) => {
                      if (!event.target.value) return;
                      setDate(event.target.value);
                      setSubmitError(null);
                    }}
                  />
                </div>
                {dateIssue && (
                  <p id={dateErrorId} className="ev-open-voting__error">
                    {t('manage.dialog.dateNotAfterToday')}
                  </p>
                )}
              </div>
              <div className="ev-open-voting__field">
                <NumberStepper
                  value={draft.attachments_per_evaluator}
                  min={data.min_m}
                  max={data.max_m}
                  label={t('manage.openVoting.perReviewer')}
                  help={t('manage.openVoting.perReviewerHelp', {
                    recommended: data.recommended_m,
                    max: data.max_m,
                  })}
                  decrementLabel={t('manage.openVoting.decrement')}
                  incrementLabel={t('manage.openVoting.increment')}
                  disabled={submitting}
                  onChange={changePerReviewer}
                />
                {isBelowRecommendedM(data, draft.attachments_per_evaluator) && (
                  <Callout tone="warning">
                    {t('manage.openVoting.belowRecommended', { recommended: data.recommended_m })}
                  </Callout>
                )}
              </div>
            </div>
          )}

        </div>

        {advancedVisible && draft && (
          <div className="ev-open-voting__advanced">
            <button
              type="button"
              className="ev-open-voting__advanced-toggle"
              aria-expanded={advancedOpen}
              aria-controls={advancedId}
              onClick={() => setAdvancedOpen((value) => !value)}
            >
              <span className="ev-open-voting__advanced-copy">
                <span className="ev-open-voting__advanced-title">{t('manage.openVoting.advanced')}</span>
                <span className="ev-open-voting__advanced-hint">{t('manage.openVoting.advancedHint')}</span>
              </span>
              <span className="ev-open-voting__advanced-action">
                {advancedOpen
                  ? t('manage.openVoting.advancedHide')
                  : t('manage.openVoting.advancedShow')}
              </span>
            </button>
            {advancedOpen && (
              <div id={advancedId} className="ev-open-voting__advanced-grid">
                <fieldset
                  className="ev-open-voting__level"
                  role="radiogroup"
                  disabled={submitting}
                >
                  <legend className="ev-open-voting__label ev-open-voting__legend">
                    {t('manage.openVoting.qualityLevel')}
                    <HelpTip label={t('manage.openVoting.qualityLevelHelpLabel')}>
                      <p>{t('manage.openVoting.qualityLevelHelpIntro')}</p>
                      {levels.map((level) => (
                        <p key={level}>{t(QUALITY_LEVEL_HELP[level])}</p>
                      ))}
                    </HelpTip>
                  </legend>
                  <div className="ev-open-voting__level-options">
                    {levels.map((level) => (
                      <label key={level} className="ev-open-voting__level-option">
                        <input
                          type="radio"
                          name={levelName}
                          value={level}
                          checked={draft.quality_level === level}
                          onChange={() => updateDraft({ quality_level: level })}
                        />
                        <span className="ev-open-voting__level-title">{t(QUALITY_LEVEL_TITLE[level])}</span>
                        {level === 'balanced' && (
                          <span className="ev-open-voting__level-badge">
                            {t('manage.openVoting.qualityLevelRecommended')}
                          </span>
                        )}
                      </label>
                    ))}
                  </div>
                </fieldset>
                <div className="ev-open-voting__weight">
                  <NumberStepper
                    variant="field"
                    {...stepperLabels(t('manage.openVoting.adjustment'))}
                    labelAddon={
                      <HelpTip label={t('manage.openVoting.adjustmentHelpLabel')}>
                        <p>{t('manage.openVoting.adjustmentHelpText')}</p>
                      </HelpTip>
                    }
                    value={draft.adjustment_magnitude}
                    min={ADJUSTMENT_MIN}
                    max={maxAdjustment}
                    unit={t('manage.openVoting.adjustmentUnit')}
                    help={t('manage.openVoting.adjustmentHelp')}
                    error={adjustmentError}
                    rangeError={t('manage.openVoting.adjustmentRange', { max: maxAdjustment })}
                    disabled={submitting}
                    onChange={changeAdjustment}
                  />
                </div>
                <fieldset className="ev-open-voting__sanction" disabled={submitting}>
                  <legend className="ev-open-voting__label">{t('manage.openVoting.sanctionLegend')}</legend>
                  {(['exclusion', 'penalty'] as NonEvaluatorSanction[]).map((option) => (
                    <label key={option} className="ev-open-voting__sanction-option">
                      <input
                        type="radio"
                        name={sanctionName}
                        value={option}
                        checked={draft.non_evaluator_sanction === option}
                        onChange={() => updateDraft({ non_evaluator_sanction: option })}
                      />
                      <span className="ev-open-voting__sanction-copy">
                        <span className="ev-open-voting__sanction-title">
                          {option === 'exclusion'
                            ? t('manage.openVoting.sanctionExclusion')
                            : t('manage.openVoting.sanctionPenalty')}
                        </span>
                        <span className="ev-open-voting__sanction-help">
                          {option === 'exclusion'
                            ? t('manage.openVoting.sanctionExclusionHelp')
                            : t('manage.openVoting.sanctionPenaltyHelp')}
                        </span>
                      </span>
                    </label>
                  ))}
                  <p className="ev-open-voting__sanction-note">{t('manage.openVoting.sanctionNote')}</p>
                </fieldset>
                {draft.non_evaluator_sanction === 'penalty' && (
                  <NumberStepper
                    variant="field"
                    {...stepperLabels(t('manage.openVoting.penalty'))}
                    value={draft.non_evaluator_penalty}
                    min={PENALTY_MIN}
                    max={PENALTY_MAX}
                    unit={t('manage.openVoting.adjustmentUnit')}
                    error={penaltyError}
                    rangeError={t('manage.openVoting.penaltyRange')}
                    disabled={submitting}
                    onChange={changePenalty}
                  />
                )}
              </div>
            )}
          </div>
        )}

        {submitError && <Callout tone="error">{t(submitError)}</Callout>}
      </div>
    </Dialog>
  );
};

const OpenVotingDialog: React.FC<OpenVotingDialogProps> = ({ open, ...rest }) =>
  open ? <OpenVotingContent {...rest} /> : null;

export default OpenVotingDialog;
