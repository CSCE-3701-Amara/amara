# Dr. Unslopovich's diagnosis

Verdict: The first-run screens have a clear AMARA identity; the candidate feed forgets its search when the URL changes and labels one page as if it were the whole result set.

Stack: Next.js 16, React 19, CSS Modules; responsive web app and public landing page.

Reviewed: Public landing page and candidate/company sign-in; candidate opportunity feed and employer posting list as primary workspace entry points. Playwright screenshots at 375, 768, 1280, and 1920px for `/` and `/login`; workspace routes were rendered without an authenticated session or API data, then reviewed from source. No tests run.

Score: 19/24 Outpatient  Task path 3 · Truth 3 · Native fit ~3 · States ~3 · Access ~3 · Specificity 4

Performance: Not profiled. The candidate feed requests up to 20 jobs per page and maps only the current page; no measured performance issue was established.

## Noticeable

- [job-feed.tsx:68](/home/ziadeliwa/AUC/csce-3701-software-engineering/amara/web/src/features/cand/components/job-feed.tsx:68) Search filters and cursor history live only in React state. Reloading or sharing the page loses the query and page position, and browser history cannot restore a previous filter set. -> Encode active filters and pagination in the URL, and derive feed state from it.
- [job-feed.tsx:175](/home/ziadeliwa/AUC/csce-3701-software-engineering/amara/web/src/features/cand/components/job-feed.tsx:175) The heading counts `items.length`, which is only the current cursor page, then labels that number “opportunities.” When `next_cursor` exists, the screen can be read as showing the total. -> Label it as the number shown, or return and display a true total from the API.

## Minor

- [welcome.module.css:18](/home/ziadeliwa/AUC/csce-3701-software-engineering/amara/web/src/app/welcome.module.css:18) The desktop hero is fixed at 1,228.8px high. At 1280×800 the primary action is visible, but the “Built in Egypt” block and the next section sit below the first fold, with considerable vertical space after the action. -> Consider a viewport-aware height and tighter spacing while preserving the distinctive orange hero composition.
- [auth.module.css:39](/home/ziadeliwa/AUC/csce-3701-software-engineering/amara/web/src/features/auth/components/auth.module.css:39) The small tracked-capitals “For candidates” eyebrow repeats the selected Candidate option in the role switcher. -> Use sentence case or remove the duplicate label.

## Worth keeping

- The home and sign-in pages use AMARA’s recognizable orange, lime, warm neutrals, and Funnel type rather than a generic dashboard theme.
- The primary sign-in and sign-up links remain visible; the hero action accurately scrolls to the “How it works” section.
- The form fields have persistent labels, visible global focus styling, and 16px input text. The sign-in layout reflows into one column on narrow screens.
- I captured 375, 768, 1280, and 1920px public-page screenshots; no horizontal overflow appeared at those widths. The candidate feed also switches its filter/result layout to one column on small screens.
- The feed distinguishes API failure from an empty result, has a retry action, and provides a separate no-matches state.

## Not checked

- Authenticated candidate and employer screens with real data; workspace routes rendered only with the API unavailable.
- Keyboard-only walkthrough, screen-reader output, 200% browser zoom, dark appearance, and performance profiling.
- The app sets `color-scheme: light`; no dark theme implementation was found. Dark-mode expectations are not documented.
