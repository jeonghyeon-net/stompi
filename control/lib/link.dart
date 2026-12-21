import 'dart:async';
import 'dart:convert';
import 'dart:io';

import 'package:http2/http2.dart';

/// A connection to the pedal: HTTP/2 and TLS over two streams of bytes.
/// firmware/internal/phone is the other end.
class Link {
  Link._(this._http, this.id);

  final ClientTransportConnection _http;

  /// Belongs to this pedal, no other one can have it.
  final String id;

  static Future<Link> open(Stream<List<int>> incoming, Future<void> Function(List<int>) send) async {
    // Dart does TLS on sockets only, so the bytes pass through one.
    final server = await ServerSocket.bind(InternetAddress.loopbackIPv4, 0);
    final near = Socket.connect(server.address, server.port);
    final far = await server.first;
    incoming.listen(far.add, onDone: far.destroy);
    far.asyncMap(send).listen(null, onError: (_) => far.destroy());
    final secure =
        await SecureSocket.secure(
          await near,
          supportedProtocols: ['h2'],
          onBadCertificate: (_) => true, // the pedal signs its own
        ).timeout(
          const Duration(seconds: 10),
          onTimeout: () {
            far.destroy();
            throw TimeoutException('no answer');
          },
        );
    return Link._(ClientTransportConnection.viaSocket(secure), base64.encode(secure.peerCertificate!.sha1));
  }

  /// Passes a call of the screens on to the pedal, and its answer back.
  Future<void> forward(HttpRequest request, String secret) async {
    final response = request.response..bufferOutput = false;
    final stream = _http.makeRequest([
      Header.ascii(':method', request.method),
      Header.ascii(':scheme', 'https'),
      Header.ascii(':authority', 'stompi'),
      Header.ascii(':path', request.uri.path),
      Header.ascii('authorization', secret),
      for (final name in ['content-type', 'connect-protocol-version', 'accept-encoding'])
        if (request.headers.value(name) case final value?) Header.ascii(name, value),
    ]);
    unawaited(response.done.whenComplete(stream.terminate).catchError((_) {}));
    unawaited(
      request.map<StreamMessage>(DataStreamMessage.new).pipe(stream.outgoingMessages).catchError((_) {}),
    );
    await for (final message in stream.incomingMessages) {
      if (message is DataStreamMessage) {
        response.add(message.bytes);
      } else if (message is HeadersStreamMessage) {
        for (final header in message.headers) {
          final name = ascii.decode(header.name), value = ascii.decode(header.value);
          if (name == ':status') {
            response.statusCode = int.parse(value);
          } else {
            response.headers.set(name, value);
          }
        }
      }
    }
    await response.close();
  }
}
