import 'dart:async';
import 'dart:convert';
import 'dart:io';

import 'package:crypto/crypto.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:stompi/link.dart';
import 'package:stompi/pedals.dart';

/// A pedal in the room. It behaves as firmware/internal/bluetooth-low-energy does.
class Pedal {
  Pedal(this.name, this.id, {String? key, this.old = false}) : key = key ?? 'key of $id';

  String name;
  final String id;

  /// What phones recognize it by.
  final String key;

  /// Its program is from before pedals had an id.
  final bool old;

  bool on = true;
  bool pairing = false;
  final Set<String> trusted = {};
  Line? line, next; // the one that speaks with it, and one that has to show first who it is
  final List<String> calls = [];

  /// It says nothing to a phone that connects, or only nothing that the phone understands.
  bool mute = false, dumb = false;

  /// Nothing passes any more on the connections that it has, and nobody is told.
  void freeze() => line?.frozen = true;
  int calling = 0, connections = 0; // phones that began to connect, and that did

  /// A phone that it knows uses it.
  bool get taken => line != null && line!.met;

  /// Who cannot connect, as it tells everyone.
  int get closed => next != null ? 3 : _closed;
  int get _closed {
    final line = this.line;
    if (line == null) return 0;
    if (line.age.elapsed < grace) return 3;
    if (!line.met) return 0;
    return (line.away.elapsed < pocket ? 1 : 0) | (pairing && line.hidden ? 0 : 2);
  }

  /// A phone connects, and shows who it is if somebody else is there.
  Line welcome() {
    final line = Line(this);
    _closed == 0 ? _take(line) : next = line;
    return line;
  }

  void admit(Line line, String? proof) {
    if (next != line) return;
    final known = trusted.any((secret) => '${sha256.convert(utf8.encode(secret))}'.startsWith(proof ?? '-'));
    if (_closed & (known ? 1 : 2) != 0) {
      line.cut();
      throw const SocketException('in use');
    }
    _take(line);
  }

  void _take(Line line) {
    next = null;
    this.line?.cut();
    this.line = line;
  }

  void off() {
    on = false;
    next?.cut();
    line?.cut();
  }

  int answer(String secret, String path, Line from) {
    if (pairing && !trusted.contains(secret)) {
      trusted.add(secret);
      pairing = false;
    }
    if (!trusted.contains(secret)) return HttpStatus.unauthorized;
    from.met = true;
    calls.add(path);
    return HttpStatus.ok;
  }
}

/// A connection between a phone and a pedal.
class Line {
  Line(this.pedal);

  final Pedal pedal;
  final Completer<void> end = Completer();
  final Stopwatch age = Stopwatch()..start();
  Stopwatch away = Stopwatch(); // since the app left the screen
  bool met = false, frozen = false, heard = false;

  bool get hidden => away.isRunning;
  set hidden(bool hidden) => hidden ? away.start() : away = Stopwatch();

  void cut() {
    if (pedal.line == this) pedal.line = null;
    if (pedal.next == this) pedal.next = null;
    if (!end.isCompleted) end.complete();
  }
}

/// The Bluetooth of one phone, which calls the pedals by names of its own.
class Air implements Radio {
  Air(this.room, this.phone);

  final List<Pedal> room;
  final String phone;
  final Map<Connection, Line> lines = {};
  bool works = true;
  bool deaf = false;
  int scans = 0;

  /// The name that the phone gives when a packet has none: it read that while it was connected.
  String remembered = 'StomPi';

  /// How many packets come without the id of the pedal.
  int bare = 0;

  /// How long it takes from the connection until both can speak, and to close it.
  Duration setup = const Duration(milliseconds: 5), farewell = Duration.zero;

  @override
  Stream<Sighting> scan() {
    if (!works) return Stream.error('Bluetooth is off');
    scans++;
    Timer? timer;
    late final StreamController<Sighting> found;
    var turn = 0;
    found = StreamController(
      onListen: () => timer = Timer.periodic(const Duration(milliseconds: 5), (_) {
        if (deaf || !works) return;
        final pedal = room[turn++ % room.length];
        if (!pedal.on || pedal.old && pedal.line != null) return;
        final tells = pedal.old || bare > 0 && bare-- > 0
            ? <int>[]
            : [
                for (var at = 0; at < 8; at += 2) int.parse(pedal.id.substring(at, at + 2), radix: 16),
                pedal.closed,
                Sighting.check(pedal.name),
              ];
        // the name comes in every second packet only
        found.add(
          Sighting.heard(
            '$phone ${pedal.id}',
            turn % 4 < 2 || pedal.old ? pedal.name : remembered,
            -50 - room.indexOf(pedal),
            tells,
          ),
        );
      }),
      onCancel: () => timer?.cancel(),
    );
    return found.stream;
  }

  @override
  Connection connect(String address) {
    final pedal = room.firstWhere((pedal) => '$phone ${pedal.id}' == address), end = Completer<void>();
    Line? line;
    var over = false;
    late final Connection connection;
    Future<void> start() async {
      await Future.delayed(const Duration(milliseconds: 5));
      pedal.calling++;
      if (pedal.mute) await Completer<void>().future;
      if (over || !works || !pedal.on || pedal.closed == 3) throw TimeoutException('no answer');
      pedal.connections++;
      lines[connection] = line = pedal.welcome();
      line!.end.future.then(end.complete).ignore();
      await Future.delayed(setup);
    }

    return connection = Connection(
      ready: start(),
      incoming: const Stream.empty(),
      send: (_) async {},
      end: end.future,
      close: () async {
        over = true;
        await Future.delayed(farewell);
        line?.cut();
      },
    );
  }
}

class Wire implements Link {
  Wire(this.line);

  final Line line;

  @override
  String get id => line.pedal.key;

  @override
  bool Function() get spoke => () {
    final before = line.heard;
    line.heard = false;
    return before;
  };

  @override
  void ask() => line.heard = !line.frozen;

  @override
  Future<void> tell(String path, String secret) async {
    await Future.delayed(const Duration(milliseconds: 5));
    if (line.frozen) return;
    if (line.pedal.trusted.contains(secret)) line.hidden = path == '/hidden';
  }

  @override
  Future<void> forward(HttpRequest request, String secret, void Function(bool) met) async {
    if (line.frozen) {
      await line.end.future;
      request.response.statusCode = HttpStatus.serviceUnavailable;
      return request.response.close().then((_) {});
    }
    line.heard = true;
    final status = line.pedal.answer(secret, request.uri.path, line);
    met(status != HttpStatus.unauthorized);
    request.response.statusCode = status;
    await request.response.close();
  }
}

class Kept implements Memory {
  final Map<String, String> all = {};

  @override
  String? read(String key) => all[key];

  @override
  Future<void> write(String key, String? value) async => value == null ? all.remove(key) : all[key] = value;
}

const second = Duration(milliseconds: 40);
final grace = second * 8, pocket = second * 120; // turns.go has the same

/// A phone with the app, whose page calls the pedal again and again, as the real one does.
class Phone {
  Phone._(this.air, this.kept, this._server, this.pedals, this._timer);

  final Air air;
  final Kept kept;
  final HttpServer _server;
  final Pedals pedals;
  final Timer _timer;
  Timer? _page;

  static Future<Phone> start(List<Pedal> room, {String name = 'anna', Kept? kept}) async {
    final air = Air(room, name), memory = kept ?? Kept();
    final pedals = Pedals(
      air,
      memory,
      open: (connection, proof) async {
        final line = air.lines[connection]!;
        line.pedal.admit(line, proof);
        return line.pedal.dumb ? Completer<Link>().future : Wire(line);
      },
    );
    final server = await HttpServer.bind(InternetAddress.loopbackIPv4, 0);
    server.listen((request) async {
      if (await pedals.answer(request)) return;
      request.response.statusCode = HttpStatus.notFound;
      await request.response.close();
    });
    final phone = Phone._(air, memory, server, pedals, pedals.run(second));
    phone._page = Timer.periodic(second, (_) => phone.call('/stompi.Rig/Follow').ignore());
    addTearDown(phone.stop);
    return phone;
  }

  /// The app leaves the screen, and its page cannot call any more.
  void hide() {
    pedals.show(false);
    _page?.cancel();
  }

  void show() {
    pedals.show(true);
    _page = Timer.periodic(second, (_) => call('/stompi.Rig/Follow').ignore());
  }

  Future<void> stop() async {
    _timer.cancel();
    _page?.cancel();
    air.works = false;
    for (final line in air.lines.values) {
      line.cut();
    }
    await _server.close(force: true);
  }

  Future<(int, String)> send(
    String method,
    String path, {
    Object? body,
    Map<String, String> headers = const {},
    String type = 'application/json',
  }) async {
    final request = await HttpClient().open(method, '127.0.0.1', _server.port, path);
    request.headers.contentType = ContentType.parse(type);
    headers.forEach(request.headers.set);
    if (body != null) request.write(jsonEncode(body));
    final response = await request.close();
    return (response.statusCode, await utf8.decodeStream(response));
  }

  Future<int> call(String path, {String? meant}) async =>
      (await send('POST', path, headers: {'stompi-pedal': ?meant})).$1;

  Future<Map<String, dynamic>> list() async => jsonDecode((await send('GET', '/pedals/look')).$2);

  Future<List<String>> names() async => [for (final pedal in (await list())['pedals']) pedal['name']];

  Future<int> choose(Pedal pedal) async => (await send('POST', '/pedals/choose', body: {'id': pedal.id})).$1;

  Future<String?> connected() async => (await list())['connected'];
}

Future<void> seconds(int count) => Future.delayed(second * count);

Future<void> until(Future<bool> Function() true_, {int most = 60}) async {
  for (var waited = 0; waited < most; waited++) {
    if (await true_()) return;
    await seconds(1);
  }
  fail('it did not happen in $most seconds');
}

void main() {
  late Pedal stage, studio, neighbor;
  setUp(() {
    stage = Pedal('Stage', '0a0a0a0a');
    studio = Pedal('작업실', '0b0b0b0b');
    neighbor = Pedal('StomPi 0C0C', '0c0c0c0c');
  });

  /// What a phone remembers that both pedals know.
  Future<Kept> friend({Pedal? last}) async {
    final kept = Kept();
    for (final pedal in [if (last == stage) studio, stage, if (last != stage) studio]) {
      pedal.pairing = true;
      final phone = await Phone.start([pedal], kept: kept);
      await until(() async => pedal.taken);
      await phone.stop();
    }
    return kept;
  }

  test('takes the only pedal, and pairs with it', () async {
    final phone = await Phone.start([stage]);
    await until(() async => await phone.connected() == stage.id);
    expect(await phone.call('/stompi.Rig/Watch'), HttpStatus.unauthorized);
    expect((await phone.list())['pedals'].single['known'], false);
    stage.pairing = true;
    await until(() async => await phone.call('/stompi.Rig/Watch') == HttpStatus.ok);
    final pedal = (await phone.list())['pedals'].single;
    expect(pedal, {
      'id': stage.id,
      'name': 'Stage',
      'known': true,
      'here': true,
      'taken': false,
      'strength': anything,
    });
  });

  test('lets the user choose among several, and remembers it', () async {
    final phone = await Phone.start([stage, studio, neighbor]);
    await until(() async => (await phone.list())['choose'] == true);
    await seconds(40);
    expect(await phone.connected(), null, reason: 'it must not guess');
    expect(await phone.names(), ['Stage', 'StomPi 0C0C', '작업실']);
    studio.pairing = true;
    expect(await phone.choose(studio), HttpStatus.ok);
    await until(() async => studio.taken);
    expect((await phone.list())['choose'], false);
    await phone.stop();

    final later = await Phone.start([neighbor, stage, studio], kept: phone.kept);
    await until(() async => await later.connected() == studio.id, most: 3);
  });

  test('switches between pedals while it runs', () async {
    final phone = await Phone.start([stage, studio], kept: await friend(last: stage));
    await until(() async => stage.taken);
    for (var turn = 0; turn < 5; turn++) {
      final (to, from) = turn.isEven ? (studio, stage) : (stage, studio);
      await until(() async => (await phone.list())['pedals'].every((pedal) => pedal['here'] == true));
      expect(await phone.choose(to), HttpStatus.ok);
      await until(() async => to.taken && !from.taken, most: 6);
      expect(await phone.connected(), to.id);
    }
  });

  test('a call for one pedal never reaches another', () async {
    final phone = await Phone.start([stage, studio], kept: await friend(last: stage));
    await until(() async => stage.taken);
    expect(await phone.call('/stompi.Rig/Set', meant: stage.id), HttpStatus.ok);
    await until(() async => (await phone.list())['pedals'].last['here'] == true);
    await phone.choose(studio);
    await until(() async => studio.taken);
    expect(await phone.call('/stompi.Rig/Set', meant: stage.id), HttpStatus.conflict);
    expect(studio.calls, isNot(contains('/stompi.Rig/Set')));
  });

  test('a pedal that is off does not keep the other one away', () async {
    final kept = await friend(last: stage);
    stage.off();
    final phone = await Phone.start([stage, studio], kept: kept);
    await until(() async => studio.taken, most: 12);
    final off = (await phone.list())['pedals'].first;
    expect((off['name'], off['here'], off['known']), ('Stage', false, true));
    expect(await phone.choose(stage), HttpStatus.conflict);
    expect(studio.taken, true, reason: 'the one that works stays');
  });

  test('gives up a connection on which nothing passes, though nobody tells of an end', () async {
    final phone = await Phone.start([stage], kept: await friend());
    await until(() async => await phone.connected() == stage.id);
    phone._page?.cancel(); // it has nothing to say for a while
    await seconds(3 * Pedals.lost);
    expect(stage.connections, 2, reason: 'a quiet connection is a good one'); // one is that of friend
    stage.freeze();
    await until(() async => stage.connections == 3, most: 2 * Pedals.lost);
    await until(() async => await phone.call('/stompi.Rig/Follow') == HttpStatus.ok);
  });

  test('waits for a pedal that starts again', () async {
    final phone = await Phone.start([stage, studio], kept: await friend(last: stage));
    await until(() async => stage.taken);
    stage.off();
    await seconds(20);
    expect(await phone.connected(), null);
    expect(studio.taken, false);
    stage.on = true;
    await until(() async => stage.taken, most: 6);
    stage.off();
    await until(() async => studio.taken, most: 45);
  });

  test('leaves the pedal of a stranger when the own one comes', () async {
    final kept = await friend(last: stage);
    stage.off();
    final phone = await Phone.start([neighbor, stage], kept: kept);
    await until(() async => await phone.connected() == neighbor.id, most: 12);
    stage.on = true;
    await until(() async => stage.taken, most: 6);
  });

  test('two phones and one pedal', () async {
    stage.pairing = true;
    final anna = await Phone.start([stage]);
    await until(() async => stage.taken);
    final ben = await Phone.start([stage], name: 'ben');
    await until(() async => (await ben.list())['pedals'].isNotEmpty);
    await seconds(20);
    expect(await ben.connected(), null);
    expect((await ben.list())['pedals'].single['taken'], true);
    expect(await ben.choose(stage), HttpStatus.conflict);
    expect(await anna.connected(), stage.id);
    expect((await anna.list())['pedals'].single['taken'], false);
    await anna.stop();
    stage.pairing = true;
    await until(() async => await ben.call('/stompi.Rig/Watch') == HttpStatus.ok);
  });

  test('two phones and two pedals', () async {
    final kept = await friend(last: stage);
    final anna = await Phone.start([stage, studio], kept: kept);
    await until(() async => stage.taken);
    final ben = await Phone.start([stage, studio], name: 'ben');
    await seconds(20);
    expect(studio.line, null, reason: 'several are there: ben chooses');
    studio.pairing = true;
    expect(await ben.choose(studio), HttpStatus.ok);
    await until(() async => studio.taken);
    expect((await anna.connected(), await ben.connected()), (stage.id, studio.id));
  });

  test('two phones that know a pedal wait for it to start', () async {
    for (final setup in [10, 40, 80, 160]) {
      final memories = [await friend(last: stage), await friend(last: stage)];
      stage.off();
      final phones = [
        for (final (number, kept) in memories.indexed)
          await Phone.start([stage, studio], name: 'phone $number', kept: kept)
            ..air.setup = Duration(milliseconds: setup),
      ];
      studio.on = false;
      await seconds(3);
      stage
        ..on = true
        ..connections = 0;
      await until(() async => stage.taken, most: 15);
      final line = stage.line;
      await seconds(30);
      expect(stage.line, line, reason: 'the first one keeps it');
      expect(stage.connections, lessThan(4));
      for (final phone in phones) {
        final list = await phone.list();
        expect(list['choose'], list['connected'] == null, reason: 'the other one says why it waits');
      }
      for (final phone in phones) {
        await phone.stop();
      }
      studio.on = true;
    }
  });

  test('two strangers do not take turns all the time', () async {
    for (final name in ['anna', 'ben']) {
      await Phone.start([stage], name: name);
    }
    await seconds(240);
    expect(stage.connections, lessThan(18));
  });

  test('offers the others when the pedal used last is in use', () async {
    final kept = await friend(last: stage);
    stage.pairing = true;
    final ben = await Phone.start([stage], name: 'ben');
    await until(() async => stage.taken);
    final anna = await Phone.start([stage, studio], kept: kept);
    await until(() async => (await anna.list())['choose']);
    await until(() async => (await anna.list())['pedals'].last['here'] == true);
    expect((await anna.list())['pedals'].first['taken'], true);
    expect(await anna.choose(studio), HttpStatus.ok);
    await until(() async => studio.taken);
    expect(await anna.choose(stage), HttpStatus.conflict);
    expect(studio.taken, true, reason: 'one in use cannot be chosen');
    await ben.stop();
  });

  test('says that the only pedal is in use', () async {
    stage.pairing = true;
    await Phone.start([stage]);
    await until(() async => stage.taken);
    final ben = await Phone.start([stage], name: 'ben');
    await until(() async => (await ben.list())['choose'], most: 10);
    expect((await ben.list())['pedals'].single['taken'], true);
  });

  test('chooses another pedal while one does not answer', () async {
    for (final silence in [(Pedal pedal) => pedal.mute = true, (Pedal pedal) => pedal.dumb = true]) {
      final phone = await Phone.start([stage, studio], kept: await friend(last: stage));
      await until(() async => stage.taken);
      await until(() async => (await phone.list())['pedals'].every((pedal) => pedal['here'] == true));
      silence(stage);
      final calls = stage.calling;
      stage.line!.cut();
      await until(() async => stage.calling > calls);
      expect(await phone.connected(), null);
      expect(await phone.choose(studio), HttpStatus.ok);
      await until(() async => studio.taken, most: 4);
      await phone.stop();
      stage.mute = stage.dumb = false;
    }
  });

  test('notices at once that the pedal went away before it said anything', () async {
    final kept = await friend(last: stage);
    stage.dumb = true;
    await Phone.start([stage, studio], kept: kept);
    await until(() async => stage.line != null);
    stage
      ..off()
      ..dumb = false
      ..on = true;
    await until(() async => stage.taken, most: 6);
  });

  test('keeps the pedal while the app is not on the screen and nobody else comes', () async {
    final phone = await Phone.start([stage, studio], kept: await friend(last: stage));
    phone.air.setup = second * 3;
    await until(() async => stage.taken);
    final connections = stage.connections, scans = phone.air.scans;
    for (final away in [5, 70, 300]) {
      phone.hide();
      await seconds(away);
      expect((stage.line?.hidden, stage.closed), (true, away < 120 ? 3 : 2));
      final back = Stopwatch()..start();
      phone.show();
      expect(await phone.call('/stompi.Rig/Watch'), HttpStatus.ok, reason: 'back after $away seconds');
      expect(back.elapsed, lessThan(second * 2));
      await until(() async => stage.closed == 3, most: 3);
    }
    expect((stage.connections, phone.air.scans), (connections, scans));
  });

  test('gives the pedal to another phone while the app is not on the screen', () async {
    final memories = [await friend(last: stage), await friend(last: stage)];
    final anna = await Phone.start([stage], kept: memories.first);
    await until(() async => stage.taken);
    final ben = await Phone.start([stage], name: 'ben', kept: memories.last);
    await seconds(12);
    expect((await anna.connected(), await ben.connected()), (stage.id, null));
    anna.hide();
    await seconds(100);
    expect(await ben.connected(), null, reason: 'anna only looks at a message');
    await until(() async => await ben.connected() == stage.id, most: 30);
    await until(() async => stage.taken);
    final line = stage.line;
    await seconds(20);
    ben.hide();
    await seconds(150);
    expect(stage.line, line, reason: 'two that are not on the screen do not take it from each other');
    anna.show();
    await until(() async => await anna.connected() == stage.id, most: 6);
    ben.show();
    await until(() async => (await ben.list())['choose'], most: 10);
    expect(await anna.connected(), stage.id);
  });

  test('finds the pedal as it was after a message, a file or signing in', () async {
    final memories = [await friend(last: stage), await friend(last: stage)];
    final anna = await Phone.start([stage], kept: memories.first);
    await until(() async => stage.taken);
    final line = stage.line, ben = await Phone.start([stage], name: 'ben', kept: memories.last);
    await Phone.start([stage], name: 'carl');
    await seconds(12);
    for (final away in [3, 90]) {
      anna.hide();
      await seconds(away);
      anna.show();
      expect(await anna.call('/stompi.Rig/Watch'), HttpStatus.ok);
      await seconds(20);
      expect((stage.line, await anna.connected()), (line, stage.id), reason: 'after $away seconds');
      final list = await ben.list();
      expect((list['choose'], list['pedals'].first['taken']), (true, true));
    }
  });

  test('a stranger does not get a pedal whose app is only hidden', () async {
    final anna = await Phone.start([stage], kept: await friend(last: stage));
    await until(() async => stage.taken);
    final line = stage.line, ben = await Phone.start([stage], name: 'ben');
    await seconds(12);
    for (final away in [3, 300]) {
      anna.hide();
      await seconds(away);
      expect(await ben.choose(stage), HttpStatus.conflict);
      expect((await ben.list())['pedals'].single['taken'], true);
      anna.show();
      expect(await anna.call('/stompi.Rig/Watch'), HttpStatus.ok);
      expect((stage.line, stage.connections), (line, 2), reason: 'after $away seconds');
    }
    anna.hide();
    await seconds(3);
    stage.pairing = true; // somebody holds the button for ben
    await until(() async => await ben.call('/stompi.Rig/Watch') == HttpStatus.ok, most: 10);
  });

  test('says that the pedal is in use only when that is sure', () async {
    final kept = await friend(last: stage);
    stage.line = Line(stage)..met = true; // of this phone, whose app was closed the hard way
    final phone = await Phone.start([stage, studio], kept: kept);
    for (var waited = 0; waited < 5; waited++) {
      await seconds(1);
      final list = await phone.list();
      expect((list['choose'], list['pedals'].first['taken']), (false, false));
    }
    stage.line!.cut();
    await until(() async => stage.taken, most: 4);
    await phone.stop();

    stage.line = Line(stage)..met = true; // of another phone
    final later = await Phone.start([stage, studio], kept: kept);
    await until(() async => (await later.list())['choose'], most: 12);
    expect((await later.list())['pedals'].first['taken'], true);
    stage.line!.cut();
  });

  test('looks for the pedal only for a while when the app is not on the screen', () async {
    final phone = await Phone.start([stage], kept: await friend(last: stage));
    await until(() async => stage.taken);
    phone.hide();
    stage.off();
    await seconds(20);
    stage.on = true;
    await until(() async => stage.line?.hidden ?? false, most: 6);
    stage.off();
    await seconds(60);
    final scans = phone.air.scans;
    stage.on = true;
    await seconds(40);
    expect((stage.line, phone.air.scans), (null, scans));
    phone.show();
    await until(() async => stage.taken, most: 5);
  });

  test('comes back to the pedal that it is just leaving', () async {
    final phone = await Phone.start([stage, studio], kept: await friend(last: stage));
    phone.air.farewell = second;
    await until(() async => stage.taken);
    await until(() async => (await phone.list())['pedals'].every((pedal) => pedal['here'] == true));
    expect(await phone.choose(studio), HttpStatus.ok);
    expect(await phone.choose(stage), HttpStatus.ok);
    await until(() async => await phone.connected() == null, most: 3);
    await until(() async => stage.taken, most: 6);
    await seconds(10);
    expect((await phone.connected(), studio.line), (stage.id, null));
  });

  test('stays with a new pedal that the user chose', () async {
    final kept = await friend(last: stage);
    stage.off();
    final phone = await Phone.start([neighbor, stage], kept: kept);
    await until(() async => await phone.connected() == neighbor.id, most: 12);
    expect(await phone.choose(neighbor), HttpStatus.ok);
    stage.on = true;
    await seconds(15);
    expect(await phone.connected(), neighbor.id);
    neighbor.pairing = true;
    await until(() async => neighbor.taken);
    await phone.choose(stage);
    await until(() async => stage.taken);
  });

  test('a packet without the id does not make a second pedal', () async {
    final phone = await Phone.start([stage]);
    phone.air.bare = 1;
    await until(() async => await phone.connected() == stage.id, most: 8);
    phone.air.bare = 40;
    for (var look = 0; look < 12; look++) {
      final list = await phone.list();
      expect((list['pedals'].single['id'], list['choose']), (stage.id, false));
      await seconds(1);
    }
    expect(phone.air.bare, 0);
  });

  test('a name that the phone remembers does not hide the new one', () async {
    final phone = await Phone.start([stage], kept: await friend(last: stage));
    await until(() async => stage.taken);
    phone.air.remembered = 'Stage';
    stage.name = 'Living room';
    // the list is not open: the app listens by itself after the change
    await phone.call('/stompi.Identity/Rename');
    await seconds(3);
    for (var look = 0; look < 30; look++) {
      expect((await phone.names()).first, 'Living room');
      expect(phone.kept.all['pedals'], contains('Living room'));
      await Future.delayed(const Duration(milliseconds: 7));
    }
  });

  test('checks a name as the pedal does', () {
    // firmware/internal/bluetooth-low-energy/turns_test.go has the same
    expect((Sighting.check('Stage'), Sighting.check('작업실')), (0xde, 0xca));
  });

  test('a new name shows, and stays when the pedal is off', () async {
    stage.pairing = true;
    final phone = await Phone.start([stage]);
    await until(() async => stage.taken);
    stage.name = '거실';
    await until(() async => (await phone.names()).single == '거실');
    await phone.stop();
    stage.off();
    final later = await Phone.start([stage], kept: phone.kept);
    expect(await later.names(), ['거실']);
  });

  test('forgets a pedal', () async {
    final phone = await Phone.start([stage, studio], kept: await friend(last: stage));
    await until(() async => stage.taken);
    await phone.send('POST', '/pedals/forget', body: {'id': stage.id});
    await until(() async => await phone.connected() == null);
    final pedals = (await phone.list())['pedals'];
    expect([for (final pedal in pedals) pedal['known']], isNot([true, true]));
    await until(() async => (await phone.list())['choose'] == true, most: 45);
    await phone.choose(stage);
    await until(() async => await phone.connected() == stage.id);
    expect(await phone.call('/stompi.Rig/Watch'), HttpStatus.unauthorized);
    await phone.choose(studio);
    await until(() async => studio.taken);
  });

  test('pedals from two copies of an old card stay apart', () async {
    final one = Pedal('StomPi 0A0A', '0a0a0a0a', key: 'same'),
        two = Pedal('StomPi 0B0B', '0b0b0b0b', key: 'same');
    final kept = Kept();
    one.pairing = true;
    final phone = await Phone.start([one], kept: kept);
    await until(() async => one.taken);
    two.trusted.addAll(one.trusted); // the card was copied with its phones
    phone.air.room.add(two);
    await until(() async => (await phone.list())['pedals'].length == 2);
    await phone.choose(two);
    await until(() async => two.taken);
    await phone.send('POST', '/pedals/forget', body: {'id': one.id});
    expect(await phone.call('/stompi.Rig/Watch'), HttpStatus.ok);
    await phone.stop();
    await Phone.start([one, two], kept: kept);
    await until(() async => two.taken);
  });

  test('a pedal with a program from before works, and gets its id with the next one', () async {
    final old = Pedal('stompi', '0a0a0a0a', key: 'same', old: true)..pairing = true;
    final room = [old];
    final phone = await Phone.start(room);
    await until(() async => await phone.call('/stompi.Rig/Watch') == HttpStatus.ok);
    expect(await phone.connected(), 'before-anna 0a0a0a0a');
    expect((await phone.list())['pedals'].single['known'], true);
    final renewed = Pedal('StomPi 0A0A', '0a0a0a0a', key: 'same')..trusted.addAll(old.trusted);
    old.off();
    room[0] = renewed;
    await until(() async => await phone.connected() == renewed.id, most: 12);
    expect(await phone.call('/stompi.Rig/Watch'), HttpStatus.ok, reason: 'no pairing again');
    expect(await phone.names(), ['StomPi 0A0A']);
  });

  test('a pedal with a program from before is the one used last too', () async {
    final old = Pedal('stompi', '0a0a0a0a', key: 'same', old: true)..pairing = true;
    final phone = await Phone.start([old]);
    await until(() async => old.taken);
    await phone.stop();
    final room = [studio, old], later = await Phone.start(room, kept: phone.kept);
    expect((await later.list())['wanted'], 'before-anna 0a0a0a0a');
    await until(() async => (await later.list())['pedals'].length == 2);
    expect([for (final pedal in (await later.list())['pedals']) pedal['known']], [true, false]);
    await until(() async => old.taken, most: 6);
    expect((await later.list())['pedals'].first['known'], true);
    old.off();
    room[1] = Pedal('StomPi 0A0A', '0a0a0a0a', key: 'same')..trusted.addAll(old.trusted);
    await until(() async => room[1].taken, most: 8);
    expect((await later.list())['wanted'], '0a0a0a0a');
  });

  test('a pedal that got a new program still knows this phone while another one has it', () async {
    final old = Pedal('stompi', '0a0a0a0a', key: 'same', old: true)..pairing = true;
    final room = [old], phone = await Phone.start(room);
    await until(() async => old.taken);
    room[0] = Pedal('StomPi 0A0A', '0a0a0a0a', key: 'same')..trusted.addAll(old.trusted);
    final line = room[0].line = Line(room[0])
      ..met = true
      ..hidden = true;
    old.off();
    await until(() async => await phone.connected() == '0a0a0a0a', most: 140);
    expect((room[0].line != line, await phone.call('/stompi.Rig/Watch')), (true, HttpStatus.ok));
  });

  test('goes on when Bluetooth comes back', () async {
    stage.pairing = true;
    final phone = await Phone.start([stage]);
    phone.air.works = false;
    await seconds(5);
    stage.line?.cut();
    await until(() async => (await phone.list())['bluetooth'] == false);
    phone.air.works = true;
    await until(() async => stage.taken);
    expect((await phone.list())['bluetooth'], true);
  });

  test('a scan that hears nothing starts anew', () async {
    final phone = await Phone.start([stage]);
    phone.air.deaf = true;
    await until(() async => phone.air.scans > 1, most: 90);
    phone.air.deaf = false;
    await until(() async => await phone.connected() == stage.id);
  });

  test('listens only while it is needed', () async {
    final phone = await Phone.start([stage], kept: await friend(last: stage));
    await until(() async => stage.taken);
    await phone.send('GET', '/pedals');
    await seconds(20);
    expect(phone.air.scans, 1);
    await phone.list();
    await until(() async => phone.air.scans == 2);
  });

  test('refuses what a page of the internet could send', () async {
    final phone = await Phone.start([stage]);
    final (status, _) = await phone.send(
      'POST',
      '/pedals/forget',
      body: {'id': stage.id},
      type: 'text/plain',
    );
    expect(status, HttpStatus.badRequest);
    expect((await phone.send('GET', '/nothing')).$1, HttpStatus.notFound);
  });
}
