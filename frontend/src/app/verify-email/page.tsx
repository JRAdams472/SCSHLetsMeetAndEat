import type { Metadata } from "next";
import { Suspense } from "react";
import SiteHeader from "@/components/SiteHeader";
import SiteFooter from "@/components/SiteFooter";
import VerifyEmailForm from "@/components/VerifyEmailForm";

export const metadata: Metadata = {
  title: "Verify your email",
  description: "Confirm your email address for your Lets Meet & Eat account.",
};

export const dynamic = "force-dynamic";

export default function VerifyEmailPage() {
  return (
    <>
      <SiteHeader />
      <main className="page-main">
        <h1 className="page-title">Verify your email address</h1>
        <div className="content-card auth-card">
          <Suspense fallback={null}>
            <VerifyEmailForm />
          </Suspense>
        </div>
      </main>
      <SiteFooter />
    </>
  );
}
