import type { Metadata } from "next";
import { Suspense } from "react";
import SiteHeader from "@/components/SiteHeader";
import SiteFooter from "@/components/SiteFooter";
import AuthForm from "@/components/AuthForm";

export const metadata: Metadata = {
  title: "Sign in",
  description: "Sign in to your Lets Meet & Eat member account.",
};

export const dynamic = "force-dynamic";

function safeNext(raw: string | undefined): string {
  if (raw && raw.startsWith("/") && !raw.startsWith("//")) {
    return raw;
  }
  return "/";
}

export default async function SignInPage({
  searchParams,
}: {
  searchParams: Promise<{ next?: string }>;
}) {
  const { next } = await searchParams;

  return (
    <>
      <SiteHeader currentPath="/signin" />
      <main className="page-main">
        <h1 className="page-title">Sign in</h1>
        <p>
          Sign in with the email address and password you registered with. Once signed in, you
          can sign up for events and manage your reservations.
        </p>
        <div className="content-card auth-card">
          <Suspense fallback={null}>
            <AuthForm mode="signin" next={safeNext(next)} />
          </Suspense>
        </div>
      </main>
      <SiteFooter />
    </>
  );
}
