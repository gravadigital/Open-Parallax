import { defineConfig, devices } from '@playwright/test';

// Runs against the product already up (`make test-e2e` at the root brings it up with
// the test overrides). WEB_URL is the web as the browser sees it.
export default defineConfig({
  testDir: './tests',
  timeout: 60_000,
  fullyParallel: false,
  forbidOnly: true,
  retries: 0,
  reporter: [
    ['list'],
    ['junit', { outputFile: process.env.PLAYWRIGHT_JUNIT_OUTPUT_FILE ?? '../../../reports/junit/web-e2e.xml' }],
  ],
  use: {
    baseURL: process.env.WEB_URL ?? 'http://localhost:3000',
    locale: 'es-AR',
    trace: 'retain-on-failure',
  },
  outputDir: '/tmp/playwright-results',
  projects: [
    { name: 'chromium', use: { ...devices['Desktop Chrome'] }, testIgnore: /rate-limits\.spec\.ts/ },
    // Its client uses the attempt limits up on purpose (ACC-E25 to ACC-E27). Every test is a
    // client of its own (tests/fixtures.ts), so it does not need to; it runs after everything
    // else so the suite ends, as `_jflow/prd/architecture/testing.md` tells it, with the limits.
    {
      name: 'access-limits',
      use: { ...devices['Desktop Chrome'] },
      testMatch: /rate-limits\.spec\.ts/,
      dependencies: ['chromium'],
    },
  ],
});
