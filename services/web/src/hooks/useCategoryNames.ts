import { useMemo } from 'react';
import { CATEGORIES } from '../domain/categories';
import type { CategoryId } from '../domain/categories';
import { useT } from '../i18n';
import type { TranslationKey } from '../i18n';

/** Nombre de cada categoría del evento en el idioma activo. */
export const useCategoryNames = (): Record<CategoryId, string> => {
  const { t } = useT();
  return useMemo(
    () =>
      Object.fromEntries(
        CATEGORIES.map((id) => [id, t(`category.names.${id}` as TranslationKey)])
      ) as Record<CategoryId, string>,
    [t]
  );
};
