import { expect, test, type APIRequestContext, type Page } from './fixtures';
import { apiAccount, apiURL } from './accounts';

const screenshotsDir = process.env.SCREENSHOTS_DIR ?? '../../../reports/screenshots';

// The test stack (docker-compose.test.yml) allows this many logins, registrations and recoveries
// per client and minute. The page and the `request` fixture send the test's X-Forwarded-For
// (fixtures.ts), so the requests made here count as the browser's attempts.
const testAccessLimit = 100;

// A console error is a failure, except the ones listed as expected.
function failOnConsoleErrors(page: Page, expected: RegExp[] = []): string[] {
  const errors: string[] = [];
  page.on('console', (msg) => {
    if (msg.type() === 'error' && !expected.some((re) => re.test(msg.text()))) errors.push(msg.text());
  });
  page.on('pageerror', (err) => errors.push(err.message));
  return errors;
}

async function shoot(page: Page, name: string, requirement = '650'): Promise<void> {
  await page.setViewportSize({ width: 1280, height: 900 });
  await page.screenshot({ path: `${screenshotsDir}/${requirement}/${name}-desktop.png`, fullPage: true });
  await page.setViewportSize({ width: 390, height: 844 });
  await page.screenshot({ path: `${screenshotsDir}/${requirement}/${name}-phone.png`, fullPage: true });
  await page.setViewportSize({ width: 1280, height: 900 });
}

// The verification attempts per client and minute: the test stack keeps the product's value.
const verificationLimit = 20;

// Uses the limit of one operation up, as the browser's client, with attempts that fail. The client
// is the test's own, so nothing else spent its attempts of this minute.
async function useUp(request: APIRequestContext, path: string, data: Record<string, string>, status: number, limit = testAccessLimit): Promise<void> {
  for (let i = 0; i <= limit; i++) {
    const r = await request.post(`${apiURL}${path}`, { data });
    if (r.status() === 429) {
      expect((await r.json()).code).toBe('TOO_MANY_REQUESTS');
      expect(Number(r.headers()['retry-after'])).toBeGreaterThanOrEqual(1);
      return;
    }
    expect(r.status()).toBe(status);
  }
  throw new Error(`${path}: ${limit + 1} attempts and none was refused`);
}

// This spec runs after the rest of the suite (project `access-limits` of playwright.config.ts):
// for a minute, this test's client can neither sign in, nor sign up, nor ask to recover; the
// other tests, and the next run of the suite, are clients of their own.
test('[ACC-E25][ACC-E26][ACC-E27] over the attempts per minute, the login, the registration and the recovery say to wait a minute', async ({ page, request }) => {
  const errors = failOnConsoleErrors(page, [
    /status of 429/,
    /API request failed: \{endpoint: \/api\/v1\/users(\/authenticate|\/forgot-password)?,/,
    /Failed to (authenticate|create) user: ApiError: Too many requests/,
  ]);
  const email = `limite.${Date.now()}@example.com`;

  // ACC-E25: the login.
  await useUp(request, '/api/v1/users/authenticate', { email, password: 'not-a-password-1' }, 401);
  await page.goto('/login');
  await page.getByLabel('Email').fill(email);
  await page.getByLabel('Contraseña').fill('e2e-password-123');
  await page.getByRole('button', { name: 'Iniciar sesión' }).click();
  await expect(page.getByRole('alert')).toHaveText('Demasiados intentos. Espera un minuto.');
  await expect(page).toHaveURL(/\/login$/);
  await shoot(page, 'login-too-many-attempts');

  // ACC-E26: the registration.
  await useUp(request, '/api/v1/users', { name: 'Sin email' }, 400);
  await page.goto('/register');
  await page.getByLabel('Nombre completo').fill('Limite E2E');
  await page.getByLabel('Email').fill(email);
  await page.getByPlaceholder('Al menos 8 caracteres').fill('e2e-password-123');
  await page.getByRole('button', { name: 'Crear cuenta' }).click();
  await expect(page.getByRole('alert')).toHaveText('Demasiados intentos. Espera un minuto.');
  await expect(page).toHaveURL(/\/register$/);
  await shoot(page, 'register-too-many-attempts');

  // ACC-E27: the recovery.
  await useUp(request, '/api/v1/users/forgot-password', { email: 'not-an-email' }, 400);
  await page.goto('/forgot-password');
  await page.getByLabel('Email').fill(email);
  await page.getByRole('button', { name: 'Enviar enlace' }).click();
  await expect(page.getByRole('alert')).toHaveText('Demasiados intentos. Espera un minuto.');
  await expect(page.getByRole('status')).toHaveCount(0);
  await shoot(page, 'forgot-password-too-many-attempts');

  expect(errors).toEqual([]);
});

// ACC-E24: verifying the email and asking for another link share one count per client and minute.
// Over it, «Reenviar enlace» and the page of the verification link say to wait a minute.
test('[ACC-E24] over the verification attempts per minute, «Reenviar enlace» and the verification link say to wait a minute', async ({ page, request }) => {
  const errors = failOnConsoleErrors(page, [
    /status of (400|429)/,
    /API request failed: \{endpoint: \/api\/v1\/users\/(verify-email|verification-email),/,
    /INVALID_VERIFICATION_TOKEN/,
  ]);
  const wrongLink = `/verify-email?token=${'0'.repeat(64)}`;
  const ana = await apiAccount(request, 'Ana Verifica', false);

  // With a session and the email unverified, a link that is not valid offers «Reenviar enlace».
  await page.goto('/login');
  await page.getByLabel('Email').fill(ana.email);
  await page.getByLabel('Contraseña').fill('e2e-password-123');
  await page.getByRole('button', { name: 'Iniciar sesión' }).click();
  await expect(page).not.toHaveURL(/\/login/);
  await page.goto(wrongLink);
  await expect(page.getByRole('heading', { name: 'El enlace no es válido o venció' })).toBeVisible();

  // The browser's client uses the verification attempts up; then «Reenviar enlace» is refused.
  await useUp(request, '/api/v1/users/verify-email', { token: '0'.repeat(64) }, 400, verificationLimit);
  await page.getByRole('button', { name: 'Reenviar enlace' }).click();
  await expect(page.getByRole('status').filter({ hasText: 'Demasiados intentos. Espera un minuto.' })).toBeVisible();
  await shoot(page, 'resend-link-too-many-attempts', '739');

  // The verification link, opened over the limit, says the same and offers to retry.
  await page.goto(wrongLink);
  await expect(page.getByText('Demasiados intentos. Espera un minuto.')).toBeVisible();
  await expect(page.getByRole('button', { name: 'Reintentar' })).toBeVisible();
  await shoot(page, 'verify-email-too-many-attempts', '739');

  expect(errors).toEqual([]);
});
