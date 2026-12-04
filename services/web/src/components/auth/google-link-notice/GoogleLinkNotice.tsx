import React from 'react';
import { useLocation, useNavigate } from 'react-router-dom';
import { Callout } from '../../ui';
import { useT } from '../../../i18n';
import './GoogleLinkNotice.css';

/** Valor de `location.state.notice` con el que llega quien entró con Google y perdió la contraseña. */
export const GOOGLE_PASSWORD_REMOVED_NOTICE = 'googlePasswordRemoved';

/**
 * ACC-12: entrar con Google vinculó la cuenta por su email y le borró la contraseña (ACC-04).
 * Llega por el state de la navegación, que se limpia para que recargar no lo repita; queda a la
 * vista hasta que se cierra.
 */
const GoogleLinkNotice: React.FC = () => {
  const { t } = useT();
  const location = useLocation();
  const navigate = useNavigate();
  const arrived = (location.state as { notice?: string } | null)?.notice === GOOGLE_PASSWORD_REMOVED_NOTICE;
  const [open, setOpen] = React.useState(arrived);

  React.useEffect(() => {
    if (!arrived) return;
    setOpen(true);
    navigate(
      { pathname: location.pathname, search: location.search, hash: location.hash },
      { replace: true, state: null }
    );
  }, [arrived, location.pathname, location.search, location.hash, navigate]);

  if (!open) return null;
  return (
    <div role="status" aria-live="polite" className="ly-google-link-notice">
      <Callout
        tone="info"
        title={t('auth.google.passwordRemovedTitle')}
        action={{ label: t('auth.google.passwordRemovedDismiss'), onClick: () => setOpen(false) }}
      >
        {t('auth.google.passwordRemovedText')}
      </Callout>
    </div>
  );
};

export default GoogleLinkNotice;
