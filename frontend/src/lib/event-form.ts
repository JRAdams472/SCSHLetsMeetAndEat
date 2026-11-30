/**
 * Pure helpers for the admin event form, shared between server components
 * (which build initial values) and the client form itself. They live outside
 * the client component module because server components cannot import
 * functions from "use client" files.
 */

export interface EventFormValues {
  title: string;
  eventDate: string;
  startTime: string;
  endTime: string;
  location: string;
  hostName: string;
  hostContact: string;
  capacity: number;
  bannerImage: string;
  descriptionMd: string;
  published: boolean;
  /** datetime-local value (YYYY-MM-DDTHH:MM) or empty. */
  publishAtLocal: string;
}

export function emptyEventValues(): EventFormValues {
  return {
    title: "",
    eventDate: "",
    startTime: "",
    endTime: "",
    location: "",
    hostName: "",
    hostContact: "",
    capacity: 30,
    bannerImage: "",
    descriptionMd: "",
    published: false,
    publishAtLocal: "",
  };
}

/** Convert an API event's publish_at timestamp to a datetime-local value. */
export function toLocalDateTimeInput(iso: string | null | undefined): string {
  if (!iso) {
    return "";
  }
  const date = new Date(iso);
  if (Number.isNaN(date.getTime())) {
    return "";
  }
  const pad = (n: number) => String(n).padStart(2, "0");
  return `${date.getFullYear()}-${pad(date.getMonth() + 1)}-${pad(date.getDate())}T${pad(
    date.getHours(),
  )}:${pad(date.getMinutes())}`;
}
