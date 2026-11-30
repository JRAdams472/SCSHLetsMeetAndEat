import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import ForgotPasswordForm from "./ForgotPasswordForm";
import ResetPasswordForm from "./ResetPasswordForm";
import VerifyEmailForm from "./VerifyEmailForm";

vi.mock("next/navigation", () => ({
  useSearchParams: () => new URLSearchParams("token=test-token-abc"),
  useRouter: () => ({ push: vi.fn(), refresh: vi.fn() }),
}));

function stubAuthFetch(status: number, body: unknown) {
  // eslint-disable-next-line @typescript-eslint/no-explicit-any
  const fetchMock: any = vi.fn(async (url: string) => {
    if (url === "/api/v1/auth/csrf-token") {
      return { ok: true, status: 200, json: async () => ({ csrf_token: "pre-token" }) };
    }
    return { ok: status >= 200 && status < 300, status, json: async () => body };
  });
  vi.stubGlobal("fetch", fetchMock);
  return fetchMock;
}

beforeEach(() => vi.unstubAllGlobals());
afterEach(() => vi.unstubAllGlobals());

describe("ForgotPasswordForm", () => {
  it("sends the request and shows the generic confirmation", async () => {
    const fetchMock = stubAuthFetch(200, { message: "ok" });
    render(<ForgotPasswordForm />);
    fireEvent.change(screen.getByLabelText(/Email address/), { target: { value: "mary@example.com" } });
    fireEvent.click(screen.getByRole("button", { name: /Send me a reset link/ }));
    await waitFor(() => expect(screen.getByRole("status").textContent).toMatch(/Check your email/));
    const call = fetchMock.mock.calls.find((c: unknown[]) => c[0] === "/api/v1/auth/forgot-password");
    expect(call).toBeTruthy();
    expect((call?.[1] as RequestInit).headers).toMatchObject({ "X-CSRF-Token": "pre-token" });
  });

  it("rejects malformed emails before calling the server", async () => {
    const fetchMock = stubAuthFetch(200, {});
    const { container } = render(<ForgotPasswordForm />);
    fireEvent.change(screen.getByLabelText(/Email address/), { target: { value: "nope" } });
    // fireEvent.submit bypasses the browser's own type=email validation, so
    // the component's backup validation is what is exercised here.
    const form = container.querySelector("form");
    fireEvent.submit(form as HTMLFormElement);
    await waitFor(() => expect(screen.getByRole("alert").textContent).toMatch(/email address/));
    expect(fetchMock).not.toHaveBeenCalled();
  });

  it("explains server and network failures", async () => {
    stubAuthFetch(500, {});
    render(<ForgotPasswordForm />);
    fireEvent.change(screen.getByLabelText(/Email address/), { target: { value: "mary@example.com" } });
    fireEvent.click(screen.getByRole("button", { name: /Send me a reset link/ }));
    await waitFor(() => expect(screen.getByRole("alert").textContent).toMatch(/went wrong/));

    vi.unstubAllGlobals();
    vi.stubGlobal("fetch", vi.fn(async () => Promise.reject(new Error("offline"))));
    fireEvent.click(screen.getByRole("button", { name: /Send me a reset link/ }));
    await waitFor(() => expect(screen.getByRole("alert").textContent).toMatch(/could not be reached/));
  });
});

describe("ResetPasswordForm", () => {
  function fill(password = "a brand new passphrase", confirm = "a brand new passphrase") {
    fireEvent.change(screen.getByLabelText(/^New password/), { target: { value: password } });
    fireEvent.change(screen.getByLabelText(/Retype/), { target: { value: confirm } });
  }

  it("resets and points at sign-in", async () => {
    stubAuthFetch(200, { status: "password_reset" });
    render(<ResetPasswordForm />);
    fill();
    fireEvent.click(screen.getByRole("button", { name: /Change my password/ }));
    await waitFor(() => expect(screen.getByRole("status").textContent).toMatch(/has been changed/));
    expect(screen.getByRole("status").textContent).toMatch(/signed out on every device/);
  });

  it("rejects short and mismatched passwords locally", async () => {
    const fetchMock = stubAuthFetch(200, {});
    render(<ResetPasswordForm />);
    fill("short", "short");
    fireEvent.click(screen.getByRole("button", { name: /Change my password/ }));
    await waitFor(() => expect(screen.getByRole("alert").textContent).toMatch(/12 characters/));
    fill("a brand new passphrase", "different passphrase!");
    fireEvent.click(screen.getByRole("button", { name: /Change my password/ }));
    await waitFor(() => expect(screen.getByRole("alert").textContent).toMatch(/do not match/));
    expect(fetchMock).not.toHaveBeenCalled();
  });

  it("explains invalid or expired tokens", async () => {
    stubAuthFetch(400, { error: { code: "invalid_token", message: "no" } });
    render(<ResetPasswordForm />);
    fill();
    fireEvent.click(screen.getByRole("button", { name: /Change my password/ }));
    await waitFor(() => expect(screen.getByRole("alert").textContent).toMatch(/invalid, already used, or expired/));
  });
});

describe("VerifyEmailForm", () => {
  it("redeems the token and points at sign-in", async () => {
    stubAuthFetch(200, { status: "verified" });
    render(<VerifyEmailForm />);
    await waitFor(() => expect(screen.getByRole("status").textContent).toMatch(/verified/));
  });

  it("explains failed verification", async () => {
    stubAuthFetch(400, { error: { code: "invalid_token", message: "no" } });
    render(<VerifyEmailForm />);
    await waitFor(() => expect(screen.getByRole("alert").textContent).toMatch(/did not work/));
  });
});
