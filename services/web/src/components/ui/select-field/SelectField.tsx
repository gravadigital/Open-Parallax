import React from 'react';
import { ChevronDownIcon } from '../icons/Icons';
import '../visually-hidden.css';
import './SelectField.css';

export interface SelectFieldOption {
  value: string;
  label: string;
}

export interface SelectFieldProps {
  label: string;
  /** Oculta la etiqueta a la vista; sigue siendo el nombre accesible. */
  labelHidden?: boolean;
  options: SelectFieldOption[];
  value: string;
  onChange: (value: string) => void;
  /** Ícono al inicio del campo. */
  icon?: React.ReactNode;
  className?: string;
}

/** Lista desplegable nativa con el aspecto de los campos de texto. */
const SelectField: React.FC<SelectFieldProps> = ({
  label,
  labelHidden = false,
  options,
  value,
  onChange,
  icon,
  className,
}) => {
  const id = React.useId();
  return (
    <div className={['ui-select-field', className ?? ''].filter(Boolean).join(' ')}>
      <label htmlFor={id} className={labelHidden ? 'ui-visually-hidden' : 'ui-select-field__label'}>
        {label}
      </label>
      <div className={`ui-select-field__box${icon ? ' ui-select-field__box--icon' : ''}`}>
        {icon && <span className="ui-select-field__icon">{icon}</span>}
        <select
          id={id}
          className="ui-select-field__control"
          value={value}
          onChange={(event) => onChange(event.target.value)}
        >
          {options.map((option) => (
            <option key={option.value} value={option.value}>
              {option.label}
            </option>
          ))}
        </select>
        <ChevronDownIcon className="ui-select-field__chevron" width={18} height={18} />
      </div>
    </div>
  );
};

export default SelectField;
