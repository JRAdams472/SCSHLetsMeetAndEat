import type { Metadata } from "next";
import Link from "next/link";
import { headers } from "next/headers";
import { fetchMe } from "@/lib/api";
import EventForm from "@/components/admin/EventForm";
import { emptyEventValues } from "@/lib/event-form";

export const metadata: Metadata = {
  title: "Add a new event",
};

export const dynamic = "force-dynamic";

export default async function NewEventPage() {
  const cookieHeader = (await headers()).get("cookie") ?? "";
  const session = await fetchMe(cookieHeader);

  return (
    <>
      <p className="admin-breadcrumb">
        <Link href="/admin/events">← Back to the event list</Link>
      </p>
      <h1 className="page-title">Add a new event</h1>
      <p>
        Fill in what you know — you can always come back and change it later. Nothing is
        visible to members until you publish it.
      </p>
      <EventForm csrfToken={session?.csrfToken ?? ""} initialValues={emptyEventValues()} />
    </>
  );
}
