---
version: 1
slug: "frontend-src-views-user-keysview-vue"
primary_target: "frontend/src/views/user/KeysView.vue"
related_targets: ["frontend/src/components/keys/EndpointPopover.vue","frontend/src/components/keys/KeysGroupedBands.vue","frontend/src/components/keys/KeyActionsCell.vue","frontend/src/components/keys/KeySecretCell.vue","frontend/src/components/keys/KeyRateLimitCell.vue","frontend/src/components/keys/KeyFormDrawer.vue","frontend/src/components/keys/UseKeyModal.vue"]
---

# User API Keys Workspace

Mode: Operate. Route: `/keys`.

Audience and task: authenticated end users manage 1–50+ API keys across multiple AI provider groups, quickly scan status, spend, concurrency and quota alerts without horizontal scrolling, copy secrets, switch groups, edit policies/limits, and open ready-to-paste CLI quick-connect configurations across available endpoints.

Critique reference sketch: `.impeccable/mocks/decision/keys-grouped-band-ledger.html`.

## Direction contract

THESIS: A group-banded hairline ledger fused with an optional multi-column credential card vault replaces the redundant double header, sprawling endpoint chips, and horizontal-scrolling 9-column table with one cohesive workspace where group metadata rises to collapsible band headers and every key row fits cleanly with explicit quick-connect actions.

OWN-WORLD: Inherit Sub2API's established `DESIGN.md` palette (teal `#0d9488`/`#14b8a6` primary button and active selection, cool slate `canvas`, white/dark `surface`, `surface-2`, `surface-3`, 1px `edge` hairlines), system sans typography, tabular figures, real `PlatformIcon` vector marks, consistent `Icon.vue` hairline stroke SVGs (zero emojis or Unicode pictographs), and accessible semantic foregrounds (`emerald-700/300`, `amber-700/300`, `red-700/300`).

STORY: Scan the top status & health bar to confirm active keys, live concurrency, page spend, and any quota warnings; locate a key by group band, status filter, or search; copy its secret or open Quick Connect with endpoint switching in one click; switch between grouped hairline list, grouped 3-column credential cards, or flat sortable table without losing filters or selections.

FIRST VIEWPORT: `AppHeader` carries the page title with no duplicate `PageHeader`. Row 1 is a single-row ~770px-budget control bar that never wraps `+ Create Key` onto an orphan line at 1280px: left holds search and group filter select; right holds the compact `API Endpoints (N)` popover trigger, `Group by` toggle, `Cards / List` segmented switcher, column settings (in list mode), refresh, and primary `+ Create Key`. Row 2 is one hairline-divided Status & Health strip: left holds interactive status tabs (`All / Active / Inactive / Alerts`), right holds real operational readouts (live concurrency, page today & 30d spend, conditional quota-warning pill). Below sits collapsible Group Bands with platform icon, full group name, multiplier chip, key count, live concurrency, today subtotal, and quick `+ New` button, rendering zero-horizontal-scroll list rows by default (or 3-column credential cards when toggled).

FORM: Fused Group-Banded Hairline Ledger with Credential Card Vault toggle (`keys-grouped-band-ledger`), user-pinned fusion from Round 2 candidates #7 and #6, `seed:dbdfa71dd083d5ee`. Signature interaction: toggling between Grouped List, Grouped Credential Cards, and Flat Sortable Table preserves search, status, group filters, and bulk selection in place; clicking `API Endpoints` reveals all endpoints with copy and speed-test links; opening `Use Key` lets users switch Default/JP/HK endpoints live to rewrite config snippets. Motion stays within brief 150ms transitions with `prefers-reduced-motion` honored.

FINISH: unreviewed and undocumented is unfinished; this build ends with the finish review, the verdict, DESIGN.md, and every shipping raster carrying its provenance

Constraints: no backend API changes; Chinese copy uses classifier `个` (never `把`) and concise `配额预警 N` phrasing; zero emojis or Unicode pictograph icons; preserve onboarding `data-tour` selectors, server-side search/filter/sort/pagination, non-blocking usage stats loading, inline group switch confirmation, bulk selection/edit, column visibility persistence, CC Switch import, quota/rate-limit resets, `zh`/`en` localization, and light/dark parity. No shipping raster assets are needed.

## Completion

- Verified via `vue-tsc --noEmit`, ESLint, Vitest (`88/88` tests across 7 suites), `vite build`, `impeccable detect --json --changed` (`[]`), and Playwright browser verification (`26/26` assertions across `1440px`, `1280px`, `1024px`, `390px`, cards mode, dark mode, endpoints popover, `UseKeyModal`, and `KeyFormDrawer`).
- Independent finish review (`impeccable-finish-reviewer`): Round 1 returned `disposition: fix` (8 material fixes); post-fix Verdict Pass scored all 8 fixes `resolved` with 0 regressions and returned `disposition: ship`.
- Established `DESIGN.md` and `.impeccable/design.json` verified consistent and preserved unchanged.

