/**
 * Categorías del evento (#782, DEC-64): lista cerrada de 10, cada una con su ícono y su color.
 *
 * Los identificadores y su orden son un contrato con la api (`Category` de
 * `_jflow/apis/api.openapi.yaml`, CHECK `valid_category`) y con los tokens
 * `category-{id}-fg` / `category-{id}-bg` de `src/styles/tokens.css`.
 */
export const CATEGORIES = [
  'science',
  'technology',
  'health',
  'education',
  'arts',
  'environment',
  'business',
  'society',
  'engineering',
  'other',
] as const;

export type CategoryId = (typeof CATEGORIES)[number];

export const DEFAULT_CATEGORY: CategoryId = 'other';

export const isCategory = (value: unknown): value is CategoryId =>
  typeof value === 'string' && (CATEGORIES as readonly string[]).includes(value);

/** Una categoría desconocida o ausente es «Otra» (782-AC-01). */
export const toCategory = (value: unknown): CategoryId =>
  isCategory(value) ? value : DEFAULT_CATEGORY;

/** Filtro de categoría de la URL: «Todas» cuando falta o no es una categoría. */
export type CategoryFilter = 'all' | CategoryId;

export const parseCategoryFilter = (raw: string | null): CategoryFilter =>
  isCategory(raw) ? raw : 'all';

/** Variables CSS del color de texto y del fondo de la categoría. */
export const categoryColorVars = (id: CategoryId): { fg: string; bg: string } => ({
  fg: `var(--category-${id}-fg)`,
  bg: `var(--category-${id}-bg)`,
});
