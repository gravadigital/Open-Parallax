import { screen, within } from '@testing-library/react';
import EventPreview from './EventPreview';
import { renderWithProviders } from '../../../test-utils/renderWithProviders';

const base = {
  name: 'Concurso de afiches',
  organizer: 'Club de Diseño',
  capacity: 20,
  category: 'arts' as const,
  visibility: 'public' as const,
  fallbackOrganizer: 'Ana Pérez',
};

describe('EventPreview', () => {
  it('[783-AC-01] shows the card of the events list: category icon and name, organizer, stage, participants and the action, and it is not interactive', () => {
    const { container } = renderWithProviders(<EventPreview {...base} />);
    const card = screen.getByRole('article', { hidden: true });
    expect(card.querySelector('[data-category="arts"]')).not.toBeNull();
    expect(within(card).getByText('Arte, cultura y diseño')).toBeInTheDocument();
    expect(within(card).getByText('Concurso de afiches')).toBeInTheDocument();
    expect(within(card).getByText('Club de Diseño')).toBeInTheDocument();
    expect(within(card).getByText('Inscripción abierta')).toBeInTheDocument();
    expect(within(card).getByText('Participantes')).toBeInTheDocument();
    expect(within(card).getByText('/ 20', { exact: false })).toBeInTheDocument();
    expect(within(card).getByText('Participar')).toBeInTheDocument();
    expect((container.firstElementChild as HTMLElement).getAttribute('aria-hidden')).toBe('true');
    expect(container.querySelector('button, a, [tabindex]')).toBeNull();
  });

  it('[783-AC-01] empty fields use the placeholder and the name of the user; a private event is marked', () => {
    renderWithProviders(
      <EventPreview {...base} name="" organizer="  " capacity={35} category="other" visibility="private" />
    );
    expect(screen.getByText('Nombre del evento')).toBeInTheDocument();
    expect(screen.getByText('Ana Pérez')).toBeInTheDocument();
    expect(screen.getByText('Otra')).toBeInTheDocument();
    expect(screen.getByText('Privado')).toBeInTheDocument();
    expect(screen.getByText('/ 35', { exact: false })).toBeInTheDocument();
  });

  it('[783-AC-01] in English', () => {
    renderWithProviders(<EventPreview {...base} />, { locale: 'en' });
    expect(screen.getByText('Registration open')).toBeInTheDocument();
    expect(screen.getByText('Arts, culture and design')).toBeInTheDocument();
    expect(screen.getByText('Join')).toBeInTheDocument();
  });
});
