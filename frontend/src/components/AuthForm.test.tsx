import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import AuthForm from "./AuthForm";

const pushMock = vi.hoisted(() => vi.fn());
const refreshMock = vi.hoisted(() => vi.fn());
vi.mock("next/navigation", () => ({
  useRouter: () => ({ push: pushMock, refresh: refreshMock }),
}));

/**
 * The forms first fetch the pre-session CSRF token, then POST. The mock
 * dispatches on the URL: the token GET always succeeds; POSTs return the
 * response the test stubbed.
 */
function stubAuthFetch(status: number, body: unknown) {
  // eslint-disable-next-line @typescript-eslint/no-explicit-any
  const fetchMock: any = vi.fn(async (url: string) => {
    if (url === "/api/v1/auth/csrf-token") {
      return { ok: true, status: 200, json: async () => ({ csrf_token: "test-pre-token" }) };
    }
    return {
      ok: status >= 200 && status < 300,
      status,
      json: async () => body,
    };
  });
  vi.stubGlobal("fetch", fetchMock);
  return fetchMock;
}

function fillSignin(email = "mary@example.com", password = "correct horse battery") {
  fireEvent.change(screen.getByLabelText(/Email address/), { target: { value: email } });
  fireEvent.change(screen.getByLabelText(/Password/), { target: { value: password } });
}

describe("AuthForm sign-in", () => {
  beforeEach(() => {
    pushMock.mockReset();
    refreshMock.mockReset();
    vi.unstubAllGlobals();
  });

  afterEach(() => {
    vi.unstubAllGlobals();
  });

  it("signs in and returns to the next page", async () => {
    const fetchMock = stubAuthFetch(200, { user: { id: 1 }, csrf_token: "x" });
    render(<AuthForm mode="signin" next="/events/7" />);
    fillSignin();
    fireEvent.click(screen.getByRole("button", { name: "Sign in" }));

    await waitFor(() => expect(pushMock).toHaveBeenCalledWith("/events/7"));
    expect(fetchMock).toHaveBeenCalledWith(
      "/api/v1/auth/login",
      expect.objectContaining({ method: "POST" }),
    );
    // The double-submit token fetched first must be echoed in the header.
    const loginCall = fetchMock.mock.calls.find((call: unknown[]) => call[0] === "/api/v1/auth/login");
    expect((loginCall?.[1] as RequestInit).headers).toMatchObject({ "X-CSRF-Token": "test-pre-token" });
    expect(refreshMock).toHaveBeenCalled();
  });

  it("rejects malformed emails before calling the server", async () => {
    const fetchMock = stubAuthFetch(200, {});
    const { container } = render(<AuthForm mode="signin" next="/" />);
    fillSignin("not-an-email");
    // fireEvent.submit bypasses the browser's own type=email validation, so
    // the component's backup validation is what is exercised here.
    const form = container.querySelector("form");
    expect(form).not.toBeNull();
    fireEvent.submit(form as HTMLFormElement);
    await waitFor(() => expect(screen.getByRole("alert").textContent).toMatch(/email address/));
    expect(fetchMock).not.toHaveBeenCalled();
  });

  it("rejects short passwords before calling the server", async () => {
    const fetchMock = stubAuthFetch(200, {});
    render(<AuthForm mode="signin" next="/" />);
    fillSignin("mary@example.com", "short");
    fireEvent.click(screen.getByRole("button", { name: "Sign in" }));
    await waitFor(() => expect(screen.getByRole("alert").textContent).toMatch(/12 characters/));
    expect(fetchMock).not.toHaveBeenCalled();
  });

  it("explains wrong credentials in plain language", async () => {
    stubAuthFetch(401, { error: { code: "invalid_credentials", message: "no" } });
    render(<AuthForm mode="signin" next="/" />);
    fillSignin();
    fireEvent.click(screen.getByRole("button", { name: "Sign in" }));
    await waitFor(() => expect(screen.getByRole("alert").textContent).toMatch(/did not match/));
  });

  it("explains disabled accounts and rate limiting", async () => {
    stubAuthFetch(403, { error: { code: "account_disabled", message: "no" } });
    render(<AuthForm mode="signin" next="/" />);
    fillSignin();
    fireEvent.click(screen.getByRole("button", { name: "Sign in" }));
    await waitFor(() => expect(screen.getByRole("alert").textContent).toMatch(/disabled/));

    vi.unstubAllGlobals();
    stubAuthFetch(429, { error: { code: "rate_limited", message: "no" } });
    fireEvent.click(screen.getByRole("button", { name: "Sign in" }));
    await waitFor(() => expect(screen.getByRole("alert").textContent).toMatch(/Too many attempts/));
  });

  it("explains unverified accounts in plain language and offers a resend", async () => {
    stubAuthFetch(403, { error: { code: "verification_required", message: "no" } });
    render(<AuthForm mode="signin" next="/" />);
    fillSignin();
    fireEvent.click(screen.getByRole("button", { name: "Sign in" }));
    await waitFor(() => expect(screen.getByRole("alert").textContent).toMatch(/not verified yet/));
    // The resend form appears inline, prefilled with the member's email —
    // nobody should have to hunt for how to get a new verification link.
    await waitFor(() =>
      expect(screen.getByRole("button", { name: /Email me a new verification link/ })).toBeTruthy(),
    );
  });

  it("handles network failure", async () => {
    vi.stubGlobal("fetch", vi.fn(async () => Promise.reject(new Error("offline"))));
    render(<AuthForm mode="signin" next="/" />);
    fillSignin();
    fireEvent.click(screen.getByRole("button", { name: "Sign in" }));
    await waitFor(() => expect(screen.getByRole("alert").textContent).toMatch(/could not be reached/));
  });

  it("falls back for unparseable error bodies and unknown errors", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn(async (url: string) => {
        if (url === "/api/v1/auth/csrf-token") {
          return { ok: true, status: 200, json: async () => ({ csrf_token: "t" }) };
        }
        return {
          ok: false,
          status: 500,
          json: async () => {
            throw new Error("bad");
          },
        };
      }),
    );
    render(<AuthForm mode="signin" next="/" />);
    fillSignin();
    fireEvent.click(screen.getByRole("button", { name: "Sign in" }));
    await waitFor(() => expect(screen.getByRole("alert").textContent).toMatch(/Something went wrong/));
  });

  it("links to registration and password recovery", () => {
    render(<AuthForm mode="signin" next="/events/7" />);
    const link = screen.getByRole("link", { name: /Create an account/ });
    expect((link as HTMLAnchorElement).href).toContain("/register");
    const forgot = screen.getByRole("link", { name: /Forgot your password/ });
    expect((forgot as HTMLAnchorElement).href).toContain("/forgot-password");
  });
});

describe("AuthForm registration", () => {
  beforeEach(() => {
    pushMock.mockReset();
    refreshMock.mockReset();
    vi.unstubAllGlobals();
  });

  afterEach(() => {
    vi.unstubAllGlobals();
  });

  function fillRegister(name = "Mary Smith", email = "mary@example.com", password = "correct horse battery") {
    fireEvent.change(screen.getByLabelText(/Your name/), { target: { value: name } });
    fillSignin(email, password);
  }

  it("registers and shows the verification guidance — no automatic sign-in", async () => {
    const fetchMock = stubAuthFetch(201, { message: "ok" });
    render(<AuthForm mode="register" next="/" />);
    fillRegister();
    fireEvent.click(screen.getByRole("button", { name: /Create my account/ }));

    // Registration never creates a session: the member sees the verification
    // guidance and a link to sign in instead of being redirected.
    await waitFor(() => expect(screen.getByRole("status").textContent).toMatch(/account is ready/));
    expect(pushMock).not.toHaveBeenCalled();
    const continueLink = screen.getByRole("link", { name: /Continue to sign in/ });
    expect((continueLink as HTMLAnchorElement).href).toContain("/signin");

    const registerCall = fetchMock.mock.calls.find((call: unknown[]) => call[0] === "/api/v1/auth/register");
    const body = JSON.parse((registerCall?.[1] as RequestInit).body as string);
    expect(body.display_name).toBe("Mary Smith");
    expect(body.email).toBe("mary@example.com");
  });

  it("requires a display name", async () => {
    const fetchMock = stubAuthFetch(201, {});
    render(<AuthForm mode="register" next="/" />);
    fillRegister(" ");
    fireEvent.click(screen.getByRole("button", { name: /Create my account/ }));
    await waitFor(() => expect(screen.getByRole("alert").textContent).toMatch(/name/));
    expect(fetchMock).not.toHaveBeenCalled();
  });

  it("uses server-provided message for password errors", async () => {
    stubAuthFetch(400, { error: { code: "invalid_password", message: "password too weak" } });
    render(<AuthForm mode="register" next="/" />);
    fillRegister();
    fireEvent.click(screen.getByRole("button", { name: /Create my account/ }));
    await waitFor(() => expect(screen.getByRole("alert").textContent).toMatch(/password too weak/));
  });

  it("links to sign in", () => {
    render(<AuthForm mode="register" next="/events/7" />);
    const link = screen.getByRole("link", { name: /Sign in/ });
    expect((link as HTMLAnchorElement).href).toContain("/signin");
  });
});
