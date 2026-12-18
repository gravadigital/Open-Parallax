import React, { useEffect, useRef, useState } from 'react';
import { Navigate, useLocation, useNavigate } from 'react-router-dom';
import AuthLayout from '../../components/layout/auth-layout/AuthLayout';
import { Button, Callout, TextField } from '../../components/ui';
import { useAuth } from '../../context/AuthContext';
import { DISPLAY_NAME_MAX_LENGTH, safeNextPath, validateDisplayName } from '../../domain';
import { ApiError } from '../../config/api';
import { scopedMessageKeyForError, useT } from '../../i18n';
import type { TranslationKey } from '../../i18n';
import { GoogleAuthService, UserService } from '../../services/api';
import { markGooglePasswordRemoved } from '../../components/auth/google-link-notice/GoogleLinkNotice';

/**
 * Lo que el paso recibe por el estado del router: o la credencial de Google de una cuenta nueva
 * (ACC-03), o la sesión de una cuenta recuperada con Google cuyo nombre está por elegir (ACC-16).
 */
interface PendingNameChoice {
  googleToken: string | null;
  sessionToken: string | null;
  suggestedName: string;
  next: string | null;
  /** ACC-12: la vinculación borró la contraseña; el aviso va después de elegir el nombre. */
  passwordRemoved: boolean;
}

// ACC-E29: the Google identity already has an account (with another email): sign in.
const PAGE_ERROR_CODES = [
  'INVALID_GOOGLE_TOKEN',
  'GOOGLE_API_ERROR',
  'INVALID_PAYLOAD',
  'GOOGLE_IDENTITY_ALREADY_EXISTS',
  'NAME_NOT_PENDING', // ACC-E30
];

const nonEmpty = (v: unknown): string | null => (typeof v === 'string' && v !== '' ? v : null);

/** Lee el estado del router; devuelve `null` si no trae una credencial de Google ni una sesión. */
const readPending = (state: unknown): PendingNameChoice | null => {
  if (!state || typeof state !== 'object') return null;
  const { googleToken, sessionToken, suggestedName, next, passwordRemoved } = state as Record<string, unknown>;
  const pending: PendingNameChoice = {
    googleToken: nonEmpty(googleToken),
    sessionToken: nonEmpty(sessionToken),
    suggestedName: typeof suggestedName === 'string' ? suggestedName : '',
    next: typeof next === 'string' ? next : null,
    passwordRemoved: passwordRemoved === true,
  };
  return pending.googleToken || pending.sessionToken ? pending : null;
};

/**
 * Último paso del primer ingreso con Google (ACC-03), y el mismo paso para quien recupera con
 * Google una cuenta cuyo email no estaba verificado (ACC-16). La credencial o la sesión vive solo
 * en memoria: se copia del estado del router y se borra de `history.state` al montar, así una
 * recarga o un acceso directo no la encuentran y vuelven a `/login`. La sesión de ACC-16 se guarda
 * recién con el nombre elegido: el nombre anterior nunca se muestra como el del dueño.
 */
const CompleteProfilePage: React.FC = () => {
  const { t } = useT();
  const { login } = useAuth();
  const navigate = useNavigate();
  const location = useLocation();

  const [pending] = useState(() => readPending(location.state));
  const [name, setName] = useState(pending?.suggestedName ?? '');
  const [nameError, setNameError] = useState<TranslationKey | undefined>();
  const [formError, setFormError] = useState<TranslationKey | null>(null);
  const [submitting, setSubmitting] = useState(false);
  const inputRef = useRef<HTMLInputElement | HTMLTextAreaElement>(null);

  useEffect(() => {
    if (!pending) return;
    if (location.state !== null) navigate(location.pathname, { replace: true, state: null });
    inputRef.current?.focus();
    inputRef.current?.select();
    // Solo al montar: `location.state` ya se copió a `pending`.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  if (!pending) return <Navigate to="/login" replace />;

  const handleSubmit = async (e: React.FormEvent<HTMLFormElement>): Promise<void> => {
    e.preventDefault();
    setFormError(null);
    const invalid = validateDisplayName(name);
    if (invalid) {
      setNameError(invalid);
      inputRef.current?.focus();
      return;
    }
    setSubmitting(true);
    try {
      if (pending.sessionToken) {
        const user = await UserService.chooseName(pending.sessionToken, name.trim());
        // ACC-12, después del nombre: el aviso lo muestra el layout al llegar.
        if (pending.passwordRemoved) markGooglePasswordRemoved();
        login(user, pending.sessionToken);
      } else if (pending.googleToken) {
        const { user, token } = await GoogleAuthService.register(pending.googleToken, name.trim());
        login(user, token);
      }
      navigate(safeNextPath(pending.next), { replace: true });
    } catch (err) {
      if (err instanceof ApiError && err.code === 'USERNAME_ALREADY_EXISTS') {
        setNameError('auth.completeProfile.nameTaken');
        inputRef.current?.focus();
      } else if (err instanceof ApiError && err.code === 'EMAIL_ALREADY_EXISTS') {
        // ACC-E15: the same text as the password register (ACC-E3).
        setFormError('auth.register.emailTaken');
      } else {
        setFormError(scopedMessageKeyForError(err, PAGE_ERROR_CODES, 'auth.completeProfile.error'));
      }
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <AuthLayout brandTitle={t('auth.completeProfile.brandTitle')} title={t('auth.completeProfile.title')}>
      <p className="ly-auth__text">{t('auth.completeProfile.explanation')}</p>
      <form className="ly-auth__form" onSubmit={handleSubmit} noValidate>
        <TextField
          ref={inputRef}
          name="name"
          size="lg"
          label={t('auth.completeProfile.name')}
          placeholder={t('auth.completeProfile.namePlaceholder')}
          autoComplete="nickname"
          maxLength={DISPLAY_NAME_MAX_LENGTH}
          required
          value={name}
          onChange={(e) => {
            setName(e.target.value);
            setNameError(undefined);
          }}
          error={nameError && t(nameError)}
        />
        {formError && <Callout tone="error">{t(formError)}</Callout>}
        <Button
          type="submit"
          size="lg"
          fullWidth
          loading={submitting}
          loadingLabel={t('auth.completeProfile.submitting')}
        >
          {t('auth.completeProfile.submit')}
        </Button>
      </form>
    </AuthLayout>
  );
};

export default CompleteProfilePage;
