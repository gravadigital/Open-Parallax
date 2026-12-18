import type { CoverColorId } from '../domain/coverColors';
import type { CategoryId } from '../domain/categories';

export interface User {
  id: string;
  name: string;
  email: string;
  role: 'participant' | 'admin' | 'creator';
  joinedEventIDs: string[];
  createdEventIDs: string[];
  /**
   * Si la cuenta verificó su email (DEC-16), según lo dijo la api al crear la cuenta o iniciar
   * sesión. Una sesión guardada antes de #639 no lo trae: se trata como no verificada.
   */
  emailVerified?: boolean;
}

/** Who reaches an event: everyone, or only by invitation (EVE-01). Chosen at creation, never changes. */
export type EventVisibility = 'public' | 'private';

export interface Event {
  id: string;
  title: string;
  description: string;
  stage: 'creation' | 'participation' | 'voting' | 'results';
  date: string;
  organizer?: string;
  shareable_link?: string;
  status?: 'active' | 'cancelled' | 'completed' | 'paused';
  is_paused?: boolean;
  is_cancelled?: boolean;
  participant_ids?: string[];
  voteCount?: {
    yes: number;
    maybe: number;
    no: number;
  };
  attachmentCount?: number;
  max_participants?: number | null;
  created_at?: string;
  updated_at?: string;
  creator_id?: string;
  /** Color de portada del evento (REQ-004). `toEvent` lo normaliza al default si falta. */
  cover_color: CoverColorId;
  /** Categoría del evento (#782). `toEvent` la normaliza a `other` si falta. */
  category: CategoryId;

  // Fechas estimativas de cierre de etapas (S-003)
  participation_estimated_end_date?: string | null;
  voting_estimated_end_date?: string | null;

  /** `toEvent` normalizes it to `public` when missing. */
  visibility?: EventVisibility;
  /** Current invitation code of a private event: the api sends it only to its author and the admins. */
  invitation_code?: string;
}

// Type alias para reutilizar en otros lugares
export type EventStage = Event['stage'];

export interface AuthContextType {
  user: User | null;
  token: string | null;
  login: (userData: User, token: string) => void;
  logout: () => void;
  updateUser: (updatedData: Partial<User>) => void;
  joinEvent: (eventId: string) => void;
  isAuthenticated: boolean;
  loading: boolean;
}

export interface ApiConfig {
  BASE_URL: string;
  ENDPOINTS: {
    EVENTS: string;
    USERS: string;
    USER_AUTHENTICATE: string;
    EVENT_REGISTER: (eventId: string) => string;
    EVENT_STAGE: (eventId: string) => string;
    EVENT_PARTICIPANTS: (eventId: string) => string;
    EVENT_SHARE: (eventId: string) => string;
    EVENT_INVITATION_CODE: (eventId: string) => string;
    EVENT_INVITATIONS: (eventId: string) => string;
    EVENT_INVITATION: (eventId: string, invitationId: string) => string;
    EVENT_ATTACHMENT: (eventId: string, participantId: string) => string;

    // Notificaciones (S-018)
    NOTIFICATIONS: string;
    NOTIFICATIONS_UNREAD_COUNT: string;
    NOTIFICATION_READ: (id: string) => string;
    NOTIFICATIONS_READ_ALL: string;

    // Nuevos endpoints del sistema de votación distribuida
    VOTING_CONFIG: (eventId: string) => string;
    VOTING_CONFIG_PREVIEW: (eventId: string) => string;
    EVENT_REMINDERS: (eventId: string) => string;
    GET_ASSIGNMENT: (eventId: string, participantId: string) => string;
    SUBMIT_RANKING_VOTES: (eventId: string, participantId: string) => string;
    DECLARE_CONFLICT: (eventId: string, participantId: string) => string;
    DISTRIBUTED_RESULTS: (eventId: string) => string;
    VOTING_STATISTICS: (eventId: string) => string;
    UPLOAD_ATTACHMENT: (eventId: string, participantId: string) => string;
    EVENT_ATTACHMENTS: (eventId: string) => string;
    DOWNLOAD_ATTACHMENT: (attachmentId: string) => string;
    DELETE_ATTACHMENT: (attachmentId: string) => string;

    // Fechas estimativas (S-003)
    EVENT_ESTIMATED_DATE: (eventId: string) => string;

    // Pausa de evento
    EVENT_PAUSE: (eventId: string) => string;

    // Borrador de votación (S-005)
    VOTE_DRAFT: (eventId: string, participantId: string) => string;

    // Google OAuth (E-002.S-03)
    GOOGLE_VERIFY: string;
    GOOGLE_REGISTER: string;

    // Recuperación de contraseña
    USER_FORGOT_PASSWORD: string;
    USER_RESET_PASSWORD: string;
    USER_VERIFY_EMAIL: string;
    USER_VERIFICATION_EMAIL: string;
    USER_NAME: string;
  };
}

export interface ApiResponse<T = any> {
  data?: T;
  events?: T;
  message?: string;
  error?: string;
}

// Listado de eventos (GET /events) y "mis eventos" (GET /users/{id}/events?scope=all)
export type StageCounts = { participation: number; voting: number; results: number };

export interface EventListItem {
  id: string;
  name: string;
  description: string;
  stage: EventStage;
  author_id: string;
  /** El organizador indicado o, si no se indicó, el nombre del autor (EXP-02). */
  organizer: string;
  category: CategoryId;
  max_participants: number | null;
  participants_count: number;
  participant_ids: string[];
  participation_estimated_end_date: string | null;
  voting_estimated_end_date: string | null;
  is_paused: boolean;
  is_cancelled: boolean;
  created_at: string;
  visibility?: EventVisibility;
}

export interface EventListPage {
  items: EventListItem[];
  pagination: { page: number; limit: number; total: number; totalPages: number };
  stageCounts: StageCounts;
}

export interface MyStatus {
  has_attachment: boolean;
  has_assignment: boolean;
  ranking_submitted: boolean;
  result_position: number | null;
  result_total: number | null;
}

export interface MyEvent extends Omit<EventListItem, 'participant_ids'> {
  role: 'creator' | 'participant';
  my_status: MyStatus | null;
}

// Props para componentes

export interface EventDetailProps {
  event: Event;
  onClose: () => void;
  onRegistered?: () => void;
}

export interface AuthProviderProps {
  children: React.ReactNode;
}

// ========================================
// Sistema de Votación Distribuida (MBC)
// ========================================

/** Exigencia con los evaluadores (#779): reemplaza a los umbrales elegidos a mano. */
export type QualityLevel = 'flexible' | 'balanced' | 'strict';

export interface VotingConfiguration {
  id: string;
  event_id: string;
  attachments_per_evaluator: number;        // m parameter
  /** Vacía solo en configuraciones anteriores a #779 sin 0,7 y 0,45 (VOT-11). */
  quality_level?: QualityLevel | null;
  quality_good_threshold: number;            // Q_good (0-1)
  quality_bad_threshold: number;             // Q_bad (0-1)
  adjustment_magnitude: number;              // n parameter
  /** n recomendada para las propuestas y el m del evento: la calcula la api. */
  recommended_adjustment_magnitude?: number;
  min_evaluations_per_file: number;
  /** Qué pasa con la propuesta de quien no completa su ranking. */
  non_evaluator_sanction?: NonEvaluatorSanction;
  /** Puestos que baja con la sanción `penalty`. */
  non_evaluator_penalty?: number;
  created_at?: string;
  updated_at?: string;
}

/** Parámetros de reparto enviados al abrir la votación (`voting_config`). */
export interface VotingConfigInput {
  attachments_per_evaluator: number;
  /** La api rechaza umbrales: solo se elige la exigencia (VOT-E3). */
  quality_level?: QualityLevel;
  adjustment_magnitude?: number;
  min_evaluations_per_file?: number;
  non_evaluator_sanction?: NonEvaluatorSanction;
  non_evaluator_penalty?: number;
}

/**
 * Sanción para quien no completa su ranking. En los dos casos sus votos parciales se descartan.
 * `exclusion`: su propuesta queda fuera del ranking (lo que propone el paper).
 * `penalty`: su propuesta baja `non_evaluator_penalty` puestos.
 */
export type NonEvaluatorSanction = 'exclusion' | 'penalty';

export type ReminderType = 'file' | 'vote';

export interface ReminderResult {
  type: ReminderType;
  recipients_count: number;
}

/** Resultado de PATCH /events/{id}/stage. `voting` solo al pasar a votación. */
export interface StageUpdateResult {
  stage: EventStage;
  voting?: {
    configuration: VotingConfiguration;
    assignments_count: number;
    total_attachments: number;
  };
}

export interface AssignedAttachment {
  id: string;
  label: string;               // "Propuesta N" (N = posición, 1-based)
  mime_type: string;
  file_size: number;
  description: string | null;
}

export interface AnonymousAssignment {
  id: string;
  event_id: string;
  is_completed: boolean;
  completed_at: string | null;
  attachments: AssignedAttachment[];
  /** Conflictos de interés que declaró y cuántos puede declarar (VOT-06, VOT-15). */
  conflicts_declared?: number;
  conflict_limit?: number;
}

export type ConflictReason = 'institutional' | 'personal';

/** Respuesta de declarar un conflicto de interés (VOT-15). */
export interface ConflictDeclarationResult {
  assignment: AnonymousAssignment;
  replaced: boolean;
  conflicts_declared: number;
  conflict_limit: number;
}

/** Conflictos declarados con una propuesta, sin quién los declaró (VOT-17). */
export interface ProposalConflicts {
  attachment_id: string;
  count: number;
  institutional: number;
  personal: number;
}

export interface RankingVote {
  attachment_id: string;
  rank: number;                              // 1 = best, higher numbers = worse
  score?: number | null;
  confidence?: number | null;
  notes?: string;
}

export interface AttachmentResult {
  attachment_id: string;
  filename: string;
  participant_id: string;
  participant_name?: string;                 // Name of who uploaded the file
  mbc_score: number;                         // Modified Borda Count score
  vote_count: number;
  average_rank: number;
  global_rank?: number;                      // Position in G: only for the author, admins and the owner
  adjusted_rank: number;                     // Position in G′; 0 = sin posición
  unevaluated?: boolean;                     // No votes: no position (ranks are 0); sent only with the detail
  non_evaluator?: boolean;                   // Its owner did not complete their ranking; only with the detail
  excluded?: boolean;                        // Left out because its owner did not evaluate; only with the detail
  /**
   * Puestos que el incentivo movió la propuesta en el ranking final (positivo sube, negativo baja),
   * relativo a las de evaluadores neutros, y por qué. La API solo los manda al dueño de la
   * propuesta y al autor del evento y los administradores.
   */
  adjustment?: number;
  adjustment_reason?: AdjustmentReason;
}

export type AdjustmentReason = 'good_evaluator' | 'bad_evaluator' | 'non_evaluator';

export interface VotingResults {
  id: string;
  event_id: string;
  global_ranking?: AttachmentResult[];       // G: only for the event's author and the admins (RES-05)
  participant_qualities: { [participantId: string]: number };
  adjusted_ranking: AttachmentResult[];
  total_participants: number;
  total_votes?: number;                     // Only for the event's author and the admins (RES-05)
  attachments_per_evaluator: number;
  calculated_at: string;
  updated_at?: string;
}

export interface EventParticipant {
  id: string;
  name: string;
  email: string; // el front público nunca lo muestra
  role: 'creator' | 'participant';
  created_at: string; // fecha de alta de la cuenta
  registered_at: string; // fecha de inscripción en el evento (INS-04)
}

export interface Attachment {
  id: string;
  event_id: string;
  participant_id: string;
  original_name: string;
  stored_name: string;
  file_size: number;
  mime_type: string;
  description?: string;
  uploaded_at: string;
  url?: string;
}

export interface VotingStatistics {
  event_id?: string;
  attachments_with_votes?: number;
  unique_voters?: number;
  total_assignments: number;
  completed_assignments: number;
  total_votes: number;
  completion_rate: number;
  participant_voting_status?: { [participantId: string]: boolean };
  conflicts_declared?: number;
  conflicts_by_proposal?: ProposalConflicts[];
}

export interface EventCreateInput {
  name: string;
  description: string;
  organizer: string;
  max_participants: number;
  cover_color: CoverColorId;
  category: CategoryId;
  /** Public when omitted (EVE-01). */
  visibility?: EventVisibility;
}

/** Body del PATCH /events/{id}: solo lo que cambió. The visibility is never edited (EVE-01). */
export type EventUpdate = Partial<Omit<EventCreateInput, 'visibility'>>;

/** An email in the invitees list of a private event (EVE-19). */
export interface Invitation {
  id: string;
  email: string;
  invited_at: string;
  /** Whether the invitation notice was already sent to the email. */
  notified: boolean;
  notified_at: string | null;
}

export interface InvitationList {
  invitations: Invitation[];
  /** How many emails the list admits. */
  max: number;
}

// Notificaciones in-app (S-018). `AppNotification` evita el choque con el `Notification` del DOM.
export type NotificationType =
  | 'stage_changed' | 'event_cancelled' | 'event_paused' | 'deadline_changed'
  | 'participant_registered' | 'registration_confirmed' | 'ranking_submitted'
  | 'file_reminder' | 'vote_reminder';

export interface AppNotification {
  id: string;
  type: NotificationType;
  data: Record<string, unknown>;
  event: { id: string; name: string; stage: EventStage };
  read_at: string | null;
  created_at: string;
}

export interface NotificationPage {
  notifications: AppNotification[];
  unread_count: number;
  next_cursor: string | null;
}
