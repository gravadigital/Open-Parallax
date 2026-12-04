import React from 'react';
import { Callout } from '../../ui';
import { scopedMessageKeyForError, useT } from '../../../i18n';
import type { TranslationKey } from '../../../i18n';
import { UserService } from '../../../services/api';

/** Las respuestas de «Reenviar enlace» que la web explica (ACC-E19 a ACC-E22, ACC-E24). */
const RESEND_ERROR_CODES = [
  'VERIFICATION_EMAIL_TOO_SOON',
  'EMAIL_ALREADY_VERIFIED',
  'EMAIL_SEND_ERROR',
  'EMAIL_DISABLED',
  'TOO_MANY_REQUESTS',
] as const;

export interface EmailVerificationCalloutProps {
  /** El email de la cuenta de la sesión, al que llega el enlace. */
  email: string;
  /** El texto del aviso; recibe `{email}`. */
  message: TranslationKey;
  tone?: 'warning' | 'error' | 'info';
}

/**
 * Aviso de email sin verificar con «Reenviar enlace» (INS-10, ACC-E17): pide otro enlace para la
 * cuenta de la sesión (ACC-14) y dice cómo salió.
 */
const EmailVerificationCallout: React.FC<EmailVerificationCalloutProps> = ({ email, message, tone = 'warning' }) => {
  const { t } = useT();
  const [busy, setBusy] = React.useState(false);
  const [result, setResult] = React.useState<{ tone: 'success' | 'error'; key: TranslationKey } | null>(null);

  const resend = async (): Promise<void> => {
    setBusy(true);
    setResult(null);
    try {
      await UserService.resendVerificationEmail();
      setResult({ tone: 'success', key: 'auth.emailVerification.resent' });
    } catch (err) {
      setResult({ tone: 'error', key: scopedMessageKeyForError(err, RESEND_ERROR_CODES, 'errors.EMAIL_SEND_ERROR') });
    } finally {
      setBusy(false);
    }
  };

  return (
    <>
      <Callout
        tone={tone}
        action={{ label: busy ? t('auth.emailVerification.resending') : t('auth.emailVerification.resend'), onClick: resend, busy }}
      >
        {t(message, { email })}
      </Callout>
      <div role="status" aria-live="polite">
        {result && <Callout tone={result.tone}>{t(result.key, { email })}</Callout>}
      </div>
    </>
  );
};

export default EmailVerificationCallout;
