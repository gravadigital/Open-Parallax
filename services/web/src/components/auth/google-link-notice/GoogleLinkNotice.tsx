import React from 'react';
import { Callout } from '../../ui';
import { useT } from '../../../i18n';
import './GoogleLinkNotice.css';

const STORAGE_KEY = 'googlePasswordRemoved';

/**
 * Lo llama quien entró con Google cuando la api dice que la vinculación borró la contraseña.
 * Va por `sessionStorage` y no por el state de la navegación: al iniciar sesión, `/login` también
 * redirige a `next` (sin state) y podía pisarlo.
 */
export const markGooglePasswordRemoved = (): void => {
  sessionStorage.setItem(STORAGE_KEY, '1');
};

/**
 * ACC-12: entrar con Google vinculó la cuenta por su email y le borró la contraseña (ACC-04).
 * Se lee una sola vez, para que recargar no lo repita; queda a la vista hasta que se cierra.
 */
const GoogleLinkNotice: React.FC = () => {
  const { t } = useT();
  const [open, setOpen] = React.useState(() => sessionStorage.getItem(STORAGE_KEY) === '1');

  React.useEffect(() => {
    sessionStorage.removeItem(STORAGE_KEY);
  }, []);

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
