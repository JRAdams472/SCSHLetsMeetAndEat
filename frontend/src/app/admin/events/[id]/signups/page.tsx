import type { Metadata } from "next";
import Link from "next/link";
import { headers } from "next/headers";
import { notFound } from "next/navigation";
import { fetchAdminEvent, fetchAdminRoster } from "@/lib/api";

export const metadata: Metadata = {
  title: "Sign-up list",
};

export const dynamic = "force-dynamic";

function formatSignedUpAt(raw: string | undefined): string {
  if (!raw) {
    return "";
  }
  const parsed = new Date(raw);
  if (Number.isNaN(parsed.getTime())) {
    return "";
  }
  return parsed.toLocaleDateString("en-US", { month: "long", day: "numeric" });
}

/**
 * The event roster: who is coming, how many seats each party holds, any
 * notes they left, and the live totals. Cancelled reservations are shown
 * struck through rather than hidden, so the admin can see the full picture
 * without anything disappearing mysteriously.
 */
export default async function EventSignupsPage({ params }: { params: Promise<{ id: string }> }) {
  const { id } = await params;
  const cookieHeader = (await headers()).get("cookie") ?? "";
  const [event, roster] = await Promise.all([
    fetchAdminEvent(id, cookieHeader),
    fetchAdminRoster(id, cookieHeader),
  ]);

  if (!event) {
    notFound();
  }

  const active = roster.filter((entry) => entry.status === "confirmed");
  const cancelled = roster.filter((entry) => entry.status !== "confirmed");
  const totalSeats = active.reduce((sum, entry) => sum + entry.party_size, 0);

  return (
    <>
      <p className="admin-breadcrumb">
        <Link href="/admin/events">← Back to the event list</Link>
        {" · "}
        <Link href={`/admin/events/${id}`}>Edit this event</Link>
      </p>
      <h1 className="page-title">Sign-ups for “{event.title}”</h1>

      <div className="content-card roster-summary">
        <p className="roster-total">
          <strong>
            {totalSeats} of {event.capacity} seats filled
          </strong>
          {totalSeats >= event.capacity ? " — the event is full" : ""}
        </p>
        <p className="form-help">
          {active.length} {active.length === 1 ? "reservation" : "reservations"}
          {cancelled.length > 0
            ? `, plus ${cancelled.length} cancelled ${cancelled.length === 1 ? "reservation" : "reservations"} below`
            : ""}
        </p>
      </div>

      {active.length === 0 ? (
        <div className="content-card">
          <p>Nobody has signed up yet. As members reserve seats, they appear here.</p>
        </div>
      ) : (
        <div className="content-card roster-table-wrap">
          <table className="roster-table">
            <thead>
              <tr>
                <th scope="col">Name</th>
                <th scope="col">Party size</th>
                <th scope="col">Notes for the host</th>
                <th scope="col">Signed up</th>
              </tr>
            </thead>
            <tbody>
              {active.map((entry) => (
                <tr key={entry.id}>
                  <td>
                    <strong>{entry.member_name || entry.guest_name || "Guest"}</strong>
                    {entry.member_email ? (
                      <>
                        <br />
                        <a href={`mailto:${entry.member_email}`} className="roster-email">
                          {entry.member_email}
                        </a>
                      </>
                    ) : null}
                  </td>
                  <td>
                    {entry.party_size} {entry.party_size === 1 ? "person" : "people"}
                  </td>
                  <td>{entry.notes || "—"}</td>
                  <td>{formatSignedUpAt(entry.created_at)}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}

      {cancelled.length > 0 ? (
        <details className="content-card roster-cancelled">
          <summary>
            Cancelled reservations ({cancelled.length}) — these no longer hold seats
          </summary>
          <ul>
            {cancelled.map((entry) => (
              <li key={entry.id}>
                {entry.member_name || entry.guest_name || "Guest"}, party of {entry.party_size}{" "}
                — cancelled
              </li>
            ))}
          </ul>
        </details>
      ) : null}
    </>
  );
}
