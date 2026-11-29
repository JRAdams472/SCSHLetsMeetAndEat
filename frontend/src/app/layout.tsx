import type { Metadata } from "next";
import "./globals.css";

export const metadata: Metadata = {
  title: {
    default: "Lets Meet & Eat at Sun City Shadow Hills",
    template: "%s | Lets Meet & Eat",
  },
  description:
    "Dining and social events for the Sun City Shadow Hills community, hosted by the Lets Meet & Eat club.",
};

export default function RootLayout({ children }: { children: React.ReactNode }) {
  return (
    <html lang="en">
      <body>{children}</body>
    </html>
  );
}
