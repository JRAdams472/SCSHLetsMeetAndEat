import Image from "next/image";
import Link from "next/link";
import { headers } from "next/headers";
import { fetchMe } from "@/lib/api";
import { canAdminister } from "@/lib/roles";
import SignOutButton from "@/components/SignOutButton";

/**
 * Co-branded site header: the community mark leads at the far left, followed
 * by a crisp typographic Lets Meet & Eat lockup derived from the club logo's
 * green/purple palette. Auth state is resolved server-side by forwarding the
 * session cookie to the backend.
 */
export default async function SiteHeader({ currentPath = "/" }: { currentPath?: string }) {
  const cookieHeader = (await headers()).get("cookie") ?? "";
  const session = await fetchMe(cookieHeader);

  const links = [
    { href: "/", label: "Home" },
    { href: "/calendar", label: "Calendar" },
  ];

  return (
    <header className="site-header">
      <div className="site-header-inner">
        <div className="brand-cluster">
          <div className="brand-community">
            <Image
              src="/sun-city-shadow-hills-logo.png"
              alt="Sun City Shadow Hills community logo"
              width={350}
              height={70}
              className="brand-community-logo"
              priority
            />
          </div>
          <span className="brand-separator" aria-hidden="true" />
          <Link href="/" className="brand" aria-label="Lets Meet and Eat home">
            <span className="brand-emblem" aria-hidden="true">
              &amp;
            </span>
            <span className="brand-lockup">
              <span className="brand-prefix">lets</span>
              <span className="brand-wordmark">
                <span className="brand-meet">Meet</span>
                <span className="brand-amp">&amp;</span>
                <span className="brand-eat">Eat</span>
              </span>
            </span>
          </Link>
        </div>
        <nav className="site-nav" aria-label="Main navigation">
          <ul>
            {links.map((link) => (
              <li key={link.href}>
                <Link
                  href={link.href}
                  aria-current={currentPath === link.href ? "page" : undefined}
                >
                  {link.label}
                </Link>
              </li>
            ))}
            {session && canAdminister(session.user.role) ? (
              <li>
                <Link href="/admin" aria-current={currentPath === "/admin" ? "page" : undefined}>
                  Admin
                </Link>
              </li>
            ) : null}
            {session ? (
              <>
                <li>
                  <Link
                    href="/account/security"
                    aria-current={currentPath === "/account/security" ? "page" : undefined}
                  >
                    My Account
                  </Link>
                </li>
                <li className="nav-user">
                  <span className="nav-user-name">Signed in as {session.user.display_name}</span>
                </li>
                <li>
                  <SignOutButton csrfToken={session.csrfToken} />
                </li>
              </>
            ) : (
              <li>
                <Link
                  href="/signin"
                  aria-current={currentPath === "/signin" ? "page" : undefined}
                >
                  Sign In
                </Link>
              </li>
            )}
          </ul>
        </nav>
      </div>
    </header>
  );
}
