import React from 'react';
import { useLocation } from 'react-router-dom';
import { invitationCodeFromHash } from '../domain/invitations';

/**
 * The invitation code of a private event is kept in this tab's `sessionStorage`, one key per event,
 * so it never travels in a query string (`/login?next=…`): signing in, creating an account or
 * reloading comes back to `/events/{id}` and the page still sends the same code (EXP-10, INS-02).
 */
export const invitationStorageKey = (eventId: string): string => `openparallax.invitation.${eventId}`;

export const readStoredInvitationCode = (eventId: string): string | null => {
  try {
    return sessionStorage.getItem(invitationStorageKey(eventId)) || null;
  } catch {
    return null; // Storage unavailable (private mode): only the fragment counts.
  }
};

export const storeInvitationCode = (eventId: string, code: string): void => {
  try {
    sessionStorage.setItem(invitationStorageKey(eventId), code);
  } catch {
    // Storage unavailable: the code lives only while the fragment is in the URL.
  }
};

/**
 * The code of the event page: the one of `#invite=` when the link was opened with it (it replaces an
 * older stored one), otherwise the one stored for that event in this tab.
 */
export const useInvitationCode = (eventId: string | undefined): string | null => {
  const location = useLocation();
  const hashCode = invitationCodeFromHash(location.hash);

  React.useEffect(() => {
    if (eventId && hashCode) storeInvitationCode(eventId, hashCode);
  }, [eventId, hashCode]);

  return React.useMemo(
    () => (eventId ? hashCode ?? readStoredInvitationCode(eventId) : null),
    [eventId, hashCode]
  );
};
