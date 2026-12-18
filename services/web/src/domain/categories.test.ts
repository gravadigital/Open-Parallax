import { CATEGORIES, DEFAULT_CATEGORY, isCategory, parseCategoryFilter, toCategory } from './categories';
import { changedEventFields, EMPTY_EVENT_FORM, hasEventFormData, toEventInput } from './eventForm';

describe('categories', () => {
  it('[EVE-01] the closed list of 10 in the order of the api, «other» by default', () => {
    expect(CATEGORIES).toEqual([
      'science', 'technology', 'health', 'education', 'arts',
      'environment', 'business', 'society', 'engineering', 'other',
    ]);
    expect(DEFAULT_CATEGORY).toBe('other');
    expect(EMPTY_EVENT_FORM.category).toBe('other');
  });

  it('[782-AC-01] an unknown or missing category is «other»', () => {
    expect(toCategory(undefined)).toBe('other');
    expect(toCategory('sports')).toBe('other');
    expect(toCategory('science')).toBe('science');
    expect(isCategory('Science')).toBe(false);
  });

  it('[EXP-11] the filter of the address is «all» unless it is a category', () => {
    expect(parseCategoryFilter(null)).toBe('all');
    expect(parseCategoryFilter('creation')).toBe('all');
    expect(parseCategoryFilter('health')).toBe('health');
  });

  it('[EVE-01][EVE-05] the form sends the category on create and only when it changed on edit', () => {
    const values = { ...EMPTY_EVENT_FORM, name: 'Afiches', description: 'Diseña el afiche', category: 'arts' as const };
    expect(toEventInput(values)).toMatchObject({ category: 'arts' });
    expect(changedEventFields(values, { ...values, category: 'science' })).toEqual({ category: 'science' });
    expect(changedEventFields(values, values)).toEqual({});
    expect(hasEventFormData({ ...EMPTY_EVENT_FORM, category: 'science' })).toBe(true);
  });
});
