// The app's link to the pedal, on a Mac, for working on the screens in a
// browser: see .github/docs/development.md.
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
          for (var i = 0; i < 32; i++) Random.secure().nextInt(16).toRadixString(16),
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

  while (true) {
    final pedal = await Process.start(bridge, []);
    try {
      link = await Link.open(pedal.stdout, (data) async {
        pedal.stdin.add(data);
        await pedal.stdin.flush();
      });
      stdout.writeln('connected');
      await pedal.exitCode;
    } catch (e) {
      stdout.writeln(e);
    } finally {
      link = null;
      pedal.kill();
    }
    await Future.delayed(const Duration(seconds: 1));
  }
}
