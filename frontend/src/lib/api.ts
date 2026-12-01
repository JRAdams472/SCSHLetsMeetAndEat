import type { ClubEvent } from "./events";

/**
 * Server-side client for the Go backend API plus the mapping from the API's
 * wire shape (snake_case, separate date/time fields) to the frontend's
 * ClubEvent domain type. Server components call the backend directly through
 * API_INTERNAL_URL; the browser uses same-origin rewrites instead (see
 * next.config.ts), so these helpers run on the server only.
 */

export interface ApiEvent {
  id: number;
  title: string;
  banner_image?: string;
  event_date: string;
  start_time?: string;
  end_time?: string;
  description_md?: string;
  description_html?: string;
  location?: string;
  host_name?: string;
  host_contact?: string;
  capacity: number;
  published: boolean;
  publish_at?: string | null;
  signup_count: number;
  spots_remaining?: number;
  publication_state?: string;
}

export interface ApiUser {
  id: number;
  email: string;
  display_name: string;
  role: string;
  disabled: boolean;
}

export interface ApiSignup {
  id: number;
  event_id: number;
  user_id?: number;
  party_size: number;
  status: string;
  notes?: string;
}

export interface ApiContent {
  content_key: string;
  content_md: string;
  content_html: string;
}

function backendBaseUrl(): string {
  return process.env.API_INTERNAL_URL ?? "http://localhost:8080";
}

/** Combine the API's separate date and time fields into a local datetime. */
function localDateTime(date: string, time?: string): string {
  const hm = time && time.length >= 4 ? time : "00:00";
  return `${date}T${hm.length === 5 ? `${hm}:00` : hm}`;
}

/** Map one API event to the frontend domain type. */
export function toClubEvent(event: ApiEvent): ClubEvent {
  return {
    id: String(event.id),
    title: event.title,
    startsAt: localDateTime(event.event_date, event.start_time),
    endsAt: event.end_time ? localDateTime(event.event_date, event.end_time) : undefined,
    location: event.location || undefined,
    host: event.host_name || undefined,
    hostContact: event.host_contact || undefined,
    descriptionHtml: event.description_html || undefined,
    bannerImage: event.banner_image || undefined,
    publicationState: event.publication_state,
    capacity: event.capacity,
    signupCount: event.signup_count,
  };
}

/**
 * Thrown when the backend cannot answer honestly — unreachable, throttled
 * (429), or failing (5xx). Pages render a clear "try again" message through
 * the error boundary instead of silently showing no events or a signed-out
 * header (finding F2). Legitimate empty answers (no events, not signed in)
 * never throw.
 */
export class ServiceUnavailableError extends Error {
  constructor(message = "the server is unavailable right now") {
    super(message);
    this.name = "ServiceUnavailableError";
  }
}

/**
 * The visitor's real IP as written by the trusted edge proxy, or null when
 * there is no edge (local development) or no request context (tests, build).
 * Visitor-supplied X-Forwarded-For is never read here: only the canonical
 * X-Real-IP the edge overwrites on every request (finding F4).
 */
async function edgeClientIp(): Promise<string | null> {
  try {
    const { headers: nextHeaders } = await import("next/headers");
    const incoming = await nextHeaders();
    return incoming.get("x-real-ip");
  } catch {
    // No request context (tests, build-time evaluation): nothing to forward.
    return null;
  }
}

async function apiFetch(path: string, cookieHeader?: string): Promise<Response> {
  const headers: Record<string, string> = { Accept: "application/json" };
  if (cookieHeader) {
    headers.Cookie = cookieHeader;
  }
  const clientIp = await edgeClientIp();
  if (clientIp) {
    headers["X-Forwarded-For"] = clientIp;
  }
  let response: Response;
  try {
    response = await fetch(`${backendBaseUrl()}${path}`, {
      headers,
      cache: "no-store",
      // A hung backend must become a visible error within seconds, not a
      // page that loads forever (finding F2 — honest degradation).
      signal: AbortSignal.timeout(8000),
    });
  } catch (cause) {
    throw new ServiceUnavailableError(
      `the server could not be reached: ${cause instanceof Error ? cause.message : "unknown"}`,
    );
  }
  if (response.status === 429 || response.status >= 500) {
    throw new ServiceUnavailableError(`the server answered with status ${response.status}`);
  }
  return response;
}

/** All publicly visible events (draft and future-scheduled excluded server-side). */
export async function fetchPublicEvents(): Promise<ClubEvent[]> {
  const response = await apiFetch("/api/v1/events");
  if (!response.ok) {
    return [];
  }
  const body = (await response.json()) as { events?: ApiEvent[] };
  return (body.events ?? []).map(toClubEvent);
}

/** One publicly visible event, or null when missing, unpublished, or unreachable. */
export async function fetchPublicEvent(id: string): Promise<ClubEvent | null> {
  const response = await apiFetch(`/api/v1/events/${encodeURIComponent(id)}`);
  if (!response.ok) {
    return null;
  }
  const body = (await response.json()) as { event?: ApiEvent };
  return body.event ? toClubEvent(body.event) : null;
}

/** A CMS content block, or null when it does not exist yet. */
export async function fetchContent(key: string): Promise<ApiContent | null> {
  const response = await apiFetch(`/api/v1/content/${encodeURIComponent(key)}`);
  if (!response.ok) {
    return null;
  }
  const body = (await response.json()) as { content?: ApiContent };
  return body.content ?? null;
}

export interface SessionInfo {
  user: ApiUser;
  csrfToken: string;
  /** Whether this session completed the passkey step-up. Privileged areas
   * redirect to account security when it is false. */
  mfaVerified: boolean;
}

/**
 * The signed-in user for a forwarded session cookie, or null when signed
 * out. Server components pass the incoming request's cookie header through.
 */
export async function fetchMe(cookieHeader?: string): Promise<SessionInfo | null> {
  if (!cookieHeader || !cookieHeader.includes("meetandeat_session=")) {
    return null;
  }
  const response = await apiFetch("/api/v1/auth/me", cookieHeader);
  if (!response.ok) {
    return null;
  }
  const body = (await response.json()) as { user?: ApiUser; csrf_token?: string; mfa_verified?: boolean };
  if (!body.user || !body.csrf_token) {
    return null;
  }
  return { user: body.user, csrfToken: body.csrf_token, mfaVerified: body.mfa_verified === true };
}

/** The signed-in member's own signups (active and cancelled). */
export async function fetchMySignups(cookieHeader?: string): Promise<ApiSignup[]> {
  if (!cookieHeader || !cookieHeader.includes("meetandeat_session=")) {
    return [];
  }
  const response = await apiFetch("/api/v1/me/signups", cookieHeader);
  if (!response.ok) {
    return [];
  }
  const body = (await response.json()) as { signups?: ApiSignup[] };
  return body.signups ?? [];
}

/* ------------------------------------------------------------------ */
/* Admin server-side fetchers. These run inside server components and  */
/* forward the session cookie exactly like the member helpers above.   */
/* ------------------------------------------------------------------ */

export interface AdminRosterEntry extends ApiSignup {
  member_name?: string;
  member_email?: string;
  guest_name?: string;
  created_at?: string;
}

/** Every event including drafts and future-scheduled ones (admin only). */
export async function fetchAdminEvents(cookieHeader?: string): Promise<ApiEvent[]> {
  if (!cookieHeader) {
    return [];
  }
  const response = await apiFetch("/api/v1/admin/events", cookieHeader);
  if (!response.ok) {
    return [];
  }
  const body = (await response.json()) as { events?: ApiEvent[] };
  return body.events ?? [];
}

/** One event by id including drafts (admin only). */
export async function fetchAdminEvent(id: string, cookieHeader?: string): Promise<ApiEvent | null> {
  if (!cookieHeader) {
    return null;
  }
  const response = await apiFetch(`/api/v1/admin/events/${encodeURIComponent(id)}`, cookieHeader);
  if (!response.ok) {
    return null;
  }
  const body = (await response.json()) as { event?: ApiEvent };
  return body.event ?? null;
}

/** Email delivery status for the admin dashboard (admin only). */
export interface EmailStatus {
  enabled: boolean;
  counts: Record<string, number>;
}

/** Fetches the reminder email delivery status. Returns null on failure so the
 * dashboard can simply omit the card rather than erroring the whole page. */
export async function fetchEmailStatus(cookieHeader: string): Promise<EmailStatus | null> {
  const response = await apiFetch("/api/v1/admin/email-status", cookieHeader);
  if (!response.ok) {
    return null;
  }
  return (await response.json()) as EmailStatus;
}

/** The signup roster for one event with member names and emails (admin only). */
export async function fetchAdminRoster(id: string, cookieHeader?: string): Promise<AdminRosterEntry[]> {
  if (!cookieHeader) {
    return [];
  }
  const response = await apiFetch(`/api/v1/admin/events/${encodeURIComponent(id)}/signups`, cookieHeader);
  if (!response.ok) {
    return [];
  }
  const body = (await response.json()) as { signups?: AdminRosterEntry[] };
  return body.signups ?? [];
}

/** All registered users (admin only). */
export async function fetchAdminUsers(cookieHeader?: string): Promise<ApiUser[]> {
  if (!cookieHeader) {
    return [];
  }
  const response = await apiFetch("/api/v1/admin/users", cookieHeader);
  if (!response.ok) {
    return [];
  }
  const body = (await response.json()) as { users?: ApiUser[] };
  return body.users ?? [];
}

/** One privileged-action audit record, joined with whatever identity rows still exist. */
export interface AuditEvent {
  id: number;
  actor_id: number;
  target_id: number;
  action: string;
  old_role?: string;
  new_role?: string;
  attestation_method?: string;
  actor_email?: string;
  actor_name?: string;
  target_email?: string;
  target_name?: string;
  created_at?: string;
}

/** Privileged-action audit log, newest first (superuser only). */
export async function fetchAdminAuditEvents(cookieHeader?: string): Promise<AuditEvent[] | null> {
  if (!cookieHeader) {
    return null;
  }
  const response = await apiFetch("/api/v1/admin/audit", cookieHeader);
  if (!response.ok) {
    return null;
  }
  const body = (await response.json()) as { events?: AuditEvent[] };
  return body.events ?? [];
}

/** All CMS content blocks (admin only). */
export async function fetchAdminContentList(cookieHeader?: string): Promise<ApiContent[]> {
  if (!cookieHeader) {
    return [];
  }
  const response = await apiFetch("/api/v1/admin/content", cookieHeader);
  if (!response.ok) {
    return [];
  }
  const body = (await response.json()) as { content?: ApiContent[] };
  return body.content ?? [];
}

/**
 * Publication state in plain language for admin screens. The backend already
 * computes the machine state; this adds the admin-facing badge copy.
 */
export function publicationBadge(event: ApiEvent): { label: string; tone: "live" | "scheduled" | "draft" } {
  const state = event.publication_state ?? (event.published ? "live" : "draft");
  if (state === "live") {
    return { label: "Visible on the site", tone: "live" };
  }
  if (state === "scheduled") {
    return { label: "Scheduled — hidden for now", tone: "scheduled" };
  }
  return { label: "Draft — not published", tone: "draft" };
}
