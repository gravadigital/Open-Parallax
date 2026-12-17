import { expect, test, type APIRequestContext, type Page } from './fixtures';
import { apiURL } from './accounts';

const screenshotsDir = process.env.SCREENSHOTS_DIR ?? '../../../reports/screenshots';
const mailpitURL = process.env.MAILPIT_URL ?? 'http://localhost:8025';

// A console error is a failure, except the ones listed as expected.
function failOnConsoleErrors(page: Page, expected: RegExp[] = []): string[] {
  const errors: string[] = [];
  page.on('console', (msg) => {
    if (msg.type() === 'error' && !expected.some((re) => re.test(msg.text()))) errors.push(msg.text());
  });
  page.on('pageerror', (err) => errors.push(err.message));
  return errors;
}

// Google's window is replaced by a script that hands the web a token of the fake Google
// (`e2e:{sub}:{email}:{name}`), as in google-link.spec.ts; the web and the api are the real ones.
async function signInWithGoogleAs(page: Page, token: string): Promise<void> {
  await page.route('https://accounts.google.com/gsi/client*', (route) =>
    route.fulfill({
      contentType: 'application/javascript',
      body: `window.google = { accounts: { oauth2: { initTokenClient: (cfg) => ({
        requestAccessToken: () => cfg.callback({ access_token: ${JSON.stringify(token)} }),
      }) } } };`,
    })
  );
  await page.goto('/login?next=%2Fevents');
  await page.getByRole('button', { name: 'Continuar con Google' }).click();
}

/** The token of the newest recovery link sent to the email. */
async function recoveryToken(request: APIRequestContext, email: string): Promise<string> {
  const deadline = Date.now() + 30_000;
  for (;;) {
    const search = await request.get(`${mailpitURL}/api/v1/search?query=${encodeURIComponent(`to:"${email}"`)}`);
    const messages = ((await search.json()).messages ?? []) as Array<{ ID: string; Subject: string }>;
    const m = messages.find((msg) => msg.Subject.includes('Recuperación de contraseña'));
    if (m) {
      const text = ((await (await request.get(`${mailpitURL}/api/v1/message/${m.ID}`)).json()).Text ?? '') as string;
      const match = text.match(/reset-password\?token=([0-9a-f]+)/);
      if (match) return match[1];
    }
    if (Date.now() > deadline) throw new Error(`no recovery email to ${email} in Mailpit`);
    await new Promise((r) => setTimeout(r, 500));
  }
}

test('[ACC-16][ACC-E11] the owner of a recovered account who leaves the name step is asked again, with Google and with a password, and a name in use is refused', async ({
  browser,
  request,
}) => {
  // Someone registered the owner's email, without verifying it.
  const stamp = Date.now();
  const email = `recuperada-${stamp}@example.com`;
  expect((await request.post(`${apiURL}/api/v1/users`, { data: { name: 'Ocupante', email, password: 'e2e-password-123' } })).status()).toBe(201);
  // Another account takes a name with Google.
  const taken = `Tomado ${stamp}`;
  const takenSignUp = await request.post(`${apiURL}/api/v1/auth/google/register`, {
    data: { token: `e2e:taken-${stamp}:tomado-${stamp}@example.com:${taken}`, username: taken },
  });
  expect(takenSignUp.status()).toBe(201);
  const ownerToken = `e2e:owner-${stamp}:${email}:Duena Google ${stamp}`;

  // The owner signs in with Google and leaves the name step without choosing.
  const first = await browser.newContext();
  const firstPage = await first.newPage();
  const firstErrors = failOnConsoleErrors(firstPage);
  await signInWithGoogleAs(firstPage, ownerToken);
  await expect(firstPage).toHaveURL(/\/complete-profile$/);
  expect(firstErrors).toEqual([]);
  await first.close();

  // ACC-16: signing in with Google again asks for the name again; ACC-E11: a name in use is refused.
  const again = await browser.newContext();
  const againPage = await again.newPage();
  const againErrors = failOnConsoleErrors(againPage, [/status of 409/, /Username is already in use/]);
  await signInWithGoogleAs(againPage, ownerToken);
  await expect(againPage).toHaveURL(/\/complete-profile$/);
  await expect(againPage.getByRole('heading', { level: 1, name: 'Elige tu nombre' })).toBeVisible();
  await againPage.getByLabel(/^Nombre/).fill(taken);
  await againPage.getByRole('button', { name: 'Continuar' }).click();
  await expect(againPage.getByText('Ese nombre ya está en uso. Prueba con otro.')).toBeVisible();
  await expect(againPage).toHaveURL(/\/complete-profile$/);
  await againPage.setViewportSize({ width: 1280, height: 800 });
  await againPage.screenshot({ path: `${screenshotsDir}/719/recovered-account-name-taken-desktop.png`, fullPage: true });
  await againPage.setViewportSize({ width: 390, height: 844 });
  await againPage.screenshot({ path: `${screenshotsDir}/719/recovered-account-name-taken-phone.png`, fullPage: true });
  expect(againErrors).toEqual([]);
  await again.close();

  // The owner defines a password with the recovery link (ACC-06) and signs in with it: the name is
  // still to choose, so the same step comes first; with the name chosen, the owner enters with it.
  expect((await request.post(`${apiURL}/api/v1/users/forgot-password`, { data: { email } })).status()).toBe(200);
  const reset = await request.post(`${apiURL}/api/v1/users/reset-password`, {
    data: { token: await recoveryToken(request, email), password: 'clave-de-la-duena' },
  });
  expect(reset.status()).toBe(200);
  const withPassword = await browser.newContext({ viewport: { width: 1280, height: 800 } });
  const page = await withPassword.newPage();
  const errors = failOnConsoleErrors(page);
  await page.goto('/login?next=%2Fevents');
  await page.getByLabel(/^Email/).fill(email);
  await page.getByLabel(/^Contraseña/).fill('clave-de-la-duena');
  await page.getByRole('button', { name: 'Iniciar sesión' }).click();
  await expect(page).toHaveURL(/\/complete-profile$/);
  await expect(page.getByLabel(/^Nombre/)).toHaveValue('');
  await expect(page.getByText('Ocupante')).toHaveCount(0);
  const chosen = `Duena Clave ${stamp}`;
  await page.getByLabel(/^Nombre/).fill(chosen);
  await page.getByRole('button', { name: 'Continuar' }).click();
  await expect(page).toHaveURL(/\/events$/);
  await expect(page.getByText(chosen).first()).toBeVisible();
  await expect(page.getByText('Ocupante')).toHaveCount(0);
  expect(errors).toEqual([]);
  await withPassword.close();
});
