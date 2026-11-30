import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import {
  fetchContent,
  fetchMe,
  fetchMySignups,
  fetchPublicEvent,
  fetchPublicEvents,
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

  it("fetchPublicEvents returns empty list on error responses", async () => {
    stubFetch(500, {});
    expect(await fetchPublicEvents()).toEqual([]);
  });

  it("fetchPublicEvents returns empty list when fetch throws", async () => {
    vi.stubGlobal("fetch", vi.fn(async () => Promise.reject(new Error("down"))));
    expect(await fetchPublicEvents()).toEqual([]);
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
    expect(await fetchPublicEvent("7")).toBeNull();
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
    expect(await fetchContent("home.about")).toBeNull();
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
    expect(await fetchMe("meetandeat_session=abc")).toBeNull();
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
    expect(await fetchMySignups("meetandeat_session=abc")).toEqual([]);

    vi.unstubAllGlobals();
    vi.stubGlobal("fetch", vi.fn(async () => Promise.reject(new Error("down"))));
    expect(await fetchMySignups("meetandeat_session=abc")).toEqual([]);
  });
});
