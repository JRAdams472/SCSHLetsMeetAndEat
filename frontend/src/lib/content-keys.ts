/**
 * Friendly names for the CMS content blocks used across the public site.
 * Keys are machine identifiers in the database; admins should only ever
 * see the plain-language names.
 */

export interface FriendlyContentName {
  title: string;
  description: string;
}

const FRIENDLY_NAMES: Record<string, FriendlyContentName> = {
  "home.about": {
    title: "Homepage welcome text",
    description:
      "The introduction on the homepage, below the upcoming events — who the club is and what members can expect.",
  },
};

/** Content keys that appear in the admin list even before any text exists. */
export const KNOWN_CONTENT_KEYS: string[] = Object.keys(FRIENDLY_NAMES);

/** The friendly name for a content key, with a readable fallback for unknown keys. */
export function friendlyContentName(key: string): FriendlyContentName {
  const known = FRIENDLY_NAMES[key];
  if (known) {
    return known;
  }
  const readable = key
    .split(/[.]/)
    .map((part) => part.replace(/[-_]/g, " "))
    .join(" — ");
  return {
    title: readable.charAt(0).toUpperCase() + readable.slice(1),
    description: `Text block “${key}” used somewhere on the site.`,
  };
}
