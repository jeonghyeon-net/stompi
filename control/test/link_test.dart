import 'dart:async';
import 'dart:convert';
import 'dart:io';

import 'package:flutter_test/flutter_test.dart';
import 'package:http2/http2.dart';
import 'package:stompi/link.dart';

void main() {
  // One that it goes on with would be told of each change, for nobody, before any answer.
  test('ends a call on the pedal when the page leaves it, though the pedal says nothing more', () async {
    final pedal = await ServerSocket.bind(InternetAddress.loopbackIPv4, 0);
    final near = Socket.connect(pedal.address, pedal.port);
    final ended = Completer<void>();
    ServerTransportConnection.viaSocket(await pedal.first).incomingStreams.listen((call) {
      call.onTerminated = (_) => ended.complete();
      call.sendHeaders([Header.ascii(':status', '200')]);
      Timer(const Duration(milliseconds: 200), () => call.sendData(utf8.encode('the state')));
    });
    final link = Link(ClientTransportConnection.viaSocket(await near), 'id', () => true);
    final page = await HttpServer.bind(InternetAddress.loopbackIPv4, 0);
    addTearDown(() => page.close(force: true));
    page.listen((request) => link.forward(request, 'secret', (_) {}));

    final client = HttpClient();
    final call = await client.post('127.0.0.1', page.port, '/stompi.Rig/Watch');
    call.headers.contentType = ContentType('application', 'connect+json');
    final answer = await call.close();
    expect(await utf8.decoder.bind(answer).first, 'the state');
    client.close(force: true);
    await ended.future.timeout(const Duration(seconds: 3));
  });
}
