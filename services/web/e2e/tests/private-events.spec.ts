import { expect, test, type Page } from './fixtures';
import { apiAccount } from './accounts';

const screenshotsDir = process.env.SCREENSHOTS_DIR ?? '../../../reports/screenshots';
const PASSWORD = 'e2e-password-123';

// A console error is a failure, except the ones listed as expected.
function failOnConsoleErrors(page: Page, expected: RegExp[] = []): string[] {
  const errors: string[] = [];
  page.on('console', (msg) => {
    if (msg.type() === 'error' && !expected.some((re) => re.test(msg.text()))) errors.push(msg.text());
  });
  page.on('pageerror', (err) => errors.push(err.message));
  return errors;
}

// The pages log the 404 of the event they asked for: on a private event without access that is the
// answer under test.
const NOT_FOUND_LOGS = [/status of 404/, /ApiError/, /API request failed/, /Failed to fetch event by ID/];

async function capture(page: Page, name: string): Promise<void> {
  await page.setViewportSize({ width: 1280, height: 900 });
  await page.screenshot({ path: `${screenshotsDir}/156/${name}-desktop.png`, fullPage: true });
  await page.setViewportSize({ width: 390, height: 844 });
  await page.screenshot({ path: `${screenshotsDir}/156/${name}-phone.png`, fullPage: true });
  await page.setViewportSize({ width: 1280, height: 900 });
}

async function signIn(page: Page, email: string): Promise<void> {
  await page.getByLabel('Email').fill(email);
  await page.getByLabel('Contraseña').fill(PASSWORD);
  await page.getByRole('button', { name: 'Iniciar sesión' }).click();
}

// The author creates a private event and invites by link and by email; whoever has neither does
// not find it, the link survives signing in, and regenerating it shuts the previous one.
test('[EVE-02][EVE-19][EXP-09][EXP-10][INS-02] a private event is reached only through its invitation link or the invitees list', async ({ page, browser, request }) => {
  test.setTimeout(120_000);
  const errors = failOnConsoleErrors(page);
  const author = await apiAccount(request, 'Autora Privada', false);
  const registrant = await apiAccount(request, 'Invitada Por Enlace');
  const invitee = await apiAccount(request, 'Invitada Por Lista');

  await page.goto('/login');
  await signIn(page, author.email);
  await expect(page).toHaveURL(/\/events$/);

  // The wizard asks for the visibility in its first step and shows it in the review (EVE-02).
  const name = `Concurso privado ${Date.now()}`;
  await page.goto('/events/create');
  await page.getByLabel('Nombre del evento').fill(name);
  await page.getByLabel('Descripción').fill('Evento privado creado por el test end to end de la web.');
  await expect(page.getByRole('radio', { name: 'Público' })).toBeChecked();
  await page.getByRole('radio', { name: 'Privado' }).check();
  await capture(page, 'create-event-step1-private');
  await page.getByRole('button', { name: 'Siguiente: Fechas y cupo →' }).click();
  await page.getByRole('button', { name: 'Siguiente: Revisar →' }).click();
  const review = page.locator('.cev-summary__item').filter({ hasText: 'Visibilidad' });
  await expect(review.getByText('Privado', { exact: true })).toBeVisible();
  await capture(page, 'create-event-review-private');
  await page.getByRole('button', { name: 'Crear evento', exact: true }).click();

  await expect(page).toHaveURL(/\/events\/[0-9a-f-]+\/manage$/);
  const eventPath = new URL(page.url()).pathname.replace(/\/manage$/, '');
  await page.getByRole('button', { name: 'Abrir inscripción →' }).click();
  await page.getByRole('dialog').getByRole('button', { name: 'Abrir inscripción', exact: true }).click();
  await expect(page.getByText(/^Inscripción abierta/).first()).toBeVisible();

  // The management shows «Invitaciones» with the link to copy (EVE-19) and marks the event (EXP-09).
  await expect(page.locator('header.ev-hero').getByText('Privado', { exact: true })).toBeVisible();
  const invitations = page.getByRole('region', { name: 'Invitaciones' });
  await expect(invitations).toBeVisible();
  const linkField = invitations.getByLabel('Enlace de invitación');
  const inviteLink = await linkField.inputValue();
  expect(inviteLink).toMatch(new RegExp(`${eventPath}#invite=[A-Za-z0-9_-]+$`));
  await page.context().grantPermissions(['clipboard-read', 'clipboard-write'], { origin: new URL(page.url()).origin });
  await invitations.getByRole('button', { name: 'Copiar enlace' }).click();
  await expect(invitations.getByRole('button', { name: '✓ Copiado' })).toBeVisible();
  expect(await page.evaluate(() => navigator.clipboard.readText())).toBe(inviteLink);
  await capture(page, 'manage-invitations');

  // «Compartir» of the author shares the invitation link (EXP-09, DEC-58).
  await page.locator('header.ev-hero').getByRole('button', { name: 'Compartir' }).click();
  const share = page.getByRole('dialog');
  await expect(share.getByLabel('Enlace de invitación')).toHaveValue(inviteLink);
  await capture(page, 'share-dialog-private');
  await page.keyboard.press('Escape');
  await expect(share).toHaveCount(0);

  // Without a session the common link finds nothing and offers to sign in (EXP-10).
  const guestContext = await browser.newContext();
  const guest = await guestContext.newPage();
  const guestErrors = failOnConsoleErrors(guest, NOT_FOUND_LOGS);
  await guest.goto(eventPath);
  await expect(guest.getByRole('heading', { level: 1, name: 'No encontramos esta página' })).toBeVisible();
  await expect(guest.getByRole('button', { name: 'Iniciar sesión' })).toBeVisible();
  await capture(guest, 'not-found-sign-in');

  // The invitation link shows the event marked «Privado», without «Compartir» (EXP-09).
  await guest.goto(inviteLink);
  await expect(guest.getByRole('heading', { level: 1, name })).toBeVisible();
  await expect(guest.locator('header.ev-hero').getByText('Privado', { exact: true })).toBeVisible();
  await expect(guest.getByRole('button', { name: 'Compartir' })).toHaveCount(0);
  await capture(guest, 'event-private-invitation');

  // «Participar» goes to sign in and comes back with the invitation; the account registers (INS-02).
  // The code never travels in the query: `next` is the common link and the tab keeps the code.
  await guest.getByRole('button', { name: 'Inscribirme al evento' }).click();
  await expect(guest).toHaveURL(/\/login\?next=/);
  expect(new URL(guest.url()).searchParams.get('next')).toBe(eventPath);
  expect(guest.url()).not.toContain('invite');
  await signIn(guest, registrant.email);
  await expect(guest).toHaveURL(new URL(eventPath, guest.url()).href);
  await expect(guest.getByRole('heading', { level: 1, name })).toBeVisible();
  await guest.getByRole('button', { name: 'Inscribirme al evento' }).click();
  await expect(guest.getByRole('heading', { level: 2, name: 'Sube tu propuesta' })).toBeVisible();
  expect(guestErrors, 'console errors of the visitor').toEqual([]);
  await guestContext.close();

  // An email in the list sees the event through the common link once signed in (EVE-19).
  await invitations.getByLabel('Agregar emails').fill(invitee.email);
  await invitations.getByRole('button', { name: 'Agregar', exact: true }).click();
  await expect(invitations.getByRole('list', { name: 'Invitados' }).getByText(invitee.email)).toBeVisible();
  await expect(invitations.getByRole('list', { name: 'Invitados' }).getByText('Aviso enviado')).toBeVisible();
  await capture(page, 'manage-invitations-with-invitee');

  const inviteeContext = await browser.newContext();
  const inviteePage = await inviteeContext.newPage();
  const inviteeErrors = failOnConsoleErrors(inviteePage);
  await inviteePage.goto('/login');
  await signIn(inviteePage, invitee.email);
  await expect(inviteePage).toHaveURL(/\/events$/);
  await inviteePage.goto(eventPath);
  await expect(inviteePage.getByRole('heading', { level: 1, name })).toBeVisible();
  expect(inviteeErrors, 'console errors of the invitee').toEqual([]);
  await inviteeContext.close();

  // Regenerating the link asks first; afterwards the previous link finds nothing.
  await invitations.getByRole('button', { name: 'Regenerar enlace' }).click();
  const confirm = page.getByRole('alertdialog', { name: '¿Regenerar el enlace de invitación?' });
  await expect(confirm).toBeVisible();
  await capture(page, 'regenerate-link-confirmation');
  await confirm.getByRole('button', { name: 'Regenerar enlace' }).click();
  await expect(page.getByText('Enlace regenerado. El anterior ya no funciona.')).toBeVisible();
  await expect(linkField).not.toHaveValue(inviteLink);

  const lateContext = await browser.newContext();
  const late = await lateContext.newPage();
  const lateErrors = failOnConsoleErrors(late, NOT_FOUND_LOGS);
  await late.goto(inviteLink);
  await expect(late.getByRole('heading', { level: 1, name: 'No encontramos esta página' })).toBeVisible();
  expect(lateErrors, 'console errors with the old link').toEqual([]);
  await lateContext.close();

  // «Mis eventos» marks the card of the private event (EXP-09).
  await page.goto('/my-events');
  const card = page.getByRole('row').filter({ hasText: name });
  await expect(card.getByText('Privado', { exact: true })).toBeVisible();
  await capture(page, 'my-events-private');

  expect(errors, 'console errors of the author').toEqual([]);
});
