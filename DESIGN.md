<!-- SEED: established with the user before implementation; re-run $impeccable document once there's code to capture the actual tokens and components. -->
---
name: Lets Meet & Eat
description: Senior-friendly CMS design guidance for the Sun City Shadow Hills dining meetup website.
---

# Design System: Lets Meet & Eat

## Overview

**Creative North Star: "The Welcoming Community Table"**

Lets Meet & Eat should feel like a trusted community bulletin board translated into a clear modern website: warm, direct, readable, and simple to operate. It may borrow familiar mainstream social-product scanability, but it is not a social network and not a Facebook clone. The calendar, event details, capacity, and sign-up action are the center of the experience.

The product serves a senior community, so clarity outranks visual cleverness. Text must be large enough to read comfortably, controls must look like controls, navigation must stay predictable, and administrative forms must use plain language. There will not be a separate phone app, so the responsive website is the phone experience. Decoration supports recognition and warmth; it never competes with event logistics.

The supplied Lets Meet & Eat logo establishes the product identity: fresh green, purple, black, and a pale green warmth. The Sun City Shadow Hills logo establishes community trust and should appear as a secondary identity mark, not overwhelm the club brand.

**Key Characteristics:**

- Senior-friendly readability, spacing, contrast, and control sizes.
- Fully responsive layouts that are genuinely usable on phones.
- Event-first cards and pages, not generic social-feed noise.
- Clear calendar hierarchy and obvious sign-up actions.
- Fresh green as the primary welcoming action color.
- Purple used sparingly for emphasis, highlights, and brand recognition.
- Simple admin forms with large labels and plain-language validation.

## Colors

The palette strategy is a light neutral canvas with fresh green for action, purple for brand emphasis, and slate blue for stable community structure. These values are directional starting points derived from the supplied logo and Sun City Shadow Hills identity, not final extracted implementation tokens:

- **Meet Green** (`#8CC540` directional): primary actions, selected states, and positive availability cues.
- **Club Purple** (`#8E3C97` directional approximation): small brand accents, highlight details, and occasional secondary emphasis.
- **Shadow Hills Slate** (`#0F3653` directional): header text, footer structure, important links, and stable navigation.
- **Pale Table Green** (`#E7F4D8` directional): soft brand-tinted panels and highlight surfaces.
- **Warm Neutral** (`#F7F8F4` directional): page background.
- **Card White** (`#FFFFFF` directional): event cards, calendar cells, forms, and content surfaces.
- **Primary Ink** (`#17202A` directional): primary text.
- **Secondary Ink** (`#5C6670` directional): metadata and supporting copy.
- **Divider** (`#D8DDD3` directional): borders, separators, and input outlines.

**The Green Means Go Rule.** Green is reserved for actions and positive state: sign up, save, publish, available. Do not use it as a general decorative fill.

**The Purple Is a Signature Rule.** Purple appears in measured accents so the brand is recognizable without making the interface loud.

**The Contrast Before Brand Rule.** If a brand color fails contrast for text or controls, deepen it or use ink/slate instead. Brand expression never excuses unreadable text.

## Typography

The type direction is a familiar system-ui stack: `-apple-system`, `BlinkMacSystemFont`, `"Segoe UI"`, `Roboto`, `Helvetica`, `Arial`, `sans-serif`. This is a directional implementation starting point, not a final token commitment.

Typography must prioritize comfortable reading. Body copy should generally start at `18px` or larger for public content. Event titles should be bold and plain. Metadata such as date, time, location, host, and capacity must remain highly legible. Admin forms should use large labels, generous input text, and explicit helper text.

**The Large Enough Rule.** If a piece of text helps a resident decide whether to attend, it must not be tiny, faint, or hidden behind an icon.

### Hierarchy direction

- **Page titles:** bold, direct, and large enough to orient the visitor immediately.
- **Event titles:** strong semibold/bold, larger than surrounding copy.
- **Event logistics:** medium weight, high contrast, grouped tightly.
- **Body copy:** comfortable size and line height, restrained line length.
- **Form labels:** explicit text labels, never placeholder-only labels.

## Layout

The public layout should feel like a simple community CMS homepage:

1. A calm header with the Lets Meet & Eat logo, secondary Sun City Shadow Hills identity, and clear navigation.
2. A scrolling upcoming-events banner near the top.
3. A highlighted next upcoming event with prominent title, date, location, capacity/availability, and sign-up path.
4. A homepage calendar widget with event titles or clear event indicators.
5. Supporting CMS content below the event-focused areas.

A full calendar page expands the homepage widget into a larger month/grid view. Event detail pages use the confirmed event structure: Event Title first, optional Banner Image, Event Date, Event Description, Event Capacity, current signup count/availability, location/time/host details when present, and a clear sign-up control.

The admin layout should be a simple dashboard rather than a dense control panel. Use a small number of obvious destinations: Events, Users, Site Content. Event editing should follow the new-entry template: image banner first or optional banner control near the top, then title, date/time, description, capacity, publication controls including scheduled future publication date/time, and save/publish action.

On phones, every public and admin flow must remain usable without horizontal scrolling. Content collapses to one clear column, navigation becomes compact but explicit, form controls stay large, tables become cards or stacked rows, calendar cells remain legible, and primary actions remain easy to reach. Sticky actions may be used for joining or saving an event only when they do not cover essential details.

**The Event Facts First Rule.** A visitor should understand what the event is, when it happens, where it happens, how many people can attend, and how to join without scrolling through decoration.

**The One Job Per Screen Rule.** Admin screens should do one clear job at a time. Avoid dense multi-purpose dashboards, hidden actions, and unexplained icons.

## Elevation & Depth

Depth is restrained and functional. Cards and calendar surfaces are primarily separated by white fills, thin borders, and very subtle shadow. Floating elements such as menus and dialogs may use stronger shadow, but ordinary content stays visually calm.

A directional resting card treatment is a white surface with a light border and minimal shadow (for example, `0 1px 3px rgba(23, 32, 42, 0.12)` as a starting point). Do not use heavy neumorphic or glassmorphic effects.

## Shapes

The form language is friendly, stable, and easy to recognize. Cards use gently rounded corners (around `10px` directional). Buttons use clear rounded rectangles or pill forms with generous padding. Inputs use visible borders and comfortable height. Avatars are not central to this product and should not compete with event imagery.

**The Control Looks Like a Control Rule.** Buttons must look clickable, inputs must look typeable, links must be distinguishable, and selected calendar days must have visible state.

## Components

No implemented components exist yet. When implementation begins, prioritize these patterns:

- Upcoming-events scrolling banner.
- Highlighted next-event card.
- Homepage calendar widget.
- Full-page calendar grid.
- Event detail template with optional image banner and text below.
- Signup party-count selector capped at 4.
- Capacity/availability indicator.
- Senior-friendly admin event form.
- Scheduled publication date/time control with plain-language explanation.
- Markdown editing/preview pattern.
- User management table or large-row list.

## Do's and Don'ts

### Do:

- **Do** put event date, location, capacity, and signup availability in plain text.
- **Do** use large touch targets and generous form spacing.
- **Do** test phone-width layouts as a required viewport, not an afterthought.
- **Do** keep navigation labels literal: Home, Calendar, Events, Sign In, Admin.
- **Do** use familiar content-card patterns when they improve scanability.
- **Do** support optional banner images without requiring every event to have one.
- **Do** make Markdown preview clear enough that an administrator knows what will publish.
- **Do** keep branding, illustrations, copy, and imagery original to this product.
- **Do** label synthetic demonstration content clearly until real content exists.

### Don't:

- **Don't** copy Facebook logos, trademarks, proprietary artwork, exact page chrome, or branded interface assets.
- **Don't** turn the site into a generic social feed where dining events are secondary.
- **Don't** hide event logistics behind icons, tooltips, low contrast, or small type.
- **Don't** require administrators to understand technical terminology.
- **Don't** rely on hover, tiny calendar cells, wide tables, or horizontal scrolling for phone use.
- **Don't** use decorative gradients, oversized marketing heroes, or experimental navigation that slows down event discovery.
- **Don't** let purple or green flood large backgrounds at the expense of readability.
- **Don't** fabricate user counts, testimonials, restaurant partnerships, or social proof.
