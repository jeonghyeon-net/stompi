import 'dart:async';
import 'dart:io';
import 'dart:math';

import 'package:file_selector/file_selector.dart';
import 'package:flutter/services.dart';
import 'package:flutter/widgets.dart';
import 'package:shared_preferences/shared_preferences.dart';
import 'package:universal_ble/universal_ble.dart';
import 'package:webview_flutter/webview_flutter.dart';

import 'link.dart';

const service = '5f7a0001-8d4e-4b0f-9c57-73746f6d7069';
const toPedal = '5f7a0002-8d4e-4b0f-9c57-73746f6d7069';
const toPhone = '5f7a0003-8d4e-4b0f-9c57-73746f6d7069';

Link? link;
List<int>? picked;

Future<void> main() async {
  WidgetsFlutterBinding.ensureInitialized();
  final page = await rootBundle.loadString('ui/dist/index.html');
  final secrets = await SharedPreferences.getInstance();

  Future<void> answer(HttpRequest request) async {
    try {
      if (request.uri.path == '/file') {
        request.response.add(picked ?? []);
      } else if (request.method == 'GET') {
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
  var server = await HttpServer.bind(InternetAddress.loopbackIPv4, 0)
    ..listen(answer);
  final port = server.port;
  AppLifecycleListener(
    onHide: () => server.close(force: true),
    onShow: () async => server = await HttpServer.bind(InternetAddress.loopbackIPv4, port)
      ..listen(answer),
  );

  final view = WebViewController();
  await view.setJavaScriptMode(JavaScriptMode.unrestricted);
  // Not every system's web view can open files.
  await view.addJavaScriptChannel(
    'pick',
    onMessageReceived: (_) async {
      final file = await openFile();
      if (file == null) return;
      picked = await file.readAsBytes();
      await view.runJavaScript('picked()');
    },
  );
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
