import type { Metadata } from "next";
import Link from "next/link";
import { headers } from "next/headers";
import { notFound } from "next/navigation";
import { fetchAdminEvent, fetchMe } from "@/lib/api";
import EventForm from "@/components/admin/EventForm";
import { toLocalDateTimeInput } from "@/lib/event-form";

export const metadata: Metadata = {
  title: "Edit event",
};

export const dynamic = "force-dynamic";

export default async function EditEventPage({ params }: { params: Promise<{ id: string }> }) {
  const { id } = await params;
  const cookieHeader = (await headers()).get("cookie") ?? "";
  const [session, event] = await Promise.all([fetchMe(cookieHeader), fetchAdminEvent(id, cookieHeader)]);

  if (!event) {
    notFound();
  }

  return (
    <>
      <p className="admin-breadcrumb">
        <Link href="/admin/events">← Back to the event list</Link>
        {" · "}
        <Link href={`/admin/events/${id}/signups`}>See the sign-up list</Link>
      </p>
      <h1 className="page-title">Edit: {event.title}</h1>
      <EventForm
        csrfToken={session?.csrfToken ?? ""}
        eventId={id}
        initialValues={{
          title: event.title,
          eventDate: event.event_date,
          startTime: event.start_time ?? "",
          endTime: event.end_time ?? "",
          location: event.location ?? "",
          hostName: event.host_name ?? "",
          hostContact: event.host_contact ?? "",
          capacity: event.capacity,
          bannerImage: event.banner_image ?? "",
          descriptionMd: event.description_md ?? "",
          published: event.published,
          publishAtLocal: toLocalDateTimeInput(event.publish_at),
        }}
      />
    </>
  );
}
