import type { Metadata } from "next";
import { Suspense } from "react";
import SiteHeader from "@/components/SiteHeader";
import SiteFooter from "@/components/SiteFooter";
import ResetPasswordForm from "@/components/ResetPasswordForm";

export const metadata: Metadata = {
  title: "Choose a new password",
  description: "Reset the password on your Lets Meet & Eat account.",
};

export const dynamic = "force-dynamic";

export default function ResetPasswordPage() {
  return (
    <>
      <SiteHeader />
      <main className="page-main">
        <h1 className="page-title">Choose a new password</h1>
        <div className="content-card auth-card">
          <Suspense fallback={null}>
            <ResetPasswordForm />
          </Suspense>
        </div>
      </main>
      <SiteFooter />
    </>
  );
}
