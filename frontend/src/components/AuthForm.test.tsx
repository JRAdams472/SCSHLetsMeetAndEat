import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import AuthForm from "./AuthForm";

const pushMock = vi.hoisted(() => vi.fn());
const refreshMock = vi.hoisted(() => vi.fn());
vi.mock("next/navigation", () => ({
  useRouter: () => ({ push: pushMock, refresh: refreshMock }),
}));

function stubFetchOnce(status: number, body: unknown) {
  // eslint-disable-next-line @typescript-eslint/no-explicit-any
  const fetchMock: any = vi.fn(async () => ({
    ok: status >= 200 && status < 300,
    status,
    json: async () => body,
  }));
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
    const fetchMock = stubFetchOnce(200, { user: { id: 1 }, csrf_token: "x" });
    render(<AuthForm mode="signin" next="/events/7" />);
    fillSignin();
    fireEvent.click(screen.getByRole("button", { name: "Sign in" }));

    await waitFor(() => expect(pushMock).toHaveBeenCalledWith("/events/7"));
    expect(fetchMock).toHaveBeenCalledWith(
      "/api/v1/auth/login",
      expect.objectContaining({ method: "POST" }),
    );
    expect(refreshMock).toHaveBeenCalled();
  });

  it("rejects malformed emails before calling the server", async () => {
    const fetchMock = stubFetchOnce(200, {});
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
    const fetchMock = stubFetchOnce(200, {});
    render(<AuthForm mode="signin" next="/" />);
    fillSignin("mary@example.com", "short");
    fireEvent.click(screen.getByRole("button", { name: "Sign in" }));
    await waitFor(() => expect(screen.getByRole("alert").textContent).toMatch(/12 characters/));
    expect(fetchMock).not.toHaveBeenCalled();
  });

  it("explains wrong credentials in plain language", async () => {
    stubFetchOnce(401, { error: { code: "invalid_credentials", message: "no" } });
    render(<AuthForm mode="signin" next="/" />);
    fillSignin();
    fireEvent.click(screen.getByRole("button", { name: "Sign in" }));
    await waitFor(() => expect(screen.getByRole("alert").textContent).toMatch(/did not match/));
  });

  it("explains disabled accounts and rate limiting", async () => {
    stubFetchOnce(403, { error: { code: "account_disabled", message: "no" } });
    render(<AuthForm mode="signin" next="/" />);
    fillSignin();
    fireEvent.click(screen.getByRole("button", { name: "Sign in" }));
    await waitFor(() => expect(screen.getByRole("alert").textContent).toMatch(/disabled/));

    vi.unstubAllGlobals();
    stubFetchOnce(429, { error: { code: "rate_limited", message: "no" } });
    fireEvent.click(screen.getByRole("button", { name: "Sign in" }));
    await waitFor(() => expect(screen.getByRole("alert").textContent).toMatch(/Too many attempts/));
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
      vi.fn(async () => ({ ok: false, status: 500, json: async () => { throw new Error("bad"); } })),
    );
    render(<AuthForm mode="signin" next="/" />);
    fillSignin();
    fireEvent.click(screen.getByRole("button", { name: "Sign in" }));
    await waitFor(() => expect(screen.getByRole("alert").textContent).toMatch(/Something went wrong/));
  });

  it("links to registration", () => {
    render(<AuthForm mode="signin" next="/events/7" />);
    const link = screen.getByRole("link", { name: /Create an account/ });
    expect((link as HTMLAnchorElement).href).toContain("/register");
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

  it("registers a new account with display name", async () => {
    const fetchMock = stubFetchOnce(201, { user: { id: 1 }, csrf_token: "x" });
    render(<AuthForm mode="register" next="/" />);
    fillRegister();
    fireEvent.click(screen.getByRole("button", { name: /Create my account/ }));

    await waitFor(() => expect(pushMock).toHaveBeenCalledWith("/"));
    const body = JSON.parse((fetchMock.mock.calls[0][1] as RequestInit).body as string);
    expect(body.display_name).toBe("Mary Smith");
    expect(body.email).toBe("mary@example.com");
    expect((fetchMock.mock.calls[0][0] as string)).toBe("/api/v1/auth/register");
  });

  it("requires a display name", async () => {
    const fetchMock = stubFetchOnce(201, {});
    render(<AuthForm mode="register" next="/" />);
    fillRegister(" ");
    fireEvent.click(screen.getByRole("button", { name: /Create my account/ }));
    await waitFor(() => expect(screen.getByRole("alert").textContent).toMatch(/name/));
    expect(fetchMock).not.toHaveBeenCalled();
  });

  it("explains duplicate accounts", async () => {
    stubFetchOnce(409, { error: { code: "email_taken", message: "no" } });
    render(<AuthForm mode="register" next="/" />);
    fillRegister();
    fireEvent.click(screen.getByRole("button", { name: /Create my account/ }));
    await waitFor(() => expect(screen.getByRole("alert").textContent).toMatch(/already exists/));
  });

  it("uses server-provided message for other errors", async () => {
    stubFetchOnce(400, { error: { code: "invalid_password", message: "password too weak" } });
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

  it("falls back to home for unsafe next values", async () => {
    stubFetchOnce(201, { user: { id: 1 }, csrf_token: "x" });
    render(<AuthForm mode="register" next="https://evil.example.com" />);
    fillRegister();
    fireEvent.click(screen.getByRole("button", { name: /Create my account/ }));
    await waitFor(() => expect(pushMock).toHaveBeenCalledWith("/"));
  });
});
