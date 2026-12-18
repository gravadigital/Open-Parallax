import {
  canEditInvitations,
  eventPathWithInvitation,
  invitationCodeFromHash,
  invitationLink,
  isPrivateEvent,
  newInvitees,
  parseEmailList,
} from './invitations';

describe('invitations', () => {
  it('[EXP-09] the invitation link carries the code in the fragment of the common link', () => {
    expect(invitationLink('https://op.test', 'e-1', 'Ab_9-x')).toBe('https://op.test/events/e-1#invite=Ab_9-x');
    expect(eventPathWithInvitation('e-1', 'Ab_9-x')).toBe('/events/e-1#invite=Ab_9-x');
    expect(eventPathWithInvitation('e-1', null)).toBe('/events/e-1');
  });

  it('[EXP-09] reads the code of the fragment, and nothing when there is none', () => {
    expect(invitationCodeFromHash('#invite=Ab_9-x')).toBe('Ab_9-x');
    expect(invitationCodeFromHash('#other=1&invite=Ab_9-x')).toBe('Ab_9-x');
    expect(invitationCodeFromHash(`#invite=${encodeURIComponent('a+b/c=')}`)).toBe('a+b/c=');
    expect(invitationCodeFromHash('')).toBeNull();
    expect(invitationCodeFromHash('#invite=')).toBeNull();
    expect(invitationCodeFromHash('#como-funciona')).toBeNull();
    expect(invitationCodeFromHash('#invite=%E0%A4%A')).toBeNull();
  });

  it('[EXP-09] an event is private only when the api says so', () => {
    expect(isPrivateEvent({ visibility: 'private' })).toBe(true);
    expect(isPrivateEvent({ visibility: 'public' })).toBe(false);
    expect(isPrivateEvent({})).toBe(false);
  });

  it('[EVE-19] the list is edited in Creación and Participación, never once cancelled', () => {
    expect(canEditInvitations({ stage: 'creation' })).toBe(true);
    expect(canEditInvitations({ stage: 'participation' })).toBe(true);
    expect(canEditInvitations({ stage: 'voting' })).toBe(false);
    expect(canEditInvitations({ stage: 'results' })).toBe(false);
    expect(canEditInvitations({ stage: 'participation', is_cancelled: true })).toBe(false);
  });

  it('[EVE-19] splits pasted emails by commas, semicolons, spaces and new lines, without repeats', () => {
    expect(parseEmailList(' ana@example.com, bruno@example.com\ncarla@example.com;dani@example.com  ANA@example.com ')).toEqual({
      emails: ['ana@example.com', 'bruno@example.com', 'carla@example.com', 'dani@example.com'],
      invalid: [],
    });
    expect(parseEmailList('ana@example.com, no-es-email, @x.com')).toEqual({
      emails: ['ana@example.com'],
      invalid: ['no-es-email', '@x.com'],
    });
    expect(parseEmailList('  \n ,')).toEqual({ emails: [], invalid: [] });
  });

  it('[EVE-19] only the emails not yet listed count for the limit', () => {
    expect(newInvitees(['Ana@example.com', 'eva@example.com'], [{ email: 'ana@example.com' }])).toEqual([
      'eva@example.com',
    ]);
  });
});
