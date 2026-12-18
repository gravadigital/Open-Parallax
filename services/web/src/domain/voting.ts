import type { NonEvaluatorSanction, QualityLevel, VotingConfiguration } from '../types';

/** Exigencias con los evaluadores, de la menos a la más exigente (VOT-19). */
export const QUALITY_LEVELS: readonly QualityLevel[] = ['flexible', 'balanced', 'strict'];

/** Exigencia recomendada y por defecto (DEC-61). */
export const DEFAULT_QUALITY_LEVEL: QualityLevel = 'balanced';

const isQualityLevel = (value: unknown): value is QualityLevel =>
  (QUALITY_LEVELS as readonly unknown[]).includes(value);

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

export interface VotingConfigDraft {
  attachments_per_evaluator: number;
  min_evaluations_per_file: number;
  adjustment_magnitude: number;
  quality_level: QualityLevel;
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

/** Exigencias que ofrece el diálogo: las que informa la api, en su orden (VOT-01, VOT-19). */
export const qualityLevelOptions = (p: VotingConfigPreview): QualityLevel[] => {
  const listed = (p.quality_levels ?? []).filter(isQualityLevel);
  return listed.length > 0 ? listed : [...QUALITY_LEVELS];
};

/** Borrador inicial: m recomendado, mínimo recomendado y defaults del preview. */
export const initialVotingDraft = (p: VotingConfigPreview): VotingConfigDraft => ({
  attachments_per_evaluator: p.recommended_m,
  min_evaluations_per_file: recommendedMinEvaluations(p.recommended_m),
  adjustment_magnitude: p.defaults.adjustment_magnitude,
  quality_level: isQualityLevel(p.defaults.quality_level) ? p.defaults.quality_level : DEFAULT_QUALITY_LEVEL,
  non_evaluator_sanction: p.defaults.non_evaluator_sanction ?? DEFAULT_SANCTION,
  non_evaluator_penalty: p.defaults.non_evaluator_penalty ?? defaultPenaltyFor(p.defaults.adjustment_magnitude),
});

export type VotingDraftIssue = 'adjustment_out_of_range' | 'penalty_out_of_range';

/** `maxAdjustment` es el tope de n que informa la vista previa (VOT-04). */
export const validateVotingDraft = (d: VotingConfigDraft, maxAdjustment: number): VotingDraftIssue | null => {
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

/**
 * true si la configuración coincide con la recomendada: la exigencia equilibrada, la magnitud del
 * ajuste recomendada (depende de k y m: la informa la api con la configuración), las evaluaciones
 * mínimas y la sanción por defecto. Una configuración sin exigencia (anterior a #779) son ajustes
 * de calidad personalizados (VOT-11).
 */
export const isRecommendedConfig = (
  c: Pick<
    VotingConfiguration,
    | 'attachments_per_evaluator'
    | 'min_evaluations_per_file'
    | 'adjustment_magnitude'
    | 'recommended_adjustment_magnitude'
    | 'quality_level'
    | 'non_evaluator_sanction'
  >
): boolean =>
  c.quality_level === DEFAULT_QUALITY_LEVEL &&
  c.adjustment_magnitude === c.recommended_adjustment_magnitude &&
  c.min_evaluations_per_file === recommendedMinEvaluations(c.attachments_per_evaluator) &&
  (c.non_evaluator_sanction ?? DEFAULT_SANCTION) === DEFAULT_SANCTION;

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
  /** Exigencias que se pueden elegir, sin sus umbrales (VOT-01). */
  quality_levels?: QualityLevel[];
  defaults: {
    quality_level?: QualityLevel;
    adjustment_magnitude: number;
    non_evaluator_sanction?: NonEvaluatorSanction;
    non_evaluator_penalty?: number;
  };
}
