import 'package:material_ui/material_ui.dart';
import 'package:island/core/theme.dart';
import 'package:island/shared/widgets/pill_surface.dart';

/// Vertical gutter below the floating tab bar.
///
/// Same value as the header pills' side gutter, so the two bars read as one
/// family: the capsule is inset from the viewport on all three free sides
/// rather than welded to the bottom edge.
const double kBottomNavGutter = SolSpace.md;

/// Height the tab bar's scaffold slot occupies beyond its own controls.
///
/// A `Scaffold(extendBody: true)` hands the slot's full height to the page as
/// `MediaQuery.padding.bottom`, so a page that has to clear the bar — and any
/// test standing in for the shell — should size the bar as
/// `kBottomNavHeight + kBottomNavPillInset + safeArea`.
///
/// Only the bottom gutter counts: the slot ends at the capsule's top edge, so
/// pages clear the bar itself rather than an empty band above it (matching
/// SolWatt's `MobileBottomNavBar.bottomClearance`).
const double kBottomNavPillInset = kBottomNavGutter;

/// Bottom bar floated as a capsule over the page, matching the header pills.
///
/// [PillSurface] always fully surfaced: unlike a header, which fades in only
/// once content has slid under it, a persistent control has to stay legible
/// over whatever the page paints beneath it.
///
/// The home-indicator inset is spent *outside* the capsule — the bar's own
/// `SafeArea` is muted and the inset folded into the pill's bottom margin —
/// so the capsule floats clear of the system chrome instead of growing a
/// slab of dead surface below its controls.
class PillBottomNav extends StatelessWidget {
  final Widget child;

  const PillBottomNav({super.key, required this.child});

  @override
  Widget build(BuildContext context) {
    // `viewPadding` rather than `padding`: the slot must reserve the device
    // inset even when an ancestor has already folded a bar height into it.
    final safeArea = MediaQuery.viewPaddingOf(context).bottom;
    return PillSurface(
      t: 1,
      margin: EdgeInsets.fromLTRB(
        kPillSideGutter,
        0,
        kPillSideGutter,
        kBottomNavGutter + safeArea,
      ),
      radius: SolRadius.pillRadius,
      // Wider than a header's inset: the bar's end destinations need room to
      // breathe inside the capsule's end caps.
      contentPadding: const EdgeInsets.symmetric(horizontal: SolSpace.lg),
      child: MediaQuery.removePadding(
        context: context,
        removeBottom: true,
        child: child,
      ),
    );
  }
}

/// One destination in a [PillNavigationBar].
///
/// The selected destination is painted by the bar rather than by the icon, so
/// [iconBuilder] only has to draw the glyph and its badges.
class PillNavigationDestination {
  final String label;
  final Widget Function(bool selected) iconBuilder;

  const PillNavigationDestination({
    required this.label,
    required this.iconBuilder,
  });
}

/// Icon-only destinations for [PillBottomNav].
///
/// The selected destination paints a full-height stadium that fills almost
/// the whole slot, so the selection reads as a pill of its own rather than a
/// small dot behind the icon.
class PillNavigationBar extends StatelessWidget {
  final int selectedIndex;
  final ValueChanged<int> onDestinationSelected;
  final List<PillNavigationDestination> destinations;
  final double height;

  const PillNavigationBar({
    super.key,
    required this.selectedIndex,
    required this.onDestinationSelected,
    required this.destinations,
    this.height = 56.0,
  });

  @override
  Widget build(BuildContext context) {
    return SizedBox(
      height: height,
      child: Row(
        children: [
          for (var index = 0; index < destinations.length; index++)
            Expanded(
              child: _PillNavDestination(
                destination: destinations[index],
                selected: index == selectedIndex,
                onTap: () => onDestinationSelected(index),
              ),
            ),
        ],
      ),
    );
  }
}

class _PillNavDestination extends StatelessWidget {
  final PillNavigationDestination destination;
  final bool selected;
  final VoidCallback onTap;

  const _PillNavDestination({
    required this.destination,
    required this.selected,
    required this.onTap,
  });

  @override
  Widget build(BuildContext context) {
    final scheme = Theme.of(context).colorScheme;

    return Semantics(
      button: true,
      selected: selected,
      label: destination.label,
      child: Padding(
        padding: const EdgeInsets.symmetric(horizontal: 2, vertical: 3),
        child: AnimatedContainer(
          duration: const Duration(milliseconds: 180),
          curve: Curves.easeOutCubic,
          decoration: BoxDecoration(
            color: selected ? scheme.secondaryContainer : Colors.transparent,
            borderRadius: SolRadius.pillRadius,
          ),
          child: Material(
            type: MaterialType.transparency,
            child: InkWell(
              borderRadius: SolRadius.pillRadius,
              onTap: onTap,
              child: Center(
                child: IconTheme.merge(
                  data: IconThemeData(
                    size: 22,
                    fill: selected ? 1 : 0,
                    color: selected
                        ? scheme.onSecondaryContainer
                        : scheme.onSurfaceVariant,
                  ),
                  child: destination.iconBuilder(selected),
                ),
              ),
            ),
          ),
        ),
      ),
    );
  }
}
