import React from 'react';
import {
  BriefcaseIcon,
  CodeIcon,
  FlaskIcon,
  LeafIcon,
  PaletteIcon,
  PeopleIcon,
  PulseIcon,
  SchoolIcon,
  ShapesIcon,
  ToolIcon,
} from '../../ui/icons/Icons';
import type { IconProps } from '../../ui/icons/Icons';
import { categoryColorVars } from '../../../domain/categories';
import type { CategoryId } from '../../../domain/categories';
import './CategoryIcon.css';

/** El ícono de cada categoría, el mismo de la propuesta visual (#782). */
export const CATEGORY_GLYPHS: Record<CategoryId, React.FC<IconProps>> = {
  science: FlaskIcon,
  technology: CodeIcon,
  health: PulseIcon,
  education: SchoolIcon,
  arts: PaletteIcon,
  environment: LeafIcon,
  business: BriefcaseIcon,
  society: PeopleIcon,
  engineering: ToolIcon,
  other: ShapesIcon,
};

export interface CategoryIconProps {
  category: CategoryId;
  /** `md` (40 px) en la tarjeta, `sm` (36 px) en la fila del listado. */
  size?: 'sm' | 'md';
}

/** Cuadrado con el ícono de la categoría en su color. Es decorativo: el nombre va al lado. */
const CategoryIcon: React.FC<CategoryIconProps> = ({ category, size = 'md' }) => {
  const Glyph = CATEGORY_GLYPHS[category];
  const { fg, bg } = categoryColorVars(category);
  return (
    <span
      className={`ev-category-icon ev-category-icon--${size}`}
      style={{ color: fg, background: bg }}
      data-category={category}
      aria-hidden="true"
    >
      <Glyph className="ev-category-icon__glyph" />
    </span>
  );
};

export default CategoryIcon;
