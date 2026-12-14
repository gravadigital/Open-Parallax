import { expect, test, type APIRequestContext, type Page } from './fixtures';
import { apiAccount, apiURL } from './accounts';

const screenshotsDir = process.env.SCREENSHOTS_DIR ?? '../../../reports/screenshots';

// A console error is a failure.
function failOnConsoleErrors(page: Page): string[] {
  const errors: string[] = [];
  page.on('console', (msg) => {
    if (msg.type() === 'error') errors.push(msg.text());
  });
  page.on('pageerror', (err) => errors.push(err.message));
  return errors;
}

const day = (offset: number) => new Date(Date.now() + offset * 86_400_000).toISOString().slice(0, 10);

// The participants' side is set up through the api: the actor under test is the organizer, who
// signed up in the browser and owns the event. Five proposals: m goes from 3 to 4, 4 recommended,
// and the adjustment is at most 1.
async function eventWithFiveProposals(request: APIRequestContext, organizerToken: string): Promise<string> {
  const headers = { Authorization: `Bearer ${organizerToken}` };
  const created = await request.post(`${apiURL}/api/v1/events`, {
    headers,
    data: {
      name: `Abrir votación calibrada ${Date.now()}`,
      description: 'Evento del test end to end de la apertura de la votación.',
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

  for (let i = 1; i <= 5; i += 1) {
    const { token } = await apiAccount(request, `Evaluadora ${i}`);
    const registered = await request.post(`${apiURL}/api/v1/events/${eventId}/register`, {
      headers: { Authorization: `Bearer ${token}` },
    });
    expect(registered.status()).toBe(201);
    const participantId = (await registered.json()).data.participant_id as string;
    const uploaded = await request.post(`${apiURL}/api/v1/events/${eventId}/participant/${participantId}/attachment`, {
      headers: { Authorization: `Bearer ${token}` },
      multipart: { file: { name: `propuesta-${i}.txt`, mimeType: 'text/plain', buffer: Buffer.from(`Propuesta ${i}`) } },
    });
    expect(uploaded.status()).toBe(201);
  }
  return eventId;
}

test('[VOT-14][VOT-04][VOT-01] the organizer is warned, not blocked, below the recommended m, and cannot choose an adjustment above its cap', async ({ page, request }) => {
  const errors = failOnConsoleErrors(page);

  await page.goto('/register');
  await page.getByLabel('Nombre completo').fill('Organizadora E2E');
  await page.getByLabel('Email').fill(`organizer.${Date.now()}@example.com`);
  await page.getByPlaceholder('Al menos 8 caracteres').fill('e2e-password-123');
  await page.getByRole('button', { name: 'Crear cuenta' }).click();
  await expect(page).toHaveURL(/\/events$/);
  const token = (await page.evaluate(() => localStorage.getItem('openparallax_token'))) as string;
  expect(token).toBeTruthy();

  const eventId = await eventWithFiveProposals(request, token);
  await page.goto(`/events/${eventId}/manage`);
  await page.getByRole('button', { name: /Configurar y abrir votación/ }).click();

  const dialog = page.getByRole('dialog', { name: 'Abrir votación' });
  const perReviewer = dialog.getByRole('spinbutton', { name: 'Propuestas por evaluador' });
  const warning = dialog.getByText('Con menos de 4 propuestas por persona, el ranking final es menos preciso.');
  await expect(perReviewer).toHaveValue('4');
  await expect(dialog.getByText('Recomendado: 4 · máximo 4')).toBeVisible();
  await expect(warning).toHaveCount(0);

  // [VOT-14] Below the recommended m the dialog warns and still lets the voting open.
  await dialog.getByRole('button', { name: 'Una propuesta menos por evaluador' }).click();
  await expect(perReviewer).toHaveValue('3');
  await expect(warning).toBeVisible();
  await expect(dialog.getByRole('button', { name: 'Una propuesta menos por evaluador' })).toBeDisabled();

  // [VOT-14] The adjustment cannot go above its cap: max(1, ⌊5/10⌋) = 1.
  await dialog.getByText('Ajustes avanzados de calidad').click();
  const adjustment = dialog.getByRole('spinbutton', { name: 'Peso del ajuste por calidad' });
  await expect(adjustment).toHaveValue('1');
  await expect(adjustment).toHaveAttribute('aria-valuemax', '1');
  await adjustment.fill('2');
  await expect(dialog.getByText('Elige un valor entre 1 y 1.')).toBeVisible();
  await adjustment.blur();
  await expect(adjustment).toHaveValue('1');
  await dialog.getByText('Ajustes avanzados de calidad').click();

  await page.setViewportSize({ width: 1280, height: 900 });
  await expect(warning).toBeVisible();
  await page.screenshot({ path: `${screenshotsDir}/655/open-voting-below-recommended-desktop.png` });
  await page.setViewportSize({ width: 390, height: 844 });
  await warning.scrollIntoViewIfNeeded();
  await expect(warning).toBeVisible();
  await page.screenshot({ path: `${screenshotsDir}/655/open-voting-below-recommended-phone.png` });
  await page.setViewportSize({ width: 1280, height: 900 });

  await dialog.getByRole('button', { name: 'Abrir votación y asignar' }).click();
  await expect(dialog).toHaveCount(0);

  // [VOT-04] The api accepted m = 3 with the recommended adjustment and the default penalty.
  const config = await request.get(`${apiURL}/api/v1/events/${eventId}/voting-config`, {
    headers: { Authorization: `Bearer ${token}` },
  });
  expect(config.status()).toBe(200);
  const data = (await config.json()).data;
  expect(data).toMatchObject({
    attachments_per_evaluator: 3,
    adjustment_magnitude: 1,
    quality_good_threshold: 0.7,
    quality_bad_threshold: 0.45,
    non_evaluator_penalty: 10,
  });
  await expect(page.getByText(/ajustes de calidad recomendados/)).toBeVisible();

  expect(errors).toEqual([]);
});
