import { useEffect, useState } from 'react';

/** El mismo corte que el CSS de los listados: hasta 767 px es un teléfono. */
export const PHONE_QUERY = '(max-width: 767px)';

const matches = (): boolean =>
  typeof window !== 'undefined' &&
  typeof window.matchMedia === 'function' &&
  Boolean(window.matchMedia(PHONE_QUERY)?.matches);

/** Si la pantalla es la de un teléfono; sin `matchMedia` (jsdom) se asume escritorio. */
export const useIsPhone = (): boolean => {
  const [phone, setPhone] = useState(matches);
  useEffect(() => {
    if (typeof window.matchMedia !== 'function') return undefined;
    const query = window.matchMedia(PHONE_QUERY);
    if (!query) return undefined;
    const update = (): void => setPhone(query.matches);
    update();
    query.addEventListener?.('change', update);
    return () => query.removeEventListener?.('change', update);
  }, []);
  return phone;
};
