import React from 'react';
import { screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import GoogleLinkNotice, { markGooglePasswordRemoved } from './GoogleLinkNotice';
import { renderWithProviders } from '../../../test-utils/renderWithProviders';

beforeEach(() => sessionStorage.clear());

describe('GoogleLinkNotice', () => {
  it('[ACC-12] after a Google sign-in that removed the password, it says the account now enters with Google', () => {
    markGooglePasswordRemoved();
    renderWithProviders(<GoogleLinkNotice />, { route: '/events/abc' });

    const notice = screen.getByRole('status');
    expect(notice).toHaveTextContent('Tu cuenta ahora entra con Google.');
    expect(notice).toHaveTextContent('Si quieres usar también una contraseña, créala con «¿La olvidaste?».');

    userEvent.click(screen.getByRole('button', { name: 'Entendido' }));
    expect(screen.queryByText('Tu cuenta ahora entra con Google.')).toBeNull();
  });

  it('[ACC-12] it is said once: arriving again (a reload) does not repeat it', () => {
    markGooglePasswordRemoved();
    const first = renderWithProviders(<GoogleLinkNotice />, { route: '/' });
    expect(screen.getByText('Tu cuenta ahora entra con Google.')).toBeInTheDocument();
    first.unmount();

    renderWithProviders(<GoogleLinkNotice />, { route: '/' });
    expect(screen.queryByText('Tu cuenta ahora entra con Google.')).toBeNull();
  });

  it('[ACC-12] in English', () => {
    markGooglePasswordRemoved();
    renderWithProviders(<GoogleLinkNotice />, { route: '/', locale: 'en' });
    expect(screen.getByRole('status')).toHaveTextContent('Your account now signs in with Google.');
  });

  it('[ACC-12] says nothing on an ordinary arrival', () => {
    renderWithProviders(<GoogleLinkNotice />, { route: '/' });
    expect(screen.queryByText('Tu cuenta ahora entra con Google.')).toBeNull();
  });
});
