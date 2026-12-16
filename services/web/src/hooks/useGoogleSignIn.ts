import { useCallback, useState } from 'react';
import { useNavigate } from 'react-router-dom';
import { useAuth } from '../context/AuthContext';
import { safeNextPath } from '../domain/redirect';
import { scopedMessageKeyForError } from '../i18n';
import type { TranslationKey } from '../i18n';
import { GoogleAuthService } from '../services/api';
import { markGooglePasswordRemoved } from '../components/auth/google-link-notice/GoogleLinkNotice';
import type { User } from '../types';

const GOOGLE_ERROR_CODES = ['INVALID_GOOGLE_TOKEN', 'GOOGLE_API_ERROR', 'GOOGLE_IDENTITY_MISMATCH'] as const;

export interface GoogleSignIn {
  busy: boolean;
  error: TranslationKey | null;
  onToken: (accessToken: string) => Promise<void>;
  onError: () => void;
}

/**
 * Flujo de dos pasos de Google compartido por login y registro: usuario existente → sesión y `next`;
 * si la vinculación borró la contraseña, con el aviso (ACC-12); usuario nuevo → `/complete-profile`, con la credencial solo en el estado del router (nunca en
 * almacenamiento persistente); usuario existente con el nombre por elegir (ACC-16) → el mismo paso,
 * con la sesión solo en el estado del router, y el aviso de ACC-12 después de elegirlo.
 */
export const useGoogleSignIn = (next: string | null): GoogleSignIn => {
  const { login } = useAuth();
  const navigate = useNavigate();
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<TranslationKey | null>(null);

  const onToken = useCallback(
    async (accessToken: string): Promise<void> => {
      setBusy(true);
      setError(null);
      try {
        const result = await GoogleAuthService.verify(accessToken);
        if (result.status === 'existing_user' && result.token && result.user?.name_required) {
          // ACC-16: the account was recovered with its email unverified; its name was chosen by
          // whoever registered the email. The session stays in memory until the owner chooses one.
          navigate('/complete-profile', {
            state: {
              sessionToken: result.token,
              suggestedName: result.profile?.suggested_name ?? '',
              next,
              passwordRemoved: result.password_removed === true,
            },
          });
        } else if (result.status === 'existing_user' && result.token && result.user) {
          const user: User = {
            id: result.user.id,
            name: result.user.username,
            email: result.user.email,
            role: 'participant',
            joinedEventIDs: [],
            createdEventIDs: [],
            emailVerified: result.user.email_verified === true,
          };
          // ACC-12: la vinculación borró la contraseña; el aviso lo muestra el layout al llegar.
          if (result.password_removed) markGooglePasswordRemoved();
          login(user, result.token);
          navigate(safeNextPath(next), { replace: true });
        } else if (result.status === 'new_user') {
          navigate('/complete-profile', {
            state: {
              googleToken: accessToken,
              suggestedName: result.profile?.suggested_name ?? '',
              next,
            },
          });
        } else {
          setError('auth.google.error');
        }
      } catch (err) {
        setError(scopedMessageKeyForError(err, GOOGLE_ERROR_CODES, 'auth.google.error'));
      } finally {
        setBusy(false);
      }
    },
    [login, navigate, next]
  );

  const onError = useCallback((): void => setError('auth.google.error'), []);

  return { busy, error, onToken, onError };
};
