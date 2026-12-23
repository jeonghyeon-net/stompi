import 'dart:async';
import 'dart:io';
import 'dart:math';

import 'package:file_selector/file_selector.dart';
import 'package:flutter/services.dart';
import 'package:flutter/widgets.dart';
import 'package:shared_preferences/shared_preferences.dart';
import 'package:universal_ble/universal_ble.dart';
import 'package:url_launcher/url_launcher.dart';
import 'package:webview_flutter/webview_flutter.dart';
import 'package:webview_flutter_android/webview_flutter_android.dart';

import 'pedals.dart';

/// The files of the page, by the end of their names.
final types = {
  'html': ContentType.html,
  'json': ContentType.json,
  'txt': ContentType.text,
  'webp': ContentType('image', 'webp'),
  'woff2': ContentType('font', 'woff2'),
};

Future<void> main() async {
  WidgetsFlutterBinding.ensureInitialized();
  // a phone stands upright, a tablet lies as its owner likes
  final display = WidgetsBinding.instance.platformDispatcher.views.first.display;
  if ((display.size / display.devicePixelRatio).shortestSide < 600) {
    await SystemChrome.setPreferredOrientations([DeviceOrientation.portraitUp]);
  }
  await SystemChrome.setEnabledSystemUIMode(SystemUiMode.edgeToEdge);
  SystemChrome.setSystemUIOverlayStyle(
    SystemUiOverlayStyle.light.copyWith(systemNavigationBarColor: const Color(0x00000000)),
  );
  final files = (await AssetManifest.loadFromAssetBundle(rootBundle)).listAssets().toSet();
  final secrets = await SharedPreferences.getInstance();
  final pedals = Pedals(Phone(), Kept(secrets))..run();

  Future<void> answer(HttpRequest request) async {
    try {
      if (await pedals.answer(request)) return;
      if (request.method == 'GET') {
        final path = request.uri.path;
        final file = 'ui/dist${path == '/' ? '/index.html' : path}';
        final type = types[file.split('.').last];
        if (type != null && files.contains(file)) {
          request.response.headers
            ..contentType = type
            ..set('cache-control', type == ContentType.html ? 'no-store' : 'max-age=2592000');
          request.response.add(Uint8List.sublistView(await rootBundle.load(file)));
        } else {
          request.response.statusCode = HttpStatus.notFound;
        }
      } else {
        request.response.statusCode = HttpStatus.notFound;
      }
      await request.response.close();
    } catch (_) {
      request.response.close().ignore();
    }
  }

  // iOS takes the socket away from an app that is not on the screen.
  // The page keeps what it knows, such as the TONE3000 account, by its address.
  var server = await HttpServer.bind(
    InternetAddress.loopbackIPv4,
    47830,
  ).catchError((_) => HttpServer.bind(InternetAddress.loopbackIPv4, 0));
  server.listen(answer);
  final port = server.port;
  AppLifecycleListener(
    onHide: () {
      pedals.show(false);
      server.close(force: true);
    },
    onShow: () async {
      pedals.show(true);
      server = await HttpServer.bind(InternetAddress.loopbackIPv4, port)
        ..listen(answer);
    },
  );

  final view = WebViewController();
  await view.setJavaScriptMode(JavaScriptMode.unrestricted);
  await view.setBackgroundColor(background);
  // A new version of the app may have other pictures under the same names.
  final version = (await rootBundle.loadString('ui/dist/index.html')).hashCode;
  if (secrets.getInt('version') != version) {
    await view.clearCache();
    await secrets.setInt('version', version);
  }
  final screen = Screen(view);
  await view.setNavigationDelegate(
    NavigationDelegate(
      onPageFinished: (_) => screen.inset(),
      onNavigationRequest: (request) {
        final address = Uri.parse(request.url);
        if (address.host == '127.0.0.1') return NavigationDecision.navigate;
        launchUrl(address, mode: LaunchMode.externalApplication).ignore();
        return NavigationDecision.prevent;
      },
    ),
  );
  // iOS opens files for <input type=file> by itself, Android asks the app.
  if (view.platform case final AndroidWebViewController android) {
    await android.setOnShowFileSelector((_) async {
      final file = await openFile();
      return [if (file != null) Uri.file(file.path).toString()];
    });
  }
  await view.loadRequest(Uri.parse('http://127.0.0.1:$port'));
  WidgetsBinding.instance.addObserver(screen);
  await SystemNavigator.setFrameworkHandlesBack(true);
  runApp(
    Directionality(
      textDirection: TextDirection.ltr,
      child: Builder(builder: screen.build),
    ),
  );
}

const background = Color(0xff0b0c0e);

/// The page, behind the bars of the phone and above its keyboard.
class Screen with WidgetsBindingObserver {
  Screen(this._view);

  final WebViewController _view;
  EdgeInsets _bars = EdgeInsets.zero;

  Widget build(BuildContext context) {
    _bars = MediaQuery.paddingOf(context);
    inset();
    return ColoredBox(
      color: background,
      child: Padding(
        padding: EdgeInsets.only(bottom: MediaQuery.viewInsetsOf(context).bottom),
        child: WebViewWidget(controller: _view),
      ),
    );
  }

  /// Tells the page how much of it the bars cover, which not every WebView knows.
  void inset() {
    final style = '--top: ${_bars.top}px; --bottom: ${_bars.bottom}px';
    _view.runJavaScript('document.documentElement.style.cssText = "$style"').ignore();
  }

  /// The back button closes what is on top in the page, or the app.
  @override
  Future<bool> didPopRoute() async => '${await _view.runJavaScriptReturningResult('back()')}' == 'true';
}

/// What the app keeps, by the names of [Pedals].
class Kept implements Memory {
  Kept(this._preferences);

  final SharedPreferences _preferences;

  @override
  String? read(String key) => _preferences.getString(key);

  @override
  Future<void> write(String key, String? value) =>
      value == null ? _preferences.remove(key) : _preferences.setString(key, value);
}

/// The Bluetooth of the phone.
class Phone implements Radio {
  final List<DateTime> _scans = [];

  @override
  Stream<Sighting> scan() {
    StreamSubscription<Object?>? found;
    var over = false;
    late final StreamController<Sighting> pedals;
    Future<void> start() async {
      await UniversalBle.requestPermissions();
      // Android ignores a scan that comes too soon after four others.
      if (_scans.length == 4) {
        final wait = _scans.removeAt(0).add(const Duration(seconds: 31)).difference(DateTime.now());
        if (wait > Duration.zero) await Future.delayed(wait);
      }
      if (over) return;
      _scans.add(DateTime.now());
      found = UniversalBle.scanStream.listen((device) {
        // the name of the plugin has only the letters of English
        pedals.add(
          Sighting.heard(device.deviceId, device.rawName ?? '', device.rssi ?? -100, [
            for (final data in device.manufacturerDataList)
              if (data.companyId == 0xffff) ...data.payload,
          ]),
        );
      });
      await UniversalBle.startScan(
        scanFilter: ScanFilter(withServices: [service]),
        platformConfig: PlatformConfig(android: AndroidOptions(scanMode: AndroidScanMode.lowLatency)),
      );
      if (over) await UniversalBle.stopScan();
    }

    pedals = StreamController(
      onListen: () => start().catchError(pedals.addError),
      onCancel: () async {
        over = true;
        await found?.cancel();
        if (found != null) await UniversalBle.stopScan();
      },
    );
    return pedals.stream;
  }

  @override
  Connection connect(String address) {
    final incoming = StreamController<List<int>>();
    StreamSubscription<List<int>>? bytes;
    var size = 20, over = false;
    Future<void> start() async {
      await UniversalBle.connect(address, timeout: const Duration(seconds: 10));
      size = await UniversalBle.requestMtu(address, 247) - 3;
      await UniversalBle.discoverServices(address);
      if (over) return;
      bytes = UniversalBle.characteristicValueStream(address, toPhone).listen(incoming.add);
      await UniversalBle.subscribeNotifications(address, service, toPhone);
    }

    final end = UniversalBle.connectionStream(address).firstWhere((connected) => !connected);
    return Connection(
      ready: start(),
      incoming: incoming.stream,
      send: (data) async {
        for (var start = 0; start < data.length; start += size) {
          final part = Uint8List.fromList(data.sublist(start, min(start + size, data.length)));
          await UniversalBle.write(address, service, toPedal, part, withoutResponse: true);
        }
      },
      end: end,
      close: () async {
        over = true;
        await bytes?.cancel();
        incoming.close().ignore();
        await UniversalBle.disconnect(address, timeout: const Duration(seconds: 5));
      },
    );
  }
}
