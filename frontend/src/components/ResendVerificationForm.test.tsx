import { afterEach, describe, expect, it, vi } from "vitest";
import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import ResendVerificationForm from "./ResendVerificationForm";

const preSessionFetchMock = vi.hoisted(() => vi.fn());
vi.mock("@/lib/precsrf", () => ({
  preSessionFetch: preSessionFetchMock,
}));

afterEach(() => {
  preSessionFetchMock.mockReset();
});

describe("ResendVerificationForm", () => {
  it("sends the resend request with the entered email", async () => {
    preSessionFetchMock.mockResolvedValue({ ok: true });
    render(<ResendVerificationForm />);
    fireEvent.change(screen.getByLabelText(/Your email address/), { target: { value: "mary@example.com" } });
    fireEvent.click(screen.getByRole("button", { name: /Email me a new verification link/ }));
    await waitFor(() => expect(screen.getByText(/check your inbox/)).toBeTruthy());
    expect(preSessionFetchMock).toHaveBeenCalledWith("/api/v1/auth/request-verification", {
      email: "mary@example.com",
    });
  });

  it("prefills the email when provided", () => {
    render(<ResendVerificationForm email="prefilled@example.com" />);
    expect((screen.getByLabelText(/Your email address/) as HTMLInputElement).value).toBe("prefilled@example.com");
  });

  it("reports send failures honestly", async () => {
    preSessionFetchMock.mockRejectedValue(new Error("offline"));
    render(<ResendVerificationForm email="mary@example.com" />);
    fireEvent.click(screen.getByRole("button", { name: /Email me a new verification link/ }));
    await waitFor(() => expect(screen.getByRole("alert").textContent).toMatch(/could not be sent/));
  });
});
