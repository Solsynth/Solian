import 'dart:io';

import 'package:solar_network_foundation/src/security/certificate_pinning.dart';

/// Generates the Dart pin files used by the app and by solsynth_express.
///
/// Run from the repository root:
///   dart run tool/generate_ssl_pins.dart
///
/// Use `--host`, `--output` and `--symbol` to pin another host. Add a
/// pre-generated backup key with `--pin host=sha256/<base64>` (repeatable).
Future<void> main(List<String> arguments) async {
  final options = _Options.parse(arguments);
  if (options.help) {
    stdout.writeln(_usage);
    return;
  }

  var failed = false;
  for (final target in options.targets) {
    try {
      final certificate = await _fetchCertificate(
        target.host,
        port: options.port,
        timeout: options.timeout,
        insecure: options.insecure,
      );
      final pins = <String>[certificateSpkiPin(certificate.der)];
      for (final extra
          in options.extraPins[target.host.toLowerCase()] ?? const <String>[]) {
        if (!pins.contains(extra)) pins.add(extra);
      }
      final content = _renderFile(
        target,
        pins,
        certificate,
        port: options.port,
      );
      final file = File(target.output);
      await file.parent.create(recursive: true);
      await file.writeAsString(content);
      stdout.writeln(
        'Wrote ${target.output}: ${target.host} -> ${pins.join(', ')}',
      );
    } catch (error) {
      failed = true;
      stderr.writeln('Failed for ${target.host}: $error');
    }
  }
  if (failed) exitCode = 1;
}

const String _usage = '''
Usage: dart run tool/generate_ssl_pins.dart [options]

Generates certificate SPKI pin files for the configured hosts.

Options:
  --host <host>       Probe this host instead of both default targets.
  --output <path>     Output file (requires --host).
  --symbol <name>     Dart const map name (requires --host and --output).
  --pin <[host=]pin>  Additional backup pin, e.g.
                      --pin api.solian.app=sha256/<base64> (repeatable).
  --port <port>       TLS port to probe (default: 443).
  --timeout <seconds> Connection timeout in seconds (default: 10).
  --insecure          Accept an invalid certificate while probing.
  --help              Show this help.
''';

const List<_PinTarget> _defaultTargets = [
  _PinTarget(
    host: 'api.solian.app',
    output: 'lib/core/network/api_certificate_pins.g.dart',
    symbol: 'apiCertificatePins',
    description: 'the Solar Network API host',
  ),
  _PinTarget(
    host: 'dx.solian.app',
    output:
        'socommon/packages/solsynth_express/lib/src/api/distribution_certificate_pins.g.dart',
    symbol: 'distributionCertificatePins',
    description: 'the Solsynth Express distribution host',
  ),
];

class _PinTarget {
  final String host;
  final String output;
  final String symbol;
  final String description;

  const _PinTarget({
    required this.host,
    required this.output,
    required this.symbol,
    required this.description,
  });
}

class _Options {
  final bool help;
  final bool insecure;
  final int port;
  final Duration timeout;
  final List<_PinTarget> targets;
  final Map<String, List<String>> extraPins;

  const _Options({
    required this.help,
    required this.insecure,
    required this.port,
    required this.timeout,
    required this.targets,
    required this.extraPins,
  });

  static _Options parse(List<String> arguments) {
    String? host;
    String? output;
    String? symbol;
    var help = false;
    var insecure = false;
    var port = 443;
    var timeoutSeconds = 10;
    final rawPins = <String>[];

    for (var i = 0; i < arguments.length; i++) {
      final argument = arguments[i];
      String next(String flag) {
        i++;
        if (i >= arguments.length) {
          throw FormatException('Missing value for $flag');
        }
        return arguments[i];
      }

      switch (argument) {
        case '--help':
        case '-h':
          help = true;
        case '--insecure':
          insecure = true;
        case '--host':
          host = next(argument);
        case '--output':
          output = next(argument);
        case '--symbol':
          symbol = next(argument);
        case '--port':
          port = int.parse(next(argument));
        case '--timeout':
          timeoutSeconds = int.parse(next(argument));
        case '--pin':
          rawPins.add(next(argument));
        default:
          throw FormatException('Unknown argument: $argument');
      }
    }

    if (port <= 0 || port > 65535) {
      throw const FormatException('--port must be between 1 and 65535.');
    }
    if (timeoutSeconds <= 0) {
      throw const FormatException('--timeout must be positive.');
    }

    final List<_PinTarget> targets;
    if (host == null) {
      if (output != null || symbol != null) {
        throw const FormatException('--output and --symbol require --host.');
      }
      targets = _defaultTargets;
    } else {
      final preset = _defaultTargets
          .where((target) => target.host.toLowerCase() == host!.toLowerCase())
          .firstOrNull;
      if ((output == null) != (symbol == null)) {
        throw const FormatException(
          '--output and --symbol must be provided together.',
        );
      }
      if (preset == null && (output == null || symbol == null)) {
        throw const FormatException(
          'A custom --host requires both --output and --symbol.',
        );
      }
      targets = [
        _PinTarget(
          host: host,
          output: output ?? preset!.output,
          symbol: symbol ?? preset!.symbol,
          description: preset?.description ?? host,
        ),
      ];
    }

    final extraPins = <String, List<String>>{};
    for (final raw in rawPins) {
      final split = raw.indexOf('=');
      final pin = split == -1 ? raw : raw.substring(split + 1);
      final pinHost = split == -1
          ? (targets.length == 1 ? targets.single.host : null)
          : raw.substring(0, split);
      if (pinHost == null || pinHost.isEmpty) {
        throw const FormatException(
          'A backup pin needs a host when multiple hosts are generated: '
          '--pin host=sha256/<base64>.',
        );
      }
      if (!pin.startsWith('sha256/') || pin.length <= 'sha256/'.length) {
        throw FormatException('Pin must use the sha256/<base64> format: $pin');
      }
      extraPins.putIfAbsent(pinHost.toLowerCase(), () => []).add(pin);
    }

    return _Options(
      help: help,
      insecure: insecure,
      port: port,
      timeout: Duration(seconds: timeoutSeconds),
      targets: targets,
      extraPins: extraPins,
    );
  }
}

Future<X509Certificate> _fetchCertificate(
  String host, {
  required int port,
  required Duration timeout,
  required bool insecure,
}) async {
  final socket = await SecureSocket.connect(
    host,
    port,
    timeout: timeout,
    onBadCertificate: insecure ? (_) => true : null,
  );
  try {
    final certificate = socket.peerCertificate;
    if (certificate == null) {
      throw StateError('The server did not present a certificate.');
    }
    return certificate;
  } finally {
    socket.destroy();
  }
}

String _renderFile(
  _PinTarget target,
  List<String> pins,
  X509Certificate certificate, {
  required int port,
}) {
  String comment(String value) => value.replaceAll(RegExp(r'\s+'), ' ').trim();

  final buffer = StringBuffer()
    ..writeln('// GENERATED CODE - DO NOT EDIT MANUALLY.')
    ..writeln('//')
    ..writeln('// Regenerate with:')
    ..writeln('//   dart run tool/generate_ssl_pins.dart')
    ..writeln('//')
    ..writeln(
      '// Pins are sha256/<base64> digests of the certificate '
      'SubjectPublicKeyInfo',
    )
    ..writeln(
      '// (SPKI), not the whole certificate: renewing with the same key keeps '
      'the pin.',
    )
    ..writeln(
      '// Pass --pin ${target.host}=sha256/<base64> to keep a pre-generated '
      'backup key.',
    )
    ..writeln('//')
    ..writeln('// Source: ${target.host}:$port')
    ..writeln('// Subject: ${comment(certificate.subject)}')
    ..writeln('// Issuer: ${comment(certificate.issuer)}')
    ..writeln(
      '// Valid: ${certificate.startValidity.toUtc().toIso8601String()} to '
      '${certificate.endValidity.toUtc().toIso8601String()}',
    )
    ..writeln()
    ..writeln('/// Pinned certificate public keys for ${target.description}.')
    ..writeln('const Map<String, List<String>> ${target.symbol} = {')
    ..writeln("  '${target.host}': [");
  for (final pin in pins) {
    buffer.writeln("    '$pin',");
  }
  buffer
    ..writeln('  ],')
    ..writeln('};');
  return buffer.toString();
}
