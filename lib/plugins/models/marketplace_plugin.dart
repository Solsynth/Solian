import 'package:solar_network_sdk/solar_network_sdk.dart';

/// A plugin listing from the DistributionCenter marketplace
/// (`GET /api/marketplace/apps?kind=plugin&parent=…`).
///
/// Each listing item is `{product, publisher, latest}` (snake_case). The
/// parsed fields are kept lightweight and local — the marketplace publisher
/// record is narrower than a full [SnPublisher], which only fills the
/// attribution getters. Host-only — not part of the plugin foundation.
class MarketplacePlugin {
  const MarketplacePlugin({
    required this.id,
    required this.slug,
    required this.pluginId,
    required this.name,
    required this.version,
    this.author,
    this.description,
    this.homepage,
    this.packageUrl,
    this.packageSha256,
    this.packageSize,
    this.downloadCount,
    this.icon,
    this.publisher,
    this.permissions = const [],
    this.background = false,
    this.entry = 'main.js',
  });

  /// Marketplace product id (used for `GET /api/products/{id}`).
  final String id;
  final String slug;

  /// Reverse-domain plugin id from the package manifest (`plugin_id`).
  final String pluginId;
  final String name;
  final String version;

  /// Manifest author string (plain-text attribution fallback).
  final String? author;
  final String? description;
  final String? homepage;

  /// Public URL of the installable ZIP package (artifact `download_url`).
  final String? packageUrl;

  /// Lowercase SHA-256 of the exact ZIP bytes (empty / absent → skipped).
  final String? packageSha256;
  final int? packageSize;

  /// Total installs reported by the marketplace (`latest.download_count`).
  final int? downloadCount;

  final SnCloudFileReference? icon;

  /// Marketplace publisher record (`{id, name, nick, bio, picture}`).
  final SnPublisher? publisher;

  /// Permission keys from the manifest (e.g. `notify`, `commandsRegister`).
  final List<String> permissions;
  final bool background;
  final String entry;

  bool get hasInstallablePackage =>
      packageUrl != null && packageUrl!.trim().isNotEmpty;

  bool get hasPublisher => publisher != null;

  /// Publisher avatar file for UI rendering.
  SnCloudFileReference? get developerPicture =>
      publisher?.picture ?? publisher?.account?.profile.picture;

  /// Developer as an [SnAccount] for [AccountName] rendering: prefers the
  /// hydrated `publisher.account`; otherwise synthesizes a minimal account
  /// from the publisher record so the nick, avatar and verification mark
  /// still render.
  SnAccount? get developerAccount {
    final pub = publisher;
    if (pub == null) return null;
    final account = pub.account;
    if (account != null) return account;

    final id = pub.accountId ?? pub.id;
    final now = DateTime.now();
    return SnAccount(
      id: id,
      name: pub.name,
      nick: pub.nick,
      language: '',
      isSuperuser: false,
      automatedId: null,
      profile: SnAccountProfile(
        id: id,
        bio: pub.bio,
        experience: 0,
        level: 0,
        levelingProgress: 0,
        picture: pub.picture,
        background: pub.background,
        verification: pub.verification,
        createdAt: pub.createdAt ?? now,
        updatedAt: pub.updatedAt ?? now,
        deletedAt: pub.deletedAt,
      ),
      perkSubscription: null,
      activatedAt: null,
      createdAt: pub.createdAt ?? now,
      updatedAt: pub.updatedAt ?? now,
      deletedAt: pub.deletedAt,
    );
  }

  /// Author shown in plain-text fallback contexts — prefers the manifest
  /// author field, then the publisher record.
  String get displayAuthor {
    final a = author?.trim();
    if (a != null && a.isNotEmpty) return a;
    final pub = publisher;
    if (pub != null) {
      final nick = pub.nick.trim();
      if (nick.isNotEmpty) return nick;
      final name = pub.name.trim();
      if (name.isNotEmpty) return name;
    }
    return '';
  }

  /// Publisher display name when hydrated (secondary / optional).
  String get displayPublisher {
    final pub = publisher;
    if (pub == null) return '';
    final nick = pub.nick.trim();
    if (nick.isNotEmpty) return nick;
    return pub.name.trim();
  }

  /// Builds from a marketplace listing item (`{product, publisher, latest}`).
  factory MarketplacePlugin.fromMarketplaceItem(Map<String, dynamic> item) {
    final product = _asStringKeyMap(item['product']) ?? const {};
    final publisherMap = _asStringKeyMap(item['publisher']);
    final latest = _asStringKeyMap(item['latest']);
    final manifest = _asStringKeyMap(product['manifest']);

    // Prefer the universal plugin package artifact, else the first listed.
    Map<String, dynamic>? artifact;
    final rawArtifacts = latest?['artifacts'];
    if (rawArtifacts is List) {
      for (final raw in rawArtifacts) {
        final map = _asStringKeyMap(raw);
        if (map == null) continue;
        artifact ??= map;
        if ((map['platform'] ?? '').toString() == 'universal') {
          artifact = map;
          break;
        }
      }
    }

    SnCloudFileReference? icon;
    final iconRaw = product['icon'];
    if (iconRaw is Map<String, dynamic>) {
      try {
        icon = SnCloudFileReference.fromJson(iconRaw);
      } catch (_) {
        icon = null;
      }
    } else if (iconRaw is Map) {
      try {
        icon = SnCloudFileReference.fromJson(
          Map<String, dynamic>.from(iconRaw),
        );
      } catch (_) {
        icon = null;
      }
    }

    SnPublisher? publisher;
    if (publisherMap != null && publisherMap.isNotEmpty) {
      try {
        publisher = SnPublisher.fromJson(publisherMap);
      } catch (_) {
        publisher = null;
      }
    }

    final permissions = <String>[];
    final permsRaw = manifest?['permissions'];
    if (permsRaw is List) {
      for (final perm in permsRaw) {
        if (perm == null) continue;
        // Permission entries may be plain keys or objects with a name.
        final key = perm is Map
            ? (perm['name'] ?? perm['key'] ?? '').toString()
            : perm.toString();
        if (key.isNotEmpty) permissions.add(key);
      }
    }

    return MarketplacePlugin(
      id: (product['id'] ?? '').toString(),
      slug: (product['slug'] ?? '').toString(),
      pluginId: (product['plugin_id'] ?? manifest?['id'] ?? '').toString(),
      name: (product['name'] ?? manifest?['name'] ?? '').toString(),
      version: (manifest?['version'] ?? latest?['version'] ?? '1.0.0')
          .toString(),
      author: _nonEmptyString(manifest?['author']),
      description: _nonEmptyString(product['description']),
      homepage: _nonEmptyString(manifest?['homepage']),
      packageUrl: _nonEmptyString(artifact?['download_url']),
      packageSha256: _nonEmptyString(artifact?['sha256'] ?? artifact?['hash']),
      packageSize: (artifact?['size'] as num?)?.toInt(),
      downloadCount: (latest?['download_count'] as num?)?.toInt(),
      icon: icon,
      publisher: publisher,
      permissions: permissions,
      background: manifest?['background'] as bool? ?? false,
      entry: (manifest?['entry'] ?? 'main.js').toString(),
    );
  }

  static Map<String, dynamic>? _asStringKeyMap(dynamic raw) {
    if (raw is Map<String, dynamic>) return raw;
    if (raw is Map) return Map<String, dynamic>.from(raw);
    return null;
  }

  static String? _nonEmptyString(dynamic raw) {
    final value = raw?.toString();
    if (value == null || value.trim().isEmpty) return null;
    return value;
  }
}
