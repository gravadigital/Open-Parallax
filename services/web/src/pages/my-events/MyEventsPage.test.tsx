import fs from 'fs';
import path from 'path';
import { act, screen, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import MyEventsPage from './MyEventsPage';
import { renderWithProviders, sampleUser } from '../../test-utils/renderWithProviders';
import { myEvent } from '../../test-utils/eventFixtures';
import { UserService } from '../../services/api';
import { ApiError } from '../../config/api';

jest.mock('../../context/AuthContext');
jest.mock('../../services/api');

const getMyEvents = UserService.getMyEvents as jest.Mock;
const signedIn = { user: sampleUser, isAuthenticated: true, loading: false };
const status = { has_attachment: true, has_assignment: true, ranking_submitted: false, result_position: null, result_total: null };

const settle = async () => {
  await act(async () => {
    await Promise.resolve();
    await Promise.resolve();
  });
};

const full = () => [
  myEvent({ id: 'o1', name: 'Taller de cerámica', role: 'creator', my_status: null, author_id: 'u-1', created_at: '2026-09-15T10:00:00Z' }),
  myEvent({ id: 'o2', name: 'Feria de ciencias', role: 'creator', stage: 'creation', my_status: null, author_id: 'u-1', created_at: '2026-10-01T10:00:00Z', participation_estimated_end_date: null }),
  myEvent({ id: 'p1', name: 'Concurso de afiches' }),
  myEvent({ id: 'p2', name: 'Hackatón verde', stage: 'voting', my_status: status }),
  myEvent({ id: 'p3', name: 'Fotografía urbana', stage: 'results', my_status: { ...status, ranking_submitted: true, result_position: 2, result_total: 9 } }),
];

beforeEach(() => getMyEvents.mockReset());

describe('MyEventsPage', () => {
  it('[EXP-12] on top the pending items of the user, then «Donde participo» and below «Lo que organizo», with the rows of the events list', async () => {
    getMyEvents.mockResolvedValue(full());
    renderWithProviders(<MyEventsPage />, { route: '/my-events', auth: signedIn });
    await settle();

    expect(screen.getByRole('heading', { level: 1, name: 'Mis eventos' })).toBeInTheDocument();
    expect(screen.getByRole('link', { name: 'Crear evento' })).toHaveAttribute('href', '/events/create');

    const headings = screen.getAllByRole('heading', { level: 2 }).map((h) => h.textContent);
    expect(headings).toEqual(['Tienes pendiente', 'Donde participo', 'Lo que organizo']);

    const part = screen.getByRole('table', { name: 'Donde participo' });
    expect(within(part).getAllByRole('columnheader').map((h) => h.textContent)).toEqual(['Evento', 'Etapa', 'Participantes', 'Fecha', 'Acción']);
    expect(within(part).getAllByText('Arte, cultura y diseño')).toHaveLength(3);
    expect(within(part).getByText('Falta tu archivo')).toBeInTheDocument();
    expect(within(part).getByRole('button', { name: /^Subir archivo/ })).toBeInTheDocument();
    expect(within(part).getByText('Te toca votar')).toBeInTheDocument();
    expect(within(part).getByText('Puesto 2 de 9')).toBeInTheDocument();

    const org = screen.getByRole('table', { name: 'Lo que organizo' });
    const names = within(org).getAllByRole('row').slice(1).map((r) => within(r).getByText(/Feria|Taller/).textContent);
    expect(names).toEqual(['Feria de ciencias', 'Taller de cerámica']);
    expect(within(org).getByText('Borrador · no visible')).toBeInTheDocument();
    expect(within(org).queryByText('Falta tu archivo')).toBeNull();
    expect(screen.getByRole('link', { name: '+ Crear un evento nuevo' })).toHaveAttribute('href', '/events/create');

    userEvent.click(screen.getByRole('button', { name: 'Gestionar Taller de cerámica' }));
    expect(screen.getByTestId('location')).toHaveTextContent('/events/o1/manage');
  });

  it('[EXP-05][EXP-12] every pending item is listed, also of private events, each with its action', async () => {
    const up = (id: string, d: string) => myEvent({ id, name: id, participation_estimated_end_date: d, visibility: id === 'u1' ? 'private' : 'public' });
    getMyEvents.mockResolvedValue([
      up('u3', '2026-10-30'), up('u1', '2026-10-10'), up('u2', '2026-10-20'),
      myEvent({ id: 'v1', name: 'v1', stage: 'voting', voting_estimated_end_date: '2026-10-09', my_status: status }),
      myEvent({ id: 'v2', name: 'v2', stage: 'voting', voting_estimated_end_date: '2026-10-11', my_status: status }),
      myEvent({ id: 'r1', name: 'r1', stage: 'results', my_status: { ...status, result_position: 1, result_total: 3 } }),
    ]);
    renderWithProviders(<MyEventsPage />, { route: '/my-events', auth: signedIn });
    await settle();
    const list = screen.getByRole('list', { name: 'Tienes pendiente' });
    const items = within(list).getAllByRole('listitem');
    expect(items).toHaveLength(6);
    expect(items.map((i) => within(i).getByText(/^[uvr]\d/).textContent?.split(' ·')[0])).toEqual(['u1', 'u2', 'u3', 'v1', 'v2', 'r1']);
    expect(within(items[0]).getByText('Falta subir tu archivo')).toBeInTheDocument();
    expect(within(items[0]).getByText('u1 · Cierra el 10 oct 2026')).toBeInTheDocument();
    expect(within(items[3]).getByRole('link', { name: 'Votar' })).toHaveAttribute('href', '/events/v1');
    expect(within(items[3]).getByRole('link', { name: 'Votar' })).toHaveClass('ui-button--primary');
    expect(within(items[5]).getByText('r1 · Quedaste en el puesto 1 de 3')).toBeInTheDocument();
    expect(within(items[5]).getByRole('link', { name: 'Ver ranking' })).toHaveClass('ui-button--secondary');
  });

  it('[EXP-12] without pending items that section does not appear', async () => {
    getMyEvents.mockResolvedValue([myEvent({ id: 'o1', role: 'creator', my_status: null, author_id: 'u-1' })]);
    renderWithProviders(<MyEventsPage />, { route: '/my-events', auth: signedIn });
    await settle();
    expect(screen.queryByRole('heading', { name: 'Tienes pendiente' })).toBeNull();
    expect(screen.getByRole('table', { name: 'Lo que organizo' })).toBeInTheDocument();
  });

  it('[EXP-12] an empty section offers to explore events or create one', async () => {
    getMyEvents.mockResolvedValue([myEvent({ id: 'p1' })]);
    const { unmount } = renderWithProviders(<MyEventsPage />, { route: '/my-events', auth: signedIn });
    await settle();
    expect(screen.getByText('Todavía no has organizado ningún evento.')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Crear evento' })).toBeInTheDocument();
    expect(screen.queryByRole('table', { name: 'Lo que organizo' })).toBeNull();
    expect(screen.getByRole('heading', { level: 2, name: 'Lo que organizo' })).toBeInTheDocument();
    expect(screen.getByRole('table', { name: 'Donde participo' })).toBeInTheDocument();
    unmount();

    getMyEvents.mockResolvedValue([]);
    renderWithProviders(<MyEventsPage />, { route: '/my-events', auth: signedIn });
    await settle();
    expect(screen.getByText('Todavía no te has inscrito en ningún evento.')).toBeInTheDocument();
    userEvent.click(screen.getByRole('button', { name: 'Explorar eventos' }));
    expect(screen.getByTestId('location')).toHaveTextContent('/events');
  });

  it('TS-56: error y reintento', async () => {
    getMyEvents
      .mockRejectedValueOnce(new ApiError({ status: 500, body: { error: 'server text', code: 'RETRIEVAL_ERROR' } }))
      .mockResolvedValueOnce([myEvent()]);
    renderWithProviders(<MyEventsPage />, { route: '/my-events', auth: signedIn });
    await settle();
    expect(screen.getByRole('alert')).toHaveTextContent('No pudimos cargar tus eventos.');
    expect(screen.queryAllByRole('table')).toHaveLength(0);
    expect(screen.queryByText(/Donde participo|Lo que organizo/)).toBeNull();
    expect(screen.queryByText(/server text|RETRIEVAL_ERROR/)).toBeNull();
    userEvent.click(screen.getByRole('button', { name: 'Reintentar' }));
    await settle();
    expect(screen.getByRole('heading', { name: 'Donde participo' })).toBeInTheDocument();
  });

  it('TS-57: cargando', () => {
    getMyEvents.mockReturnValue(new Promise(() => {}));
    renderWithProviders(<MyEventsPage />, { route: '/my-events', auth: signedIn });
    const tables = screen.getAllByRole('table');
    expect(tables).toHaveLength(2);
    tables.forEach((t) => expect(t).toHaveAttribute('aria-busy', 'true'));
    expect(screen.getByRole('status')).toHaveTextContent('Cargando tus eventos…');
  });

  it('[EXP-12] the page lies on the canvas of the events list (CSS)', () => {
    const css = fs.readFileSync(path.join(__dirname, 'MyEventsPage.css'), 'utf8');
    expect(css).toMatch(/\.mye-page\s*\{[^}]*background:\s*var\(--event-list-canvas\)/);
    expect(css).not.toMatch(/#[0-9a-fA-F]{3,8}\b|rgba\(/);
  });

  it('[EXP-09] the row of a private event in «Mis eventos» is marked «Privado»', async () => {
    getMyEvents.mockResolvedValue([
      myEvent({ id: 'o1', name: 'Taller privado', role: 'creator', my_status: null, author_id: 'u-1', visibility: 'private' }),
      myEvent({ id: 'p1', name: 'Concurso abierto', visibility: 'public' }),
    ]);
    renderWithProviders(<MyEventsPage />, { route: '/my-events', auth: signedIn });
    await settle();

    const org = screen.getByRole('table', { name: 'Lo que organizo' });
    expect(within(org).getByText('Privado')).toBeInTheDocument();
    const part = screen.getByRole('table', { name: 'Donde participo' });
    expect(within(part).queryByText('Privado')).toBeNull();
  });
});
