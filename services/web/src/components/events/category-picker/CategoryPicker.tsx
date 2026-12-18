import React from 'react';
import { CATEGORY_GLYPHS } from '../category-icon/CategoryIcon';
import { useCategoryNames } from '../../../hooks/useCategoryNames';
import { CATEGORIES, categoryColorVars } from '../../../domain/categories';
import type { CategoryId } from '../../../domain/categories';
import './CategoryPicker.css';

export interface CategoryPickerProps {
  value: CategoryId;
  onChange: (value: CategoryId) => void;
  label: string;
  help?: string;
}

/** Elige la categoría del evento entre las 10, cada una con su ícono (EVE-02). */
const CategoryPicker: React.FC<CategoryPickerProps> = ({ value, onChange, label, help }) => {
  const names = useCategoryNames();
  const helpId = React.useId();
  return (
    <fieldset className="ev-category-picker" aria-describedby={help ? helpId : undefined}>
      <legend className="ev-category-picker__legend">{label}</legend>
      <div className="ev-category-picker__options">
        {CATEGORIES.map((id) => {
          const Glyph = CATEGORY_GLYPHS[id];
          return (
            <button
              key={id}
              type="button"
              className="ev-category-picker__chip"
              aria-pressed={value === id}
              onClick={() => onChange(id)}
            >
              <span className="ev-category-picker__icon" style={{ color: categoryColorVars(id).fg }}>
                <Glyph width={18} height={18} />
              </span>
              {names[id]}
            </button>
          );
        })}
      </div>
      {help && (
        <p className="ev-category-picker__help" id={helpId}>
          {help}
        </p>
      )}
    </fieldset>
  );
};

export default CategoryPicker;
