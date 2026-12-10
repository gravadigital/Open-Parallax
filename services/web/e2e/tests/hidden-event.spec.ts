import { expect, test, type Page } from '@playwright/test';
import { apiAccount, apiURL } from './accounts';

const screenshotsDir = process.env.SCREENSHOTS_DIR ?? '../../../reports/screenshots';

// A console error is a failure, except the ones listed as expected.
function failOnConsoleErrors(page: Page, expected: RegExp[] = []): string[] {
  const errors: string[] = [];
  page.on('console', (msg) => {
    if (msg.type() === 'error' && !expected.some((re) => re.test(msg.text()))) errors.push(msg.text());
  });
  page.on('pageerror', (err) => errors.push(err.message));
  return errors;
}

const day = (offset: number) => new Date(Date.now() + offset * 86_400_000).toISOString().slice(0, 10);

async function capture(page: Page, name: string): Promise<void> {
  await page.setViewportSize({ width: 1280, height: 900 });
  await page.screenshot({ path: `${screenshotsDir}/654/${name}-desktop.png` });
  await page.setViewportSize({ width: 390, height: 844 });
  await page.screenshot({ path: `${screenshotsDir}/654/${name}-phone.png` });
}

// Another account opens the management page of an event: while it is in creation the event does
// not exist for it (the api answers 404 for every operation, DEC-26); once registration opens it
// can be seen, and the page says it cannot manage it.
test('[654-AC-01][EVE-E22][EVE-12] another account opening the management of an event in creation sees it does not exist, and once visible that it cannot manage it', async ({ page, request }) => {
  // The page logs the 404 of the event it asked for: that is the answer under test.
  const errors = failOnConsoleErrors(page, [/status of 404/, /ApiError: Event not found/]);

  const author = await apiAccount(request, 'Autora Oculta', false);
  const headers = { Authorization: `Bearer ${author.token}` };
  const created = await request.post(`${apiURL}/api/v1/events`, {
    headers,
    data: {
      name: `Evento oculto ${Date.now()}`,
      description: 'Evento del test end to end de un evento en creación ajeno.',
      start_date: day(1),
      end_date: day(2),
      max_participants: 10,
    },
  });
  expect(created.status()).toBe(201);
  const eventId = (await created.json()).event.id as string;

  await page.goto('/register');
  await page.getByLabel('Nombre completo').fill('Curiosa E2E');
  await page.getByLabel('Email').fill(`curiosa.${Date.now()}@example.com`);
  await page.getByPlaceholder('Al menos 8 caracteres').fill('e2e-password-123');
  await page.getByRole('button', { name: 'Crear cuenta' }).click();
  await expect(page).toHaveURL(/\/events$/);

  await page.goto(`/events/${eventId}/manage`);
  await expect(page.getByText('No encontramos esta página')).toBeVisible();
  await expect(page.getByText('No tienes permiso para gestionar este evento')).toHaveCount(0);
  await capture(page, 'manage-hidden-event');

  const opened = await request.patch(`${apiURL}/api/v1/events/${eventId}/stage`, {
    headers,
    data: { stage: 'participation', estimated_end_date: day(7) },
  });
  expect(opened.status()).toBe(200);

  await page.goto(`/events/${eventId}/manage`);
  await expect(page.getByText('No tienes permiso para gestionar este evento')).toBeVisible();
  await capture(page, 'manage-visible-event-of-another');

  expect(errors).toEqual([]);
});
