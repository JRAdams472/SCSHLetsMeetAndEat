import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import ContentEditor from "./ContentEditor";

const refreshMock = vi.hoisted(() => vi.fn());
vi.mock("next/navigation", () => ({
  useRouter: () => ({ refresh: refreshMock }),
}));

describe("ContentEditor", () => {
  beforeEach(() => {
    refreshMock.mockReset();
    vi.unstubAllGlobals();
  });

  afterEach(() => {
    vi.unstubAllGlobals();
  });

  function renderEditor(markdown = "Welcome to the club.") {
    return render(<ContentEditor contentKey="home.about" initialMarkdown={markdown} csrfToken="csrf-test" />);
  }

  it("loads the existing text into the writing area", () => {
    renderEditor();
    expect((screen.getByLabelText("Page text") as HTMLTextAreaElement).value).toBe("Welcome to the club.");
  });

  it("saves the text and confirms it is live", async () => {
    const fetchMock = vi.fn(async () => ({ ok: true, status: 200, json: async () => ({}) }));
    vi.stubGlobal("fetch", fetchMock);
    renderEditor();
    fireEvent.click(screen.getByRole("button", { name: "Save this text" }));

    await waitFor(() => expect(screen.getByRole("status").textContent).toMatch(/live on the site/));
    expect(fetchMock).toHaveBeenCalledWith(
      "/api/v1/admin/content/home.about",
      expect.objectContaining({
        method: "PUT",
        body: JSON.stringify({ content_md: "Welcome to the club." }),
      }),
    );
    expect(refreshMock).toHaveBeenCalled();
  });

  it("requires some text before saving", async () => {
    renderEditor("");
    fireEvent.click(screen.getByRole("button", { name: "Save this text" }));
    await waitFor(() => expect(screen.getByRole("alert").textContent).toMatch(/write some text/i));
  });

  it("surfaces a server error message", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn(async () => ({
        ok: false,
        status: 400,
        json: async () => ({ error: { message: "content is too long" } }),
      })),
    );
    renderEditor();
    fireEvent.click(screen.getByRole("button", { name: "Save this text" }));
    await waitFor(() => expect(screen.getByRole("alert").textContent).toMatch(/content is too long/));
  });

  it("handles a network failure", async () => {
    vi.stubGlobal("fetch", vi.fn(async () => Promise.reject(new Error("offline"))));
    renderEditor();
    fireEvent.click(screen.getByRole("button", { name: "Save this text" }));
    await waitFor(() => expect(screen.getByRole("alert").textContent).toMatch(/could not reach the server/));
  });
});
