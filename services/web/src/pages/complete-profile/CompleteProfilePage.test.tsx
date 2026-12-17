import React from 'react';
import { BrowserRouter, Route, Routes } from 'react-router-dom';
import { render, screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import CompleteProfilePage from './CompleteProfilePage';
import { renderWithProviders, buildAuth } from '../../test-utils/renderWithProviders';
import { I18nProvider } from '../../i18n';
import { useAuth } from '../../context/AuthContext';
import { ApiError } from '../../config/api';
import { GoogleAuthService, UserService } from '../../services/api';

jest.mock('../../context/AuthContext');
jest.mock('../../services/api');

const register = GoogleAuthService.register as jest.Mock;
const chooseName = UserService.chooseName as jest.Mock;
const state = { googleToken: 'g-access-token', suggestedName: 'Leo Gómez', next: '/events/abc' };
const googleUser = {
  id: 'u-9',
  name: 'Leo Gómez',
  email: 'leo@example.com',
  role: 'participant',
  joinedEventIDs: [],
  createdEventIDs: [],
};
const apiErr = (status: number, code: string) => new ApiError({ status, body: { error: 'x', code } });

const page = (
  <Routes>
    <Route path="/complete-profile" element={<CompleteProfilePage />} />
    <Route path="/login" element={<p>login</p>} />
  </Routes>
);
const withState = (s: unknown = state) => ({ initialEntry: { pathname: '/complete-profile', state: s } });
const nameField = () => screen.getByLabelText(/^Nombre/) as HTMLInputElement;
const proceed = () => screen.getByRole('button', { name: 'Continuar' });

beforeEach(() => {
  jest.clearAllMocks();
  register.mockReset();
  chooseName.mockReset();
  localStorage.clear();
  sessionStorage.clear();
});
afterEach(() => window.history.replaceState(null, '', '/'));

describe('CompleteProfilePage', () => {
  it('TS-48: acceso directo va a /login', () => {
    renderWithProviders(page, { route: '/complete-profile' });
    expect(screen.getByTestId('location')).toHaveTextContent('/login');
    expect(screen.getByText('login')).toBeInTheDocument();
    expect(screen.queryByText('Elige tu nombre')).toBeNull();
  });

  it('TS-49: el token sale del historial (recarga)', () => {
    (useAuth as jest.Mock).mockReturnValue(buildAuth());
    window.history.replaceState({ usr: state, key: 'k1', idx: 0 }, '', '/complete-profile');
    const tree = (
      <I18nProvider initialLocale="es">
        <BrowserRouter>{page}</BrowserRouter>
      </I18nProvider>
    );
    const first = render(tree);
    expect(nameField()).toHaveValue('Leo Gómez');
    expect(JSON.stringify(window.history.state)).not.toContain('g-access-token');
    first.unmount();

    render(tree);
    expect(screen.getByText('login')).toBeInTheDocument();
    const stored = JSON.stringify({ ...localStorage }) + JSON.stringify({ ...sessionStorage });
    expect(stored).not.toContain('g-access-token');
  });

  it('TS-50: render con estado', () => {
    renderWithProviders(page, withState());
    expect(screen.getByRole('heading', { level: 1, name: 'Elige tu nombre' })).toBeInTheDocument();
    expect(screen.getByRole('heading', { level: 2, name: 'Ya casi estás.' })).toBeInTheDocument();
    expect(
      screen.getByText('Es el nombre que ven los organizadores y el que aparece en los resultados de los eventos.')
    ).toBeInTheDocument();
    expect(nameField()).toHaveValue('Leo Gómez');
    expect(document.activeElement).toBe(nameField());
    expect(nameField().selectionStart).toBe(0);
    expect(nameField().selectionEnd).toBe(9);
    expect(proceed()).toBeInTheDocument();
    expect(screen.queryByRole('link')).toBeNull();
  });

  it('TS-51: guardar y volver a next', async () => {
    register.mockResolvedValue({ user: googleUser, token: 'jwt-g2' });
    const view = renderWithProviders(page, withState());
    userEvent.click(proceed());
    await waitForLocation('/events/abc');
    expect(register).toHaveBeenCalledWith('g-access-token', 'Leo Gómez');
    expect(view.auth.login).toHaveBeenCalledWith(googleUser, 'jwt-g2');
    view.unmount();

    renderWithProviders(page, withState({ googleToken: 'g-access-token', suggestedName: 'Leo Gómez' }));
    userEvent.click(proceed());
    await waitForLocation('/events');
    screen.getAllByTestId('location').forEach((el) => expect(el).toHaveTextContent(/^\/events$/));
  });

  it('TS-51b: el nombre se envía recortado', async () => {
    register.mockResolvedValue({ user: googleUser, token: 'jwt-g2' });
    renderWithProviders(page, withState());
    userEvent.clear(nameField());
    userEvent.type(nameField(), '  Leo  ');
    userEvent.click(proceed());
    await waitForLocation('/events/abc');
    expect(register).toHaveBeenCalledWith('g-access-token', 'Leo');
  });

  it('TS-52: nombre corto', () => {
    renderWithProviders(page, withState());
    userEvent.clear(nameField());
    userEvent.type(nameField(), 'Al');
    userEvent.click(proceed());
    expect(register).not.toHaveBeenCalled();
    expect(screen.getByText('Usa al menos 3 caracteres.')).toBeInTheDocument();
  });

  it('TS-53: nombre en uso', async () => {
    register.mockRejectedValue(apiErr(409, 'USERNAME_ALREADY_EXISTS'));
    renderWithProviders(page, withState());
    userEvent.click(proceed());
    expect(await screen.findByText('Ese nombre ya está en uso. Prueba con otro.')).toBeInTheDocument();
    expect(nameField()).toHaveAttribute('aria-invalid', 'true');
    expect(proceed()).toBeEnabled();
    expect(screen.getByTestId('location')).toHaveTextContent('/complete-profile');
  });

  it('TS-54: errores de sistema', async () => {
    register.mockRejectedValue(apiErr(500, 'INTERNAL_ERROR'));
    const view = renderWithProviders(page, withState());
    userEvent.click(proceed());
    expect(await screen.findByRole('alert')).toHaveTextContent('No pudimos guardar tu nombre. Inténtalo de nuevo.');
    expect(proceed()).toBeEnabled();
    view.unmount();

    register.mockRejectedValue(apiErr(401, 'INVALID_GOOGLE_TOKEN'));
    renderWithProviders(page, withState());
    userEvent.click(proceed());
    expect(await screen.findByRole('alert')).toHaveTextContent(
      'No pudimos validar tu cuenta de Google. Inténtalo de nuevo.'
    );
    expect(proceed()).toBeEnabled();
  });

  it('[ACC-E15] the email already has an account: it says so with the text of the password register, without the server text', async () => {
    register.mockRejectedValue(apiErr(409, 'EMAIL_ALREADY_EXISTS'));
    renderWithProviders(page, withState());
    userEvent.click(proceed());
    expect(await screen.findByRole('alert')).toHaveTextContent(
      'Ya hay una cuenta con este email. Inicia sesión o recupera tu contraseña.'
    );
    expect(document.body).not.toHaveTextContent('EMAIL_ALREADY_EXISTS');
    expect(nameField()).not.toHaveAttribute('aria-invalid', 'true');
    expect(screen.getByTestId('location')).toHaveTextContent('/complete-profile');
  });

  it('[ACC-E29] the Google identity already has an account: it asks to sign in', async () => {
    register.mockRejectedValue(apiErr(409, 'GOOGLE_IDENTITY_ALREADY_EXISTS'));
    renderWithProviders(page, withState());
    userEvent.click(proceed());
    expect(await screen.findByRole('alert')).toHaveTextContent('Inicia sesión para continuar.');
    expect(document.body).not.toHaveTextContent('GOOGLE_IDENTITY_ALREADY_EXISTS');
    expect(nameField()).not.toHaveAttribute('aria-invalid', 'true');
  });

  describe('a recovered account with its name to choose (ACC-16)', () => {
    const recovered = {
      sessionToken: 'jwt-owner',
      suggestedName: 'Dueña de Google',
      next: '/events/abc',
      passwordRemoved: true,
    };
    const owner = { ...googleUser, id: 'u-1', name: 'Dueña Real', email: 'owner@example.com' };

    it('[ACC-16] it is the same step, with the Google name proposed', () => {
      renderWithProviders(page, withState(recovered));
      expect(screen.getByRole('heading', { level: 1, name: 'Elige tu nombre' })).toBeInTheDocument();
      expect(nameField()).toHaveValue('Dueña de Google');
    });

    it('[ACC-16][ACC-12] choosing the name saves the session with it and then shows the notice', async () => {
      chooseName.mockResolvedValue(owner);
      const view = renderWithProviders(page, withState(recovered));
      userEvent.clear(nameField());
      userEvent.type(nameField(), ' Dueña Real ');
      userEvent.click(proceed());
      await waitForLocation('/events/abc');
      expect(chooseName).toHaveBeenCalledWith('jwt-owner', 'Dueña Real');
      expect(register).not.toHaveBeenCalled();
      expect(view.auth.login).toHaveBeenCalledWith(owner, 'jwt-owner');
      expect(sessionStorage.getItem('googlePasswordRemoved')).toBe('1');
    });

    it('[ACC-12] without a removed password there is no notice', async () => {
      chooseName.mockResolvedValue(owner);
      renderWithProviders(page, withState({ ...recovered, passwordRemoved: false }));
      userEvent.click(proceed());
      await waitForLocation('/events/abc');
      expect(sessionStorage.getItem('googlePasswordRemoved')).toBeNull();
    });

    it('[ACC-E11] a name in use: it says so and does not enter', async () => {
      chooseName.mockRejectedValue(apiErr(409, 'USERNAME_ALREADY_EXISTS'));
      const view = renderWithProviders(page, withState(recovered));
      userEvent.click(proceed());
      expect(await screen.findByText('Ese nombre ya está en uso. Prueba con otro.')).toBeInTheDocument();
      expect(nameField()).toHaveAttribute('aria-invalid', 'true');
      expect(view.auth.login).not.toHaveBeenCalled();
      expect(sessionStorage.getItem('googlePasswordRemoved')).toBeNull();
    });

    it('[ACC-E30] the name was already chosen: it says so without the server text', async () => {
      chooseName.mockRejectedValue(apiErr(409, 'NAME_NOT_PENDING'));
      const view = renderWithProviders(page, withState(recovered));
      userEvent.click(proceed());
      expect(await screen.findByRole('alert')).toHaveTextContent('Tu nombre ya está elegido. Vuelve a iniciar sesión.');
      expect(document.body).not.toHaveTextContent('NAME_NOT_PENDING');
      expect(view.auth.login).not.toHaveBeenCalled();
    });

    it('[ACC-16] the session leaves the history on mount and is never stored before the name', () => {
      renderWithProviders(page, withState(recovered));
      expect(JSON.stringify(window.history.state)).not.toContain('jwt-owner');
      const stored = JSON.stringify({ ...localStorage }) + JSON.stringify({ ...sessionStorage });
      expect(stored).not.toContain('jwt-owner');
    });
  });
});

async function waitForLocation(path: string): Promise<void> {
  await waitFor(() => {
    const locs = screen.getAllByTestId('location');
    expect(locs[locs.length - 1]).toHaveTextContent(path);
  });
}
