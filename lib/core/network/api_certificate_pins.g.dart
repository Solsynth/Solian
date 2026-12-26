// GENERATED CODE - DO NOT EDIT MANUALLY.
//
// Regenerate with:
//   dart run tool/generate_ssl_pins.dart
//
// Pins are sha256/<base64> digests of the certificate SubjectPublicKeyInfo
// (SPKI), not the whole certificate: renewing with the same key keeps the pin.
// Pass --pin api.solian.app=sha256/<base64> to keep a pre-generated backup key.
//
// Source: api.solian.app:443
// Subject: /CN=api.solian.app
// Issuer: /C=US/O=Let's Encrypt/CN=YE1
// Valid: 2026-11-15T23:52:04.000Z to 2027-02-13T23:52:03.000Z

/// Pinned certificate public keys for the Solar Network API host.
const Map<String, List<String>> apiCertificatePins = {
  'api.solian.app': ['sha256/GuHZq7RvcLsTbNXVS0g/SO6+w5p3ZVDXG91/bfmklY4='],
};
