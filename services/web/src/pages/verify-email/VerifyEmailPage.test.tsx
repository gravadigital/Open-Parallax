import React from 'react';
import { Route, Routes } from 'react-router-dom';
import { screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import VerifyEmailPage from './VerifyEmailPage';
import { renderWithProviders, sampleUser } from '../../test-utils/renderWithProviders';
import { ApiError } from '../../config/api';
import { UserService } from '../../services/api';

jest.mock('../../context/AuthContext');
jest.mock('../../services/api');

const verifyEmail = UserService.verifyEmail as jest.Mock;
const resend = UserService.resendVerificationEmail as jest.Mock;
const apiErr = (status: number, code: string) => new ApiError({ status, body: { error: 'server text', code } });

const unverified = { ...sampleUser, emailVerified: false };

const renderVerify = (route: string, user: typeof sampleUser | null = null, locale: 'es' | 'en' = 'es') =>
  renderWithProviders(
    <Routes>
      <Route path="/verify-email" element={<VerifyEmailPage />} />
      <Route path="*" element={<p>otra</p>} />
    </Routes>,
    { route, auth: { user }, locale }
  );

beforeEach(() => jest.clearAllMocks());

describe('VerifyEmailPage', () => {
  it('[ACC-13] with or without a session, the link confirms the email: «Tu email quedó confirmado»', async () => {
    verifyEmail.mockResolvedValue({ userId: 'u-other' });
    renderVerify('/verify-email?token=abc');
    expect(await screen.findByRole('heading', { name: 'Tu email quedó confirmado' })).toBeInTheDocument();
    expect(verifyEmail).toHaveBeenCalledTimes(1);
    expect(verifyEmail).toHaveBeenCalledWith('abc');
    userEvent.click(screen.getByRole('button', { name: 'Ver eventos' }));
    expect(screen.getByTestId('location')).toHaveTextContent('/events');
  });

  it('[ACC-13] the session of that same account keeps working and now knows its email is verified', async () => {
    verifyEmail.mockResolvedValue({ userId: 'u-1' });
    const view = renderVerify('/verify-email?token=abc', unverified);
    await screen.findByRole('heading', { name: 'Tu email quedó confirmado' });
    expect(view.auth.updateUser).toHaveBeenCalledWith({ emailVerified: true });
    expect(view.auth.logout).not.toHaveBeenCalled();
  });

  it('[ACC-13] a link of another account does not touch the session', async () => {
    verifyEmail.mockResolvedValue({ userId: 'u-other' });
    const view = renderVerify('/verify-email?token=abc', unverified);
    await screen.findByRole('heading', { name: 'Tu email quedó confirmado' });
    expect(view.auth.updateUser).not.toHaveBeenCalled();
  });

  it.each([
    ['ACC-E17', 'INVALID_VERIFICATION_TOKEN'],
    ['ACC-E18', 'EXPIRED_VERIFICATION_TOKEN'],
  ])('[%s] %s: «El enlace no es válido o venció», and without a session no «Reenviar enlace»', async (_id, code) => {
    verifyEmail.mockRejectedValue(apiErr(400, code));
    renderVerify('/verify-email?token=abc');
    expect(await screen.findByRole('heading', { name: 'El enlace no es válido o venció' })).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Reenviar enlace' })).toBeNull();
    expect(document.body).not.toHaveTextContent(code);
  });

  it('[ACC-E17] a malformed link (the api answers INVALID_PAYLOAD) is not valid either, and offers «Reenviar enlace» to an unverified session', async () => {
    verifyEmail.mockRejectedValue(apiErr(400, 'INVALID_PAYLOAD'));
    renderVerify('/verify-email?token=abc', unverified);
    expect(await screen.findByRole('heading', { name: 'El enlace no es válido o venció' })).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Reenviar enlace' })).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Reintentar' })).toBeNull();
  });

  it('[ACC-E17] a link without a token is not valid, and is not even sent', async () => {
    renderVerify('/verify-email');
    expect(await screen.findByRole('heading', { name: 'El enlace no es válido o venció' })).toBeInTheDocument();
    expect(verifyEmail).not.toHaveBeenCalled();
  });

  it('[ACC-E17][ACC-14] with a session and the email unverified it offers «Reenviar enlace»', async () => {
    verifyEmail.mockRejectedValue(apiErr(400, 'EXPIRED_VERIFICATION_TOKEN'));
    resend.mockResolvedValue(undefined);
    renderVerify('/verify-email?token=abc', unverified);
    await screen.findByRole('heading', { name: 'El enlace no es válido o venció' });
    expect(screen.getByText('Tu email ana@example.com todavía no está confirmado.')).toBeInTheDocument();
    userEvent.click(screen.getByRole('button', { name: 'Reenviar enlace' }));
    expect(await screen.findByText('Te enviamos un enlace nuevo a ana@example.com.')).toBeInTheDocument();
  });

  it('[ACC-E17] with a session already verified there is nothing to resend', async () => {
    verifyEmail.mockRejectedValue(apiErr(400, 'INVALID_VERIFICATION_TOKEN'));
    renderVerify('/verify-email?token=abc', { ...sampleUser, emailVerified: true });
    await screen.findByRole('heading', { name: 'El enlace no es válido o venció' });
    expect(screen.queryByRole('button', { name: 'Reenviar enlace' })).toBeNull();
  });

  it('[ACC-E24] too many attempts says so and can be retried', async () => {
    verifyEmail.mockRejectedValueOnce(apiErr(429, 'TOO_MANY_REQUESTS')).mockResolvedValueOnce({ userId: 'u-other' });
    renderVerify('/verify-email?token=abc');
    expect(await screen.findByText('Hiciste demasiados intentos. Espera un minuto y vuelve a intentarlo.')).toBeInTheDocument();
    userEvent.click(screen.getByRole('button', { name: 'Reintentar' }));
    expect(await screen.findByRole('heading', { name: 'Tu email quedó confirmado' })).toBeInTheDocument();
  });

  it('[ACC-13] in English', async () => {
    verifyEmail.mockResolvedValue({ userId: 'u-other' });
    renderVerify('/verify-email?token=abc', null, 'en');
    expect(await screen.findByRole('heading', { name: 'Your email is confirmed' })).toBeInTheDocument();
  });
});
