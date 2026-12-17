import { expect, test, type APIRequestContext, type Page } from './fixtures';
import type { Browser } from '@playwright/test';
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

/** Someone registers the owner's email with a password, without verifying it. */
async function squattedEmail(request: APIRequestContext, label: string): Promise<string> {
  const email = `${label}-${Date.now()}@example.com`;
  const signUp = await request.post(`${apiURL}/api/v1/users`, { data: { name: 'Ocupante', email, password: 'e2e-password-123' } });
  expect(signUp.status()).toBe(201);
  return email;
}

/** The owner signs in with Google, reaches the name step and leaves it without choosing. */
async function signInAndLeave(browser: Browser, ownerToken: string): Promise<void> {
  const context = await browser.newContext();
  const page = await context.newPage();
  const errors = failOnConsoleErrors(page);
  await signInWithGoogleAs(page, ownerToken);
  await expect(page).toHaveURL(/\/complete-profile$/);
  expect(errors).toEqual([]);
  await context.close();
}

test('[ACC-16][ACC-12][ACC-E11] the owner who leaves the name step is asked again on the next Google sign-in, a name in use is refused, and the notice comes after the name', async ({
  browser,
  request,
}) => {
  const stamp = Date.now();
  const email = await squattedEmail(request, 'recuperada');
  // Another account takes a name with Google.
  const taken = `Tomado ${stamp}`;
  const takenSignUp = await request.post(`${apiURL}/api/v1/auth/google/register`, {
    data: { token: `e2e:taken-${stamp}:tomado-${stamp}@example.com:${taken}`, username: taken },
  });
  expect(takenSignUp.status()).toBe(201);
  const ownerToken = `e2e:owner-${stamp}:${email}:Duena Google ${stamp}`;
  await signInAndLeave(browser, ownerToken);

  // ACC-16: signing in with Google again asks for the name again; ACC-E11: a name in use is refused.
  const context = await browser.newContext({ viewport: { width: 1280, height: 800 } });
  const page = await context.newPage();
  const errors = failOnConsoleErrors(page, [/status of 409/, /Username is already in use/]);
  await signInWithGoogleAs(page, ownerToken);
  await expect(page).toHaveURL(/\/complete-profile$/);
  await expect(page.getByRole('heading', { level: 1, name: 'Elige tu nombre' })).toBeVisible();
  await expect(page.getByText('Tu cuenta ahora entra con Google.')).toHaveCount(0);
  await page.getByLabel(/^Nombre/).fill(taken);
  await page.getByRole('button', { name: 'Continuar' }).click();
  await expect(page.getByText('Ese nombre ya está en uso. Prueba con otro.')).toBeVisible();
  await expect(page).toHaveURL(/\/complete-profile$/);
  await page.screenshot({ path: `${screenshotsDir}/719/recovered-account-name-taken-desktop.png`, fullPage: true });
  await page.setViewportSize({ width: 390, height: 844 });
  await page.screenshot({ path: `${screenshotsDir}/719/recovered-account-name-taken-phone.png`, fullPage: true });
  await page.setViewportSize({ width: 1280, height: 800 });

  // ACC-12: with a free name chosen on this later entry, the owner arrives with it and the notice.
  const chosen = `Duena Real ${stamp}`;
  await page.getByLabel(/^Nombre/).fill(chosen);
  await page.getByRole('button', { name: 'Continuar' }).click();
  await expect(page).toHaveURL(/\/events$/);
  await expect(page.getByText(chosen).first()).toBeVisible();
  await expect(page.getByRole('status').filter({ hasText: 'Tu cuenta ahora entra con Google.' })).toBeVisible();
  expect(errors).toEqual([]);
  await context.close();
});

test('[ACC-16] the owner who leaves the name step and then signs in with a password defined with the recovery link is asked for the name first', async ({
  browser,
  request,
}) => {
  const stamp = Date.now();
  const email = await squattedEmail(request, 'recuperada-clave');
  await signInAndLeave(browser, `e2e:owner-clave-${stamp}:${email}:Duena Google ${stamp}`);

  // The owner defines a password with the recovery link (ACC-06) and signs in with it.
  expect((await request.post(`${apiURL}/api/v1/users/forgot-password`, { data: { email } })).status()).toBe(200);
  const reset = await request.post(`${apiURL}/api/v1/users/reset-password`, {
    data: { token: await recoveryToken(request, email), password: 'clave-de-la-duena' },
  });
  expect(reset.status()).toBe(200);
  const context = await browser.newContext({ viewport: { width: 1280, height: 800 } });
  const page = await context.newPage();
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
  // The account now has a password: the Google notice does not apply.
  await expect(page.getByText('Tu cuenta ahora entra con Google.')).toHaveCount(0);
  expect(errors).toEqual([]);
  await context.close();
});
