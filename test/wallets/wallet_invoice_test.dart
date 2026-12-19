import 'package:flutter_test/flutter_test.dart';
import 'package:island/wallets/invoice.dart';

void main() {
  group('WalletInvoice.fromJson', () {
    test('parses string and numeric amounts, items, and status flags', () {
      final pastDue = DateTime.now()
          .toUtc()
          .subtract(const Duration(hours: 2))
          .toIso8601String();
      final invoice = WalletInvoice.fromJson({
        'id': 'inv-1',
        'reference': 'persona-usage-01',
        'status': 'open',
        'currency': 'golds',
        'amount': '1.250',
        'description': 'Persona usage',
        'items': [
          {'description': 'generation (openai/gpt-4o)', 'amount': '1.000'},
          {'description': 'embedding', 'amount': 0.25},
        ],
        'app_id': 'app-1',
        'app_identifier': 'developer.app:app-1',
        'payer_wallet_id': 'w-payer',
        'payee_wallet_id': 'w-payee',
        'transaction_id': null,
        'auto_charge': true,
        'due_at': pastDue,
        'created_at': '2026-12-19T00:00:00Z',
        'updated_at': '2026-12-19T00:00:00Z',
        'payment_error': 'insufficient_funds',
      });

      expect(invoice.id, 'inv-1');
      expect(invoice.reference, 'persona-usage-01');
      expect(invoice.isOpen, isTrue);
      expect(invoice.isOverdue, isTrue);
      expect(invoice.amount, 1.25);
      expect(invoice.displayTitle, 'Persona usage');
      expect(invoice.autoCharge, isTrue);
      expect(invoice.paymentError, 'insufficient_funds');
      expect(invoice.items, hasLength(2));
      expect(invoice.items.first.description, 'generation (openai/gpt-4o)');
      expect(invoice.items.first.amount, 1.0);
      expect(invoice.items.last.amount, 0.25);
    });

    test('paid invoice is never overdue and falls back to reference title', () {
      final pastDue = DateTime.now()
          .toUtc()
          .subtract(const Duration(days: 1))
          .toIso8601String();
      final invoice = WalletInvoice.fromJson({
        'id': 'inv-2',
        'reference': 'ref-42',
        'status': 'paid',
        'currency': 'points',
        'amount': 50,
        'description': '',
        'due_at': pastDue,
        'transaction_id': 'tx-99',
      });

      expect(invoice.isOpen, isFalse);
      expect(invoice.isOverdue, isFalse);
      expect(invoice.displayTitle, 'ref-42');
      expect(invoice.transactionId, 'tx-99');
    });
  });
}
