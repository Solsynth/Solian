//  L10n.swift
//  Solian Watch App
//
// - Provides `L10n` namespace so SwiftUI views read `L10n.panelChat` etc.
//   instead of scattering `NSLocalizedString` boilerplate.
//

import Foundation

/// Typed wrapper around `NSLocalizedString` for compile-time key safety.
public enum L10n {
    // MARK: - ContentView (Sidebar / Navigation)
    static var panelExplore: String { NSLocalizedString("panel.explore", comment: "Explore panel title") }
    static var panelChat: String { NSLocalizedString("panel.chat", comment: "Chat panel title") }
    static var panelAgent: String { NSLocalizedString("panel.agent", comment: "Agent panel title") }
    static var panelNotifications: String { NSLocalizedString("panel.notifications", comment: "Notifications panel title") }
    static var panelWallet: String { NSLocalizedString("panel.wallet", comment: "Wallet panel title") }
    static var panelAccount: String { NSLocalizedString("panel.account", comment: "Account panel title") }
    static var panelCheckIn: String { NSLocalizedString("panel.checkIn", comment: "Check In panel title") }
    static var panelCountdown: String { NSLocalizedString("panel.countdown", comment: "Countdown panel title") }
    static var panelSelectPanel: String { NSLocalizedString("panel.selectPanel", comment: "Placeholder when no panel selected") }

    // MARK: - SignInView
    static var signInTitle: String { NSLocalizedString("signin.title", comment: "Sign-in navigation title") }
    static var signInWelcomeTitle: String { NSLocalizedString("signin.welcome.title", comment: "Welcome headline") }
    static var signInWelcomeSubtitle: String { NSLocalizedString("signin.welcome.subtitle", comment: "Welcome subtitle") }
    static var signInGetStarted: String { NSLocalizedString("signin.getStarted", comment: "Get started button") }
    static var signInStarting: String { NSLocalizedString("signin.starting", comment: "Starting phase") }
    static var signInSigningIn: String { NSLocalizedString("signin.signingIn", comment: "Signing in phase") }
    static var signInApprovePrompt: String { NSLocalizedString("signin.approvePrompt", comment: "Approve sign-in prompt") }
    static var signInApproveHere: String { NSLocalizedString("signin.approveHere", comment: "Approve on watch button") }
    static var signInQrRow: String { NSLocalizedString("signin.qrRow", comment: "Show approval QR code button") }
    static var signInQrAccessibility: String { NSLocalizedString("signin.qr.accessibility", comment: "Approval QR accessibility label") }
    static var signInQrHint: String { NSLocalizedString("signin.qr.hint", comment: "Instructions under the approval QR code") }
    static var signInQrClose: String { NSLocalizedString("signin.qr.close", comment: "Close approval QR code button") }
    static var signInApproveInBrowser: String { NSLocalizedString("signin.approveInBrowser", comment: "Approve in browser status") }
    static var signInCancel: String { NSLocalizedString("signin.cancel", comment: "Cancel button") }
    static var signInApprovedOnPhone: String { NSLocalizedString("signin.approvedOnPhone", comment: "Approved on phone") }
    static var signInApproveOnPhone: String { NSLocalizedString("signin.approveOnPhone", comment: "Approve on phone") }
    static var signInTimedOut: String { NSLocalizedString("signin.timedOut", comment: "Timed out") }

    /// Accessibility label for the device-flow user code, e.g. "User code SZMD-ZQRF".
    static func signInUserCode(_ code: String) -> String {
        String(format: NSLocalizedString("signin.userCode", comment: "User code accessibility label"), code)
    }

    // MARK: - AppInfoHeaderView
    static var connectionConnected: String { NSLocalizedString("connection.connected", comment: "Connected state") }
    static var connectionConnecting: String { NSLocalizedString("connection.connecting", comment: "Connecting state") }
    static var connectionDisconnected: String { NSLocalizedString("connection.disconnected", comment: "Disconnected state") }
    static var connectionServerDown: String { NSLocalizedString("connection.serverDown", comment: "Server down state") }
    static var connectionDuplicateDevice: String { NSLocalizedString("connection.duplicateDevice", comment: "Duplicate device state") }
    static var connectionError: String { NSLocalizedString("connection.error", comment: "Error state with message") }

    // MARK: - ExploreView
    static var exploreLoading: String { NSLocalizedString("explore.loading", comment: "Loading state") }
    static var exploreCompose: String { NSLocalizedString("explore.compose", comment: "Compose button") }
    static var exploreShuffle: String { NSLocalizedString("explore.shuffle", comment: "Shuffle posts button") }
    static var explorePublishers: String { NSLocalizedString("explore.publishers", comment: "Manage publishers button") }
    static var exploreBrowseCategories: String { NSLocalizedString("explore.browseCategories", comment: "Browse categories button") }
    static var exploreSearch: String { NSLocalizedString("explore.search", comment: "Search posts button") }

    // MARK: - Search
    static var searchPosts: String { NSLocalizedString("search.posts", comment: "Search posts title") }
    static var searchPlaceholder: String { NSLocalizedString("search.placeholder", comment: "Search text field placeholder") }
    static var searchHint: String { NSLocalizedString("search.hint", comment: "Search hint when empty") }

    // MARK: - NotificationView
    static var notificationsTitle: String { NSLocalizedString("notifications.title", comment: "Notifications title") }
    static var notificationsError: String { NSLocalizedString("notifications.error", comment: "Error state") }
    static var notificationsRetry: String { NSLocalizedString("notifications.retry", comment: "Retry button") }
    static var notificationsEmpty: String { NSLocalizedString("notifications.empty", comment: "Empty state") }
    static var notificationsLoadMore: String { NSLocalizedString("notifications.loadMore", comment: "Load more button") }
    static var notificationsDetailTitle: String { NSLocalizedString("notifications.detail.title", comment: "Detail title") }
    static var notificationsUnread: String { NSLocalizedString("notifications.unread", comment: "Unread label") }

    // MARK: - AccountView
    static var accountTitle: String { NSLocalizedString("account.title", comment: "Account title") }
    static var accountFailedToLoad: String { NSLocalizedString("account.failedToLoad", comment: "Failed to load") }
    static var accountStatus: String { NSLocalizedString("account.status", comment: "Status label") }
    static var accountClearStatus: String { NSLocalizedString("account.clearStatus", comment: "Clear status dialog title") }
    static var accountClearStatusMessage: String { NSLocalizedString("account.clearStatus.message", comment: "Clear status message") }
    static var accountClearStatusButton: String { NSLocalizedString("account.clearStatus.button", comment: "Clear status button") }
    static var accountCancel: String { NSLocalizedString("account.cancel", comment: "Cancel button") }
    static var accountNoStatus: String { NSLocalizedString("account.noStatus", comment: "No status") }
    static var accountNoStatusSet: String { NSLocalizedString("account.noStatusSet", comment: "No status set") }
    static var accountInvisible: String { NSLocalizedString("account.invisible", comment: "Invisible status") }
    static var accountDoNotDisturb: String { NSLocalizedString("account.doNotDisturb", comment: "Do not disturb") }
    static var accountClearsAt: String { NSLocalizedString("account.clearsAt", comment: "Clears at time") }
    static var accountLevel: String { NSLocalizedString("account.level", comment: "Level label") }
    static var accountExperience: String { NSLocalizedString("account.experience", comment: "Experience label") }
    static var accountNoBio: String { NSLocalizedString("account.noBio", comment: "No bio") }
    static var accountJoinedAt: String { NSLocalizedString("account.joinedAt", comment: "Joined at") }
    static var accountNoAccountData: String { NSLocalizedString("account.noAccountData", comment: "No account data") }
    static var accountSignOut: String { NSLocalizedString("account.signOut", comment: "Sign out") }
    static var accountSignOutAccessibility: String { NSLocalizedString("account.signOut.accessibility", comment: "Sign out accessibility") }

    // MARK: - AccountSessionsView
    static var accountSessions: String { NSLocalizedString("account.sessions", comment: "Active sessions row label") }
    static var accountSessionsTitle: String { NSLocalizedString("account.sessions.title", comment: "Active sessions navigation title") }
    static var accountSessionsDescription: String { NSLocalizedString("account.sessions.description", comment: "Active sessions description") }
    static var accountSessionsCurrent: String { NSLocalizedString("account.sessions.current", comment: "Current session badge") }
    static var accountSessionsTrusted: String { NSLocalizedString("account.sessions.trusted", comment: "Trusted session accessibility label") }
    static var accountSessionsSignOut: String { NSLocalizedString("account.sessions.signOut", comment: "Sign out selected session") }
    static var accountSessionsRevokeTitle: String { NSLocalizedString("account.sessions.revoke.title", comment: "Revoke confirmation title") }
    static var accountSessionsSignOutOthers: String { NSLocalizedString("account.sessions.signOutOthers", comment: "Sign out all other sessions") }
    static var accountSessionsSignOutOthersMessage: String { NSLocalizedString("account.sessions.signOutOthers.message", comment: "Sign out other sessions confirmation") }
    static var accountSessionsRevoked: String { NSLocalizedString("account.sessions.revoked", comment: "Session revoked confirmation") }
    static var accountSessionsOthersRevoked: String { NSLocalizedString("account.sessions.othersRevoked", comment: "Other sessions revoked confirmation") }
    static var accountSessionsEmpty: String { NSLocalizedString("account.sessions.empty", comment: "No active sessions") }
    static var accountSessionsUnknownDevice: String { NSLocalizedString("account.sessions.unknownDevice", comment: "Unknown device label") }
    static var accountSessionsLastActive: String { NSLocalizedString("account.sessions.lastActive", comment: "Last active time") }
    static var accountSessionsLoadFailed: String { NSLocalizedString("account.sessions.loadFailed", comment: "Failed to load sessions") }
    static var accountSessionsRetry: String { NSLocalizedString("account.sessions.retry", comment: "Retry loading sessions") }

    // MARK: - AccountQrView
    static var accountQr: String { NSLocalizedString("account.qr", comment: "Account QR row label") }
    static var accountQrTitle: String { NSLocalizedString("account.qr.title", comment: "Account QR navigation title") }
    static var accountQrShare: String { NSLocalizedString("account.qr.share", comment: "Share account QR link") }

    // MARK: - WalletView
    static var walletTitle: String { NSLocalizedString("wallet.title", comment: "Wallet navigation title") }
    static var walletEmpty: String { NSLocalizedString("wallet.empty", comment: "No wallet found") }
    static var walletPrimary: String { NSLocalizedString("wallet.primary", comment: "Primary wallet badge") }
    static var walletRecentTransactions: String { NSLocalizedString("wallet.recentTransactions", comment: "Recent transactions header") }
    static var walletAvailable: String { NSLocalizedString("wallet.available", comment: "Available amount label: %@") }
    static var walletUnknown: String { NSLocalizedString("wallet.unknown", comment: "Unknown counterparty") }
    static var walletStatusPending: String { NSLocalizedString("wallet.status.pending", comment: "Pending status") }
    static var walletStatusFrozen: String { NSLocalizedString("wallet.status.frozen", comment: "Frozen status") }
    static var walletStatusRefunded: String { NSLocalizedString("wallet.status.refunded", comment: "Refunded status") }
    static var walletStatusCancelled: String { NSLocalizedString("wallet.status.cancelled", comment: "Cancelled status") }
    static var walletCurrencyGolds: String { NSLocalizedString("wallet.currency.golds", comment: "Gold currency") }
    static var walletCurrencyBits: String { NSLocalizedString("wallet.currency.bits", comment: "Bits currency") }
    static var walletCurrencyCrystals: String { NSLocalizedString("wallet.currency.crystals", comment: "Crystal currency") }
    static var walletCurrencyFlames: String { NSLocalizedString("wallet.currency.flames", comment: "Flame currency") }

    // MARK: - WalletQrView
    static var walletQrTitle: String { NSLocalizedString("wallet.qr.title", comment: "Wallet QR title") }
    static var walletQrPublicIdNotEnabled: String { NSLocalizedString("wallet.qr.publicIdNotEnabled", comment: "Public ID not enabled") }
    static var walletQrPublicIdNotEnabledHint: String { NSLocalizedString("wallet.qr.publicIdNotEnabledHint", comment: "Enable public ID hint") }
    static var walletQrPublicIdLabel: String { NSLocalizedString("wallet.qr.publicIdLabel", comment: "Wallet Public ID label") }
    static var walletQrCopyLink: String { NSLocalizedString("wallet.qr.shareLink", comment: "Share transfer link button") }

    // MARK: - CheckInView
    static var checkInTitle: String { NSLocalizedString("checkin.title", comment: "Check-in title") }
    static var checkInCouldntLoad: String { NSLocalizedString("checkin.couldntLoad", comment: "Couldn't load") }
    static var checkInRetry: String { NSLocalizedString("checkin.retry", comment: "Retry button") }
    static var checkInCheckInToday: String { NSLocalizedString("checkin.checkInToday", comment: "Check in today") }
    static var checkInDescription: String { NSLocalizedString("checkin.description", comment: "Check-in description") }
    static var checkInCheckIn: String { NSLocalizedString("checkin.checkIn", comment: "Check in button") }
    static var checkInCheckedIn: String { NSLocalizedString("checkin.checkedIn", comment: "Checked in date") }
    static var checkInReportPending: String { NSLocalizedString("checkin.reportPending", comment: "Fortune report still generating") }
    static var checkInDone: String { NSLocalizedString("checkin.done", comment: "Done button on full-content sheet") }

    /// The localized rank name for a check-in level, matching the main app's
    /// `checkInResultLevel$level` strings (level 4 = "Best Luck" 大吉, level 0
    /// = "Worst Luck" 大凶). Reads through `OverrideBundle` so the active
    /// language override is applied.
    static func checkInLevelName(_ level: Int) -> String {
        NSLocalizedString("checkin.levelName.\(level)", comment: "Check-in level name")
    }

    // MARK: - CountdownView
    static var countdownTitle: String { NSLocalizedString("countdown.title", comment: "Countdown navigation title") }
    static var countdownCouldntLoad: String { NSLocalizedString("countdown.couldntLoad", comment: "Couldn't load countdowns") }
    static var countdownRetry: String { NSLocalizedString("countdown.retry", comment: "Retry button") }
    static var countdownEmpty: String { NSLocalizedString("countdown.empty", comment: "No upcoming events") }
    static var countdownEmptyHint: String { NSLocalizedString("countdown.emptyHint", comment: "Empty state hint") }
    static var countdownNow: String { NSLocalizedString("countdown.now", comment: "Event is happening now") }

    /// Compact remaining-time formats, mirroring the main app's short countdown
    /// keys (`countdownDaysShort` "{}d", `countdownHoursShort` "{}h", …).
    static func countdownDaysHours(days: Int, hours: Int) -> String {
        String(format: NSLocalizedString("countdown.daysHours", comment: "Days and hours remaining"), days, hours)
    }

    static func countdownHoursMinutes(hours: Int, minutes: Int) -> String {
        String(format: NSLocalizedString("countdown.hoursMinutes", comment: "Hours and minutes remaining"), hours, minutes)
    }

    static func countdownMinutesSeconds(minutes: Int, seconds: Int) -> String {
        String(format: NSLocalizedString("countdown.minutesSeconds", comment: "Minutes and seconds remaining"), minutes, seconds)
    }

    static func countdownSeconds(_ seconds: Int) -> String {
        String(format: NSLocalizedString("countdown.seconds", comment: "Seconds remaining"), seconds)
    }

    // MARK: - ChatView
    static var chatTitle: String { NSLocalizedString("chat.title", comment: "Chat title") }
    static var chatTabAll: String { NSLocalizedString("chat.tab.all", comment: "All tab") }
    static var chatTabDirect: String { NSLocalizedString("chat.tab.direct", comment: "Direct tab") }
    static var chatTabGroup: String { NSLocalizedString("chat.tab.group", comment: "Group tab") }
    static var chatErrorLoading: String { NSLocalizedString("chat.errorLoading", comment: "Error loading chats") }
    static var chatRetry: String { NSLocalizedString("chat.retry", comment: "Retry button") }
    static var chatLoading: String { NSLocalizedString("chat.loading", comment: "Loading chats") }
    static var chatNoChats: String { NSLocalizedString("chat.noChats", comment: "No chats yet") }
    static var chatDirectMessage: String { NSLocalizedString("chat.directMessage", comment: "Direct message") }
    static var chatGroupChat: String { NSLocalizedString("chat.groupChat", comment: "Group chat") }
    static var chatAttachment: String { NSLocalizedString("chat.attachment", comment: "Attachment") }
    static var chatInvites: String { NSLocalizedString("chat.invites", comment: "Invites") }
    static var chatNoInvites: String { NSLocalizedString("chat.noInvites", comment: "No invites") }
    static var chatOwner: String { NSLocalizedString("chat.owner", comment: "Owner role") }
    static var chatModerator: String { NSLocalizedString("chat.moderator", comment: "Moderator role") }
    static var chatMember: String { NSLocalizedString("chat.member", comment: "Member role") }
    static var chatDirect: String { NSLocalizedString("chat.direct", comment: "Direct label") }
    static var chatUnknownChat: String { NSLocalizedString("chat.unknownChat", comment: "Unknown chat") }

    // MARK: - ChatRoomView
    static var chatRoomChat: String { NSLocalizedString("chatRoom.chat", comment: "Chat room title") }
    static var chatRoomError: String { NSLocalizedString("chatRoom.error", comment: "Error state") }
    static var chatRoomRetry: String { NSLocalizedString("chatRoom.retry", comment: "Retry button") }
    static var chatRoomNoMessages: String { NSLocalizedString("chatRoom.noMessages", comment: "No messages yet") }
    static var chatRoomLoadOlder: String { NSLocalizedString("chatRoom.loadOlder", comment: "Load older messages") }
    static var chatRoomRead: String { NSLocalizedString("chatRoom.read", comment: "Read watermark label") }
    static var chatRoomToday: String { NSLocalizedString("chatRoom.today", comment: "Today divider") }
    static var chatRoomYesterday: String { NSLocalizedString("chatRoom.yesterday", comment: "Yesterday divider") }
    static var chatRoomMessages: String { NSLocalizedString("chatRoom.messages", comment: "Messages") }
    static var chatRoomMoreComposeOptions: String { NSLocalizedString("chatRoom.moreComposeOptions", comment: "More compose options") }
    static var chatRoomChooseContentType: String { NSLocalizedString("chatRoom.chooseContentType", comment: "Choose content type") }
    static var chatRoomSend: String { NSLocalizedString("chatRoom.send", comment: "Send") }
    static var chatRoomSendMessage: String { NSLocalizedString("chatRoom.sendMessage", comment: "Send message") }

    // MARK: - MessageBubbleView
    static var chatRoomDeletedMessage: String { NSLocalizedString("chatRoom.deletedMessage", comment: "Deleted message") }
    static var chatRoomSending: String { NSLocalizedString("chatRoom.sending", comment: "Sending") }
    static var chatRoomFailed: String { NSLocalizedString("chatRoom.failed", comment: "Failed") }
    static var chatRoomEdited: String { NSLocalizedString("chatRoom.edited", comment: "Edited") }
    static var chatRoomRepliedTo: String { NSLocalizedString("chatRoom.repliedTo", comment: "Replied to") }
    static var chatRoomForwardedFrom: String { NSLocalizedString("chatRoom.forwardedFrom", comment: "Forwarded from") }
    static var chatRoomRepliedToMessage: String { NSLocalizedString("chatRoom.repliedToMessage", comment: "Replied to message") }
    static var chatRoomForwardedMessage: String { NSLocalizedString("chatRoom.forwardedMessage", comment: "Forwarded message") }
    static var chatRoomMoreAttachments: String { NSLocalizedString("chatRoom.moreAttachments", comment: "More attachments") }

    // MARK: - Message Action Menu
    static var chatRoomReply: String { NSLocalizedString("chatRoom.reply", comment: "Reply") }
    static var chatRoomForward: String { NSLocalizedString("chatRoom.forward", comment: "Forward") }
    static var chatRoomEdit: String { NSLocalizedString("chatRoom.edit", comment: "Edit") }
    static var chatRoomDelete: String { NSLocalizedString("chatRoom.delete", comment: "Delete") }
    static var chatRoomReact: String { NSLocalizedString("chatRoom.react", comment: "React") }
    static var chatRoomPin: String { NSLocalizedString("chatRoom.pin", comment: "Pin") }
    static var chatRoomCopy: String { NSLocalizedString("chatRoom.copy", comment: "Copy") }
    static var chatRoomResend: String { NSLocalizedString("chatRoom.resend", comment: "Resend") }
    static var chatRoomDeleteConfirm: String { NSLocalizedString("chatRoom.deleteConfirm", comment: "Delete this message?") }
    static var chatRoomActions: String { NSLocalizedString("chatRoom.actions", comment: "Actions") }

    // MARK: - VoiceMessageView
    static var voicePlay: String { NSLocalizedString("voice.play", comment: "Play voice message") }
    static var voicePause: String { NSLocalizedString("voice.pause", comment: "Pause voice message") }
    static var voiceLoading: String { NSLocalizedString("voice.loading", comment: "Loading voice message") }

    // MARK: - VoiceRecorderView
    static var voiceRecording: String { NSLocalizedString("voice.recording", comment: "Recording state") }
    static var voiceVoiceMessage: String { NSLocalizedString("voice.voiceMessage", comment: "Voice message") }
    static var voiceStopRecording: String { NSLocalizedString("voice.stopRecording", comment: "Stop recording") }
    static var voiceSendVoice: String { NSLocalizedString("voice.sendVoice", comment: "Send voice message") }
    static var voiceCancelVoice: String { NSLocalizedString("voice.cancelVoice", comment: "Cancel voice message") }
    static var voiceStartRecording: String { NSLocalizedString("voice.startRecording", comment: "Start recording") }
    static var voiceStartRecordingHint: String { NSLocalizedString("voice.startRecording.hint", comment: "Start recording hint") }
    static var voiceAudioUnavailable: String { NSLocalizedString("voice.audioUnavailable", comment: "Audio unavailable") }
    static var voiceEnableMicrophone: String { NSLocalizedString("voice.enableMicrophone", comment: "Enable microphone") }
    static var voiceCouldNotStartRecording: String { NSLocalizedString("voice.couldNotStartRecording", comment: "Could not start recording") }

    // MARK: - ChatComposerActionsView
    static var composerStickers: String { NSLocalizedString("composer.stickers", comment: "Stickers") }
    static var composerVoice: String { NSLocalizedString("composer.voice", comment: "Voice") }
    static var composerPhoto: String { NSLocalizedString("composer.photo", comment: "Photo") }
    static var composerLinkCloud: String { NSLocalizedString("composer.linkCloud", comment: "Link cloud") }

    // MARK: - StickerPickerView
    static var stickersTitle: String { NSLocalizedString("stickers.title", comment: "Stickers title") }
    static var stickersNoPacks: String { NSLocalizedString("stickers.noPacks", comment: "No sticker packs") }
    static var stickersUnavailable: String { NSLocalizedString("stickers.unavailable", comment: "Stickers unavailable") }
    static var stickersNoStickersInPack: String { NSLocalizedString("stickers.noStickersInPack", comment: "No stickers in pack") }
    static var stickersStickerCount: String { NSLocalizedString("stickers.stickerCount", comment: "Sticker count") }

    // MARK: - CloudImageLinkerView
    static var cloudImageTitle: String { NSLocalizedString("cloudImage.title", comment: "Link cloud image") }
    static var cloudImageNoImages: String { NSLocalizedString("cloudImage.noImages", comment: "No cloud images") }
    static var cloudImageCouldNotLoad: String { NSLocalizedString("cloudImage.couldNotLoad", comment: "Could not load") }

    // MARK: - PhotoPickerView
    static var photoPickerSending: String { NSLocalizedString("photoPicker.sending", comment: "Sending photo") }
    static var photoPickerLoading: String { NSLocalizedString("photoPicker.loading", comment: "Loading image") }
    static var photoPickerCouldNotRead: String { NSLocalizedString("photoPicker.couldNotRead", comment: "Could not read") }
    static var photoPickerCouldNotProcess: String { NSLocalizedString("photoPicker.couldNotProcess", comment: "Could not process") }
    static var photoPickerCouldNotSave: String { NSLocalizedString("photoPicker.couldNotSave", comment: "Could not save") }
    static var photoPickerChoosePhoto: String { NSLocalizedString("photoPicker.choosePhoto", comment: "Choose photo") }
    static var photoPickerTryAgain: String { NSLocalizedString("photoPicker.tryAgain", comment: "Try again") }

    // MARK: - PostViews
    static var postUnknown: String { NSLocalizedString("post.unknown", comment: "Unknown") }
    static var postBoostedBy: String { NSLocalizedString("post.boostedBy", comment: "Boosted by") }
    static var postAttachments: String { NSLocalizedString("post.attachments", comment: "Attachments") }
    static var postLink: String { NSLocalizedString("post.link", comment: "Link") }
    static var postTitle: String { NSLocalizedString("post.title", comment: "Post title") }
    static var postInReplyTo: String { NSLocalizedString("post.inReplyTo", comment: "In reply to") }
    static var postForwarded: String { NSLocalizedString("post.forwarded", comment: "Forwarded") }
    static var postReplies: String { NSLocalizedString("post.replies", comment: "Replies") }
    static var postRepliesLoadFromApp: String { NSLocalizedString("post.repliesLoadFromApp", comment: "Replies load from app") }
    static var postLoadMoreReplies: String { NSLocalizedString("post.loadMoreReplies", comment: "Load more replies") }
    static var postLoading: String { NSLocalizedString("post.loading", comment: "Loading") }
    static var postLess: String { NSLocalizedString("post.less", comment: "Less") }
    static var postReply: String { NSLocalizedString("post.reply", comment: "Reply") }
    static var postForward: String { NSLocalizedString("post.forward", comment: "Forward") }
    static var postBoost: String { NSLocalizedString("post.boost", comment: "Boost") }
    static var postBookmark: String { NSLocalizedString("post.bookmark", comment: "Bookmark") }
    static var postRemoveBookmark: String { NSLocalizedString("post.removeBookmark", comment: "Remove bookmark") }
    static var postActions: String { NSLocalizedString("post.actions", comment: "Actions") }
    static var postReact: String { NSLocalizedString("post.react", comment: "React") }
    static var postEdit: String { NSLocalizedString("post.edit", comment: "Edit") }
    static var postDelete: String { NSLocalizedString("post.delete", comment: "Delete") }
    static var postDeleteConfirm: String { NSLocalizedString("post.deleteConfirm", comment: "Delete this post?") }
    static var postActionFailed: String { NSLocalizedString("post.actionFailed", comment: "Action failed") }
    static var postActionOk: String { NSLocalizedString("post.actionOk", comment: "OK") }
    static var postUnknownActivity: String { NSLocalizedString("post.unknownActivity", comment: "Unknown activity") }
    static var linkOpenHere: String { NSLocalizedString("link.openHere", comment: "Open here on the watch") }
    static var linkOpenOnPhone: String { NSLocalizedString("link.openOnPhone", comment: "Open on your iPhone") }
    static var linkSendingToPhone: String { NSLocalizedString("link.sendingToPhone", comment: "Sending to your iPhone") }
    static var linkOpenedOnPhone: String { NSLocalizedString("link.openedOnPhone", comment: "Opened on your iPhone") }
    static var linkPhoneUnreachable: String { NSLocalizedString("link.phoneUnreachable", comment: "iPhone not reachable") }

    // MARK: - ComposePostView
    static var composeNewPost: String { NSLocalizedString("compose.newPost", comment: "New post") }
    static var composeReply: String { NSLocalizedString("compose.reply", comment: "Reply") }
    static var composeForward: String { NSLocalizedString("compose.forward", comment: "Forward") }
    static var composeEdit: String { NSLocalizedString("compose.edit", comment: "Edit post") }
    static var composeReplyingTo: String { NSLocalizedString("compose.repilingTo", comment: "Replying to") }
    static var composeForwarding: String { NSLocalizedString("compose.forwarding", comment: "Forwarding") }
    static var composeContent: String { NSLocalizedString("compose.content", comment: "Content") }
    static var composeContentPlaceholder: String { NSLocalizedString("compose.contentPlaceholder", comment: "Content placeholder") }
    static var composeVisibility: String { NSLocalizedString("compose.visibility", comment: "Visibility") }
    static var composeVisibilityPublic: String { NSLocalizedString("compose.visibility.public", comment: "Public") }
    static var composeVisibilityFriends: String { NSLocalizedString("compose.visibility.friends", comment: "Friends") }
    static var composeVisibilityUnlisted: String { NSLocalizedString("compose.visibility.unlisted", comment: "Unlisted") }
    static var composeVisibilityPrivate: String { NSLocalizedString("compose.visibility.private", comment: "Private") }
    static var composeSelectVisibility: String { NSLocalizedString("compose.selectVisibility", comment: "Select visibility") }
    static var composePublisher: String { NSLocalizedString("compose.publisher", comment: "Publisher") }
    static var composeSelectPublisher: String { NSLocalizedString("compose.selectPublisher", comment: "Select publisher") }
    static var composePublisherDefault: String { NSLocalizedString("compose.publisherDefault", comment: "Account default publisher") }
    static var composeCancel: String { NSLocalizedString("compose.cancel", comment: "Cancel") }
    static var composePosting: String { NSLocalizedString("compose.posting", comment: "Posting") }
    static var composeError: String { NSLocalizedString("compose.error", comment: "Error") }
    static var composeUploading: String { NSLocalizedString("compose.uploading", comment: "Uploading attachment") }
    static var composeAttachments: String { NSLocalizedString("compose.attachments", comment: "Attachments") }
    static var composeAttachmentDefault: String { NSLocalizedString("compose.attachmentDefault", comment: "Default attachment name") }
    static var composeRemoveAttachment: String { NSLocalizedString("compose.removeAttachment", comment: "Remove attachment") }

    // MARK: - Explore feed
    static var activityExplore: String { NSLocalizedString("activity.explore", comment: "Explore") }

    // MARK: - AttachmentView
    static var attachmentFile: String { NSLocalizedString("attachment.file", comment: "File") }
    static var attachmentFailedToLoad: String { NSLocalizedString("attachment.failedToLoad", comment: "Failed to load") }
    static var attachmentTryAgain: String { NSLocalizedString("attachment.tryAgain", comment: "Try again") }
    static var attachmentLoading: String { NSLocalizedString("attachment.loading", comment: "Loading") }

    // MARK: - ImageViewer
    static var imageViewerLoading: String { NSLocalizedString("imageViewer.loading", comment: "Loading") }
    static var imageViewerFailedToLoad: String { NSLocalizedString("imageViewer.failedToLoad", comment: "Failed to load") }
    static var imageViewerTryAgain: String { NSLocalizedString("imageViewer.tryAgain", comment: "Try again") }

    // MARK: - AudioPlayerView
    static var audioPlayerLoading: String { NSLocalizedString("audioPlayer.loading", comment: "Loading audio") }

    // MARK: - ReactionSheetView
    static var reactionReact: String { NSLocalizedString("reaction.react", comment: "React") }
    static var reactionPositive: String { NSLocalizedString("reaction.positive", comment: "Positive") }
    static var reactionNeutral: String { NSLocalizedString("reaction.neutral", comment: "Neutral") }
    static var reactionNegative: String { NSLocalizedString("reaction.negative", comment: "Negative") }
    static var reactionCustom: String { NSLocalizedString("reaction.custom", comment: "Custom reaction") }
    static var reactionAttitude: String { NSLocalizedString("reaction.attitude", comment: "Reaction attitude") }
    static var reactionAdd: String { NSLocalizedString("reaction.add", comment: "Add reaction") }
    static var reactionPickSticker: String { NSLocalizedString("reaction.pickSticker", comment: "Pick a sticker") }
    static var reactionClear: String { NSLocalizedString("reaction.clear", comment: "Clear reaction") }
    static var reactionCustomHint: String { NSLocalizedString("reaction.customHint", comment: "Custom reaction accessibility hint") }

    // MARK: - ExploreExtrasViews
    static var explorePublishersTitle: String { NSLocalizedString("explore.publishers", comment: "Publishers") }
    static var exploreLoadingPublishers: String { NSLocalizedString("explore.loadingPublishers", comment: "Loading publishers") }
    static var exploreCouldntLoadPublishers: String { NSLocalizedString("explore.couldntLoadPublishers", comment: "Couldn't load publishers") }
    static var exploreNotFollowingAnyPublishers: String { NSLocalizedString("explore.notFollowingAnyPublishers", comment: "Not following any publishers") }
    static var exploreUnfollow: String { NSLocalizedString("explore.unfollow", comment: "Unfollow") }
    static var exploreCategories: String { NSLocalizedString("explore.categories", comment: "Categories") }
    static var exploreTags: String { NSLocalizedString("explore.tags", comment: "Tags") }
    static var exploreCategoriesAndTags: String { NSLocalizedString("explore.categoriesAndTags", comment: "Categories & tags") }
    static var exploreCouldntLoadCategories: String { NSLocalizedString("explore.couldntLoadCategories", comment: "Couldn't load categories") }
    static var exploreNothingHereYet: String { NSLocalizedString("explore.nothingHereYet", comment: "Nothing here yet") }
    static var exploreFollow: String { NSLocalizedString("explore.follow", comment: "Follow") }
    static var exploreNoPostsYet: String { NSLocalizedString("explore.noPostsYet", comment: "No posts yet") }
    static var exploreCouldntLoadPosts: String { NSLocalizedString("explore.couldntLoadPosts", comment: "Couldn't load posts") }

    // MARK: - StatusCreationView
    static var statusTitle: String { NSLocalizedString("status.title", comment: "Status") }
    static var statusSetStatus: String { NSLocalizedString("status.setStatus", comment: "Set status") }
    static var statusUpdateStatus: String { NSLocalizedString("status.updateStatus", comment: "Update status") }
    static var statusLabel: String { NSLocalizedString("status.label", comment: "Status label") }
    static var statusSymbol: String { NSLocalizedString("status.symbol", comment: "Status symbol") }
    static var statusMood: String { NSLocalizedString("status.mood", comment: "Mood") }
    static var statusAttitudePositive: String { NSLocalizedString("status.attitude.positive", comment: "Positive attitude") }
    static var statusAttitudeNeutral: String { NSLocalizedString("status.attitude.neutral", comment: "Neutral attitude") }
    static var statusAttitudeNegative: String { NSLocalizedString("status.attitude.negative", comment: "Negative attitude") }
    static var statusVisibility: String { NSLocalizedString("status.visibility", comment: "Visibility") }
    static var statusTypeOnline: String { NSLocalizedString("status.type.online", comment: "Online") }
    static var statusTypeBusy: String { NSLocalizedString("status.type.busy", comment: "Busy") }
    static var statusTypeDoNotDisturb: String { NSLocalizedString("status.type.doNotDisturb", comment: "Do not disturb") }
    static var statusTypeInvisible: String { NSLocalizedString("status.type.invisible", comment: "Invisible") }
    static var statusAutoClearTime: String { NSLocalizedString("status.autoClearTime", comment: "Auto-clear time") }
    static var statusNoAutoClear: String { NSLocalizedString("status.noAutoClear", comment: "No auto-clear") }
    static var statusCancel: String { NSLocalizedString("status.cancel", comment: "Cancel") }
    static var statusSave: String { NSLocalizedString("status.save", comment: "Save") }
    static var statusSaving: String { NSLocalizedString("status.saving", comment: "Saving") }
    static var statusDelete: String { NSLocalizedString("status.delete", comment: "Delete status") }
    static var statusAuthenticationError: String { NSLocalizedString("status.authenticationError", comment: "Authentication error") }

    // MARK: - Fortune Grid
    static var fortuneLove: String { NSLocalizedString("fortune.love", comment: "Love") }
    static var fortuneStudy: String { NSLocalizedString("fortune.study", comment: "Study") }
    static var fortuneWork: String { NSLocalizedString("fortune.work", comment: "Work") }
    static var fortuneHealth: String { NSLocalizedString("fortune.health", comment: "Health") }

    // MARK: - Agent Chat
    static var agentTitle: String { NSLocalizedString("agent.title", comment: "Agent chat title") }
    static var agentPickAgent: String { NSLocalizedString("agent.pickAgent", comment: "Pick agent") }
    static var agentSelectAgent: String { NSLocalizedString("agent.selectAgent", comment: "Select agent") }
    static var agentNewChat: String { NSLocalizedString("agent.newChat", comment: "New chat") }
    static var agentMessagePlaceholder: String { NSLocalizedString("agent.messagePlaceholder", comment: "Message placeholder") }
    static var agentThinking: String { NSLocalizedString("agent.thinking", comment: "Thinking indicator") }
    static var agentThinkingDone: String { NSLocalizedString("agent.thinkingDone", comment: "Thinking done") }
    static var agentError: String { NSLocalizedString("agent.error", comment: "Agent error") }
    static var agentToolRunning: String { NSLocalizedString("agent.toolRunning", comment: "Tool running") }
    static var agentToolDone: String { NSLocalizedString("agent.toolDone", comment: "Tool done") }

    // MARK: - Settings
    static var panelSettings: String { NSLocalizedString("panel.settings", comment: "Settings panel title") }
    static var settingsTitle: String { NSLocalizedString("settings.title", comment: "Settings navigation title") }
    static var settingsBackgroundImage: String { NSLocalizedString("settings.backgroundImage", comment: "Background image section") }
    static var settingsBackgroundNone: String { NSLocalizedString("settings.backgroundNone", comment: "No background set") }
    static var settingsBackgroundChoose: String { NSLocalizedString("settings.backgroundChoose", comment: "Choose background photo") }
    static var settingsBackgroundClear: String { NSLocalizedString("settings.backgroundClear", comment: "Clear background") }
    static var settingsClient: String { NSLocalizedString("settings.client", comment: "Client settings section") }
    static var settingsHapticFeedback: String { NSLocalizedString("settings.hapticFeedback", comment: "Haptic feedback toggle") }
    static var settingsShowTimestamps: String { NSLocalizedString("settings.showTimestamps", comment: "Show timestamps toggle") }
    static var settingsAutoRefresh: String { NSLocalizedString("settings.autoRefresh", comment: "Auto refresh toggle") }
    static var settingsAbout: String { NSLocalizedString("settings.about", comment: "About section") }
    static var settingsWatchApp: String { NSLocalizedString("settings.watchApp", comment: "Watch app label") }
    static var settingsVersion: String { NSLocalizedString("settings.version", comment: "Version label") }
    static var settingsBuild: String { NSLocalizedString("settings.build", comment: "Build label") }
    static var settingsServer: String { NSLocalizedString("settings.server", comment: "Server label") }
    static var settingsBundleId: String { NSLocalizedString("settings.bundleId", comment: "Bundle ID label") }
    static var settingsLanguage: String { NSLocalizedString("settings.language", comment: "Language section") }
    static var settingsLanguageSystem: String { NSLocalizedString("settings.language.system", comment: "System default language") }
    static var settingsAccentColor: String { NSLocalizedString("settings.accentColor", comment: "Accent color section") }
    static var settingsLocalData: String { NSLocalizedString("settings.localData", comment: "Local data section") }
    static var settingsClearLocalData: String { NSLocalizedString("settings.clearLocalData", comment: "Clear local data row") }
    static var settingsClearLocalDataButton: String { NSLocalizedString("settings.clearLocalData.button", comment: "Clear local data confirmation button") }
    static var settingsClearLocalDataMessage: String { NSLocalizedString("settings.clearLocalData.message", comment: "Clear local data explanation") }
    static var settingsClearLocalDataDone: String { NSLocalizedString("settings.clearLocalData.done", comment: "Clear local data confirmation") }
}
