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

import 'link.dart';

const service = '5f7a0001-8d4e-4b0f-9c57-73746f6d7069';
const toPedal = '5f7a0002-8d4e-4b0f-9c57-73746f6d7069';
const toPhone = '5f7a0003-8d4e-4b0f-9c57-73746f6d7069';

/// The files of the page, by the end of their names.
final types = {
  'html': ContentType.html,
  'json': ContentType.json,
  'txt': ContentType.text,
  'webp': ContentType('image', 'webp'),
  'woff2': ContentType('font', 'woff2'),
};

Link? link;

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

  Future<void> answer(HttpRequest request) async {
    try {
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
      } else if (link case final link?) {
        var secret = secrets.getString(link.id);
        if (secret == null) {
          final random = Random.secure();
          secret = [for (var digit = 0; digit < 32; digit++) random.nextInt(16).toRadixString(16)].join();
          await secrets.setString(link.id, secret);
        }
        return await link.forward(request, secret);
      } else {
        request.response.statusCode = HttpStatus.serviceUnavailable;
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
    onHide: () => server.close(force: true),
    onShow: () async => server = await HttpServer.bind(InternetAddress.loopbackIPv4, port)
      ..listen(answer),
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

  while (true) {
    try {
      await connect();
    } catch (problem) {
      debugPrint('$problem');
    }
    link = null;
    await Future.delayed(const Duration(seconds: 1));
  }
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

/// Finds a pedal and stays until the connection ends.
Future<void> connect() async {
  await UniversalBle.requestPermissions();
  final found = UniversalBle.scanStream.first;
  await UniversalBle.startScan(scanFilter: ScanFilter(withServices: [service]));
  // Android ignores a scan that starts too soon after others.
  final device = await found.timeout(const Duration(seconds: 10)).whenComplete(UniversalBle.stopScan);
  final end = device.connectionStream.firstWhere((connected) => !connected);
  await device.connect();
  final incoming = StreamController<List<int>>();
  try {
    final size = await device.requestMtu(247) - 3;
    await device.discoverServices();
    final bytes = UniversalBle.characteristicValueStream(device.deviceId, toPhone).listen(incoming.add);
    await UniversalBle.subscribeNotifications(device.deviceId, service, toPhone);
    link = await Link.open(incoming.stream, (data) async {
      for (var start = 0; start < data.length; start += size) {
        final part = Uint8List.fromList(data.sublist(start, min(start + size, data.length)));
        await UniversalBle.write(device.deviceId, service, toPedal, part, withoutResponse: true);
      }
    });
    await end;
    await bytes.cancel();
  } finally {
    await incoming.close();
    await device.disconnect();
  }
}
