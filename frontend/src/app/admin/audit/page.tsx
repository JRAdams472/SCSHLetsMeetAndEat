import type { Metadata } from "next";
import { headers } from "next/headers";
import { fetchAdminAuditEvents, fetchMe, type AuditEvent } from "@/lib/api";

export const metadata: Metadata = {
  title: "Accountability log",
};

export const dynamic = "force-dynamic";

function person(name: string | undefined, email: string | undefined, id: number): string {
  if (name && email) {
    return `${name} (${email})`;
  }
  if (name) {
    return name;
  }
  if (email) {
    return email;
  }
  // The account has been deleted — the numeric id is the durable evidence.
  return `account #${id} (since deleted)`;
}

function describe(event: AuditEvent): string {
  switch (event.action) {
    case "provision":
      return "was given the superuser role by the provisioning tool";
    case "promote":
      return `was made an administrator (identity verified ${event.attestation_method || "out of band"})`;
    case "demote":
      return "was returned to a regular member";
    case "disable":
      return "had their account disabled";
    case "enable":
      return "had their account re-enabled";
    case "delete_account":
      return "had their account deleted by an operator";
    case "self_delete_account":
      return "deleted their own account";
    case "reset_link_issued":
      return "was given a password reset link";
    case "passkey_enrolled":
      return "added a passkey to their account";
    case "passkey_removed":
      return "removed a passkey from their account";
    default:
      return `had an action recorded: ${event.action}`;
  }
}

function formatWhen(raw: string | undefined): string {
  if (!raw) {
    return "";
  }
  const parsed = new Date(raw.replace(" ", "T") + "Z");
  if (Number.isNaN(parsed.getTime())) {
    return raw;
  }
  return parsed.toLocaleString("en-US", {
    timeZone: "America/Los_Angeles",
    month: "long",
    day: "numeric",
    year: "numeric",
    hour: "numeric",
    minute: "2-digit",
  });
}

/**
 * The append-only accountability log: every privileged action recorded with
 * actor and target, newest first. Superuser-only — even the metadata (who
 * needed a reset, who was promoted) is sensitive in a small community.
 */
export default async function AdminAuditPage() {
  const cookieHeader = (await headers()).get("cookie") ?? "";
  const [session, events] = await Promise.all([fetchMe(cookieHeader), fetchAdminAuditEvents(cookieHeader)]);

  if (!session || session.user.role !== "superuser") {
    return (
      <>
        <h1 className="page-title">Accountability log</h1>
        <div className="content-card">
          <p>Only the superuser can review the accountability log.</p>
        </div>
      </>
    );
  }

  return (
    <>
      <h1 className="page-title">Accountability log</h1>
      <p>
        Every sensitive account action — promotions, disabling, deletions, reset links, and
        passkey changes — recorded permanently, newest first. These records are never erased,
        even when the accounts involved are deleted.
      </p>
      {events === null ? (
        <div className="content-card">
          <p role="alert">The accountability log could not be loaded. Please try again.</p>
        </div>
      ) : events.length === 0 ? (
        <div className="content-card">
          <p>No actions have been recorded yet.</p>
        </div>
      ) : (
        <div className="content-card roster-table-wrap">
          <table className="roster-table user-table">
            <thead>
              <tr>
                <th scope="col">When</th>
                <th scope="col">What happened</th>
                <th scope="col">Done by</th>
              </tr>
            </thead>
            <tbody>
              {events.map((event) => (
                <tr key={event.id}>
                  <td>{formatWhen(event.created_at)}</td>
                  <td>
                    {person(event.target_name, event.target_email, event.target_id)}{" "}
                    {describe(event)}
                  </td>
                  <td>{person(event.actor_name, event.actor_email, event.actor_id)}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
    </>
  );
}
