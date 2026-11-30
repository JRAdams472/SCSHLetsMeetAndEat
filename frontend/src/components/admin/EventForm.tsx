"use client";

import { useRouter } from "next/navigation";
import { useState } from "react";
import MarkdownEditor from "@/components/admin/MarkdownEditor";
import type { EventFormValues } from "@/lib/event-form";
import ImageUploadField from "@/components/admin/ImageUploadField";

/**
 * The event create/edit form. Every field has a large label and a
 * plain-language explanation; validation messages say what to fix rather
 * than what went wrong technically. Publishing is explained in terms of
 * visibility, never in CMS jargon.
 */

export interface EventFormProps {
  csrfToken: string;
  /** When present the form edits that event; otherwise it creates a new one. */
  eventId?: string;
  initialValues: EventFormValues;
}

type SaveState =
  | { kind: "idle" }
  | { kind: "busy" }
  | { kind: "saved" }
  | { kind: "error"; message: string };

export default function EventForm({ csrfToken, eventId, initialValues }: EventFormProps) {
  const router = useRouter();
  const [values, setValues] = useState<EventFormValues>(initialValues);
  const [state, setState] = useState<SaveState>({ kind: "idle" });
  const [deleteState, setDeleteState] = useState<"idle" | "confirming" | "busy" | "error">("idle");

  function update<K extends keyof EventFormValues>(key: K, value: EventFormValues[K]) {
    setValues((current) => ({ ...current, [key]: value }));
    if (state.kind === "saved") {
      setState({ kind: "idle" });
    }
  }

  function validate(): string | null {
    if (!values.title.trim()) {
      return "Please give the event a title — for example, “Spring Potluck Dinner”.";
    }
    if (!values.eventDate) {
      return "Please choose the date of the event.";
    }
    if (!values.capacity || values.capacity < 1) {
      return "Please enter how many people can attend — at least 1.";
    }
    if (!values.descriptionMd.trim()) {
      return "Please write a few words describing the event, so members know what to expect.";
    }
    return null;
  }

  async function save() {
    const problem = validate();
    if (problem) {
      setState({ kind: "error", message: problem });
      return;
    }
    setState({ kind: "busy" });

    const publishAt = values.publishAtLocal ? new Date(values.publishAtLocal).toISOString() : null;
    const payload = {
      title: values.title.trim(),
      banner_image: values.bannerImage,
      event_date: values.eventDate,
      start_time: values.startTime,
      end_time: values.endTime,
      description_md: values.descriptionMd,
      location: values.location.trim(),
      host_name: values.hostName.trim(),
      host_contact: values.hostContact.trim(),
      capacity: values.capacity,
      published: values.published,
      publish_at: publishAt,
    };

    try {
      const response = await fetch(
        eventId ? `/api/v1/admin/events/${encodeURIComponent(eventId)}` : "/api/v1/admin/events",
        {
          method: eventId ? "PUT" : "POST",
          headers: {
            "Content-Type": "application/json",
            "X-CSRF-Token": csrfToken,
          },
          body: JSON.stringify(payload),
        },
      );
      if (!response.ok) {
        let message = "The event could not be saved. Please try again.";
        try {
          const body = (await response.json()) as { error?: { message?: string } };
          if (body.error?.message) {
            message = body.error.message;
          }
        } catch {
          // keep default
        }
        setState({ kind: "error", message });
        return;
      }
      const body = (await response.json()) as { event?: { id?: number } };
      setState({ kind: "saved" });
      if (!eventId && body.event?.id) {
        router.push(`/admin/events/${body.event.id}`);
      }
      router.refresh();
    } catch {
      setState({
        kind: "error",
        message: "The save could not reach the server. Check your connection and try again.",
      });
    }
  }

  async function deleteEvent() {
    if (!eventId) {
      return;
    }
    setDeleteState("busy");
    try {
      const response = await fetch(`/api/v1/admin/events/${encodeURIComponent(eventId)}`, {
        method: "DELETE",
        headers: { "X-CSRF-Token": csrfToken },
      });
      if (!response.ok) {
        setDeleteState("error");
        return;
      }
      router.push("/admin/events");
      router.refresh();
    } catch {
      setDeleteState("error");
    }
  }

  return (
    <form
      className="event-form"
      onSubmit={(event) => {
        event.preventDefault();
        void save();
      }}
    >
      <section className="content-card form-section" aria-labelledby="event-basics-heading">
        <h2 id="event-basics-heading" className="form-section-title">
          The basics
        </h2>

        <div className="form-field">
          <label htmlFor="event-title" className="form-label">
            Event title
          </label>
          <input
            id="event-title"
            className="form-input"
            type="text"
            value={values.title}
            onChange={(event) => update("title", event.target.value)}
            placeholder="For example: Spring Potluck Dinner"
          />
        </div>

        <div className="form-field-row">
          <div className="form-field">
            <label htmlFor="event-date" className="form-label">
              Date of the event
            </label>
            <input
              id="event-date"
              className="form-input"
              type="date"
              value={values.eventDate}
              onChange={(event) => update("eventDate", event.target.value)}
            />
          </div>
          <div className="form-field">
            <label htmlFor="event-start" className="form-label">
              Starts at <span className="form-optional">(optional)</span>
            </label>
            <input
              id="event-start"
              className="form-input"
              type="time"
              value={values.startTime}
              onChange={(event) => update("startTime", event.target.value)}
            />
          </div>
          <div className="form-field">
            <label htmlFor="event-end" className="form-label">
              Ends at <span className="form-optional">(optional)</span>
            </label>
            <input
              id="event-end"
              className="form-input"
              type="time"
              value={values.endTime}
              onChange={(event) => update("endTime", event.target.value)}
            />
          </div>
        </div>

        <div className="form-field">
          <label htmlFor="event-location" className="form-label">
            Where is it? <span className="form-optional">(optional)</span>
          </label>
          <input
            id="event-location"
            className="form-input"
            type="text"
            value={values.location}
            onChange={(event) => update("location", event.target.value)}
            placeholder="For example: Montecito Clubhouse"
          />
        </div>

        <div className="form-field-row">
          <div className="form-field">
            <label htmlFor="event-host" className="form-label">
              Host or organizer <span className="form-optional">(optional)</span>
            </label>
            <input
              id="event-host"
              className="form-input"
              type="text"
              value={values.hostName}
              onChange={(event) => update("hostName", event.target.value)}
            />
          </div>
          <div className="form-field">
            <label htmlFor="event-host-contact" className="form-label">
              How members can reach the host <span className="form-optional">(optional)</span>
            </label>
            <input
              id="event-host-contact"
              className="form-input"
              type="text"
              value={values.hostContact}
              onChange={(event) => update("hostContact", event.target.value)}
              placeholder="A phone number or email address"
            />
          </div>
        </div>

        <div className="form-field form-field-narrow">
          <label htmlFor="event-capacity" className="form-label">
            How many people can attend?
          </label>
          <input
            id="event-capacity"
            className="form-input"
            type="number"
            min={1}
            max={500}
            value={values.capacity}
            onChange={(event) => update("capacity", Number(event.target.value))}
          />
          <p className="form-help">
            The site stops accepting sign-ups when this many seats are filled. Each member can
            reserve up to 4 seats.
          </p>
        </div>
      </section>

      <section className="content-card form-section" aria-labelledby="event-picture-heading">
        <h2 id="event-picture-heading" className="form-section-title">
          Picture for the top of the page <span className="form-optional">(optional)</span>
        </h2>
        <p className="form-help">
          A wide photo works best — a past dinner, the venue, or a dish. It appears at the top
          of the event page and in the banner on the homepage.
        </p>
        {values.bannerImage ? (
          <div className="banner-preview">
            {/* eslint-disable-next-line @next/next/no-img-element -- admin preview of arbitrary upload/URL */}
            <img src={values.bannerImage} alt="The picture currently chosen for this event" />
            <div className="banner-preview-actions">
              <button
                type="button"
                className="button button-secondary"
                onClick={() => update("bannerImage", "")}
              >
                Remove this picture
              </button>
            </div>
          </div>
        ) : (
          <ImageUploadField
            csrfToken={csrfToken}
            onUploaded={(url) => update("bannerImage", url)}
          />
        )}
      </section>

      <section className="content-card form-section" aria-labelledby="event-description-heading">
        <h2 id="event-description-heading" className="form-section-title">
          Describe the event
        </h2>
        <p className="form-help">
          Tell members what to expect — the menu, the cost, what to bring, and anything else
          worth knowing. Write as much or as little as you like.
        </p>
        <MarkdownEditor
          id="event-description"
          label="Event description"
          value={values.descriptionMd}
          onChange={(text) => update("descriptionMd", text)}
          csrfToken={csrfToken}
          rows={12}
        />
        <div className="form-field form-insert-image">
          <span className="form-label">Add a picture inside the description</span>
          <ImageUploadField
            csrfToken={csrfToken}
            buttonLabel="Insert picture into description"
            onUploaded={(url) =>
              update(
                "descriptionMd",
                `${values.descriptionMd}${values.descriptionMd.endsWith("\n") || values.descriptionMd === "" ? "" : "\n"}\n![Picture](${url})\n`,
              )
            }
          />
        </div>
      </section>

      <section className="content-card form-section" aria-labelledby="event-publish-heading">
        <h2 id="event-publish-heading" className="form-section-title">
          Who can see this event?
        </h2>

        <label className="form-checkbox">
          <input
            type="checkbox"
            checked={values.published}
            onChange={(event) => update("published", event.target.checked)}
          />
          <span>
            <strong>Published — members can see this event</strong>
            <br />
            <span className="form-help">
              Leave this off while you are still writing. Turn it on when the event is ready
              for members.
            </span>
          </span>
        </label>

        <div className="form-field form-field-narrow">
          <label htmlFor="event-publish-at" className="form-label">
            Keep it hidden until a date <span className="form-optional">(optional)</span>
          </label>
          <input
            id="event-publish-at"
            className="form-input"
            type="datetime-local"
            value={values.publishAtLocal}
            onChange={(event) => update("publishAtLocal", event.target.value)}
          />
          <p className="form-help">
            Use this when you want to prepare an event now but reveal it later — for example,
            write the Christmas dinner in November and have it appear on December 1st. Leave
            this empty to show the event as soon as it is published.
          </p>
        </div>
      </section>

      <div className="form-actions">
        <button type="submit" className="button button-primary button-large" disabled={state.kind === "busy"}>
          {state.kind === "busy" ? "Saving…" : eventId ? "Save changes" : "Save this event"}
        </button>
        {state.kind === "saved" ? (
          <p className="form-success" role="status">
            Saved.{" "}
            {values.published
              ? "Members can see this event on the site."
              : "This event is still hidden from members until you publish it."}
          </p>
        ) : null}
        {state.kind === "error" ? (
          <p className="form-error" role="alert">
            {state.message}
          </p>
        ) : null}
      </div>

      {eventId ? (
        <div className="form-danger-zone">
          {deleteState === "idle" || deleteState === "error" ? (
            <>
              <button
                type="button"
                className="button button-danger"
                onClick={() => setDeleteState("confirming")}
              >
                Delete this event
              </button>
              {deleteState === "error" ? (
                <p className="form-error" role="alert">
                  The event could not be deleted. Please try again.
                </p>
              ) : null}
            </>
          ) : (
            <div className="delete-confirm">
              <p>
                <strong>Are you sure?</strong> Deleting removes the event and its sign-up list.
                This cannot be undone.
              </p>
              <div className="delete-confirm-actions">
                <button
                  type="button"
                  className="button button-danger"
                  disabled={deleteState === "busy"}
                  onClick={() => void deleteEvent()}
                >
                  {deleteState === "busy" ? "Deleting…" : "Yes, delete it"}
                </button>
                <button
                  type="button"
                  className="button button-secondary"
                  onClick={() => setDeleteState("idle")}
                >
                  No, keep it
                </button>
              </div>
            </div>
          )}
        </div>
      ) : null}
    </form>
  );
}
