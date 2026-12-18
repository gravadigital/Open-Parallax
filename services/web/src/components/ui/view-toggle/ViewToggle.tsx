import React from 'react';
import './ViewToggle.css';

export interface ViewToggleOption<V extends string> {
  value: V;
  label: string;
  icon?: React.ReactNode;
}

export interface ViewToggleProps<V extends string> {
  options: ViewToggleOption<V>[];
  value: V;
  onChange: (value: V) => void;
  /** Nombre del grupo, p. ej. «Cómo ver los eventos». */
  label: string;
}

/** Botones excluyentes para elegir cómo se ve un listado (lista o cuadrícula). */
function ViewToggle<V extends string>({ options, value, onChange, label }: ViewToggleProps<V>): React.JSX.Element {
  return (
    <div className="ui-view-toggle" role="group" aria-label={label}>
      {options.map((option) => (
        <button
          key={option.value}
          type="button"
          className="ui-view-toggle__option"
          aria-pressed={option.value === value}
          onClick={() => onChange(option.value)}
        >
          {option.icon}
          <span>{option.label}</span>
        </button>
      ))}
    </div>
  );
}

export default ViewToggle;
