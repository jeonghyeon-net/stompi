import 'dart:async';
import 'dart:convert';
import 'dart:io';
import 'dart:math';

import 'package:crypto/crypto.dart';

import 'link.dart';

const service = '5f7a0001-8d4e-4b0f-9c57-73746f6d7069';
const toPedal = '5f7a0002-8d4e-4b0f-9c57-73746f6d7069';
const toPhone = '5f7a0003-8d4e-4b0f-9c57-73746f6d7069';

/// A pedal that the radio heard.
class Sighting {
  Sighting({
    required this.address,
    required this.id,
    required this.name,
    required this.strength,
    this.closed = 0,
  });

  /// Reads what follows the number of the company in what the pedal tells:
  /// firmware/internal/bluetooth-low-energy/advertisement.go writes it. A name that
  /// is not the one it was written for is one that the phone remembers.
  factory Sighting.heard(String address, String name, int strength, List<int> tells) => tells.length < 6
      ? Sighting(address: address, id: '$before$address', name: name, strength: strength)
      : Sighting(
          address: address,
          id: [for (final part in tells.take(4)) part.toRadixString(16).padLeft(2, '0')].join(),
          name: check(name) == tells[5] ? name : '',
          strength: strength,
          closed: tells[4],
        );

  static int check(String name) => utf8.encode(name).fold(0, (sum, part) => (31 * sum + part) & 0xff);

  /// Begins the id of a pedal whose program is from before pedals had one.
  static const before = 'before-';

  /// How the radio of this phone finds it. Another phone may call it differently.
  final String address;
  final String id;
  final String name;

  /// In dBm: -40 is beside the phone, -90 is far away.
  final int strength;

  /// How the pedal would be called with a program from before.
  String get old => '$before$address';

  /// Another phone uses it: 1 when those that the pedal knows cannot connect, 2 when
  /// others cannot, 3 when nobody can.
  final int closed;
}

/// The Bluetooth of the phone or of the Mac.
abstract interface class Radio {
  /// Every pedal, again and again, for as long as somebody listens.
  Stream<Sighting> scan();

  /// Begins to connect. Closing the connection ends that too.
  Connection connect(String address);
}

class Connection {
  Connection({
    required this.ready,
    required this.incoming,
    required this.send,
    required this.end,
    required this.close,
  });

  /// Comes when both can speak.
  final Future<void> ready;
  final Stream<List<int>> incoming;
  final Future<void> Function(List<int>) send;

  /// Comes when the pedal has gone.
  final Future<void> end;
  final Future<void> Function() close;
}

/// What the app remembers after it was closed. What is written can be read at once.
abstract interface class Memory {
  String? read(String key);
  Future<void> write(String key, String? value);
}

/// The pedals around, and the one that the page speaks with.
///
/// The one used last is taken as soon as it is there. Without it, the only one
/// around is taken, and among several the user chooses.
class Pedals {
  Pedals(this._radio, this._memory, {Future<Link> Function(Connection, String? proof)? open})
    : _open = open ?? ((pedal, proof) => Link.open(pedal.incoming, pedal.send, proof: proof)) {
    final Map<String, dynamic> kept = jsonDecode(_memory.read(_known) ?? '{}');
    _names.addAll(kept.cast());
    _called.addAll(_names);
    _wanted = _memory.read(_last);
  }

  static const _known = 'pedals', _last = 'last pedal';

  /// Seconds: until every pedal around was heard, until the one that was lost is
  /// given up, and until one that is not heard any more counts as gone.
  static const all = 4, patience = 30, fresh = 8;

  /// Seconds after which the pedal is sure to be in use by another phone. Until then
  /// it may still hold a connection of this one, which it has not noticed the end of.
  static const dead = 8;

  /// Seconds of silence after which the pedal is asked whether it is still there, and
  /// after which it is not: the phone does not always tell that a connection is dead.
  static const silence = 3, lost = 8;

  /// Seconds for which the list is kept up to date after the page looked at it,
  /// and after which a scan that hears nothing starts anew.
  static const glance = 10, deaf = 20;

  /// Seconds after the app left the screen until it stops looking for a pedal. One
  /// that it has it keeps, until another phone comes for it.
  static const idle = 60;

  final Radio _radio;
  final Memory _memory;
  final Future<Link> Function(Connection, String? proof) _open;
  final Random _random = Random.secure();

  final Map<String, String> _names = {}; // of the pedals that know this phone, by id
  final Map<String, String> _called = {}; // the names of all that were heard
  final Map<String, (Sighting, int)> _seen = {}; // and when
  final Map<String, int> _closed = {}; // since when it cannot be had

  int _now = 0; // seconds that the app has run, which a sleeping phone does not count
  int _heard = 0; // something, or the scan started
  int _looked = -glance;
  int _searched = 0; // seconds without a pedal
  int _wait = all;
  int _missed = 0; // attempts in a row after which the pedal did not know this phone
  int _again = 0; // when the next one may begin
  int? _hidden; // since when the app is not on the screen
  bool _yielded = false; // to another phone since then
  String? _wanted;
  StreamSubscription<Sighting>? _scan;
  bool _silent = false; // Bluetooth is off, or not allowed

  String? _current; // connected or connecting
  Link? _link;
  bool? _met; // the pedal knows this phone, once it answered
  Completer<void> _leave = Completer(), _death = Completer();
  int _quiet = 0; // seconds since the pedal said something
  Future<void> _told = Future.value(); // the pedal knows whether the app is on the screen

  /// Runs until the timer is cancelled. A test has shorter seconds.
  Timer run([Duration second = const Duration(seconds: 1)]) => Timer.periodic(second, (_) => _tick());

  /// Tells whether the app is on the screen. Without it the pedal is free for others.
  void show(bool shown) {
    if (shown == (_hidden == null)) return;
    if (shown && _rests) {
      _seen.clear();
      _searched = 0;
    }
    _hidden = shown ? null : _now;
    _quiet = 0;
    _yielded = false;
    _tell();
  }

  /// Tells the pedal the same, one after the other: it answers calls in any order.
  void _tell() {
    final link = _link, id = _current, path = _hidden == null ? '/shown' : '/hidden';
    if (link == null || id == null) return;
    _told = _told.then((_) => link.tell(path, _secret(link, id))).catchError((_) {});
  }

  bool get _rests => _yielded || _now - (_hidden ?? _now) >= idle;

  void _tick() {
    _now++;
    if (_current == null && !_rests) _searched++;
    final listen =
        !_rests && (_current == null || _link != null && (_met == false || _now - _looked < glance));
    if (!listen || _scan != null && _now - _heard > deaf) {
      _scan?.cancel().ignore();
      _scan = null;
    }
    if (listen && _scan == null) {
      _heard = _now;
      _scan = _radio.scan().listen(
        _hear,
        onError: (_) {
          _silent = true;
          _scan?.cancel().ignore();
          _scan = null;
        },
      );
    }
    if (_link case final link? when _hidden == null) _check(link);
    _decide();
  }

  void _check(Link link) {
    _quiet = link.spoke() ? 0 : _quiet + 1;
    if (_quiet == silence) link.ask();
    if (_quiet >= lost && !_death.isCompleted) _death.complete();
  }

  void _hear(Sighting pedal) {
    _silent = false;
    _heard = _now;
    if (pedal.id != pedal.old) {
      _seen.remove(pedal.old);
      if (_wanted == pedal.old) _rename(pedal.old, pedal.id); // it got a new program
    } else if (_around.any((other) => other.address == pedal.address && other.id != pedal.id)) {
      return; // a packet without the id
    }
    _seen[pedal.id] = (pedal, _now);
    _taken(pedal) ? _closed.putIfAbsent(pedal.id, () => _now) : _closed.remove(pedal.id);
    // the name comes in a packet of its own, which may be missing
    if (pedal.name.isNotEmpty && _called[pedal.id] != pedal.name) {
      _called[pedal.id] = pedal.name;
      if (_names.containsKey(pedal.id)) _remember(pedal.id);
    }
    if (pedal.id == _wanted) _decide();
  }

  void _rename(String old, String id) {
    if (_memory.read('$_linkOf$old') case final link?) _memory.write('$_linkOf$id', link).ignore();
    if (_knows(old)) _memory.write(_last, id).ignore();
    _wanted = id;
  }

  /// The pedal let this phone in before.
  bool _knows(String id) => _names.containsKey(id) || id == _memory.read(_last);

  /// Another phone has it, or this one had it just now.
  bool _taken(Sighting pedal) => pedal.closed & (_knows(pedal.id) ? 1 : 2) != 0;

  /// Another phone has it, for sure if it is the one that this phone looks for.
  bool _used(Sighting? pedal) =>
      pedal != null && _taken(pedal) && (pedal.id != _wanted || _now - (_closed[pedal.id] ?? _now) >= dead);

  Iterable<Sighting> get _around => [
    for (final (pedal, time) in _seen.values)
      if (_now - time < fresh) pedal,
  ];

  Sighting? _find(String? id) => _around.where((pedal) => pedal.id == id).firstOrNull;

  void _decide() {
    final wanted = _find(_wanted);
    if (_current != null) {
      // a pedal that does not know this phone was only the best guess
      if (_met == false && wanted != null && !_taken(wanted) && _wanted != _current) _part();
      return;
    }
    // two apps that are not on the screen would take it from each other
    if (_hidden != null && _used(wanted)) _yielded = true;
    if (_rests || _now < _again) return;
    if (wanted != null) {
      if (!_taken(wanted)) _visit(wanted).ignore();
    } else if (_searched >= _wait) {
      final around = _around;
      if (around.length == 1 && !_taken(around.first)) _visit(around.first).ignore();
    }
  }

  void _part() {
    if (!_leave.isCompleted) _leave.complete();
  }

  Future<void> _visit(Sighting pedal) async {
    _current = pedal.id;
    _closed.remove(pedal.id);
    final leave = _leave = Completer(), death = _death = Completer();
    _quiet = 0;
    Connection? connection;
    try {
      await _scan?.cancel().catchError((_) {});
      _scan = null;
      if (leave.isCompleted) return;
      connection = _radio.connect(pedal.address);
      final over = Future.any([connection.end, leave.future, death.future]);
      Future<Step> unlessOver<Step>(Future<Step> step) =>
          Future.any([step, over.then((_) => throw const SocketException.closed())]);
      await unlessOver(connection.ready);
      _link = await unlessOver(_open(connection, _proof(pedal.id)));
      _told = Future.value();
      if (_hidden != null) _tell();
      await over;
    } catch (_) {
      // it is tried again when it is heard again
    } finally {
      _link = null;
      if (_met == true) {
        _wait = pedal.id.startsWith(Sighting.before) ? all : patience;
        _missed = 0;
      } else if (!leave.isCompleted) {
        _pause(pedal.id == _wanted ? 4 : 60);
      }
      _met = null;
      await connection?.close().timeout(const Duration(seconds: 2)).catchError((_) {});
      // one that was left by choice is still there, one that went away has to be heard again
      leave.isCompleted ? _seen[pedal.id] = (pedal, _now) : _seen.remove(pedal.id);
      _searched = 0;
      _current = null;
      _decide();
    }
  }

  /// Another phone may want the same pedal, so each waits for a time by chance, and
  /// longer after every attempt.
  void _pause(int most) => _again = _now + 1 + _random.nextInt(min(most, 2 << min(_missed++, 5)));

  /// The pedal answered, and knows this phone or not.
  void _meet(Link link, bool met) {
    if (link != _link || met == _met) return;
    _met = met;
    final id = _current;
    if (!met || id == null) return;
    _wanted = id;
    _memory.write(_last, id).ignore();
    if (!id.startsWith(Sighting.before)) _remember(id);
  }

  void _remember(String id) {
    _names[id] = _called[id] ?? '';
    _memory.write(_known, jsonEncode(_names)).ignore();
  }

  /// Everything that the page has to know about the pedals.
  Map<String, Object?> list() {
    final around = {for (final pedal in _around) pedal.id: pedal};
    final wanted = around[_wanted], found = around.length;
    final stuck = wanted == null
        ? _searched >= _wait && (found > 1 || around.values.any(_used))
        : _used(wanted);
    final ids = {..._names.keys, ...around.keys, ?_current};
    final pedals = [
      for (final id in ids)
        {
          'id': id,
          'name': _called[id] ?? '',
          'known': _knows(id),
          'here': id == _current || around.containsKey(id),
          'taken': id != _current && _used(around[id]),
          'strength': around[id]?.strength,
        },
    ];
    int rank(Map<String, Object?> pedal) => pedal['known'] == true ? 0 : 1;
    pedals.sort((one, other) {
      final order = rank(one).compareTo(rank(other));
      return order != 0 ? order : '${one['name']} ${one['id']}'.compareTo('${other['name']} ${other['id']}');
    });
    return {
      'connected': _link == null ? null : _current,
      'wanted': _wanted,
      'choose': _current == null && stuck,
      'bluetooth': !_silent,
      'pedals': pedals,
    };
  }

  /// Goes to a pedal, and returns whether it is there. That may be the one that the
  /// app is just leaving, or the one that it has taken by itself, and then stays with.
  bool choose(String id) {
    final pedal = _find(id);
    if (id != _current && (pedal == null || _used(pedal))) return false;
    _wanted = id;
    _wait = patience;
    _missed = _again = 0;
    if (_current == null) {
      _decide();
    } else if (_current != id) {
      _part();
    }
    return true;
  }

  /// Forgets a pedal: it needs pairing the next time.
  void forget(String id) {
    final link = _memory.read('$_linkOf$id');
    _memory.write('$_linkOf$id', null).ignore();
    _names.remove(id);
    _memory.write(_known, jsonEncode(_names)).ignore();
    // pedals from copies of one card, made before pedals had an id, share it
    if (link != null && !_names.keys.any((other) => _memory.read('$_linkOf$other') == link)) {
      _memory.write(link, null).ignore();
    }
    if (_wanted == id) {
      _wanted = null;
      _memory.write(_last, null).ignore();
    }
    if (_current == id) _part();
  }

  static const _linkOf = 'link of ';

  /// Answers a call of the page: for the pedal, or about the pedals. Returns
  /// false for any other one.
  Future<bool> answer(HttpRequest request) async {
    final response = request.response, path = request.uri.path;
    if (path.startsWith('/stompi.')) {
      final link = _link, id = _current;
      final meant = request.headers.value('stompi-pedal');
      if (link == null || id == null) {
        response.statusCode = HttpStatus.serviceUnavailable;
      } else if (meant != null && meant != id) {
        response.statusCode = HttpStatus.conflict; // the page still shows another one
      } else {
        if (path == '/stompi.Identity/Rename') _looked = _now; // the new name is heard, and kept
        await link.forward(request, _secret(link, id), (met) => _meet(link, met));
        return true;
      }
    } else if (request.method == 'GET' && (path == '/pedals' || path == '/pedals/look')) {
      if (path == '/pedals/look') _looked = _now;
      _write(response, list());
    } else if (path == '/pedals/choose' || path == '/pedals/forget') {
      // a page of the internet cannot send this type without being asked for leave
      if (request.method != 'POST' || request.headers.contentType?.mimeType != 'application/json') {
        response.statusCode = HttpStatus.badRequest;
      } else {
        final asked = jsonDecode(await utf8.decodeStream(request));
        final id = asked is Map ? '${asked['id']}' : '';
        if (path == '/pedals/forget') {
          forget(id);
        } else if (!choose(id)) {
          response.statusCode = HttpStatus.conflict;
        }
        _write(response, list());
      }
    } else {
      return false;
    }
    await response.close();
    return true;
  }

  void _write(HttpResponse response, Object? value) => response
    ..headers.contentType = ContentType.json
    ..headers.set('cache-control', 'no-store')
    ..write(jsonEncode(value));

  /// Shows that this phone has the secret, without giving it away.
  String? _proof(String id) {
    final secret = _memory.read(_memory.read('$_linkOf$id') ?? '');
    return secret == null ? null : '${sha256.convert(ascii.encode(secret))}'.substring(0, 32);
  }

  /// What this phone tells the pedal so that it is recognized, made up once for each.
  String _secret(Link link, String id) {
    if (_memory.read('$_linkOf$id') != link.id) _memory.write('$_linkOf$id', link.id).ignore();
    final known = _memory.read(link.id);
    if (known != null) return known;
    final secret = [for (var digit = 0; digit < 32; digit++) _random.nextInt(16).toRadixString(16)].join();
    _memory.write(link.id, secret).ignore();
    return secret;
  }
}
