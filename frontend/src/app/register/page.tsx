import type { Metadata } from "next";
import { Suspense } from "react";
import SiteHeader from "@/components/SiteHeader";
import SiteFooter from "@/components/SiteFooter";
import AuthForm from "@/components/AuthForm";

export const metadata: Metadata = {
  title: "Create an account",
  description: "Create a free Lets Meet & Eat member account.",
};

export const dynamic = "force-dynamic";

function safeNext(raw: string | undefined): string {
  if (raw && raw.startsWith("/") && !raw.startsWith("//")) {
    return raw;
  }
  return "/";
}

export default async function RegisterPage({
  searchParams,
}: {
  searchParams: Promise<{ next?: string }>;
}) {
  const { next } = await searchParams;

  return (
    <>
      <SiteHeader />
      <main className="page-main">
        <h1 className="page-title">Create an account</h1>
        <p>
          A free member account lets you sign up for events, bring guests in your party, and
          receive email reminders before each gathering. All you need is your name, your email
          address, and a password.
        </p>
        <div className="content-card auth-card">
          <Suspense fallback={null}>
            <AuthForm mode="register" next={safeNext(next)} />
          </Suspense>
        </div>
      </main>
      <SiteFooter />
    </>
  );
}
