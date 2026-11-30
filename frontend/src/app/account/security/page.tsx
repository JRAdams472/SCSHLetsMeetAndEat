import type { Metadata } from "next";
import SiteHeader from "@/components/SiteHeader";
import SiteFooter from "@/components/SiteFooter";
import SecurityPanel from "@/components/SecurityPanel";

export const metadata: Metadata = {
  title: "Account security",
  description: "Manage passkeys and security verification for your Lets Meet & Eat account.",
};

export const dynamic = "force-dynamic";

export default function SecurityPage() {
  return (
    <>
      <SiteHeader />
      <main className="page-main">
        <h1 className="page-title">Account security</h1>
        <div className="content-card auth-card">
          <SecurityPanel />
        </div>
      </main>
      <SiteFooter />
    </>
  );
}
