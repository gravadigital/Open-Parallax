# What OpenParallax does

An organizer opens a call, participants submit one proposal each, and then the participants
themselves evaluate each other's proposals. The result is a ranking nobody had to produce by
hand.

## Events and their stages

An **event** is a call for proposals. It moves through four stages, always forward, never
skipping one:

```
creation → participation → voting → results
```

| Stage | What happens |
|---|---|
| `creation` | The organizer sets it up. Nobody else can join yet. |
| `participation` | People register through the event's shareable link and upload their proposal. |
| `voting` | The organizer configures the voting and generates the assignments; each participant ranks the proposals they got. |
| `results` | The ranking is calculated once and published. Anyone with the event link can see it, without an account. |

Only the organizer advances the stage, and each step is irreversible from the interface.
Entering `participation` or `voting` requires an estimated end date for that stage; entering
`voting` requires at least three participants with a proposal.

Independently of the stage, an event can be **paused** (nobody can register or upload while
paused) and **cancelled** (permanent). The estimated end date of a stage can be postponed,
never brought forward.

Every stage change, pause, cancellation and new deadline is emailed to the participants, if
email is configured.

## People and roles

Anyone can create an account with email and password, or with Google if it is configured.

**Registering for an event requires an account with a verified email.** The event's shareable
link asks to sign in, and registering signs up the account of the session: it asks for no name
or email and never creates an account.

Roles exist at two levels:

| Level | Values | What it decides |
|---|---|---|
| Global | `admin`, `participant` | What someone can do in the system. `admin` passes every event permission check. There is no global organizer role: only an event's creator and administrators act on it. |
| Per event | `creator`, `participant` | Who runs *this* event. |

The same person can be the creator of one event and a participant in another. **The creator of
an event cannot take part in it**: they cannot register or submit a proposal.

## Proposals

Each participant submits **one** proposal per event, during `participation`: a file of up to
10 MB (JPEG, PNG, GIF, WebP, PDF, TXT, DOC or DOCX) with an optional description of up to 1000
characters. It can be deleted and replaced while the stage lasts.

A proposal can be downloaded by its owner, the event's creator and administrators, and by the
participants who have it assigned to rank, during `voting` and `results`: they get it under a
neutral name, never the original one.

## How the voting works

This is what makes OpenParallax different, and what participants most need to understand.

### 1. Configuration

The organizer sets the parameters when opening the voting stage, which needs at least three
participants with a proposal. The dialog shows the recommended values, computed by the api:

| Parameter | Default | Meaning |
|---|---|---|
| `m` — proposals per evaluator | `min(8, k − 1)` for `k` proposals | How many proposals each participant ranks, and how many evaluators each proposal gets |
| good quality threshold | 0.7 | At or above this, an evaluator is rewarded |
| bad quality threshold | 0.45 | At or below this, an evaluator is penalised |
| adjustment `n` | `k / (4·√m)`, rounded | How many positions a reward or penalty moves a proposal |
| sanction for not ranking | exclusion | The proposal of someone who does not submit leaves the adjusted ranking, or drops a number of positions: `max(10, 2·n)` by default |

`m` goes from `min(3, k − 1)` to `k − 1` — nobody evaluates their own proposal — and never above 50. Eight is
enough for a ranking whose error stays below the uncertainty of the process itself; a lower `m`
is accepted, and the dialog warns that the final ranking is less precise. With few proposals
the range is narrow: with four, `m` can only be 3.

The adjustment `n` never exceeds a tenth of the proposals (at least 1): with ten proposals it is
1, with a hundred and `m = 8` it is 9. That cap also applies when the organizer chooses `n`.

**The configuration is set once.** There is no way to change it, or to regenerate the
assignments, afterwards.

### 2. Assignment

The system hands each participant exactly `m` proposals, never their own, and every proposal
gets exactly `m` evaluators.

**Conflicts of interest.** Before submitting their ranking, an evaluator who has an institutional
or personal conflict of interest with one of their proposals declares it, with its reason, and it
is replaced at once by one of the proposals with the fewest evaluators (never their own, one they
already have or one they already declared a conflict with); the replacement keeps the number
("Proposal N") of the one it replaces. Nobody approves it and it cannot be undone. Each evaluator
may declare up to a quarter of `m`, at least one (two with `m = 8`). When no proposal is available
the evaluator keeps one fewer and ranks the rest; a declaration that would leave a single
proposal, or the conflicted proposal without evaluators, is refused. The event's creator and the
administrators see, in the voting progress, how many conflicts were declared per proposal and
reason, never who declared them; the proposal's author never sees them.

### 3. Ranking

Each participant orders their proposals (`m`, or fewer after a conflict without replacement) from
best (1) to worst. Progress is saved as a
draft, so the work can be left and resumed. A ranking can be submitted again while voting
lasts: the new one replaces the previous one whole.

### 4. Results

From all the complete rankings, OpenParallax computes:

- **Each evaluator's quality**, between 0 and 1: how closely their ranking matched the consensus
  of the others, computed without their own votes, over the proposals they were given (when two
  of those proposals tie in that consensus, the order the evaluator gave them costs nothing). The
  votes of someone who did not complete their ranking are discarded.
- **The global ranking**, by Modified Borda Count: each proposal scores by the positions it
  received, normalised to `[0, 1]` over the number of proposals each evaluator ranked. The votes of the evaluators whose quality is at or below the
  bad threshold are left out and the ranking is computed once more without them; a proposal whose
  votes all come from such evaluators keeps them. Proposals with the same score share their
  position (1, 2, 2, 4): neither the id nor the number of votes breaks a tie.
- **The adjusted ranking**, the official one: the proposal of each good evaluator moves up by
  `n` positions, that of each poor evaluator moves down by `n`, and that of each participant who
  did not rank receives the sanction. Proposals that share their position in the global ranking
  and move the same keep sharing it.

Results already stored are never recalculated on their own: the calculation above applies to the
events that reach results and to every recalculation by the event's creator or an administrator.

The public sees the adjusted ranking, only the proposals with a position; each participant sees
the adjustment of their own proposal, and the event's creator and administrators see all of them,
those left without a position included. The voting progress is only for the creator and
administrators. The consequence to explain to participants:
**evaluating carefully improves your own proposal's position, and not evaluating at all costs
more than evaluating badly.**

## What OpenParallax does not do

- **No re-evaluation.** The voting configuration is fixed once voting opens, and assignments only
  change through the conflicts of interest the evaluators declare.
- **No going back a stage.** Advancing is irreversible.
- **No managing administrators from the interface.** The `admin` role is set in the database.
- **No retries for email.** If a notification fails, it is lost.
