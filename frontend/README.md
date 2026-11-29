# Lets Meet & Eat — Frontend

Next.js (App Router) + TypeScript frontend for the Lets Meet & Eat club website
at Sun City Shadow Hills. Phase 1 delivers the **styled shell** only: layout,
branding, responsive structure, calendar and event placeholders. Event data is
synthetic and clearly labelled; backend integration arrives in phase 2.

## Stack

- Next.js 16.4.6, React 19.3.1, TypeScript 6.0.3
  - TypeScript stays on the 6.x line because typescript-eslint (used by
    `eslint-config-next`) requires the classic compiler API, which TypeScript
    7 does not yet expose. Revisit once typescript-eslint ships stable TS7
    support.
- Vitest + Testing Library for unit/component tests, v8 coverage
- Plain CSS (`src/app/globals.css`) implementing `../DESIGN.md` tokens — no
  Tailwind.

## Scripts

```bash
npm install
npm run dev            # local dev server
npm run build          # production build
npm start              # serve the production build
npm run lint           # eslint (flat config, next/core-web-vitals)
npm test               # vitest, single run
npm run test:coverage  # vitest with v8 coverage (85% threshold, 90% target)
```

## Structure

- `src/app/` — routes: `/` (homepage shell), `/calendar`, `/events/[id]`
- `src/components/` — shell components; all data arrives via props so API
  wiring in later phases does not change presentation code
- `src/lib/` — typed domain helpers (`events.ts`), calendar math
  (`calendar.ts`), formatting (`format.ts`), and the synthetic demo data
  (`demo-events.ts`) that phase 2 replaces with Go API calls

## Docker

`Dockerfile` builds the Next.js standalone output into a slim non-root image
for the root docker-compose orchestration.
