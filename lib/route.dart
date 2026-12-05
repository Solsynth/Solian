import 'dart:io' show Platform;
import 'package:auto_route/auto_route.dart';
import 'package:flutter/foundation.dart' show kIsWeb;
import 'package:flutter/widgets.dart';
import 'package:hooks_riverpod/hooks_riverpod.dart';
import 'package:island/route.gr.dart';

Widget _callScreenTransition(
  BuildContext context,
  Animation<double> animation,
  Animation<double> secondaryAnimation,
  Widget child,
) {
  final curved = CurvedAnimation(
    parent: animation,
    curve: Curves.easeOutCubic,
    reverseCurve: Curves.easeInCubic,
  );
  return FadeTransition(
    opacity: curved,
    child: SlideTransition(
      position: Tween<Offset>(
        begin: const Offset(0, 0.08),
        end: Offset.zero,
      ).animate(curved),
      child: ScaleTransition(
        scale: Tween<double>(begin: 0.96, end: 1.0).animate(curved),
        alignment: Alignment.bottomCenter,
        child: child,
      ),
    ),
  );
}

bool get supportsAnalytics =>
    kIsWeb || Platform.isAndroid || Platform.isIOS || Platform.isMacOS;

// Provider for the router
final routerProvider = Provider((ref) {
  return AppRouter();
});

@AutoRouterConfig()
class AppRouter extends RootStackRouter {
  @override
  RouteType get defaultRouteType => (!kIsWeb && Platform.isIOS)
      ? RouteType.cupertino()
      : RouteType.material();

  @override
  List<AutoRoute> get routes => [
    // Standalone routes (outside of tabs)
    AutoRoute(page: ArticleComposeRoute.page, path: '/articles/compose'),
    AutoRoute(page: ArticleEditRoute.page, path: '/articles/:id/edit'),
    AutoRoute(page: BlogComposeRoute.page, path: '/blogs/compose'),
    AutoRoute(page: BlogEditRoute.page, path: '/blogs/:id/edit'),
    AutoRoute(page: PostComposeRoute.page, path: '/compose'),

    // Auth routes
    AutoRoute(page: LoginRoute.page, path: '/auth/login'),
    AutoRoute(page: CreateAccountRoute.page, path: '/auth/create-account'),
    AutoRoute(page: AuthorizeRoute.page, path: '/auth/authorize'),

    // Other standalone routes
    CustomRoute(
      page: CallRoute.page,
      path: '/call',
      transitionsBuilder: _callScreenTransition,
      duration: const Duration(milliseconds: 280),
      reverseDuration: const Duration(milliseconds: 240),
    ),
    AutoRoute(page: SettingsRoute.page, path: '/settings'),
    AutoRoute(page: PluginManagerRoute.page, path: '/plugins'),
    AutoRoute(page: PluginEditorRoute.page, path: '/plugins/editor'),
    AutoRoute(page: AiConsoleRoute.page, path: '/thoughts/console'),
    AutoRoute(
      page: ChatRoomStorageRoute.page,
      path: '/settings/chat-room-storage',
    ),
    AutoRoute(page: CfIpSpeedTestRoute.page, path: '/cf-ip-speed-test'),
    AutoRoute(page: FileDetailRoute.page, path: '/files/:id'),
    AutoRoute(page: PostShuffleRoute.page, path: '/posts/shuffle'),
    AutoRoute(page: PostCategoriesListRoute.page, path: '/posts/categories'),
    AutoRoute(
      page: PostCategoryDetailRoute.page,
      path: '/posts/categories/:slug',
    ),
    AutoRoute(page: PostDetailRoute.page, path: '/posts/:id'),
    AutoRoute(page: DraftBoxRoute.page, path: '/drafts'),
    AutoRoute(page: BookmarksRoute.page, path: '/bookmarks'),
    AutoRoute(page: PublisherProfileRoute.page, path: '/publishers/:name'),
    AutoRoute(
      page: FediverseActorProfileRoute.page,
      path: '/fediverse/actors/:id',
    ),
    AutoRoute(page: AccountProfileRoute.page, path: '/accounts/:name'),
    AutoRoute(page: EventHubRoute.page, path: '/calendar/:name'),
    AutoRoute(
      page: CalendarEventDetailRoute.page,
      path: '/calendar/:name/events/:id',
    ),

    AutoRoute(page: RealmDetailRoute.page, path: '/realms/:slug'),
    AutoRoute(page: SurveySubmitRoute.page, path: '/surveys/:id'),
    AutoRoute(
      page: TransactionDetailRoute.page,
      path: '/wallet/transactions/:id',
    ),
    AutoRoute(page: WalletOrderDetailRoute.page, path: '/orders/:id'),

    // Main tabs shell route
    AutoRoute(
      page: TabsRoute.page,
      path: '/',
      initial: true,
      children: [
        // Dashboard tab
        AutoRoute(
          page: DashboardRoute.page,
          path: '',
          initial: true,
          maintainState: false,
        ),

        // Explore tab
        AutoRoute(
          page: ExploreRoute.page,
          path: 'explore',
          maintainState: false,
        ),

        // Universal search tab
        AutoRoute(
          page: UniversalSearchRoute.page,
          path: 'search',
          maintainState: false,
        ),

        // Chat tab with nested routes - ChatScreen handles the layout internally
        AutoRoute(
          page: ChatRoute.page,
          path: 'chat',
          maintainState: false,
          children: [
            // Default child route -> Chat list
            AutoRoute(page: ChatListRoute.page, path: '', initial: true),
            // Chat room
            AutoRoute(page: ChatRoomRoute.page, path: ':id'),
            // Chat room detail
            AutoRoute(page: ChatDetailRoute.page, path: ':id/detail'),
            // Search inside a chat room
            AutoRoute(page: SearchMessagesRoute.page, path: ':id/search'),
          ],
        ),

        // Realms tab
        AutoRoute(
          page: RealmListRoute.page,
          path: 'realms',
          maintainState: false,
        ),

        // Account tab with nested shell
        AutoRoute(
          page: AccountRoute.page,
          path: 'account',
          maintainState: false,
          children: [
            // Default child route -> Account list
            AutoRoute(page: AccountListRoute.page, path: '', initial: true),
            AutoRoute(page: StickerMarketplaceRoute.page, path: 'stickers'),
            AutoRoute(
              page: StickerMarketplacePackDetailRoute.page,
              path: 'stickers/:id',
            ),

            AutoRoute(page: RelationshipRoute.page, path: 'relationships'),
            AutoRoute(page: AccountUpdateProfileRoute.page, path: 'me/update'),
            AutoRoute(page: AccountActivationRoute.page, path: 'me/activation'),
            AutoRoute(page: AccountBoardEditRoute.page, path: 'me/board'),
            AutoRoute(page: LevelingRoute.page, path: 'me/leveling'),
            AutoRoute(page: StoreRoute.page, path: 'me/store'),
            AutoRoute(page: AccountSettingsRoute.page, path: 'me/settings'),
            // About lives inside the account tab so it opens in the tab's
            // nested router (and in its wide split pane) instead of replacing
            // the whole shell.
            AutoRoute(page: AboutRoute.page, path: 'about'),
            AutoRoute(page: PulsarManageRoute.page, path: 'me/pulsar'),
            AutoRoute(page: AccountQrRoute.page, path: 'me/qr'),
            AutoRoute(page: ProgressRoute.page, path: 'me/progress'),
            AutoRoute(page: ActionLogsRoute.page, path: 'me/action-logs'),
            AutoRoute(
              page: PhysicalPassportRoute.page,
              path: 'me/physical-passports',
            ),
            AutoRoute(page: PunishmentsRoute.page, path: 'me/punishments'),
            AutoRoute(page: AffiliationRoute.page, path: 'me/affiliations'),
            AutoRoute(
              page: AffiliationDetailRoute.page,
              path: 'me/affiliations/:id',
            ),
          ],
        ),

        // Creator hub tab with nested routes
        AutoRoute(
          page: CreatorHubRoute.page,
          path: 'creators',
          maintainState: false,
          children: [
            // Default child route -> Creator hub list
            AutoRoute(page: CreatorHubListRoute.page, path: '', initial: true),
            AutoRoute(page: CreatorPostListRoute.page, path: ':pubName/posts'),
            AutoRoute(
              page: CreatorPostCollectionsRoute.page,
              path: ':pubName/collections',
            ),
            AutoRoute(
              page: CreatorSurveyListRoute.page,
              path: ':pubName/surveys',
            ),
            AutoRoute(
              page: CreatorStickerListRoute.page,
              path: ':pubName/stickers',
            ),
            AutoRoute(
              page: CreatorStickerPackDetailRoute.page,
              path: ':pubName/stickers/:packId',
            ),
            AutoRoute(
              page: CreatorDomainManageRoute.page,
              path: ':pubName/domains',
            ),
            AutoRoute(page: CreatorTagManageRoute.page, path: ':pubName/tags'),
          ],
        ),

        // Wallet tab
        AutoRoute(page: WalletRoute.page, path: 'wallet', maintainState: false),

        // Thoughts tab: conversations with personality agents
        AutoRoute(
          page: ThoughtsRoute.page,
          path: 'thoughts',
          maintainState: false,
        ),
      ],
    ),

    // 404 catch-all (must be last)
    AutoRoute(page: NotFoundRoute.page, path: '*', fullscreenDialog: true),
  ];
}
