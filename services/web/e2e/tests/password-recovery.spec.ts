import { expect, test, type APIRequestContext, type Page } from './fixtures';
import { apiAccount } from './accounts';

const screenshotsDir = process.env.SCREENSHOTS_DIR ?? '../../../reports/screenshots';
const mailpitURL = process.env.MAILPIT_URL ?? 'http://localhost:8025';

function failOnConsoleErrors(page: Page): string[] {
  const errors: string[] = [];
  page.on('console', (msg) => {
    if (msg.type() === 'error') errors.push(msg.text());
  });
  page.on('pageerror', (err) => errors.push(err.message));
  return errors;
}

/** Waits for the password recovery email to the address and returns its plain text. */
async function recoveryEmail(request: APIRequestContext, email: string): Promise<string> {
  const deadline = Date.now() + 30_000;
  for (;;) {
    const search = await request.get(`${mailpitURL}/api/v1/search?query=${encodeURIComponent(`to:"${email}"`)}`);
    const messages = ((await search.json()).messages ?? []) as Array<{ ID: string; Subject: string }>;
    const m = messages.find((msg) => msg.Subject.includes('Recuperación de contraseña'));
    if (m) return ((await (await request.get(`${mailpitURL}/api/v1/message/${m.ID}`)).json()).Text ?? '') as string;
    if (Date.now() > deadline) throw new Error(`no recovery email to ${email} in Mailpit`);
    await new Promise((r) => setTimeout(r, 500));
  }
}

/** Asks for the recovery link as the user does and returns the time the screen took to answer. */
async function askRecovery(page: Page, email: string): Promise<number> {
  await page.goto('/forgot-password');
  await page.getByLabel(/^Email/).fill(email);
  const started = Date.now();
  await page.getByRole('button', { name: 'Enviar enlace' }).click();
  await expect(page.getByText('Revisa tu email')).toBeVisible();
  const elapsed = Date.now() - started;
  await expect(page.getByText(`Si hay una cuenta con ${email}, te enviamos un enlace.`)).toBeVisible();
  return elapsed;
}

// Whoever asks for a recovery link sees the same screen whether the email has an account or not,
// and the answer does not wait for the email, which arrives afterwards (ACC-05, DEC-24).
test('[ACC-05] asking for the recovery link answers the same, and without waiting, whether the account exists or not', async ({
  page,
  request,
}) => {
  const errors = failOnConsoleErrors(page);
  const account = await apiAccount(request, 'Olvidadiza');
  const unknown = `nadie.${Date.now()}@example.com`;

  const known = await askRecovery(page, account.email);
  await page.setViewportSize({ width: 1280, height: 800 });
  await page.screenshot({ path: `${screenshotsDir}/643/forgot-password-sent-desktop.png`, fullPage: true });
  await page.setViewportSize({ width: 390, height: 844 });
  await page.screenshot({ path: `${screenshotsDir}/643/forgot-password-sent-phone.png`, fullPage: true });

  const absent = await askRecovery(page, unknown);
  // Both answer at once: the email is sent after the answer, not inside it.
  expect(known).toBeLessThan(5_000);
  expect(absent).toBeLessThan(5_000);

  const text = await recoveryEmail(request, account.email);
  expect(text).toMatch(/\/reset-password\?token=[0-9a-f]+/);
  expect(errors).toEqual([]);
});

// A malformed recovery link (cut by a mail client, mistyped) is refused by the api before looking it
// up (ACC-E1), and the web says the link is not valid, as for one that does not exist (ACC-E7).
test('[ACC-E1][ACC-E7] a malformed recovery link says the link is not valid', async ({ page }) => {
  const errors = failOnConsoleErrors(page);
  await page.goto(`/reset-password?token=${'a'.repeat(63)}`);
  await page.getByLabel(/^Nueva contraseña/).fill('secreto123');
  await page.getByLabel(/^Repite la contraseña/).fill('secreto123');
  const answer = page.waitForResponse((res) => res.url().endsWith('/api/v1/users/reset-password'));
  await page.getByRole('button', { name: 'Guardar contraseña' }).click();
  const res = await answer;
  expect(res.status()).toBe(400);
  expect((await res.json()).code).toBe('INVALID_PAYLOAD');

  await expect(page.getByRole('heading', { level: 1, name: 'El enlace no es válido o venció' })).toBeVisible();
  // The browser and the api client log the refused request itself; nothing else may fail.
  const expected = [/status of 400/, /API request failed: \{endpoint: \/api\/v1\/users\/reset-password,/];
  expect(errors.filter((e) => !expected.some((re) => re.test(e)))).toEqual([]);
});
