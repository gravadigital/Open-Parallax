import { expect, test, type APIRequestContext, type Page } from './fixtures';
import { apiAccount, apiURL } from './accounts';

const screenshotsDir = process.env.SCREENSHOTS_DIR ?? '../../../reports/screenshots';

// A console error is a failure, except the ones listed as expected.
function failOnConsoleErrors(page: Page): string[] {
  const errors: string[] = [];
  page.on('console', (msg) => {
    if (msg.type() === 'error') errors.push(msg.text());
  });
  page.on('pageerror', (err) => errors.push(err.message));
  return errors;
}

const day = (offset: number) => new Date(Date.now() + offset * 86_400_000).toISOString().slice(0, 10);

// An event in participation with the participant registered, set up through the api: the actor
// under test is the participant, in the browser.
async function registeredInEvent(request: APIRequestContext, participantToken: string): Promise<string> {
  const organizer = await apiAccount(request, 'Organizadora Archivo', false);
  const headers = { Authorization: `Bearer ${organizer.token}` };
  const created = await request.post(`${apiURL}/api/v1/events`, {
    headers,
    data: {
      name: `Archivo de la propuesta ${Date.now()}`,
      description: 'Evento del test end to end del tipo y el nombre del archivo de la propuesta.',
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
  const registered = await request.post(`${apiURL}/api/v1/events/${eventId}/register`, {
    headers: { Authorization: `Bearer ${participantToken}` },
  });
  expect(registered.status()).toBe(201);
  return eventId;
}

// A participant picks a file whose name is too long: the web refuses it before uploading. Then a
// PDF the browser gives no type: the web declares the type of its extension and the api accepts it.
test('[INS-E11][INS-13][INS-05] the web refuses a name of more than 255 characters, and uploads a file without a type declaring the type of its extension', async ({ page, request }) => {
  const participant = await apiAccount(request, 'Participante Archivo');
  const eventId = await registeredInEvent(request, participant.token);
  const errors = failOnConsoleErrors(page);
  const uploads: string[] = [];
  page.on('request', (r) => {
    if (r.url().includes('/attachment') && r.method() === 'POST') uploads.push(r.url());
  });

  await page.goto('/login');
  await page.getByLabel('Email').fill(participant.email);
  await page.getByLabel('Contraseña').fill('e2e-password-123');
  await page.getByRole('button', { name: 'Iniciar sesión' }).click();
  await expect(page).toHaveURL(/\/events$/);
  await page.goto(`/events/${eventId}`);
  await expect(page.getByRole('heading', { level: 2, name: 'Sube tu propuesta' })).toBeVisible();

  const longName = `${'ñ'.repeat(252)}.pdf`;
  const pdf = Buffer.from('%PDF-1.7\n%\xe2\xe3\xcf\xd3\n1 0 obj\n<<>>\nendobj\n', 'latin1');
  await page.getByLabel(/Arrastra tu archivo/).setInputFiles({ name: longName, mimeType: 'application/pdf', buffer: pdf });
  await expect(page.getByRole('alert')).toHaveText('El nombre del archivo es demasiado largo. Usa uno de hasta 255 caracteres.');
  await expect(page.getByRole('button', { name: 'Enviar propuesta' })).toBeDisabled();

  await page.setViewportSize({ width: 1280, height: 900 });
  await page.screenshot({ path: `${screenshotsDir}/742/event-detail-name-too-long-desktop.png`, fullPage: true });
  await page.setViewportSize({ width: 390, height: 844 });
  await expect(page.getByRole('alert')).toBeVisible();
  await page.screenshot({ path: `${screenshotsDir}/742/event-detail-name-too-long-phone.png`, fullPage: true });
  expect(uploads, 'the long name never reached the api').toEqual([]);

  // No type from the browser, as with a DOCX on a system without the type table. Playwright's
  // setInputFiles guesses a type from the name, so the file is built in the page with an empty type.
  const typeInInput = await page.getByLabel(/Arrastra tu archivo/).evaluate((input: HTMLInputElement, bytes: number[]) => {
    const file = new File([new Uint8Array(bytes)], 'propuesta.pdf', { type: '' });
    const transfer = new DataTransfer();
    transfer.items.add(file);
    input.files = transfer.files;
    const type = input.files[0].type;
    input.dispatchEvent(new Event('change', { bubbles: true }));
    return type;
  }, Array.from(pdf));
  expect(typeInInput, 'the browser gives the file no type').toBe('');
  await expect(page.getByText('propuesta.pdf')).toBeVisible();
  const response = page.waitForResponse((r) => r.url().includes('/attachment') && r.request().method() === 'POST');
  await page.getByRole('button', { name: 'Enviar propuesta' }).click();
  const uploaded = await response;
  expect(uploaded.request().postDataBuffer()?.toString('latin1')).toContain('Content-Type: application/pdf');
  expect(uploaded.status()).toBe(201);
  expect((await uploaded.json()).data.mime_type).toBe('application/pdf');
  await expect(page.getByRole('heading', { level: 2, name: 'Tu propuesta está enviada' })).toBeVisible();

  expect(errors, 'console errors').toEqual([]);
});
