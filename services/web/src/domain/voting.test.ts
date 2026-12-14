import type { VotingConfigPreview } from './voting';
import {
  ADJUSTMENT_MIN,
  MIN_EVALUATIONS_MAX,
  defaultPenaltyFor,
  isBelowRecommendedM,
  recommendedAdjustmentFor,
  THRESHOLD_STEP,
  initialVotingDraft,
  isRecommendedConfig,
  validateVotingDraft,
  DEFAULT_THRESHOLDS,
  MIN_THRESHOLD_GAP,
  recommendedMinEvaluations,
  validateThresholds,
} from './voting';

describe('voting', () => {
  it('TS-85: umbrales', () => {
    expect(validateThresholds(0.6, 0.3)).toBeNull();
    expect(validateThresholds(0.7, 0.6)).toBeNull();
    expect(validateThresholds(0.65, 0.6)).toBe('gap_too_small');
    expect(validateThresholds(0.3, 0.6)).toBe('not_greater');
    expect(validateThresholds(0.5, 0.5)).toBe('not_greater');
  });

  it('TS-86: evaluaciones recomendadas y constantes', () => {
    expect(recommendedMinEvaluations(2)).toBe(2);
    expect(recommendedMinEvaluations(3)).toBe(3);
    expect(recommendedMinEvaluations(5)).toBe(3);
    expect(MIN_THRESHOLD_GAP).toBe(0.1);
    expect(DEFAULT_THRESHOLDS).toEqual({
      quality_good_threshold: 0.7,
      quality_bad_threshold: 0.45,
    });
  });

  const preview: VotingConfigPreview = {
    participants_count: 4,
    participants_with_proposal: 3,
    can_open_voting: true,
    min_m: 2,
    max_m: 2,
    recommended_m: 2,
    max_adjustment_magnitude: 1,
    recommended_adjustment_by_m: { '2': 1 },
    defaults: {
      quality_good_threshold: 0.7,
      quality_bad_threshold: 0.45,
      adjustment_magnitude: 1,
      non_evaluator_sanction: 'exclusion',
      non_evaluator_penalty: 10,
    },
  };
  const hundred: VotingConfigPreview = {
    participants_count: 100,
    participants_with_proposal: 100,
    can_open_voting: true,
    min_m: 3,
    max_m: 99,
    recommended_m: 8,
    max_adjustment_magnitude: 10,
    recommended_adjustment_by_m: { '3': 10, '8': 9, '20': 6 },
    defaults: {
      quality_good_threshold: 0.7,
      quality_bad_threshold: 0.45,
      adjustment_magnitude: 9,
      non_evaluator_sanction: 'exclusion',
      non_evaluator_penalty: 18,
    },
  };
  const draft = initialVotingDraft(preview);

  it('TS-6: borrador inicial desde el preview', () => {
    expect(draft).toEqual({
      attachments_per_evaluator: 2,
      min_evaluations_per_file: 2,
      adjustment_magnitude: 1,
      quality_good_threshold: 0.7,
      quality_bad_threshold: 0.45,
      non_evaluator_sanction: 'exclusion',
      non_evaluator_penalty: 10,
    });
    expect(initialVotingDraft({ ...preview, recommended_m: 5, max_m: 7 }).min_evaluations_per_file).toBe(3);
    expect([ADJUSTMENT_MIN, MIN_EVALUATIONS_MAX, THRESHOLD_STEP]).toEqual([1, 20, 0.05]);
  });

  it('[VOT-14] the adjustment follows the recommended n the api gives for each m', () => {
    expect(initialVotingDraft(hundred).adjustment_magnitude).toBe(9);
    expect(initialVotingDraft(hundred).non_evaluator_penalty).toBe(18);
    expect(recommendedAdjustmentFor(hundred, 3)).toBe(10);
    expect(recommendedAdjustmentFor(hundred, 20)).toBe(6);
    // An m the api did not list (it lists every accepted one) falls back to the default.
    expect(recommendedAdjustmentFor(hundred, 50)).toBe(9);
  });

  it('[VOT-14] the default penalty is max(10, 2n)', () => {
    expect([1, 5, 6, 9, 10].map(defaultPenaltyFor)).toEqual([10, 10, 12, 18, 20]);
  });

  it('[VOT-14] m below the recommended one is warned about, not blocked', () => {
    expect(isBelowRecommendedM(hundred, 7)).toBe(true);
    expect(isBelowRecommendedM(hundred, 3)).toBe(true);
    expect(isBelowRecommendedM(hundred, 8)).toBe(false);
    expect(isBelowRecommendedM(hundred, 20)).toBe(false);
  });

  it('TS-7: validación del borrador', () => {
    const cap = preview.max_adjustment_magnitude;
    expect(validateVotingDraft({ ...draft, quality_good_threshold: 0.3, quality_bad_threshold: 0.6 }, cap)).toBe(
      'not_greater'
    );
    expect(validateVotingDraft({ ...draft, quality_good_threshold: 0.6, quality_bad_threshold: 0.55 }, cap)).toBe(
      'gap_too_small'
    );
    expect(validateVotingDraft({ ...draft, quality_good_threshold: 0.7, quality_bad_threshold: 0.6 }, cap)).toBeNull();
    expect(validateVotingDraft({ ...draft, adjustment_magnitude: 0 }, cap)).toBe('adjustment_out_of_range');
    expect(validateVotingDraft({ ...draft, non_evaluator_sanction: 'penalty', non_evaluator_penalty: 0 }, cap)).toBe(
      'penalty_out_of_range'
    );
    expect(validateVotingDraft({ ...draft, non_evaluator_sanction: 'penalty', non_evaluator_penalty: 101 }, cap)).toBe(
      'penalty_out_of_range'
    );
    // Con exclusión, la cantidad de posiciones no se usa y no se valida.
    expect(validateVotingDraft({ ...draft, non_evaluator_sanction: 'exclusion', non_evaluator_penalty: 0 }, cap)).toBeNull();
    expect(validateVotingDraft(draft, cap)).toBeNull();
  });

  it('[VOT-14] an adjustment above its cap is not accepted', () => {
    expect(validateVotingDraft({ ...draft, adjustment_magnitude: 2 }, 1)).toBe('adjustment_out_of_range');
    expect(validateVotingDraft({ ...draft, adjustment_magnitude: 10 }, 10)).toBeNull();
    expect(validateVotingDraft({ ...draft, adjustment_magnitude: 11 }, 10)).toBe('adjustment_out_of_range');
  });

  it('TS-8: recomendados vs personalizados', () => {
    const config = { ...draft, recommended_adjustment_magnitude: 1 };
    expect(isRecommendedConfig(config)).toBe(true);
    expect(isRecommendedConfig({ ...config, quality_good_threshold: 0.75 })).toBe(false);
    // n is recommended when it is the one the api recommends for the event's k and m.
    expect(isRecommendedConfig({ ...config, adjustment_magnitude: 2 })).toBe(false);
    expect(isRecommendedConfig({ ...config, adjustment_magnitude: 9, recommended_adjustment_magnitude: 9 })).toBe(true);
    // An event opened before #655 with the defaults of then (it is in results: DEC-39 kept it)
    // is still a recommended configuration, not a custom one.
    const before655 = { ...config, quality_good_threshold: 0.6, quality_bad_threshold: 0.3, adjustment_magnitude: 3, recommended_adjustment_magnitude: 1 };
    expect(isRecommendedConfig(before655)).toBe(true);
    expect(isRecommendedConfig({ ...before655, quality_bad_threshold: 0.35 })).toBe(false);
    expect(isRecommendedConfig({ ...before655, adjustment_magnitude: 4 })).toBe(false);
    expect(isRecommendedConfig({ ...config, min_evaluations_per_file: 1 })).toBe(false);
    expect(isRecommendedConfig({ ...config, attachments_per_evaluator: 5, min_evaluations_per_file: 3 })).toBe(
      true
    );
  });
});
