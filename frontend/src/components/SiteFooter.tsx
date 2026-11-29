import Link from "next/link";

export default function SiteFooter() {
  return (
    <footer className="site-footer">
      <div className="site-footer-inner">
        <strong>Lets Meet &amp; Eat</strong>
        <span className="footer-note">
          A dining and social club for residents of Sun City Shadow Hills.
        </span>
        <span className="footer-note">
          <Link href="/calendar">Calendar</Link>
        </span>
      </div>
    </footer>
  );
}
