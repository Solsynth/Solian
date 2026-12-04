import 'dart:async';
import 'dart:convert';
import 'dart:typed_data';

import 'package:dio/dio.dart';
import 'package:island/thoughts/plugins/local_tool.dart';

// ---------------------------------------------------------------------------
// Local web fetch (the `SnLocalTool` contract lives in local_tool.dart)
// ---------------------------------------------------------------------------

/// The client-executed web fetch tool, named `web_fetch` like the server's
/// counterpart it can stand in for.
///
/// [http] must be a bare client: a page fetched here carries no account token.
SnLocalTool buildLocalWebFetchTool(Dio http) => SnLocalTool(
  name: 'web_fetch',
  description:
      "Fetch one URL from the user's own connection and return its readable "
      'content: HTML becomes markdown with headings, lists and links kept, '
      'JSON is pretty-printed, plain text is returned as-is. Reports the HTTP '
      'status and the final URL after redirects.',
  parameters: const <String, dynamic>{
    'type': 'object',
    'properties': <String, dynamic>{
      'url': <String, dynamic>{
        'type': 'string',
        'description': 'Absolute http(s) URL to fetch.',
      },
      'format': <String, dynamic>{
        'type': 'string',
        'enum': <String>['markdown', 'text', 'html'],
        'description':
            'markdown (default) for readable text, text for raw body '
            'characters, html for the raw source.',
      },
      'max_chars': <String, dynamic>{
        'type': 'integer',
        'minimum': 500,
        'maximum': 200000,
        'description': 'Output character cap (500-200000, default 20000).',
      },
    },
    'required': <String>['url'],
  },
  execute: (arguments) => _webFetch(http, arguments),
);

// ---------------------------------------------------------------------------
// Shared HTTP plumbing
// ---------------------------------------------------------------------------

/// A real browser user agent: DuckDuckGo and Mojeek answer unknown or absent
/// agents with a challenge page even when the IP is fine.
const _browserUserAgent =
    'Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 '
    '(KHTML, like Gecko) Chrome/141.0.0.0 Safari/537.36';

const _fetchTimeout = Duration(seconds: 20);
const _maxBodyBytes = 3 * 1024 * 1024;
const _defaultMaxChars = 20000;
const _minMaxChars = 500;
const _maxMaxChars = 200000;

/// One fetched body, already decoded and capped.
class _LocalHttpResponse {
  const _LocalHttpResponse({
    required this.status,
    required this.statusText,
    required this.url,
    required this.contentType,
    required this.text,
    required this.truncated,
  });

  final int status;
  final String statusText;
  final String url;
  final String contentType;
  final String text;

  /// True when the body hit [_maxBodyBytes] and the rest was discarded.
  final bool truncated;
}

/// A failed local request, reported as text rather than as an exception: an
/// unreachable host is an answer about the URL, not a defect of the tool.
class _LocalHttpFailure implements Exception {
  const _LocalHttpFailure(this.message, {this.timedOut = false});

  final String message;
  final bool timedOut;

  @override
  String toString() => message;
}

/// One bounded request, never throwing a [DioException].
///
/// The body is streamed and cut off at [_maxBodyBytes] so a huge or endless
/// response cannot exhaust memory. The injected client is bare: only the
/// per-request headers below (and no `Authorization`) reach the network.
Future<_LocalHttpResponse> _request(
  Dio http,
  String url, {
  required Duration timeout,
  String method = 'GET',
  Object? body,
  Map<String, String> headers = const {},
}) async {
  final cancelToken = CancelToken();
  final timeoutMessage = 'Timed out after ${timeout.inMilliseconds} ms';
  try {
    final pending = http.request<ResponseBody>(
      url,
      data: body,
      cancelToken: cancelToken,
      options: Options(
        method: method,
        responseType: ResponseType.stream,
        followRedirects: true,
        validateStatus: (_) => true,
        receiveTimeout: timeout,
        sendTimeout: timeout,
        headers: <String, String>{
          'User-Agent': _browserUserAgent,
          'Accept-Language': 'en-US,en;q=0.9',
          ...headers,
        },
      ),
    );
    final response = await _withTimeout(
      pending,
      timeout,
      () => cancelToken.cancel(timeoutMessage),
      timeoutMessage,
    );

    final stream = response.data?.stream;
    final bytes = BytesBuilder(copy: false);
    var size = 0;
    var truncated = false;
    if (stream != null) {
      await for (final chunk in stream) {
        if (chunk.isEmpty) continue;
        size += chunk.length;
        if (size > _maxBodyBytes) {
          bytes.add(chunk.sublist(0, chunk.length - (size - _maxBodyBytes)));
          truncated = true;
          break;
        }
        bytes.add(chunk);
      }
    }

    return _LocalHttpResponse(
      status: response.statusCode ?? 0,
      statusText: response.statusMessage ?? '',
      url: response.realUri.toString(),
      contentType: response.headers.value(Headers.contentTypeHeader) ?? '',
      text: utf8.decode(bytes.takeBytes(), allowMalformed: true),
      truncated: truncated,
    );
  } on _LocalHttpFailure {
    rethrow;
  } on DioException catch (error) {
    if (_isTimeout(error)) {
      throw _LocalHttpFailure(timeoutMessage, timedOut: true);
    }
    throw _LocalHttpFailure(_dioFailureMessage(error));
  } on Exception catch (error) {
    throw _LocalHttpFailure(error.toString());
  }
}

/// Awaits [future] but gives up after [timeout]; a late result is swallowed so
/// a slow adapter cannot surface an unhandled error once the deadline passed.
Future<T> _withTimeout<T>(
  Future<T> future,
  Duration timeout,
  void Function() onTimeout,
  String timeoutMessage,
) async {
  final completer = Completer<T>();
  final timer = Timer(timeout, () {
    onTimeout();
    if (!completer.isCompleted) {
      completer.completeError(
        _LocalHttpFailure(timeoutMessage, timedOut: true),
      );
    }
  });
  unawaited(
    future.then(
      (value) {
        if (!completer.isCompleted) completer.complete(value);
      },
      onError: (Object error, StackTrace stackTrace) {
        if (!completer.isCompleted) completer.completeError(error, stackTrace);
      },
    ),
  );
  try {
    return await completer.future;
  } finally {
    timer.cancel();
  }
}

bool _isTimeout(DioException error) =>
    error.type == DioExceptionType.cancel ||
    error.type == DioExceptionType.receiveTimeout ||
    error.type == DioExceptionType.sendTimeout ||
    error.type == DioExceptionType.connectionTimeout;

/// The most informative text dio kept for a failure: its message, the wrapped
/// cause (a `HandshakeException`, a `SocketException`, ...), or the type name.
String _dioFailureMessage(DioException error) {
  final message = error.message?.trim() ?? '';
  final cause = error.error?.toString().trim() ?? '';
  if (cause.isEmpty) return message.isEmpty ? error.type.name : message;
  if (message.isEmpty || message.contains(cause)) return cause;
  return '$message $cause';
}

// ---------------------------------------------------------------------------
// Text helpers
// ---------------------------------------------------------------------------

/// Entities seen in search snippets and page bodies; anything absent is left
/// as written rather than silently dropped.
const Map<String, String> _namedEntities = {
  'amp': '&',
  'lt': '<',
  'gt': '>',
  'quot': '"',
  'apos': "'",
  'nbsp': ' ',
  'ndash': '\u2013',
  'mdash': '\u2014',
  'hellip': '\u2026',
  'rsquo': '\u2019',
  'lsquo': '\u2018',
  'ldquo': '\u201c',
  'rdquo': '\u201d',
  'middot': '\u00b7',
  'ensp': ' ',
  'emsp': ' ',
  'thinsp': ' ',
  'copy': '\u00a9',
  'reg': '\u00ae',
  'trade': '\u2122',
  'bull': '\u2022',
  'deg': '\u00b0',
  'plusmn': '\u00b1',
  'frac12': '\u00bd',
  'divide': '\u00f7',
  'ne': '\u2260',
  'le': '\u2264',
  'ge': '\u2265',
  'szlig': '\u00df',
  'uuml': '\u00fc',
  'ouml': '\u00f6',
  'auml': '\u00e4',
  'times': '\u00d7',
  'laquo': '\u00ab',
  'raquo': '\u00bb',
  'eacute': '\u00e9',
  'egrave': '\u00e8',
};

final _numericEntityRe = RegExp(r'&#(x[0-9a-f]+|\d+);', caseSensitive: false);
final _namedEntityRe = RegExp(r'&([a-z]+);', caseSensitive: false);
final _tagRe = RegExp(r'<[^>]+>');
final _brTagRe = RegExp(r'<br\s*/?>', caseSensitive: false);
final _whitespaceRe = RegExp(r'\s+');
final _blankLinesRe = RegExp(r'\n{3,}');
final _trailingSpaceRe = RegExp(r'[ \t]+\n');
final _httpSchemeRe = RegExp(r'^https?$', caseSensitive: false);

String _decodeEntities(String? value) {
  final text = value ?? '';
  if (text.isEmpty) return '';
  return text
      .replaceAllMapped(_numericEntityRe, (match) {
        final digits = match.group(1)!;
        final hex = digits[0].toLowerCase() == 'x';
        final code = int.tryParse(
          hex ? digits.substring(1) : digits,
          radix: hex ? 16 : 10,
        );
        if (code == null || code < 0 || code > 0x10ffff) return '';
        return String.fromCharCode(code);
      })
      .replaceAllMapped(
        _namedEntityRe,
        (match) =>
            _namedEntities[match.group(1)!.toLowerCase()] ?? match.group(0)!,
      )
      .replaceAll('&nbsp;', ' ');
}

/// Tags out, entities decoded, whitespace collapsed.
String _stripTags(String? html) {
  final text = html ?? '';
  if (text.isEmpty) return '';
  return _decodeEntities(
    text.replaceAll(_brTagRe, ' ').replaceAll(_tagRe, ' '),
  ).replaceAll(_whitespaceRe, ' ').trim();
}

/// Reads an attribute out of a raw tag body, tolerating unquoted values.
String? _attrOf(String tag, String name) {
  final match = RegExp(
    '(?:^|\\s)$name\\s*=\\s*("([^"]*)"|\'([^\']*)\'|([^\\s>]+))',
    caseSensitive: false,
  ).firstMatch(tag);
  if (match == null) return null;
  return _decodeEntities(
    match.group(2) ?? match.group(3) ?? match.group(4) ?? '',
  );
}

/// Resolves [href] against [base], rejecting anything that is not http(s).
String? _absoluteUrl(String? href, String base) {
  if (href == null || href.isEmpty) return null;
  try {
    final resolved = Uri.parse(base).resolve(href);
    if (!_httpSchemeRe.hasMatch(resolved.scheme)) return null;
    return resolved.toString();
  } on FormatException {
    return null;
  }
}

// ---------------------------------------------------------------------------
// HTML -> markdown (for web_fetch)
// ---------------------------------------------------------------------------

final _anchorRe = RegExp(r'<a\s([^>]*)>([\s\S]*?)</a>', caseSensitive: false);
final _boldRe = RegExp(
  r'<(strong|b)\b[^>]*>([\s\S]*?)</\1>',
  caseSensitive: false,
);
final _italicRe = RegExp(
  r'<(em|i)\b[^>]*>([\s\S]*?)</\1>',
  caseSensitive: false,
);
final _inlineCodeRe = RegExp(
  r'<code\b[^>]*>([\s\S]*?)</code>',
  caseSensitive: false,
);

String _inlineMarkdown(String html, String base) {
  if (html.isEmpty) return '';
  final replaced = html
      .replaceAllMapped(_anchorRe, (match) {
        final text = _stripTags(match.group(2));
        final href = _absoluteUrl(_attrOf(match.group(1)!, 'href'), base);
        if (href == null || text.isEmpty) return text;
        return '[$text]($href)';
      })
      .replaceAllMapped(_boldRe, (match) => '**${_stripTags(match.group(2))}**')
      .replaceAllMapped(_italicRe, (match) => '*${_stripTags(match.group(2))}*')
      .replaceAllMapped(
        _inlineCodeRe,
        (match) => '`${_stripTags(match.group(1))}`',
      )
      .replaceAll(_tagRe, ' ');
  return _decodeEntities(replaced).replaceAll(_whitespaceRe, ' ').trim();
}

final _titleRe = RegExp(
  r'<title[^>]*>([\s\S]*?)</title>',
  caseSensitive: false,
);
final _metaDescriptionRe = RegExp(
  r'''<meta[^>]+name\s*=\s*["']description["'][^>]*content\s*=\s*["']([^"']*)["']''',
  caseSensitive: false,
);
final _metaOgDescriptionRe = RegExp(
  r'''<meta[^>]+property\s*=\s*["']og:description["'][^>]*content\s*=\s*["']([^"']*)["']''',
  caseSensitive: false,
);
final _commentRe = RegExp(r'<!--[\s\S]*?-->');
final _droppedElementRe = RegExp(
  r'<(script|style|noscript|template|svg|canvas|iframe|head|form|select)[^>]*>[\s\S]*?</\1>',
  caseSensitive: false,
);
final _preRe = RegExp(r'<pre[^>]*>([\s\S]*?)</pre>', caseSensitive: false);
final _headingRe = RegExp(
  r'<h([1-6])[^>]*>([\s\S]*?)</h\1>',
  caseSensitive: false,
);
final _listItemRe = RegExp(r'<li[^>]*>([\s\S]*?)</li>', caseSensitive: false);
final _blockquoteRe = RegExp(
  r'<blockquote[^>]*>([\s\S]*?)</blockquote>',
  caseSensitive: false,
);
final _blockEndRe = RegExp(
  r'</(p|div|section|article|main|header|tr|ul|ol|table|dl|dd|dt|h[1-6])>',
  caseSensitive: false,
);
final _cellRe = RegExp(r'<(td|th)[^>]*>', caseSensitive: false);
final _inlineTagRe = RegExp(r'<(a|strong|b|em|i|code)\b', caseSensitive: false);

/// Readable markdown from a page: headings, lists, links, and code kept.
({String title, String description, String markdown}) _htmlToMarkdown(
  String html,
  String base,
) {
  final title = _stripTags(_titleRe.firstMatch(html)?.group(1));
  final description = _decodeEntities(
    (_metaDescriptionRe.firstMatch(html) ??
            _metaOgDescriptionRe.firstMatch(html))
        ?.group(1),
  ).trim();

  var body = html
      .replaceAll(_commentRe, ' ')
      .replaceAll(_droppedElementRe, ' ')
      .replaceAllMapped(_preRe, (match) {
        final text = _decodeEntities(
          match.group(1)!.replaceAll(_tagRe, ''),
        ).replaceAll(_blankLinesRe, '\n\n').trim();
        return '\n\n```\n$text\n```\n\n';
      })
      .replaceAllMapped(
        _headingRe,
        (match) =>
            '\n\n${'#' * int.parse(match.group(1)!)} ${_inlineMarkdown(match.group(2)!, base)}\n\n',
      )
      .replaceAllMapped(
        _listItemRe,
        (match) => '\n- ${_inlineMarkdown(match.group(1)!, base)}',
      )
      .replaceAllMapped(
        _blockquoteRe,
        (match) => '\n\n> ${_inlineMarkdown(match.group(1)!, base)}\n\n',
      )
      .replaceAll(_brTagRe, '\n')
      .replaceAll(_blockEndRe, '\n\n')
      .replaceAll(_cellRe, ' | ');

  final inlined = _inlineTagRe.hasMatch(body)
      ? body
            .split('\n')
            .map(
              (line) => line.contains('<')
                  ? _inlineMarkdown(line, base)
                  : _decodeEntities(line),
            )
            .join('\n')
      : _decodeEntities(body.replaceAll(_tagRe, ''));
  body = inlined
      .replaceAll(_trailingSpaceRe, '\n')
      .replaceAll(_blankLinesRe, '\n\n')
      .trim();

  return (title: title, description: description, markdown: body);
}

// ---------------------------------------------------------------------------
// Tool bodies
// ---------------------------------------------------------------------------

/// Reads an integer argument clamped into `[min, max]`, falling back to
/// [fallback] when absent or unusable.
int _boundedInt(Object? value, int fallback, int min, int max) {
  final requested = value is num && value.isFinite
      ? value.truncate()
      : fallback;
  if (requested < min) return min;
  if (requested > max) return max;
  return requested;
}

final _certificateRe = RegExp(r'certificate', caseSensitive: false);
final _fetchFormats = const <String>['markdown', 'text', 'html'];

Future<String> _webFetch(Dio http, Map<String, dynamic> arguments) async {
  final rawUrl = arguments['url'];
  final target = rawUrl is String ? rawUrl.trim() : '';
  final parsed = Uri.tryParse(target);
  if (parsed == null ||
      !_httpSchemeRe.hasMatch(parsed.scheme) ||
      parsed.host.isEmpty) {
    return 'Error: `url` must be an absolute http(s) URL.';
  }

  final rawFormat = arguments['format'];
  final requestedFormat = rawFormat is String
      ? rawFormat.trim().toLowerCase()
      : 'markdown';
  final format = _fetchFormats.contains(requestedFormat)
      ? requestedFormat
      : 'markdown';
  final maxChars = _boundedInt(
    arguments['max_chars'],
    _defaultMaxChars,
    _minMaxChars,
    _maxMaxChars,
  );

  final _LocalHttpResponse response;
  try {
    response = await _request(
      http,
      parsed.toString(),
      timeout: _fetchTimeout,
      headers: {
        'Accept': 'text/html,application/json,text/plain,application/xml,*/*',
      },
    );
  } on _LocalHttpFailure catch (failure) {
    final message = failure.message;
    final hint = _certificateRe.hasMatch(message)
        ? " The site's TLS certificate is not trusted by this machine."
        : failure.timedOut
        ? ' No response within ${_fetchTimeout.inSeconds}s.'
        : '';
    return 'Error: could not fetch ${parsed.toString()} \u2014 $message.$hint';
  }

  final contentType = response.contentType
      .split(';')
      .first
      .trim()
      .toLowerCase();
  final isHtml =
      contentType.contains('html') ||
      contentType.contains('xml') ||
      contentType.isEmpty;
  final isJson = contentType.contains('json');
  final isText =
      contentType.startsWith('text/') ||
      contentType.contains('javascript') ||
      contentType.contains('yaml') ||
      contentType.contains('csv');

  var body = '';
  var note = '';

  if (format == 'html') {
    body = response.text;
  } else if (isJson) {
    try {
      body = const JsonEncoder.withIndent(
        '  ',
      ).convert(jsonDecode(response.text));
    } on FormatException {
      body = response.text;
      note = ' (unparsed JSON)';
    }
  } else if (isHtml && format == 'markdown') {
    final converted = _htmlToMarkdown(response.text, response.url);
    // Pages usually render their own <h1> from the same <title>: only prepend
    // a heading the body does not already carry.
    final alreadyTitled =
        converted.title.isNotEmpty &&
        converted.markdown.toLowerCase().contains(
          converted.title.toLowerCase(),
        );
    final header = [
      if (converted.title.isNotEmpty && !alreadyTitled) '# ${converted.title}',
      if (converted.description.isNotEmpty) converted.description,
    ].join('\n\n');
    body = [
      if (header.isNotEmpty) header,
      if (converted.markdown.isNotEmpty) converted.markdown,
    ].join('\n\n');
  } else if (isHtml || isText) {
    body = isHtml ? _stripTags(response.text) : response.text;
  } else {
    return 'Fetched ${response.url} '
        '(HTTP ${response.status} ${response.statusText}).\n'
        'Content-Type ${contentType.isEmpty ? 'unknown' : contentType} is not '
        'readable text; ${response.text.length} character(s) received and '
        'discarded.';
  }

  final truncated = body.length > maxChars;
  final text = truncated ? body.substring(0, maxChars) : body;
  final header = [
    'URL: ${response.url}',
    'HTTP ${response.status}${response.statusText.isEmpty ? '' : ' ${response.statusText}'}',
    if (contentType.isNotEmpty) 'Content-Type: $contentType$note',
    if (truncated) 'Truncated to $maxChars characters.',
    if (response.truncated) 'Response body was cut off at the size limit.',
  ];
  return '${header.join('\n')}\n\n$text'.trimRight();
}
