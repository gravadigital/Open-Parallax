import { screen, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { renderWithProviders } from '../../../test-utils/renderWithProviders';
import EventResults from './EventResults';
import { DistributedVotingService } from '../../../services/api';
import { ApiError } from '../../../config/api';
import type { AttachmentResult, VotingResults } from '../../../types';

jest.mock('../../../services/api');

const getResults = DistributedVotingService.getDistributedResults as jest.Mock;
const recalculate = DistributedVotingService.recalculateDistributedResults as jest.Mock;

const r = (id: string, pid: string, name: string, file: string, score: number, rank: number): AttachmentResult => ({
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

describe('EventResults', () => {
  beforeEach(() => {
    jest.clearAllMocks();
    jest.spyOn(console, 'error').mockImplementation(() => undefined);
  });

  it('TS-46: ranking final lista, stats y onLoaded', async () => {
    getResults.mockResolvedValue(results);
    const onLoaded = jest.fn();
    renderWithProviders(<EventResults eventId="e-1" currentUserId="u-1" onLoaded={onLoaded} />);
    expect(screen.getByRole('status')).toHaveTextContent('Cargando resultados…');
    expect(await screen.findByText('Ranking final')).toBeInTheDocument();
    expect(screen.getByText('5 participantes · 12 evaluaciones')).toBeInTheDocument();
    const ranking = screen.getByRole('list', { name: 'Ranking final' });
    const items = await within(ranking).findAllByRole('listitem');
    expect(items).toHaveLength(5);
    expect(screen.queryByText(/El puntaje combina/)).not.toBeInTheDocument();
    expect(onLoaded).toHaveBeenCalledWith(results);
  });

  it('[RES-14] muestra la posición de cada propuesta en G′, la misma para las que la comparten', async () => {
    getResults.mockResolvedValue({
      ...results,
      adjusted_ranking: [
        r('a-1', 'u-1', 'Ana Pérez', 'afiche.pdf', 1, 3),
        r('a-2', 'u-2', 'Bruno Ríos', 'sol.png', 0.5, 1),
        r('a-3', 'u-3', 'Carla Méndez', 'luna.pdf', 0.5, 1),
        r('a-4', 'u-4', 'Diego Sosa', 'mar.jpg', 0, 4),
      ],
    });
    renderWithProviders(<EventResults eventId="e-1" currentUserId={null} />);
    const ranking = await screen.findByRole('list', { name: 'Ranking final' });
    const items = within(ranking).getAllByRole('listitem');
    expect(items.map((li) => li.querySelector('.vt-event-results__position')?.textContent)).toEqual(['1', '1', '3', '4']);
    expect(items.map((li) => within(li).getByText(/Ríos|Méndez|Pérez|Sosa/).textContent)).toEqual([
      'Bruno Ríos',
      'Carla Méndez',
      'Ana Pérez',
      'Diego Sosa',
    ]);
  });

  it('muestra aparte, sin posición, las propuestas sin evaluaciones', async () => {
    const none: AttachmentResult = {
      ...r('a-9', 'u-1', 'Ana Pérez', 'nube.pdf', 0, 0),
      vote_count: 0,
      average_rank: 0,
      unevaluated: true,
    };
    getResults.mockResolvedValue({
      ...results,
      adjusted_ranking: [...results.adjusted_ranking.filter((x) => x.attachment_id !== 'a-1'), none],
    });
    renderWithProviders(<EventResults eventId="e-1" currentUserId="u-1" />);
    expect(await screen.findByText('Sin evaluaciones')).toBeInTheDocument();
    expect(
      screen.getByText('Esta propuesta no recibió ninguna evaluación, así que no tiene posición en el ranking.')
    ).toBeInTheDocument();
    expect(screen.getByText('Ana Pérez · nube.pdf (Tú)')).toBeInTheDocument();
  });

  it('muestra aparte las propuestas excluidas porque su autor no evaluó', async () => {
    const out = {
      ...results.adjusted_ranking.find((x) => x.attachment_id === 'a-1')!,
      adjusted_rank: 0,
      excluded: true,
      non_evaluator: true,
    };
    getResults.mockResolvedValue({
      ...results,
      adjusted_ranking: [...results.adjusted_ranking.filter((x) => x.attachment_id !== 'a-1'), out],
    });
    renderWithProviders(<EventResults eventId="e-1" currentUserId="u-1" />);
    expect(await screen.findByText('Fuera del ranking')).toBeInTheDocument();
    expect(
      screen.getByText('Quien presentó esta propuesta no completó su evaluación, así que quedó fuera del ranking.')
    ).toBeInTheDocument();
    expect(screen.getByText(new RegExp(`· ${out.filename} \\(Tú\\)$`))).toBeInTheDocument();
  });

  it('[RES-09] a quien no ve el detalle le muestra solo las propuestas con posición y la cantidad de participantes', async () => {
    // La api no le manda las propuestas sin posición, ni G ni el total de evaluaciones (RES-05).
    getResults.mockResolvedValue({
      ...results,
      global_ranking: undefined,
      total_votes: undefined,
      adjusted_ranking: results.adjusted_ranking.filter((x) => x.attachment_id !== 'a-1' && x.attachment_id !== 'a-5'),
    });
    renderWithProviders(<EventResults eventId="e-1" currentUserId="u-7" />);
    const ranking = await screen.findByRole('list', { name: 'Ranking final' });
    expect(within(ranking).getAllByRole('listitem')).toHaveLength(3);
    expect(screen.getByText('5 participantes')).toBeInTheDocument();
    expect(screen.queryByText(/participantes · \d+ evaluaci/)).not.toBeInTheDocument();
    expect(screen.queryByText('Fuera del ranking')).not.toBeInTheDocument();
    expect(screen.queryByText('Sin evaluaciones')).not.toBeInTheDocument();
    expect(screen.queryByText('Sin posición')).not.toBeInTheDocument();
  });

  it('[RES-09] al dueño de una propuesta excluida se la muestra fuera del ranking, marcada «Tú»', async () => {
    const own: AttachmentResult = {
      ...results.adjusted_ranking.find((x) => x.attachment_id === 'a-1')!,
      adjusted_rank: 0,
      excluded: true,
      non_evaluator: true,
      adjustment_reason: 'non_evaluator',
    };
    getResults.mockResolvedValue({
      ...results,
      global_ranking: undefined,
      total_votes: undefined,
      adjusted_ranking: [
        ...results.adjusted_ranking.filter((x) => x.attachment_id !== 'a-1' && x.attachment_id !== 'a-5'),
        own,
      ],
    });
    renderWithProviders(<EventResults eventId="e-1" currentUserId="u-1" />);
    expect(await screen.findByText('Fuera del ranking')).toBeInTheDocument();
    expect(
      screen.getByText('Quien presentó esta propuesta no completó su evaluación, así que quedó fuera del ranking.')
    ).toBeInTheDocument();
    expect(screen.getByText('Ana Pérez · afiche.pdf (Tú)')).toBeInTheDocument();
    expect(within(screen.getByRole('list', { name: 'Ranking final' })).getAllByRole('listitem')).toHaveLength(3);
    expect(screen.queryByText('Sin posición')).not.toBeInTheDocument();
  });

  it('[RES-09] al autor y a los administradores les muestra aparte las sin evaluaciones y las fuera del ranking', async () => {
    const out: AttachmentResult = {
      ...results.adjusted_ranking.find((x) => x.attachment_id === 'a-1')!,
      adjusted_rank: 0,
      excluded: true,
      non_evaluator: true,
      adjustment_reason: 'non_evaluator',
    };
    const none: AttachmentResult = {
      ...r('a-9', 'u-9', 'Iván Gil', 'nube.pdf', 0, 0),
      vote_count: 0,
      average_rank: 0,
      unevaluated: true,
    };
    getResults.mockResolvedValue({
      ...results,
      adjusted_ranking: [...results.adjusted_ranking.filter((x) => x.attachment_id !== 'a-1'), none, out],
    });
    renderWithProviders(<EventResults eventId="e-1" currentUserId={null} />);
    expect(await screen.findByText('Fuera del ranking')).toBeInTheDocument();
    expect(screen.getByText('Sin evaluaciones')).toBeInTheDocument();
    expect(screen.getByText('5 participantes · 12 evaluaciones')).toBeInTheDocument();
    expect(screen.getByText('Ana Pérez · afiche.pdf')).toBeInTheDocument();
    expect(screen.getByText('Iván Gil · nube.pdf')).toBeInTheDocument();
    expect(screen.queryByText('Sin posición')).not.toBeInTheDocument();
  });

  it('explica que el orden final incluye el ajuste por cómo evaluó cada autor', async () => {
    getResults.mockResolvedValue(results);
    renderWithProviders(<EventResults eventId="e-1" currentUserId={null} />);
    expect(await screen.findByText(/El orden final incluye un ajuste por cómo evaluó cada autor/)).toBeInTheDocument();
    expect(screen.queryByText(/Premio de|Castigo de/)).not.toBeInTheDocument();
  });

  it('muestra al participante el ajuste de su propia propuesta', async () => {
    getResults.mockResolvedValue({
      ...results,
      adjusted_ranking: results.adjusted_ranking.map((x) =>
        x.attachment_id === 'a-1' ? { ...x, adjustment: 3, adjustment_reason: 'good_evaluator' as const } : x
      ),
    });
    renderWithProviders(<EventResults eventId="e-1" currentUserId="u-1" />);
    expect(await screen.findByText('Ajuste de tu propuesta')).toBeInTheDocument();
    expect(
      screen.getByText(/^Tu propuesta recibió un premio de 3 puestos porque tu ranking coincidió con el de la comunidad\. El ajuste se mide/)
    ).toBeInTheDocument();
    expect(screen.getByText('Premio de 3 puestos')).toBeInTheDocument();
  });

  it('avisa cuando la propuesta propia bajó por no completar la evaluación', async () => {
    getResults.mockResolvedValue({
      ...results,
      adjusted_ranking: results.adjusted_ranking.map((x) =>
        x.attachment_id === 'a-1' ? { ...x, adjustment: -10, adjustment_reason: 'non_evaluator' as const } : x
      ),
    });
    renderWithProviders(<EventResults eventId="e-1" currentUserId="u-1" />);
    expect(
      await screen.findByText(/^Tu propuesta recibió un castigo de 10 puestos porque no completaste tu evaluación\./)
    ).toBeInTheDocument();
  });

  it('al organizador le muestra el ajuste de cada propuesta que lo tuvo', async () => {
    getResults.mockResolvedValue({
      ...results,
      adjusted_ranking: results.adjusted_ranking.map((x) =>
        x.attachment_id === 'a-2'
          ? { ...x, adjustment: 3, adjustment_reason: 'good_evaluator' as const }
          : x.attachment_id === 'a-5'
            ? { ...x, adjustment: -3, adjustment_reason: 'bad_evaluator' as const }
            : x
      ),
    });
    renderWithProviders(<EventResults eventId="e-1" currentUserId={null} />);
    expect(await screen.findByText('Premio de 3 puestos')).toBeInTheDocument();
    expect(screen.getByText('Castigo de 3 puestos')).toBeInTheDocument();
    expect(screen.getByText(/su evaluación se alejó de la comunidad/)).toBeInTheDocument();
    expect(screen.queryByText('Ajuste de tu propuesta')).not.toBeInTheDocument();
  });

  it('TS-47: sin resultados no es un error y nunca recalcula', async () => {
    getResults.mockRejectedValueOnce(
      new ApiError({ status: 404, body: { error: 'RESULTS_NOT_CALCULATED', message: 'x' } })
    );
    const { unmount } = renderWithProviders(<EventResults eventId="e-1" currentUserId={null} />);
    expect(await screen.findByText('Los resultados todavía no están disponibles.')).toBeInTheDocument();
    expect(screen.queryByRole('list')).toBeNull();
    expect(screen.queryByRole('alert')).toBeNull();
    unmount();

    expect(recalculate).not.toHaveBeenCalled();
  });

  it('[RES-05][RES-09] con los resultados publicados y ninguna propuesta con posición, muestra el ranking vacío con la cantidad de participantes', async () => {
    getResults.mockResolvedValueOnce({ ...results, global_ranking: undefined, total_votes: undefined, adjusted_ranking: [] });
    const onLoaded = jest.fn();
    renderWithProviders(<EventResults eventId="e-1" currentUserId="u-7" onLoaded={onLoaded} />);
    expect(await screen.findByText('Ranking final')).toBeInTheDocument();
    expect(screen.getByText('5 participantes')).toBeInTheDocument();
    expect(screen.getByText('Ninguna propuesta tiene posición en el ranking.')).toBeInTheDocument();
    expect(screen.queryByText('Los resultados todavía no están disponibles.')).not.toBeInTheDocument();
    expect(onLoaded).toHaveBeenCalled();
    expect(recalculate).not.toHaveBeenCalled();
  });

  it('TS-48: error con reintento y sin "pesa más"', async () => {
    getResults.mockRejectedValueOnce(new TypeError('Failed to fetch')).mockResolvedValueOnce(results);
    renderWithProviders(<EventResults eventId="e-1" currentUserId={null} />);
    expect(await screen.findByRole('alert')).toHaveTextContent('No pudimos cargar los resultados.');
    userEvent.click(screen.getByRole('button', { name: 'Reintentar' }));
    expect(await screen.findByText('Ranking final')).toBeInTheDocument();
    expect(document.body.textContent).not.toMatch(/pesa|weight/i);
  });

  it('solo ranking cuando hay 3 o menos propuestas', async () => {
    getResults.mockResolvedValue({ ...results, adjusted_ranking: results.adjusted_ranking.slice(0, 3) });
    renderWithProviders(<EventResults eventId="e-1" currentUserId={null} />);
    expect(await screen.findByText('Ranking final')).toBeInTheDocument();
    const items = await screen.findAllByRole('listitem');
    expect(items).toHaveLength(3);
  });

  it('TS-29: con recalculateIfMissing recalcula una vez y muestra el ranking', async () => {
    getResults.mockRejectedValue(
      new ApiError({ status: 404, body: { error: 'RESULTS_NOT_CALCULATED', message: 'x' } })
    );
    recalculate.mockResolvedValue({ ...results, adjusted_ranking: results.adjusted_ranking.slice(0, 3) });
    renderWithProviders(<EventResults eventId="e-1" currentUserId={null} recalculateIfMissing />);
    expect(await screen.findByText('Ranking final')).toBeInTheDocument();
    expect(recalculate).toHaveBeenCalledTimes(1);
    expect(recalculate).toHaveBeenCalledWith('e-1');
    expect(screen.queryByText('Los resultados todavía no están disponibles.')).toBeNull();
  });

  it('TS-29b: sin la prop no recalcula', async () => {
    getResults.mockRejectedValue(
      new ApiError({ status: 404, body: { error: 'RESULTS_NOT_CALCULATED', message: 'x' } })
    );
    renderWithProviders(<EventResults eventId="e-1" currentUserId={null} />);
    expect(await screen.findByText('Los resultados todavía no están disponibles.')).toBeInTheDocument();
    expect(recalculate).not.toHaveBeenCalled();
  });

  it('TS-29c: si el recálculo falla muestra error con Reintentar', async () => {
    getResults.mockRejectedValue(
      new ApiError({ status: 404, body: { error: 'RESULTS_NOT_CALCULATED', message: 'x' } })
    );
    recalculate.mockRejectedValueOnce(new TypeError('Failed to fetch'));
    renderWithProviders(<EventResults eventId="e-1" currentUserId={null} recalculateIfMissing />);
    expect(await screen.findByRole('alert')).toHaveTextContent('No pudimos cargar los resultados.');
    expect(recalculate).toHaveBeenCalledTimes(1);
    expect(screen.getByRole('button', { name: 'Reintentar' })).toBeInTheDocument();
  });
});
