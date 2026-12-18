import fs from 'fs';
import path from 'path';
import { screen, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import EventsTable from './EventsTable';
import EventCollection from '../event-collection/EventCollection';
import { renderWithProviders } from '../../../test-utils/renderWithProviders';
import { listItem, myEvent } from '../../../test-utils/eventFixtures';

const rowOf = (name: string): HTMLElement => screen.getByText(name).closest('tr') as HTMLElement;

describe('EventsTable', () => {
  it('[EXP-11] the row shows the category icon and name, the organizer, the stage, the participants with their bar, the close of the stage and the action', () => {
    renderWithProviders(
      <EventsTable
        variant="public"
        caption="Eventos"
        userId="u-1"
        rows={[
          listItem({ id: 'e-1', name: 'Concurso de afiches', category: 'science', organizer: 'Observatorio Cerro Azul' }),
          listItem({ id: 'e-2', name: 'Taller de cerámica', author_id: 'u-1', max_participants: 10, participants_count: 5 }),
        ]}
        myEventsById={{ 'e-1': myEvent({ id: 'e-1' }) }}
      />
    );
    ['Evento', 'Etapa', 'Participantes', 'Fecha'].forEach((h) =>
      expect(screen.getByRole('columnheader', { name: h })).toBeInTheDocument()
    );
    expect(screen.queryByRole('columnheader', { name: 'Creado' })).not.toBeInTheDocument();
    const row = rowOf('Concurso de afiches');
    expect(row.querySelector('[data-category="science"]')).not.toBeNull();
    expect(within(row).getByText(/Observatorio Cerro Azul/)).toBeInTheDocument();
    expect(within(row).getByText('Ciencia e investigación')).toBeInTheDocument();
    expect(within(row).getByText('Inscripción abierta')).toBeInTheDocument();
    expect(within(row).queryByText('Diseña el afiche del festival')).not.toBeInTheDocument();
    const bar = within(row).getByRole('progressbar');
    expect(bar).toHaveAttribute('aria-valuenow', '12');
    expect(bar).toHaveAttribute('aria-valuemax', '20');
    expect(within(row).getByText('12')).toBeInTheDocument();
    expect(within(row).getByText('/ 20', { exact: false })).toBeInTheDocument();
    expect(within(row).getByText('Cierra la inscripción')).toBeInTheDocument();
    expect(within(row).getByText('10 oct')).toBeInTheDocument();
    expect(within(row).getByRole('button', { name: 'Subir archivo Concurso de afiches' })).toBeInTheDocument();
    expect(within(rowOf('Taller de cerámica')).getByRole('button', { name: 'Gestionar Taller de cerámica' })).toBeInTheDocument();
  });

  it('[EXP-11] in voting the row says when voting closes, and in results it shows no date', () => {
    renderWithProviders(
      <EventsTable
        variant="public"
        caption="Eventos"
        userId={null}
        rows={[
          listItem({ id: 'e-1', name: 'Fondo abierto', stage: 'voting', voting_estimated_end_date: '2026-12-14' }),
          listItem({ id: 'e-2', name: 'Terminado', stage: 'results', max_participants: null, participants_count: 9 }),
        ]}
      />
    );
    expect(within(rowOf('Fondo abierto')).getByText('Cierra la votación')).toBeInTheDocument();
    expect(within(rowOf('Fondo abierto')).getByText('14 dic')).toBeInTheDocument();
    const done = rowOf('Terminado');
    expect(within(done).queryByText(/Cierra/)).not.toBeInTheDocument();
    expect(within(done).getByText('9 inscritos')).toBeInTheDocument();
    expect(within(done).queryByRole('progressbar')).not.toBeInTheDocument();
  });

  it('[EXP-11] without a session the action carries no «Requiere cuenta» or «Público» notice', () => {
    renderWithProviders(
      <EventsTable
        variant="public"
        caption="Eventos"
        userId={null}
        rows={[listItem({ id: 'e-1' }), listItem({ id: 'e-4', name: 'Fotografía urbana', stage: 'results' })]}
      />
    );
    expect(screen.getByRole('button', { name: 'Participar Concurso de afiches' })).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Ver resultados Fotografía urbana' })).toBeInTheDocument();
    expect(screen.queryByText('Requiere cuenta')).not.toBeInTheDocument();
    expect(screen.queryByText('Público')).not.toBeInTheDocument();
  });

  it('[EXP-12] the participant variant adds the participant status under the stage; the organizer variant does not', () => {
    renderWithProviders(
      <>
        <EventsTable
          variant="participant"
          caption="Donde participo"
          userId="u-1"
          rows={[myEvent({ id: 'p-1', name: 'Donde subo' })]}
        />
        <EventsTable
          variant="organizer"
          caption="Lo que organizo"
          userId="u-1"
          rows={[myEvent({ id: 'o-1', name: 'Lo mío', role: 'creator', author_id: 'u-1', my_status: null })]}
        />
      </>
    );
    expect(within(rowOf('Donde subo')).getByText('Falta tu archivo')).toBeInTheDocument();
    expect(within(rowOf('Lo mío')).queryByText('Falta tu archivo')).not.toBeInTheDocument();
    expect(within(rowOf('Lo mío')).getByRole('button', { name: 'Gestionar Lo mío' })).toBeInTheDocument();
  });

  it('[EXP-09] a private event is marked «Privado» in its row', () => {
    renderWithProviders(
      <EventsTable variant="organizer" caption="x" userId="u-1" rows={[myEvent({ name: 'Secreto', visibility: 'private' })]} />
    );
    expect(within(rowOf('Secreto')).getByText('Privado')).toBeInTheDocument();
  });

  it('the action navigates to its destination', () => {
    renderWithProviders(
      <EventsTable variant="public" caption="x" userId={null} rows={[listItem({ id: 'e-1' })]} />,
      { route: '/events' }
    );
    userEvent.click(screen.getByRole('button', { name: 'Participar Concurso de afiches' }));
    expect(screen.getByTestId('location')).toHaveTextContent('/events/e-1');
  });

  it('[EXP-11] on a phone each row is a card of its own (CSS)', () => {
    const css = fs.readFileSync(path.join(__dirname, 'EventsTable.css'), 'utf8');
    const phone = css.slice(css.indexOf('@media (max-width: 767px)'));
    expect(phone).toMatch(/\.ev-events-table \.ui-data-table__row \{[^}]*border-radius: var\(--radius-surface\)/);
    // The participants and their bar are on the phone card too.
    expect(phone).not.toMatch(/__cell:nth-child\(3\)\s*\{[^}]*display:\s*none/);
    expect(phone).toMatch(/\.ev-capacity--stacked \.ev-capacity__bar \{[^}]*width: 100%/);
  });
});

describe('EventCollection', () => {
  const rows = [
    listItem({ id: 'e-1', name: 'Concurso de afiches', category: 'health' }),
    listItem({ id: 'e-2', name: 'Feria de ciencia', category: 'science', visibility: 'private' }),
  ];

  it('[EXP-11] the list view is the table', () => {
    renderWithProviders(<EventCollection variant="public" caption="Eventos" userId={null} rows={rows} />);
    expect(screen.getByRole('table')).toBeInTheDocument();
  });

  it('[EXP-11] the grid view shows one card per event with the same data and action', () => {
    renderWithProviders(<EventCollection view="grid" variant="public" caption="Eventos" userId={null} rows={rows} />);
    expect(screen.queryByRole('table')).not.toBeInTheDocument();
    const card = screen.getByRole('article', { name: 'Concurso de afiches' });
    expect(card.querySelector('[data-category="health"]')).not.toBeNull();
    expect(within(card).getByText('Salud')).toBeInTheDocument();
    expect(within(card).getByText('Club de Diseño')).toBeInTheDocument();
    expect(within(card).getByText('Inscripción abierta')).toBeInTheDocument();
    expect(within(card).getByText('Participantes')).toBeInTheDocument();
    expect(within(card).getByRole('progressbar')).toHaveAttribute('aria-valuenow', '12');
    expect(within(card).getByText('Cierra la inscripción')).toBeInTheDocument();
    expect(within(card).getByRole('link', { name: 'Participar Concurso de afiches' })).toHaveAttribute('href', '/events/e-1');
    expect(within(screen.getByRole('article', { name: 'Feria de ciencia' })).getByText('Privado')).toBeInTheDocument();
  });
});

describe('EventCollection on a phone', () => {
  const setPhone = (phone: boolean) =>
    Object.defineProperty(window, 'matchMedia', {
      configurable: true,
      writable: true,
      value: (query: string) => ({
        matches: phone && query === '(max-width: 767px)',
        media: query,
        addEventListener: () => undefined,
        removeEventListener: () => undefined,
      }),
    });
  afterEach(() => {
    delete (window as unknown as { matchMedia?: unknown }).matchMedia;
  });

  it('[EXP-11] the list view is the same card as the grid, with the participants and the action', () => {
    setPhone(true);
    renderWithProviders(
      <EventCollection variant="public" caption="Eventos" userId={null} rows={[listItem({ id: 'e-1', category: 'science' })]} />
    );
    expect(screen.queryByRole('table')).not.toBeInTheDocument();
    const card = screen.getByRole('article', { name: 'Concurso de afiches' });
    expect(within(card).getByText('Ciencia e investigación')).toBeInTheDocument();
    expect(within(card).getByText('Participantes')).toBeInTheDocument();
    expect(within(card).getByRole('link', { name: 'Participar Concurso de afiches' })).toBeInTheDocument();
  });

  it('[EXP-12] in «Mis eventos» the card keeps the participant status and the last row of the section', () => {
    setPhone(true);
    renderWithProviders(
      <EventCollection
        variant="participant"
        caption="Donde participo"
        userId="u-1"
        rows={[myEvent({ id: 'p-1', name: 'Donde subo' })]}
        footer={<a href="/events/create">Crear</a>}
      />
    );
    expect(within(screen.getByRole('article', { name: 'Donde subo' })).getByText('Falta tu archivo')).toBeInTheDocument();
    expect(screen.getByRole('link', { name: 'Crear' })).toBeInTheDocument();
  });

  it('[EXP-12] the participant status goes on its own line under the stage (CSS)', () => {
    const css = fs.readFileSync(path.join(__dirname, '..', 'event-card', 'EventCard.css'), 'utf8');
    expect(css).toMatch(/\.ev-card__status \{[^}]*flex-basis: 100%/);
  });

  it('[EXP-11] the toggle is hidden exactly where both views become the same card', () => {
    const page = fs.readFileSync(path.join(__dirname, '..', '..', '..', 'pages', 'events-list', 'EventsListPage.css'), 'utf8');
    const hook = fs.readFileSync(path.join(__dirname, '..', '..', '..', 'hooks', 'useIsPhone.ts'), 'utf8');
    const query = /PHONE_QUERY = '([^']+)'/.exec(hook)?.[1];
    expect(query).toBe('(max-width: 767px)');
    expect(page.slice(page.lastIndexOf(`@media ${query}`))).toMatch(/\.evl-view\s*\{[^}]*display:\s*none/);
  });

  it('[EXP-11] on a wider screen the list view is the table', () => {
    setPhone(false);
    renderWithProviders(<EventCollection variant="public" caption="Eventos" userId={null} rows={[listItem()]} />);
    expect(screen.getByRole('table')).toBeInTheDocument();
  });
});
