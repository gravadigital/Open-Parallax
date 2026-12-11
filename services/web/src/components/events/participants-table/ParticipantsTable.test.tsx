import { screen, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { renderWithProviders } from '../../../test-utils/renderWithProviders';
import ParticipantsTable from './ParticipantsTable';
import type { Attachment, EventParticipant } from '../../../types';

const p = (id: string, name: string, day: number): EventParticipant => ({
  id,
  name,
  email: `${name.split(' ')[0].toLowerCase()}@x.com`,
  role: 'participant',
  created_at: '2026-09-01T10:00:00Z',
  registered_at: `2026-10-0${day}T10:00:00Z`,
});

const participants: EventParticipant[] = [p('u-2', 'Bruno Ríos', 2), p('u-3', 'Carla Méndez', 3), p('u-5', 'Eva Torres', 3)];

const att = (id: string, participantId: string, name: string): Attachment => ({
  id,
  event_id: 'e-1',
  participant_id: participantId,
  original_name: name,
  stored_name: `${id}.bin`,
  file_size: 1000,
  mime_type: 'image/png',
  uploaded_at: '2026-10-03T10:00:00Z',
});

const attachments: Attachment[] = [att('a-2', 'u-2', 'sol.png'), att('a-3', 'u-3', 'luna.pdf')];

const rowOf = (name: string): HTMLElement => {
  const row = screen.getAllByRole('row').find((r) => within(r).queryByText(name));
  if (!row) throw new Error(`no row for ${name}`);
  return row;
};

describe('ParticipantsTable · organizador', () => {
  it('[INS-04] TS-23: columnas de Participación, descarga, "Falta archivo" y la fecha de inscripción en el evento', () => {
    renderWithProviders(
      <ParticipantsTable
        stage="participation"
        rows={participants}
        attachments={attachments}
        caption="Participantes del evento"
        onDownload={jest.fn()}
      />
    );
    const headers = screen.getAllByRole('columnheader').map((h) => h.textContent);
    expect(headers).toEqual(['Nombre', 'Archivo', 'Inscripción']);
    const bruno = within(rowOf('Bruno Ríos'));
    expect(bruno.getByText('bruno@x.com')).toBeInTheDocument();
    const download = bruno.getByRole('button', { name: 'Descargar sol.png' });
    expect(download).toHaveTextContent('sol.png');
    expect(bruno.getByText('2 oct 2026')).toBeInTheDocument();
    // La de inscripción en el evento, no la de alta de la cuenta (1 sep).
    expect(bruno.queryByText(/^1 sep/)).toBeNull();
    expect(within(rowOf('Eva Torres')).getByText('Falta archivo')).toBeInTheDocument();
    expect(within(rowOf('Eva Torres')).queryByRole('button')).toBeNull();
  });

  it('TS-24: descarga con el attachment de la fila', () => {
    const onDownload = jest.fn();
    renderWithProviders(
      <ParticipantsTable
        stage="participation"
        rows={participants}
        attachments={attachments}
        caption="Participantes del evento"
        onDownload={onDownload}
      />
    );
    userEvent.click(screen.getByRole('button', { name: 'Descargar sol.png' }));
    expect(onDownload).toHaveBeenCalledWith(attachments[0]);
  });

  it('TS-25: columna Voto en Votación y "—" sin estadísticas', () => {
    const rows = [...participants, p('u-6', 'Fede Gil', 4)];
    const votingStatus = { 'u-2': true, 'u-3': false, 'u-5': false };
    const { unmount } = renderWithProviders(
      <ParticipantsTable
        stage="voting"
        rows={rows}
        attachments={attachments}
        votingStatus={votingStatus}
        caption="Participantes del evento"
      />
    );
    const headers = screen.getAllByRole('columnheader').map((h) => h.textContent);
    expect(headers).toEqual(['Nombre', 'Archivo', 'Voto']);
    expect(within(rowOf('Bruno Ríos')).getByText('✓ Enviado')).toBeInTheDocument();
    expect(within(rowOf('Carla Méndez')).getByText('Pendiente')).toBeInTheDocument();
    expect(within(rowOf('Fede Gil')).getByText('No participa')).toBeInTheDocument();
    unmount();

    renderWithProviders(
      <ParticipantsTable
        stage="voting"
        rows={rows}
        attachments={attachments}
        votingStatus={votingStatus}
        voteUnavailable
        caption="Participantes del evento"
      />
    );
    expect(screen.queryByText('✓ Enviado')).toBeNull();
    expect(screen.queryByText('Pendiente')).toBeNull();
    for (const name of ['Bruno Ríos', 'Carla Méndez', 'Eva Torres', 'Fede Gil']) {
      const cells = within(rowOf(name)).getAllByRole('cell');
      expect(cells[cells.length - 1]).toHaveTextContent(/^—$/);
    }
  });


  it('[749-AC-01] there is no public variant: every row shows the email, and stage and attachments are required', () => {
    // @ts-expect-error the table without the author's props (the former public variant) does not exist
    expect(<ParticipantsTable rows={participants} caption="x" />).toBeTruthy();

    renderWithProviders(
      <ParticipantsTable stage="participation" rows={participants} attachments={[]} caption="Participantes del evento" />
    );
    const headers = screen.getAllByRole('columnheader').map((h) => h.textContent);
    expect(headers).toEqual(['Nombre', 'Archivo', 'Inscripción']);
    for (const email of ['bruno@x.com', 'carla@x.com', 'eva@x.com']) {
      expect(screen.getByText(email)).toBeInTheDocument();
    }
  });

  it('shows 4 skeleton rows while loading', () => {
    renderWithProviders(
      <ParticipantsTable stage="participation" rows={[]} attachments={[]} caption="Participantes del evento" loading />
    );
    expect(screen.getByRole('table')).toHaveAttribute('aria-busy', 'true');
    expect(screen.getAllByRole('row')).toHaveLength(5);
  });
});
