# AGENTS.md

SolianNext is a native Go port of Solian (Solar Network), built on IUF
(IslandUI) at `../IUF` and its `blueprints/iui` package — the native
counterpart of Solian's Island UI. Explore (the public timeline) is the first
page; the frame, navigation and feed are already in place for the rest of the
port.

## Commands

```bash
# Run the app (reads the public API; -server / SOLIAN_SERVER overrides it)
go run .

# Format, vet, test
gofmt -w *.go
go vet ./...
go test ./... -count=1

# Build the iOS app extensions and watch app before iuf on iOS
./ios/build.sh simulator   # or: ./ios/build.sh device

# Build to /tmp, never leave binaries in the repo
go build -o /tmp/soliannext .

# IUF checks when you touch ../IUF
cd ../../IUF
gofmt -w blueprints/iui/*.go
go test ./blueprints/iui ./ui/netimage -count=1
go vet ./blueprints/iui ./ui/netimage
GOOS=linux go build ./blueprints/iui ./ui/netimage
GOOS=windows go build ./blueprints/iui ./ui/netimage
```

`go.mod` replaces `src.solsynth.dev/islandui/iuf` with `../../IUF`, so IUF
changes are picked up immediately. Changes to IUF belong there, with their
tests; do not vendor copies into SolianNext.

## Updates

SolianNext updates through Solsynth Express (DistributionCenter) using IUF's
`express` plugin. `main.go` registers it against
`https://api.solian.app/dist` and product
`5260a14a-97f3-431c-9c2a-b174a4de7d97`, adds **Check for Updates…** to the
macOS app menu, and shows the same action in Settings → Quick links;
`iuf.json` has the matching `updates.express` block and update public key.
`iuf build` writes the platform update archives and
`iuf publish --platform express` uploads them. See [docs/updates.md](docs/updates.md)
for key setup, building, publishing and GitHub Actions secrets/variables.

## Three codebases: feel free to extend IUF and IUI

- **SolianNext** (this directory) is only the app: API client, Solian feed
  state and Solian-specific composition.
- **IUF** (`../IUF`) is the framework. **IUI** is its IslandUI blueprint package
  `../IUF/blueprints/iui` (tokens, icons, frame, scroll, panels, controls).
  You are free — encouraged — to update both IUI and the rest of IUF when the
  port needs something they do not yet have: add a component or variant to
  `blueprints/iui`, extend `ui`/`style` primitives, add a netimage helper,
  etc. Keep IUF's own style: packages under `ui/` stay headless; styled
  widgets live in `blueprints/iui`; add focused tests in the package you touch
  and keep `gofmt`, `go vet` and cross-platform builds green. Update IUF docs
  (`docs/ui/*.md`) when you add a public API.
- **Solian** (`../Solian`) is the Flutter reference implementation of the same
  product and the source of IslandUI's look, copy and behaviour. Reference it
  freely when porting: `Solian/lib/` for screens/widgets/state, and
  `Solian/socommon/packages/island_ui_foundation/lib/src/` for the original
  IslandUI components and tokens (frame, titlebar, scroll edge fade, pills,
  cards). Match its semantics and measurements before inventing new patterns.
  Treat `Solian/socommon/` as a submodule: read it for reference, do not edit
  it as part of SolianNext work.
- The Solar Network server (`../DysonNetwork`) is the source of truth for API
  fields and query parameters when the Dart SDK is not enough (e.g.
  `/sphere/posts` ordering, `X-Total`).
- Changes spanning app + IUF are expected; land the reusable part in IUF with
  tests and use it from SolianNext in the same pass.

## Layout

- `main.go` — flags/env, font registration, window creation.
  The window is `TitleBarHiddenInset` at 32 DIP, title "Solar Network",
  background `light-dark(#f6f2f6, #262528)`; `iui.Frame` draws the title bar.
- `internal/app/app.go` — the small composition-root facade used by `main`
  (`NewApp`, `App` alias, default persistence paths). Keep it thin: put new
  code in `ui` or `store` instead of growing this package.
- `internal/app/store/` — long-lived non-rendering state: the session
  (`Session`), preferences (`PreferencesStore`), navigation (`NavStore`),
  shared query cache (`Queries`) and base source interfaces. Stores must not
  depend on `ui`; inject callbacks or hooks when they need to notify the app.
- `internal/app/ui/` — the native UI: `App`, the shell/frame, Explore
  timeline, post cards, chat, account, creator, wallet and all other pages,
  plus their tests. Build on `blueprints/iui` components and tokens.
- `internal/network/` — typed client for the Solar Network API, models, WebSocket
  and optional source interfaces. Public read plus optional bearer auth.
- `assets/` — Solian's Nunito faces and brand mark (copied from `Solian/`).
- Tests live beside the `ui` code and use stub sources; never hit the network
  in tests.

## Architecture

- `TimelineSource.ListTimeline(ctx, TimelineQuery) (TimelinePage, error)` feeds
  Explore; `PostSource.ListPosts(ctx, Query) (Page, error)` feeds category,
  search, publisher and shuffle pages. `Query.Order` is `OrderLatest` (`date`)
  or `OrderPopular` (`popularity`); post-list requests send `replies=false`.
- Timeline state lives in signals on `timeline` (`events`, `firstLoading`,
  `refreshing`, `loadingMore`, `moreErr`, `hasMore`, `topHover`,
  `featuredOpen`, `moreOpen`, `scroll`). All writes happen on handlers or
  inside `c.Post` callbacks from fetch goroutines; never write signals during
  view construction.
- Requests use a generation counter plus `context.CancelFunc`. A reload
  increments `gen`, cancels the previous request and drops stale results;
  `OnCleanup` closes both. The initial fetch starts from `view` without
  writing signals. Refresh keeps the current events until the new page lands;
  a failed refresh toasts and keeps the events; a failed first load shows the
  empty state.
- Timeline pagination follows `next_cursor`; appended pages are deduplicated by
  event ID. `timelineEventRows` decodes and coalesces the event types: posts,
  `discovery`/`discovery.v2`, `presence.friend`, `status.friend` and
  `service.event` (contiguous same-account work/realm bursts fold into one
  row). `pageHasMore` (X-Total or full-page fallback) remains for post lists.
- The feed is a virtualized `ui.List` wrapped in `iui.FadeEdges`. It starts at
  page y 0 and carries a top spacer so cards scroll behind the floating header;
  rows are `feedSpacer`, `feedFriends`, `feedFeatured`, `feedPost`,
  `feedDiscovery`, `feedPresence`, `feedStatus`, `feedService`.
- The header morphs flat → pills when `scroll.Y() > 12`. It deliberately keeps
  the same padding in both states so only color/radius/shadow animate and
  nothing jumps sideways.

## UI conventions

- Build with `blueprints/iui` components first (`Frame`, `TitleBar`, `NavRail`,
  `BottomNav`, `Fab`, `PillButton`, `HScroll`, `ScrollView`, `FadeEdges`,
  `UserAvatar`, `Chip`, `EmptyState`, `MarkdownContent`). Do not add a second
  convention inside SolianNext; if a component is missing or needs a variant,
  add it to `../IUF/blueprints/iui` with a test and use it from here.
- Tokens come from `blueprints/iui/tokens.go` (`CardBg`, `FrameBg`, `PillBg`,
  `RailActive*`, `Fab*`, `Online`, `PageRadius`, `HeaderHeight`, …). Avoid raw
  hex in SolianNext except brand assets.
- **Animations are IUF's job.** Every state change should be animated with IUF
  motion: `ui.Animate` + `ui.Transition` (Colors, Radius, Shadow, Opacity, Pose,
  Position, Width/Height), `s.When` for state styles, `s.Enter`/`s.Exit` for
  appearing controls, and blueprint motion curves (`DurationBase`,
  `DurationFast`, `EaseOut`, `EaseIn`). Never write bespoke frame loops,
  timers, goroutine sleeps, or ad-hoc interpolation.
- Header flat↔pill: animate colors, radius and shadow with constant geometry
  (`headerMotion`). Refresh pill and hover chevrons: Enter/Exit opacity +
  scale/position, fast exit (`floatMotion` / HScroll button motion). Bottom nav
  and drawer: `appMotion`. Edge fades: opacity transition tied to scroll state.
  Content and empty states fade in/out (`contentMotion`).
- When a new interaction, panel, pill, hover affordance or state change lacks a
  motion, do not ship it static: **ask the user how it should move and implement
  that animation in the IUF component** so every future app gets it too. When
  the user asks to animate something, use the IUF primitives above, not
  app-local animation code.
- Icons are Google Material Symbols (Apache-2.0) from IUF's `icons` fonts:
  `iui.GlyphIcon` draws the rounded FILL 0 glyph, `iui.FilledGlyphIcon` the
  FILL 1 one, and `Icon.Shape`/`Icon.Filled` switch either. Header action
  buttons use the filled rounded glyphs — `headerIcon` fills whatever glyph
  it is handed, and hand-built header action buttons pass
  `iui.FilledGlyphIcon` (leading nav buttons stay unfilled). The only local
  SVG is `assets/solian-mark.svg`, Solian's brand mark.
- Fonts: Nunito (400/700/italic) is registered as `"Nunito"` and the default
  `FontSans`; body Markdown in the feed overrides `iui.MarkdownTheme` to
  14 / 1.45 because the blueprint's 15 / 1.7 is for long-form reading.
- The app is zh-CN in the frame copy ("探索", "在线好友", "精选帖子", "反应",
  "刷新", "发帖", …) to match the Solian target; keep new frame copy consistent.
- The frame was matched to a 1510×949 target: page panel starts at x 78, feed
  column max width 696, friends strip 84 high, section bar 40 high, `探索` at 17
  DIP bold beside a 21 DIP compass, header height 76. Measure against the
  target before changing sizes; the header title was once 23 DIP and visibly
  too large.
- WebP is required: Solian's CDN transcodes uploads to WebP. Keep the blank
  `golang.org/x/image/webp` import in `theme.go`.
- Remote images/avatars go through `ui/netimage` (`netimage.Image`,
  `netimage.Load`, `netimage.Resolver` for Markdown); avatars keep the IUF
  initials avatar until the picture lands (`remoteAvatar`).
- `assets/solian-mark.svg` + embedded Nunito are in `theme.go`; register fonts
  before opening windows and in `TestMain`.

## Testing rules

- Use `ui.Tester` / `ui.NewTesterWith(..., Now, Dark)` with a stub `PostSource`.
  Pump frames with the `pumpUntil` helper (a hang turns into a failure; never
  tune sleeps as a correctness signal).
- Assert visible/user-facing behaviour: frame labels, text, paging requests,
  dedupe, error/retry/empty states, context menu copy/open, shortcuts, hover
  refresh pill, section collapse, responsive bottom nav/drawer.
- Assert motion where it matters with `tt.Animating()` after the state change
  (header pill morph, refresh pill, hover chevrons).
- Temporary preview rendering (`ui.Tester.Image()` → PNG in `/tmp`) is fine
  for visual verification of a layout change; delete the temporary test file
  afterwards. Do not commit screenshots or binaries.

## Verification before finishing

- Last edit is followed by `gofmt -w`, `go vet ./...`, `go test ./... -count=1`
  in SolianNext.
- Any IUF change: its package tests, `go vet`, and linux/windows compile.
- For UI changes, render or launch the actual surface and compare against the
  Solian target; state explicitly what was checked.
