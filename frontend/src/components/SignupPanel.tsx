"use client";

import Link from "next/link";
import { useRouter } from "next/navigation";
import { useState } from "react";

/**
 * Event sign-up panel. Signed-in members pick a party size (1–4) and reserve
 * seats; signed-out visitors get a plain-language path to sign in first.
 * Members who already hold an active signup see their reservation and can
 * cancel it. Every state is honest: when the event is full, the panel says
 * so instead of offering a dead button.
 */

export interface SignupPanelProps {
  eventId: string;
  spotsRemaining: number;
  capacity: number;
  signedIn: boolean;
  csrfToken: string | null;
  /** The member's active signup for this event, when one exists. */
  activeSignup: { id: number; partySize: number } | null;
}

type PanelState =
  | { kind: "idle" }
  | { kind: "busy" }
  | { kind: "error"; message: string }
  | { kind: "signedUp"; partySize: number; signupId: number };

export default function SignupPanel({
  eventId,
  spotsRemaining,
  capacity,
  signedIn,
  csrfToken,
  activeSignup,
}: SignupPanelProps) {
  const router = useRouter();
  const [partySize, setPartySize] = useState(1);
  const [notes, setNotes] = useState("");
  const [state, setState] = useState<PanelState>({ kind: "idle" });
  const [cancelled, setCancelled] = useState(false);

  const full = spotsRemaining <= 0;

  async function readError(response: Response, fallback: string): Promise<string> {
    try {
      const body = (await response.json()) as { error?: { code?: string; message?: string } };
      const code = body.error?.code;
      if (code === "event_full") {
        return "This event has just filled up. No seats were reserved for you.";
      }
      if (code === "duplicate_signup") {
        return "You are already signed up for this event.";
      }
      if (code === "event_unavailable") {
        return "This event is not open for sign-ups.";
      }
      if (response.status === 401) {
        return "Your sign-in has expired. Please sign in again, then retry.";
      }
      return body.error?.message ?? fallback;
    } catch {
      return fallback;
    }
  }

  async function signUp() {
    if (!csrfToken) {
      return;
    }
    setState({ kind: "busy" });
    try {
      const response = await fetch(`/api/v1/events/${encodeURIComponent(eventId)}/signups`, {
        method: "POST",
        headers: {
          "Content-Type": "application/json",
          "X-CSRF-Token": csrfToken,
        },
        body: JSON.stringify({ party_size: partySize, notes: notes.trim() }),
      });
      if (!response.ok) {
        setState({
          kind: "error",
          message: await readError(response, "The sign-up did not go through. Please try again."),
        });
        return;
      }
      // Capture the new reservation's id so the member can change their mind
      // right here — nobody should have to know that cancelling means
      // refreshing the page first.
      let signupId = 0;
      try {
        const body = (await response.json()) as { signup?: { id?: number } };
        signupId = body.signup?.id ?? 0;
      } catch {
        signupId = 0;
      }
      setState({ kind: "signedUp", partySize, signupId });
      router.refresh();
    } catch {
      setState({
        kind: "error",
        message: "The sign-up could not reach the server. Check your connection and try again.",
      });
    }
  }

  async function cancelSignup(signupId: number) {
    if (!csrfToken) {
      return;
    }
    setState({ kind: "busy" });
    try {
      const response = await fetch(`/api/v1/signups/${signupId}`, {
        method: "DELETE",
        headers: { "X-CSRF-Token": csrfToken },
      });
      if (!response.ok) {
        setState({
          kind: "error",
          message: await readError(response, "The cancellation did not go through. Please try again."),
        });
        return;
      }
      setCancelled(true);
      setState({ kind: "idle" });
      router.refresh();
    } catch {
      setState({
        kind: "error",
        message: "The cancellation could not reach the server. Check your connection and try again.",
      });
    }
  }

  if (!signedIn) {
    return (
      <section className="signup-panel" aria-label="Sign up for this event">
        <h2>Sign up for this event</h2>
        {full ? (
          <p className="availability-full">This event is full. All {capacity} spots are filled.</p>
        ) : (
          <>
            <p>You need a free member account to save your seat at the table.</p>
            <div className="event-detail-actions">
              <Link href={`/signin?next=/events/${encodeURIComponent(eventId)}`} className="button button-primary">
                Sign in to sign up
              </Link>
              <Link href={`/register?next=/events/${encodeURIComponent(eventId)}`} className="button button-secondary">
                Create an account
              </Link>
            </div>
          </>
        )}
      </section>
    );
  }

  if (activeSignup && !cancelled) {
    return (
      <section className="signup-panel signup-panel-confirmed" aria-label="Your reservation">
        <h2>You are signed up</h2>
        <p>
          <strong>
            Your party: {activeSignup.partySize}{" "}
            {activeSignup.partySize === 1 ? "person" : "people"}
          </strong>
          . A reminder email will be sent before the event.
        </p>
        {state.kind === "error" ? (
          <p role="alert" className="form-error">
            {state.message}
          </p>
        ) : null}
        <div className="event-detail-actions">
          <button
            type="button"
            className="button button-secondary"
            disabled={state.kind === "busy"}
            onClick={() => cancelSignup(activeSignup.id)}
          >
            {state.kind === "busy" ? "Cancelling…" : "Cancel my signup"}
          </button>
        </div>
      </section>
    );
  }

  if (state.kind === "signedUp") {
    return (
      <section className="signup-panel signup-panel-confirmed" aria-label="Reservation confirmed">
        <h2>You are signed up</h2>
        <p>
          <strong>
            Your party: {state.partySize} {state.partySize === 1 ? "person" : "people"}
          </strong>
          . A reminder email will be sent before the event.
        </p>
        {state.signupId > 0 && !cancelled ? (
          <div className="event-detail-actions">
            <button
              type="button"
              className="button button-secondary"
              onClick={() => cancelSignup(state.signupId)}
            >
              Cancel my signup
            </button>
          </div>
        ) : null}
      </section>
    );
  }

  if (full) {
    return (
      <section className="signup-panel" aria-label="Sign up for this event">
        <h2>Sign up for this event</h2>
        <p className="availability-full">This event is full. All {capacity} spots are filled.</p>
      </section>
    );
  }

  return (
    <section className="signup-panel" aria-label="Sign up for this event">
      <h2>Sign up for this event</h2>
      {cancelled ? (
        <p className="signup-cancelled-note">Your earlier signup was cancelled.</p>
      ) : null}
      <form
        onSubmit={(submit) => {
          submit.preventDefault();
          void signUp();
        }}
      >
        <div className="form-field">
          <label htmlFor="party-size">How many people are coming, including you?</label>
          <select
            id="party-size"
            value={partySize}
            onChange={(change) => setPartySize(Number(change.target.value))}
          >
            {[1, 2, 3, 4].map((size) => (
              <option key={size} value={size}>
                {size} {size === 1 ? "person" : "people"}
              </option>
            ))}
          </select>
          <p className="form-help">Parties are limited to 4 people so more neighbors can join.</p>
        </div>
        <div className="form-field">
          <label htmlFor="signup-notes">
            Notes for the host <span className="form-optional">(optional)</span>
          </label>
          <textarea
            id="signup-notes"
            rows={2}
            maxLength={1000}
            value={notes}
            placeholder="For example: a dietary need or what you plan to bring"
            onChange={(change) => setNotes(change.target.value)}
          />
        </div>
        {state.kind === "error" ? (
          <p role="alert" className="form-error">
            {state.message}
          </p>
        ) : null}
        <button type="submit" className="button button-primary" disabled={state.kind === "busy"}>
          {state.kind === "busy" ? "Saving your seat…" : "Save my seat"}
        </button>
      </form>
    </section>
  );
}
