import { test as base, type Browser, type BrowserContext } from '@playwright/test';
import { apiURL, ownClient } from './accounts';

export { expect } from '@playwright/test';
export type { APIRequestContext, Page } from '@playwright/test';

const apiOrigin = new URL(apiURL).origin;
const withClient = new WeakSet<BrowserContext>();

/** The browser's requests to the api, and only those, carry the client's X-Forwarded-For. */
async function asClient(context: BrowserContext, client: Record<string, string>): Promise<void> {
  if (withClient.has(context)) return;
  withClient.add(context);
  await context.route(
    (url) => url.origin === apiOrigin,
    (route) => route.continue({ headers: { ...route.request().headers(), ...client } }),
  );
}

/**
 * The specs' `test`: each test is a client of its own for the api's attempt limits (ACC-E24 to
 * ACC-E27), so the suite runs again and again against the same api. Every request the test makes to
 * the api carries the test's X-Forwarded-For, which the test stack trusts (TRUSTED_PROXIES): the
 * `request` fixture's, the page's and those of every browser context the test opens. A request that
 * passes another (`ownClient()`) counts apart from the rest of its test.
 */
export const test = base.extend<{ client: Record<string, string>; clientContexts: void }>({
  client: async ({}, use) => {
    await use(ownClient());
  },
  request: async ({ playwright, baseURL, extraHTTPHeaders, client }, use) => {
    const request = await playwright.request.newContext({ baseURL, extraHTTPHeaders: { ...extraHTTPHeaders, ...client } });
    await use(request);
    await request.dispose();
  },
  context: async ({ context, client }, use) => {
    await asClient(context, client);
    await use(context);
  },
  // The contexts and pages the test opens itself (`browser.newContext()`, `browser.newPage()`).
  clientContexts: [
    async ({ browser, client }, use) => {
      const newContext = browser.newContext;
      browser.newContext = async function (this: Browser, ...args: Parameters<Browser['newContext']>) {
        const context = await newContext.apply(this, args);
        await asClient(context, client);
        return context;
      };
      await use();
      browser.newContext = newContext;
    },
    { auto: true },
  ],
});
