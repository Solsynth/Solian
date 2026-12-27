import 'package:flutter_test/flutter_test.dart';
import 'package:island/payments/payment_overlay.dart';
import 'package:island/wallets/invoice.dart';
import 'package:island/wallets/wallet_display.dart';
import 'package:solar_network_sdk/solar_network_sdk.dart';

void main() {
  group('isOpaqueWalletIdentifier', () {
    test('detects UUIDs, hex hashes, and long alphanumeric tokens', () {
      expect(
        isOpaqueWalletIdentifier('550e8400-e29b-41d4-a716-446655440000'),
        isTrue,
      );
      expect(isOpaqueWalletIdentifier('a1b2c3d4e5f67890abcd'), isTrue);
      expect(isOpaqueWalletIdentifier('ord_9f8e7d6c5b4a3210'), isTrue);
      expect(isOpaqueWalletIdentifier(''), isTrue);
    });

    test('allows readable identifiers', () {
      expect(isOpaqueWalletIdentifier('quota_pack_1'), isFalse);
      expect(isOpaqueWalletIdentifier('persona-usage-01'), isFalse);
      expect(isOpaqueWalletIdentifier('nameChangeCard'), isFalse);
    });
  });

  group('humanizeWalletIdentifier', () {
    test(
      'formats snake_case, kebab-case, camelCase, and dotted namespaces',
      () {
        expect(
          humanizeWalletIdentifier('dev.solsynth.solian.name_change_card'),
          'Name Change Card',
        );
        expect(
          humanizeWalletIdentifier('persona-usage-01'),
          'Persona Usage 01',
        );
        expect(humanizeWalletIdentifier('quotaPack'), 'Quota Pack');
      },
    );

    test('suppresses opaque UUIDs and developer.app:<uuid>', () {
      expect(
        humanizeWalletIdentifier(
          'developer.app:550e8400-e29b-41d4-a716-446655440000',
        ),
        isNull,
      );
      expect(
        humanizeWalletIdentifier('550e8400-e29b-41d4-a716-446655440000'),
        isNull,
      );
    });

    test('maps internal identifiers to localized key', () {
      expect(humanizeWalletIdentifier('internal'), 'walletInternalService');
      expect(
        humanizeWalletIdentifier('dev.solsynth.solian'),
        'walletInternalService',
      );
    });
  });

  group('describeWalletOrder', () {
    SnWalletOrder makeOrder({
      String appIdentifier = 'internal',
      String? remarks,
      Map<String, dynamic> meta = const {},
    }) {
      final now = DateTime.utc(2026, 12, 27, 10, 0);
      return SnWalletOrder(
        id: '550e8400-e29b-41d4-a716-446655440000',
        status: 1,
        currency: 'points',
        remarks: remarks,
        appIdentifier: appIdentifier,
        meta: meta,
        amount: 100,
        expiredAt: null,
        payerWalletId: 'wallet-1',
        payeeWalletId: 'wallet-2',
        transactionId: 'tx-1',
        issuerAppId: null,
        createdAt: now,
        updatedAt: now,
        deletedAt: null,
      );
    }

    test('prefers humanized product identifier with app name as merchant', () {
      final order = makeOrder(
        appIdentifier: 'custom.app',
        meta: {'product_identifier': 'dev.solsynth.solian.quota_pack_1'},
      );
      const app = PaymentOverlayOrderApp(
        id: 'app-1',
        slug: 'solian',
        name: 'Solian Store',
        description: null,
        picture: null,
        background: null,
      );

      final desc = describeWalletOrder(order, app: app);
      expect(desc.title, 'Quota Pack 1');
      expect(desc.merchant, 'Solian Store');
    });

    test('falls back to remarks when product identifier is absent', () {
      final order = makeOrder(remarks: 'Registration Invitation');
      final desc = describeWalletOrder(order);
      expect(desc.title, 'Registration Invitation');
      expect(desc.merchant, 'walletInternalService');
    });
  });

  group('invoice display helpers', () {
    test(
      'uses description first, then humanized reference, never opaque UUID',
      () {
        final described = WalletInvoice.fromJson({
          'id': '550e8400-e29b-41d4-a716-446655440000',
          'reference': 'inv_9f8e7d6c5b4a3210',
          'status': 'open',
          'currency': 'golds',
          'amount': 2.5,
          'description': 'Monthly AI Usage',
        });
        expect(formatInvoiceDisplayTitle(described), 'Monthly AI Usage');

        final opaqueOnly = WalletInvoice.fromJson({
          'id': '550e8400-e29b-41d4-a716-446655440000',
          'reference': '550e8400-e29b-41d4-a716-446655440000',
          'status': 'open',
          'currency': 'golds',
          'amount': 2.5,
          'app_identifier':
              'developer.app:550e8400-e29b-41d4-a716-446655440000',
        });
        expect(formatInvoiceDisplayTitle(opaqueOnly), 'walletInvoice');
        expect(formatInvoiceIssuer(opaqueOnly), isNull);
      },
    );

    test('translates payment errors to user-friendly strings', () {
      expect(
        formatInvoicePaymentError('insufficient_funds'),
        'walletInvoiceInsufficientFunds',
      );
      expect(formatInvoicePaymentError('card_declined'), 'Card Declined');
      expect(formatInvoicePaymentError(''), isNull);
    });
  });
}
