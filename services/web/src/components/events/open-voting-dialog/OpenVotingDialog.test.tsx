import { fireEvent, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import OpenVotingDialog from './OpenVotingDialog';
import { renderWithProviders } from '../../../test-utils/renderWithProviders';
import { ApiError } from '../../../config/api';
import type { VotingConfigPreview } from '../../../domain';
import { DistributedVotingService, EventService } from '../../../services/api';

jest.mock('../../../services/api');

const getVotingConfigPreview = DistributedVotingService.getVotingConfigPreview as jest.Mock;
const updateEventStage = EventService.updateEventStage as jest.Mock;

const preview: VotingConfigPreview = {
  participants_count: 4,
  participants_with_proposal: 3,
  can_open_voting: true,
  min_m: 2,
  max_m: 2,
  recommended_m: 2,
  max_adjustment_magnitude: 1,
  recommended_adjustment_by_m: { '2': 1 },
  quality_levels: ['flexible', 'balanced', 'strict'],
  defaults: {
    quality_level: 'balanced',
    adjustment_magnitude: 1,
    non_evaluator_sanction: 'exclusion',
    non_evaluator_penalty: 10,
  },
};

/** Six proposals: m from 3 to 5, recommended 5. */
const six: VotingConfigPreview = {
  ...preview,
  participants_count: 6,
  participants_with_proposal: 6,
  min_m: 3,
  max_m: 5,
  recommended_m: 5,
  recommended_adjustment_by_m: { '3': 1, '4': 1, '5': 1 },
};

/** A hundred proposals: the recommended n changes with m and the cap is 10. */
const hundred: VotingConfigPreview = {
  ...preview,
  participants_count: 100,
  participants_with_proposal: 100,
  min_m: 3,
  max_m: 99,
  recommended_m: 8,
  max_adjustment_magnitude: 10,
  recommended_adjustment_by_m: { '3': 10, '4': 10, '5': 10, '6': 10, '7': 9, '8': 9, '9': 8 },
  defaults: { ...preview.defaults, adjustment_magnitude: 9, non_evaluator_penalty: 18 },
};

const setup = (open = true) => {
  const onClose = jest.fn();
  const onDone = jest.fn();
  const view = renderWithProviders(
    <OpenVotingDialog open={open} eventId="e-1" today="2026-10-05" onClose={onClose} onDone={onDone} />
  );
  return { onClose, onDone, ...view };
};

const confirmButton = () => screen.getByRole('button', { name: 'Abrir votación y asignar' });
/** StatTile con su etiqueta y valor (texto completo de la tarjeta). */
const tile = (label: string, value: number) =>
  screen.getByText(
    (_, el) => Boolean(el?.classList.contains('ui-stat-tile')) && el?.textContent === `${label}${value}`
  );
const perReviewer = () => screen.getByRole('spinbutton', { name: 'Propuestas por evaluador' });
const openAdvanced = () => userEvent.click(screen.getByText('Ajustes avanzados de calidad'));
const clickTimes = (name: string, times: number) => {
  for (let i = 0; i < times; i += 1) userEvent.click(screen.getByRole('button', { name }));
};

beforeEach(() => {
  jest.clearAllMocks();
  getVotingConfigPreview.mockResolvedValue(preview);
});

describe('OpenVotingDialog', () => {
  it('TS-34: mientras carga el preview muestra el estado y no deja confirmar', () => {
    getVotingConfigPreview.mockReturnValue(new Promise(() => undefined));
    setup();
    expect(getVotingConfigPreview).toHaveBeenCalledWith('e-1');
    expect(screen.getByRole('dialog', { name: 'Abrir votación' })).toBeInTheDocument();
    expect(screen.getByText('Participación → Votación')).toBeInTheDocument();
    expect(screen.getByRole('status')).toHaveTextContent('Calculando el reparto…');
    expect(confirmButton()).toBeDisabled();
  });

  it('TS-35: resumen, campos y avanzados cerrados', async () => {
    setup();
    expect(await screen.findByText('Propuestas')).toBeInTheDocument();
    expect(
      screen.getByText(
        'Se cierra la inscripción y el sistema reparte las propuestas entre los participantes que subieron la suya. Nadie evalúa su propio archivo.'
      )
    ).toBeInTheDocument();
    expect(tile('Propuestas', 3)).toBeInTheDocument();
    expect(tile('Evaluadores', 3)).toBeInTheDocument();
    expect(within(screen.getByRole('status')).getByText('Evaluaciones por archivo')).toBeInTheDocument();
    expect(tile('Evaluaciones por archivo', 2)).toBeInTheDocument();
    expect(
      screen.getByText('1 inscrito no subió su propuesta: no va a evaluar ni ser evaluado.')
    ).toBeInTheDocument();
    expect(screen.getByText('Cierre de la votación')).toBeInTheDocument();
    expect(screen.getByText('lun, 12 oct 2026')).toBeInTheDocument();
    expect(perReviewer()).toHaveValue(2);
    expect(screen.getByText('Recomendado: 2 · máximo 2')).toBeInTheDocument();
    expect(screen.getByText('Ajustes avanzados de calidad')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: /Ajustes avanzados de calidad/ })).toHaveAttribute(
      'aria-expanded',
      'false'
    );
    expect(screen.queryByText('Exigencia con los evaluadores')).not.toBeInTheDocument();
    expect(screen.getByText('No se puede volver a Participación.')).toBeInTheDocument();
    expect(confirmButton()).toBeEnabled();
    expect(screen.queryByRole('alert')).not.toBeInTheDocument();
  });

  it('TS-36: sin inscritos afuera no muestra el aviso', async () => {
    getVotingConfigPreview.mockResolvedValue({ ...preview, participants_count: 3 });
    setup();
    await screen.findByText('Propuestas');
    expect(screen.queryByText(/no subió su propuesta|no subieron su propuesta/)).not.toBeInTheDocument();
  });

  it('TS-37: tope de m y recálculo anunciado en región live', async () => {
    getVotingConfigPreview.mockResolvedValue(six);
    setup();
    await screen.findByText('Propuestas');
    expect(screen.getByRole('button', { name: 'Una propuesta más por evaluador' })).toBeDisabled();
    clickTimes('Una propuesta menos por evaluador', 2);
    expect(perReviewer()).toHaveValue(3);
    expect(tile('Evaluaciones por archivo', 3)).toBeInTheDocument();
    const live = within(screen.getByText('Evaluaciones por archivo').closest('[aria-live]') as HTMLElement);
    expect(live.getByText('3')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Una propuesta menos por evaluador' })).toBeDisabled();
  });

  it('[VOT-14] avisa sin impedir abrir cuando m es menor que el recomendado', async () => {
    updateEventStage.mockResolvedValue({ stage: 'voting' });
    getVotingConfigPreview.mockResolvedValue(hundred);
    setup();
    await screen.findByText('Propuestas');
    const warning = 'Con menos de 8 propuestas por persona, el ranking final es menos preciso.';
    expect(screen.queryByText(warning)).not.toBeInTheDocument();

    clickTimes('Una propuesta menos por evaluador', 1);
    expect(perReviewer()).toHaveValue(7);
    expect(screen.getByText(warning)).toBeInTheDocument();
    expect(confirmButton()).toBeEnabled();

    clickTimes('Una propuesta más por evaluador', 2);
    expect(perReviewer()).toHaveValue(9);
    expect(screen.queryByText(warning)).not.toBeInTheDocument();

    clickTimes('Una propuesta menos por evaluador', 6);
    expect(perReviewer()).toHaveValue(3);
    expect(screen.getByText(warning)).toBeInTheDocument();
    userEvent.click(confirmButton());
    expect(updateEventStage).toHaveBeenCalledWith(
      'e-1',
      'voting',
      '2026-10-12',
      expect.objectContaining({ attachments_per_evaluator: 3 })
    );
  });

  it('[VOT-14] mientras el autor no los cambia, n sigue a la recomendada para m y la penalización a max(10, 2n)', async () => {
    updateEventStage.mockResolvedValue({ stage: 'voting' });
    getVotingConfigPreview.mockResolvedValue(hundred);
    setup();
    await screen.findByText('Propuestas');
    openAdvanced();
    userEvent.click(screen.getByRole('radio', { name: /Su propuesta baja posiciones/ }));
    const adjustment = () => screen.getByRole('spinbutton', { name: 'Peso del ajuste por calidad' });
    const places = () => screen.getByRole('spinbutton', { name: 'Posiciones que baja' });
    expect(adjustment()).toHaveValue(9);
    expect(places()).toHaveValue(18);

    clickTimes('Una propuesta menos por evaluador', 2);
    expect(perReviewer()).toHaveValue(6);
    expect(adjustment()).toHaveValue(10);
    expect(places()).toHaveValue(20);

    clickTimes('Una propuesta más por evaluador', 3);
    expect(adjustment()).toHaveValue(8);
    expect(places()).toHaveValue(16);

    // The author chooses n: it no longer follows m, and the penalty follows the chosen n.
    fireEvent.change(adjustment(), { target: { value: '4' } });
    expect(places()).toHaveValue(10);
    clickTimes('Una propuesta menos por evaluador', 1);
    expect(adjustment()).toHaveValue(4);

    // The author chooses the penalty: it no longer follows n.
    fireEvent.change(places(), { target: { value: '30' } });
    fireEvent.change(adjustment(), { target: { value: '7' } });
    expect(places()).toHaveValue(30);

    userEvent.click(confirmButton());
    expect(updateEventStage).toHaveBeenCalledWith(
      'e-1',
      'voting',
      '2026-10-12',
      expect.objectContaining({ attachments_per_evaluator: 8, adjustment_magnitude: 7, non_evaluator_penalty: 30 })
    );
  });

  it('[VOT-14] no deja elegir una magnitud del ajuste por encima de su tope', async () => {
    updateEventStage.mockResolvedValue({ stage: 'voting' });
    getVotingConfigPreview.mockResolvedValue(six);
    setup();
    await screen.findByText('Propuestas');
    openAdvanced();
    const adjustment = screen.getByRole('spinbutton', { name: 'Peso del ajuste por calidad' });
    expect(adjustment).toHaveValue(1);
    expect(adjustment).toHaveAttribute('aria-valuemax', '1');
    fireEvent.keyDown(adjustment, { key: 'ArrowUp' });
    expect(adjustment).toHaveValue(1);
    fireEvent.change(adjustment, { target: { value: '2' } });
    expect(screen.getByText('Elige un valor entre 1 y 1.')).toBeInTheDocument();

    userEvent.click(confirmButton());
    expect(updateEventStage).toHaveBeenCalledWith(
      'e-1',
      'voting',
      '2026-10-12',
      expect.objectContaining({ adjustment_magnitude: 1 })
    );
  });

  it('ya no ofrece evaluaciones mínimas: cada propuesta recibe exactamente m', async () => {
    updateEventStage.mockResolvedValue({ stage: 'voting' });
    getVotingConfigPreview.mockResolvedValue({ ...six, recommended_m: 4 });
    setup();
    await screen.findByText('Propuestas');
    openAdvanced();
    expect(screen.queryByRole('spinbutton', { name: 'Evaluaciones mínimas por archivo' })).not.toBeInTheDocument();
    clickTimes('Una propuesta menos por evaluador', 1);
    expect(tile('Evaluaciones por archivo', 3)).toBeInTheDocument();
    userEvent.click(confirmButton());
    // Se sigue enviando el mínimo recomendado, min(3, m), solo por compatibilidad con la API.
    expect(updateEventStage).toHaveBeenCalledWith(
      'e-1',
      'voting',
      '2026-10-12',
      expect.objectContaining({ attachments_per_evaluator: 3, min_evaluations_per_file: 3 })
    );
  });

  it('TS-38: menos de 3 propuestas bloquea y oculta los campos', async () => {
    getVotingConfigPreview.mockResolvedValue({
      ...preview,
      participants_count: 5,
      participants_with_proposal: 2,
      can_open_voting: false,
      max_m: 1,
      recommended_m: 1,
    });
    setup();
    expect(await screen.findByRole('alert')).toHaveTextContent(
      'Se necesitan al menos 3 participantes con propuesta para abrir la votación. Hoy hay 2.'
    );
    expect(tile('Propuestas', 2)).toBeInTheDocument();
    expect(tile('Evaluadores', 2)).toBeInTheDocument();
    expect(screen.queryByText('Evaluaciones por archivo')).not.toBeInTheDocument();
    expect(screen.queryByText('Cierre de la votación')).not.toBeInTheDocument();
    expect(screen.queryByRole('spinbutton')).not.toBeInTheDocument();
    expect(screen.queryByText('Ajustes avanzados de calidad')).not.toBeInTheDocument();
    expect(screen.queryByText('No se puede volver a Participación.')).not.toBeInTheDocument();
    expect(confirmButton()).toBeDisabled();
  });

  it('abre los ajustes hacia abajo sin cambiar el ancho de la card', async () => {
    setup();
    await screen.findByText('Propuestas');
    expect(screen.getByRole('dialog')).toHaveClass('ui-dialog__panel--lg');
    openAdvanced();
    expect(screen.getByRole('dialog')).toHaveClass('ui-dialog__panel--lg');
    expect(screen.getByRole('button', { name: /Ajustes avanzados de calidad/ })).toHaveAttribute(
      'aria-expanded',
      'true'
    );
  });

  it('la sanción por no evaluar arranca en exclusión y puede pasar a penalización', async () => {
    updateEventStage.mockResolvedValue({ stage: 'voting' });
    setup();
    await screen.findByText('Propuestas');
    openAdvanced();
    const exclusion = screen.getByRole('radio', { name: /Su propuesta queda fuera del ranking/ });
    const penalty = screen.getByRole('radio', { name: /Su propuesta baja posiciones/ });
    expect(exclusion).toBeChecked();
    expect(screen.queryByRole('spinbutton', { name: 'Posiciones que baja' })).not.toBeInTheDocument();

    userEvent.click(penalty);
    expect(penalty).toBeChecked();
    const places = screen.getByRole('spinbutton', { name: 'Posiciones que baja' });
    expect(places).toHaveValue(10);
    fireEvent.change(places, { target: { value: '15' } });
    expect(confirmButton()).toBeEnabled();

    userEvent.click(confirmButton());
    expect(updateEventStage).toHaveBeenCalledWith(
      'e-1',
      'voting',
      '2026-10-12',
      expect.objectContaining({ non_evaluator_sanction: 'penalty', non_evaluator_penalty: 15 })
    );
  });

  it('[VOT-19][VOT-14] the level is chosen among flexible, balanced and strict, with balanced recommended and chosen; no threshold can be typed', async () => {
    updateEventStage.mockResolvedValue({ stage: 'voting' });
    setup();
    await screen.findByText('Propuestas');
    openAdvanced();
    const group = screen.getByRole('radiogroup', { name: /Exigencia con los evaluadores/ });
    const options = within(group).getAllByRole('radio');
    expect(options.map((o) => o.closest('label')?.textContent)).toEqual([
      'Flexible',
      'EquilibradaRecomendada',
      'Estricta',
    ]);
    expect(within(group).getByRole('radio', { name: /Equilibrada/ })).toBeChecked();
    expect(screen.queryByText(/[Uu]mbral/)).not.toBeInTheDocument();
    expect(screen.queryByRole('spinbutton', { name: /[Uu]mbral/ })).not.toBeInTheDocument();
    expect(screen.getAllByRole('spinbutton').map((el) => el.getAttribute('id'))).toHaveLength(2);

    userEvent.click(within(group).getByRole('radio', { name: 'Estricta' }));
    expect(within(group).getByRole('radio', { name: 'Estricta' })).toBeChecked();
    userEvent.click(confirmButton());
    expect(updateEventStage).toHaveBeenCalledWith(
      'e-1',
      'voting',
      '2026-10-12',
      expect.objectContaining({ quality_level: 'strict' })
    );
    const sent = updateEventStage.mock.calls[0][3];
    expect(sent).not.toHaveProperty('quality_good_threshold');
    expect(sent).not.toHaveProperty('quality_bad_threshold');
  });

  it('[VOT-19] the "?" by the level explains what each option achieves, without the thresholds', async () => {
    setup();
    await screen.findByText('Propuestas');
    openAdvanced();
    userEvent.click(screen.getByRole('button', { name: 'Qué logra cada exigencia' }));
    const help = screen.getByText(/La exigencia define a quiénes se premia/).closest('.ui-help-tip__bubble') as HTMLElement;
    expect(help).toHaveTextContent(
      'Flexible: premia a más evaluadores y castiga solo a los que se alejan mucho del consenso.'
    );
    expect(help).toHaveTextContent('Equilibrada: la recomendada para la mayoría de los eventos.');
    expect(help).toHaveTextContent(
      'Estricta: premia solo a los que coinciden mucho con el consenso y castiga a más.'
    );
    expect(help.textContent).not.toMatch(/0[.,]\d/);
  });

  it('[VOT-20] the weight is presented as the places a reliable reviewer moves up and an unreliable one down, with its "?"', async () => {
    const { onClose } = setup();
    await screen.findByText('Propuestas');
    openAdvanced();
    const weight = screen.getByRole('spinbutton', { name: 'Peso del ajuste por calidad' });
    expect(weight).toHaveAccessibleDescription(
      'Posiciones que sube la propuesta de un evaluador confiable y que baja la de uno poco confiable.'
    );
    const icon = screen.getByRole('button', { name: 'Qué es el peso del ajuste por calidad' });
    userEvent.click(icon);
    expect(screen.getByText(/sube esta cantidad de posiciones en el ranking final/)).toBeInTheDocument();

    // Escape closes the explanation, not the dialog.
    fireEvent.keyDown(icon, { key: 'Escape' });
    expect(screen.queryByText(/sube esta cantidad de posiciones/)).not.toBeInTheDocument();
    expect(onClose).not.toHaveBeenCalled();
    expect(screen.getByRole('dialog', { name: 'Abrir votación' })).toBeInTheDocument();

    // A click outside closes it, and so does the same icon.
    userEvent.click(icon);
    fireEvent.mouseDown(screen.getByText('Ajustes avanzados de calidad'));
    expect(screen.queryByText(/sube esta cantidad de posiciones/)).not.toBeInTheDocument();
    userEvent.click(icon);
    userEvent.click(icon);
    expect(screen.queryByText(/sube esta cantidad de posiciones/)).not.toBeInTheDocument();
  });

  it('TS-40: confirma en una sola llamada con la configuración', async () => {
    let resolve: (value: unknown) => void = () => undefined;
    updateEventStage.mockReturnValue(new Promise((r) => { resolve = r; }));
    const { onDone } = setup();
    await screen.findByText('Propuestas');
    userEvent.click(confirmButton());
    expect(updateEventStage).toHaveBeenCalledTimes(1);
    expect(updateEventStage).toHaveBeenCalledWith('e-1', 'voting', '2026-10-12', {
      attachments_per_evaluator: 2,
      min_evaluations_per_file: 2,
      adjustment_magnitude: 1,
      quality_level: 'balanced',
      non_evaluator_sanction: 'exclusion',
      non_evaluator_penalty: 10,
    });
    expect(screen.getByRole('button', { name: /Abriendo votación…/ })).toBeDisabled();
    expect(screen.getByRole('button', { name: 'Cancelar' })).toBeDisabled();
    resolve({ stage: 'voting' });
    await waitFor(() => expect(onDone).toHaveBeenCalledTimes(1));
    expect(getVotingConfigPreview).toHaveBeenCalledTimes(1);
  });

  it('[VOT-E3] a refused level is explained', async () => {
    updateEventStage.mockRejectedValueOnce(
      new ApiError({ status: 400, body: { error: 'x', code: 'INVALID_THRESHOLDS' } })
    );
    setup();
    await screen.findByText('Propuestas');
    userEvent.click(confirmButton());
    expect(await screen.findByRole('alert')).toHaveTextContent('La exigencia con los evaluadores no es válida.');
  });

  it('TS-41: errores de apertura por code, con los valores conservados', async () => {
    updateEventStage
      .mockRejectedValueOnce(new ApiError({ status: 500, body: { error: 'x', code: 'VOTING_SETUP_ERROR' } }))
      .mockRejectedValueOnce(new ApiError({ status: 400, body: { error: 'x', code: 'M_EXCEEDS_EVALUABLE' } }));
    const { onDone } = setup();
    await screen.findByText('Propuestas');
    userEvent.click(confirmButton());
    expect(await screen.findByRole('alert')).toHaveTextContent(
      'No pudimos preparar la votación. Inténtalo de nuevo.'
    );
    expect(perReviewer()).toHaveValue(2);
    userEvent.click(confirmButton());
    await waitFor(() =>
      expect(screen.getByRole('alert')).toHaveTextContent(
        'La cantidad de propuestas a evaluar supera las que hay disponibles. Reduce ese número.'
      )
    );
    expect(screen.getByRole('dialog', { name: 'Abrir votación' })).toBeInTheDocument();
    expect(perReviewer()).toHaveValue(2);
    expect(confirmButton()).toBeEnabled();
    expect(onDone).not.toHaveBeenCalled();
  });

  it('TS-42: si falla el preview permite reintentar', async () => {
    getVotingConfigPreview.mockRejectedValueOnce(new TypeError('Failed to fetch'));
    setup();
    expect(await screen.findByRole('alert')).toHaveTextContent('No pudimos calcular el reparto.');
    expect(screen.getByRole('alert')).not.toHaveTextContent('Failed to fetch');
    expect(confirmButton()).toBeDisabled();
    userEvent.click(screen.getByRole('button', { name: 'Reintentar' }));
    expect(await screen.findByText('Propuestas')).toBeInTheDocument();
    expect(getVotingConfigPreview).toHaveBeenCalledTimes(2);
    expect(screen.queryByRole('alert')).not.toBeInTheDocument();
    expect(confirmButton()).toBeEnabled();
  });

  it('valida la fecha de cierre', async () => {
    setup();
    await screen.findByText('Propuestas');
    const input = screen.getByLabelText(/Cierre de la votación/, { selector: 'input' });
    fireEvent.change(input, { target: { value: '2026-10-05' } });
    expect(screen.getByText('Elige una fecha posterior a hoy.')).toBeInTheDocument();
    expect(confirmButton()).toBeDisabled();
  });

  it('TS-57: Escape cierra; con la llamada en curso no', async () => {
    updateEventStage.mockReturnValue(new Promise(() => undefined));
    const { onClose } = setup();
    await screen.findByText('Propuestas');
    fireEvent.keyDown(document, { key: 'Escape' });
    expect(onClose).toHaveBeenCalledTimes(1);
    userEvent.click(confirmButton());
    fireEvent.keyDown(document, { key: 'Escape' });
    expect(onClose).toHaveBeenCalledTimes(1);
  });

  it('cerrado no renderiza nada ni pide el preview', () => {
    setup(false);
    expect(screen.queryByRole('dialog')).not.toBeInTheDocument();
    expect(getVotingConfigPreview).not.toHaveBeenCalled();
  });
});
