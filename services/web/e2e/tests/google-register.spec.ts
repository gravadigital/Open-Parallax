import { expect, test, type Page } from './fixtures';

const apiURL = process.env.API_URL ?? 'http://localhost:8080';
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

// Google's window is replaced as in google-link.spec.ts (testing.md): the web gets a token of the
// fake Google (`e2e:{sub}:{email}:{name}`) and everything after it is the real thing.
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

async function screenshots(page: Page, name: string): Promise<void> {
  await page.setViewportSize({ width: 1280, height: 800 });
  await page.screenshot({ path: `${screenshotsDir}/741/${name}-desktop.png`, fullPage: true });
  await page.setViewportSize({ width: 390, height: 844 });
  await page.screenshot({ path: `${screenshotsDir}/741/${name}-phone.png`, fullPage: true });
}

test('[ACC-E15] the email gets an account while the new Google user chooses a name: the web says so with the text of the password register', async ({
  page,
  request,
}) => {
  const email = `google-tarde-${Date.now()}@example.com`;
  const errors = failOnConsoleErrors(page, [/status of 409/, /User with this email already exists/]);
  await signInWithGoogleAs(page, `e2e:late-${Date.now()}:${email}:Nueva Persona`);
  await expect(page).toHaveURL(/\/complete-profile$/);

  // Meanwhile, someone creates an account with that email and a password.
  const signUp = await request.post(`${apiURL}/api/v1/users`, {
    data: { name: 'Con Contrasena', email, password: 'e2e-password-123' },
  });
  expect(signUp.status()).toBe(201);

  await page.getByLabel(/^Nombre/).fill(`Nueva Persona ${Date.now()}`);
  await page.getByRole('button', { name: 'Continuar' }).click();
  await expect(page.getByRole('alert')).toHaveText(
    'Ya hay una cuenta con este email. Inicia sesión o recupera tu contraseña.'
  );
  await expect(page).toHaveURL(/\/complete-profile$/);
  await screenshots(page, 'complete-profile-email-taken');
  expect(errors).toEqual([]);
});

test('[ACC-E29] the Google identity gets an account with another email while the new Google user chooses a name: the web asks to sign in', async ({
  page,
  request,
}) => {
  const sub = `taken-${Date.now()}`;
  const errors = failOnConsoleErrors(page, [/status of 409/, /An account with this Google identity already exists/]);
  await signInWithGoogleAs(page, `e2e:${sub}:google-nueva-${Date.now()}@example.com:Nueva Persona`);
  await expect(page).toHaveURL(/\/complete-profile$/);

  // Meanwhile, the same Google identity gets an account with another email.
  const other = await request.post(`${apiURL}/api/v1/auth/google/register`, {
    data: { token: `e2e:${sub}:google-otra-${Date.now()}@example.com:Otra`, username: `Otra ${Date.now()}` },
  });
  expect(other.status()).toBe(201);

  await page.getByLabel(/^Nombre/).fill(`Nueva Persona ${Date.now()}`);
  await page.getByRole('button', { name: 'Continuar' }).click();
  await expect(page.getByRole('alert')).toHaveText('Inicia sesión para continuar.');
  await expect(page).toHaveURL(/\/complete-profile$/);
  await screenshots(page, 'complete-profile-google-identity-taken');
  expect(errors).toEqual([]);
});

test('[ACC-E11] a new Google user who chooses a name another account uses is told so and stays on the step', async ({
  page,
  request,
}) => {
  const taken = `Nombre Tomado ${Date.now()}`;
  const other = await request.post(`${apiURL}/api/v1/auth/google/register`, {
    data: { token: `e2e:tomado-${Date.now()}:tomado-${Date.now()}@example.com:${taken}`, username: taken },
  });
  expect(other.status()).toBe(201);

  const errors = failOnConsoleErrors(page, [/status of 409/, /Username is already in use/]);
  await signInWithGoogleAs(page, `e2e:nueva-${Date.now()}:google-nueva-${Date.now()}@example.com:Nueva Persona`);
  await expect(page).toHaveURL(/\/complete-profile$/);
  await page.getByLabel(/^Nombre/).fill(taken);
  await page.getByRole('button', { name: 'Continuar' }).click();
  await expect(page.getByText('Ese nombre ya está en uso. Prueba con otro.')).toBeVisible();
  await expect(page).toHaveURL(/\/complete-profile$/);
  expect(errors).toEqual([]);
});
