import 'dart:async';
import 'dart:convert';
import 'dart:io';

import 'package:http2/http2.dart';

/// A connection to the pedal: HTTP/2 and TLS over two streams of bytes.
/// firmware/internal/bluetooth-low-energy is the other end.
class Link {
  Link(this._http, this.id, this.spoke);

  final ClientTransportConnection _http;

  /// Belongs to this pedal, no other one can have it.
  final String id;

  /// Whether the pedal said anything since this was called last.
  final bool Function() spoke;

  /// Connects, and shows the [proof] that the pedal knows this phone, if it does.
  static Future<Link> open(
    Stream<List<int>> incoming,
    Future<void> Function(List<int>) send, {
    String? proof,
  }) async {
    // Dart does TLS on sockets only, so the bytes pass through one.
    final server = await ServerSocket.bind(InternetAddress.loopbackIPv4, 0);
    final near = Socket.connect(server.address, server.port);
    final far = await server.first;
    var heard = false;
    incoming.listen((data) {
      heard = true;
      far.add(data);
    }, onDone: far.destroy);
    far.asyncMap(send).listen(null, onError: (_) => far.destroy());
    final secure =
        await SecureSocket.secure(
          await near,
          host: proof, // where a name goes that is not encrypted, turns.go reads it
          supportedProtocols: ['h2'],
          onBadCertificate: (_) => true, // the pedal signs its own
        ).timeout(
          const Duration(seconds: 10),
          onTimeout: () {
            far.destroy();
            throw TimeoutException('no answer');
          },
        );
    return Link(ClientTransportConnection.viaSocket(secure), base64.encode(secure.peerCertificate!.sha1), () {
      final before = heard;
      heard = false;
      return before;
    });
  }

  /// Has the pedal say something, if it is still there.
  void ask() => _http.ping().ignore();

  /// Tells the pedal something of the app itself: turns.go knows what.
  Future<void> tell(String path, String secret) => _http
      .makeRequest([
        Header.ascii(':method', 'POST'),
        Header.ascii(':scheme', 'https'),
        Header.ascii(':authority', 'stompi'),
        Header.ascii(':path', path),
        Header.ascii('authorization', secret),
      ], endStream: true)
      .incomingMessages
      .drain<void>()
      .timeout(const Duration(seconds: 5));

  /// Passes a call of the screens on to the pedal, and its answer back. Tells
  /// [met] whether the pedal knows this phone.
  Future<void> forward(HttpRequest request, String secret, void Function(bool) met) async {
    final response = request.response
      ..bufferOutput = false
      ..statusCode = HttpStatus.serviceUnavailable; // until the pedal says otherwise
    IOSink page = response;
    final body = [await for (final part in request) ...part];
    final stream = _http.makeRequest([
      Header.ascii(':method', request.method),
      Header.ascii(':scheme', 'https'),
      Header.ascii(':authority', 'stompi'),
      Header.ascii(':path', request.uri.path),
      Header.ascii('authorization', secret),
      Header.ascii('content-type', request.headers.value('content-type') ?? ''),
      // Each header goes over Bluetooth in full. A call that tells something, such
      // as a knob that turns, fits into one packet without this one.
      if (body.isEmpty)
        if (request.headers.value('accept-encoding') case final value?)
          Header.ascii('accept-encoding', value),
    ]);
    final endless = request.headers.contentType?.subType.startsWith('connect+') ?? false;
    if (!endless) unawaited(response.done.whenComplete(stream.terminate).catchError((_) {}));
    stream.sendData(body, endStream: true);
    await for (final message in stream.incomingMessages) {
      if (message is DataStreamMessage) {
        page.add(message.bytes);
      } else if (message is HeadersStreamMessage) {
        for (final header in message.headers) {
          final name = ascii.decode(header.name), value = ascii.decode(header.value);
          if (name == ':status') {
            response.statusCode = int.parse(value);
            met(response.statusCode != HttpStatus.unauthorized);
          } else {
            response.headers.set(name, value);
          }
        }
        if (endless) {
          // A response tells only at the next message that the page has left, and until then
          // the pedal would keep the call.
          response
            ..persistentConnection = false
            ..headers.chunkedTransferEncoding = false;
          final socket = page = await response.detachSocket();
          socket.listen(null, onError: (_) {}, onDone: stream.terminate);
          socket.done.ignore();
        }
      }
    }
    await page.close();
  }
}
