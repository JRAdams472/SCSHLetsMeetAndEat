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

async function apiFetch(path: string, cookieHeader?: string): Promise<Response> {
  const headers: Record<string, string> = { Accept: "application/json" };
  if (cookieHeader) {
    headers.Cookie = cookieHeader;
  }
  return fetch(`${backendBaseUrl()}${path}`, {
    headers,
    cache: "no-store",
  });
}

/** All publicly visible events (draft and future-scheduled excluded server-side). */
export async function fetchPublicEvents(): Promise<ClubEvent[]> {
  try {
    const response = await apiFetch("/api/v1/events");
    if (!response.ok) {
      return [];
    }
    const body = (await response.json()) as { events?: ApiEvent[] };
    return (body.events ?? []).map(toClubEvent);
  } catch {
    return [];
  }
}

/** One publicly visible event, or null when missing, unpublished, or unreachable. */
export async function fetchPublicEvent(id: string): Promise<ClubEvent | null> {
  try {
    const response = await apiFetch(`/api/v1/events/${encodeURIComponent(id)}`);
    if (!response.ok) {
      return null;
    }
    const body = (await response.json()) as { event?: ApiEvent };
    return body.event ? toClubEvent(body.event) : null;
  } catch {
    return null;
  }
}

/** A CMS content block, or null when it does not exist yet. */
export async function fetchContent(key: string): Promise<ApiContent | null> {
  try {
    const response = await apiFetch(`/api/v1/content/${encodeURIComponent(key)}`);
    if (!response.ok) {
      return null;
    }
    const body = (await response.json()) as { content?: ApiContent };
    return body.content ?? null;
  } catch {
    return null;
  }
}

export interface SessionInfo {
  user: ApiUser;
  csrfToken: string;
}

/**
 * The signed-in user for a forwarded session cookie, or null when signed
 * out. Server components pass the incoming request's cookie header through.
 */
export async function fetchMe(cookieHeader?: string): Promise<SessionInfo | null> {
  if (!cookieHeader || !cookieHeader.includes("meetandeat_session=")) {
    return null;
  }
  try {
    const response = await apiFetch("/api/v1/auth/me", cookieHeader);
    if (!response.ok) {
      return null;
    }
    const body = (await response.json()) as { user?: ApiUser; csrf_token?: string };
    if (!body.user || !body.csrf_token) {
      return null;
    }
    return { user: body.user, csrfToken: body.csrf_token };
  } catch {
    return null;
  }
}

/** The signed-in member's own signups (active and cancelled). */
export async function fetchMySignups(cookieHeader?: string): Promise<ApiSignup[]> {
  if (!cookieHeader || !cookieHeader.includes("meetandeat_session=")) {
    return [];
  }
  try {
    const response = await apiFetch("/api/v1/me/signups", cookieHeader);
    if (!response.ok) {
      return [];
    }
    const body = (await response.json()) as { signups?: ApiSignup[] };
    return body.signups ?? [];
  } catch {
    return [];
  }
}
