import type { EventStage, EventVisibility } from '../types';
import { isValidEmail } from './auth';

/**
 * Private events (EVE-19, EXP-09, EXP-10, INS-02). The invitation link carries its code in the URL
 * fragment (`/events/{id}#invite={code}`): a fragment never reaches any server, so the code stays
 * out of the access logs. The event page reads it and sends it to the api as a header.
 */
const INVITE_KEY = 'invite';

export const isPrivateEvent = (event: { visibility?: EventVisibility }): boolean =>
  event.visibility === 'private';

/** The invitation code of a `location.hash` (`#invite=…`), or `null` when it has none. */
export const invitationCodeFromHash = (hash: string): string | null => {
  const raw = hash.startsWith('#') ? hash.slice(1) : hash;
  for (const part of raw.split('&')) {
    const [key, ...rest] = part.split('=');
    if (key !== INVITE_KEY) continue;
    let value: string;
    try {
      value = decodeURIComponent(rest.join('='));
    } catch {
      return null;
    }
    const code = value.trim();
    return code ? code : null;
  }
  return null;
};

/** The in-app path of an event, with the invitation fragment when it was entered through one. */
export const eventPathWithInvitation = (eventId: string, code?: string | null): string =>
  code ? `/events/${eventId}#${INVITE_KEY}=${encodeURIComponent(code)}` : `/events/${eventId}`;

/** The invitation link of a private event, to copy and share. */
export const invitationLink = (origin: string, eventId: string, code: string): string =>
  `${origin}${eventPathWithInvitation(eventId, code)}`;

/** The invitees list is edited only in Creación and Participación, and never once cancelled (EVE-19). */
export const canEditInvitations = (event: { stage: EventStage; is_cancelled?: boolean }): boolean =>
  !event.is_cancelled && (event.stage === 'creation' || event.stage === 'participation');

export interface ParsedEmails {
  /** Valid emails, without repeats (case is ignored), in the order they were written. */
  emails: string[];
  /** What was written and is not an email. */
  invalid: string[];
}

/** Splits what was pasted into the invitees field: commas, semicolons, spaces or new lines. */
export const parseEmailList = (text: string): ParsedEmails => {
  const seen = new Set<string>();
  const emails: string[] = [];
  const invalid: string[] = [];
  for (const token of text.split(/[\s,;]+/)) {
    const value = token.trim();
    if (!value) continue;
    if (!isValidEmail(value)) {
      if (!invalid.includes(value)) invalid.push(value);
      continue;
    }
    const key = value.toLowerCase();
    if (seen.has(key)) continue;
    seen.add(key);
    emails.push(value);
  }
  return { emails, invalid };
};

/** The emails of `emails` not yet in the list (case is ignored): the ones that count for the limit. */
export const newInvitees = (emails: string[], current: { email: string }[]): string[] => {
  const present = new Set(current.map((i) => i.email.toLowerCase()));
  return emails.filter((e) => !present.has(e.toLowerCase()));
};
