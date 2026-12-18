import React from 'react';
import { MemoryRouter } from 'react-router-dom';
import { renderHook } from '@testing-library/react';
import { invitationStorageKey, readStoredInvitationCode, useInvitationCode } from './useInvitationCode';

const at = (route: string) => ({ children }: { children: React.ReactNode }) => (
  <MemoryRouter initialEntries={[route]}>{children}</MemoryRouter>
);

describe('useInvitationCode', () => {
  beforeEach(() => sessionStorage.clear());

  it('[INS-02] the code of the fragment is the page code and is kept for its event, replacing an older one', () => {
    sessionStorage.setItem(invitationStorageKey('e-1'), 'Viejo_1');
    const { result } = renderHook(() => useInvitationCode('e-1'), { wrapper: at('/events/e-1#invite=Nuevo_1') });
    expect(result.current).toBe('Nuevo_1');
    expect(readStoredInvitationCode('e-1')).toBe('Nuevo_1');
  });

  it('[INS-02][EXP-10] without a fragment the page uses the code kept for that event, never another event\'s', () => {
    sessionStorage.setItem(invitationStorageKey('e-1'), 'Ab_9-x');
    expect(renderHook(() => useInvitationCode('e-1'), { wrapper: at('/events/e-1') }).result.current).toBe('Ab_9-x');
    expect(renderHook(() => useInvitationCode('e-2'), { wrapper: at('/events/e-2') }).result.current).toBeNull();
  });

  it('[INS-02] the key is one per event', () => {
    expect(invitationStorageKey('e-1')).toBe('openparallax.invitation.e-1');
  });
});
