import type { Metadata } from "next";
import { headers } from "next/headers";
import { fetchAdminUsers, fetchMe } from "@/lib/api";
import UserRow from "@/components/admin/UserRow";

export const metadata: Metadata = {
  title: "Manage members",
};

export const dynamic = "force-dynamic";

/**
 * The member list with enable/disable controls. Every account ever
 * registered appears here, newest last. Disabling a member signs them out
 * everywhere immediately and blocks future sign-ins; their event sign-ups
 * remain on record.
 */
export default async function AdminUsersPage() {
  const cookieHeader = (await headers()).get("cookie") ?? "";
  const [session, users] = await Promise.all([fetchMe(cookieHeader), fetchAdminUsers(cookieHeader)]);

  return (
    <>
      <h1 className="page-title">Members</h1>
      <p>
        Everyone who has registered for the site. Disabling a member immediately signs them
        out and prevents them from signing back in — use it when an account should no longer
        have access. Only the superuser can appoint or remove administrators, after verifying
        the member&apos;s identity out of band.
      </p>

      {users.length === 0 ? (
        <div className="content-card">
          <p>No members have registered yet.</p>
        </div>
      ) : (
        <div className="content-card roster-table-wrap">
          <table className="roster-table user-table">
            <thead>
              <tr>
                <th scope="col">Member</th>
                <th scope="col">Status</th>
                <th scope="col">Action</th>
              </tr>
            </thead>
            <tbody>
              {users.map((user) => (
                <UserRow
                  key={user.id}
                  user={user}
                  csrfToken={session?.csrfToken ?? ""}
                  currentUserId={session?.user.id ?? -1}
                  currentUserRole={session?.user.role ?? "member"}
                />
              ))}
            </tbody>
          </table>
        </div>
      )}
    </>
  );
}
