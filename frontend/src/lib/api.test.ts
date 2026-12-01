import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import {
  ServiceUnavailableError,
  fetchAdminContentList,
  fetchAdminEvent,
  fetchAdminEvents,
  fetchAdminRoster,
  fetchAdminAuditEvents,
  fetchAdminUsers,
  fetchContent,
  fetchMe,
  fetchMySignups,
  fetchPublicEvent,
  fetchPublicEvents,
  publicationBadge,
  toClubEvent,
  type ApiEvent,
} from "./api";

const apiEvent: ApiEvent = {
  id: 7,
  title: "Holiday dinner",
  banner_image: "https://example.com/banner.jpg",
  event_date: "2026-12-24",
  start_time: "18:00",
  end_time: "20:00",
  description_html: "<p>A festive evening.</p>",
  location: "Ballroom",
  host_name: "Club host",
  host_contact: "host@example.com",
  capacity: 60,
  published: true,
  signup_count: 15,
  spots_remaining: 45,
  publication_state: "live",
};

describe("toClubEvent", () => {
  it("combines date and time fields into local datetimes", () => {
    const event = toClubEvent(apiEvent);
    expect(event.id).toBe("7");
    expect(event.startsAt).toBe("2026-12-24T18:00:00");
    expect(event.endsAt).toBe("2026-12-24T20:00:00");
    expect(event.title).toBe("Holiday dinner");
    expect(event.capacity).toBe(60);
    expect(event.signupCount).toBe(15);
    expect(event.location).toBe("Ballroom");
    expect(event.host).toBe("Club host");
    expect(event.hostContact).toBe("host@example.com");
    expect(event.bannerImage).toBe("https://example.com/banner.jpg");
    expect(event.descriptionHtml).toBe("<p>A festive evening.</p>");
    expect(event.publicationState).toBe("live");
  });

  it("handles missing optional fields", () => {
    const event = toClubEvent({
      id: 3,
      title: "Simple lunch",
      event_date: "2027-01-05",
      capacity: 10,
      published: true,
      signup_count: 0,
    });
    expect(event.endsAt).toBeUndefined();
    expect(event.location).toBeUndefined();
    expect(event.bannerImage).toBeUndefined();
    expect(event.startsAt).toBe("2027-01-05T00:00:00");
  });
});

describe("API fetch helpers", () => {
  beforeEach(() => {
    vi.unstubAllGlobals();
  });

  afterEach(() => {
    vi.unstubAllGlobals();
  });

  function stubFetch(status: number, body: unknown) {
    const fetchMock = vi.fn(async () => ({
      ok: status >= 200 && status < 300,
      status,
      json: async () => body,
    }));
    vi.stubGlobal("fetch", fetchMock);
    return fetchMock;
  }

  it("fetchPublicEvents maps API events", async () => {
    stubFetch(200, { events: [apiEvent] });
    const events = await fetchPublicEvents();
    expect(events).toHaveLength(1);
    expect(events[0].title).toBe("Holiday dinner");
  });

  it("fetchPublicEvents throws when the backend cannot answer honestly", async () => {
    // Honest degradation (finding F2): throttling and server failure must
    // surface as a visible error, never as a silent empty calendar.
    stubFetch(500, {});
    await expect(fetchPublicEvents()).rejects.toBeInstanceOf(ServiceUnavailableError);

    vi.unstubAllGlobals();
    stubFetch(429, {});
    await expect(fetchPublicEvents()).rejects.toBeInstanceOf(ServiceUnavailableError);

    vi.unstubAllGlobals();
    vi.stubGlobal("fetch", vi.fn(async () => Promise.reject(new Error("down"))));
    await expect(fetchPublicEvents()).rejects.toBeInstanceOf(ServiceUnavailableError);
  });

  it("fetchPublicEvent returns one event or null", async () => {
    stubFetch(200, { event: apiEvent });
    const event = await fetchPublicEvent("7");
    expect(event?.id).toBe("7");

    vi.unstubAllGlobals();
    stubFetch(404, {});
    expect(await fetchPublicEvent("missing")).toBeNull();

    vi.unstubAllGlobals();
    vi.stubGlobal("fetch", vi.fn(async () => Promise.reject(new Error("down"))));
    await expect(fetchPublicEvent("7")).rejects.toBeInstanceOf(ServiceUnavailableError);
  });

  it("fetchContent returns null for missing blocks", async () => {
    stubFetch(404, {});
    expect(await fetchContent("home.about")).toBeNull();

    vi.unstubAllGlobals();
    stubFetch(200, { content: { content_key: "home.about", content_md: "x", content_html: "<p>x</p>" } });
    const content = await fetchContent("home.about");
    expect(content?.content_html).toBe("<p>x</p>");

    vi.unstubAllGlobals();
    vi.stubGlobal("fetch", vi.fn(async () => Promise.reject(new Error("down"))));
    await expect(fetchContent("home.about")).rejects.toBeInstanceOf(ServiceUnavailableError);
  });

  it("fetchMe returns null without a session cookie", async () => {
    const fetchMock = stubFetch(200, {});
    expect(await fetchMe("")).toBeNull();
    expect(fetchMock).not.toHaveBeenCalled();
  });

  it("fetchMe resolves the session user and csrf token", async () => {
    const fetchMock = stubFetch(200, {
      user: { id: 1, email: "a@example.com", display_name: "A", role: "member", disabled: false },
      csrf_token: "token-1",
    });
    const session = await fetchMe("meetandeat_session=abc");
    expect(session?.user.display_name).toBe("A");
    expect(session?.csrfToken).toBe("token-1");
    expect(fetchMock).toHaveBeenCalledWith(
      expect.stringContaining("/api/v1/auth/me"),
      expect.objectContaining({ headers: expect.objectContaining({ Cookie: "meetandeat_session=abc" }) }),
    );
  });

  it("fetchMe returns null on 401 or malformed bodies", async () => {
    stubFetch(401, {});
    expect(await fetchMe("meetandeat_session=abc")).toBeNull();

    vi.unstubAllGlobals();
    stubFetch(200, {});
    expect(await fetchMe("meetandeat_session=abc")).toBeNull();

    vi.unstubAllGlobals();
    vi.stubGlobal("fetch", vi.fn(async () => Promise.reject(new Error("down"))));
    // An unreachable backend must never look like "signed out" (finding F2).
    await expect(fetchMe("meetandeat_session=abc")).rejects.toBeInstanceOf(ServiceUnavailableError);
  });

  it("fetchMySignups returns signups only with a session", async () => {
    const fetchMock = stubFetch(200, {
      signups: [{ id: 1, event_id: 7, user_id: 2, party_size: 2, status: "confirmed" }],
    });
    expect(await fetchMySignups("")).toEqual([]);
    expect(fetchMock).not.toHaveBeenCalled();

    const signups = await fetchMySignups("meetandeat_session=abc");
    expect(signups).toHaveLength(1);
    expect(signups[0].party_size).toBe(2);

    vi.unstubAllGlobals();
    stubFetch(500, {});
    await expect(fetchMySignups("meetandeat_session=abc")).rejects.toBeInstanceOf(ServiceUnavailableError);

    vi.unstubAllGlobals();
    vi.stubGlobal("fetch", vi.fn(async () => Promise.reject(new Error("down"))));
    await expect(fetchMySignups("meetandeat_session=abc")).rejects.toBeInstanceOf(ServiceUnavailableError);
  });
});

describe("admin fetch helpers", () => {
  beforeEach(() => {
    vi.unstubAllGlobals();
  });

  afterEach(() => {
    vi.unstubAllGlobals();
  });

  function stubFetch(status: number, body: unknown) {
    const fetchMock = vi.fn(async () => ({
      ok: status >= 200 && status < 300,
      status,
      json: async () => body,
    }));
    vi.stubGlobal("fetch", fetchMock);
    return fetchMock;
  }

  it("fetchAdminEvents returns the full event list", async () => {
    const fetchMock = stubFetch(200, { events: [apiEvent] });
    const events = await fetchAdminEvents("meetandeat_session=abc");
    expect(events).toHaveLength(1);
    const [url] = fetchMock.mock.calls[0] as unknown as [string];
    expect(url).toContain("/api/v1/admin/events");
  });

  it("fetchAdminEvents returns empty without a cookie and throws on failure", async () => {
    expect(await fetchAdminEvents("")).toEqual([]);
    expect(await fetchAdminEvents(undefined)).toEqual([]);
    stubFetch(500, {});
    await expect(fetchAdminEvents("meetandeat_session=abc")).rejects.toBeInstanceOf(ServiceUnavailableError);
    vi.unstubAllGlobals();
    vi.stubGlobal("fetch", vi.fn(async () => Promise.reject(new Error("down"))));
    await expect(fetchAdminEvents("meetandeat_session=abc")).rejects.toBeInstanceOf(ServiceUnavailableError);
  });

  it("fetchAdminEvent returns one event or null", async () => {
    stubFetch(200, { event: apiEvent });
    expect(await fetchAdminEvent("7", "meetandeat_session=abc")).not.toBeNull();
    expect(await fetchAdminEvent("7", "")).toBeNull();

    vi.unstubAllGlobals();
    stubFetch(404, {});
    expect(await fetchAdminEvent("7", "meetandeat_session=abc")).toBeNull();

    vi.unstubAllGlobals();
    vi.stubGlobal("fetch", vi.fn(async () => Promise.reject(new Error("down"))));
    await expect(fetchAdminEvent("7", "meetandeat_session=abc")).rejects.toBeInstanceOf(ServiceUnavailableError);
  });

  it("fetchAdminRoster returns roster entries with member details", async () => {
    const fetchMock = stubFetch(200, {
      signups: [
        {
          id: 1,
          event_id: 7,
          user_id: 2,
          party_size: 3,
          status: "confirmed",
          member_name: "Mary Smith",
          member_email: "mary@example.com",
        },
      ],
    });
    const roster = await fetchAdminRoster("7", "meetandeat_session=abc");
    expect(roster).toHaveLength(1);
    expect(roster[0].member_name).toBe("Mary Smith");
    const [url] = fetchMock.mock.calls[0] as unknown as [string];
    expect(url).toContain("/api/v1/admin/events/7/signups");

    expect(await fetchAdminRoster("7", "")).toEqual([]);
    vi.unstubAllGlobals();
    stubFetch(500, {});
    await expect(fetchAdminRoster("7", "meetandeat_session=abc")).rejects.toBeInstanceOf(ServiceUnavailableError);
    vi.unstubAllGlobals();
    vi.stubGlobal("fetch", vi.fn(async () => Promise.reject(new Error("down"))));
    await expect(fetchAdminRoster("7", "meetandeat_session=abc")).rejects.toBeInstanceOf(ServiceUnavailableError);
  });

  it("fetchAdminUsers returns the user list", async () => {
    stubFetch(200, {
      users: [{ id: 1, email: "a@example.com", display_name: "A", role: "member", disabled: false }],
    });
    const users = await fetchAdminUsers("meetandeat_session=abc");
    expect(users).toHaveLength(1);

    expect(await fetchAdminUsers("")).toEqual([]);
    vi.unstubAllGlobals();
    // A legitimate refusal (not an admin) is an empty answer, not an error.
    stubFetch(403, {});
    expect(await fetchAdminUsers("meetandeat_session=abc")).toEqual([]);
    vi.unstubAllGlobals();
    vi.stubGlobal("fetch", vi.fn(async () => Promise.reject(new Error("down"))));
    await expect(fetchAdminUsers("meetandeat_session=abc")).rejects.toBeInstanceOf(ServiceUnavailableError);
  });

  it("fetchAdminAuditEvents returns the audit log", async () => {
    stubFetch(200, {
      events: [
        {
          id: 1,
          actor_id: 2,
          target_id: 3,
          action: "disable",
          actor_email: "super@example.com",
          target_email: "member@example.com",
          created_at: "2026-01-01 10:00:00",
        },
      ],
    });
    const events = await fetchAdminAuditEvents("meetandeat_session=abc");
    expect(events).toHaveLength(1);
    expect(events?.[0].action).toBe("disable");

    expect(await fetchAdminAuditEvents("")).toBeNull();
    vi.unstubAllGlobals();
    // A legitimate refusal (not the superuser) is a null answer, not an error.
    stubFetch(403, {});
    expect(await fetchAdminAuditEvents("meetandeat_session=abc")).toBeNull();
    vi.unstubAllGlobals();
    vi.stubGlobal("fetch", vi.fn(async () => Promise.reject(new Error("down"))));
    await expect(fetchAdminAuditEvents("meetandeat_session=abc")).rejects.toBeInstanceOf(ServiceUnavailableError);
  });

  it("fetchAdminContentList returns content blocks", async () => {
    stubFetch(200, {
      content: [{ content_key: "home.about", content_md: "hi", content_html: "<p>hi</p>" }],
    });
    const blocks = await fetchAdminContentList("meetandeat_session=abc");
    expect(blocks).toHaveLength(1);
    expect(blocks[0].content_key).toBe("home.about");

    expect(await fetchAdminContentList("")).toEqual([]);
    vi.unstubAllGlobals();
    stubFetch(500, {});
    await expect(fetchAdminContentList("meetandeat_session=abc")).rejects.toBeInstanceOf(ServiceUnavailableError);
    vi.unstubAllGlobals();
    vi.stubGlobal("fetch", vi.fn(async () => Promise.reject(new Error("down"))));
    await expect(fetchAdminContentList("meetandeat_session=abc")).rejects.toBeInstanceOf(ServiceUnavailableError);
  });
});

describe("publicationBadge", () => {
  it("describes a live event", () => {
    const badge = publicationBadge({ ...apiEvent, publication_state: "live" });
    expect(badge.tone).toBe("live");
    expect(badge.label).toMatch(/visible/i);
  });

  it("describes a scheduled event", () => {
    const badge = publicationBadge({ ...apiEvent, publication_state: "scheduled" });
    expect(badge.tone).toBe("scheduled");
    expect(badge.label).toMatch(/hidden/i);
  });

  it("describes a draft", () => {
    const badge = publicationBadge({ ...apiEvent, publication_state: "draft", published: false });
    expect(badge.tone).toBe("draft");
    expect(badge.label).toMatch(/draft/i);
  });

  it("falls back to the published flag when the state is missing", () => {
    expect(publicationBadge({ ...apiEvent, publication_state: undefined, published: true }).tone).toBe("live");
    expect(publicationBadge({ ...apiEvent, publication_state: undefined, published: false }).tone).toBe("draft");
  });
});
