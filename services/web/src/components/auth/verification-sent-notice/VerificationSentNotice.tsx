import React from 'react';
import { Callout } from '../../ui';
import { useT } from '../../../i18n';
import '../google-link-notice/GoogleLinkNotice.css';

const STORAGE_KEY = 'verificationSentTo';

/**
 * Lo llama el registro cuando la api creó la cuenta y envió el enlace de verificación (ACC-01).
 * Va por `sessionStorage`, como el aviso de Google: el registro redirige a `next` sin state.
 */
export const markVerificationSent = (email: string): void => {
  sessionStorage.setItem(STORAGE_KEY, email);
};

/**
 * ACC-01: «Te enviamos un enlace a {email} para confirmar tu email.» al llegar después de crear la
 * cuenta. Se lee una sola vez, para que recargar no lo repita; queda a la vista hasta que se cierra.
 */
const VerificationSentNotice: React.FC = () => {
  const { t } = useT();
  const [email, setEmail] = React.useState<string | null>(() => sessionStorage.getItem(STORAGE_KEY));

  React.useEffect(() => {
    sessionStorage.removeItem(STORAGE_KEY);
  }, []);

  if (!email) return null;
  return (
    <div role="status" aria-live="polite" className="ly-google-link-notice">
      <Callout
        tone="info"
        action={{ label: t('auth.emailVerification.sentDismiss'), onClick: () => setEmail(null) }}
      >
        {t('auth.emailVerification.sent', { email })}
      </Callout>
    </div>
  );
};

export default VerificationSentNotice;
