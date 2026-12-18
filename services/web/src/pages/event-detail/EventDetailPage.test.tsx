import React from 'react';
import { act, fireEvent, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { Route, Routes } from 'react-router-dom';
import EventDetailPage from './EventDetailPage';
import { renderWithProviders, sampleUser } from '../../test-utils/renderWithProviders';
import {
  ApiHealthService,
  AttachmentService,
  DistributedVotingService,
  EventService,
  UserService,
  VoteDraftService,
  extensionForMime,
} from '../../services/api';
import { ApiError } from '../../config/api';
import type { AttachmentResult, Attachment, Event, VotingResults } from '../../types';

jest.mock('../../context/AuthContext');
jest.mock('../../services/api');

const getEvent = EventService.getEventById as jest.Mock;
const listEvents = EventService.listEvents as jest.Mock;
const register = EventService.registerForEvent as jest.Mock;
const resend = UserService.resendVerificationEmail as jest.Mock;
const getParticipants = EventService.getParticipants as jest.Mock;
const getAttachments = AttachmentService.getEventAttachments as jest.Mock;
const upload = AttachmentService.uploadAttachment as jest.Mock;
const remove = AttachmentService.deleteAttachment as jest.Mock;
const getAssignment = DistributedVotingService.getParticipantAssignment as jest.Mock;
const getResults = DistributedVotingService.getDistributedResults as jest.Mock;
const submitRanking = DistributedVotingService.submitRankingVotes as jest.Mock;
const getDraft = VoteDraftService.getDraft as jest.Mock;
const saveDraft = VoteDraftService.saveDraft as jest.Mock;
const openAttachment = AttachmentService.openAssignedAttachment as jest.Mock;
const declareConflict = DistributedVotingService.declareConflict as jest.Mock;

const now = new Date(2026, 9, 5, 10, 0);

const ev: Event = {
  cover_color: 'lavender',
  category: 'other',
  id: 'e-1',
  title: 'Concurso de afiches',
  description: 'Diseña el afiche del festival de primavera.',
  stage: 'participation',
  date: '2026-10-01',
  organizer: 'Club de Diseño',
  max_participants: 20,
  participant_ids: ['u-2', 'u-3', 'u-4', 'u-5'],
  creator_id: 'u-9',
  is_paused: false,
  is_cancelled: false,
  participation_estimated_end_date: '2026-10-10',
  voting_estimated_end_date: null,
};
const registeredEv: Event = { ...ev, participant_ids: [...(ev.participant_ids ?? []), 'u-1'] };

const myAtt: Attachment = {
  id: 'a-1',
  event_id: 'e-1',
  participant_id: 'u-1',
  original_name: 'afiche.pdf',
  stored_name: '',
  file_size: 2516582,
  mime_type: 'application/pdf',
  description: 'Versión final',
  uploaded_at: '2026-10-03T12:00:00Z',
};

const r = (id: string, pid: string, name: string | undefined, file: string, score: number, rank: number): AttachmentResult => ({
  attachment_id: id,
  filename: file,
  participant_id: pid,
  participant_name: name,
  mbc_score: score,
  global_rank: rank,
  adjusted_rank: rank,
  vote_count: 3,
  average_rank: rank,
});
const results: VotingResults = {
  id: 'vr-1',
  event_id: 'e-1',
  global_ranking: [],
  participant_qualities: {},
  adjusted_ranking: [
    r('a-5', 'u-5', 'Eva Torres', 'cielo.gif', 0.22, 5),
    r('a-2', 'u-2', 'Bruno Ríos', 'sol.png', 0.74, 1),
    r('a-1', 'u-1', 'Ana Pérez', 'afiche.pdf', 0.4, 4),
    r('a-3', 'u-3', 'Carla Méndez', 'luna.pdf', 0.68, 2),
    r('a-4', 'u-4', 'Diego Sosa', 'mar.jpg', 0.51, 3),
  ],
  total_participants: 5,
  total_votes: 12,
  attachments_per_evaluator: 3,
  calculated_at: '2026-10-04T18:00:00Z',
};
const resultsEv: Event = {
  ...ev,
  stage: 'results',
  participant_ids: ['u-1', 'u-2', 'u-3', 'u-4', 'u-5'],
};

const guest = { user: null, isAuthenticated: false, loading: false };
const signedIn = () => ({
  user: sampleUser,
  isAuthenticated: true,
  loading: false,
  joinEvent: jest.fn(),
});

const pdfFile = (): File => {
  const f = new File(['x'], 'propuesta.pdf', { type: 'application/pdf' });
  Object.defineProperty(f, 'size', { value: 2516582 });
  return f;
};

const renderPage = (auth: Record<string, unknown> = guest, locale: 'es' | 'en' = 'es') =>
  renderWithProviders(
    <Routes>
      <Route path="/events/:eventId" element={<EventDetailPage />} />
      <Route path="/events/:eventId/manage" element={<p>gestion</p>} />
      <Route path="/login" element={<p>login</p>} />
    </Routes>,
    { route: '/events/e-1', auth, locale }
  );

const loaded = async () => screen.findByRole('heading', { level: 1 });
const dropzoneInput = () => screen.getByLabelText(/Arrastra tu archivo/) as HTMLInputElement;

describe('EventDetailPage', () => {
  beforeEach(() => {
    jest.useFakeTimers();
    jest.setSystemTime(now);
    jest.clearAllMocks();
    jest.spyOn(console, 'error').mockImplementation(() => undefined);
    (extensionForMime as jest.Mock).mockImplementation(jest.requireActual('../../services/api').extensionForMime);
    getEvent.mockResolvedValue(ev);
    getAttachments.mockResolvedValue([]);
    getAssignment.mockResolvedValue(null);
    getResults.mockResolvedValue(results);
    getParticipants.mockResolvedValue([]);
    listEvents.mockResolvedValue({
      items: [],
      pagination: { page: 1, limit: 1, total: 3, totalPages: 3 },
      stageCounts: { participation: 3, voting: 1, results: 2 },
    });
  });

  afterEach(() => {
    jest.useRealTimers();
    jest.restoreAllMocks();
  });

  describe('portada (S-021)', () => {
    it('TS-11: el hero toma el color del evento y su contenido usa variantes claras', async () => {
      getEvent.mockResolvedValue({ ...ev, cover_color: 'mint' });
      renderPage();
      await screen.findByRole('heading', { level: 1, name: 'Concurso de afiches' });

      const hero = document.querySelector('header.ev-hero') as HTMLElement;
      expect(hero.style.getPropertyValue('--ev-hero-bg')).toBe('var(--bg-cover-mint)');
      expect(within(hero).getByRole('button', { name: 'Compartir' })).not.toHaveClass('ui-button--on-band');
      expect(hero.querySelector('.ui-status-pill')).not.toBeNull();
      expect(hero.querySelector('.ui-status-pill--on-band')).toBeNull();
      expect(hero.querySelector('.ev-countdown--light')).not.toBeNull();
    });
  });

  describe('estructura y carga', () => {
    it('TS-49: visitante en Participación', async () => {
      renderPage();
      expect(await screen.findByRole('heading', { level: 1, name: 'Concurso de afiches' })).toBeInTheDocument();
      expect(screen.getByRole('link', { name: '← Eventos' })).toHaveAttribute('href', '/events');
      expect(screen.getByText('Inscripción abierta · cierra en 5 días')).toBeInTheDocument();
      expect(screen.getByText('Organiza Club de Diseño · 4 de 20 participantes')).toBeInTheDocument();
      expect(screen.getByRole('button', { name: 'Compartir' })).toBeInTheDocument();
      expect(screen.getByText('LA INSCRIPCIÓN CIERRA EN')).toBeInTheDocument();
      expect(screen.getByRole('timer')).toBeInTheDocument();
      expect(screen.getByText('Tu próximo paso')).toBeInTheDocument();
      expect(screen.getByRole('heading', { level: 2, name: 'Inscríbete para participar' })).toBeInTheDocument();
      expect(screen.getByText('Imagen o documento')).toBeInTheDocument();
      expect(screen.getByText('Máx. 10 MB')).toBeInTheDocument();
      expect(screen.getByText('Cierre: 10 oct 2026')).toBeInTheDocument();
      expect(screen.queryByRole('heading', { level: 2, name: 'Sobre el evento' })).toBeNull();
      expect(screen.queryByText('Diseña el afiche del festival de primavera.')).toBeNull();
      expect(screen.queryByRole('complementary')).toBeNull();
      expect(screen.queryByText('Tu progreso')).toBeNull();
      expect(screen.queryByRole('button', { name: 'Ver participantes' })).toBeNull();
      const current = screen.getByRole('listitem', { current: 'step' });
      expect(current).toHaveTextContent('Participación');
      expect(current).toHaveTextContent('Ahora');
      expect(ApiHealthService.checkHealth).not.toHaveBeenCalled();
    });

    it('TS-72: no encontrada (404, null, Creación)', async () => {
      getEvent.mockRejectedValueOnce(new ApiError({ status: 404, body: { error: 'x', code: 'EVENT_NOT_FOUND' } }));
      const first = renderPage();
      expect(await screen.findByRole('heading', { level: 1, name: 'No encontramos esta página' })).toBeInTheDocument();
      expect(screen.getByRole('button', { name: 'Ir a Eventos' })).toBeInTheDocument();
      expect(screen.getByTestId('location')).toHaveTextContent('/events/e-1');
      first.unmount();

      getEvent.mockResolvedValueOnce(null);
      const second = renderPage();
      expect(await screen.findByRole('heading', { level: 1, name: 'No encontramos esta página' })).toBeInTheDocument();
      second.unmount();

      getEvent.mockResolvedValueOnce({ ...ev, stage: 'creation' });
      renderPage();
      expect(await screen.findByRole('heading', { level: 1, name: 'No encontramos esta página' })).toBeInTheDocument();
    });

    it('TS-73: el autor va a la gestión y se espera a la sesión', async () => {
      getEvent.mockResolvedValue({ ...ev, creator_id: 'u-1' });
      renderPage(signedIn());
      await waitFor(() => expect(screen.getByTestId('location')).toHaveTextContent('/events/e-1/manage'));
      expect(screen.getByText('gestion')).toBeInTheDocument();
    });

    it('TS-73: con la sesión cargando no pide el evento', async () => {
      const view = renderPage({ ...guest, loading: true });
      expect(getEvent).not.toHaveBeenCalled();
      view.unmount();
      renderPage({ ...guest, loading: false });
      await loaded();
      expect(getEvent).toHaveBeenCalledTimes(1);
    });

    it('TS-74: error de carga con reintento', async () => {
      getEvent.mockRejectedValueOnce(new TypeError('Failed to fetch')).mockResolvedValueOnce(ev);
      renderPage();
      expect(screen.getByRole('status')).toHaveTextContent('Cargando evento…');
      expect(await screen.findByRole('alert')).toHaveTextContent('No pudimos cargar el evento.');
      expect(screen.getByRole('link', { name: 'Ir a Eventos' })).toHaveAttribute('href', '/events');
      userEvent.click(screen.getByRole('button', { name: 'Reintentar' }));
      expect(await screen.findByRole('heading', { level: 1, name: 'Concurso de afiches' })).toBeInTheDocument();
    });

    it('TS-75: diálogo de compartir', async () => {
      renderPage(signedIn());
      await loaded();
      userEvent.click(screen.getByRole('button', { name: 'Compartir' }));
      const share = await screen.findByRole('dialog', { name: 'Concurso de afiches' });
      expect(within(share).getByRole('button', { name: 'Copiar' })).toHaveFocus();
      expect(ApiHealthService.checkHealth).not.toHaveBeenCalled();
    });

    it('TS-76: sin avance de etapa y en inglés', async () => {
      renderPage({ ...signedIn(), user: { ...sampleUser, role: 'admin' } });
      await loaded();
      expect(screen.queryByRole('button', { name: /advance|avanzar/i })).toBeNull();
      expect(screen.queryByRole('button', { name: /configur/i })).toBeNull();
    });

    it('TS-76: en inglés', async () => {
      renderPage(guest, 'en');
      await loaded();
      expect(screen.getByRole('link', { name: '← Events' })).toBeInTheDocument();
      expect(screen.getByRole('heading', { level: 2, name: 'Sign up to take part' })).toBeInTheDocument();
      expect(screen.getByRole('button', { name: 'Sign up for the event' })).toBeInTheDocument();
      expect(screen.queryByRole('heading', { level: 2, name: 'Details' })).toBeNull();
      expect(screen.getByRole('button', { name: 'Share' })).toBeInTheDocument();
    });

    it('TS-77: en mobile "Tu próximo paso" va primero en el DOM', async () => {
      getEvent.mockResolvedValue(registeredEv);
      renderPage(signedIn());
      const next = (await screen.findByRole('heading', { level: 2, name: 'Sube tu propuesta' })).closest('section')!;
      ['Tu progreso'].forEach((name) => {
        const other = screen.getByText(name);
        expect(next.compareDocumentPosition(other) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
      });
      const summary = document.querySelector('.ev-stage-timeline__summary') as HTMLElement;
      expect(summary).toHaveTextContent('Cierra el 10 oct 2026');
      expect(summary).toHaveTextContent('Participación · Ahora · Etapa 2 de 4');
    });
  });

  describe('Participación', () => {
    it('[INS-02] TS-50: sin sesión "Inscribirme" lleva al login con next', async () => {
      renderPage();
      await loaded();
      userEvent.click(screen.getByRole('button', { name: 'Inscribirme al evento' }));
      expect(screen.getByTestId('location')).toHaveTextContent('/login?next=%2Fevents%2Fe-1');
      expect(register).not.toHaveBeenCalled();
    });

    it('TS-51: inscribirse pasa a "Sube tu propuesta"', async () => {
      const auth = signedIn();
      getEvent.mockResolvedValueOnce(ev).mockResolvedValueOnce(registeredEv);
      let resolve: () => void = () => undefined;
      register.mockReturnValue(new Promise<void>((res) => { resolve = res; }));
      renderPage(auth);
      await loaded();
      userEvent.click(screen.getByRole('button', { name: 'Inscribirme al evento' }));
      expect(screen.getByRole('button', { name: 'Inscribiendo…' })).toBeDisabled();
      await act(async () => {
        resolve();
      });
      expect(register).toHaveBeenCalledWith('e-1', null);
      expect(auth.joinEvent).toHaveBeenCalledWith('e-1');
      expect(await screen.findByRole('heading', { level: 2, name: 'Sube tu propuesta' })).toBeInTheDocument();
      expect(screen.getByText('Inscrito · falta tu archivo')).toBeInTheDocument();
      const progress = screen.getByRole('heading', { level: 2, name: 'Tu progreso' }).closest('section')!;
      expect(within(progress).getByText('Confirmada')).toBeInTheDocument();
      expect(within(progress).getByText('Pendiente · cierra en 5 días')).toBeInTheDocument();
      expect(screen.getByText('Organiza Club de Diseño · 5 de 20 participantes')).toBeInTheDocument();
      expect(document.body.textContent).not.toMatch(/Registered|inscripción confirmada/i);
    });

    it('TS-52: errores de inscripción por code', async () => {
      register.mockRejectedValueOnce(
        new ApiError({
          status: 400,
          body: { error: 'x', code: 'MAX_PARTICIPANTS_REACHED', current_count: 20, max_participants: 20 },
        })
      );
      const first = renderPage(signedIn());
      await loaded();
      userEvent.click(screen.getByRole('button', { name: 'Inscribirme al evento' }));
      const alert = await screen.findByRole('alert');
      expect(alert).toHaveTextContent('El cupo está completo. No quedan lugares en este evento.');
      expect(alert.closest('section')).toHaveTextContent('Tu próximo paso');
      await waitFor(() => expect(getEvent).toHaveBeenCalledTimes(2));
      first.unmount();

      register.mockRejectedValueOnce(new ApiError({ status: 500, body: { error: 'server-secret', code: 'REGISTRATION_ERROR' } }));
      renderPage(signedIn());
      await loaded();
      userEvent.click(screen.getByRole('button', { name: 'Inscribirme al evento' }));
      expect(await screen.findByRole('alert')).toHaveTextContent('No pudimos inscribirte. Intenta de nuevo.');
      expect(document.body.textContent).not.toContain('server-secret');
    });

    describe('[INS-10] cuenta sin el email verificado', () => {
      const notVerified = () =>
        register.mockRejectedValueOnce(new ApiError({ status: 403, body: { error: 'x', code: 'EMAIL_NOT_VERIFIED' } }));
      const tryToRegister = async () => {
        renderPage(signedIn());
        await loaded();
        userEvent.click(screen.getByRole('button', { name: 'Inscribirme al evento' }));
        return screen.findByText('Confirma tu email para inscribirte. Te enviamos un enlace a ana@example.com.');
      };

      it('[INS-10][INS-E22] «Participar» muestra que falta confirmar el email, con «Reenviar enlace»', async () => {
        notVerified();
        const message = await tryToRegister();
        expect(message.closest('section')).toHaveTextContent('Tu próximo paso');
        expect(screen.getByRole('button', { name: 'Reenviar enlace' })).toBeInTheDocument();
        expect(document.body.textContent).not.toContain('EMAIL_NOT_VERIFIED');
        expect(screen.queryByRole('alert')).toBeNull();
      });

      it('[INS-10][ACC-14] «Reenviar enlace» pide otro enlace y lo dice', async () => {
        notVerified();
        resend.mockResolvedValueOnce(undefined);
        await tryToRegister();
        userEvent.click(screen.getByRole('button', { name: 'Reenviar enlace' }));
        expect(await screen.findByText('Te enviamos un enlace nuevo a ana@example.com.')).toBeInTheDocument();
        expect(resend).toHaveBeenCalledTimes(1);
      });

      it.each([
        ['ACC-E19', 429, 'VERIFICATION_EMAIL_TOO_SOON', 'Espera un momento antes de pedir otro enlace.'],
        ['ACC-E20', 409, 'EMAIL_ALREADY_VERIFIED', 'Tu email ya está confirmado.'],
        ['ACC-E21', 500, 'EMAIL_SEND_ERROR', 'No pudimos enviarte el email. Intenta de nuevo en unos minutos.'],
        ['ACC-E22', 503, 'EMAIL_DISABLED', 'No pudimos enviarte el email. Intenta de nuevo en unos minutos.'],
        ['ACC-E24', 429, 'TOO_MANY_REQUESTS', 'Demasiados intentos. Espera un minuto.'],
      ])('[%s] «Reenviar enlace» que responde %i %s', async (_id, status, code, text) => {
        notVerified();
        resend.mockRejectedValueOnce(new ApiError({ status, body: { error: 'server text', code } }));
        await tryToRegister();
        userEvent.click(screen.getByRole('button', { name: 'Reenviar enlace' }));
        expect(await screen.findByText(text)).toBeInTheDocument();
        expect(document.body.textContent).not.toContain('server text');
      });
    });

    describe('inscrito sin propuesta', () => {
      beforeEach(() => {
        getEvent.mockResolvedValue(registeredEv);
      });

      it('TS-53: elegir un archivo válido', async () => {
        renderPage(signedIn());
        await screen.findByRole('heading', { level: 2, name: 'Sube tu propuesta' });
        expect(screen.getByText('Puedes reemplazarla las veces que quieras hasta el 10 oct 2026.')).toBeInTheDocument();
        expect(screen.getByRole('button', { name: 'Enviar propuesta' })).toBeDisabled();
        expect(screen.getByText('Elige un archivo para continuar')).toBeInTheDocument();
        userEvent.upload(dropzoneInput(), pdfFile());
        expect(screen.getByText('PDF')).toBeInTheDocument();
        expect(screen.getByText('propuesta.pdf')).toBeInTheDocument();
        expect(screen.getByText('2,4 MB')).toBeInTheDocument();
        expect(screen.getByText('listo para enviar')).toBeInTheDocument();
        expect(screen.getByRole('button', { name: 'Cambiar archivo propuesta.pdf' })).toBeInTheDocument();
        expect(screen.getByLabelText(/Comentario/)).toBeInTheDocument();
        expect(screen.getByText('0 / 1000')).toBeInTheDocument();
        expect(screen.getByText('Lo verán los evaluadores junto a tu archivo.')).toBeInTheDocument();
        expect(screen.getByRole('button', { name: 'Enviar propuesta' })).toBeEnabled();
        expect(screen.getByText('Podrás reemplazarlo hasta el cierre')).toBeInTheDocument();
      });

      it('TS-54: enviar la propuesta', async () => {
        let resolve: (a: Attachment) => void = () => undefined;
        upload.mockReturnValue(new Promise<Attachment>((res) => { resolve = res; }));
        renderPage(signedIn());
        await screen.findByRole('heading', { level: 2, name: 'Sube tu propuesta' });
        userEvent.upload(dropzoneInput(), pdfFile());
        userEvent.type(screen.getByLabelText(/Comentario/), 'Versión final');
        userEvent.click(screen.getByRole('button', { name: 'Enviar propuesta' }));
        expect(screen.getByRole('button', { name: 'Enviando propuesta…' })).toBeDisabled();
        expect(screen.getByRole('button', { name: 'Cambiar archivo propuesta.pdf' })).toBeDisabled();
        await act(async () => {
          resolve({ ...myAtt, original_name: 'propuesta.pdf' });
        });
        expect(upload).toHaveBeenCalledWith('e-1', 'u-1', expect.any(File), 'Versión final');
        const status = screen
          .getAllByRole('status')
          .find((el) => el.textContent?.includes('Recibimos tu propuesta.'));
        expect(status).toBeDefined();
        expect(screen.getByRole('heading', { level: 2, name: 'Tu propuesta está enviada' })).toBeInTheDocument();
        expect(screen.getByText('Enviada el 3 oct 2026')).toBeInTheDocument();
        expect(screen.getByRole('button', { name: 'Reemplazar archivo' })).toBeInTheDocument();
        const progress = screen.getByRole('heading', { level: 2, name: 'Tu progreso' }).closest('section')!;
        expect(within(progress).getByText('Enviada')).toBeInTheDocument();
        expect(screen.getByText('Propuesta enviada')).toBeInTheDocument();
        act(() => {
          jest.advanceTimersByTime(5000);
        });
        expect(screen.queryByText('Recibimos tu propuesta.')).toBeNull();
      });

      it('TS-55: el comentario llega a 1000 caracteres', async () => {
        renderPage(signedIn());
        await screen.findByRole('heading', { level: 2, name: 'Sube tu propuesta' });
        userEvent.upload(dropzoneInput(), pdfFile());
        const field = screen.getByLabelText(/Comentario/) as HTMLTextAreaElement;
        expect(field).toHaveAttribute('maxlength', '1000');
        fireEvent.change(field, { target: { value: 'a'.repeat(1000) } });
        expect(screen.getByText('1000 / 1000')).toBeInTheDocument();
      });

      it('TS-56: rechazo por tamaño', async () => {
        renderPage(signedIn());
        await screen.findByRole('heading', { level: 2, name: 'Sube tu propuesta' });
        const big = new File(['x'], 'grande.pdf', { type: 'application/pdf' });
        Object.defineProperty(big, 'size', { value: 11 * 1024 * 1024 });
        userEvent.upload(dropzoneInput(), big);
        expect(screen.getByRole('alert')).toHaveTextContent('El archivo supera los 10 MB.');
        expect(screen.queryByText('grande.pdf')).toBeNull();
        expect(screen.getByRole('button', { name: 'Enviar propuesta' })).toBeDisabled();
        expect(upload).not.toHaveBeenCalled();
      });

      it('TS-57: rechazo por tipo', async () => {
        renderPage(signedIn());
        await screen.findByRole('heading', { level: 2, name: 'Sube tu propuesta' });
        fireEvent.change(dropzoneInput(), {
          target: { files: [new File(['x'], 'virus.exe', { type: 'application/x-msdownload' })] },
        });
        expect(screen.getByRole('alert')).toHaveTextContent(
          'Ese formato no está permitido. Usa JPG, PNG, GIF, WebP, PDF, TXT, DOC o DOCX.'
        );
      });

      it('[INS-E11] a name of more than 255 characters is rejected with its message and nothing is uploaded', async () => {
        renderPage(signedIn());
        await screen.findByRole('heading', { level: 2, name: 'Sube tu propuesta' });
        fireEvent.change(dropzoneInput(), {
          target: { files: [new File(['x'], `${'a'.repeat(252)}.pdf`, { type: 'application/pdf' })] },
        });
        expect(screen.getByRole('alert')).toHaveTextContent(
          'El nombre del archivo es demasiado largo. Usa uno de hasta 255 caracteres.'
        );
        expect(screen.getByRole('button', { name: 'Enviar propuesta' })).toBeDisabled();
        expect(upload).not.toHaveBeenCalled();
      });

      it('TS-58: falla de subida conserva archivo y comentario', async () => {
        upload.mockRejectedValueOnce(new ApiError({ status: 500, body: { error: 'x', code: 'FILE_SAVE_ERROR' } }));
        renderPage(signedIn());
        await screen.findByRole('heading', { level: 2, name: 'Sube tu propuesta' });
        userEvent.upload(dropzoneInput(), pdfFile());
        userEvent.type(screen.getByLabelText(/Comentario/), 'Hola');
        userEvent.click(screen.getByRole('button', { name: 'Enviar propuesta' }));
        expect(await screen.findByRole('alert')).toHaveTextContent('No pudimos enviar tu propuesta. Intenta de nuevo.');
        expect(screen.getByText('propuesta.pdf')).toBeInTheDocument();
        expect(screen.getByLabelText(/Comentario/)).toHaveValue('Hola');
        expect(screen.getByRole('button', { name: 'Enviar propuesta' })).toBeEnabled();
      });

      it('TS-58: error con code conocido', async () => {
        upload.mockRejectedValueOnce(new ApiError({ status: 400, body: { error: 'x', code: 'FILE_TOO_LARGE' } }));
        renderPage(signedIn());
        await screen.findByRole('heading', { level: 2, name: 'Sube tu propuesta' });
        userEvent.upload(dropzoneInput(), pdfFile());
        userEvent.click(screen.getByRole('button', { name: 'Enviar propuesta' }));
        expect(await screen.findByRole('alert')).toHaveTextContent('El archivo es demasiado grande. Sube uno más liviano.');
      });

      it('[INS-E15] a second proposal in the event shows that one was already uploaded', async () => {
        upload.mockRejectedValueOnce(
          new ApiError({ status: 409, body: { error: 'x', code: 'DUPLICATE_ATTACHMENT', existing_attachment_id: 'a-1' } }),
        );
        renderPage(signedIn());
        await screen.findByRole('heading', { level: 2, name: 'Sube tu propuesta' });
        userEvent.upload(dropzoneInput(), pdfFile());
        userEvent.click(screen.getByRole('button', { name: 'Enviar propuesta' }));
        expect(await screen.findByRole('alert')).toHaveTextContent('Ya subiste una propuesta a este evento.');
      });

      it('[INS-08] after an upload rejected as a duplicate the page shows the proposal already uploaded', async () => {
        upload.mockRejectedValueOnce(
          new ApiError({ status: 409, body: { error: 'x', code: 'DUPLICATE_ATTACHMENT', existing_attachment_id: 'a-1' } }),
        );
        getAttachments.mockResolvedValueOnce([]).mockResolvedValue([myAtt]);
        renderPage(signedIn());
        await screen.findByRole('heading', { level: 2, name: 'Sube tu propuesta' });
        userEvent.upload(dropzoneInput(), pdfFile());
        userEvent.type(screen.getByLabelText(/Comentario/), 'Hola');
        userEvent.click(screen.getByRole('button', { name: 'Enviar propuesta' }));
        expect(await screen.findByRole('heading', { level: 2, name: 'Tu propuesta está enviada' })).toBeInTheDocument();
        expect(screen.getByRole('alert')).toHaveTextContent('Ya subiste una propuesta a este evento.');
        expect(screen.getByText('afiche.pdf')).toBeInTheDocument();
        expect(screen.queryByText('propuesta.pdf')).toBeNull();
        expect(screen.queryByText('Inscrito · falta tu archivo')).toBeNull();
        expect(screen.queryByRole('button', { name: /Enviar propuesta/ })).toBeNull();
        expect(screen.queryByLabelText(/Comentario/)).toBeNull();
        const progress = screen.getByRole('heading', { level: 2, name: 'Tu progreso' }).closest('section')!;
        expect(within(progress).getByText('Enviada')).toBeInTheDocument();
      });
    });

    describe('reemplazo', () => {
      beforeEach(() => {
        getEvent.mockResolvedValue(registeredEv);
        getAttachments.mockResolvedValue([myAtt]);
      });

      const startReplace = async () => {
        renderPage(signedIn());
        await screen.findByRole('heading', { level: 2, name: 'Tu propuesta está enviada' });
        userEvent.click(screen.getByRole('button', { name: 'Reemplazar archivo' }));
        userEvent.upload(dropzoneInput(), pdfFile());
      };

      it('TS-59: reemplazar sin modal: primero DELETE y después POST', async () => {
        remove.mockResolvedValue(undefined);
        upload.mockResolvedValue({ ...myAtt, id: 'a-2', original_name: 'propuesta.pdf' });
        await startReplace();
        expect(screen.getByLabelText(/Comentario/)).toHaveValue('Versión final');
        userEvent.click(screen.getByRole('button', { name: 'Enviar nueva versión' }));
        await waitFor(() => expect(upload).toHaveBeenCalledTimes(1));
        expect(remove).toHaveBeenCalledWith('a-1');
        expect(upload).toHaveBeenCalledWith('e-1', 'u-1', expect.any(File), 'Versión final');
        expect(remove.mock.invocationCallOrder[0]).toBeLessThan(upload.mock.invocationCallOrder[0]);
        expect(await screen.findByText('Recibimos tu propuesta.')).toBeInTheDocument();
        expect(screen.getByText('propuesta.pdf')).toBeInTheDocument();
        expect(screen.queryByRole('dialog')).toBeNull();
      });

      it('TS-60: falla el DELETE y nada cambia', async () => {
        remove.mockRejectedValue(new ApiError({ status: 500, body: { error: 'x', code: 'DB_DELETE_ERROR' } }));
        await startReplace();
        userEvent.click(screen.getByRole('button', { name: 'Enviar nueva versión' }));
        expect(await screen.findByRole('alert')).toHaveTextContent('No pudimos reemplazar tu propuesta. Intenta de nuevo.');
        expect(upload).not.toHaveBeenCalled();
        expect(screen.getByText('propuesta.pdf')).toBeInTheDocument();
        const progress = screen.getByRole('heading', { level: 2, name: 'Tu progreso' }).closest('section')!;
        expect(within(progress).getByText('Enviada')).toBeInTheDocument();
      });

      it('TS-61: DELETE ok y POST falla: vuelve a "Sube tu propuesta" y reintenta solo el POST', async () => {
        remove.mockResolvedValue(undefined);
        upload.mockRejectedValueOnce(new TypeError('Failed to fetch'));
        await startReplace();
        userEvent.click(screen.getByRole('button', { name: 'Enviar nueva versión' }));
        expect(await screen.findByRole('alert')).toHaveTextContent(
          'No pudimos conectar con el servidor. Revisa tu conexión e inténtalo de nuevo.'
        );
        expect(screen.getByRole('heading', { level: 2, name: 'Sube tu propuesta' })).toBeInTheDocument();
        expect(screen.getByText('propuesta.pdf')).toBeInTheDocument();
        expect(screen.getByLabelText(/Comentario/)).toHaveValue('Versión final');
        upload.mockResolvedValueOnce({ ...myAtt, id: 'a-3', original_name: 'propuesta.pdf' });
        userEvent.click(screen.getByRole('button', { name: 'Enviar propuesta' }));
        await waitFor(() => expect(upload).toHaveBeenCalledTimes(2));
        expect(remove).toHaveBeenCalledTimes(1);
      });

      it('[INS-08] DELETE ok and POST rejected as a duplicate: shows the proposal another tab uploaded', async () => {
        const other: Attachment = { ...myAtt, id: 'a-9', original_name: 'otra.pdf' };
        remove.mockResolvedValue(undefined);
        upload.mockRejectedValueOnce(
          new ApiError({ status: 409, body: { error: 'x', code: 'DUPLICATE_ATTACHMENT', existing_attachment_id: 'a-9' } }),
        );
        getAttachments.mockResolvedValueOnce([myAtt]).mockResolvedValue([other]);
        await startReplace();
        userEvent.click(screen.getByRole('button', { name: 'Enviar nueva versión' }));
        expect(await screen.findByText('otra.pdf')).toBeInTheDocument();
        expect(screen.getByRole('heading', { level: 2, name: 'Tu propuesta está enviada' })).toBeInTheDocument();
        expect(screen.getByRole('alert')).toHaveTextContent('Ya subiste una propuesta a este evento.');
        expect(screen.queryByRole('button', { name: /Enviar/ })).toBeNull();
      });
    });

    it('TS-62: pausado', async () => {
      getEvent.mockResolvedValue({ ...registeredEv, is_paused: true });
      const first = renderPage(signedIn());
      expect(await screen.findByRole('heading', { level: 2, name: 'El evento está pausado' })).toBeInTheDocument();
      expect(screen.getByText('Evento pausado')).toBeInTheDocument();
      expect(screen.getByText(/Por ahora no se puede inscribir ni subir propuestas/)).toBeInTheDocument();
      expect(screen.queryByRole('button', { name: 'Inscribirme al evento' })).toBeNull();
      expect(screen.queryByLabelText(/Arrastra tu archivo/)).toBeNull();
      expect(screen.queryByRole('button', { name: /Enviar propuesta/ })).toBeNull();
      first.unmount();

      getEvent.mockResolvedValue({ ...ev, is_paused: true });
      renderPage(guest);
      expect(await screen.findByRole('heading', { level: 2, name: 'El evento está pausado' })).toBeInTheDocument();
      expect(screen.queryByRole('button', { name: 'Inscribirme al evento' })).toBeNull();
    });

    it('TS-63: cupo completo', async () => {
      getEvent.mockResolvedValue({
        ...ev,
        participant_ids: Array.from({ length: 20 }, (_, i) => `p-${i}`),
      });
      renderPage(signedIn());
      expect(await screen.findByRole('heading', { level: 2, name: 'El cupo está completo' })).toBeInTheDocument();
      expect(screen.getByText('No quedan lugares en este evento.')).toBeInTheDocument();
      expect(screen.queryByRole('button', { name: 'Inscribirme al evento' })).toBeNull();
      expect(screen.getByText('Organiza Club de Diseño · 20 de 20 participantes')).toBeInTheDocument();
    });
  });

  describe('Votación', () => {
    const voting: Event = {
      ...ev,
      stage: 'voting',
      voting_estimated_end_date: '2026-10-12',
      participant_ids: ['u-1', 'u-2'],
    };

    it('TS-64: inscrito sin propuesta', async () => {
      getEvent.mockResolvedValue(voting);
      getAssignment.mockResolvedValue(null);
      renderPage(signedIn());
      expect(await screen.findByRole('heading', { level: 2, name: 'No participas en esta votación' })).toBeInTheDocument();
      expect(getAssignment).toHaveBeenCalledWith('e-1', 'u-1');
      expect(screen.getByText('Votación en curso')).toBeInTheDocument();
      expect(screen.getByText(/No subiste una propuesta durante la inscripción/)).toBeInTheDocument();
      expect(screen.queryByRole('list', { name: 'Tu ranking de propuestas' })).toBeNull();
      expect(getDraft).not.toHaveBeenCalled();
      expect(screen.queryByText('Al cerrar la votación se publica el ranking final para todos.')).toBeNull();
    });

    it('TS-65: sin inscripción', async () => {
      getEvent.mockResolvedValue({ ...voting, participant_ids: ['u-2'] });
      const first = renderPage(guest);
      expect(await screen.findByRole('heading', { level: 2, name: 'La votación está en curso' })).toBeInTheDocument();
      expect(screen.getByText('LA VOTACIÓN CIERRA EN')).toBeInTheDocument();
      expect(screen.getByRole('timer')).toBeInTheDocument();
      expect(screen.getByText(/Los participantes están evaluando las propuestas/)).toBeInTheDocument();
      expect(screen.queryByText(/Al cerrar la votación se publica el ranking final/)).toBeNull();
      first.unmount();
      renderPage(signedIn());
      expect(await screen.findByRole('heading', { level: 2, name: 'La votación está en curso' })).toBeInTheDocument();
      expect(getAssignment).not.toHaveBeenCalled();
    });

    it('TS-66: con asignación', async () => {
      getEvent.mockResolvedValue(voting);
      const assignment = {
        id: 'as-1',
        event_id: 'e-1',
        is_completed: false,
        completed_at: null,
        attachments: [1, 2, 3].map((n) => ({
          id: `f${n}`,
          label: `Propuesta ${n}`,
          mime_type: 'application/pdf',
          file_size: 100,
          description: null,
        })),
      };
      getAssignment.mockResolvedValue(assignment);
      const first = renderPage(signedIn());
      expect(await screen.findByRole('heading', { level: 2, name: 'Ordena las 3 propuestas' })).toBeInTheDocument();
      expect(screen.getByText('Te toca votar · cierra en 7 días')).toBeInTheDocument();
      expect(screen.getByRole('list', { name: 'Tu ranking de propuestas' })).toBeInTheDocument();
      const aside = screen.getByRole('complementary');
      expect(within(aside).getByText('¿Cómo cuenta tu voto?')).toBeInTheDocument();
      expect(within(aside).getByText(/Tu orden se compara con el ranking de la comunidad/)).toBeInTheDocument();
      const progress = within(aside).getByRole('heading', { level: 4, name: 'Tu progreso' }).closest('section')!;
      expect(within(progress).getByText('Propuesta enviada')).toBeInTheDocument();
      expect(within(progress).getByText('Enviar ranking')).toBeInTheDocument();
      expect(within(progress).getByText('Ver resultados')).toBeInTheDocument();
      expect(within(progress).queryByText('Inscripción')).toBeNull();
      expect(within(progress).getByText('Enviar ranking').closest('li')).toHaveAttribute('aria-current', 'step');
      expect(within(aside).queryByRole('heading', { level: 2, name: 'Detalles' })).toBeNull();
      const how = within(aside).getByText('¿Cómo cuenta tu voto?').closest('.edp-item')!;
      expect(how.compareDocumentPosition(progress) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
      first.unmount();

      getAssignment.mockResolvedValue({ ...assignment, is_completed: true });
      renderPage(signedIn());
      expect(await screen.findByRole('heading', { level: 2, name: 'Tu ranking está enviado' })).toBeInTheDocument();
      expect(screen.getByText('Ranking enviado')).toBeInTheDocument();
    });

    it('error al cargar la asignación con reintento', async () => {
      getEvent.mockResolvedValue(voting);
      getAssignment.mockRejectedValueOnce(new TypeError('Failed to fetch')).mockResolvedValueOnce(null);
      renderPage(signedIn());
      expect(await screen.findByRole('alert')).toHaveTextContent('No pudimos cargar tus propuestas asignadas.');
      expect(screen.queryByRole('list', { name: 'Tu ranking de propuestas' })).toBeNull();
      userEvent.click(screen.getByRole('button', { name: 'Reintentar' }));
      expect(await screen.findByRole('heading', { level: 2, name: 'No participas en esta votación' })).toBeInTheDocument();
    });
  });

  describe('Ranking (S-017)', () => {
    const DOCX = 'application/vnd.openxmlformats-officedocument.wordprocessingml.document';
    const A = {
      id: 'a1',
      event_id: 'e-1',
      is_completed: false,
      completed_at: null,
      attachments: [
        { id: 'f1', label: 'Propuesta 1', mime_type: 'application/pdf', file_size: 1048576, description: 'Logo' },
        { id: 'f2', label: 'Propuesta 2', mime_type: 'image/png', file_size: 524288, description: null },
        { id: 'f3', label: 'Propuesta 3', mime_type: DOCX, file_size: 2097152, description: null },
      ],
    };
    const voting: Event = {
      ...ev,
      stage: 'voting',
      voting_estimated_end_date: '2026-10-12',
      participant_ids: ['u-1', 'u-2'],
    };
    const draftOf = (...ids: string[]) => ({
      assignment_id: 'a1',
      participant_id: 'u-1',
      rankings: ids.map((id, i) => ({ attachment_id: id, rank: i + 1 })),
      updated_at: '2026-10-05T10:00:00Z',
    });
    const rankingOf = (...ids: string[]) => ids.map((id, i) => ({ attachment_id: id, rank: i + 1 }));
    const SUBMITTED_KEY = 'openparallax_submitted_ranking:a1';
    const titles = () =>
      within(screen.getByRole('list', { name: 'Tu ranking de propuestas' }))
        .getAllByRole('listitem')
        .map((li) => /Propuesta \d/.exec(li.textContent ?? '')?.[0]);
    const ready = async () => screen.findByRole('list', { name: 'Tu ranking de propuestas' });

    beforeEach(() => {
      localStorage.clear();
      getEvent.mockResolvedValue(voting);
      getAssignment.mockResolvedValue(A);
      getDraft.mockResolvedValue(null);
      saveDraft.mockResolvedValue(undefined);
      submitRanking.mockResolvedValue({ replaced: false });
      openAttachment.mockResolvedValue(undefined);
      jest.spyOn(window, 'open').mockReturnValue(null);
    });

    it('TS-24: lista con el borrador', async () => {
      getDraft.mockResolvedValue(draftOf('f3', 'f1', 'f2'));
      renderPage(signedIn());
      await ready();
      expect(screen.getByRole('heading', { level: 2, name: 'Ordena las 3 propuestas' })).toBeInTheDocument();
      expect(titles()).toEqual(['Propuesta 3', 'Propuesta 1', 'Propuesta 2']);
      const send = screen.getByRole('button', { name: 'Enviar mi ranking' });
      expect(send).toBeEnabled();
      expect(send).toHaveClass('ui-button--primary');
      expect(screen.getByText('¿Cómo cuenta tu voto?')).toBeInTheDocument();
    });

    it('TS-25: el borrador se guarda una vez con debounce', async () => {
      renderPage(signedIn());
      await ready();
      // Dos cambios seguidos dentro de la ventana: 1,2,3 → 1,3,2 → 3,1,2 → un solo guardado.
      userEvent.click(screen.getByRole('button', { name: 'Subir Propuesta 3' }));
      userEvent.click(screen.getByRole('button', { name: 'Subir Propuesta 3' }));
      expect(saveDraft).not.toHaveBeenCalled();
      await act(async () => {
        jest.advanceTimersByTime(500);
      });
      expect(saveDraft).toHaveBeenCalledTimes(1);
      expect(saveDraft).toHaveBeenCalledWith('e-1', 'u-1', rankingOf('f3', 'f1', 'f2'));
      expect(within(screen.getByRole('status', { name: '' })).getByText('Borrador guardado')).toBeInTheDocument();
    });

    it('TS-26: falla el borrador', async () => {
      saveDraft.mockRejectedValue(new ApiError({ status: 500, body: { error: 'x', code: 'DRAFT_SAVE_ERROR' } }));
      renderPage(signedIn());
      await ready();
      userEvent.click(screen.getByRole('button', { name: 'Bajar Propuesta 1' }));
      await act(async () => {
        jest.advanceTimersByTime(500);
      });
      expect(screen.getByRole('alert')).toHaveTextContent(
        'No pudimos guardar el borrador. Tus cambios siguen en pantalla.'
      );
      expect(titles()).toEqual(['Propuesta 2', 'Propuesta 1', 'Propuesta 3']);
      expect(screen.queryByText('Borrador guardado')).toBeNull();
    });

    it('TS-27: sin borrador usa el orden de la asignación', async () => {
      renderPage(signedIn());
      await ready();
      expect(titles()).toEqual(['Propuesta 1', 'Propuesta 2', 'Propuesta 3']);
    });

    it('TS-28: falla al leer el borrador no bloquea', async () => {
      getDraft.mockRejectedValue(new ApiError({ status: 500, body: { error: 'x', code: 'DRAFT_GET_ERROR' } }));
      renderPage(signedIn());
      await ready();
      expect(titles()).toEqual(['Propuesta 1', 'Propuesta 2', 'Propuesta 3']);
      expect(screen.queryByRole('alert')).toBeNull();
    });

    it('TS-29: envío', async () => {
      getDraft.mockResolvedValue(draftOf('f3', 'f1', 'f2'));
      renderPage(signedIn());
      await ready();
      userEvent.click(screen.getByRole('button', { name: 'Enviar mi ranking' }));
      expect(await screen.findByText('Recibimos tu ranking.')).toBeInTheDocument();
      expect(submitRanking).toHaveBeenCalledWith('e-1', 'u-1', 'a1', rankingOf('f3', 'f1', 'f2'));
      await waitFor(() => expect(saveDraft).toHaveBeenCalledWith('e-1', 'u-1', rankingOf('f3', 'f1', 'f2')));
      expect(screen.getByRole('heading', { level: 2, name: 'Tu ranking está enviado' })).toBeInTheDocument();
      expect(screen.getByText('Ranking enviado')).toBeInTheDocument();
      const aside = screen.getByRole('complementary');
      const progress = within(aside).getByRole('heading', { level: 4, name: 'Tu progreso' }).closest('section')!;
      expect(within(progress).getByText('Enviar ranking')).toBeInTheDocument();
      const resend = screen.getByRole('button', { name: 'Reenviar mi ranking' });
      expect(resend).toHaveClass('ui-button--secondary');
      expect(resend).toBeDisabled();
      expect(localStorage.getItem(SUBMITTED_KEY)).toBe('["f3","f1","f2"]');
    });

    it('TS-30: envío en curso', async () => {
      let resolve: (v: { replaced: boolean }) => void = () => undefined;
      submitRanking.mockReturnValue(new Promise((r) => (resolve = r)));
      renderPage(signedIn());
      await ready();
      userEvent.click(screen.getByRole('button', { name: 'Enviar mi ranking' }));
      const busy = await screen.findByRole('button', { name: 'Enviando ranking…' });
      expect(busy).toHaveAttribute('aria-busy', 'true');
      userEvent.click(busy);
      expect(submitRanking).toHaveBeenCalledTimes(1);
      screen.getAllByRole('button', { name: /^(Subir|Bajar)/ }).forEach((b) => expect(b).toBeDisabled());
      await act(async () => {
        resolve({ replaced: false });
      });
    });

    it('TS-31: el envío cancela el borrador pendiente', async () => {
      renderPage(signedIn());
      await ready();
      userEvent.click(screen.getByRole('button', { name: 'Bajar Propuesta 1' }));
      userEvent.click(screen.getByRole('button', { name: 'Enviar mi ranking' }));
      await screen.findByText('Recibimos tu ranking.');
      await act(async () => {
        jest.advanceTimersByTime(1000);
      });
      expect(saveDraft).toHaveBeenCalledTimes(1);
      expect(saveDraft).toHaveBeenCalledWith('e-1', 'u-1', rankingOf('f2', 'f1', 'f3'));
    });

    it('TS-32: Reenviar se habilita solo si cambia el orden', async () => {
      getAssignment.mockResolvedValue({ ...A, is_completed: true });
      localStorage.setItem(SUBMITTED_KEY, '["f1","f2","f3"]');
      renderPage(signedIn());
      await ready();
      const resend = () => screen.getByRole('button', { name: 'Reenviar mi ranking' });
      expect(resend()).toBeDisabled();
      userEvent.click(screen.getByRole('button', { name: 'Bajar Propuesta 1' }));
      expect(resend()).toBeEnabled();
      userEvent.click(screen.getByRole('button', { name: 'Subir Propuesta 1' }));
      expect(resend()).toBeDisabled();
    });

    it('TS-33: reenvío', async () => {
      getAssignment.mockResolvedValue({ ...A, is_completed: true });
      localStorage.setItem(SUBMITTED_KEY, '["f1","f2","f3"]');
      submitRanking.mockResolvedValue({ replaced: true });
      renderPage(signedIn());
      await ready();
      userEvent.click(screen.getByRole('button', { name: 'Bajar Propuesta 1' }));
      userEvent.click(screen.getByRole('button', { name: 'Reenviar mi ranking' }));
      expect(await screen.findByText('Recibimos tu ranking.')).toBeInTheDocument();
      expect(submitRanking).toHaveBeenCalledWith('e-1', 'u-1', 'a1', rankingOf('f2', 'f1', 'f3'));
      expect(screen.getByText('Puedes modificarlo hasta el cierre de la votación.')).toBeInTheDocument();
      expect(screen.getByRole('button', { name: 'Reenviar mi ranking' })).toBeDisabled();
      expect(localStorage.getItem(SUBMITTED_KEY)).toBe('["f2","f1","f3"]');
    });

    it('el aviso de recibido se cierra solo', async () => {
      renderPage(signedIn());
      await ready();
      userEvent.click(screen.getByRole('button', { name: 'Enviar mi ranking' }));
      await screen.findByText('Recibimos tu ranking.');
      act(() => {
        jest.advanceTimersByTime(5000);
      });
      expect(screen.queryByText('Recibimos tu ranking.')).toBeNull();
    });

    it('TS-34: volver con cambios sin reenviar (D-1)', async () => {
      getAssignment.mockResolvedValue({ ...A, is_completed: true });
      localStorage.setItem(SUBMITTED_KEY, '["f1","f2","f3"]');
      getDraft.mockResolvedValue(draftOf('f2', 'f1', 'f3'));
      renderPage(signedIn());
      await ready();
      expect(titles()).toEqual(['Propuesta 2', 'Propuesta 1', 'Propuesta 3']);
      expect(screen.getByRole('button', { name: 'Reenviar mi ranking' })).toBeEnabled();
    });

    it('TS-35: sin referencia local el borrador es la referencia (D-1)', async () => {
      getAssignment.mockResolvedValue({ ...A, is_completed: true });
      getDraft.mockResolvedValue(draftOf('f2', 'f1', 'f3'));
      renderPage(signedIn());
      await ready();
      expect(titles()).toEqual(['Propuesta 2', 'Propuesta 1', 'Propuesta 3']);
      expect(screen.getByRole('button', { name: 'Reenviar mi ranking' })).toBeDisabled();
    });

    it('TS-36: falla el envío', async () => {
      submitRanking.mockRejectedValue(new ApiError({ status: 500, body: { error: 'Failed to save votes' } }));
      renderPage(signedIn());
      await ready();
      userEvent.click(screen.getByRole('button', { name: 'Bajar Propuesta 1' }));
      userEvent.click(screen.getByRole('button', { name: 'Enviar mi ranking' }));
      expect(await screen.findByRole('alert')).toHaveTextContent('No pudimos enviar tu ranking. Intenta de nuevo.');
      expect(titles()).toEqual(['Propuesta 2', 'Propuesta 1', 'Propuesta 3']);
      expect(screen.getByRole('button', { name: 'Enviar mi ranking' })).toBeEnabled();
      expect(localStorage.getItem(SUBMITTED_KEY)).toBeNull();
    });

    it('TS-37: error de red en el envío', async () => {
      submitRanking.mockRejectedValue(new TypeError('Failed to fetch'));
      renderPage(signedIn());
      await ready();
      userEvent.click(screen.getByRole('button', { name: 'Enviar mi ranking' }));
      expect(await screen.findByRole('alert')).toHaveTextContent(/conexión|red|Internet/i);
      expect(titles()).toEqual(['Propuesta 1', 'Propuesta 2', 'Propuesta 3']);
    });

    it('TS-38: la votación cerró mientras tanto (D-3)', async () => {
      submitRanking.mockRejectedValue(
        new ApiError({ status: 400, body: { error: 'Voting is not open', current_stage: 'results' } })
      );
      renderPage(signedIn());
      await ready();
      const before = getEvent.mock.calls.length;
      userEvent.click(screen.getByRole('button', { name: 'Enviar mi ranking' }));
      expect(await screen.findByRole('alert')).toHaveTextContent(
        'La votación ya cerró. No se puede modificar el ranking.'
      );
      await waitFor(() => expect(getEvent.mock.calls.length).toBe(before + 1));
    });

    it('TS-39: resultados, solo lectura si votó', async () => {
      getEvent.mockResolvedValue(resultsEv);
      getAssignment.mockResolvedValue({ ...A, is_completed: true });
      localStorage.setItem(SUBMITTED_KEY, '["f2","f3","f1"]');
      renderPage(signedIn());
      const heading = await screen.findByRole('heading', { level: 3, name: 'Tu ranking' });
      expect(titles()).toEqual(['Propuesta 2', 'Propuesta 3', 'Propuesta 1']);
      expect(screen.queryByRole('button', { name: /^(Subir|Bajar)/ })).toBeNull();
      expect(screen.queryByRole('button', { name: /ranking$/ })).toBeNull();
      const ranking = await screen.findByRole('list', { name: 'Ranking final' });
      expect(heading.compareDocumentPosition(ranking) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
      expect(saveDraft).not.toHaveBeenCalled();
    });

    it('TS-40: resultados sin voto', async () => {
      getEvent.mockResolvedValue(resultsEv);
      getAssignment.mockResolvedValue({ ...A, is_completed: false });
      const first = renderPage(signedIn());
      await screen.findByRole('list', { name: 'Ranking final' });
      expect(screen.queryByRole('heading', { name: 'Tu ranking' })).toBeNull();
      first.unmount();

      getAssignment.mockResolvedValue(null);
      renderPage(signedIn());
      await screen.findByRole('list', { name: 'Ranking final' });
      expect(screen.queryByRole('heading', { name: 'Tu ranking' })).toBeNull();
    });

    it('TS-41: resultados con falla en la asignación no bloquea', async () => {
      getEvent.mockResolvedValue(resultsEv);
      getAssignment.mockRejectedValue(new TypeError('Failed to fetch'));
      renderPage(signedIn());
      await screen.findByRole('list', { name: 'Ranking final' });
      expect(screen.queryByRole('heading', { name: 'Tu ranking' })).toBeNull();
      expect(screen.queryByRole('alert')).toBeNull();
    });

    it('TS-42: visitante o no inscrito no piden la asignación', async () => {
      getEvent.mockResolvedValue(resultsEv);
      const first = renderPage(guest);
      await screen.findByRole('list', { name: 'Ranking final' });
      first.unmount();
      getEvent.mockResolvedValue({ ...resultsEv, participant_ids: ['u-2'] });
      renderPage(signedIn());
      await screen.findByRole('list', { name: 'Ranking final' });
      expect(getAssignment).not.toHaveBeenCalled();
    });

    it('TS-43: explicación del mecanismo real', async () => {
      renderPage(signedIn());
      await ready();
      const aside = screen.getByRole('complementary');
      expect(within(aside).getByText('¿Cómo cuenta tu voto?')).toBeInTheDocument();
      expect(within(aside).getByText(/si coinciden, tu propuesta gana puestos en el ranking final; si se alejan mucho, los pierde, y en el medio queda donde está/i)).toBeInTheDocument();
      expect(aside.textContent).not.toMatch(/pese más|pesa más|más influye/);
    });

    it('TS-44: sin asignación no hay lista ni borrador', async () => {
      getAssignment.mockResolvedValue(null);
      renderPage(signedIn());
      expect(await screen.findByRole('heading', { level: 2, name: 'No participas en esta votación' })).toBeInTheDocument();
      expect(screen.queryByRole('list', { name: 'Tu ranking de propuestas' })).toBeNull();
      expect(getDraft).not.toHaveBeenCalled();
    });

    it('TS-18: Ver archivo abre la pestaña y, si falla, avisa sin tocar el orden', async () => {
      const tab = {} as Window;
      (window.open as jest.Mock).mockReturnValue(tab);
      openAttachment.mockRejectedValue(new ApiError({ status: 403, body: { error: 'Forbidden', code: 'FORBIDDEN' } }));
      renderPage(signedIn());
      await ready();
      userEvent.click(screen.getByRole('button', { name: 'Ver archivo de Propuesta 2' }));
      expect(window.open).toHaveBeenCalledWith('', '_blank');
      expect(openAttachment).toHaveBeenCalledWith('f2', 2, 'image/png', tab);
      expect(await screen.findByRole('alert')).toHaveTextContent('No pudimos abrir el archivo. Intenta de nuevo.');
      expect(titles()).toEqual(['Propuesta 1', 'Propuesta 2', 'Propuesta 3']);
      expect(saveDraft).not.toHaveBeenCalled();
    });

    describe('conflicto de interés (VOT-18)', () => {
      const withConflicts = (declared: number, limit: number) => ({ ...A, conflicts_declared: declared, conflict_limit: limit });

      it('[VOT-18][VOT-15] each proposal offers to declare a conflict; the dialog asks the reason, says how many are left and replaces it', async () => {
        getAssignment.mockResolvedValue(withConflicts(0, 2));
        const replacedAssignment = {
          ...withConflicts(1, 2),
          attachments: [A.attachments[0], { ...A.attachments[1], id: 'f9' }, A.attachments[2]],
        };
        declareConflict.mockResolvedValue({ assignment: replacedAssignment, replaced: true, conflicts_declared: 1, conflict_limit: 2 });
        renderPage(signedIn());
        await ready();

        userEvent.click(screen.getByRole('button', { name: 'Declarar un conflicto de interés con Propuesta 2' }));
        const dialog = await screen.findByRole('dialog', { name: 'Conflicto de interés con Propuesta 2' });
        expect(within(dialog).getByText(/la reemplazamos por otra en tu asignación. No se puede deshacer./)).toBeInTheDocument();
        expect(within(dialog).getByText('Te quedan 2 conflictos por declarar en este evento, contando este.')).toBeInTheDocument();
        const confirm = within(dialog).getByRole('button', { name: 'Declarar conflicto' });
        expect(confirm).toBeDisabled();

        getAssignment.mockResolvedValue(replacedAssignment);
        userEvent.click(within(dialog).getByRole('radio', { name: /Personal/ }));
        userEvent.click(confirm);

        await waitFor(() => expect(declareConflict).toHaveBeenCalledWith('e-1', 'u-1', 'f2', 'personal'));
        expect(await screen.findByText('Listo: la Propuesta 2 ahora es otra propuesta.')).toBeInTheDocument();
        expect(screen.queryByRole('dialog')).toBeNull();
        await waitFor(() => expect(getAssignment).toHaveBeenCalledTimes(2));
      });

      it('[VOT-18] without a replacement the page says how many proposals are left to rank', async () => {
        getAssignment.mockResolvedValue(withConflicts(0, 1));
        const smaller = { ...withConflicts(1, 1), attachments: [A.attachments[0], A.attachments[2]] };
        declareConflict.mockResolvedValue({ assignment: smaller, replaced: false, conflicts_declared: 1, conflict_limit: 1 });
        renderPage(signedIn());
        await ready();

        userEvent.click(screen.getByRole('button', { name: 'Declarar un conflicto de interés con Propuesta 2' }));
        const dialog = await screen.findByRole('dialog');
        getAssignment.mockResolvedValue(smaller);
        userEvent.click(within(dialog).getByRole('radio', { name: /Institucional/ }));
        userEvent.click(within(dialog).getByRole('button', { name: 'Declarar conflicto' }));

        expect(
          await screen.findByText('No había otra propuesta para reemplazarla: ahora ordenas 2 propuestas.')
        ).toBeInTheDocument();
        expect(declareConflict).toHaveBeenCalledWith('e-1', 'u-1', 'f2', 'institutional');
      });

      it('[VOT-18][VOT-E23] with no conflicts left the action is no longer offered and the page says so', async () => {
        getAssignment.mockResolvedValue(withConflicts(1, 1));
        renderPage(signedIn());
        await ready();
        expect(screen.queryByRole('button', { name: /Declarar un conflicto de interés/ })).toBeNull();
        expect(screen.getByText('Ya declaraste todos los conflictos que permite este evento.')).toBeInTheDocument();
      });

      it('[VOT-18][VOT-E24] once the ranking is sent the action is not offered', async () => {
        getAssignment.mockResolvedValue({ ...withConflicts(0, 1), is_completed: true, completed_at: '2026-10-05T09:00:00Z' });
        renderPage(signedIn());
        await ready();
        expect(screen.queryByRole('button', { name: /Declarar un conflicto de interés/ })).toBeNull();
      });

      it('[VOT-E26][VOT-E24][VOT-E22] the refusals show their message in the dialog', async () => {
        getAssignment.mockResolvedValue(withConflicts(0, 1));
        declareConflict.mockRejectedValueOnce(
          new ApiError({ status: 409, body: { error: 'x', code: 'CONFLICT_NOT_ALLOWED' } })
        );
        renderPage(signedIn());
        await ready();
        userEvent.click(screen.getByRole('button', { name: 'Declarar un conflicto de interés con Propuesta 1' }));
        let dialog = await screen.findByRole('dialog');
        userEvent.click(within(dialog).getByRole('radio', { name: /Personal/ }));
        userEvent.click(within(dialog).getByRole('button', { name: 'Declarar conflicto' }));
        expect(
          await within(dialog).findByText('No se puede declarar este conflicto: no hay otra propuesta para reemplazarla.')
        ).toBeInTheDocument();

        declareConflict.mockRejectedValueOnce(
          new ApiError({ status: 409, body: { error: 'x', code: 'RANKING_ALREADY_SUBMITTED' } })
        );
        dialog = screen.getByRole('dialog');
        userEvent.click(within(dialog).getByRole('button', { name: 'Declarar conflicto' }));
        expect(
          await within(dialog).findByText('Ya enviaste tu ranking: no se pueden declarar conflictos.')
        ).toBeInTheDocument();

        declareConflict.mockRejectedValueOnce(
          new ApiError({ status: 400, body: { error: 'x', code: 'INVALID_EVENT_STAGE', current_stage: 'results' } })
        );
        dialog = screen.getByRole('dialog');
        userEvent.click(within(dialog).getByRole('button', { name: 'Declarar conflicto' }));
        expect(
          await within(dialog).findByText('La votación ya cerró. No se pueden declarar conflictos.')
        ).toBeInTheDocument();
      });
    });
  });

  describe('Resultados y cancelado', () => {
    beforeEach(() => {
      getEvent.mockResolvedValue(resultsEv);
    });

    it('TS-67: resultados públicos', async () => {
      renderPage(guest);
      expect(await screen.findByRole('heading', { level: 2, name: 'Ranking final' })).toBeInTheDocument();
      expect(screen.getAllByRole('heading', { level: 2, name: 'Ranking final' })).toHaveLength(1);
      expect(screen.queryByRole('heading', { level: 2, name: 'Así votó la comunidad' })).toBeNull();
      expect(screen.getByText('Finalizado · resultados publicados')).toBeInTheDocument();
      expect(await screen.findByText('5 participantes · 12 evaluaciones')).toBeInTheDocument();
      expect(screen.getAllByText('5 participantes · 12 evaluaciones')).toHaveLength(1);
      expect(screen.getByText(/Finalizó el 4 oct 2026/)).toBeInTheDocument();
      expect(screen.queryByRole('region', { name: 'Resumen' })).toBeNull();
      const ranking = screen.getByRole('list', { name: 'Ranking final' });
      expect(within(ranking).getAllByRole('listitem')).toHaveLength(5);
      expect(within(ranking).getByText('4,0 pts')).toBeInTheDocument();
      expect(screen.queryByText(/El puntaje combina los rankings/)).toBeNull();
      expect(screen.queryByText('Tú')).toBeNull();
      expect(screen.queryByText('Después')).toBeNull();
      const openEventsCard = screen
        .getByText('Hay 3 eventos con inscripción abierta.')
        .closest<HTMLElement>('.edp-open-events')!;
      expect(openEventsCard).toBeInTheDocument();
      expect(within(openEventsCard).getByRole('link', { name: 'Ver eventos abiertos' })).toHaveAttribute('href', '/events');
      expect(screen.queryByText('¿Te gustó?')).toBeNull();
      expect(screen.queryByRole('link', { name: 'Crear cuenta' })).toBeNull();
      expect(listEvents).toHaveBeenCalledWith({ stage: 'participation', limit: 1 });
    });

    it('TS-68: con sesión se resalta la fila propia', async () => {
      renderPage(signedIn());
      const ranking = await screen.findByRole('list', { name: 'Ranking final' });
      const row = within(ranking).getByText('Ana Pérez').closest('li')!;
      expect(row).toHaveClass('vt-event-results__item--you');
      expect(within(row).getByText('Tú')).toBeInTheDocument();
      expect(await screen.findByRole('link', { name: 'Ver eventos abiertos' })).toBeInTheDocument();
      expect(screen.queryByRole('link', { name: 'Crear cuenta' })).toBeNull();
    });

    it('mantiene el conteo completo de eventos cuando supera un dígito', async () => {
      listEvents.mockResolvedValue({
        items: [],
        pagination: { page: 1, limit: 1, total: 27, totalPages: 27 },
        stageCounts: { participation: 27, voting: 4, results: 2 },
      });
      renderPage(guest);
      expect(await screen.findByText('Hay 27 eventos con inscripción abierta.')).toBeInTheDocument();
      expect(screen.getByRole('link', { name: 'Ver eventos abiertos' })).toHaveAttribute('href', '/events');
      expect(listEvents).toHaveBeenCalledWith({ stage: 'participation', limit: 1 });
    });

    it('TS-69: sin eventos abiertos o con falla no hay banner', async () => {
      listEvents.mockResolvedValue({
        items: [],
        pagination: { page: 1, limit: 1, total: 0, totalPages: 0 },
        stageCounts: { participation: 0, voting: 0, results: 2 },
      });
      const first = renderPage(guest);
      await screen.findByRole('list', { name: 'Ranking final' });
      await waitFor(() => expect(listEvents).toHaveBeenCalled());
      expect(screen.queryByRole('link', { name: 'Ver eventos abiertos' })).toBeNull();
      first.unmount();

      listEvents.mockRejectedValue(new TypeError('Failed to fetch'));
      renderPage(guest);
      await screen.findByRole('list', { name: 'Ranking final' });
      expect(screen.queryByRole('link', { name: 'Ver eventos abiertos' })).toBeNull();
      expect(screen.queryByRole('alert')).toBeNull();
    });

    it('TS-70: resultados sin ranking', async () => {
      getResults.mockRejectedValue(
        new ApiError({ status: 404, body: { error: 'RESULTS_NOT_CALCULATED', message: 'x' } })
      );
      renderPage(guest);
      expect(await screen.findByText('Los resultados todavía no están disponibles.')).toBeInTheDocument();
      expect(screen.queryByRole('heading', { level: 2, name: 'Así votó la comunidad' })).toBeNull();
      expect(screen.queryByRole('heading', { level: 2, name: 'Ranking final' })).toBeNull();
      expect(screen.queryByRole('list', { name: 'Ranking final' })).toBeNull();
      expect(screen.queryByText(/evaluaciones/)).toBeNull();
    });

    it('TS-71: cancelado', async () => {
      getEvent.mockResolvedValue({ ...ev, is_cancelled: true });
      const first = renderPage(signedIn());
      expect(await screen.findByRole('heading', { level: 2, name: 'Este evento fue cancelado' })).toBeInTheDocument();
      expect(screen.getByText('Cancelado')).toBeInTheDocument();
      const card = screen.getByRole('heading', { level: 2, name: 'Este evento fue cancelado' }).closest('section')!;
      expect(within(card).queryAllByRole('button')).toHaveLength(0);
      expect(screen.queryByText('Después')).toBeNull();
      first.unmount();

      getEvent.mockResolvedValue({ ...ev, stage: 'voting', is_cancelled: true });
      renderPage(signedIn());
      expect(await screen.findByRole('heading', { level: 2, name: 'Este evento fue cancelado' })).toBeInTheDocument();
    });
  });
  describe('private events', () => {
    const privateEv: Event = { ...ev, visibility: 'private' };
    const renderAt = (route: string, auth: Record<string, unknown> = guest) =>
      renderWithProviders(
        <Routes>
          <Route path="/events/:eventId" element={<EventDetailPage />} />
          <Route path="/events/:eventId/manage" element={<p>gestion</p>} />
          <Route path="/login" element={<p>login</p>} />
          <Route path="/events" element={<p>lista</p>} />
        </Routes>,
        { route, auth }
      );
    const notFound = (code = 'EVENT_NOT_FOUND') => new ApiError({ status: 404, body: { error: 'x', code } });
    const STORED = 'openparallax.invitation.e-1';

    beforeEach(() => sessionStorage.clear());

    it('[EXP-09] the page of a private event marks it «Privado» and hides «Compartir» from whoever is not its author or an admin', async () => {
      getEvent.mockResolvedValue(privateEv);
      renderAt('/events/e-1#invite=Ab_9-x');
      await loaded();
      const hero = document.querySelector('header.ev-hero') as HTMLElement;
      expect(within(hero).getByText('Privado')).toBeInTheDocument();
      expect(screen.queryByRole('button', { name: 'Compartir' })).toBeNull();
    });

    it('[EXP-09] a public event is not marked «Privado» and keeps «Compartir»', async () => {
      renderPage();
      await loaded();
      expect(screen.queryByText('Privado')).toBeNull();
      expect(screen.getByRole('button', { name: 'Compartir' })).toBeInTheDocument();
    });

    it('[EXP-09] an admin shares the invitation link of a private event', async () => {
      getEvent.mockResolvedValue({ ...privateEv, invitation_code: 'Ab_9-x' });
      renderAt('/events/e-1', { ...signedIn(), user: { ...sampleUser, role: 'admin' } });
      await loaded();
      userEvent.click(screen.getByRole('button', { name: 'Compartir' }));
      const share = await screen.findByRole('dialog', { name: 'Concurso de afiches' });
      expect(within(share).getByLabelText('Enlace de invitación')).toHaveValue(
        `${window.location.origin}/events/e-1#invite=Ab_9-x`
      );
      expect(
        within(share).getByText('Es el enlace de invitación: quien lo abra verá el evento aunque no esté en la lista de invitados.')
      ).toBeInTheDocument();
    });

    it('[EXP-09] the page opened through the invitation link asks the event and its results with the code', async () => {
      getEvent.mockResolvedValue({ ...resultsEv, visibility: 'private' });
      renderAt('/events/e-1#invite=Ab_9-x');
      await loaded();
      expect(getEvent).toHaveBeenCalledWith('e-1', 'Ab_9-x');
      await waitFor(() => expect(getResults).toHaveBeenCalledWith('e-1', 'Ab_9-x'));
    });

    it('[EXP-09] without an invitation link the event is asked without a code', async () => {
      renderPage();
      await loaded();
      expect(getEvent).toHaveBeenCalledWith('e-1', null);
    });

    it('[EXP-10] without a session, the not-found page of an event offers «Iniciar sesión», back to the event with its invitation kept in the tab, never in the query', async () => {
      getEvent.mockRejectedValue(notFound());
      renderAt('/events/e-1#invite=Ab_9-x');
      expect(await screen.findByRole('heading', { level: 1, name: 'No encontramos esta página' })).toBeInTheDocument();
      expect(
        screen.getByText('Puede que el enlace esté mal escrito, que el evento ya no esté disponible o que sea privado. Si te invitaron, inicia sesión para verlo.')
      ).toBeInTheDocument();
      expect(screen.getByRole('button', { name: 'Ir a Eventos' })).toBeInTheDocument();
      userEvent.click(screen.getByRole('button', { name: 'Iniciar sesión' }));
      expect(screen.getByTestId('location')).toHaveTextContent(/^\/login\?next=%2Fevents%2Fe-1$/);
      expect(sessionStorage.getItem(STORED)).toBe('Ab_9-x');
    });

    it('[EXP-10] without a session and without an invitation, «Iniciar sesión» comes back to the common link', async () => {
      getEvent.mockRejectedValue(notFound());
      renderAt('/events/e-1');
      await screen.findByRole('heading', { level: 1, name: 'No encontramos esta página' });
      userEvent.click(screen.getByRole('button', { name: 'Iniciar sesión' }));
      expect(screen.getByTestId('location')).toHaveTextContent(/^\/login\?next=%2Fevents%2Fe-1$/);
      expect(sessionStorage.getItem(STORED)).toBeNull();
    });

    it('[EXP-10] with a session, the not-found page stays as it was', async () => {
      getEvent.mockRejectedValue(notFound());
      renderAt('/events/e-1#invite=Ab_9-x', signedIn());
      await screen.findByRole('heading', { level: 1, name: 'No encontramos esta página' });
      expect(screen.queryByRole('button', { name: 'Iniciar sesión' })).toBeNull();
      expect(screen.getByText('Puede que el enlace esté mal escrito o que el evento ya no esté disponible.')).toBeInTheDocument();
    });

    it('[INS-02] without a session, registering goes to sign in with the common link as next and the code kept in the tab', async () => {
      getEvent.mockResolvedValue(privateEv);
      renderAt('/events/e-1#invite=Ab_9-x');
      await loaded();
      userEvent.click(screen.getByRole('button', { name: 'Inscribirme al evento' }));
      expect(screen.getByTestId('location')).toHaveTextContent(/^\/login\?next=%2Fevents%2Fe-1$/);
      expect(sessionStorage.getItem(STORED)).toBe('Ab_9-x');
      expect(register).not.toHaveBeenCalled();
    });

    it('[INS-02][EXP-10] back from signing in, the page without fragment sends the code kept for the event', async () => {
      sessionStorage.setItem(STORED, 'Ab_9-x');
      sessionStorage.setItem('openparallax.invitation.e-2', 'Otro_1');
      getEvent.mockResolvedValueOnce(privateEv).mockResolvedValueOnce({ ...privateEv, participant_ids: [...(ev.participant_ids ?? []), 'u-1'] });
      register.mockResolvedValue(undefined);
      renderAt('/events/e-1', signedIn());
      await loaded();
      expect(getEvent).toHaveBeenCalledWith('e-1', 'Ab_9-x');
      userEvent.click(screen.getByRole('button', { name: 'Inscribirme al evento' }));
      await waitFor(() => expect(register).toHaveBeenCalledWith('e-1', 'Ab_9-x'));
    });

    it('[INS-02] a link opened with its fragment replaces the code kept for the event', async () => {
      sessionStorage.setItem(STORED, 'Viejo_1');
      getEvent.mockResolvedValue(privateEv);
      renderAt('/events/e-1#invite=Nuevo_1');
      await loaded();
      expect(getEvent).toHaveBeenCalledWith('e-1', 'Nuevo_1');
      await waitFor(() => expect(sessionStorage.getItem(STORED)).toBe('Nuevo_1'));
    });

    it('[INS-02] registering through the invitation link sends its code', async () => {
      getEvent.mockResolvedValueOnce(privateEv).mockResolvedValueOnce({ ...privateEv, participant_ids: [...(ev.participant_ids ?? []), 'u-1'] });
      register.mockResolvedValue(undefined);
      renderAt('/events/e-1#invite=Ab_9-x', signedIn());
      await loaded();
      userEvent.click(screen.getByRole('button', { name: 'Inscribirme al evento' }));
      await waitFor(() => expect(register).toHaveBeenCalledWith('e-1', 'Ab_9-x'));
      expect(await screen.findByRole('heading', { level: 2, name: 'Sube tu propuesta' })).toBeInTheDocument();
    });

    it('[INS-02] an account without invitation reads why it cannot register (NOT_INVITED)', async () => {
      getEvent.mockResolvedValue(privateEv);
      register.mockRejectedValue(new ApiError({ status: 403, body: { error: 'x', code: 'NOT_INVITED' } }));
      renderAt('/events/e-1', { ...signedIn(), user: { ...sampleUser, role: 'admin' } });
      await loaded();
      userEvent.click(screen.getByRole('button', { name: 'Inscribirme al evento' }));
      expect(
        await screen.findByText(
          'Tu cuenta no está invitada a este evento privado: para inscribirte necesitas el enlace de invitación o que tu email esté en la lista de invitados.'
        )
      ).toBeInTheDocument();
    });

    it('[INS-02] when the link was regenerated meanwhile, registering shows that the event is not found', async () => {
      getEvent.mockResolvedValue(privateEv);
      register.mockRejectedValue(notFound());
      renderAt('/events/e-1#invite=old', signedIn());
      await loaded();
      userEvent.click(screen.getByRole('button', { name: 'Inscribirme al evento' }));
      expect(await screen.findByRole('heading', { level: 1, name: 'No encontramos esta página' })).toBeInTheDocument();
    });
  });
});
