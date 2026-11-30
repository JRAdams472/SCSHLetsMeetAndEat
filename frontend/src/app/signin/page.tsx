import type { Metadata } from "next";
import { Suspense } from "react";
import SiteHeader from "@/components/SiteHeader";
import SiteFooter from "@/components/SiteFooter";
import AuthForm from "@/components/AuthForm";
import { safeNextPath } from "@/lib/redirect";
import { siteOrigin } from "@/lib/server-origin";

export const metadata: Metadata = {
  title: "Sign in",
  description: "Sign in to your Lets Meet & Eat member account.",
};

export const dynamic = "force-dynamic";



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
            <AuthForm mode="signin" next={safeNextPath(next, await siteOrigin())} />
          </Suspense>
        </div>
      </main>
      <SiteFooter />
    </>
  );
}
