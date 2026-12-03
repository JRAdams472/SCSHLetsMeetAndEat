---
name: Lets Meet & Eat
description: Senior-friendly CMS design guidance for the Sun City Shadow Hills dining meetup website.
---

# Design System: Lets Meet & Eat

## Overview

**Creative North Star: "The Resort Community Table"**

Lets Meet & Eat should feel like the lifestyle websites seniors in these communities already know and trust: bright, airy, resort-calm, and effortless to scan. The visual direction is inspired by Del Webb's community sites (delwebb.com) — a bright cyan header, deep ocean-blue pill actions, light gray canvas, white surfaces, and generous rounded typography — reinterpreted as an original system for this club. We copy no assets, layouts, or copy from the reference; we adopt its feel because the audience already reads it fluently.

The product serves a senior community, so clarity outranks visual cleverness. Text must be large enough to read comfortably, controls must look like controls, navigation must stay predictable, and administrative forms must use plain language. There will not be a separate phone app, so the responsive website is the phone experience. Pages use the full width of large screens — no cramped centered columns — while prose measure stays readable.

The Sun City Shadow Hills logo leads at the far left of a single white co-brand plate in the cyan header. The supplied Lets Meet & Eat bitmap remains the source brand reference, but the header does not rely on its small artwork: the club identity is rebuilt as a crisp typographic lockup in Nunito, using a contrast-safe deepened green, club purple, and a circular ampersand plate motif. This keeps the community mark first while making the club name legible and professional at desktop and phone sizes.

**Key Characteristics:**

- Senior-friendly readability, spacing, contrast, and control sizes.
- Bright cyan header bar with white bold navigation — the resort-site signature.
- Deep ocean-blue pill buttons as the single obvious action style.
- Fully responsive layouts that are genuinely usable on phones.
- Full-width desktop layout with a fluid gutter; dense information without clutter.
- Simple admin forms with large labels and plain-language validation.

## Colors

The palette strategy is a light cool-gray canvas with white surfaces, bright cyan for brand presence, and deep ocean blue for every action and interactive state. Implemented tokens:

- **Sky** (`#41B9DB`): decorative fills, badges, hover tints — never small text.
- **Sky Soft** (`#6CC9E3`): lighter accent tint for large decorative moments.
- **Header Sky** (`#1899C3`): the deepened cyan header bar. Deepened from the reference's `#41B9DB` specifically so white bold navigation text meets at least 3:1 contrast — the exact reference cyan fails even large-text contrast, and this audience cannot afford that.
- **Ocean** (`#0273A6`): primary action fills, links, focus rings, selected states. Passes 4.5:1 on white.
- **Ocean Deep** (`#015A83`): hover/active state for ocean actions.
- **Deepwater** (`#0C4A66`): footer and dark structural fills.
- **Mist** (`#E4F4FB`): pale cyan tint surfaces — highlights, info panels, selected rows.
- **Club Green** (`#658F20`): contrast-safe display-text green deepened from the club logo; the original bright lime (`#88C038`) is decorative only.
- **Club Purple** (`#842183`): club wordmark accents and the ampersand emblem.
- **Club Plate** (`#E7F2D9`): pale green backing tint for the circular club emblem.
- **Canvas** (`#F4F6F7`): page background.
- **Card White** (`#FFFFFF`): cards, calendar cells, forms, content surfaces.
- **Ink** (`#343434`): headings and primary text — the reference's soft near-black.
- **Ink Soft** (`#4C565F`): metadata and supporting copy (contrast-safe).
- **Divider** (`#D9E2E7`): borders, separators, input outlines.
- **Danger Ink** (`#8C2F1B`): destructive actions and errors.

**The Blue Means Go Rule.** Ocean blue is reserved for actions and interactive state: sign up, save, publish, links, focus. Bright cyan is decoration and brand presence; it never carries small text.

**The Contrast Before Brand Rule.** If a brand color fails contrast for text or controls, deepen it — as the header bar already demonstrates. Brand expression never excuses unreadable text.

## Typography

The typeface is **Nunito** (OFL freeware, self-hosted via next/font), the closest freeware match to the reference's MuseoSans: a rounded humanist sans that reads as warm and approachable at large sizes. Weights in use: 400 body, 600 headings, 700 emphasis/controls, 800 reserved for rare display moments.

Typography must prioritize comfortable reading. Body copy starts at `18px`. Headings are soft near-black ink at weight 600 with slight positive letter-spacing — never loud. Event titles are strong and plain. Metadata such as date, time, location, host, and capacity must remain highly legible.

**The Large Enough Rule.** If a piece of text helps a resident decide whether to attend, it must not be tiny, faint, or hidden behind an icon.

## Controls and components

- **Primary buttons:** deep ocean-blue pills (fully rounded), white bold text, generous padding. One primary action per view.
- **Secondary buttons:** white with an ocean outline, pill-shaped, mist hover.
- **Navigation:** white bold links on the cyan bar; hover is a translucent white pill; the current page inverts to a white pill with ocean text.
- **Cards:** white, 10px radius, single soft cool shadow — no border-plus-shadow ghost cards.
- **Inputs:** 8px radius, 2px dividers, large text, explicit labels; focus rings in ocean.
- **Tables and rosters:** full-width, generous row height, mist-tinted interactive rows.
- **Icons:** drawn line icons in one consistent stroke; never emoji or unicode glyphs standing in for iconography.
- **Dropdowns and selects:** white surfaces with cyan accents, clear focus state.

## Layout

Pages use the maximum width of the screen with a fluid gutter (`clamp(1rem, 3vw, 2.5rem)`) — on wide desktop monitors content spans the display rather than floating in a narrow centered column. Prose paragraphs keep a readable measure. The markdown editor and other working surfaces expand with the screen. On phones everything collapses to a single comfortable column with no horizontal overflow — verified, not assumed.

## What this design is not

- Not a Facebook clone — the earlier direction was replaced at user direction.
- Not a copy of delwebb.com — no assets, imagery, copy, or layouts are reproduced; it is a feel-alike original system.
- Not a social feed — the calendar, event details, capacity, and sign-up action are the center of the experience.
