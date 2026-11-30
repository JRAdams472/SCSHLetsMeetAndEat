import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import EventForm from "./EventForm";
import { emptyEventValues, toLocalDateTimeInput } from "@/lib/event-form";

const pushMock = vi.hoisted(() => vi.fn());
const refreshMock = vi.hoisted(() => vi.fn());
vi.mock("next/navigation", () => ({
  useRouter: () => ({ push: pushMock, refresh: refreshMock }),
}));

function filledValues() {
  return {
    ...emptyEventValues(),
    title: "Spring Potluck",
    eventDate: "2027-04-12",
    capacity: 30,
    descriptionMd: "Bring a dish to share.",
  };
}

function renderForm(values = filledValues(), eventId?: string) {
  return render(<EventForm csrfToken="csrf-test" eventId={eventId} initialValues={values} />);
}

describe("EventForm", () => {
  beforeEach(() => {
    pushMock.mockReset();
    refreshMock.mockReset();
    vi.unstubAllGlobals();
  });

  afterEach(() => {
    vi.unstubAllGlobals();
  });

  it("renders all core fields with plain-language labels", () => {
    renderForm();
    expect(screen.getByLabelText("Event title")).toBeDefined();
    expect(screen.getByLabelText("Date of the event")).toBeDefined();
    expect(screen.getByLabelText(/How many people can attend/i)).toBeDefined();
    expect(screen.getByText(/Who can see this event/i)).toBeDefined();
    expect(screen.getByText(/Keep it hidden until a date/i)).toBeDefined();
  });

  it("requires a title before saving", async () => {
    renderForm({ ...filledValues(), title: "" });
    fireEvent.click(screen.getByRole("button", { name: /Save this event|Save changes/ }));
    await waitFor(() => expect(screen.getByRole("alert").textContent).toMatch(/title/i));
  });

  it("requires a date before saving", async () => {
    renderForm({ ...filledValues(), eventDate: "" });
    fireEvent.click(screen.getByRole("button", { name: /Save this event|Save changes/ }));
    await waitFor(() => expect(screen.getByRole("alert").textContent).toMatch(/date/i));
  });

  it("requires a capacity of at least 1", async () => {
    renderForm({ ...filledValues(), capacity: 0 });
    // jsdom enforces input min constraints on button clicks, so submit the
    // form directly to exercise the component's own validation message.
    fireEvent.submit(document.querySelector("form") as HTMLFormElement);
    await waitFor(() => expect(screen.getByRole("alert").textContent).toMatch(/how many people/i));
  });

  it("requires a description before saving", async () => {
    renderForm({ ...filledValues(), descriptionMd: "" });
    fireEvent.click(screen.getByRole("button", { name: /Save this event|Save changes/ }));
    await waitFor(() => expect(screen.getByRole("alert").textContent).toMatch(/describing the event/i));
  });

  it("creates an event and navigates to its edit page", async () => {
    const fetchMock = vi.fn(async () => ({
      ok: true,
      status: 201,
      json: async () => ({ event: { id: 42 } }),
    }));
    vi.stubGlobal("fetch", fetchMock);
    renderForm();
    fireEvent.click(screen.getByRole("button", { name: "Save this event" }));

    await waitFor(() => expect(pushMock).toHaveBeenCalledWith("/admin/events/42"));
    const [url, init] = fetchMock.mock.calls[0] as unknown as [string, RequestInit];
    expect(url).toBe("/api/v1/admin/events");
    expect(init.method).toBe("POST");
    const payload = JSON.parse(init.body as string);
    expect(payload.title).toBe("Spring Potluck");
    expect(payload.capacity).toBe(30);
    expect(payload.published).toBe(false);
    expect(payload.publish_at).toBeNull();
    expect((init.headers as Record<string, string>)["X-CSRF-Token"]).toBe("csrf-test");
  });

  it("updates an existing event with PUT", async () => {
    const fetchMock = vi.fn(async () => ({
      ok: true,
      status: 200,
      json: async () => ({ event: { id: 7 } }),
    }));
    vi.stubGlobal("fetch", fetchMock);
    renderForm(filledValues(), "7");
    fireEvent.click(screen.getByRole("button", { name: "Save changes" }));

    await waitFor(() => expect(screen.getByRole("status").textContent).toMatch(/Saved/));
    const [url, init] = fetchMock.mock.calls[0] as unknown as [string, RequestInit];
    expect(url).toBe("/api/v1/admin/events/7");
    expect(init.method).toBe("PUT");
    expect(pushMock).not.toHaveBeenCalled();
  });

  it("tells the admin when a saved draft is still hidden", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn(async () => ({ ok: true, status: 200, json: async () => ({ event: { id: 7 } }) })),
    );
    renderForm({ ...filledValues(), published: false }, "7");
    fireEvent.click(screen.getByRole("button", { name: "Save changes" }));
    await waitFor(() => expect(screen.getByRole("status").textContent).toMatch(/hidden from members/));
  });

  it("tells the admin when a saved event is visible", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn(async () => ({ ok: true, status: 200, json: async () => ({ event: { id: 7 } }) })),
    );
    renderForm({ ...filledValues(), published: true }, "7");
    fireEvent.click(screen.getByRole("button", { name: "Save changes" }));
    await waitFor(() => expect(screen.getByRole("status").textContent).toMatch(/can see this event/));
  });

  it("converts a scheduled publication datetime to ISO", async () => {
    const fetchMock = vi.fn(async () => ({
      ok: true,
      status: 200,
      json: async () => ({ event: { id: 7 } }),
    }));
    vi.stubGlobal("fetch", fetchMock);
    renderForm({ ...filledValues(), publishAtLocal: "2027-12-01T09:30" }, "7");
    fireEvent.click(screen.getByRole("button", { name: "Save changes" }));
    await waitFor(() => expect(fetchMock).toHaveBeenCalled());
    const [, init] = fetchMock.mock.calls[0] as unknown as [string, RequestInit];
    const payload = JSON.parse(init.body as string);
    expect(payload.publish_at).toBe(new Date("2027-12-01T09:30").toISOString());
  });

  it("surfaces a server error message", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn(async () => ({
        ok: false,
        status: 400,
        json: async () => ({ error: { message: "capacity must be positive" } }),
      })),
    );
    renderForm();
    fireEvent.click(screen.getByRole("button", { name: "Save this event" }));
    await waitFor(() => expect(screen.getByRole("alert").textContent).toMatch(/capacity must be positive/));
  });

  it("handles a network failure on save", async () => {
    vi.stubGlobal("fetch", vi.fn(async () => Promise.reject(new Error("offline"))));
    renderForm();
    fireEvent.click(screen.getByRole("button", { name: "Save this event" }));
    await waitFor(() => expect(screen.getByRole("alert").textContent).toMatch(/could not reach the server/));
  });

  it("shows the banner preview and allows removal when an image is set", () => {
    renderForm({ ...filledValues(), bannerImage: "/api/v1/uploads/banner.png" });
    expect(screen.getByAltText(/picture currently chosen/)).toBeDefined();
    fireEvent.click(screen.getByRole("button", { name: "Remove this picture" }));
    expect(screen.queryByAltText(/picture currently chosen/)).toBeNull();
  });

  it("asks before deleting and confirms deletion", async () => {
    const fetchMock = vi.fn(async () => ({ ok: true, status: 200, json: async () => ({}) }));
    vi.stubGlobal("fetch", fetchMock);
    renderForm(filledValues(), "7");

    fireEvent.click(screen.getByRole("button", { name: "Delete this event" }));
    expect(screen.getByText(/cannot be undone/i)).toBeDefined();

    fireEvent.click(screen.getByRole("button", { name: "Yes, delete it" }));
    await waitFor(() => expect(pushMock).toHaveBeenCalledWith("/admin/events"));
    expect(fetchMock).toHaveBeenCalledWith(
      "/api/v1/admin/events/7",
      expect.objectContaining({ method: "DELETE" }),
    );
  });

  it("can cancel a deletion", () => {
    vi.stubGlobal("fetch", vi.fn());
    renderForm(filledValues(), "7");
    fireEvent.click(screen.getByRole("button", { name: "Delete this event" }));
    fireEvent.click(screen.getByRole("button", { name: "No, keep it" }));
    expect(screen.queryByText(/cannot be undone/i)).toBeNull();
  });

  it("reports a failed deletion", async () => {
    vi.stubGlobal("fetch", vi.fn(async () => ({ ok: false, status: 500, json: async () => ({}) })));
    renderForm(filledValues(), "7");
    fireEvent.click(screen.getByRole("button", { name: "Delete this event" }));
    fireEvent.click(screen.getByRole("button", { name: "Yes, delete it" }));
    await waitFor(() => expect(screen.getByRole("alert").textContent).toMatch(/could not be deleted/));
  });

  it("does not offer deletion when creating", () => {
    renderForm();
    expect(screen.queryByRole("button", { name: "Delete this event" })).toBeNull();
  });

  it("inserts an uploaded picture into the description text", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn(async () => ({
        ok: true,
        status: 201,
        json: async () => ({ upload: { url: "/api/v1/uploads/dish.png", name: "dish.png" } }),
      })),
    );
    renderForm();
    const file = new File([new Uint8Array([1, 2, 3])], "dish.png", { type: "image/png" });
    const inputs = document.querySelectorAll('input[type="file"]');
    // the second file input is the description inserter (first is not present: no banner)
    fireEvent.change(inputs[inputs.length - 1], { target: { files: [file] } });
    await waitFor(() => {
      const textarea = screen.getByLabelText("Event description") as HTMLTextAreaElement;
      expect(textarea.value).toContain("![Picture](/api/v1/uploads/dish.png)");
    });
  });

  it("sets the banner image when the banner upload completes", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn(async () => ({
        ok: true,
        status: 201,
        json: async () => ({ upload: { url: "/api/v1/uploads/banner.png", name: "banner.png" } }),
      })),
    );
    renderForm();
    const file = new File([new Uint8Array([1, 2, 3])], "banner.png", { type: "image/png" });
    const inputs = document.querySelectorAll('input[type="file"]');
    fireEvent.change(inputs[0], { target: { files: [file] } });
    await waitFor(() => {
      expect(screen.getByAltText(/picture currently chosen/)).toBeDefined();
    });
  });
});

describe("toLocalDateTimeInput", () => {
  it("converts an ISO timestamp to datetime-local format", () => {
    const iso = "2027-12-01T17:30:00.000Z";
    const result = toLocalDateTimeInput(iso);
    expect(result).toMatch(/^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}$/);
    const roundTripped = new Date(result).toISOString();
    expect(roundTripped).toBe(iso);
  });

  it("returns empty for null, undefined, or invalid input", () => {
    expect(toLocalDateTimeInput(null)).toBe("");
    expect(toLocalDateTimeInput(undefined)).toBe("");
    expect(toLocalDateTimeInput("not-a-date")).toBe("");
  });
});
