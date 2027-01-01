package app

import "solian/internal/network"

// Compile-time proof that the production source satisfies every optional
// source interface the pages type-assert on. A drifted Client method
// signature would otherwise degrade to a silent "no source" page at runtime.
var (
	_ PostSource     = (*network.Client)(nil)
	_ TimelineSource = (*network.Client)(nil)
	_ FeaturedSource = (*network.Client)(nil)
	// FriendsSource is intentionally absent: *network.Client serves friend
	// overview through DashboardSource (ListFriendsOverview); FriendEntry is
	// the app-level shape only stubs implement.
	_                    PostDetailSource              = (*network.Client)(nil)
	_                    TaxonomySource                = (*network.Client)(nil)
	_                    PublisherSource               = (*network.Client)(nil)
	_                    WalletSource                  = (*network.Client)(nil)
	_                    AccountSource                 = (*network.Client)(nil)
	_                    CurrentAccountSource          = (*network.Client)(nil)
	_                    AuthSource                    = (*network.Client)(nil)
	_SessionRevokeSource                               = (*network.Client)(nil)
	_                    AccountStatusMutationSource   = (*network.Client)(nil)
	_                    ChatSource                    = (*network.Client)(nil)
	_                    RichChatSource                = (*network.Client)(nil)
	_                    ComposeSource                 = (*network.Client)(nil)
	_                    AccountCreationSource         = (*network.Client)(nil)
	_                    DashboardSource               = (*network.Client)(nil)
	_                    ChatSummarySource             = (*network.Client)(nil)
	_                    ChatUnreadCountSource         = (*network.Client)(nil)
	_                    NotificationSource            = (*network.Client)(nil)
	_                    NotificationUnreadCountSource = (*network.Client)(nil)
	_                    EmbedSource                   = (*network.Client)(nil)
	_                    ReactionSource                = (*network.Client)(nil)
	_                    PostActionSource              = (*network.Client)(nil)
	_                    RealmSource                   = (*network.Client)(nil)
	_                    RealmDetailSource             = (*network.Client)(nil)
	_                    UploadSource                  = (*network.Client)(nil)
	_                    ProgressionSource             = (*network.Client)(nil)
	_                    LevelingSource                = (*network.Client)(nil)
	_                    RelationshipSource            = (*network.Client)(nil)
	_                    BookmarksSource               = (*network.Client)(nil)
	_                    DraftsSource                  = (*network.Client)(nil)
	_                    EditPostSource                = (*network.Client)(nil)
	_                    PublisherPostDeleteSource     = (*network.Client)(nil)
	_                    AccountActivitySource         = (*network.Client)(nil)
	_                    AffiliationSource             = (*network.Client)(nil)
	_                    PaymentSource                 = (*network.Client)(nil)
	_                    ProfileSource                 = (*network.Client)(nil)
	_                    AccountBoardSource            = (*network.Client)(nil)
	_                    StoreSource                   = (*network.Client)(nil)
	_                    ChatDetailSource              = (*network.Client)(nil)
	_                    NotificationPrefsSource       = (*network.Client)(nil)
	_                    RealmManageSource             = (*network.Client)(nil)
	_                    PublishingSource              = (*network.Client)(nil)
	_                    PublisherPostDetailSource     = (*network.Client)(nil)
	_                    OrderDetailSource             = (*network.Client)(nil)
)

// isStubSource reports whether src is a non-client source (test stub), which
// the authenticated pages treat as signed in so their UI can be exercised
// without a session token.
func isStubSource(src any) bool {
	_, isClient := src.(*network.Client)
	return !isClient
}
