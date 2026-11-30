/**
 * Shared role definitions — the frontend mirror of the backend's
 * store.CanAdminister. No component may compare against the literal role
 * strings directly; use these helpers so the superuser role is handled
 * consistently everywhere (finding F11).
 */

export type Role = "member" | "host" | "admin" | "superuser";

/** Roles whose holders may use the administration interface. */
export function canAdminister(role: string): boolean {
  return role === "admin" || role === "superuser";
}

/** Only the superuser may appoint or remove administrators. */
export function isSuperuser(role: string): boolean {
  return role === "superuser";
}

/** Human-friendly label for badges. */
export function roleLabel(role: string): string | null {
  if (role === "superuser") return "Superuser";
  if (role === "admin") return "Administrator";
  return null;
}

/** Attestation methods accepted when promoting a member, in display order. */
export const ATTESTATION_METHODS = [
  {
    value: "in-person",
    label: "In person",
    help: "You confirmed who they are face to face, for example at a club event.",
  },
  {
    value: "phone",
    label: "Phone call",
    help: "You called them at a number you already knew and confirmed their identity.",
  },
  {
    value: "video",
    label: "Video call",
    help: "You confirmed their identity face to face over a video call.",
  },
] as const;
