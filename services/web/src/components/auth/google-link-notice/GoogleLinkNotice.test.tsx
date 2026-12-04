import React from 'react';
import { screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import GoogleLinkNotice from './GoogleLinkNotice';
import { renderWithProviders } from '../../../test-utils/renderWithProviders';

describe('GoogleLinkNotice', () => {
  it('[ACC-12] after a Google sign-in that removed the password, it says the account now enters with Google', () => {
    renderWithProviders(<GoogleLinkNotice />, {
      initialEntry: { pathname: '/events/abc', search: '?tab=1', state: { notice: 'googlePasswordRemoved' } },
    });

    const notice = screen.getByRole('status');
    expect(notice).toHaveTextContent('Tu cuenta ahora entra con Google.');
    expect(notice).toHaveTextContent('Si quieres usar también una contraseña, créala con «¿La olvidaste?».');
    // The router state is cleared so a reload does not repeat it, keeping the page where it was.
    expect(screen.getByTestId('location-state')).toHaveTextContent('null');
    expect(screen.getByTestId('location')).toHaveTextContent('/events/abc');

    userEvent.click(screen.getByRole('button', { name: 'Entendido' }));
    expect(screen.queryByText('Tu cuenta ahora entra con Google.')).toBeNull();
  });

  it('[ACC-12] in English', () => {
    renderWithProviders(<GoogleLinkNotice />, {
      initialEntry: { pathname: '/', state: { notice: 'googlePasswordRemoved' } },
      locale: 'en',
    });
    expect(screen.getByRole('status')).toHaveTextContent('Your account now signs in with Google.');
  });

  it('[ACC-12] says nothing on an ordinary arrival', () => {
    renderWithProviders(<GoogleLinkNotice />, { initialEntry: { pathname: '/', state: { notice: 'eventCreated' } } });
    expect(screen.queryByText('Tu cuenta ahora entra con Google.')).toBeNull();
  });
});
