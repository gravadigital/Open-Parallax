import React from 'react';
import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import InvitationsSection from './InvitationsSection';
import type { InvitationsSectionProps } from './InvitationsSection';
import { renderWithProviders } from '../../../test-utils/renderWithProviders';
import { InvitationService } from '../../../services/api';
import { ApiError } from '../../../config/api';
import type { InvitationList } from '../../../types';

jest.mock('../../../services/api');

const list = InvitationService.list as jest.Mock;
const add = InvitationService.add as jest.Mock;
const remove = InvitationService.remove as jest.Mock;
const regenerate = InvitationService.regenerateCode as jest.Mock;

const twoInvitees: InvitationList = {
  invitations: [
    { id: 'i-1', email: 'ana@example.com', invited_at: '2026-12-01T10:00:00Z', notified: true, notified_at: '2026-12-01T10:00:05Z' },
    { id: 'i-2', email: 'bruno@example.com', invited_at: '2026-12-02T10:00:00Z', notified: false, notified_at: null },
  ],
  max: 200,
};

const renderSection = (props: Partial<InvitationsSectionProps> = {}) => {
  const onCodeRegenerated = jest.fn();
  const onStageChanged = jest.fn();
  const view = renderWithProviders(
    <InvitationsSection
      eventId="e-1"
      stage="participation"
      invitationCode="Ab_9-x"
      onCodeRegenerated={onCodeRegenerated}
      onStageChanged={onStageChanged}
      {...props}
    />
  );
  return { ...view, onCodeRegenerated, onStageChanged };
};

const emailsField = () => screen.getByLabelText(/^Agregar emails/) as HTMLTextAreaElement;
const apiError = (status: number, code: string, extra: Record<string, unknown> = {}) =>
  new ApiError({ status, body: { error: 'x', code, ...extra } });

describe('InvitationsSection', () => {
  beforeEach(() => {
    jest.clearAllMocks();
    list.mockResolvedValue(twoInvitees);
  });

  it('[EVE-19] shows the invitation link to copy and the invitees list with whether the notice was sent', async () => {
    const writeText = jest.fn().mockResolvedValue(undefined);
    Object.assign(navigator, { clipboard: { writeText } });
    renderSection();

    expect(screen.getByRole('heading', { level: 2, name: 'Invitaciones' })).toBeInTheDocument();
    const link = `${window.location.origin}/events/e-1#invite=Ab_9-x`;
    expect(screen.getByLabelText('Enlace de invitación')).toHaveValue(link);

    const invitees = await screen.findByRole('list', { name: 'Invitados' });
    const rows = within(invitees).getAllByRole('listitem');
    expect(rows).toHaveLength(2);
    expect(within(rows[0]).getByText('ana@example.com')).toBeInTheDocument();
    expect(within(rows[0]).getByText('Aviso enviado')).toBeInTheDocument();
    expect(within(rows[1]).getByText('bruno@example.com')).toBeInTheDocument();
    expect(within(rows[1]).getByText('Aviso pendiente')).toBeInTheDocument();
    expect(screen.getByText('2 de 200')).toBeInTheDocument();

    userEvent.click(screen.getByRole('button', { name: 'Copiar enlace' }));
    await waitFor(() => expect(writeText).toHaveBeenCalledWith(link));
    expect(await screen.findAllByText('✓ Copiado')).not.toHaveLength(0);
  });

  it('[EVE-19] «Regenerar enlace» asks first, warning that the previous link stops working', async () => {
    regenerate.mockResolvedValue('Nuevo_1');
    const { onCodeRegenerated } = renderSection();
    await screen.findByRole('list', { name: 'Invitados' });

    userEvent.click(screen.getByRole('button', { name: 'Regenerar enlace' }));
    const dialog = screen.getByRole('alertdialog', { name: '¿Regenerar el enlace de invitación?' });
    expect(within(dialog).getByText(/El enlace actual dejará de funcionar/)).toBeInTheDocument();
    expect(regenerate).not.toHaveBeenCalled();

    userEvent.click(within(dialog).getByRole('button', { name: 'Cancelar' }));
    expect(screen.queryByRole('alertdialog')).toBeNull();
    expect(regenerate).not.toHaveBeenCalled();

    userEvent.click(screen.getByRole('button', { name: 'Regenerar enlace' }));
    userEvent.click(
      within(screen.getByRole('alertdialog')).getByRole('button', { name: 'Regenerar enlace' })
    );
    await waitFor(() => expect(onCodeRegenerated).toHaveBeenCalledWith('Nuevo_1'));
    expect(regenerate).toHaveBeenCalledWith('e-1');
    expect(await screen.findByText('Enlace regenerado. El anterior ya no funciona.')).toBeInTheDocument();
    expect(screen.queryByRole('alertdialog')).toBeNull();
  });

  it('[EVE-19] a failed regeneration keeps the dialog open with the error', async () => {
    regenerate.mockRejectedValue(new TypeError('Failed to fetch'));
    const { onCodeRegenerated } = renderSection();
    userEvent.click(screen.getByRole('button', { name: 'Regenerar enlace' }));
    userEvent.click(within(screen.getByRole('alertdialog')).getByRole('button', { name: 'Regenerar enlace' }));
    expect(await screen.findByText('No pudimos regenerar el enlace. Inténtalo de nuevo.')).toBeInTheDocument();
    expect(onCodeRegenerated).not.toHaveBeenCalled();
  });

  it('[EVE-19] adds several pasted emails separated by commas, spaces or new lines', async () => {
    add.mockResolvedValue({
      ...twoInvitees,
      invitations: [
        ...twoInvitees.invitations,
        { id: 'i-3', email: 'carla@example.com', invited_at: '2026-12-03T10:00:00Z', notified: false, notified_at: null },
        { id: 'i-4', email: 'dani@example.com', invited_at: '2026-12-03T10:00:00Z', notified: false, notified_at: null },
      ],
    });
    renderSection();
    await screen.findByRole('list', { name: 'Invitados' });

    userEvent.type(emailsField(), 'carla@example.com, dani@example.com{enter}ana@example.com');
    userEvent.click(screen.getByRole('button', { name: 'Agregar' }));

    await waitFor(() =>
      expect(add).toHaveBeenCalledWith('e-1', ['carla@example.com', 'dani@example.com', 'ana@example.com'])
    );
    expect(await screen.findByText('Se agregaron 2 emails a la lista.')).toBeInTheDocument();
    expect(screen.getByText('4 de 200')).toBeInTheDocument();
    expect(emailsField()).toHaveValue('');
  });

  it('[EVE-19] validates the emails before sending them', async () => {
    renderSection();
    await screen.findByRole('list', { name: 'Invitados' });

    userEvent.click(screen.getByRole('button', { name: 'Agregar' }));
    expect(await screen.findByText('Escribe al menos un email.')).toBeInTheDocument();

    userEvent.type(emailsField(), 'carla@example.com no-es-email');
    userEvent.click(screen.getByRole('button', { name: 'Agregar' }));
    expect(await screen.findByText('Revisa estos datos, no son emails válidos: no-es-email')).toBeInTheDocument();
    expect(add).not.toHaveBeenCalled();
  });

  it('[EVE-19] does not send more emails than the list admits', async () => {
    list.mockResolvedValue({ ...twoInvitees, max: 3 });
    renderSection();
    await screen.findByRole('list', { name: 'Invitados' });
    expect(screen.getByText('2 de 3')).toBeInTheDocument();

    userEvent.type(emailsField(), 'carla@example.com dani@example.com');
    userEvent.click(screen.getByRole('button', { name: 'Agregar' }));
    expect(await screen.findByText('La lista admite hasta 3 emails y ya tiene 2.')).toBeInTheDocument();
    expect(add).not.toHaveBeenCalled();
  });

  it('[EVE-19] shows the api errors translated: the limit with its numbers, a closed stage reloads the event', async () => {
    add.mockRejectedValueOnce(apiError(400, 'INVITATION_LIMIT_EXCEEDED', { max: 200, current_count: 199 }));
    const { onStageChanged } = renderSection();
    await screen.findByRole('list', { name: 'Invitados' });

    userEvent.type(emailsField(), 'carla@example.com');
    userEvent.click(screen.getByRole('button', { name: 'Agregar' }));
    expect(await screen.findByText('La lista admite hasta 200 emails y ya tiene 199.')).toBeInTheDocument();

    add.mockRejectedValueOnce(apiError(409, 'INVALID_INVITATION_STAGE', { current_stage: 'voting', is_cancelled: false }));
    userEvent.click(screen.getByRole('button', { name: 'Agregar' }));
    expect(
      await screen.findByText('La lista de invitados solo se puede cambiar en Creación y Participación.')
    ).toBeInTheDocument();
    expect(onStageChanged).toHaveBeenCalled();
  });

  it('[EVE-19] removes an email from the list', async () => {
    remove.mockResolvedValue({ ...twoInvitees, invitations: [twoInvitees.invitations[0]] });
    renderSection();
    await screen.findByRole('list', { name: 'Invitados' });

    userEvent.click(screen.getByRole('button', { name: 'Quitar bruno@example.com de la lista' }));
    await waitFor(() => expect(remove).toHaveBeenCalledWith('e-1', 'i-2'));
    expect(await screen.findByText('Se quitó bruno@example.com de la lista.')).toBeInTheDocument();
    expect(within(screen.getByRole('list', { name: 'Invitados' })).getAllByRole('listitem')).toHaveLength(1);
    expect(screen.getByText('1 de 200')).toBeInTheDocument();
  });

  it('[EVE-19] in voting and results the link stays and the list is read only', async () => {
    for (const stage of ['voting', 'results'] as const) {
      const view = renderSection({ stage });
      await screen.findByRole('list', { name: 'Invitados' });
      expect(screen.getByLabelText('Enlace de invitación')).toBeInTheDocument();
      expect(screen.getByRole('button', { name: 'Regenerar enlace' })).toBeInTheDocument();
      expect(screen.queryByLabelText(/^Agregar emails/)).toBeNull();
      expect(screen.queryByRole('button', { name: /^Quitar/ })).toBeNull();
      expect(
        screen.getByText('La lista ya no se puede cambiar: solo se edita en Creación y Participación.')
      ).toBeInTheDocument();
      expect(screen.getByText('Aviso pendiente')).toBeInTheDocument();
      view.unmount();
    }
  });

  it('[EVE-19] in Creación the list is editable', async () => {
    renderSection({ stage: 'creation' });
    await screen.findByRole('list', { name: 'Invitados' });
    expect(emailsField()).toBeInTheDocument();
    expect(screen.getAllByRole('button', { name: /^Quitar/ })).toHaveLength(2);
  });

  it('[EVE-19] an empty list says so, and a failed load can be retried', async () => {
    list.mockRejectedValueOnce(new TypeError('Failed to fetch')).mockResolvedValueOnce({ invitations: [], max: 200 });
    renderSection();
    userEvent.click(await screen.findByRole('button', { name: 'Reintentar' }));
    expect(await screen.findByText('Todavía no hay nadie en la lista.')).toBeInTheDocument();
    expect(screen.getByText('0 de 200')).toBeInTheDocument();
  });
});
