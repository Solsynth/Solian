import 'package:flutter_timezone/flutter_timezone.dart';
import 'package:timezone/standalone.dart' as tz;
import 'package:timezone/data/latest_10y.dart' as tzdb;

bool _tzInitialized = false;

void _ensureTzInitialized() {
  if (_tzInitialized) return;
  tzdb.initializeTimeZones();
  _tzInitialized = true;
}

Future<void> initializeTzdb() async {
  // Deferred until first timezone lookup so startup doesn't hydrate the full
  // timezone database into the Dart heap unless needed.
}

(Duration offset, DateTime now) getTzInfo(String name) {
  _ensureTzInitialized();
  final location = tz.getLocation(name);
  final now = tz.TZDateTime.now(location);
  final offset = now.timeZoneOffset;
  return (offset, now);
}

Future<String> getMachineTz() async {
  return (await FlutterTimezone.getLocalTimezone()).identifier;
}

List<String> getAvailableTz() {
  _ensureTzInitialized();
  return tz.timeZoneDatabase.locations.keys.toList();
}
