import type { Browser } from '@playwright/test';
import { expect, test, type APIRequestContext, type Page } from './fixtures';
import { apiAccount, apiURL, type Account } from './accounts';

const screenshotsDir = process.env.SCREENSHOTS_DIR ?? '../../../reports/screenshots';

const day = (offset: number) => new Date(Date.now() + offset * 86_400_000).toISOString().slice(0, 10);

// The 404 of an evaluator who has no draft yet (VOT-E13), which the browser and the client log:
// expected, not a failure.
const EXPECTED_ERRORS = [/No draft found for this assignment/];

function failOnConsoleErrors(page: Page): string[] {
  const errors: string[] = [];
  page.on('console', (msg) => {
    if (msg.type() !== 'error') return;
    if (EXPECTED_ERRORS.some((re) => re.test(msg.text()))) return;
    if (/status of 404/.test(msg.text()) && msg.location().url.includes('/vote-draft')) return;
    errors.push(msg.text());
  });
  page.on('pageerror', (err) => errors.push(err.message));
  return errors;
}

async function capture(page: Page, name: string): Promise<void> {
  await page.setViewportSize({ width: 1280, height: 900 });
  await page.screenshot({ path: `${screenshotsDir}/657/${name}-desktop.png`, fullPage: true });
  await page.setViewportSize({ width: 390, height: 844 });
  await page.screenshot({ path: `${screenshotsDir}/657/${name}-phone.png`, fullPage: true });
}

async function signIn(browser: Browser, email: string): Promise<{ page: Page; errors: string[]; close: () => Promise<void> }> {
  const context = await browser.newContext();
  const page = await context.newPage();
  const errors = failOnConsoleErrors(page);
  await page.goto('/login');
  await page.getByLabel('Email').fill(email);
  await page.getByLabel('Contraseña').fill('e2e-password-123');
  await page.getByRole('button', { name: 'Iniciar sesión' }).click();
  await expect(page).not.toHaveURL(/\/login$/);
  return { page, errors, close: () => context.close() };
}

/**
 * An event in voting with six participants, a proposal each and m = 3, set up through the api: each
 * evaluator may declare one conflict of interest, and two proposals are always free to replace it.
 */
async function eventInVoting(
  request: APIRequestContext
): Promise<{ eventId: string; author: Account; people: Array<Account & { name: string }> }> {
  const author = await apiAccount(request, 'Autora Conflictos', false);
  const headers = { Authorization: `Bearer ${author.token}` };
  const created = await request.post(`${apiURL}/api/v1/events`, {
    headers,
    data: {
      name: `Conflictos ${Date.now()}`,
      description: 'Evento del test end to end de los conflictos de interés.',
      start_date: day(1),
      end_date: day(2),
      max_participants: 10,
    },
  });
  expect(created.status()).toBe(201);
  const eventId = (await created.json()).event.id as string;
  expect(
    (await request.patch(`${apiURL}/api/v1/events/${eventId}/stage`, { headers, data: { stage: 'participation', estimated_end_date: day(7) } })).status()
  ).toBe(200);

  const people: Array<Account & { name: string }> = [];
  for (const letter of ['A', 'B', 'C', 'D', 'E', 'F']) {
    const name = `Conflicto ${letter} ${Date.now()}`;
    const account = await apiAccount(request, name);
    const ph = { Authorization: `Bearer ${account.token}` };
    const registered = await request.post(`${apiURL}/api/v1/events/${eventId}/register`, { headers: ph });
    expect(registered.status()).toBe(201);
    const uploaded = await request.post(`${apiURL}/api/v1/events/${eventId}/participant/${account.id}/attachment`, {
      headers: ph,
      multipart: { file: { name: `propuesta-${letter}.txt`, mimeType: 'text/plain', buffer: Buffer.from(`Propuesta ${letter}`) } },
    });
    expect(uploaded.status()).toBe(201);
    people.push({ ...account, name });
  }
  const voting = await request.patch(`${apiURL}/api/v1/events/${eventId}/stage`, {
    headers,
    data: { stage: 'voting', estimated_end_date: day(14), voting_config: { attachments_per_evaluator: 3 } },
  });
  expect(voting.status()).toBe(200);
  return { eventId, author, people };
}

test('[VOT-18][VOT-15][VOT-16][VOT-17] an evaluator declares a conflict of interest from the ranking and the author sees it in the management', async ({ browser, request }) => {
  const { eventId, author, people } = await eventInVoting(request);
  const evaluator = people[0];
  const ph = { Authorization: `Bearer ${evaluator.token}` };
  const before = (await (await request.get(`${apiURL}/api/v1/events/${eventId}/participants/${evaluator.id}/assignment`, { headers: ph })).json())
    .assignment.attachments.map((a: { id: string }) => a.id) as string[];

  const { page, errors, close } = await signIn(browser, evaluator.email);
  await page.goto(`/events/${eventId}`);
  await expect(page.getByRole('list', { name: 'Tu ranking de propuestas' })).toBeVisible();
  await expect(page.getByRole('button', { name: /Declarar un conflicto de interés con/ })).toHaveCount(3);
  await capture(page, 'conflict-action');

  await page.getByRole('button', { name: 'Declarar un conflicto de interés con Propuesta 2' }).click();
  const dialog = page.getByRole('dialog', { name: 'Conflicto de interés con Propuesta 2' });
  await expect(dialog.getByText(/No se puede deshacer/)).toBeVisible();
  await expect(dialog.getByText('Te queda 1 conflicto por declarar en este evento, contando este.')).toBeVisible();
  const confirm = dialog.getByRole('button', { name: 'Declarar conflicto' });
  await expect(confirm).toBeDisabled();
  await dialog.getByRole('radio', { name: /Personal/ }).check();
  await capture(page, 'conflict-dialog');
  await confirm.click();

  await expect(page.getByText('Listo: la Propuesta 2 ahora es otra propuesta.')).toBeVisible();
  await expect(dialog).toBeHidden();
  // The limit (1 with m = 3) is reached: the action is no longer offered and the page says so.
  await expect(page.getByRole('button', { name: /Declarar un conflicto de interés/ })).toHaveCount(0);
  await expect(page.getByText('Ya declaraste todos los conflictos que permite este evento.')).toBeVisible();
  await capture(page, 'conflict-replaced');
  expect(errors, 'console errors of the evaluator').toEqual([]);
  await close();

  const after = (await (await request.get(`${apiURL}/api/v1/events/${eventId}/participants/${evaluator.id}/assignment`, { headers: ph })).json())
    .assignment.attachments.map((a: { id: string }) => a.id) as string[];
  expect(after[0]).toBe(before[0]);
  expect(after[2]).toBe(before[2]);
  expect(before).not.toContain(after[1]);

  // The author sees the conflict on that proposal, with its author and reason, not who declared it.
  const conflicted = before[1];
  const listed = await request.get(`${apiURL}/api/v1/events/${eventId}/attachments`, { headers: { Authorization: `Bearer ${author.token}` } });
  expect(listed.status()).toBe(200);
  const list = (await listed.json()).data as Array<{ id: string; participant_id: string; original_name: string }>;
  const proposal = list.find((a) => a.id === conflicted)!;
  const owner = people.find((p) => p.id === proposal.participant_id)!;

  const manager = await signIn(browser, author.email);
  await manager.page.goto(`/events/${eventId}/manage`);
  const card = manager.page.locator('section').filter({ has: manager.page.getByRole('heading', { name: 'Conflictos de interés' }) });
  await expect(card.getByText('1 declarado')).toBeVisible();
  const row = card.getByRole('list', { name: 'Conflictos por propuesta' }).getByRole('listitem');
  await expect(row).toHaveCount(1);
  await expect(row).toContainText(`${proposal.original_name} · ${owner.name}`);
  await expect(row).toContainText('Institucional: 0 · Personal: 1');
  await expect(card).not.toContainText(evaluator.name);
  await capture(manager.page, 'conflicts-management');
  expect(manager.errors, 'console errors of the author').toEqual([]);
  await manager.close();
});
