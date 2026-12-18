import fs from 'fs';
import path from 'path';
import { fireEvent, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import CreateEventPage from './CreateEventPage';
import { renderWithProviders, sampleUser } from '../../test-utils/renderWithProviders';
import { ApiError } from '../../config/api';
import { EventService } from '../../services/api';

jest.mock('../../context/AuthContext');
jest.mock('../../services/api');

const createEvent = EventService.createEvent as jest.Mock;
const auth = { user: sampleUser, isAuthenticated: true, loading: false };
const apiErr = (status: number, code: string) =>
  new ApiError({ status, body: { error: 'x', code } });

const renderPage = (locale: 'es' | 'en' = 'es') =>
  renderWithProviders(<CreateEventPage />, { auth, route: '/events/create', locale });

const nameField = () => screen.getByLabelText(/^Nombre del evento/) as HTMLInputElement;
const descField = () => screen.getByLabelText(/^Descripción/) as HTMLTextAreaElement;
const organizerField = () => screen.getByLabelText(/^Organizador/) as HTMLInputElement;
const next = (name: RegExp | string) => userEvent.click(screen.getByRole('button', { name }));

const fillStep1 = (organizer = '') => {
  userEvent.type(nameField(), 'Concurso de afiches');
  userEvent.type(descField(), 'Diseña el afiche del festival');
  if (organizer) userEvent.type(organizerField(), organizer);
};

const goToStep3 = (organizer = 'Club de Diseño') => {
  fillStep1(organizer);
  next('Siguiente: Fechas y cupo →');
  userEvent.click(screen.getByRole('button', { name: 'Sumar uno al cupo' }));
  userEvent.click(screen.getByRole('button', { name: 'Sumar uno al cupo' }));
  next('Siguiente: Revisar →');
};

beforeEach(() => {
  jest.clearAllMocks();
  localStorage.removeItem('openparallax_event_draft');
});

describe('CreateEventPage — render y validación', () => {
  it('TS-22: render inicial', () => {
    renderPage();
    expect(screen.getByRole('heading', { level: 1, name: 'Crear evento' })).toBeInTheDocument();
    expect(screen.getByRole('link', { name: 'Eventos' })).toHaveAttribute('href', '/events');
    const stepsNav = screen.getByRole('navigation', { name: 'Pasos del asistente' });
    ['Identificación', 'Fechas y cupo', 'Revisar y crear'].forEach((name) =>
      expect(within(stepsNav).getByText(new RegExp(name))).toBeInTheDocument()
    );
    const current = document.querySelector('[aria-current="step"]') as HTMLElement;
    expect(current).toHaveTextContent('Identificación');
    expect(screen.getAllByText('Paso 1 de 3').length).toBeGreaterThan(0);
    expect(screen.getByRole('heading', { level: 2, name: '¿De qué se trata tu evento?' })).toBeInTheDocument();
    expect(nameField()).toBeInTheDocument();
    expect(descField()).toBeInTheDocument();
    expect(organizerField()).toBeInTheDocument();
    expect(screen.getByText('Vista previa en la lista')).toBeInTheDocument();
    expect(screen.getByText('Consejo')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Siguiente: Fechas y cupo →' })).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: '← Atrás' })).toBeNull();
    expect(screen.queryByLabelText(/fecha/i)).toBeNull();
  });

  it('TS-23: avanzar con datos inválidos muestra errores y enfoca el primero', () => {
    renderPage();
    userEvent.type(nameField(), 'ab');
    userEvent.type(descField(), 'corta');
    next('Siguiente: Fechas y cupo →');
    const nameMsg = screen.getByText('El nombre tiene que tener al menos 3 caracteres.');
    const descMsg = screen.getByText('La descripción tiene que tener al menos 10 caracteres.');
    expect(nameField()).toHaveAttribute('aria-invalid', 'true');
    expect(nameField().getAttribute('aria-describedby')).toContain(nameMsg.id);
    expect(descField()).toHaveAttribute('aria-invalid', 'true');
    expect(descField().getAttribute('aria-describedby')).toContain(descMsg.id);
    expect(nameField()).toHaveFocus();
    expect(screen.getByRole('heading', { level: 2, name: '¿De qué se trata tu evento?' })).toBeInTheDocument();
  });

  it('TS-24: el error se recalcula al corregir', () => {
    renderPage();
    userEvent.type(nameField(), 'ab');
    userEvent.type(descField(), 'corta');
    next('Siguiente: Fechas y cupo →');
    userEvent.type(nameField(), 'c');
    expect(screen.queryByText('El nombre tiene que tener al menos 3 caracteres.')).toBeNull();
    expect(screen.getByText('La descripción tiene que tener al menos 10 caracteres.')).toBeInTheDocument();
  });

  it('TS-25: organizador demasiado largo', () => {
    renderPage();
    fillStep1();
    fireEvent.change(organizerField(), { target: { value: 'a'.repeat(201) } });
    next('Siguiente: Fechas y cupo →');
    expect(screen.getByText('Puede tener hasta 200 caracteres.')).toBeInTheDocument();
    expect(organizerField()).toHaveFocus();
    expect(screen.getByRole('heading', { level: 2, name: '¿De qué se trata tu evento?' })).toBeInTheDocument();
  });
});

describe('CreateEventPage — pasos', () => {
  it('mantiene las acciones dentro de la tarjeta en los tres pasos', () => {
    renderPage();
    const mainCard = document.querySelector('.cev-main') as HTMLElement;
    const actions = document.querySelector('.cev-actions') as HTMLElement;
    expect(mainCard.contains(actions)).toBe(true);

    fillStep1();
    next('Siguiente: Fechas y cupo →');
    expect(mainCard.contains(actions)).toBe(true);

    next('Siguiente: Revisar →');
    expect(mainCard.contains(actions)).toBe(true);
  });

  it('TS-26: avanzar al paso 2', () => {
    renderPage();
    fillStep1();
    next('Siguiente: Fechas y cupo →');
    const h2 = screen.getByRole('heading', { level: 2, name: '¿Cuántas personas pueden participar?' });
    expect(h2).toHaveFocus();
    expect(screen.getByRole('status')).toHaveTextContent('Paso 2 de 3, Fechas y cupo');
    expect(screen.getByRole('spinbutton', { name: /Cupo de participantes/ })).toHaveValue(20);
    expect(screen.getByText('Entre 1 y 100')).toBeInTheDocument();
    expect(screen.getByText(/Cuando se completa el cupo/)).toBeInTheDocument();
    expect(screen.getByRole('button', { name: '← Atrás' })).toBeInTheDocument();
    expect(screen.queryByText('Consejo')).toBeNull();
  });

  it('TS-27: límites del cupo', () => {
    renderPage();
    fillStep1();
    next('Siguiente: Fechas y cupo →');
    const spin = screen.getByRole('spinbutton', { name: /Cupo de participantes/ });
    fireEvent.change(spin, { target: { value: '1' } });
    expect(screen.getByRole('button', { name: 'Restar uno al cupo' })).toBeDisabled();
    fireEvent.change(spin, { target: { value: '100' } });
    expect(screen.getByRole('button', { name: 'Sumar uno al cupo' })).toBeDisabled();
  });

  it('TS-28 [783-AC-01]: la vista previa refleja los datos', () => {
    renderPage();
    fillStep1();
    next('Siguiente: Fechas y cupo →');
    userEvent.click(screen.getByRole('button', { name: 'Sumar uno al cupo' }));
    userEvent.click(screen.getByRole('button', { name: 'Sumar uno al cupo' }));
    // [783-AC-01] the preview is the card of the events list.
    const preview = document.querySelector('.ev-event-preview') as HTMLElement;
    expect(within(preview).getByText('Ana Pérez')).toBeInTheDocument();
    expect(within(preview).getByText('/ 22', { exact: false })).toBeInTheDocument();
    expect(within(preview).getByText('Concurso de afiches')).toBeInTheDocument();
    expect(within(preview).getByText('Otra')).toBeInTheDocument();
  });

  it('TS-29: resumen', () => {
    renderPage();
    goToStep3();
    expect(screen.getByRole('heading', { level: 2, name: 'Revisa y crea tu evento' })).toBeInTheDocument();
    expect(screen.getAllByText('Concurso de afiches').length).toBeGreaterThan(0);
    expect(screen.getAllByText('Diseña el afiche del festival').length).toBeGreaterThan(0);
    expect(screen.getAllByText('Club de Diseño').length).toBeGreaterThan(0);
    expect(screen.getByText('22 participantes')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Editar identificación' })).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Editar cupo' })).toBeInTheDocument();
    expect(screen.getByText(/El evento se crea en etapa Creación: nadie más puede verlo/)).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Crear evento' })).toBeInTheDocument();
  });

  it('TS-30: organizador vacío en el resumen', () => {
    renderPage();
    goToStep3('');
    expect(screen.getByText('Ana Pérez (tu nombre)')).toBeInTheDocument();
  });
});

describe('CreateEventPage — categoría (#782)', () => {
  it('[EVE-02] the first step asks for the category among the 10, with «Otra» chosen, and the review shows it', async () => {
    createEvent.mockResolvedValue({ id: 'e-9' });
    renderPage();
    const group = screen.getByRole('group', { name: 'Categoría' });
    const chips = within(group).getAllByRole('button');
    expect(chips).toHaveLength(10);
    expect(within(group).getByRole('button', { name: 'Otra' })).toHaveAttribute('aria-pressed', 'true');
    userEvent.click(within(group).getByRole('button', { name: 'Ciencia e investigación' }));
    expect(within(group).getByRole('button', { name: 'Ciencia e investigación' })).toHaveAttribute('aria-pressed', 'true');
    expect(within(group).getByRole('button', { name: 'Otra' })).toHaveAttribute('aria-pressed', 'false');
    goToStep3();
    const summary = screen.getByText('Categoría', { selector: 'dt' }).closest('div') as HTMLElement;
    expect(within(summary).getByText('Ciencia e investigación')).toBeInTheDocument();
    // [783-AC-01] the preview card shows the chosen category too.
    expect(within(document.querySelector('.ev-event-preview') as HTMLElement).getByText('Ciencia e investigación')).toBeInTheDocument();
    next('Crear evento');
    await waitFor(() => expect(createEvent).toHaveBeenCalledWith(expect.objectContaining({ category: 'science' })));
  });
});

describe('CreateEventPage — crear', () => {
  it('TS-31: crea el evento y navega a la gestión', async () => {
    createEvent.mockResolvedValue({ id: 'e-9' });
    renderPage();
    goToStep3();
    next('Crear evento');
    await waitFor(() => expect(screen.getByTestId('location')).toHaveTextContent('/events/e-9/manage'));
    expect(createEvent).toHaveBeenCalledWith({
      name: 'Concurso de afiches',
      description: 'Diseña el afiche del festival',
      organizer: 'Club de Diseño',
      max_participants: 22,
      cover_color: 'lavender',
      category: 'other',
      visibility: 'public',
    });
    expect(JSON.parse(screen.getByTestId('location-state').textContent ?? 'null')).toEqual({
      notice: 'eventCreated',
    });
  });

  it('TS-32: cargando', () => {
    createEvent.mockReturnValue(new Promise(() => undefined));
    renderPage();
    goToStep3();
    next('Crear evento');
    const busy = screen.getByRole('button', { name: 'Creando evento…' });
    expect(busy).toBeDisabled();
    expect(screen.getByRole('button', { name: '← Atrás' })).toBeDisabled();
    expect(screen.getByRole('button', { name: 'Cancelar' })).toBeDisabled();
    userEvent.click(busy);
    expect(createEvent).toHaveBeenCalledTimes(1);
  });

  it('TS-39: nombre duplicado vuelve al paso 1', async () => {
    createEvent.mockRejectedValue(apiErr(409, 'DUPLICATE_EVENT_NAME'));
    renderPage();
    goToStep3();
    next('Crear evento');
    expect(await screen.findByText('Ya existe un evento con este nombre. Elige otro.')).toBeInTheDocument();
    expect(screen.getByRole('heading', { level: 2, name: '¿De qué se trata tu evento?' })).toBeInTheDocument();
    expect(nameField()).toHaveFocus();
    expect(descField()).toHaveValue('Diseña el afiche del festival');
    expect(organizerField()).toHaveValue('Club de Diseño');
    userEvent.type(nameField(), '2');
    expect(screen.queryByText('Ya existe un evento con este nombre. Elige otro.')).toBeNull();
  });

  it('TS-40: error de payload traducido', async () => {
    createEvent.mockRejectedValue(apiErr(400, 'INVALID_PAYLOAD'));
    renderPage();
    goToStep3();
    next('Crear evento');
    const alert = await screen.findByRole('alert');
    expect(alert).toHaveTextContent('Los datos enviados no son válidos. Revísalos e inténtalo de nuevo.');
    expect(screen.getByText('22 participantes')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Crear evento' })).toBeEnabled();
  });

  it('TS-41: sin conexión', async () => {
    createEvent.mockRejectedValue(new TypeError('Failed to fetch'));
    renderPage();
    goToStep3();
    next('Crear evento');
    expect(await screen.findByRole('alert')).toHaveTextContent(
      'No pudimos conectar con el servidor. Revisa tu conexión e inténtalo de nuevo.'
    );
  });

  it('TS-42: código no contemplado', async () => {
    createEvent.mockRejectedValue(apiErr(400, 'PAST_START_DATE'));
    renderPage();
    goToStep3();
    next('Crear evento');
    expect(await screen.findByRole('alert')).toHaveTextContent('No pudimos crear el evento. Inténtalo de nuevo.');
    expect(screen.queryByText('x')).toBeNull();
  });
});

describe('CreateEventPage — volver y cancelar', () => {
  it('TS-33: volver con "Atrás"', () => {
    renderPage();
    goToStep3();
    next('← Atrás');
    expect(screen.getByRole('spinbutton', { name: /Cupo de participantes/ })).toHaveValue(22);
    next('← Atrás');
    expect(nameField()).toHaveValue('Concurso de afiches');
    expect(descField()).toHaveValue('Diseña el afiche del festival');
    expect(organizerField()).toHaveValue('Club de Diseño');
  });

  it('TS-34: volver por el indicador', () => {
    renderPage();
    goToStep3();
    next('Identificación, completado');
    expect(nameField()).toHaveValue('Concurso de afiches');
    expect(screen.getByRole('heading', { level: 2, name: '¿De qué se trata tu evento?' })).toHaveFocus();
    expect(screen.queryByRole('button', { name: 'Revisar y crear, completado' })).toBeNull();
    expect(screen.queryByRole('button', { name: /Revisar y crear/ })).toBeNull();
  });

  it('TS-35: volver por "Editar"', () => {
    renderPage();
    goToStep3();
    next('Editar cupo');
    expect(screen.getByRole('spinbutton', { name: /Cupo de participantes/ })).toHaveValue(22);
  });

  it('TS-36: cancelar sin datos', () => {
    renderPage();
    next('Cancelar');
    expect(screen.getByTestId('location')).toHaveTextContent('/events');
    expect(screen.queryByRole('alertdialog')).toBeNull();
  });

  it('TS-37: cancelar con datos y seguir', () => {
    renderPage();
    userEvent.type(nameField(), 'Afi');
    next('Cancelar');
    const dialog = screen.getByRole('alertdialog', { name: '¿Descartar el evento?' });
    expect(dialog).toHaveTextContent('Se perderá lo que cargaste.');
    expect(screen.getByRole('button', { name: 'Seguir editando' })).toHaveFocus();
    userEvent.click(screen.getByRole('button', { name: 'Seguir editando' }));
    expect(screen.queryByRole('alertdialog')).toBeNull();
    expect(screen.getByTestId('location')).toHaveTextContent('/events/create');
    expect(nameField()).toHaveValue('Afi');
  });

  it('TS-38: cancelar con datos y descartar', () => {
    renderPage();
    userEvent.type(nameField(), 'Afi');
    next('Cancelar');
    userEvent.click(screen.getByRole('button', { name: 'Descartar' }));
    expect(screen.getByTestId('location')).toHaveTextContent(/^\/events$/);
  });
});

describe('CreateEventPage — idioma, responsive y reemplazo', () => {
  it('TS-43: inglés', () => {
    renderPage('en');
    expect(screen.getByRole('heading', { level: 1, name: 'Create event' })).toBeInTheDocument();
    expect(screen.getAllByText('Step 1 of 3').length).toBeGreaterThan(0);
    expect(screen.getByRole('button', { name: 'Next: Dates and capacity →' })).toBeInTheDocument();
  });

  it('TS-60: mobile · presencia en el DOM', () => {
    const { container } = renderPage();
    const steps = screen.getAllByText('Paso 1 de 3');
    expect(steps.length).toBe(2);
    const eyebrow = container.querySelector('.cev-eyebrow') as HTMLElement;
    expect(eyebrow).toHaveTextContent('Paso 1 de 3');
    const preview = screen.getByText('Vista previa en la lista');
    expect(
      nameField().compareDocumentPosition(preview) & Node.DOCUMENT_POSITION_FOLLOWING
    ).toBeTruthy();
  });

  it('TS-63: CSS viejo borrado y sin err.message ni console.log', () => {
    const css = fs.readFileSync(path.join(__dirname, 'CreateEventPage.css'), 'utf-8');
    const tsx = fs.readFileSync(path.join(__dirname, 'CreateEventPage.tsx'), 'utf-8');
    expect(css).not.toMatch(/\.create-event-|\.form-group|\.btn/);
    expect(tsx).not.toContain('err.message');
    expect(tsx).not.toContain('console.log');
  });
});

describe('CreateEventPage — borrador', () => {
  const DRAFT_KEY = 'openparallax_event_draft';

  beforeEach(() => {
    localStorage.removeItem(DRAFT_KEY);
  });

  afterEach(() => {
    localStorage.removeItem(DRAFT_KEY);
  });

  it('TS-64: guardar borrador persiste y confirma', () => {
    renderPage();
    expect(screen.getByRole('button', { name: 'Guardar borrador' })).toBeInTheDocument();
    userEvent.type(nameField(), 'Concurso de afiches');
    userEvent.click(screen.getByRole('button', { name: 'Guardar borrador' }));
    expect(screen.getByText(/Borrador guardado hace/)).toBeInTheDocument();
    const raw = localStorage.getItem(DRAFT_KEY);
    expect(raw).not.toBeNull();
    expect(JSON.parse(raw as string)).toMatchObject({
      step: 1,
      values: expect.objectContaining({ name: 'Concurso de afiches' }),
    });
  });

  it('TS-67: autoguardado al escribir sin tocar el botón', async () => {
    renderPage();
    expect(screen.queryByText(/Borrador guardado hace/)).toBeNull();
    userEvent.type(nameField(), 'Concurso de afiches');
    expect(await screen.findByText(/Borrador guardado hace/, undefined, { timeout: 3000 }))
      .toBeInTheDocument();
    const raw = localStorage.getItem(DRAFT_KEY);
    expect(raw).not.toBeNull();
    expect(JSON.parse(raw as string)).toMatchObject({
      values: expect.objectContaining({ name: 'Concurso de afiches' }),
    });
  });

  it('TS-65: al volver se restauran valores y paso', () => {
    localStorage.setItem(
      DRAFT_KEY,
      JSON.stringify({
        step: 2,
        values: {
          name: 'Repostería',
          description: 'Torta decorada para el concurso',
          organizer: '',
          maxParticipants: 30,
        },
      })
    );
    renderPage();
    expect(
      screen.getByRole('heading', { level: 2, name: '¿Cuántas personas pueden participar?' })
    ).toBeInTheDocument();
    expect(screen.getByRole('spinbutton', { name: /Cupo de participantes/ })).toHaveValue(30);
    next('← Atrás');
    expect(nameField()).toHaveValue('Repostería');
  });

  it('TS-66: publicar borra el borrador', async () => {
    createEvent.mockResolvedValue({ id: 'e-9' });
    renderPage();
    localStorage.setItem(DRAFT_KEY, JSON.stringify({ step: 1, values: {} }));
    goToStep3();
    next('Crear evento');
    await waitFor(() => expect(createEvent).toHaveBeenCalled());
    await waitFor(() => expect(localStorage.getItem(DRAFT_KEY)).toBeNull());
  });
});

describe('CreateEventPage — color de portada (S-021)', () => {
  const DRAFT_KEY = 'openparallax_event_draft';
  const group = () => screen.getByRole('radiogroup', { name: 'Color de portada' });
  const radio = (name: string) => within(group()).getByRole('radio', { name });

  afterEach(() => {
    localStorage.removeItem(DRAFT_KEY);
  });

  it('TS-13: el paso 1 ofrece el selector después del organizador, con Lavanda elegida', () => {
    renderPage();

    expect(radio('Lavanda')).toHaveAttribute('aria-checked', 'true');
    expect(within(group()).getAllByRole('radio')).toHaveLength(16);
    expect(screen.getByText('Es el fondo del encabezado de tu evento. Puedes cambiarlo después.')).toBeInTheDocument();
    expect(
      organizerField().compareDocumentPosition(group()) & Node.DOCUMENT_POSITION_FOLLOWING
    ).toBeTruthy();
  });

  it('TS-14: elegir un color lo muestra en el resumen y lo envía al crear', async () => {
    createEvent.mockResolvedValue({ id: 'e-9' });
    renderPage();
    fillStep1('Club de Diseño');
    userEvent.click(radio('Menta'));
    expect(radio('Menta')).toHaveAttribute('aria-checked', 'true');
    next('Siguiente: Fechas y cupo →');
    next('Siguiente: Revisar →');

    const summary = document.querySelector('.cev-summary') as HTMLElement;
    // El color va en la sección de identificación del resumen, que se edita desde su encabezado.
    const item = within(summary).getByText('Color de portada').closest('.cev-summary__item') as HTMLElement;
    expect(within(item).getByText('Menta')).toBeInTheDocument();
    const section = item.closest('.cev-summary__section') as HTMLElement;
    expect(within(section).getByRole('button', { name: 'Editar identificación' })).toBeInTheDocument();

    next('Crear evento');
    await waitFor(() => expect(createEvent).toHaveBeenCalled());
    expect(createEvent).toHaveBeenCalledWith(expect.objectContaining({ cover_color: 'mint' }));
  });

  it('TS-14: "Editar" del resumen vuelve al paso 1 con el color elegido', () => {
    renderPage();
    fillStep1();
    userEvent.click(radio('Cielo'));
    next('Siguiente: Fechas y cupo →');
    next('Siguiente: Revisar →');

    userEvent.click(screen.getByRole('button', { name: 'Editar identificación' }));

    expect(radio('Cielo')).toHaveAttribute('aria-checked', 'true');
  });

  it('TS-15: sin tocar el selector se crea con el color por defecto', async () => {
    createEvent.mockResolvedValue({ id: 'e-9' });
    renderPage();
    goToStep3();
    next('Crear evento');
    await waitFor(() => expect(createEvent).toHaveBeenCalled());
    expect(createEvent).toHaveBeenCalledWith(expect.objectContaining({ cover_color: 'lavender' }));
  });

  it('TS-16: un borrador viejo sin color se restaura con Lavanda', () => {
    localStorage.setItem(
      DRAFT_KEY,
      JSON.stringify({
        step: 1,
        values: { name: 'Repostería', description: 'Torta decorada para el concurso', organizer: '', maxParticipants: 30 },
      })
    );
    renderPage();

    expect(nameField()).toHaveValue('Repostería');
    expect(radio('Lavanda')).toHaveAttribute('aria-checked', 'true');
  });

  it('TS-16: un color inválido en el borrador cae a Lavanda', () => {
    localStorage.setItem(
      DRAFT_KEY,
      JSON.stringify({
        step: 1,
        values: { name: 'Repostería', description: 'Torta decorada', organizer: '', maxParticipants: 30, coverColor: 'red' },
      })
    );
    renderPage();

    expect(radio('Lavanda')).toHaveAttribute('aria-checked', 'true');
  });

  it('TS-16: un borrador con color lo conserva', () => {
    localStorage.setItem(
      DRAFT_KEY,
      JSON.stringify({
        step: 1,
        values: { name: 'Repostería', description: 'Torta decorada', organizer: '', maxParticipants: 30, coverColor: 'coral' },
      })
    );
    renderPage();

    expect(radio('Coral')).toHaveAttribute('aria-checked', 'true');
  });

  it('mientras se crea el evento no se puede volver a editar el color', async () => {
    createEvent.mockReturnValue(new Promise(() => undefined));
    renderPage();
    goToStep3();
    next('Crear evento');
    await waitFor(() => expect(createEvent).toHaveBeenCalled());

    userEvent.click(screen.getByRole('button', { name: 'Editar identificación' }));
    expect(screen.queryByRole('radiogroup', { name: 'Color de portada' })).toBeNull();
  });
});

describe('CreateEventPage — visibility', () => {
  const visibilityRadio = (name: string) => screen.getByRole('radio', { name }) as HTMLInputElement;

  it('[EVE-02] the first step asks whether the event is public or private, public by default, each explained', () => {
    renderPage();
    const group = screen.getByRole('group', { name: 'Visibilidad' });
    expect(within(group).getAllByRole('radio')).toHaveLength(2);
    expect(visibilityRadio('Público')).toBeChecked();
    expect(visibilityRadio('Privado')).not.toBeChecked();
    expect(visibilityRadio('Público')).toHaveAccessibleDescription(
      'Aparece en la lista de eventos y cualquier persona puede verlo.'
    );
    expect(visibilityRadio('Privado')).toHaveAccessibleDescription(
      'No aparece en la lista: solo lo ven quienes tengan el enlace de invitación o estén en la lista de invitados.'
    );
    expect(group).toHaveAccessibleDescription('No se puede cambiar después de crear el evento.');
  });

  it('[EVE-02] the review shows the visibility and a private event is created private', async () => {
    createEvent.mockResolvedValue({ id: 'e-9' });
    renderPage();
    userEvent.click(visibilityRadio('Privado'));
    goToStep3();
    const review = screen.getByText('Visibilidad', { selector: 'dt' }).parentElement as HTMLElement;
    expect(within(review).getByText('Privado')).toBeInTheDocument();
    next('Crear evento');
    await waitFor(() => expect(screen.getByTestId('location')).toHaveTextContent('/events/e-9/manage'));
    expect(createEvent).toHaveBeenCalledWith(expect.objectContaining({ visibility: 'private' }));
  });

  it('[EVE-02] the review shows «Público» for a public event', () => {
    renderPage();
    goToStep3();
    const review = screen.getByText('Visibilidad', { selector: 'dt' }).parentElement as HTMLElement;
    expect(within(review).getByText('Público')).toBeInTheDocument();
  });

  it('[EVE-02] the draft in the browser keeps the visibility', () => {
    const first = renderPage();
    userEvent.type(nameField(), 'Concurso privado');
    userEvent.click(visibilityRadio('Privado'));
    userEvent.click(screen.getByRole('button', { name: 'Guardar borrador' }));
    expect(JSON.parse(localStorage.getItem('openparallax_event_draft') ?? '{}').visibility).toBe('private');
    first.unmount();

    renderPage();
    expect(visibilityRadio('Privado')).toBeChecked();
  });

  it('[EVE-02] choosing private alone already asks before discarding', () => {
    renderPage();
    userEvent.click(visibilityRadio('Privado'));
    userEvent.click(screen.getByRole('button', { name: 'Cancelar' }));
    expect(screen.getByRole('alertdialog', { name: '¿Descartar el evento?' })).toBeInTheDocument();
  });

  it('[EVE-02] with «Privado» the preview panel is of the card, not of the list', () => {
    renderPage();
    expect(screen.getByText('Vista previa en la lista')).toBeInTheDocument();
    userEvent.click(visibilityRadio('Privado'));
    expect(screen.getByText('Vista previa de la tarjeta')).toBeInTheDocument();
    expect(screen.queryByText('Vista previa en la lista')).toBeNull();
    userEvent.click(visibilityRadio('Público'));
    expect(screen.getByText('Vista previa en la lista')).toBeInTheDocument();
  });
});
