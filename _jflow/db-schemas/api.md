# Database — api

Described from the schema the migrations build on an empty database (`services/api/internal/storage/migrations/`,
applied by the api when it starts or by `make migrate`). It does not follow every convention of the Database spec:
the deviations are listed in the adoption report.

## Base

| Item | Value |
|---|---|
| Owner service | api |
| Engine | PostgreSQL 15 |
| Other services that use it | ninguno |
| Extensions | `uuid-ossp` (identificadores `uuid_generate_v4()`) |
| Migrations | Go, numeradas y registradas en orden en `migrations.go`, cada una en su transacción, registradas en `schema_migrations`. La 002 crea las tablas con `AutoMigrate` de GORM sobre los modelos de `migrations/models.go`. Una migración que borra registros con archivo (la 029) devuelve sus claves y el archivo se borra en el almacenamiento después de confirmarla; el que no se puede borrar queda en el log y la migración no falla (DEC-10) |

## Schema decisions

| Decision | Value |
|---|---|
| Concurrency | No aplica: sin columna de versión. El ranking bloquea la fila de la asignación (GAR-08); regenerar el código de invitación y editar la lista de invitados bloquean la fila del evento, como la inscripción (GAR-30); el enlace de recuperación se guarda con una escritura condicional sobre el momento del último pedido que guardó uno, para que quede el del último pedido (GAR-24) |
| Multi-tenancy | No aplica: una sola instalación |
| History | No se guarda historia: los votos se reemplazan al reenviar el ranking y los resultados al recalcular |
| Deletion | Borrado físico; no hay `deleted_at`. Las notificaciones se borran a los 90 días |
| Currency | No aplica |
| Re-delivered tokens | No aplica: el token de recuperación se entrega una sola vez, solo en el email, y se guarda solo como hash SHA-256 (GAR-22); el de verificación del email también (#639). El código de invitación de un evento privado se guarda en claro: el autor copia el enlace en cualquier momento (DEC-T16) |

## Schema

```dbml
Enum event_stage {
  creation [note: 'Creación']
  participation [note: 'Participación']
  voting [note: 'Votación']
  results [note: 'Resultados']
}

Enum user_role {
  admin [note: 'admin']
  participant [note: 'participant']
}

Enum event_participant_role {
  creator [note: 'creador del evento']
  participant [note: 'inscrito']
}

Enum notification_type {
  stage_changed [note: 'NOT-01']
  event_cancelled [note: 'NOT-02']
  event_paused [note: 'NOT-03']
  deadline_changed [note: 'NOT-04']
  participant_registered [note: 'NOT-05']
  registration_confirmed [note: 'NOT-06']
  ranking_submitted [note: 'NOT-07']
  file_reminder [note: 'NOT-08']
  vote_reminder [note: 'NOT-09']
}

Enum event_visibility {
  public [note: 'pública']
  private [note: 'privada']
}

Enum quality_level {
  flexible [note: 'flexible']
  balanced [note: 'equilibrada']
  strict [note: 'estricta']
}

Enum conflict_reason {
  institutional [note: 'institucional']
  personal [note: 'personal']
}

// participant
Table users {
  id uuid [pk, default: `uuid_generate_v4()`]
  name text [not null, note: 'nombre · dato personal']
  lastname text [note: 'apellido · dato personal']
  email text [not null, unique, note: 'email · dato personal (índice único idx_users_email, distingue mayúsculas)']
  password_hash text [note: 'contraseña (bcrypt)']
  role user_role [note: 'rol global']
  google_id varchar [unique, note: 'identidad de Google · dato personal']
  password_reset_token_hash varchar(64) [unique, note: 'token de recuperación (hash SHA-256, GAR-22)']
  password_reset_expires_at timestamptz [note: 'vencimiento del token de recuperación']
  password_reset_requested_at timestamptz [note: 'último pedido de recuperación que guardó un enlace; no se borra al usarlo (GAR-24)']
  email_verified_at timestamptz [note: 'email verificado']
  email_verification_token_hash varchar(64) [unique, note: 'token de verificación (hash SHA-256)']
  email_verification_expires_at timestamptz [note: 'vencimiento del token de verificación']
  email_verification_sent_at timestamptz [note: 'último envío de verificación']
  sessions_valid_from timestamptz [note: 'sesiones válidas desde (INV-15)']
  name_pending boolean [not null, default: false, note: 'nombre por elegir (ACC-16)']
  link_removed_password boolean [not null, default: false, note: 'contraseña borrada al vincular, con el nombre por elegir (ACC-12, ACC-16)']
  created_at timestamptz
  updated_at timestamptz
  Note: 'Entidad: Usuario'
}

// event
Table events {
  id uuid [pk, default: `uuid_generate_v4()`]
  name text [not null, note: 'nombre (único solo en Go: GAR-13)']
  description text [not null, note: 'descripción']
  author_id uuid [not null, ref: > users.id, note: 'autor']
  start_date timestamptz [not null, note: 'fecha de inicio']
  end_date timestamptz [not null, note: 'fecha de fin']
  stage event_stage [not null, default: 'creation', note: 'etapa']
  is_cancelled boolean [default: false, note: 'cancelado']
  is_paused boolean [default: false, note: 'pausado']
  organizer varchar(200) [default: '', note: 'organizador']
  shareable_link varchar(255) [not null, unique, note: 'enlace para compartir']
  max_participants integer [not null, default: 20, note: 'cupo']
  participation_estimated_end_date date [note: 'cierre estimado de Participación']
  voting_estimated_end_date date [note: 'cierre estimado de Votación']
  cover_color varchar(32) [not null, default: 'lavender', note: 'color de portada']
  category varchar(32) [not null, default: 'other', note: 'categoría del evento (DEC-64, #782)']
  visibility event_visibility [not null, default: 'public', note: 'visibilidad']
  invitation_code varchar(64) [unique, note: 'código de invitación (solo privados, DEC-T16)']
  created_at timestamptz
  updated_at timestamptz
  Note: 'Entidad: Evento'
}

Table event_invitations {
  id uuid [pk, default: `uuid_generate_v4()`]
  event_id uuid [not null, ref: > events.id]
  email varchar(255) [not null, note: 'email · dato personal (en minúsculas)']
  invited_at timestamptz [not null, note: 'fecha en que se agregó']
  notified_at timestamptz [note: 'fecha de envío del aviso']
  removed_at timestamptz [note: 'fecha en que se quitó']
  indexes {
    (event_id, email) [unique, name: 'uq_event_invitations_event_email']
  }
  Note: 'Entidad: Invitación'
}

Table event_participants {
  event_id uuid [pk, ref: > events.id]
  user_id uuid [pk, ref: > users.id]
  role event_participant_role [not null, default: 'participant', note: 'rol en el evento']
  joined_at timestamptz [note: 'fecha de inscripción']
  Note: 'Entidad: Inscripción'
}

// attachment
Table attachments {
  id uuid [pk, default: `uuid_generate_v4()`]
  event_id uuid [not null, ref: > events.id]
  participant_id uuid [not null, ref: > users.id, note: 'participante']
  filename text [not null, note: 'nombre guardado']
  original_name text [not null, note: 'nombre original']
  file_path text [not null, note: 'ubicación']
  file_size bigint [not null, note: 'tamaño']
  mime_type varchar(100) [not null, note: 'tipo']
  description text [note: 'descripción']
  vote_count bigint [default: 0, note: 'votos recibidos (GAR-14)']
  uploaded_at timestamptz [note: 'fecha de subida']
  indexes {
    (event_id, participant_id) [unique, name: 'uq_attachments_event_participant', note: 'INV-13 (GAR-16)']
  }
  Note: 'Entidad: Propuesta'
}

// vote
Table voting_configurations {
  id uuid [pk, default: `uuid_generate_v4()`]
  event_id uuid [not null, unique, ref: > events.id]
  attachments_per_evaluator bigint [not null, note: 'm: de 1 a 50; al abrir, de min(3, k − 1) a min(k − 1, 50) (VOT-04, VOT-E21)']
  min_evaluations_per_file bigint [not null, default: 3, note: 'evaluaciones mínimas por propuesta']
  quality_level quality_level [null, note: 'exigencia con los evaluadores; nula solo en configuraciones anteriores a #779 que no tenían 0,70 y 0,45']
  quality_good_threshold numeric(3,2) [not null, default: 0.70, note: 'umbral de buen evaluador: el de la exigencia en el deploy al abrir (DEC-63)']
  quality_bad_threshold numeric(3,2) [not null, default: 0.45, note: 'umbral de mal evaluador: el de la exigencia en el deploy al abrir (DEC-63)']
  adjustment_magnitude bigint [not null, note: 'n: la api siempre la escribe, calculada o elegida']
  non_evaluator_sanction varchar(20) [not null, default: 'exclusion', note: 'sanción a quien no evalúa']
  non_evaluator_penalty integer [not null, note: 'penalización: la api siempre la escribe']
  use_expertise_matching boolean [default: false, note: 'Técnica: sin uso']
  enable_co_idetection boolean [default: true, note: 'Técnica: sin uso']
  randomization_seed bigint [note: 'Técnica: sin uso']
  assignment_algorithm varchar(50) [default: 'random_balanced', note: 'Técnica: sin uso']
  scoring_algorithm varchar(50) [default: 'modified_borda_count', note: 'Técnica: sin uso']
  created_at timestamptz
  updated_at timestamptz
  Note: 'Entidad: Configuración de votación'
}

Table assignments {
  id uuid [pk, default: `uuid_generate_v4()`]
  event_id uuid [not null, ref: > events.id]
  participant_id uuid [not null, ref: > users.id, note: 'evaluador']
  attachment_ids "uuid[]" [note: 'propuestas: m, menos los conflictos declarados sin reemplazo (INV-02)']
  assignment_round bigint [default: 1, note: 'Técnica: siempre 1']
  is_completed boolean [default: false, note: 'completa (GAR-14)']
  completed_at timestamptz [note: 'fecha de completitud']
  quality_score numeric(5,4) [note: 'Técnica: nunca se escribe; Q vive en voting_results']
  expertise_match_score numeric(3,2) [note: 'Técnica: sin uso']
  conflict_of_interest boolean [default: false, note: 'Técnica: sin uso (los conflictos viven en conflict_declarations)']
  created_at timestamptz
  updated_at timestamptz
  indexes {
    (event_id, participant_id) [unique, name: 'unique_participant_event_assignment']
  }
  Note: 'Entidad: Asignación'
}

Table votes {
  id uuid [pk, default: `uuid_generate_v4()`]
  event_id uuid [not null, ref: > events.id]
  assignment_id uuid [not null, ref: > assignments.id]
  voter_id uuid [not null, ref: > users.id, note: 'evaluador']
  attachment_id uuid [not null, ref: > attachments.id, note: 'propuesta']
  rank_position bigint [not null, note: 'posición']
  score numeric(10,4) [note: 'puntaje (lo calcula el trigger)']
  confidence numeric(3,2) [note: 'Técnica: sin uso']
  evaluation_time_seconds bigint [note: 'Técnica: sin uso']
  notes text [note: 'Técnica: sin uso']
  is_quality_vote boolean [note: 'Técnica: sin uso']
  voted_at timestamptz [note: 'fecha del voto']
  indexes {
    (assignment_id, attachment_id) [unique, name: 'uq_votes_assignment_attachment']
  }
  Note: 'Entidad: Voto'
}

Table vote_drafts {
  id uuid [pk, default: `uuid_generate_v4()`]
  event_id uuid [not null, ref: > events.id]
  assignment_id uuid [not null, ref: > assignments.id]
  participant_id uuid [not null, ref: > users.id, note: 'evaluador']
  rankings jsonb [not null, default: '[]', note: 'ranking']
  created_at timestamptz [not null, default: `now()`]
  updated_at timestamptz [not null, default: `now()`]
  indexes {
    (assignment_id, participant_id) [unique, name: 'uq_vote_draft_assignment_participant']
  }
  Note: 'Entidad: Borrador de voto'
}

Table conflict_declarations {
  id uuid [pk, default: `uuid_generate_v4()`]
  event_id uuid [not null, ref: > events.id]
  assignment_id uuid [not null, ref: > assignments.id, note: 'asignación']
  participant_id uuid [not null, ref: > users.id, note: 'evaluador']
  attachment_id uuid [not null, ref: > attachments.id, note: 'propuesta']
  reason conflict_reason [not null, note: 'motivo']
  replacement_attachment_id uuid [ref: > attachments.id, note: 'propuesta de reemplazo; vacía si no había ninguna']
  declared_at timestamptz [not null, default: `CURRENT_TIMESTAMP`, note: 'fecha']
  indexes {
    (assignment_id, attachment_id) [unique, name: 'uq_conflict_declarations_assignment_attachment']
    event_id [name: 'idx_conflict_declarations_event']
  }
  Note: 'Entidad: Conflicto de interés'
}

Table voting_results {
  id uuid [pk, default: `uuid_generate_v4()`]
  event_id uuid [not null, unique, ref: > events.id]
  global_ranking jsonb [not null, note: 'ranking global (G)']
  participant_qualities jsonb [not null, note: 'calidad de los evaluadores (Q)']
  adjusted_ranking jsonb [not null, note: 'ranking ajustado (G′)']
  statistical_metrics jsonb [note: 'Técnica: sin uso']
  total_participants bigint [not null, note: 'participantes']
  total_votes bigint [not null, note: 'votos']
  attachments_per_evaluator bigint [not null, note: 'm']
  algorithm_used varchar(100) [not null, default: 'modified_borda_count']
  quality_adjustments_applied boolean [default: true, note: 'Técnica: sin uso']
  overall_quality_score numeric(5,4) [note: 'Técnica: sin uso']
  good_evaluator_count bigint [default: 0, note: 'Técnica: sin uso']
  bad_evaluator_count bigint [default: 0, note: 'Técnica: sin uso']
  consensus_strength numeric(3,2) [note: 'Técnica: sin uso']
  calculated_at timestamptz [note: 'fecha de cálculo']
  updated_at timestamptz
  Note: 'Entidad: Resultados'
}

// notification
Table notifications {
  id uuid [pk, default: `uuid_generate_v4()`]
  recipient_id uuid [not null, ref: > users.id, note: 'destinatario']
  event_id uuid [not null, ref: > events.id]
  type notification_type [not null, note: 'tipo']
  data jsonb [not null, default: '{}', note: 'datos']
  read_at timestamptz [note: 'leída']
  created_at timestamptz [not null, default: `now()`, note: 'fecha']
  updated_at timestamptz [not null, default: `now()`]
  indexes {
    (recipient_id, created_at) [name: 'idx_notifications_recipient_created']
  }
  Note: 'Entidad: Notificación'
}

// infrastructure
Table schema_migrations {
  id varchar(10) [pk, note: 'Técnica: número de la migración']
  name varchar(255) [not null, note: 'Técnica: nombre de la migración']
  applied_at timestamptz [default: `CURRENT_TIMESTAMP`, note: 'Técnica: cuándo se aplicó; `cmd/migrate -rollback` deshace la última por este orden']
  Note: 'Técnica: migraciones aplicadas'
}
```

Foreign keys have the names GORM generated (`fk_users_authored_events`, `fk_events_votes`…) with no `ON DELETE`, except
those of `notifications`, `vote_drafts` and `conflict_declarations`, which are `ON DELETE CASCADE`. On a fresh database `events.is_cancelled`
and `events.is_paused` are nullable (the `NOT NULL` of migrations 018 and 020 only applies to databases that already
had the columns).

Migration 030 (#639) adds the verification of the email and `sessions_valid_from`: `email_verified_at` takes the moment
of the deploy in the accounts with `google_id` and stays empty in the others (DEC-17, 639-AC-01); `sessions_valid_from`
stays empty in every account, so no existing session stops being valid.

Migration 031 (#642) removes the global role organizer: every account with it becomes `participant` and keeps its
events, registrations, proposals and votes (642-AC-01); the enum `user_role` is rebuilt without the value, so the
database rejects any write with it (DEC-21).

Migration 034 (#655) sets the defaults of the quality thresholds to the api's, 0.70 and 0.45 (DEC-37), and drops those
of `adjustment_magnitude` and `non_evaluator_penalty`, which depend on k and n and the api always writes. It also
recalibrates the events in voting, paused or not (DEC-39, 655-AC-01), with k the number of assignments of the event and m
the stored one: `adjustment_magnitude = 3` becomes the recommended n (VOT-04); the thresholds 0.60 and 0.30, together,
become 0.70 and 0.45; `non_evaluator_penalty = 10` becomes max(10, 2·n) with the n that stays. The column comment of
`attachments_per_evaluator` no longer names the bound of 2·log₂k, and the diagnostic view `system_validation` rates m
against the bounds of VOT-04 (`OPTIMAL` from min(8, k − 1), `ACCEPTABLE` from min(3, k − 1), `optimal_m` = min(8, k − 1)).

Migration 037 (#657) adds `conflict_declarations` and the enum `conflict_reason`, and recreates the validation functions of
the assignments and the votes: an assignment has m proposals minus its conflicts declared without a replacement, never one
with a declared conflict; a vote's position goes up to the size of its assignment, whose score it uses. No existing row
changes: no event had conflicts.

Migration 035 (#719) adds `users.name_pending`, false in every existing account, also those already linked to Google
(DEC-41, 719-AC-01): linking Google sets it when the email was not verified (GAR-18) and choosing the name clears it
(ACC-16).

Migration 036 (#719) adds `users.link_removed_password`, false in every existing account: the link sets it when it removes the
password and leaves the name to choose, so the notice of ACC-12 still shows after a name chosen on a later Google entry;
choosing the name clears it.

Migration 038 (#156) adds the enum `event_visibility`, `events.visibility` and `events.invitation_code`, and the table
`event_invitations`. Every existing event stays `public`, without a code (156-AC-01).

Migration 039 (#779) adds the enum `quality_level` and `voting_configurations.quality_level`, and sets `balanced` on the
rows with 0.70 and 0.45; the rest stay without a level and keep their thresholds, and no stored result changes
(779-AC-01). `valid_quality_thresholds` stays.

Migration 040 (#782) adds `events.category` (`other` by default, also for every existing event) and its CHECK
`valid_category`.

## Constraints DBML does not express

| Name | Table | Type | Definition | Guarantee |
|---|---|---|---|---|
| `valid_email` | users | check | `email ~* '^[A-Za-z0-9._%+-]+@[A-Za-z0-9.-]+\.[A-Za-z]{2,}$'` | — |
| `valid_event_dates` | events | check | `end_date >= start_date` | GAR-09 |
| `valid_cover_color` | events | check | `cover_color` en la paleta de 16 | — |
| `valid_category` | events | check | `category` en la lista de 10 categorías (#782) | — |
| `chk_events_invitation_code_private` | events | check | `(visibility = 'private') = (invitation_code IS NOT NULL)`: un evento privado tiene código y uno público no | — |
| `chk_event_invitations_email_lower` | event_invitations | check | `email = lower(email)` | — |
| `trg_validate_event_invitation` | event_invitations | trigger | `validate_event_invitation()`: solo un evento privado tiene invitaciones | — |
| `enforce_future_start_date` | events | trigger | `BEFORE INSERT OR UPDATE OF start_date`: rechaza un inicio más de un día en el pasado («start_date cannot be in the past») | GAR-09 |
| `valid_file_size` | attachments | check | `file_size > 0 AND file_size <= 104857600` | — |
| `valid_filename` | attachments | check | `length(filename) > 0` | — |
| `valid_m_parameter` | voting_configurations | check | `attachments_per_evaluator` entre 1 y 50 | — |
| `valid_min_evaluations` | voting_configurations | check | `min_evaluations_per_file > 0` | — |
| `valid_quality_thresholds` | voting_configurations | check | `good > bad AND good - bad >= 0.1` | — |
| `valid_adjustment_magnitude` | voting_configurations | check | entre 0 y 20 | — |
| `valid_non_evaluator_sanction` | voting_configurations | check | `exclusion` o `penalty` | — |
| `valid_non_evaluator_penalty` | voting_configurations | check | entre 1 y 100 | — |
| `valid_quality_score` | assignments | check | nulo o entre 0 y 1 | — |
| `trigger_validate_assignment` | assignments | trigger | `validate_assignment_constraints()`: con configuración, m propuestas menos los conflictos declarados sin reemplazo, todas del evento, ninguna del evaluador («Participant cannot be assigned to evaluate their own proposals (conflict of interest)»); nunca una propuesta con un conflicto declarado | GAR-01, GAR-02, GAR-28 |
| `trigger_validate_conflict_declaration` | conflict_declarations | trigger | `validate_conflict_declaration()`: la asignación es del mismo evento y evaluador, no está completa y tiene la propuesta; a lo sumo max(1, ⌊m/4⌋) por asignación; el reemplazo es del evento, no del evaluador ni ya asignado; un conflicto no se modifica | GAR-28 |
| `valid_rank_position` | votes | check | `rank_position > 0` | GAR-03 |
| `valid_confidence`, `valid_evaluation_time` | votes | check | rangos de columnas sin uso | — |
| `valid_participant_counts` | voting_results | check | `total_participants > 0 AND total_votes >= 0` | — |
| `valid_evaluator_counts` | voting_results | check | `good_evaluator_count >= 0 AND bad_evaluator_count >= 0 AND good_evaluator_count + bad_evaluator_count <= total_participants` | — |
| `trigger_validate_vote` | votes | trigger | `validate_vote_constraints()`: el evaluador tiene asignación, la propuesta está en ella, posición ≤ m′ (las propuestas de la asignación); calcula `score = (m′ − posición + 1) · 100 / m′` | GAR-03 |
| `trigger_update_assignment_completion_insert`, `_delete` | votes | trigger | `update_assignment_completion()`: marca o desmarca `is_completed` y `completed_at` | GAR-14 |
| `trigger_update_vote_count` | votes | trigger | `update_attachment_vote_count()`: mantiene `attachments.vote_count` | GAR-14 |
| `uq_notifications_registered_unread` | notifications | partial unique | `(recipient_id, event_id, type) WHERE read_at IS NULL AND type = 'participant_registered'` | — |
| `idx_notifications_unread` | notifications | partial index | `(recipient_id) WHERE read_at IS NULL` | — |
| `idx_users_google_id` | users | partial index | `(google_id) WHERE google_id IS NOT NULL` | — |
| `check_coverage_constraints(uuid)` | — | function | usada solo por la vista `system_validation` | — |
| `assignment_statistics`, `voting_progress`, `system_validation`, `quality_assessment` | — | views | vistas de diagnóstico; el código no las usa | — |

## Derived attributes

| Entity | Attribute | Stored | By |
|---|---|---|---|
| Propuesta | votos recibidos | sí (`attachments.vote_count`) | trigger `update_attachment_vote_count` |
| Asignación | completa, fecha de completitud | sí (`assignments.is_completed`, `completed_at`) | trigger `update_assignment_completion` |
| Voto | puntaje | sí (`votes.score`) | trigger `validate_vote_constraints` |
