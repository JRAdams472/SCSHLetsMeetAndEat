import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import ImageUploadField from "./ImageUploadField";

function pickFile(data = new Uint8Array([1, 2, 3]), name = "photo.png") {
  const file = new File([data], name, { type: "image/png" });
  const input = document.querySelector('input[type="file"]') as HTMLInputElement;
  fireEvent.change(input, { target: { files: [file] } });
}

describe("ImageUploadField", () => {
  beforeEach(() => {
    vi.unstubAllGlobals();
  });

  afterEach(() => {
    vi.unstubAllGlobals();
  });

  it("uploads the chosen file and reports the URL", async () => {
    const fetchMock = vi.fn(async () => ({
      ok: true,
      status: 201,
      json: async () => ({ upload: { url: "/api/v1/uploads/abc.png", name: "abc.png" } }),
    }));
    vi.stubGlobal("fetch", fetchMock);
    const onUploaded = vi.fn();

    render(<ImageUploadField csrfToken="csrf-test" onUploaded={onUploaded} />);
    pickFile();

    await waitFor(() => expect(onUploaded).toHaveBeenCalledWith("/api/v1/uploads/abc.png"));
    expect(fetchMock).toHaveBeenCalledWith(
      "/api/v1/admin/uploads",
      expect.objectContaining({ method: "POST", headers: { "X-CSRF-Token": "csrf-test" } }),
    );
    await waitFor(() => expect(screen.getByText(/uploaded and added/i)).toBeDefined());
  });

  it("explains wrong file types in plain language", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn(async () => ({
        ok: false,
        status: 400,
        json: async () => ({ error: { code: "unsupported_type", message: "bad type" } }),
      })),
    );
    render(<ImageUploadField csrfToken="csrf-test" onUploaded={vi.fn()} />);
    pickFile();
    await waitFor(() => expect(screen.getByText(/not a picture/i)).toBeDefined());
  });

  it("explains oversized files in plain language", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn(async () => ({
        ok: false,
        status: 400,
        json: async () => ({ error: { code: "file_too_large", message: "too big" } }),
      })),
    );
    render(<ImageUploadField csrfToken="csrf-test" onUploaded={vi.fn()} />);
    pickFile();
    await waitFor(() => expect(screen.getByText(/too large/i)).toBeDefined());
  });

  it("handles a network failure", async () => {
    vi.stubGlobal("fetch", vi.fn(async () => Promise.reject(new Error("offline"))));
    render(<ImageUploadField csrfToken="csrf-test" onUploaded={vi.fn()} />);
    pickFile();
    await waitFor(() => expect(screen.getByText(/could not reach the server/i)).toBeDefined());
  });

  it("handles a malformed success response", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn(async () => ({ ok: true, status: 201, json: async () => ({}) })),
    );
    const onUploaded = vi.fn();
    render(<ImageUploadField csrfToken="csrf-test" onUploaded={onUploaded} />);
    pickFile();
    await waitFor(() => expect(screen.getByText(/could not be uploaded/i)).toBeDefined());
    expect(onUploaded).not.toHaveBeenCalled();
  });
});
