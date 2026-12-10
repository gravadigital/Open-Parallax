import { expect, test, type APIRequestContext, type Page } from '@playwright/test';
import { apiAccount, apiURL, type Account } from './accounts';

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
  await page.screenshot({ path: `${screenshotsDir}/653/${name}-desktop.png`, fullPage: true });
  await page.setViewportSize({ width: 390, height: 844 });
  await page.screenshot({ path: `${screenshotsDir}/653/${name}-phone.png`, fullPage: true });
}

interface Voting {
  eventId: string;
  participants: Array<Account & { name: string }>;
}

// An event of the author in voting, with three participants and a proposal each, set up through
// the api: the actors under test are, in the browser, the author, a visitor, the owner of the
// excluded proposal and an admin.
async function eventInVoting(request: APIRequestContext, author: Account): Promise<Voting> {
  const headers = { Authorization: `Bearer ${author.token}` };
  const created = await request.post(`${apiURL}/api/v1/events`, {
    headers,
    data: {
      name: `Resultados reservados ${Date.now()}`,
      description: 'Evento del test end to end de quién ve que una propuesta quedó fuera del ranking.',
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

  const participants: Voting['participants'] = [];
  for (let i = 1; i <= 3; i += 1) {
    const name = `Evaluadora ${i} ${Date.now()}`;
    const account = await apiAccount(request, name);
    const registered = await request.post(`${apiURL}/api/v1/events/${eventId}/register`, {
      headers: { Authorization: `Bearer ${account.token}` },
    });
    expect(registered.status()).toBe(201);
    const participantId = (await registered.json()).data.participant_id as string;
    const uploaded = await request.post(`${apiURL}/api/v1/events/${eventId}/participant/${participantId}/attachment`, {
      headers: { Authorization: `Bearer ${account.token}` },
      multipart: { file: { name: `propuesta-${i}.txt`, mimeType: 'text/plain', buffer: Buffer.from(`Propuesta ${i}`) } },
    });
    expect(uploaded.status()).toBe(201);
    participants.push({ ...account, id: participantId, name });
  }

  const voting = await request.patch(`${apiURL}/api/v1/events/${eventId}/stage`, {
    headers,
    data: { stage: 'voting', estimated_end_date: day(14), voting_config: { attachments_per_evaluator: 2 } },
  });
  expect(voting.status()).toBe(200);
  return { eventId, participants };
}

async function sendRanking(request: APIRequestContext, eventId: string, p: Account): Promise<void> {
  const headers = { Authorization: `Bearer ${p.token}` };
  const got = await request.get(`${apiURL}/api/v1/events/${eventId}/participants/${p.id}/assignment`, { headers });
  expect(got.status()).toBe(200);
  const { assignment } = await got.json();
  const rankings = (assignment.attachments as Array<{ id: string }>).map((a, i) => ({ attachment_id: a.id, rank: i + 1 }));
  const sent = await request.post(`${apiURL}/api/v1/events/${eventId}/participants/${p.id}/ranking-votes`, {
    headers,
    data: { assignment_id: assignment.id, rankings },
  });
  expect(sent.status()).toBe(201);
}

// Two of three send their ranking; the third one's proposal is excluded (the default sanction).
// The author sees who sent their ranking while voting and, once published, that the proposal is
// out of the ranking because its owner did not evaluate; a visitor only sees it without position.
test('[RES-09][RES-05][VOT-10][DEC-28][DEC-29] a visitor sees an excluded proposal only without position, while the author sees who sent their ranking and the author, the admins and its owner see why it is out of the ranking', async ({ page, browser, request }) => {
  const errors = failOnConsoleErrors(page);

  const author = await apiAccount(request, 'Autora Resultados', false);
  const { eventId, participants } = await eventInVoting(request, author);
  await sendRanking(request, eventId, participants[0]);
  await sendRanking(request, eventId, participants[1]);
  const excluded = participants[2];

  await page.goto('/login');
  await page.getByLabel('Email').fill(author.email);
  await page.getByLabel('Contraseña').fill('e2e-password-123');
  await page.getByRole('button', { name: 'Iniciar sesión' }).click();
  await expect(page).toHaveURL(/\/events$/);

  // While voting, the author sees in the management who sent their ranking (VOT-10).
  await page.goto(`/events/${eventId}/manage`);
  const table = page.getByRole('table', { name: 'Participantes del evento' });
  await expect(table.getByText('✓ Enviado')).toHaveCount(2);
  await expect(table.getByRole('row').filter({ hasText: excluded.name }).getByText('Pendiente')).toBeVisible();

  const published = await request.patch(`${apiURL}/api/v1/events/${eventId}/stage`, {
    headers: { Authorization: `Bearer ${author.token}` },
    data: { stage: 'results' },
  });
  expect(published.status()).toBe(200);

  // The author sees why the proposal is out of the ranking.
  await page.goto(`/events/${eventId}/manage`);
  await expect(page.getByText('Fuera del ranking', { exact: true })).toBeVisible();
  await expect(page.getByText(`${excluded.name} · propuesta-3.txt`)).toBeVisible();
  await expect(page.getByText('Sin posición', { exact: true })).toHaveCount(0);
  await expect(page.getByText('3 participantes · 4 evaluaciones', { exact: true })).toBeVisible();
  await capture(page, 'results-author');
  expect(errors, 'console errors of the author').toEqual([]);

  // A visitor without a session only sees it without position, like one nobody evaluated.
  const visitorContext = await browser.newContext();
  const visitor = await visitorContext.newPage();
  const visitorErrors = failOnConsoleErrors(visitor);
  await visitor.goto(`/events/${eventId}`);
  await expect(visitor.getByText('Sin posición', { exact: true })).toBeVisible();
  await expect(visitor.getByText('Esta propuesta no tiene posición en el ranking.')).toBeVisible();
  await expect(visitor.getByText(`${excluded.name} · propuesta-3.txt`)).toBeVisible();
  await expect(visitor.getByText('Fuera del ranking', { exact: true })).toHaveCount(0);
  await expect(visitor.getByText('Sin evaluaciones', { exact: true })).toHaveCount(0);
  // Without the total of evaluations: it would tell the votes the proposal without position got (DEC-29).
  await expect(visitor.getByText('3 participantes', { exact: true })).toBeVisible();
  await expect(visitor.getByText(/participantes · \d+ evaluaci/)).toHaveCount(0);
  await expect(visitor.getByRole('list', { name: 'Ranking final' }).getByRole('listitem')).toHaveCount(2);
  await capture(visitor, 'results-visitor');
  expect(visitorErrors, 'console errors of the visitor').toEqual([]);
  await visitorContext.close();

  // The owner of the excluded proposal sees it out of the ranking because they did not evaluate,
  // and an admin sees why, like the author.
  const seen = [
    { who: 'owner', email: excluded.email, password: 'e2e-password-123', shot: 'results-owner' },
    { who: 'admin', email: 'admin.e2e@openparallax.test', password: 'e2e-password-123', shot: 'results-admin' },
  ];
  for (const viewer of seen) {
    const context = await browser.newContext();
    const viewerPage = await context.newPage();
    const viewerErrors = failOnConsoleErrors(viewerPage);
    await viewerPage.goto('/login');
    await viewerPage.getByLabel('Email').fill(viewer.email);
    await viewerPage.getByLabel('Contraseña').fill(viewer.password);
    await viewerPage.getByRole('button', { name: 'Iniciar sesión' }).click();
    await expect(viewerPage).not.toHaveURL(/\/login$/);
    await viewerPage.goto(`/events/${eventId}`);
    await expect(viewerPage.getByText('Fuera del ranking', { exact: true })).toBeVisible();
    await expect(
      viewerPage.getByText('Quien presentó esta propuesta no completó su evaluación, así que quedó fuera del ranking.')
    ).toBeVisible();
    const row = viewer.who === 'owner' ? `${excluded.name} · propuesta-3.txt (Tú)` : `${excluded.name} · propuesta-3.txt`;
    await expect(viewerPage.getByText(row, { exact: true })).toBeVisible();
    await expect(viewerPage.getByText('Sin posición', { exact: true })).toHaveCount(0);
    await capture(viewerPage, viewer.shot);
    expect(viewerErrors, `console errors of the ${viewer.who}`).toEqual([]);
    await context.close();
  }
});
