import type { NonEvaluatorSanction, VotingConfiguration } from '../types';

/** Diferencia mínima entre el umbral bueno y el malo (igual al backend). */
export const MIN_THRESHOLD_GAP = 0.1;

/** Umbrales por defecto (DEC-37), los mismos que aplica la api. */
export const DEFAULT_THRESHOLDS = {
  quality_good_threshold: 0.7,
  quality_bad_threshold: 0.45,
} as const;

export type ThresholdIssue = 'not_greater' | 'gap_too_small';

/**
 * Replica la validación del backend en centésimos: `0.7 - 0.6` en JS da
 * `0.0999…` y daría un falso error.
 */
export const validateThresholds = (good: number, bad: number): ThresholdIssue | null => {
  const goodCents = Math.round(good * 100);
  const badCents = Math.round(bad * 100);
  if (goodCents <= badCents) return 'not_greater';
  if (goodCents - badCents < Math.round(MIN_THRESHOLD_GAP * 100)) return 'gap_too_small';
  return null;
};

/** `min_evaluations_per_file` recomendado: min(3, m). */
export const recommendedMinEvaluations = (m: number): number => Math.min(3, m);

/** Sanción por defecto para quien no evalúa: queda fuera del ranking (igual al backend). */
export const DEFAULT_SANCTION: NonEvaluatorSanction = 'exclusion';
export const PENALTY_MIN = 1;
export const PENALTY_MAX = 100;

/** Penalización por defecto para la magnitud n: max(10, 2n) puestos (DEC-38). */
export const defaultPenaltyFor = (n: number): number => Math.min(Math.max(10, 2 * n), PENALTY_MAX);

export const ADJUSTMENT_MIN = 1;
export const MIN_EVALUATIONS_MAX = 20;
export const THRESHOLD_STEP = 0.05;

export interface VotingConfigDraft {
  attachments_per_evaluator: number;
  min_evaluations_per_file: number;
  adjustment_magnitude: number;
  quality_good_threshold: number;
  quality_bad_threshold: number;
  non_evaluator_sanction: NonEvaluatorSanction;
  non_evaluator_penalty: number;
}

/**
 * Magnitud del ajuste recomendada para m: la calcula la api para cada m aceptado (VOT-01);
 * si faltara, la del m recomendado.
 */
export const recommendedAdjustmentFor = (p: VotingConfigPreview, m: number): number =>
  p.recommended_adjustment_by_m[String(m)] ?? p.defaults.adjustment_magnitude;

/** true si m es menor que el recomendado: la web avisa, sin impedir abrir (VOT-14). */
export const isBelowRecommendedM = (p: VotingConfigPreview, m: number): boolean => m < p.recommended_m;

/** Borrador inicial: m recomendado, mínimo recomendado y defaults del preview. */
export const initialVotingDraft = (p: VotingConfigPreview): VotingConfigDraft => ({
  attachments_per_evaluator: p.recommended_m,
  min_evaluations_per_file: recommendedMinEvaluations(p.recommended_m),
  adjustment_magnitude: p.defaults.adjustment_magnitude,
  quality_good_threshold: p.defaults.quality_good_threshold,
  quality_bad_threshold: p.defaults.quality_bad_threshold,
  non_evaluator_sanction: p.defaults.non_evaluator_sanction ?? DEFAULT_SANCTION,
  non_evaluator_penalty: p.defaults.non_evaluator_penalty ?? defaultPenaltyFor(p.defaults.adjustment_magnitude),
});

export type VotingDraftIssue = ThresholdIssue | 'adjustment_out_of_range' | 'penalty_out_of_range';

/** `maxAdjustment` es el tope de n que informa la vista previa (VOT-04). */
export const validateVotingDraft = (d: VotingConfigDraft, maxAdjustment: number): VotingDraftIssue | null => {
  const thresholds = validateThresholds(d.quality_good_threshold, d.quality_bad_threshold);
  if (thresholds) return thresholds;
  if (d.adjustment_magnitude < ADJUSTMENT_MIN || d.adjustment_magnitude > maxAdjustment) {
    return 'adjustment_out_of_range';
  }
  if (
    d.non_evaluator_sanction === 'penalty' &&
    (d.non_evaluator_penalty < PENALTY_MIN || d.non_evaluator_penalty > PENALTY_MAX)
  ) {
    return 'penalty_out_of_range';
  }
  return null;
};

const cents = (n: number): number => Math.round(n * 100);

/** Umbrales y magnitud del ajuste por defecto antes de #655: los conservan los eventos en Resultados (DEC-39). */
const DEFAULTS_BEFORE_655 = { quality_good_threshold: 0.6, quality_bad_threshold: 0.3, adjustment_magnitude: 3 } as const;

/**
 * true si la configuración coincide con la recomendada (umbrales comparados en centésimos). La
 * magnitud del ajuste recomendada depende de k y m: la informa la api con la configuración. Un
 * evento abierto antes de #655 con los valores por defecto de entonces también usó los recomendados.
 */
export const isRecommendedConfig = (
  c: Pick<
    VotingConfiguration,
    | 'attachments_per_evaluator'
    | 'min_evaluations_per_file'
    | 'adjustment_magnitude'
    | 'recommended_adjustment_magnitude'
    | 'quality_good_threshold'
    | 'quality_bad_threshold'
    | 'non_evaluator_sanction'
  >
): boolean => {
  const current =
    cents(c.quality_good_threshold) === cents(DEFAULT_THRESHOLDS.quality_good_threshold) &&
    cents(c.quality_bad_threshold) === cents(DEFAULT_THRESHOLDS.quality_bad_threshold) &&
    c.adjustment_magnitude === c.recommended_adjustment_magnitude;
  const before655 =
    cents(c.quality_good_threshold) === cents(DEFAULTS_BEFORE_655.quality_good_threshold) &&
    cents(c.quality_bad_threshold) === cents(DEFAULTS_BEFORE_655.quality_bad_threshold) &&
    c.adjustment_magnitude === DEFAULTS_BEFORE_655.adjustment_magnitude;
  return (
    (current || before655) &&
    c.min_evaluations_per_file === recommendedMinEvaluations(c.attachments_per_evaluator) &&
    (c.non_evaluator_sanction ?? DEFAULT_SANCTION) === DEFAULT_SANCTION
  );
};

/**
 * Respuesta de `GET /api/v1/events/{event_id}/voting-config/preview`.
 * Las cotas de m, el tope de n y la n recomendada para cada m vienen de ese endpoint; no se
 * recalculan en el cliente (VOT-01).
 */
export interface VotingConfigPreview {
  participants_count: number;
  participants_with_proposal: number;
  can_open_voting: boolean;
  min_m: number;
  max_m: number;
  recommended_m: number;
  /** Tope de la magnitud del ajuste para k propuestas: max(1, ⌊k/10⌋). */
  max_adjustment_magnitude: number;
  /** n recomendada para cada m aceptado, con m como clave. */
  recommended_adjustment_by_m: Record<string, number>;
  defaults: {
    quality_good_threshold: number;
    quality_bad_threshold: number;
    adjustment_magnitude: number;
    non_evaluator_sanction?: NonEvaluatorSanction;
    non_evaluator_penalty?: number;
  };
}
