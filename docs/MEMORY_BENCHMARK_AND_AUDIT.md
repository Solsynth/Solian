# Flutter macOS Memory Benchmark & Audit Report

- **Date:** 2026-12-04
- **App:** Solian (`dev.solsynth.solian` 4.2.0+321)
- **Toolchain:** Flutter `3.47.9` (stable) / Dart `3.13.7` / macOS ARM64 (`--profile` AOT build)
- **Purpose:** Measure why Solian consumes significantly more memory than native AppKit, Qt, or wxWidgets apps, separate inherent Flutter baseline costs from app-specific issues, and provide a reusable audit checklist for other Flutter desktop apps.

---

## 1. Executive Summary

At idle (~15–22 seconds after cold launch, without user interaction), Solian (`--profile` AOT) reached:

- **Physical Footprint (`footprint` / Activity Monitor):** **1,170–1,182 MB** (**1,486 MB peak**)
- **Idle CPU:** **64–135%**
- **Dart Heap (post-GC):** **95.4 MB** (`154–167 MB` dirty `Untagged` pages across 2 isolates)
- **Graphics / GPU Memory:** **~720–790 MB** (`Owned unmapped (graphics)` + `IOSurface` + `IOAccelerator`)

Inherent Flutter desktop overhead (~100–180 MB vs. ~40–90 MB for native/Qt/wxWidgets) accounts for only **~10–15%** of this footprint. Over **85%** came from four concrete, fixable issues:

1. **Impeller (MetalSDF) + `FLTEnableFlutterGPU: true` on macOS** (+512 MB footprint, +675 MB peak, ~4× idle CPU compared to Skia Metal).
2. **`CachedNetworkImage.imageBuilder` double-decode bug** in `UniversalImage` — silently defeating `memCacheWidth`/`memCacheHeight` and decoding every image/avatar twice (once resized, once at full original resolution).
3. **Unresized animated GIF/WebP stickers & avatars** continuously decoding on CPU (`wuffs_lzw`, `VP8ParseIntraModeRow`) and uploading new Metal textures every frame while idle.
4. **Full SQLite-to-RAM mirror in `AppDatabase`** — hydrating all 7,799+ `LocalChatMessage` records and the entire snapshot into Dart `Map`s at startup.

---

## 2. Benchmark Results

### 2.1 Impeller (MetalSDF) vs. Skia (Metal) on the Same Profile Build

| Metric (T=15–22s idle) | Impeller (MetalSDF, current) | Skia (Metal, `FLTEnableImpeller=false`*) | Delta |
|---|---:|---:|---:|
| **Physical Footprint (`phys_footprint`)** | **1,170–1,182 MB** | **658 MB** | **−512 MB (−44%)** |
| **Peak Physical Footprint** | **1,486 MB** | **811 MB** | **−675 MB (−45%)** |
| **RSS (`ps`)** | 549–571 MB | 394 MB | −155 to −177 MB |
| **Idle CPU (`ps %cpu`)** | **64–135%** | **21.5%** | **~4× lower** |
| `Owned physical footprint (unmapped) (graphics)` | 556–594 MB | 365 MB (+128 MB reclaimable) | −191 to −229 MB |
| `IOSurface` | 131 MB (5–7 surfaces) | 11 MB (7 surfaces) | **−120 MB (−92%)** |
| `IOAccelerator (graphics)` | 45–148 MB (+102 MB reclaimable) | 37 MB | −8 to −111 MB |
| `Malloc Large` | 125–169 MB | 48 MB | **−77 to −121 MB** |
| `Malloc Small` | 76–89 MB | 51 MB | −25 to −38 MB |
| `Untagged` (Dart VM heap + mmap) | 154–167 MB | 127 MB | −27 to −40 MB |

*\*Measured on a temporary copy of `Solian.app` with `FLTEnableImpeller = false` and `FLTEnableFlutterGPU = false` in `Info.plist`, re-signed ad-hoc.*

For reference on the same machine, native macOS `Finder` sat at **~87 MB RSS**.

### 2.2 Time-Series Behavior (Impeller Profile Build)

| Time After Launch | Physical Footprint | Peak | RSS | %CPU | Graphics (`unmapped` + `IOSurface` + `IOAccel`) |
|---:|---:|---:|---:|---:|---:|
| T = 5s | 1,159 MB | 1,207 MB | 517 MB | 63.8% | 793 MB (514 + 131 + 148) |
| T = 12s | 1,075 MB | 1,207 MB | 512 MB | 63.9% | 714 MB (491 + 131 + 92) |
| T = 22s | 1,170 MB | 1,486 MB | 549 MB | 83.6% | 770 MB (594 + 131 + 45) |

### 2.3 Native Heap (`heap -s`) & `vmmap` Observations (Impeller)

- **Native malloc zones:** `191,674` nodes, `139.8 MB` resident/dirty (`DefaultMallocZone` = `138.7 MB`, 23% fragmentation).
- **`Malloc Large (empty)`** reached **95.0 MB** (dirty but freed/fragmented pages not yet returned to OS) alongside `58.1 MB` live `Malloc Large`.
- **Top ObjC/C++ objects in native heap:**
  - `MTLResourceList`: 130 instances (`6.39 MB`, avg 48 KB)
  - `IOGPUMetalPooledResource`: 1,074 instances (`412 KB`)
  - `AGX::G15::FragmentProgramVariant` / `ComputeProgramVariant` / `AGXG15XFamilyRenderPipeline`: ~1.1 MB combined
  - `non-object` C/C++ buffers: `70.1 MB` (including 1×16 MB, 2×8.5 MB, 2×1.6 MB, 3×1 MB allocations)

### 2.4 Idle CPU Hotspots (`sample <pid> 3`)

Top active (non-waiting) frames while the app sat idle on the initial screen:

```text
iokit_user_client_trap (IOKit)                                   62
wuffs_lzw__decoder__transform_io (FlutterMacOS)                  36  <-- Animated GIF decoding
dart::MarkingVisitor::VisitPointers (FlutterMacOS)               26  <-- Continuous Dart GC
skcms_private::baseline::Exec_tf_rgb (FlutterMacOS)              22  <-- Image color conversion
GetCoeffsFast (FlutterMacOS)                                      8  <-- Animated WebP/VP8
skcms_private::baseline::Exec_swap_rb (FlutterMacOS)              8
wuffs_base__pixel_swizzler__xxxx__index__src (FlutterMacOS)       8  <-- GIF pixel swizzling
-[AGXG15XFamilyRenderContext initWithCommandBuffer:...]           7  <-- Metal render pass/frame
VP8ParseIntraModeRow (FlutterMacOS)                               7  <-- Animated WebP/VP8
impeller::PipelineDescriptor::IsEqual (FlutterMacOS)              6  <-- Impeller draw/frame
```

### 2.5 Dart VM Heap & Live Object Breakdown (Post-GC)

Two active isolates in the same isolate group: `main` and `Drift isolate worker`.

- **Post-GC Dart Heap:** `92.5–95.4 MB` used / `99.7–108.3 MB` capacity (`0.34 MB` external).
- **Top Dart classes by shallow size:**
  - `InstructionsSection` (21.4 MB), `Code` (15.1 MB), `CodeSourceMap` (8.1 MB), `Function` (7.2 MB), `Class`/`Field` (6.6 MB) — AOT snapshot & metadata (~58 MB in Profile; smaller in stripped Release).
  - `_OneByteString`: **21.34 MB** (`461,276` instances)
  - `_List`: **19.49 MB** (`147,842` instances)
  - `_Uint32List`: **4.89 MB** (`41,110` instances)
  - `_Map`: **3.45 MB** (`56,532` instances)
  - `_GrowableList`: **2.31 MB** (`75,737` instances)
  - `_TwoByteString`: **2.27 MB** (`27,252` instances)
  - `LocalChatMessage`: **1.45 MB shallow** (`7,799–7,932` instances; much larger retained with nested strings/maps)
- **Flutter UI / Image objects alive at launch:**
  - `ImageCache`: `43.4 MB` / `50.0 MB` max already full (`21` cached, `40` `_liveImages`, `4` pending)
  - `MultiImageStreamCompleter`: `30` live instances
  - `ResizeImage`: `30` live instances
  - `AnimationController`: `192` live instances; `Ticker`: `134` live + `58` `_WidgetTicker`
  - `PictureLayer`: `98` live instances; `LayerHandle`: `2,121` live instances

---

## 3. Why Flutter Uses More Memory Than Native / Qt / wxWidgets

| Layer | Native (AppKit/SwiftUI) / Qt / wxWidgets | Flutter Desktop |
|---|---|---|
| **UI Rendering** | Uses OS compositor/views or lightweight retained C++ widgets; minimal offscreen backing stores | Renders every pixel into GPU textures/swapchains (`IOSurface` + Metal/Skia/Impeller caches) |
| **Runtime / Memory Management** | Deterministic C++/ARC deallocation; no GC headroom | Dart VM + generational GC (typically holds 1.5–2× live heap before collecting) + AOT snapshot |
| **Images** | Decoded on demand or managed by OS (`NSImage`/`CGImage`) with purgeable backing | Decoded to uncompressed 32-bit RGBA GPU textures; animated GIF/WebP frames allocate new textures every tick |
| **Native Plugins** | Linked only as needed | Flutter macOS registers all plugins in `GeneratedPluginRegistrant.swift` at launch; every plugin's `.framework` is mapped immediately |

**Baseline expectations on macOS (Release/Profile AOT):**
- Native AppKit / SwiftUI / Qt / wxWidgets app: **~40–90 MB**
- Minimal / well-tuned Flutter macOS app: **~120–250 MB**
- Unoptimized Flutter macOS app (like Solian today): **600 MB–1.5 GB+**

---

## 4. Root Causes Identified in Solian

### A. Impeller (MetalSDF) + `FLTEnableFlutterGPU` on macOS
- **Where:** `macos/Solian/Info.plist` (`FLTEnableFlutterGPU = true`)
- **What happens:** Forces Impeller (MetalSDF) on macOS. Combined with frequent repaints, Impeller keeps huge Metal resource pools, 131 MB of `IOSurface`s, and fragmented `Malloc Large` regions.
- **Measured win when disabled (`FLTEnableImpeller=false`, `FLTEnableFlutterGPU=false`):** **−512 MB footprint (−44%)**, **−675 MB peak (−45%)**, **−120 MB IOSurface (−92%)**, **~4× lower idle CPU**.
- **Note:** Check whether `liquid_glass_renderer` requires Flutter GPU on desktop (`glassEffects` currently defaults to `false` in `lib/core/config.dart`).

### B. `CachedNetworkImage.imageBuilder` Double-Decode Trap (CRITICAL — Applies to Many Flutter Apps!)
- **Where:** `lib/shared/widgets/content/image.dart` (`UniversalImage`, lines 206–297)
- **What happens:** `UniversalImage` carefully calculates `memCacheWidth` / `memCacheHeight` using coarse pixel buckets and passes them to `CachedNetworkImage`. **However**, it also passes an `imageBuilder: (context, imageProvider) => Image(image: imageProvider, ...)`.
- Inside `cached_network_image` v4.x (`_octoImageBuilder`), `OctoImage` decodes the resized image (`ResizeImage(_image, ...)`), **and then `CachedNetworkImage` passes the raw, unresized `_image` to `imageBuilder`**, discarding `OctoImage`'s resized `child`.
- **Proof from VM Service:** Almost every avatar appeared **twice** in `MultiImageStreamCompleter`:
  - `https://api.solian.app/drive/files/... - Resized(128×null)`
  - `https://api.solian.app/drive/files/...` *(full original resolution!)*
- **Fix:** Inside `imageBuilder`, wrap with `ResizeImage.resizeIfNeeded(memCacheWidth, memCacheHeight, imageProvider)` — **or** avoid `imageBuilder` and use `OctoImage` directly (which hands you the already-resized `Widget child`) or standard `Image(image: ResizeImage.resizeIfNeeded(...))`.
- **Also audit raw call sites:** Direct `CachedNetworkImage` / `Image.network` / `NetworkImage` calls without `memCacheWidth`/`cacheWidth` were found in `activity_presence.dart`, `board.dart`, `publisher_profile.dart`, `profile_timeline.dart`, `post_reaction_sheet.dart`, `post_interactions.dart`, `account_settings.dart`, `share_sheet.dart`, `thoughts.dart`, and `file_detail.dart`.

### C. Animated GIF/WebP Stickers & Avatars Decoding Continuously at Idle
- **Where:** Sticker/avatar rendering (`lib/posts/widgets/compose/post_interactions.dart`, `lib/shared/widgets/content/image.dart`, etc.)
- **What happens:** Live animated GIF/WebP streams (`deepfish+03`, `deepfish+08`, animated avatars) run repeating `_Timer` loops at 5–10+ FPS even when the window is unfocused or the user is idle. Each frame decodes on CPU (`wuffs_lzw`, `VP8ParseIntraModeRow`) and uploads a fresh Metal texture, driving 64–135% CPU and bloating GPU pools.
- **Fix:**
  1. Ensure animated stickers/avatars are actually resized (fixing Root Cause B immediately shrinks every decoded frame).
  2. Wrap the app or feed in `TickerMode(enabled: isWindowFocused)` (Solian already tracks `desktopWindowFocusedProvider`) or pause off-screen animated images when scrolled away / window unfocused.
  3. Consider rendering static first-frame thumbnails for stickers/avatars until hovered or in view.

### D. Full SQLite Database Mirrored in RAM (`AppDatabase._memory`)
- **Where:** `lib/data/database.drift_impl.dart` (lines 37–51)
- **What happens:** `AppDatabase` keeps an in-memory `memory.AppDatabase _memory` and hydrates the entire Drift SQLite snapshot + all message payloads on `_ensureReady()`. Every write also re-encodes the entire in-memory database snapshot.
- **Proof from VM Service:** **7,799–7,932 `LocalChatMessage`** instances + hundreds of thousands of strings/lists/maps resident at launch (**95.4 MB post-GC Dart heap**, **154–167 MB `Untagged`**).
- **Fix:** Query SQLite directly via Drift (`SELECT ... WHERE room_id = ? ORDER BY ... LIMIT ? OFFSET ?`) with a small bounded LRU cache for the active room only, instead of loading all historical messages into RAM.

### E. Secondary Hotspots
1. **Full historical timezone DB at startup:** `lib/core/services/timezone/native.dart` imports `timezone/data/latest_all.dart` (all transitions since 1900 for ~600 zones). Switch to `timezone/data/latest_10y.dart` and/or lazy-initialize on first use.
2. **Kept-alive tab trees:** `lib/misc/tabs_screen.dart` mounts up to 9 screens in `AutoTabsRouter` (`IndexedStack`), retaining all visited widget trees, scroll controllers, Riverpod listeners, and images indefinitely.
3. **Unbounded in-memory caches:**
   - `_stickerParagraphCache` & `_stickerLookupCache` in `lib/shared/widgets/content/markdown.dart`
   - `_processedPostIds` in `lib/posts/pods/realtime_posts.dart`
4. **Leaked second `ProviderContainer`:** `pluginNetworkScope` in `lib/main.dart:310` creates a separate, undisposed `ProviderContainer` with its own `Dio`/`HttpClient` pool.
5. **Heavy native frameworks linked eagerly:** 46 plugins in `macos/Flutter/GeneratedPluginRegistrant.swift` (`WebRTC`, `openmls_frb`, `Mpv`/`Avcodec`/`Harfbuzz`, `Firebase`, `flutter_inappwebview`, etc.) — keep an eye on unused desktop plugins in other apps.
6. **Debug vs. Profile/Release trap:** In `--debug`, `kernel_blob.bin` is **233 MB** and `material_symbols_icons` is **33 MB** (un-tree-shaken). In `--profile`/`--release`, `material_symbols_icons` tree-shakes down to **1.3 MB** and `kernel_blob.bin` disappears. **Never benchmark memory in Debug mode.**

---

## 5. How to Reproduce This Audit on Any Other Flutter macOS App

### Step 1: Always Build `--profile` (or `--release`)
```bash
flutter build macos --profile
```

### Step 2: Launch the Binary Directly to Capture the Dart VM Service URI
```bash
./build/macos/Build/Products/Profile/<AppName>.app/Contents/MacOS/<AppName>
# Note the PID and the printed line:
# flutter: The Dart VM service is listening on http://127.0.0.1:<port>/<token>/
```

### Step 3: Measure Real OS Memory & CPU (Wait ~15s to Settle)
```bash
# Activity Monitor equivalent (most accurate on macOS)
footprint -p <PID>

# Detailed region + malloc zone summary
vmmap --summary <PID>

# Top C/C++/ObjC allocations in native heap
heap -s <PID>

# 3-second CPU stack sample (catches hidden idle animations / decoders!)
sample <PID> 3 -mayDie
```

### Step 4: Inspect Dart Heap & ImageCache via Dart VM Service HTTP API
```bash
URI="http://127.0.0.1:<port>/<token>"
# 1. List isolates
curl -s "$URI/getVM" | python3 -m json.tool
# 2. Check heap usage & external memory
curl -s "$URI/getMemoryUsage?isolateId=<ISOLATE_ID>" | python3 -m json.tool
# 3. Force GC and dump top classes by bytesCurrent
curl -s "$URI/getAllocationProfile?isolateId=<ISOLATE_ID>&gc=true" > alloc.json
```
Inside `alloc.json`, check:
- `ImageCache` (`_currentSizeBytes`, `_liveImages`, `_cache`)
- `MultiImageStreamCompleter` / `MultiFrameImageStreamCompleter` (look for duplicate URLs with & without `- Resized(...)`, and non-null `_timer` with high `_framesEmitted`)
- `AnimationController` / `Ticker` counts
- Large domain model counts (e.g., cached messages/posts/entities)

---

## 6. Reusable Checklist for Your Other Flutter Apps

- [ ] **Never benchmark in Debug mode** — always use `--profile` or `--release`.
- [ ] **Test Skia vs. Impeller on macOS** (`FLTEnableImpeller` / `FLTEnableFlutterGPU` in `Info.plist`) and compare `footprint` (`IOSurface`, `Owned unmapped (graphics)`, `IOAccelerator`, `Malloc Large`).
- [ ] **Never pass raw `imageProvider` from `CachedNetworkImage.imageBuilder` directly to `Image(...)`** without `ResizeImage.resizeIfNeeded(memCacheWidth, memCacheHeight, imageProvider)` — otherwise you decode every image twice and lose `memCacheWidth`!
- [ ] **Cap `PaintingBinding.instance.imageCache`** (`maximumSize` & `maximumSizeBytes`) and audit all `Image.network` / `NetworkImage` / `CachedNetworkImage` calls for `cacheWidth` / `memCacheWidth`.
- [ ] **Check idle CPU with `sample <PID> 3`** — if idle CPU > 2%, look for hidden animated GIF/WebP decoders, `CircularProgressIndicator`, shimmer/skeletonizers, or infinite `AnimationController`s; pause with `TickerMode` when off-screen or unfocused.
- [ ] **Keep databases on disk, not mirrored in Dart `Map`s** — paginate SQLite/Drift queries instead of hydrating all rows into RAM at launch.
- [ ] **Check `timezone` / `i18n` / font assets** — use `timezone/data/latest_10y.dart` (lazy), verify icon font tree-shaking works in Release/Profile, and avoid loading all locales into memory.
- [ ] **Watch `IndexedStack` / `AutoTabsRouter` / `AutomaticKeepAliveClientMixin`** — evict or lazily rebuild heavy tabs instead of keeping 6–10 full screens mounted forever.
- [ ] **Audit static/global `Map`s & `Set`s** — bound all in-memory caches (LRU) and avoid creating extra undisposed `ProviderContainer`s.
- [ ] **Prune unused native desktop plugins** — every plugin in `GeneratedPluginRegistrant.swift` maps its `.framework` into memory at launch.

---

## 7. Before / After Verification (All Optimizations Applied)

After applying all optimizations above (removing `glass_effects` / `liquid_glass_renderer` across Solian and `island_ui_foundation`, fixing `UniversalImage` double-decoding, removing `noCacheOptimization: true` on the 16×16 sticker preview in `lib/chat/widgets/chat_room_widgets.dart`, lazy per-room LRU chat loading, unfocused `TickerMode`, lazy `latest_10y` timezone DB, and bounded caches), we re-benchmarked **both Skia and Impeller** on the optimized macOS `--profile` AOT bundle:

| Metric (macOS Profile AOT, Idle) | Before (Unoptimized Impeller) | Optimized + Skia | **Optimized + Impeller (`FLTEnableFlutterGPU` removed)** | Total Delta |
|---|---:|---:|---:|---:|
| **Physical Footprint (`footprint`)** | **1,182 MB** | 620–625 MB | **241 MB** | **−941 MB (−80%)** |
| **Peak Physical Footprint** | **1,486 MB** | 819 MB | **642 MB** | **−844 MB (−57%)** |
| **RSS (`ps`)** | 571 MB | 389 MB | **302 MB** | **−269 MB (−47%)** |
| **Idle CPU (`ps %cpu`)** | **134.7%** | 1.2% | **0.0%** | **−100%** |
| `Owned unmapped (graphics)` | 594 MB | 274 MB | **48 MB** (+56 MB reclaimable) | **−546 MB (−92%)** |
| `IOSurface` | 131 MB | 44 MB | **7.2 MB** | **−124 MB (−95%)** |
| `IOAccelerator (graphics)` | 148 MB | 24 MB | **6.3 MB** (+29 MB reclaimable) | **−142 MB (−96%)** |
| `Malloc Large` + `Malloc Small` | 258 MB | 107–145 MB | **53 MB** | **−205 MB (−79%)** |
| `Untagged` (Dart VM + mmap) | 167 MB | 112 MB | **111 MB** | **−56 MB (−34%)** |
| **Post-GC Dart Heap Usage** | **95.39 MB** | 55.91 MB | **~56 MB** | **−39.5 MB (−41%)** |
| `LocalChatMessage` in RAM at launch | 7,932 | 0 | **0** | **−100%** |
| `_OneByteString` / `_List` / `_Map` | 21.3 / 19.5 / 3.45 MB | 9.0 / 7.9 / 0.43 MB | **~9.0 / 7.9 / 0.43 MB** | **−58% to −88%** |
| `_Uint32List` (timezone DB) | 4.89 MB | 0.38 MB | **~0.38 MB** | **−92%** |

> **Key Takeaway on Impeller vs. Skia:** Impeller only looked worse *before* fixing the image double-decode bug and unresized 20 FPS animated stickers, because continuous texture churn prevented Impeller from releasing transient Metal pools. Once idle CPU dropped to **0.0%**, Impeller reclaimed its transient GPU buffers down to **48 MB graphics + 7.2 MB IOSurface = 241 MB total** — beating Skia (620 MB) by **380 MB**! Always fix animation/image churn *before* deciding to disable Impeller.

*Note: In `--profile` builds, ~49 MB of the remaining ~56 MB Dart heap is AOT `InstructionsSection`/`Code`/`CodeSourceMap`/`Function` metadata; live Dart app objects are now ~7 MB.*
