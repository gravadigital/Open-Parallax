import { fireEvent, render, screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import HelpTip from './HelpTip';

const setup = () => {
  const onOutsideKey = jest.fn();
  document.addEventListener('keydown', onOutsideKey);
  render(
    <div>
      <p>Fuera</p>
      <HelpTip label="Qué logra cada exigencia">
        <p>Explicación de cada opción.</p>
      </HelpTip>
    </div>
  );
  const button = () => screen.getByRole('button', { name: 'Qué logra cada exigencia' });
  const cleanup = () => document.removeEventListener('keydown', onOutsideKey);
  return { button, onOutsideKey, cleanup };
};

describe('HelpTip', () => {
  it('[VOT-20] opens with a click and closes with the same icon', () => {
    const { button, cleanup } = setup();
    expect(button()).toHaveAttribute('aria-expanded', 'false');
    expect(screen.queryByText('Explicación de cada opción.')).not.toBeInTheDocument();

    userEvent.click(button());
    expect(button()).toHaveAttribute('aria-expanded', 'true');
    expect(screen.getByText('Explicación de cada opción.')).toBeInTheDocument();
    expect(screen.getByRole('status')).toHaveTextContent('Explicación de cada opción.');

    userEvent.click(button());
    expect(button()).toHaveAttribute('aria-expanded', 'false');
    expect(screen.queryByText('Explicación de cada opción.')).not.toBeInTheDocument();
    cleanup();
  });

  it('[VOT-20] opens with the keyboard and closes with Escape, without the Escape reaching the page', () => {
    const { button, onOutsideKey, cleanup } = setup();
    button().focus();
    userEvent.keyboard('{Enter}');
    expect(screen.getByText('Explicación de cada opción.')).toBeInTheDocument();

    onOutsideKey.mockClear();
    fireEvent.keyDown(button(), { key: 'Escape' });
    expect(screen.queryByText('Explicación de cada opción.')).not.toBeInTheDocument();
    expect(onOutsideKey).not.toHaveBeenCalled();
    expect(button()).toHaveFocus();

    userEvent.keyboard(' ');
    expect(screen.getByText('Explicación de cada opción.')).toBeInTheDocument();
    cleanup();
  });

  it('[VOT-20] closes with a click or a touch outside, and not with one on its text', () => {
    const { button, cleanup } = setup();
    userEvent.click(button());
    fireEvent.mouseDown(screen.getByText('Explicación de cada opción.'));
    expect(screen.getByText('Explicación de cada opción.')).toBeInTheDocument();

    fireEvent.mouseDown(screen.getByText('Fuera'));
    expect(screen.queryByText('Explicación de cada opción.')).not.toBeInTheDocument();

    userEvent.click(button());
    fireEvent.touchStart(screen.getByText('Fuera'));
    expect(screen.queryByText('Explicación de cada opción.')).not.toBeInTheDocument();
    cleanup();
  });

  it('closed, Escape reaches the page as usual', () => {
    const { onOutsideKey, cleanup } = setup();
    fireEvent.keyDown(document, { key: 'Escape' });
    expect(onOutsideKey).toHaveBeenCalledTimes(1);
    cleanup();
  });
});
