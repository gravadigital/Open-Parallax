import { expect, test, type APIRequestContext, type Page } from './fixtures';
import { apiAccount, apiURL, type Account } from './accounts';

const screenshotsDir = process.env.SCREENSHOTS_DIR ?? '../../../reports/screenshots';

const day = (offset: number) => new Date(Date.now() + offset * 86_400_000).toISOString().slice(0, 10);

async function capture(page: Page, name: string): Promise<void> {
  await page.setViewportSize({ width: 1280, height: 900 });
  await page.screenshot({ path: `${screenshotsDir}/656/${name}-desktop.png`, fullPage: true });
  await page.setViewportSize({ width: 390, height: 844 });
  await page.screenshot({ path: `${screenshotsDir}/656/${name}-phone.png`, fullPage: true });
}

/**
 * The main case of the paper's reference tests (#656), set up through the api: four participants
 * a, b, c and d with one proposal each and m = 3, so everyone ranks the other three. With the
 * thresholds 0.9 and 0.5, a and d are bad evaluators: G is computed from b and c only, B and C tie,
 * and both move up from the same place, so they share the 1st place in G′; A is 3rd and D 4th.
 */
async function eventWithSharedPlaces(request: APIRequestContext): Promise<{ eventId: string; names: string[] }> {
  const author = await apiAccount(request, 'Autora Empates', false);
  const headers = { Authorization: `Bearer ${author.token}` };
  const created = await request.post(`${apiURL}/api/v1/events`, {
    headers,
    data: {
      name: `Empates ${Date.now()}`,
      description: 'Evento del test end to end de las posiciones compartidas.',
      start_date: day(1),
      end_date: day(2),
      max_participants: 10,
    },
  });
  expect(created.status()).toBe(201);
  const eventId = (await created.json()).event.id as string;
  expect((await request.patch(`${apiURL}/api/v1/events/${eventId}/stage`, { headers, data: { stage: 'participation', estimated_end_date: day(7) } })).status()).toBe(200);

  const people: Account[] = [];
  const proposals: string[] = [];
  const names: string[] = [];
  for (const letter of ['A', 'B', 'C', 'D']) {
    const name = `Empate ${letter} ${Date.now()}`;
    const account = await apiAccount(request, name);
    const registered = await request.post(`${apiURL}/api/v1/events/${eventId}/register`, { headers: { Authorization: `Bearer ${account.token}` } });
    expect(registered.status()).toBe(201);
    const participantId = (await registered.json()).data.participant_id as string;
    const uploaded = await request.post(`${apiURL}/api/v1/events/${eventId}/participant/${participantId}/attachment`, {
      headers: { Authorization: `Bearer ${account.token}` },
      multipart: { file: { name: `propuesta-${letter}.txt`, mimeType: 'text/plain', buffer: Buffer.from(`Propuesta ${letter}`) } },
    });
    expect(uploaded.status()).toBe(201);
    people.push({ ...account, id: participantId });
    proposals.push((await uploaded.json()).data.id as string);
    names.push(name);
  }

  const voting = await request.patch(`${apiURL}/api/v1/events/${eventId}/stage`, {
    headers,
    data: {
      stage: 'voting',
      estimated_end_date: day(14),
      voting_config: { attachments_per_evaluator: 3, quality_good_threshold: 0.9, quality_bad_threshold: 0.5 },
    },
  });
  expect(voting.status()).toBe(200);

  // a ranks B, C, D; b ranks A, C, D; c ranks A, B, D; d ranks C, A, B.
  const orders = [[1, 2, 3], [0, 2, 3], [0, 1, 3], [2, 0, 1]];
  for (const [i, order] of orders.entries()) {
    const p = people[i];
    const ph = { Authorization: `Bearer ${p.token}` };
    const got = await request.get(`${apiURL}/api/v1/events/${eventId}/participants/${p.id}/assignment`, { headers: ph });
    expect(got.status()).toBe(200);
    const { assignment } = await got.json();
    const sent = await request.post(`${apiURL}/api/v1/events/${eventId}/participants/${p.id}/ranking-votes`, {
      headers: ph,
      data: { assignment_id: assignment.id, rankings: order.map((owner, pos) => ({ attachment_id: proposals[owner], rank: pos + 1 })) },
    });
    expect(sent.status()).toBe(201);
  }
  expect((await request.patch(`${apiURL}/api/v1/events/${eventId}/stage`, { headers, data: { stage: 'results' } })).status()).toBe(200);
  return { eventId, names };
}

test('[RES-14][RES-04] the results page shows each proposal its place in G′, the same for the proposals that share it', async ({ page, request }) => {
  const errors: string[] = [];
  page.on('console', (msg) => {
    if (msg.type() === 'error') errors.push(msg.text());
  });
  page.on('pageerror', (err) => errors.push(err.message));

  const { eventId, names } = await eventWithSharedPlaces(request);

  await page.goto(`/events/${eventId}`);
  const ranking = page.getByRole('list', { name: 'Ranking final' });
  const items = ranking.getByRole('listitem');
  await expect(items).toHaveCount(4);
  const rows: Array<[string, string]> = [];
  for (let i = 0; i < 4; i += 1) {
    const item = items.nth(i);
    rows.push([(await item.locator('.vt-event-results__position').textContent()) ?? '', (await item.textContent()) ?? '']);
  }
  expect(rows.map(([position]) => position)).toEqual(['1', '1', '3', '4']);
  const holder = (name: string) => rows.find(([, text]) => text.includes(name))?.[0];
  expect([holder(names[0]), holder(names[1]), holder(names[2]), holder(names[3])]).toEqual(['3', '1', '1', '4']);
  await capture(page, 'results-shared-places');
  expect(errors, 'console errors').toEqual([]);
});
