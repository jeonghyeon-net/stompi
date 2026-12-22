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

Link? link;

Future<void> main() async {
  WidgetsFlutterBinding.ensureInitialized();
  final page = await rootBundle.loadString('ui/dist/index.html');
  final secrets = await SharedPreferences.getInstance();

  Future<void> answer(HttpRequest request) async {
    try {
      if (request.method == 'GET') {
        request.response.headers.contentType = ContentType.html;
        request.response.write(page);
      } else if (link case final link?) {
        var secret = secrets.getString(link.id);
        if (secret == null) {
          final random = Random.secure();
          secret = [for (var i = 0; i < 32; i++) random.nextInt(16).toRadixString(16)].join();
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
  await view.setNavigationDelegate(
    NavigationDelegate(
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
  runApp(
    ColoredBox(
      color: const Color(0xff111111),
      child: Directionality(
        textDirection: TextDirection.ltr,
        child: SafeArea(child: WebViewWidget(controller: view)),
      ),
    ),
  );

  while (true) {
    try {
      await connect();
    } catch (e) {
      debugPrint('$e');
    }
    link = null;
    await Future.delayed(const Duration(seconds: 1));
  }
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
      for (var i = 0; i < data.length; i += size) {
        final part = Uint8List.fromList(data.sublist(i, min(i + size, data.length)));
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
