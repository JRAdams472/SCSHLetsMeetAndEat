import type { Metadata } from "next";
import Link from "next/link";
import { headers } from "next/headers";
import { fetchAdminContentList, fetchMe } from "@/lib/api";
import { friendlyContentName } from "@/lib/content-keys";
import ContentEditor from "@/components/admin/ContentEditor";

export const metadata: Metadata = {
  title: "Edit page text",
};

export const dynamic = "force-dynamic";

export default async function EditContentPage({ params }: { params: Promise<{ key: string }> }) {
  const { key: rawKey } = await params;
  const key = decodeURIComponent(rawKey);
  const cookieHeader = (await headers()).get("cookie") ?? "";
  const [session, blocks] = await Promise.all([
    fetchMe(cookieHeader),
    fetchAdminContentList(cookieHeader),
  ]);
  const existing = blocks.find((block) => block.content_key === key);
  const friendly = friendlyContentName(key);

  return (
    <>
      <p className="admin-breadcrumb">
        <Link href="/admin/pages">← Back to pages & text</Link>
      </p>
      <h1 className="page-title">{friendly.title}</h1>
      <p>{friendly.description}</p>
      <div className="content-card">
        <ContentEditor
          contentKey={key}
          initialMarkdown={existing?.content_md ?? ""}
          csrfToken={session?.csrfToken ?? ""}
        />
      </div>
    </>
  );
}
