import type { Metadata } from "next";
import Link from "next/link";
import { headers } from "next/headers";
import { fetchAdminContentList } from "@/lib/api";
import { friendlyContentName, KNOWN_CONTENT_KEYS } from "@/lib/content-keys";

export const metadata: Metadata = {
  title: "Pages & text",
};

export const dynamic = "force-dynamic";

/**
 * The editable text blocks of the site. Known blocks are listed even before
 * they have content, so the admin can write the homepage welcome text
 * without ever hearing the words "content key".
 */
export default async function AdminPagesPage() {
  const cookieHeader = (await headers()).get("cookie") ?? "";
  const existing = await fetchAdminContentList(cookieHeader);
  const existingKeys = new Set(existing.map((block) => block.content_key));

  const allKeys = Array.from(new Set([...KNOWN_CONTENT_KEYS, ...existing.map((b) => b.content_key)]));

  return (
    <>
      <h1 className="page-title">Pages & text</h1>
      <p>
        These are the pieces of writing that appear on the public pages of the site. Choose
        one to edit it — the form shows exactly what members will see.
      </p>

      <ul className="admin-page-list">
        {allKeys.map((key) => {
          const friendly = friendlyContentName(key);
          return (
            <li key={key} className="content-card admin-page-row">
              <div>
                <h2 className="admin-page-title">{friendly.title}</h2>
                <p className="admin-page-meta">{friendly.description}</p>
                {!existingKeys.has(key) ? (
                  <p className="admin-page-meta admin-page-empty">Nothing written yet</p>
                ) : null}
              </div>
              <Link href={`/admin/pages/${encodeURIComponent(key)}`} className="button button-secondary">
                Edit this text
              </Link>
            </li>
          );
        })}
      </ul>
    </>
  );
}
