import Image from "next/image";
import Link from "next/link";

/**
 * Calm site header: Lets Meet & Eat primary branding, Sun City Shadow Hills
 * as the secondary community identity, and literal navigation labels.
 */
export default function SiteHeader({ currentPath = "/" }: { currentPath?: string }) {
  const links = [
    { href: "/", label: "Home" },
    { href: "/calendar", label: "Calendar" },
  ];

  return (
    <header className="site-header">
      <div className="site-header-inner">
        <Link href="/" className="brand" aria-label="Lets Meet and Eat home">
          <Image
            src="/lets-meet-eat-logo.png"
            alt="Lets Meet & Eat club logo"
            width={200}
            height={200}
            className="brand-logo"
            priority
          />
        </Link>
        <div className="brand-community">
          <Image
            src="/sun-city-shadow-hills-logo.png"
            alt="Sun City Shadow Hills community logo"
            width={350}
            height={70}
            className="brand-community-logo"
          />
          <span>
            A club of the Sun City
            <br />
            Shadow Hills community
          </span>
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
          </ul>
        </nav>
      </div>
    </header>
  );
}
