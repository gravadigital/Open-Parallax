import React from 'react';
import './HelpTip.css';

export interface HelpTipProps {
  /** Nombre accesible del ícono: qué explica (por ejemplo, «Qué logra cada exigencia»). */
  label: string;
  /** La explicación que abre el ícono. */
  children: React.ReactNode;
}

/**
 * Ícono «?» que abre una explicación breve (VOT-20). Se abre con un clic, un toque o el teclado
 * (es un botón), y se cierra con Escape, con un clic o un toque fuera, o con el mismo ícono. La
 * explicación se anuncia en una región viva al abrirse.
 */
const HelpTip: React.FC<HelpTipProps> = ({ label, children }) => {
  const [open, setOpen] = React.useState(false);
  const rootRef = React.useRef<HTMLSpanElement>(null);
  const buttonRef = React.useRef<HTMLButtonElement>(null);
  const bubbleId = React.useId();

  React.useEffect(() => {
    if (!open) return undefined;
    // Escape se atiende antes que el diálogo que lo contiene: cierra la explicación, no el diálogo.
    const onKeyDown = (event: KeyboardEvent) => {
      if (event.key !== 'Escape') return;
      event.stopPropagation();
      event.preventDefault();
      setOpen(false);
      buttonRef.current?.focus();
    };
    const onPointerDown = (event: Event) => {
      if (rootRef.current && !rootRef.current.contains(event.target as Node)) setOpen(false);
    };
    window.addEventListener('keydown', onKeyDown, true);
    document.addEventListener('mousedown', onPointerDown);
    document.addEventListener('touchstart', onPointerDown);
    return () => {
      window.removeEventListener('keydown', onKeyDown, true);
      document.removeEventListener('mousedown', onPointerDown);
      document.removeEventListener('touchstart', onPointerDown);
    };
  }, [open]);

  return (
    <span ref={rootRef} className="ui-help-tip">
      <button
        ref={buttonRef}
        type="button"
        className="ui-help-tip__button"
        aria-label={label}
        aria-expanded={open}
        aria-controls={bubbleId}
        onClick={() => setOpen((value) => !value)}
      >
        <svg
          className="ui-help-tip__icon"
          width={16}
          height={16}
          viewBox="0 0 24 24"
          fill="none"
          stroke="currentColor"
          strokeWidth={2}
          strokeLinecap="round"
          strokeLinejoin="round"
          aria-hidden="true"
          focusable="false"
        >
          <circle cx="12" cy="12" r="10" />
          <path d="M9.1 9a3 3 0 0 1 5.8 1c0 2-3 3-3 3" />
          <path d="M12 17h.01" />
        </svg>
      </button>
      <span role="status" className="ui-help-tip__live">
        {open && (
          <span id={bubbleId} className="ui-help-tip__bubble">
            {children}
          </span>
        )}
      </span>
    </span>
  );
};

export default HelpTip;
