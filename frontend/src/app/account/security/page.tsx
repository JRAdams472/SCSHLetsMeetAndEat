import type { Metadata } from "next";
import { headers } from "next/headers";
import { fetchMe } from "@/lib/api";
import SiteHeader from "@/components/SiteHeader";
import SiteFooter from "@/components/SiteFooter";
import SecurityPanel from "@/components/SecurityPanel";
import SessionInventory from "@/components/SessionInventory";
import DeleteAccount from "@/components/DeleteAccount";

export const metadata: Metadata = {
  title: "Account security",
  description: "Manage passkeys and security verification for your Lets Meet & Eat account.",
};

export const dynamic = "force-dynamic";

export default async function SecurityPage({
  searchParams,
}: {
  searchParams: Promise<{ next?: string }>;
}) {
  const cookieHeader = (await headers()).get("cookie") ?? "";
  const session = await fetchMe(cookieHeader);
  const { next } = await searchParams;

  return (
    <>
      <SiteHeader />
      <main className="page-main">
        <h1 className="page-title">Account security</h1>
        <div className="content-card auth-card">
          <SecurityPanel csrfToken={session?.csrfToken ?? null} next={next ?? null} isAdmin={session ? session.user.role === "admin" || session.user.role === "superuser" : false} />
        </div>
        {session ? (
          <div className="content-card auth-card">
            <SessionInventory csrfToken={session.csrfToken} />
          </div>
        ) : null}
        {session ? (
          <div className="content-card auth-card">
            <DeleteAccount csrfToken={session.csrfToken} />
          </div>
        ) : null}
      </main>
      <SiteFooter />
    </>
  );
}
