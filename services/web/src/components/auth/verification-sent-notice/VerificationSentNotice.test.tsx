import React from 'react';
import { screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import VerificationSentNotice, { markVerificationSent } from './VerificationSentNotice';
import { renderWithProviders } from '../../../test-utils/renderWithProviders';

beforeEach(() => sessionStorage.clear());

describe('VerificationSentNotice', () => {
  it('[ACC-01] after creating the account it says the link was sent to its email', () => {
    markVerificationSent('ana@example.com');
    renderWithProviders(<VerificationSentNotice />, { route: '/events' });

    expect(screen.getByRole('status')).toHaveTextContent('Te enviamos un enlace a ana@example.com para confirmar tu email.');
    userEvent.click(screen.getByRole('button', { name: 'Entendido' }));
    expect(screen.queryByText(/Te enviamos un enlace/)).toBeNull();
  });

  it('[ACC-01] it is said once: a reload does not repeat it', () => {
    markVerificationSent('ana@example.com');
    renderWithProviders(<VerificationSentNotice />).unmount();
    renderWithProviders(<VerificationSentNotice />);
    expect(screen.queryByText(/Te enviamos un enlace/)).toBeNull();
  });

  it('[ACC-01] in English', () => {
    markVerificationSent('ana@example.com');
    renderWithProviders(<VerificationSentNotice />, { locale: 'en' });
    expect(screen.getByRole('status')).toHaveTextContent('We sent a link to ana@example.com to confirm your email.');
  });
});
