// The app's link to the pedal, on a Mac, for working on the screens in a
// browser and trying the firmware: see .github/docs/development.md.
import 'dart:async';
import 'dart:convert';
import 'dart:io';
import 'dart:math';

import 'package:stompi/link.dart';

Link? link;

Future<void> main() async {
  final bridge = '.dart_tool/stompi-bridge';
  final built = await Process.run('swiftc', ['-O', 'dev/bridge.swift', '-o', bridge]);
  if (built.exitCode != 0) throw built.stderr;
  final saved = File('.dart_tool/stompi-secrets.json');
  final Map<String, dynamic> secrets = saved.existsSync() ? jsonDecode(saved.readAsStringSync()) : {};

  final server = await HttpServer.bind(InternetAddress.loopbackIPv4, 8080);
  server.listen((request) async {
    try {
      if (link case final link?) {
        final secret = secrets[link.id] ??= [
          for (var digit = 0; digit < 32; digit++) Random.secure().nextInt(16).toRadixString(16),
        ].join();
        saved.writeAsStringSync(jsonEncode(secrets));
        return await link.forward(request, secret);
      }
      request.response.statusCode = HttpStatus.serviceUnavailable;
      await request.response.close();
    } catch (_) {
      request.response.close().ignore();
    }
  });

  // A new .github/build/stompi.update goes to the pedal over Wi-Fi, which then runs it.
  final update = File('../.github/build/stompi.update');
  final files = await HttpServer.bind(InternetAddress.anyIPv4, 8081);
  files.listen(
    (request) => request.response.addStream(update.openRead()).whenComplete(request.response.close),
  );
  final mac = (await NetworkInterface.list(type: InternetAddressType.IPv4)).first.addresses.first.address;
  Timer? wait;
  update.parent
    ..createSync()
    ..watch().listen((change) {
      if (change.path != update.path) return;
      wait?.cancel();
      wait = Timer(const Duration(seconds: 2), () => send('http://$mac:8081/stompi.update'));
    });

  while (true) {
    final pedal = await Process.start(bridge, []);
    try {
      link = await Link.open(pedal.stdout, (data) async {
        pedal.stdin.add(data);
        await pedal.stdin.flush();
      });
      stdout.writeln('connected');
      await pedal.exitCode;
    } catch (problem) {
      stdout.writeln(problem);
    } finally {
      link = null;
      pedal.kill();
    }
    await Future.delayed(const Duration(seconds: 1));
  }
}

Future<void> send(String url) async {
  final address = utf8.encode(url);
  // DownloadRequest: field 1, its length, the address.
  for (final (call, body) in [
    ('Download', [10, address.length, ...address]),
    ('Restart', <int>[]),
  ]) {
    final request = await HttpClient().post('127.0.0.1', 8080, '/stompi.Update/$call');
    request.headers.contentType = ContentType('application', 'proto');
    request.add(body);
    final response = await request.close();
    stdout.writeln('$call: ${response.statusCode} ${await utf8.decodeStream(response)}');
    if (response.statusCode != HttpStatus.ok) return;
  }
}
