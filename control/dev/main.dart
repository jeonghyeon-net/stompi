// The app's link to the pedal, on a Mac, for working on the screens in a
// browser and trying the firmware: see .github/docs/development.md.
import 'dart:async';
import 'dart:convert';
import 'dart:io';

import 'package:stompi/pedals.dart';

const bridge = '.dart_tool/stompi-bridge';

/// The port for the page, 8080 without one. Updates are offered on the next one.
late final int port;

Future<void> main(List<String> arguments) async {
  port = int.parse(arguments.firstOrNull ?? '8080');
  final built = await Process.run('swiftc', ['-O', 'dev/bridge.swift', '-o', bridge]);
  if (built.exitCode != 0) throw built.stderr;
  final pedals = Pedals(Mac(), Kept(File('.dart_tool/stompi-secrets.json')))..run();

  final server = await HttpServer.bind(InternetAddress.loopbackIPv4, port);
  server.listen((request) async {
    try {
      if (await pedals.answer(request)) return;
      request.response.statusCode = HttpStatus.notFound;
      await request.response.close();
    } catch (_) {
      request.response.close().ignore();
    }
  });

  // A new .github/build/stompi.update goes to the pedal that is connected over Wi-Fi,
  // which then runs it.
  final update = File('../.github/build/stompi.update');
  final files = await HttpServer.bind(InternetAddress.anyIPv4, port + 1);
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
      wait = Timer(const Duration(seconds: 2), () => send('http://$mac:${port + 1}/stompi.update'));
    });
}

/// What the app would keep, in a file.
class Kept implements Memory {
  Kept(this._file) : _all = _file.existsSync() ? jsonDecode(_file.readAsStringSync()) : {};

  final File _file;
  final Map<String, dynamic> _all;

  @override
  String? read(String key) => _all[key];

  @override
  Future<void> write(String key, String? value) async {
    value == null ? _all.remove(key) : _all[key] = value;
    _file.writeAsStringSync(jsonEncode(_all));
  }
}

/// The Bluetooth of the Mac.
class Mac implements Radio {
  @override
  Stream<Sighting> scan() {
    Process? scan;
    var over = false;
    late final StreamController<Sighting> pedals;
    Future<void> start() async {
      final process = scan = await Process.start(bridge, ['scan']);
      if (over) process.kill();
      await for (final line in process.stdout.transform(utf8.decoder).transform(const LineSplitter())) {
        final [address, strength, tells, ...name] = line.split('\t');
        pedals.add(
          Sighting.heard(address, name.join(' '), int.parse(strength), [
            for (var at = 0; at < tells.length; at += 2) int.parse(tells.substring(at, at + 2), radix: 16),
          ]),
        );
      }
      if (!over) throw const SocketException('Bluetooth is off, or the terminal may not use it');
    }

    pedals = StreamController(
      onListen: () => start().catchError(pedals.addError),
      onCancel: () {
        over = true;
        scan?.kill();
      },
    );
    return pedals.stream;
  }

  @override
  Connection connect(String address) {
    final started = Process.start(bridge, ['connect', address]);
    stdout.writeln('connecting to $address');
    return Connection(
      ready: started,
      incoming: Stream.fromFuture(started).asyncExpand((pedal) => pedal.stdout),
      send: (data) async {
        final pedal = await started;
        pedal.stdin.add(data);
        await pedal.stdin.flush();
      },
      end: started.then((pedal) => pedal.exitCode).then((_) => stdout.writeln('disconnected')),
      close: () async => (await started).kill(),
    );
  }
}

Future<void> send(String url) async {
  final address = utf8.encode(url);
  // DownloadRequest: field 1, its length, the address.
  for (final (call, body) in [
    ('Download', [10, address.length, ...address]),
    ('Restart', <int>[]),
  ]) {
    final request = await HttpClient().post('127.0.0.1', port, '/stompi.Update/$call');
    request.headers.contentType = ContentType('application', 'proto');
    request.add(body);
    final response = await request.close();
    stdout.writeln('$call: ${response.statusCode} ${await utf8.decodeStream(response)}');
    if (response.statusCode != HttpStatus.ok) return;
  }
}
