import { randomInt } from 'node:crypto';
import { expect, type APIRequestContext } from '@playwright/test';

// Shared by the specs: accounts made through the api as the web makes them, and the verification
// link read from Mailpit as the owner of the email reads it (#639).

export const apiURL = process.env.API_URL ?? 'http://localhost:8080';
const mailpitURL = process.env.MAILPIT_URL ?? 'http://localhost:8025';

/**
 * An address of its own for the api's attempt limits (ACC-E24 to ACC-E27): the test stack trusts
 * X-Forwarded-For (TRUSTED_PROXIES). Random, so the workers running in parallel and the runs that
 * follow each other do not share one. Every test gets one (`test` in fixtures.ts); a request that
 * passes another counts apart from the rest of its test.
 */
export const ownClient = (): Record<string, string> => {
  const n = randomInt(16_777_216);
  return { 'X-Forwarded-For': `10.${(n >> 16) & 255}.${(n >> 8) & 255}.${n & 255}` };
};

/** The verification links sent to the email, the newest first, as paths of the web. */
export async function verificationLinks(request: APIRequestContext, email: string, atLeast = 1): Promise<string[]> {
  const deadline = Date.now() + 30_000;
  for (;;) {
    const search = await request.get(`${mailpitURL}/api/v1/search?query=${encodeURIComponent(`to:"${email}"`)}`);
    const messages = ((await search.json()).messages ?? []) as Array<{ ID: string; Subject: string }>;
    const links: string[] = [];
    for (const m of messages.filter((msg) => msg.Subject.includes('Confirma tu email'))) {
      const text = ((await (await request.get(`${mailpitURL}/api/v1/message/${m.ID}`)).json()).Text ?? '') as string;
      const match = text.match(/https?:\/\/[^\s]+(\/verify-email\?token=[0-9a-f]+)/);
      if (match) links.push(match[1]);
    }
    if (links.length >= atLeast) return links;
    if (Date.now() > deadline) throw new Error(`no verification email to ${email} in Mailpit`);
    await new Promise((r) => setTimeout(r, 500));
  }
}

export interface Account {
  id: string;
  email: string;
  token: string;
}

/** An account with email and password, created through the api; verified unless told not to. */
export async function apiAccount(request: APIRequestContext, name: string, verified = true): Promise<Account> {
  const email = `${name.toLowerCase().replace(/[^a-z0-9]+/g, '.')}.${Date.now()}@example.com`;
  const signUp = await request.post(`${apiURL}/api/v1/users`, { data: { name, email, password: 'e2e-password-123' } });
  expect(signUp.status()).toBe(201);
  const body = await signUp.json();
  const account = { id: body.user.id as string, email, token: body.token as string };
  if (verified) {
    const [link] = await verificationLinks(request, email);
    const token = new URL(link, 'http://web').searchParams.get('token');
    const verify = await request.post(`${apiURL}/api/v1/users/verify-email`, { headers: ownClient(), data: { token } });
    expect(verify.status()).toBe(200);
  }
  return account;
}
