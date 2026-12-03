import { expect, test, type APIRequestContext, type Page } from '@playwright/test';

const apiURL = process.env.API_URL ?? 'http://localhost:8080';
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

// The participants' side is set up through the api: the actor under test is the organizer, who
// signed up in the browser and owns the event.
async function eventInVoting(request: APIRequestContext, organizerToken: string): Promise<string> {
  const headers = { Authorization: `Bearer ${organizerToken}` };
  const created = await request.post(`${apiURL}/api/v1/events`, {
    headers,
    data: {
      name: `Publicar sin rankings ${Date.now()}`,
      description: 'Evento del test end to end de la publicación de resultados.',
      start_date: day(1),
      end_date: day(2),
      max_participants: 10,
    },
  });
  expect(created.status()).toBe(201);
  const eventId = (await created.json()).event.id as string;
  const opened = await request.patch(`${apiURL}/api/v1/events/${eventId}/stage`, {
    headers,
    data: { stage: 'participation', estimated_end_date: day(7) },
  });
  expect(opened.status()).toBe(200);

  for (let i = 1; i <= 3; i += 1) {
    const email = `evaluator${i}.${Date.now()}@example.com`;
    const signUp = await request.post(`${apiURL}/api/v1/users`, {
      data: { name: `Evaluador ${i}`, email, password: 'e2e-password-123' },
    });
    expect(signUp.status()).toBe(201);
    const token = (await signUp.json()).token as string;
    const registered = await request.post(`${apiURL}/api/v1/events/${eventId}/register`, {
      data: { participant_name: `Evaluador ${i}`, participant_email: email },
    });
    expect(registered.status()).toBe(201);
    const participantId = (await registered.json()).data.participant_id as string;
    const uploaded = await request.post(`${apiURL}/api/v1/events/${eventId}/participant/${participantId}/attachment`, {
      headers: { Authorization: `Bearer ${token}` },
      multipart: { file: { name: `propuesta-${i}.txt`, mimeType: 'text/plain', buffer: Buffer.from(`Propuesta ${i}`) } },
    });
    expect(uploaded.status()).toBe(201);
  }

  const voting = await request.patch(`${apiURL}/api/v1/events/${eventId}/stage`, {
    headers,
    data: { stage: 'voting', estimated_end_date: day(14), voting_config: { attachments_per_evaluator: 2 } },
  });
  expect(voting.status()).toBe(200);
  return eventId;
}

// Nobody sent their ranking: the publish dialog explains why it cannot publish yet and only offers
// to keep waiting; the event stays in voting.
test('[RES-08][DEC-12] the organizer is told the results cannot be published while nobody sent their ranking', async ({ page, request }) => {
  const errors = failOnConsoleErrors(page);

  await page.goto('/register');
  await page.getByLabel('Nombre completo').fill('Organizadora E2E');
  await page.getByLabel('Email').fill(`organizer.${Date.now()}@example.com`);
  await page.getByPlaceholder('Al menos 8 caracteres').fill('e2e-password-123');
  await page.getByRole('button', { name: 'Crear cuenta' }).click();
  await expect(page).toHaveURL(/\/events$/);
  const token = await page.evaluate(() => localStorage.getItem('openparallax_token'));
  expect(token).toBeTruthy();

  const eventId = await eventInVoting(request, token as string);
  await page.goto(`/events/${eventId}/manage`);
  await page.getByRole('button', { name: 'Cerrar votación y publicar' }).click();

  const dialog = page.getByRole('alertdialog', { name: '¿Cerrar votación y publicar?' });
  await expect(dialog.getByText('Todavía no se puede publicar: ningún evaluador envió su ranking.')).toBeVisible();
  await expect(dialog.getByRole('button', { name: /^Publicar/ })).toHaveCount(0);
  await expect(dialog.getByRole('button', { name: 'Seguir esperando' })).toBeVisible();

  await page.setViewportSize({ width: 1280, height: 900 });
  await page.screenshot({ path: `${screenshotsDir}/658/publish-dialog-no-rankings-desktop.png`, fullPage: true });
  await page.setViewportSize({ width: 390, height: 844 });
  await expect(dialog.getByText('Todavía no se puede publicar: ningún evaluador envió su ranking.')).toBeVisible();
  await page.screenshot({ path: `${screenshotsDir}/658/publish-dialog-no-rankings-phone.png`, fullPage: true });

  await dialog.getByRole('button', { name: 'Seguir esperando' }).click();
  await expect(dialog).toBeHidden();

  const event = await request.get(`${apiURL}/api/v1/events/${eventId}`, { headers: { Authorization: `Bearer ${token}` } });
  expect(event.status()).toBe(200);
  expect((await event.json()).data.stage).toBe('voting');

  expect(errors, 'console errors of the organizer').toEqual([]);
});
