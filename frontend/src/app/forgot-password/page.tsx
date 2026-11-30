import type { Metadata } from "next";
import SiteHeader from "@/components/SiteHeader";
import SiteFooter from "@/components/SiteFooter";
import ForgotPasswordForm from "@/components/ForgotPasswordForm";

export const metadata: Metadata = {
  title: "Forgot your password",
  description: "Request a password reset link for your Lets Meet & Eat account.",
};

export const dynamic = "force-dynamic";

export default function ForgotPasswordPage() {
  return (
    <>
      <SiteHeader />
      <main className="page-main">
        <h1 className="page-title">Forgot your password?</h1>
        <div className="content-card auth-card">
          <ForgotPasswordForm />
        </div>
      </main>
      <SiteFooter />
    </>
  );
}
