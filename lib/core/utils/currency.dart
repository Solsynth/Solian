import 'package:easy_localization/easy_localization.dart';
import 'package:island/core/utils/text.dart';

/// Short localized currency name (e.g. "Golds", "Bits"), falling back to the
/// raw currency code when no translation exists.
String walletCurrencyShort(String currency) {
  if (currency.isEmpty) return currency;
  final key = 'walletCurrencyShort${currency.capitalizeEachWord()}';
  final localized = key.tr();
  return localized == key ? currency : localized;
}
