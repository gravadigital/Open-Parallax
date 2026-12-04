import React, { useEffect, useRef, useState } from 'react';
import { useNavigate, useSearchParams } from 'react-router-dom';
import AuthLayout from '../../components/layout/auth-layout/AuthLayout';
import EmailVerificationCallout from '../../components/auth/email-verification-callout/EmailVerificationCallout';
import { Button, Callout } from '../../components/ui';
import { useAuth } from '../../context/AuthContext';
import { ApiError } from '../../config/api';
import { messageKeyForError, useT } from '../../i18n';
import type { TranslationKey } from '../../i18n';
import { UserService } from '../../services/api';

type View = 'checking' | 'success' | 'invalid' | 'error';

// The token is the only thing sent: INVALID_PAYLOAD means a malformed link (cut by a mail client,
// mistyped), which is a link that does not exist (ACC-E17).
const TOKEN_ERRORS = ['INVALID_VERIFICATION_TOKEN', 'EXPIRED_VERIFICATION_TOKEN', 'INVALID_PAYLOAD'];

/**
 * Adonde lleva el enlace del email de verificación (ACC-13): lo verifica con o sin sesión. Un
 * enlace que no existe, ya se usó, venció o no trae token dice «El enlace no es válido o venció» y,
 * con sesión y el email sin verificar, ofrece «Reenviar enlace» (ACC-E17, ACC-E18).
 */
const VerifyEmailPage: React.FC = () => {
  const { t } = useT();
  const navigate = useNavigate();
  const { user, updateUser } = useAuth();
  const [searchParams] = useSearchParams();
  const token = searchParams.get('token') ?? '';

  const [view, setView] = useState<View>(token ? 'checking' : 'invalid');
  const [errorKey, setErrorKey] = useState<TranslationKey>('errors.generic');
  const [attempt, setAttempt] = useState(0);
  const headingRef = useRef<HTMLHeadingElement>(null);
  // El enlace sirve una vez: en desarrollo, StrictMode corre el efecto dos veces y la segunda
  // llamada lo encontraría usado.
  const sentFor = useRef<string | null>(null);
  const userRef = useRef(user);
  userRef.current = user;

  useEffect(() => {
    if (!token) return;
    const key = `${token}#${attempt}`;
    if (sentFor.current === key) return;
    sentFor.current = key;
    setView('checking');
    UserService.verifyEmail(token)
      .then(({ userId }) => {
        if (userRef.current && userRef.current.id === userId) updateUser({ emailVerified: true });
        setView('success');
      })
      .catch((err) => {
        if (err instanceof ApiError && err.code && TOKEN_ERRORS.includes(err.code)) {
          setView('invalid');
        } else {
          setErrorKey(messageKeyForError(err));
          setView('error');
        }
      });
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [token, attempt]);

  useEffect(() => {
    if (view !== 'checking') headingRef.current?.focus();
  }, [view]);

  const titles: Record<View, TranslationKey> = {
    checking: 'auth.verify.checkingTitle',
    success: 'auth.verify.successTitle',
    invalid: 'auth.verify.invalidTitle',
    error: 'auth.verify.errorTitle',
  };

  return (
    <AuthLayout brandTitle={t('auth.verify.brandTitle')} title={t(titles[view])} headingRef={headingRef}>
      <div className="ly-auth__form" aria-live="polite">
        {view === 'success' && (
          <>
            <p className="ly-auth__text">{t('auth.verify.successBody')}</p>
            <Button size="lg" fullWidth onClick={() => navigate('/events')}>
              {t('auth.verify.goToEvents')}
            </Button>
          </>
        )}
        {view === 'invalid' && (
          <>
            <p className="ly-auth__text">{t('auth.verify.invalidBody')}</p>
            {user && user.emailVerified !== true && (
              <EmailVerificationCallout email={user.email} message="auth.emailVerification.pending" tone="info" />
            )}
            <Button size="lg" fullWidth variant="secondary" onClick={() => navigate('/events')}>
              {t('auth.verify.goToEvents')}
            </Button>
          </>
        )}
        {view === 'error' && (
          <Callout tone="error" action={{ label: t('common.retry'), onClick: () => setAttempt((n) => n + 1) }}>
            {t(errorKey)}
          </Callout>
        )}
      </div>
    </AuthLayout>
  );
};

export default VerifyEmailPage;
