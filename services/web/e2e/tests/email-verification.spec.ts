import { expect, test, type APIRequestContext, type Page } from '@playwright/test';
import { apiAccount, apiURL, verificationLinks } from './accounts';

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

async function eventInParticipation(request: APIRequestContext): Promise<string> {
  const organizer = await apiAccount(request, 'Organizadora', false);
  const headers = { Authorization: `Bearer ${organizer.token}` };
  const created = await request.post(`${apiURL}/api/v1/events`, {
    headers,
    data: {
      name: `Verificación ${Date.now()}`,
      description: 'Evento del test end to end de la verificación del email.',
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
  return eventId;
}

async function shoot(page: Page, name: string): Promise<void> {
  await page.setViewportSize({ width: 1280, height: 900 });
  await page.screenshot({ path: `${screenshotsDir}/639/${name}-desktop.png`, fullPage: true });
  await page.setViewportSize({ width: 390, height: 844 });
  await page.screenshot({ path: `${screenshotsDir}/639/${name}-phone.png`, fullPage: true });
  await page.setViewportSize({ width: 1280, height: 900 });
}

// A visitor wants to take part: «Participar» asks for a session, the new account is told a link
// was sent, it cannot register until it confirms the email, asks for another link, opens the old
// one (no longer valid) and then the new one, and registers.
test('[INS-02][ACC-01][INS-10][INS-E22][ACC-14][ACC-E19][ACC-E17][ACC-13][INS-01] a new account confirms its email with the emailed link before registering', async ({ page, request }) => {
  const eventId = await eventInParticipation(request);
  // The browser logs the refused requests, and the web's HTTP client logs the api errors it handles.
  const errors = failOnConsoleErrors(page, [
    /status of (400|403|429)/,
    /Failed to register for event/,
    /API request failed: \{endpoint: \/api\/v1\/(events\/[0-9a-f-]+\/register|users\/verification-email|users\/verify-email),/,
    /EMAIL_NOT_VERIFIED|VERIFICATION_EMAIL_TOO_SOON|INVALID_VERIFICATION_TOKEN/,
  ]);
  const email = `participante.${Date.now()}@example.com`;

  // INS-02: without a session, «Participar» goes to the login and comes back to the event.
  await page.goto(`/events/${eventId}`);
  await page.getByRole('button', { name: 'Inscribirme al evento' }).click();
  await expect(page).toHaveURL(new RegExp(`/login\\?next=%2Fevents%2F${eventId}`));
  await page.getByRole('link', { name: 'Crea una gratis' }).click();
  await page.getByLabel('Nombre completo').fill('Participante E2E');
  await page.getByLabel('Email').fill(email);
  await page.getByPlaceholder('Al menos 8 caracteres').fill('e2e-password-123');
  await page.getByRole('button', { name: 'Crear cuenta' }).click();
  await expect(page).toHaveURL(new RegExp(`/events/${eventId}$`));

  // ACC-01: the web says where the link went.
  await expect(page.getByRole('status').filter({ hasText: `Te enviamos un enlace a ${email} para confirmar tu email.` })).toBeVisible();
  await shoot(page, 'event-detail-verification-sent');
  await page.getByRole('button', { name: 'Entendido' }).click();

  // INS-10, INS-E22: unverified, «Participar» explains what is missing and offers another link.
  await page.getByRole('button', { name: 'Inscribirme al evento' }).click();
  await expect(page.getByText(`Confirma tu email para inscribirte. Te enviamos un enlace a ${email}.`)).toBeVisible();
  await shoot(page, 'event-detail-email-not-verified');

  // ACC-E19: right away it is too soon (the test stack's interval is 3 seconds).
  await page.getByRole('button', { name: 'Reenviar enlace' }).click();
  await expect(page.getByText('Espera un momento antes de pedir otro enlace.')).toBeVisible();
  await shoot(page, 'event-detail-resend-too-soon');

  // ACC-14: after the interval another link is sent, and it replaces the first one.
  await page.waitForTimeout(3_500);
  await page.getByRole('button', { name: 'Reenviar enlace' }).click();
  await expect(page.getByText(`Te enviamos un enlace nuevo a ${email}.`)).toBeVisible();
  await shoot(page, 'event-detail-resent');
  const [newest, first] = await verificationLinks(request, email, 2);

  // ACC-E17: the replaced link is not valid; with the session unverified the page offers another.
  await page.goto(first);
  await expect(page.getByRole('heading', { name: 'El enlace no es válido o venció' })).toBeVisible();
  await expect(page.getByRole('button', { name: 'Reenviar enlace' })).toBeVisible();
  await shoot(page, 'verify-email-invalid');

  // ACC-13: the newest link confirms the email.
  await page.goto(newest);
  await expect(page.getByRole('heading', { name: 'Tu email quedó confirmado' })).toBeVisible();
  await shoot(page, 'verify-email-confirmed');

  // INS-01: with the same session, the account registers.
  await page.goto(`/events/${eventId}`);
  await page.getByRole('button', { name: 'Inscribirme al evento' }).click();
  await expect(page.getByRole('heading', { level: 2, name: 'Sube tu propuesta' })).toBeVisible();

  expect(errors).toEqual([]);
});

// ACC-E17 without a session: the link is not valid and nothing else is offered.
test('[ACC-E17] a link without a token, opened without a session, is not valid', async ({ page }) => {
  const errors = failOnConsoleErrors(page);
  await page.goto('/verify-email');
  await expect(page.getByRole('heading', { name: 'El enlace no es válido o venció' })).toBeVisible();
  await expect(page.getByRole('button', { name: 'Reenviar enlace' })).toHaveCount(0);
  expect(errors).toEqual([]);
});

// ACC-E17 with a malformed link (cut by a mail client): the real api refuses its format, and the
// page says the link is not valid instead of offering a retry that cannot work.
test('[ACC-E17] a malformed link is not valid', async ({ page }) => {
  const errors = failOnConsoleErrors(page, [
    /status of 400/,
    /API request failed: \{endpoint: \/api\/v1\/users\/verify-email,/,
  ]);
  await page.goto('/verify-email?token=abc');
  await expect(page.getByRole('heading', { name: 'El enlace no es válido o venció' })).toBeVisible();
  await expect(page.getByRole('button', { name: 'Reintentar' })).toHaveCount(0);
  expect(errors).toEqual([]);
});
