import type { VotingConfigPreview } from './voting';
import {
  ADJUSTMENT_MIN,
  MIN_EVALUATIONS_MAX,
  defaultPenaltyFor,
  isBelowRecommendedM,
  recommendedAdjustmentFor,
  initialVotingDraft,
  isRecommendedConfig,
  validateVotingDraft,
  DEFAULT_QUALITY_LEVEL,
  QUALITY_LEVELS,
  qualityLevelOptions,
  recommendedMinEvaluations,
} from './voting';

describe('voting', () => {
  it('TS-86: evaluaciones recomendadas y constantes', () => {
    expect(recommendedMinEvaluations(2)).toBe(2);
    expect(recommendedMinEvaluations(3)).toBe(3);
    expect(recommendedMinEvaluations(5)).toBe(3);
    expect(QUALITY_LEVELS).toEqual(['flexible', 'balanced', 'strict']);
    expect(DEFAULT_QUALITY_LEVEL).toBe('balanced');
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
    quality_levels: ['flexible', 'balanced', 'strict'],
    defaults: {
      quality_level: 'balanced',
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
    quality_levels: ['flexible', 'balanced', 'strict'],
    defaults: {
      quality_level: 'balanced',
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
      quality_level: 'balanced',
      non_evaluator_sanction: 'exclusion',
      non_evaluator_penalty: 10,
    });
    expect(initialVotingDraft({ ...preview, recommended_m: 5, max_m: 7 }).min_evaluations_per_file).toBe(3);
    expect([ADJUSTMENT_MIN, MIN_EVALUATIONS_MAX]).toEqual([1, 20]);
  });

  it('[VOT-19] the level starts at the default the api reports, balanced without one', () => {
    expect(initialVotingDraft(preview).quality_level).toBe('balanced');
    const { quality_level: _ignored, ...withoutLevel } = preview.defaults;
    expect(initialVotingDraft({ ...preview, defaults: withoutLevel }).quality_level).toBe('balanced');
  });

  it('[VOT-19] the options are the levels the api reports, in its order, and only the known ones', () => {
    expect(qualityLevelOptions(preview)).toEqual(['flexible', 'balanced', 'strict']);
    expect(qualityLevelOptions({ ...preview, quality_levels: undefined })).toEqual(['flexible', 'balanced', 'strict']);
    expect(
      qualityLevelOptions({ ...preview, quality_levels: ['strict', 'extreme', 'balanced'] as unknown as VotingConfigPreview['quality_levels'] })
    ).toEqual(['strict', 'balanced']);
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
    expect(validateVotingDraft({ ...draft, quality_level: 'strict' }, cap)).toBeNull();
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

  it('[VOT-11] TS-8: recomendados vs personalizados', () => {
    const config = {
      ...draft,
      quality_level: 'balanced' as const,
      recommended_adjustment_magnitude: 1,
    };
    expect(isRecommendedConfig(config)).toBe(true);
    expect(isRecommendedConfig({ ...config, quality_level: 'strict' })).toBe(false);
    expect(isRecommendedConfig({ ...config, quality_level: 'flexible' })).toBe(false);
    // A configuration from before #779 without a level shows as custom quality settings.
    expect(isRecommendedConfig({ ...config, quality_level: null })).toBe(false);
    expect(isRecommendedConfig({ ...config, quality_level: undefined })).toBe(false);
    // n is recommended when it is the one the api recommends for the event's k and m.
    expect(isRecommendedConfig({ ...config, adjustment_magnitude: 2 })).toBe(false);
    expect(isRecommendedConfig({ ...config, adjustment_magnitude: 9, recommended_adjustment_magnitude: 9 })).toBe(true);
    expect(isRecommendedConfig({ ...config, min_evaluations_per_file: 1 })).toBe(false);
    expect(isRecommendedConfig({ ...config, attachments_per_evaluator: 5, min_evaluations_per_file: 3 })).toBe(
      true
    );
    expect(isRecommendedConfig({ ...config, non_evaluator_sanction: 'penalty' })).toBe(false);
  });
});
