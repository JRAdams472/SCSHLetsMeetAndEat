import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import SignupPanel from "./SignupPanel";

const refreshMock = vi.hoisted(() => vi.fn());
vi.mock("next/navigation", () => ({
  useRouter: () => ({ push: vi.fn(), refresh: refreshMock }),
}));

const baseProps = {
  eventId: "7",
  spotsRemaining: 5,
  capacity: 20,
  signedIn: true,
  csrfToken: "csrf-token",
  activeSignup: null,
};

function stubFetchOnce(status: number, body: unknown) {
  const fetchMock = vi.fn(async () => ({
    ok: status >= 200 && status < 300,
    status,
    json: async () => body,
  }));
  vi.stubGlobal("fetch", fetchMock);
  return fetchMock;
}

describe("SignupPanel", () => {
  beforeEach(() => {
    refreshMock.mockReset();
    vi.unstubAllGlobals();
  });

  afterEach(() => {
    vi.unstubAllGlobals();
  });

  it("invites signed-out visitors to sign in or create an account", () => {
    render(<SignupPanel {...baseProps} signedIn={false} csrfToken={null} />);
    const signIn = screen.getByRole("link", { name: /Sign in to sign up/ });
    expect((signIn as HTMLAnchorElement).href).toContain("/signin?next=/events/7");
    expect(screen.getByRole("link", { name: /Create an account/ })).toBeTruthy();
  });

  it("tells signed-out visitors honestly when the event is full", () => {
    render(<SignupPanel {...baseProps} signedIn={false} csrfToken={null} spotsRemaining={0} />);
    expect(screen.getByText(/This event is full/)).toBeTruthy();
    expect(screen.queryByRole("link", { name: /Sign in to sign up/ })).toBeNull();
  });

  it("offers party sizes 1 through 4", () => {
    render(<SignupPanel {...baseProps} />);
    const select = screen.getByLabelText(/How many people/) as HTMLSelectElement;
    const values = Array.from(select.options).map((option) => option.value);
    expect(values).toEqual(["1", "2", "3", "4"]);
  });

  it("signs up with the chosen party size and notes", async () => {
    const fetchMock = stubFetchOnce(201, { signup: { id: 9, party_size: 3, status: "confirmed" } });
    render(<SignupPanel {...baseProps} />);
    fireEvent.change(screen.getByLabelText(/How many people/), { target: { value: "3" } });
    fireEvent.change(screen.getByLabelText(/Notes for the host/), { target: { value: "bringing pie" } });
    fireEvent.click(screen.getByRole("button", { name: /Save my seat/ }));

    await waitFor(() => expect(screen.getByText(/You are signed up/)).toBeTruthy());
    expect(fetchMock).toHaveBeenCalledWith(
      "/api/v1/events/7/signups",
      expect.objectContaining({
        method: "POST",
        headers: expect.objectContaining({ "X-CSRF-Token": "csrf-token" }),
        body: JSON.stringify({ party_size: 3, notes: "bringing pie" }),
      }),
    );
    expect(refreshMock).toHaveBeenCalled();
  });

  it("explains when the event fills up underneath the member", async () => {
    stubFetchOnce(409, { error: { code: "event_full", message: "event is full" } });
    render(<SignupPanel {...baseProps} />);
    fireEvent.click(screen.getByRole("button", { name: /Save my seat/ }));
    await waitFor(() =>
      expect(screen.getByRole("alert").textContent).toMatch(/just filled up/),
    );
  });

  it("explains duplicate signups in plain language", async () => {
    stubFetchOnce(409, { error: { code: "duplicate_signup", message: "duplicate" } });
    render(<SignupPanel {...baseProps} />);
    fireEvent.click(screen.getByRole("button", { name: /Save my seat/ }));
    await waitFor(() =>
      expect(screen.getByRole("alert").textContent).toMatch(/already signed up/),
    );
  });

  it("handles expired sessions and network failures", async () => {
    stubFetchOnce(401, { error: { code: "unauthenticated", message: "no" } });
    render(<SignupPanel {...baseProps} />);
    fireEvent.click(screen.getByRole("button", { name: /Save my seat/ }));
    await waitFor(() => expect(screen.getByRole("alert").textContent).toMatch(/sign in again/));

    vi.unstubAllGlobals();
    vi.stubGlobal("fetch", vi.fn(async () => Promise.reject(new Error("offline"))));
    fireEvent.click(screen.getByRole("button", { name: /Save my seat/ }));
    await waitFor(() => expect(screen.getByRole("alert").textContent).toMatch(/could not reach the server/));
  });

  it("shows an existing reservation with a cancel control", () => {
    render(<SignupPanel {...baseProps} activeSignup={{ id: 11, partySize: 2 }} />);
    expect(screen.getByText(/Your party: 2 people/)).toBeTruthy();
    expect(screen.getByRole("button", { name: /Cancel my signup/ })).toBeTruthy();
    expect(screen.queryByLabelText(/How many people/)).toBeNull();
  });

  it("cancels an existing reservation and offers the form again", async () => {
    const fetchMock = stubFetchOnce(200, { signup: { id: 11, status: "cancelled" } });
    render(<SignupPanel {...baseProps} activeSignup={{ id: 11, partySize: 2 }} />);
    fireEvent.click(screen.getByRole("button", { name: /Cancel my signup/ }));

    await waitFor(() => expect(screen.getByLabelText(/How many people/)).toBeTruthy());
    expect(fetchMock).toHaveBeenCalledWith(
      "/api/v1/signups/11",
      expect.objectContaining({ method: "DELETE" }),
    );
    expect(screen.getByText(/earlier signup was cancelled/)).toBeTruthy();
    expect(refreshMock).toHaveBeenCalled();
  });

  it("reports cancellation failures", async () => {
    stubFetchOnce(500, { error: { code: "internal_error", message: "boom" } });
    render(<SignupPanel {...baseProps} activeSignup={{ id: 11, partySize: 2 }} />);
    fireEvent.click(screen.getByRole("button", { name: /Cancel my signup/ }));
    await waitFor(() => expect(screen.getByRole("alert")).toBeTruthy());

    vi.unstubAllGlobals();
    vi.stubGlobal("fetch", vi.fn(async () => Promise.reject(new Error("offline"))));
    fireEvent.click(screen.getByRole("button", { name: /Cancel my signup/ }));
    await waitFor(() =>
      expect(screen.getByRole("alert").textContent).toMatch(/could not reach the server/),
    );
  });

  it("shows the full state to signed-in members too", () => {
    render(<SignupPanel {...baseProps} spotsRemaining={0} />);
    expect(screen.getByText(/This event is full/)).toBeTruthy();
    expect(screen.queryByLabelText(/How many people/)).toBeNull();
  });

  it("does nothing without a csrf token", async () => {
    const fetchMock = stubFetchOnce(201, {});
    render(<SignupPanel {...baseProps} csrfToken={null} signedIn={true} />);
    fireEvent.click(screen.getByRole("button", { name: /Save my seat/ }));
    await new Promise((resolve) => setTimeout(resolve, 20));
    expect(fetchMock).not.toHaveBeenCalled();
  });

  it("handles event_unavailable and fallback error codes", async () => {
    stubFetchOnce(409, { error: { code: "event_unavailable", message: "no" } });
    render(<SignupPanel {...baseProps} />);
    fireEvent.click(screen.getByRole("button", { name: /Save my seat/ }));
    await waitFor(() => expect(screen.getByRole("alert").textContent).toMatch(/not open for sign-ups/));
  });

  it("falls back to server and default messages for unknown errors", async () => {
    stubFetchOnce(500, { error: { code: "internal_error", message: "server exploded" } });
    render(<SignupPanel {...baseProps} />);
    fireEvent.click(screen.getByRole("button", { name: /Save my seat/ }));
    await waitFor(() => expect(screen.getByRole("alert").textContent).toMatch(/server exploded/));

    vi.unstubAllGlobals();
    vi.stubGlobal(
      "fetch",
      vi.fn(async () => ({ ok: false, status: 500, json: async () => { throw new Error("bad json"); } })),
    );
    fireEvent.click(screen.getByRole("button", { name: /Save my seat/ }));
    await waitFor(() => expect(screen.getByRole("alert").textContent).toMatch(/did not go through/));
  });
});

describe("SignupPanel immediate cancellation", () => {
  it("offers cancellation right after signing up — no refresh needed", async () => {
    const fetchMock = vi.fn()
      .mockResolvedValueOnce({ ok: true, status: 201, json: async () => ({ signup: { id: 42, party_size: 2, status: "confirmed" } }) })
      .mockResolvedValueOnce({ ok: true, status: 200, json: async () => ({ signup: { id: 42, status: "cancelled" } }) });
    // eslint-disable-next-line @typescript-eslint/no-explicit-any
    vi.stubGlobal("fetch", fetchMock as any);
    render(<SignupPanel {...baseProps} />);
    fireEvent.click(screen.getByRole("button", { name: /Save my seat/ }));

    // The cancel control is part of the confirmation itself.
    await waitFor(() => expect(screen.getByRole("button", { name: /Cancel my signup/ })).toBeTruthy());
    fireEvent.click(screen.getByRole("button", { name: /Cancel my signup/ }));

    await waitFor(() => expect(screen.getByLabelText(/How many people/)).toBeTruthy());
    expect(fetchMock).toHaveBeenLastCalledWith(
      "/api/v1/signups/42",
      expect.objectContaining({ method: "DELETE" }),
    );
    expect(screen.queryByText(/refresh the page/i)).toBeNull();
  });
});
