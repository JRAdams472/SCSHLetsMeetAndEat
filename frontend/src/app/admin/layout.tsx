import type { Metadata } from "next";
import Link from "next/link";
import { headers } from "next/headers";
import { redirect } from "next/navigation";
import SiteHeader from "@/components/SiteHeader";
import SiteFooter from "@/components/SiteFooter";
import { fetchMe } from "@/lib/api";
import { canAdminister } from "@/lib/roles";

export const metadata: Metadata = {
  title: {
    default: "Site administration",
    template: "%s | Admin | Lets Meet & Eat",
  },
  description: "Administration area for the Lets Meet & Eat website.",
};

export const dynamic = "force-dynamic";

/**
 * Admin shell and access guard. Every page under /admin requires a signed-in
 * administrator; members and visitors are sent to sign in, and signed-in
 * non-admin members are sent home. The guard runs server-side before any
 * admin content renders, and the backend enforces the same rule on every
 * admin API call, so this layer is about a clear experience rather than
 * being the only line of defense.
 */
export default async function AdminLayout({ children }: { children: React.ReactNode }) {
  const cookieHeader = (await headers()).get("cookie") ?? "";
  const session = await fetchMe(cookieHeader);

  if (!session) {
    redirect("/signin?next=/admin");
  }
  if (!canAdminister(session.user.role)) {
    redirect("/");
  }
  // The backend refuses privileged API calls on a password-only session.
  // Rather than rendering empty admin screens, send the administrator to
  // the one page that can fix it: passkey setup/verification.
  if (!session.mfaVerified) {
    redirect("/account/security?next=/admin");
  }

  const navLinks = [
    { href: "/admin", label: "Dashboard" },
    { href: "/admin/events", label: "Events" },
    { href: "/admin/pages", label: "Pages & text" },
    { href: "/admin/users", label: "Members" },
    ...(session.user.role === "superuser" ? [{ href: "/admin/audit", label: "Accountability log" }] : []),
  ];

  return (
    <>
      <SiteHeader currentPath="/admin" />
      <nav className="admin-nav" aria-label="Administration navigation">
        <ul>
          {navLinks.map((link) => (
            <li key={link.href}>
              <Link href={link.href}>{link.label}</Link>
            </li>
          ))}
        </ul>
        <p className="admin-nav-note">
          You are signed in as the site administrator. Changes you save here are visible to
          members right away.
        </p>
      </nav>
      <main className="page-main admin-main">{children}</main>
      <SiteFooter />
    </>
  );
}
