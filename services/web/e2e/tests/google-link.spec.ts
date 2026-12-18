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

// Google's window cannot be driven end to end (testing.md): its script is replaced by one that hands
// the web the access token the fake Google of docker-compose.test.yml understands
// (`e2e:{sub}:{email}:{name}`). Everything after it — the web, the api and its check against the
// fake Google — is the real thing.
async function signInWithGoogleAs(page: Page, token: string, from = '/login?next=%2Fevents'): Promise<void> {
  await page.route('https://accounts.google.com/gsi/client*', (route) =>
    route.fulfill({
      contentType: 'application/javascript',
      body: `window.google = { accounts: { oauth2: { initTokenClient: (cfg) => ({
        requestAccessToken: () => cfg.callback({ access_token: ${JSON.stringify(token)} }),
      }) } } };`,
    })
  );
  await page.goto(from);
  await page.getByRole('button', { name: 'Continuar con Google' }).click();
}

test('[ACC-04][ACC-12][ACC-16][ACC-E4][ACC-E16] the owner of the email signs in with Google: chooses a name of their own, the password goes and the web says so; another Google identity is refused, in the login and in the register', async ({
  browser,
  request,
}) => {
  // Someone registered the owner's email with a password.
  const email = `duena-${Date.now()}@example.com`;
  const signUp = await request.post(`${apiURL}/api/v1/users`, {
    data: { name: 'Ocupante', email, password: 'e2e-password-123' },
  });
  expect(signUp.status()).toBe(201);

  // ACC-16: the email was not verified, so its name was the other person's: the owner chooses one
  // first, in the step of a new Google account, with the Google name proposed and the old one nowhere.
  const ownerContext = await browser.newContext();
  const owner = await ownerContext.newPage();
  const ownerErrors = failOnConsoleErrors(owner);
  const googleName = `Duena Google ${Date.now()}`;
  await signInWithGoogleAs(owner, `e2e:owner-${Date.now()}:${email}:${googleName}`);
  await expect(owner).toHaveURL(/\/complete-profile$/);
  await expect(owner.getByRole('heading', { level: 1, name: 'Elige tu nombre' })).toBeVisible();
  const nameField = owner.getByLabel(/^Nombre/);
  await expect(nameField).toHaveValue(googleName);
  await expect(owner.getByText('Ocupante')).toHaveCount(0);
  await expect(owner.getByText('Tu cuenta ahora entra con Google.')).toHaveCount(0);
  await owner.setViewportSize({ width: 1280, height: 800 });
  await owner.screenshot({ path: `${screenshotsDir}/719/recovered-account-name-desktop.png`, fullPage: true });
  await owner.setViewportSize({ width: 390, height: 844 });
  await owner.screenshot({ path: `${screenshotsDir}/719/recovered-account-name-phone.png`, fullPage: true });

  // ACC-12: with the name chosen, the owner lands where they were going, with the notice.
  const chosenName = `Duena Real ${Date.now()}`;
  await owner.setViewportSize({ width: 1280, height: 800 });
  await nameField.fill(chosenName);
  await owner.getByRole('button', { name: 'Continuar' }).click();
  await expect(owner).toHaveURL(/\/events$/);
  await expect(owner.getByText(chosenName).first()).toBeVisible();
  await expect(owner.getByText('Ocupante')).toHaveCount(0);
  const notice = owner.getByRole('status').filter({ hasText: 'Tu cuenta ahora entra con Google.' });
  await expect(notice).toBeVisible();
  await expect(notice).toContainText('Si quieres usar también una contraseña, créala con «¿La olvidaste?».');
  await owner.setViewportSize({ width: 1280, height: 800 });
  await owner.screenshot({ path: `${screenshotsDir}/645/google-link-notice-desktop.png` });
  await owner.setViewportSize({ width: 390, height: 844 });
  await owner.screenshot({ path: `${screenshotsDir}/645/google-link-notice-phone.png` });
  await owner.getByRole('button', { name: 'Entendido' }).click();
  await expect(notice).toBeHidden();
  // A reload does not repeat it.
  await owner.reload();
  await expect(owner.getByText('Tu cuenta ahora entra con Google.')).toHaveCount(0);
  expect(ownerErrors).toEqual([]);
  await ownerContext.close();

  // The password that was set no longer signs in (ACC-E4), as whoever set it would try in the web:
  // the same notice as a wrong password, without saying the account is Google's.
  const squatterContext = await browser.newContext();
  const squatter = await squatterContext.newPage();
  await squatter.goto('/login');
  await squatter.getByLabel(/^Email/).fill(email);
  await squatter.getByLabel(/^Contraseña/).fill('e2e-password-123');
  await squatter.getByRole('button', { name: 'Iniciar sesión' }).click();
  await expect(squatter.getByRole('alert')).toHaveText(
    'El correo o la contraseña no son correctos. Si entras con Google o aún no tienes contraseña, usa Google o «¿La olvidaste?».'
  );
  await squatter.setViewportSize({ width: 1280, height: 800 });
  await squatter.screenshot({ path: `${screenshotsDir}/643/login-invalid-credentials-desktop.png`, fullPage: true });
  await squatter.setViewportSize({ width: 390, height: 844 });
  await squatter.screenshot({ path: `${screenshotsDir}/643/login-invalid-credentials-phone.png`, fullPage: true });
  await squatterContext.close();

  // ACC-E16: another Google identity with the same email does not enter and is told why.
  const otherContext = await browser.newContext();
  const other = await otherContext.newPage();
  // The api client logs every failed request; the browser logs the 409 response.
  const otherErrors = failOnConsoleErrors(other, [/status of 409/, /The account of this email is linked to another Google account/]);
  await signInWithGoogleAs(other, `e2e:other-${Date.now()}:${email}:Otra`);
  await expect(other.getByRole('alert')).toHaveText(
    'Este email ya tiene cuenta con otra cuenta de Google. Ingresa con esa cuenta o con tu contraseña.'
  );
  await expect(other).toHaveURL(/\/login/);
  await other.setViewportSize({ width: 1280, height: 800 });
  await other.screenshot({ path: `${screenshotsDir}/645/login-google-identity-mismatch-desktop.png`, fullPage: true });
  await other.setViewportSize({ width: 390, height: 844 });
  await other.screenshot({ path: `${screenshotsDir}/645/login-google-identity-mismatch-phone.png`, fullPage: true });
  expect(otherErrors).toEqual([]);
  await otherContext.close();

  // The register screen signs in with Google through the same flow, and refuses it the same way.
  const registerContext = await browser.newContext();
  const register = await registerContext.newPage();
  const registerErrors = failOnConsoleErrors(register, [/status of 409/, /The account of this email is linked to another Google account/]);
  await signInWithGoogleAs(register, `e2e:other-${Date.now()}:${email}:Otra`, '/register');
  await expect(register.getByRole('alert')).toHaveText(
    'Este email ya tiene cuenta con otra cuenta de Google. Ingresa con esa cuenta o con tu contraseña.'
  );
  await expect(register).toHaveURL(/\/register/);
  await register.setViewportSize({ width: 1280, height: 800 });
  await register.screenshot({ path: `${screenshotsDir}/645/register-google-identity-mismatch-desktop.png`, fullPage: true });
  await register.setViewportSize({ width: 390, height: 844 });
  await register.screenshot({ path: `${screenshotsDir}/645/register-google-identity-mismatch-phone.png`, fullPage: true });
  expect(registerErrors).toEqual([]);
  await registerContext.close();
});
