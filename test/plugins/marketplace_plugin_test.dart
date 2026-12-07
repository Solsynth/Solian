import 'dart:convert';

import 'package:flutter_test/flutter_test.dart';
import 'package:island/plugins/models/marketplace_plugin.dart';

const String _sample = '''
{
  "product": {
    "id": "4edb95d5-4948-4c8c-b343-c1760f49a961",
    "slug": "keipush",
    "name": "KeiPush",
    "description": "快速注册KeiPush推送服务",
    "kind": "plugin",
    "parent_id": "9a7f1b90-56a9-4b59-9f3a-0f7f7a7a7a7a",
    "parent": {"id": "9a7f1b90-56a9-4b59-9f3a-0f7f7a7a7a7a", "slug": "solian", "name": "Solian"},
    "tags": ["push"],
    "plugin_id": "com.kaisar.keipush",
    "manifest": {
      "id": "com.kaisar.keipush",
      "name": "KeiPush",
      "version": "1.2",
      "author": "CNlongY",
      "description": "快速注册KeiPush推送服务",
      "entry": "main.js",
      "permissions": ["solarNetworkApi", "networkInternet", "notify"],
      "background": false,
      "icon": "",
      "homepage": "https://keipush.example",
      "entry_url": null
    },
    "icon": {
      "id": "d41d8cd98f00b204e9800998ecf8427e",
      "name": "icon.png",
      "mime_type": "image/png",
      "url": "https://cdn.example/icon.png"
    },
    "approval_status": "approved"
  },
  "publisher": {
    "id": "e9eef3aa-6c60-4b52-b808-08178ef0c963",
    "name": "CNlongY",
    "nick": "龙渊不吃鱼",
    "bio": "一切奇迹的起点",
    "picture": {
      "id": "25a3248b43d3412783ca5fdf640ecc36",
      "name": "1757213622575.gif",
      "mime_type": "image/gif",
      "url": "https://cdn.example/avatar.gif"
    }
  },
  "latest": {
    "id": "b7b1a4f2-2a3b-4c5d-8e9f-0a1b2c3d4e5f",
    "product_id": "4edb95d5-4948-4c8c-b343-c1760f49a961",
    "version": "1.2",
    "title": "KeiPush 1.2",
    "release_notes": "Fixes",
    "status": "published",
    "published_at": "2026-01-01T00:00:00Z",
    "download_count": 42,
    "artifacts": [
      {
        "id": "6c1f0f60-6b57-4f39-9c1d-3b1c5a7e9d20",
        "platform": "universal",
        "architecture": "any",
        "file_name": "keipush.zip",
        "mime_type": "application/zip",
        "download_url": "https://dx.solsynth.dev/api/artifacts/6c1f0f60/download",
        "download_count": 42,
        "sha256": "55de75427d56482b6620aaa03c2f76a4d4273c94eb0793bfc5b625343deac96c",
        "size": 1982,
        "expired": false
      }
    ]
  }
}
''';

Map<String, dynamic> _parse() => jsonDecode(_sample) as Map<String, dynamic>;

void main() {
  group('MarketplacePlugin from marketplace listing', () {
    test('parses product, publisher and latest release', () {
      final plugin = MarketplacePlugin.fromMarketplaceItem(_parse());

      expect(plugin.id, '4edb95d5-4948-4c8c-b343-c1760f49a961');
      expect(plugin.slug, 'keipush');
      expect(plugin.pluginId, 'com.kaisar.keipush');
      expect(plugin.name, 'KeiPush');
      expect(plugin.version, '1.2');
      expect(plugin.author, 'CNlongY');
      expect(plugin.description, '快速注册KeiPush推送服务');
      expect(plugin.homepage, 'https://keipush.example');
      expect(plugin.downloadCount, 42);
      expect(plugin.permissions, [
        'solarNetworkApi',
        'networkInternet',
        'notify',
      ]);
      expect(plugin.background, isFalse);
      expect(plugin.entry, 'main.js');

      // Package comes from the universal artifact.
      expect(plugin.hasInstallablePackage, isTrue);
      expect(
        plugin.packageUrl,
        'https://dx.solsynth.dev/api/artifacts/6c1f0f60/download',
      );
      expect(
        plugin.packageSha256,
        '55de75427d56482b6620aaa03c2f76a4d4273c94eb0793bfc5b625343deac96c',
      );
      expect(plugin.packageSize, 1982);

      expect(plugin.icon?.id, 'd41d8cd98f00b204e9800998ecf8427e');
      expect(plugin.icon?.mimeType, 'image/png');

      final publisher = plugin.publisher;
      expect(publisher, isNotNull);
      expect(publisher!.nick, '龙渊不吃鱼');
      expect(publisher.name, 'CNlongY');
      expect(publisher.picture?.id, '25a3248b43d3412783ca5fdf640ecc36');
      expect(publisher.verification, isNull);

      // Avatar surface for the UI.
      expect(plugin.developerPicture?.id, '25a3248b43d3412783ca5fdf640ecc36');
      expect(plugin.displayAuthor, 'CNlongY');
      expect(plugin.displayPublisher, '龙渊不吃鱼');

      // AccountName view synthesizes from publisher when account is absent.
      final account = plugin.developerAccount;
      expect(account, isNotNull);
      expect(account!.nick, '龙渊不吃鱼');
      expect(account.name, 'CNlongY');
      expect(account.id, 'e9eef3aa-6c60-4b52-b808-08178ef0c963');
      expect(account.profile.picture?.id, '25a3248b43d3412783ca5fdf640ecc36');
      expect(account.profile.verification, isNull);
    });

    test('passes verification mark through to the account view', () {
      final json = _parse();
      final publisher = json['publisher'] as Map<String, dynamic>;
      publisher['verification'] = {
        'type': 1,
        'title': 'Official developer',
        'description': 'Verified publisher',
        'verified_by': 'Solarian',
      };

      final plugin = MarketplacePlugin.fromMarketplaceItem(json);
      expect(plugin.publisher!.verification?.type, 1);
      expect(
        plugin.developerAccount!.profile.verification?.title,
        'Official developer',
      );
    });

    test('prefers the universal artifact over other artifacts', () {
      final json = _parse();
      final latest = json['latest'] as Map<String, dynamic>;
      latest['artifacts'] = [
        {
          'platform': 'linux',
          'architecture': 'amd64',
          'download_url': 'https://cdn.example/linux.zip',
          'sha256': 'linux-hash',
          'size': 10,
        },
        {
          'platform': 'universal',
          'architecture': 'any',
          'download_url': 'https://cdn.example/universal.zip',
          'sha256': 'universal-hash',
          'size': 20,
        },
      ];

      final plugin = MarketplacePlugin.fromMarketplaceItem(json);
      expect(plugin.packageUrl, 'https://cdn.example/universal.zip');
      expect(plugin.packageSha256, 'universal-hash');
      expect(plugin.packageSize, 20);
    });

    test('falls back to the first artifact when none is universal', () {
      final json = _parse();
      final latest = json['latest'] as Map<String, dynamic>;
      latest['artifacts'] = [
        {
          'platform': 'web',
          'architecture': 'any',
          'download_url': 'https://cdn.example/web.zip',
          'sha256': '',
          'size': 30,
        },
      ];

      final plugin = MarketplacePlugin.fromMarketplaceItem(json);
      expect(plugin.packageUrl, 'https://cdn.example/web.zip');
      // Blank checksums are treated as absent so verification is skipped.
      expect(plugin.packageSha256, isNull);
      expect(plugin.packageSize, 30);
    });

    test('stays null-safe when publisher and release are absent', () {
      final json = _parse()
        ..remove('publisher')
        ..remove('latest')
        ..remove('product');
      json['product'] = {
        'id': 'p1',
        'slug': 'legacy',
        'name': 'Legacy',
        'manifest': {'id': 'com.example.legacy', 'author': 'Legacy Author'},
      };

      final plugin = MarketplacePlugin.fromMarketplaceItem(json);
      expect(plugin.id, 'p1');
      expect(plugin.version, '1.0.0');
      expect(plugin.downloadCount, isNull);
      expect(plugin.packageUrl, isNull);
      expect(plugin.hasInstallablePackage, isFalse);
      expect(plugin.publisher, isNull);
      expect(plugin.developerAccount, isNull);
      expect(plugin.developerPicture, isNull);
      expect(plugin.displayAuthor, 'Legacy Author');
    });
  });
}
