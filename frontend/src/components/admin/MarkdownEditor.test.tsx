import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import MarkdownEditor from "./MarkdownEditor";

describe("MarkdownEditor", () => {
  beforeEach(() => {
    vi.unstubAllGlobals();
  });

  afterEach(() => {
    vi.unstubAllGlobals();
  });

  function renderEditor(value = "Hello **world**", onChange = vi.fn()) {
    return render(
      <MarkdownEditor
        id="test-editor"
        label="Event description"
        value={value}
        onChange={onChange}
        csrfToken="csrf-test"
      />,
    );
  }

  it("renders the writing area with its label", () => {
    renderEditor();
    const textarea = screen.getByLabelText("Event description");
    expect(textarea).toBeDefined();
    expect((textarea as HTMLTextAreaElement).value).toBe("Hello **world**");
  });

  it("calls onChange as the author types", () => {
    const onChange = vi.fn();
    renderEditor("", onChange);
    fireEvent.change(screen.getByLabelText("Event description"), { target: { value: "new text" } });
    expect(onChange).toHaveBeenCalledWith("new text");
  });

  it("renders the preview through the backend preview endpoint", async () => {
    const fetchMock = vi.fn(async () => ({
      ok: true,
      status: 200,
      json: async () => ({ html: "<p>Hello <strong>world</strong></p>" }),
    }));
    vi.stubGlobal("fetch", fetchMock);

    renderEditor();
    fireEvent.click(screen.getByRole("button", { name: "Preview" }));

    await waitFor(() => {
      expect(screen.getByText("This is what members will see:")).toBeDefined();
    });
    expect(fetchMock).toHaveBeenCalledWith(
      "/api/v1/admin/markdown-preview",
      expect.objectContaining({
        method: "POST",
        headers: expect.objectContaining({ "X-CSRF-Token": "csrf-test" }),
      }),
    );
    await waitFor(() => {
      expect(document.querySelector(".rendered-content")?.innerHTML).toContain("<strong>world</strong>");
    });
  });

  it("hides the preview when toggled off", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn(async () => ({ ok: true, status: 200, json: async () => ({ html: "<p>x</p>" }) })),
    );
    renderEditor();
    fireEvent.click(screen.getByRole("button", { name: "Preview" }));
    await waitFor(() => screen.getByRole("button", { name: "Hide preview" }));
    fireEvent.click(screen.getByRole("button", { name: "Hide preview" }));
    expect(screen.queryByText("This is what members will see:")).toBeNull();
  });

  it("shows a plain-language error when the preview fails", async () => {
    vi.stubGlobal("fetch", vi.fn(async () => ({ ok: false, status: 500, json: async () => ({}) })));
    renderEditor();
    fireEvent.click(screen.getByRole("button", { name: "Preview" }));
    await waitFor(() => {
      expect(screen.getByText(/could not be prepared/i)).toBeDefined();
    });
  });

  it("handles a network failure on preview", async () => {
    vi.stubGlobal("fetch", vi.fn(async () => Promise.reject(new Error("offline"))));
    renderEditor();
    fireEvent.click(screen.getByRole("button", { name: "Preview" }));
    await waitFor(() => {
      expect(screen.getByText(/could not be prepared/i)).toBeDefined();
    });
  });

  it("explains formatting in plain language inside the help", () => {
    renderEditor();
    expect(screen.getByText(/How do I format the text/i)).toBeDefined();
  });

  it("shows the Add a picture button when an insertion handler is provided", () => {
    const onInsert = vi.fn();
    render(
      <MarkdownEditor
        id="test-editor"
        label="Event description"
        value=""
        onChange={vi.fn()}
        csrfToken="csrf-test"
        onInsertImage={onInsert}
      />,
    );
    fireEvent.click(screen.getByRole("button", { name: "Add a picture" }));
    expect(onInsert).toHaveBeenCalled();
  });
});
