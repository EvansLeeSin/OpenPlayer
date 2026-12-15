import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:flutter_secure_storage/flutter_secure_storage.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:openplayer/app.dart';
import 'package:openplayer/core/api/models.dart';
import 'package:openplayer/core/api/op_api.dart';
import 'package:openplayer/core/api/session.dart';
import 'package:openplayer/core/private_lock.dart';
import 'package:openplayer/core/settings.dart';
import 'package:openplayer/design/widgets/op_image.dart';
import 'package:openplayer/features/shell/app_shell.dart';
import 'package:shared_preferences/shared_preferences.dart';

class _Api extends OpApi {
  _Api(super.session);
  int unlocks = 0;

  @override
  Future<Loaded<HomeData>> home() async => Loaded(
    HomeData.fromJson({
      'recent': [],
      'rows': [
        if (unlockToken != null)
          {
            'library': {
              'id': 3,
              'name': '私密 A',
              'private': true,
              'cardShape': 'landscape',
              'count': 1,
            },
            'entries': [
              {
                'type': 'item',
                'id': 9,
                'title': 'ABC-123',
                'sortKey': 'abc',
                'libraryId': 3,
                'addedAt': '',
              },
            ],
          },
      ],
      'privateLocked': unlockToken == null ? 1 : 0,
      'privateUnlocked': unlockToken != null,
    }),
  );

  @override
  Future<Loaded<LibraryList>> libraries() async =>
      Loaded(LibraryList.fromJson({'libraries': [], 'privateLocked': 1}));

  @override
  Future<String> unlockPrivate() async {
    unlocks++;
    return 'tok';
  }

  @override
  Future<void> lockPrivate(String token) async {}

  @override
  Future<ScanStatus> scanStatus() async => const ScanStatus(running: false);
}

Future<void> settle(WidgetTester tester) async {
  for (var i = 0; i < 6; i++) {
    await tester.runAsync(
      () => Future<void>.delayed(const Duration(milliseconds: 5)),
    );
    await tester.pump(const Duration(milliseconds: 50));
  }
}

Future<void> typePin(WidgetTester tester, String pin) async {
  for (final d in pin.split('')) {
    await tester.tap(find.text(d).last);
    await settle(tester);
  }
}

void main() {
  testWidgets('set a PIN, unlock, lock, unlock again with the PIN', (
    tester,
  ) async {
    SharedPreferences.setMockInitialValues({'private.biometric': false});
    FlutterSecureStorage.setMockInitialValues({});
    final secureCalls = <Object?>[];
    tester.binding.defaultBinaryMessenger.setMockMethodCallHandler(
      const MethodChannel('openplayer/platform'),
      (call) async {
        if (call.method == 'secure') secureCalls.add(call.arguments);
        if (call.method == 'info') {
          return {'sdkInt': 36, 'model': 'test', 'soc': 'x'};
        }
        if (call.method == 'version') return '0.0.0';
        return null;
      },
    );
    tester.binding.defaultBinaryMessenger.setMockMethodCallHandler(
      const MethodChannel('plugins.flutter.io/local_auth'),
      (call) async =>
          call.method == 'getAvailableBiometrics' ? <String>[] : false,
    );
    late ServerSession session;
    late AppSettings settings;
    await tester.runAsync(() async {
      session = await ServerSession.memory(baseUrl: 'http://x:8095');
      settings = await AppSettings.load();
    });
    final api = _Api(session);
    final lock = PrivateLock(api);
    OpImage.debugProvider = (_) => const AssetImage('missing');
    final nav = GlobalKey<NavigatorState>();
    lock.onLocked = () => nav.currentState?.popUntil((r) => r.isFirst);
    await tester.pumpWidget(
      AppFrame(
        navigatorKey: nav,
        scope: (api: api, session: session, lock: lock, settings: settings),
        home: AppShell(onSignOut: () async {}),
      ),
    );
    await settle(tester);
    expect(find.textContaining('解锁后显示'), findsOneWidget);

    // First time: create a PIN (twice), which also unlocks.
    await tester.tap(find.textContaining('解锁后显示'));
    await settle(tester);
    expect(find.text('设置私密库 PIN'), findsOneWidget);
    await typePin(tester, '1234');
    expect(find.text('再输入一次'), findsOneWidget);
    await typePin(tester, '1234');
    expect(tester.takeException(), isNull);
    expect(lock.unlocked, isTrue, reason: 'unlocked after creating the PIN');
    expect(find.text('私密 A'), findsOneWidget, reason: 'private row on home');
    expect(secureCalls, [true]);

    // Lock, then unlock with the PIN.
    lock.lock();
    await settle(tester);
    expect(find.text('私密 A'), findsNothing);
    await tester.tap(find.textContaining('解锁后显示'));
    await settle(tester);
    expect(find.text('解锁私密库'), findsOneWidget);
    await typePin(tester, '9999');
    expect(find.textContaining('PIN 不对'), findsOneWidget);
    await typePin(tester, '1234');
    expect(lock.unlocked, isTrue, reason: 'unlocked with the PIN');
    expect(find.text('私密 A'), findsOneWidget);
    expect(api.unlocks, 2);

    // A short pause (system dialog) keeps it unlocked; a real trip to the
    // background locks.
    tester.binding.handleAppLifecycleStateChanged(AppLifecycleState.inactive);
    tester.binding.handleAppLifecycleStateChanged(AppLifecycleState.hidden);
    tester.binding.handleAppLifecycleStateChanged(AppLifecycleState.paused);
    await tester.pump(const Duration(milliseconds: 500));
    tester.binding.handleAppLifecycleStateChanged(AppLifecycleState.hidden);
    tester.binding.handleAppLifecycleStateChanged(AppLifecycleState.inactive);
    tester.binding.handleAppLifecycleStateChanged(AppLifecycleState.resumed);
    await tester.pump(const Duration(seconds: 3));
    expect(lock.unlocked, isTrue, reason: 'brief pause keeps it unlocked');
    tester.binding.handleAppLifecycleStateChanged(AppLifecycleState.inactive);
    tester.binding.handleAppLifecycleStateChanged(AppLifecycleState.hidden);
    tester.binding.handleAppLifecycleStateChanged(AppLifecycleState.paused);
    await tester.pump(const Duration(seconds: 3));
    expect(lock.unlocked, isFalse, reason: 'background locks');
    expect(lock.lastLockReason, isNotNull);
    tester.binding.handleAppLifecycleStateChanged(AppLifecycleState.hidden);
    tester.binding.handleAppLifecycleStateChanged(AppLifecycleState.inactive);
    tester.binding.handleAppLifecycleStateChanged(AppLifecycleState.resumed);
    await settle(tester);
    expect(find.text('私密 A'), findsNothing);
    lock.dispose();
  });

  test('an old 6-digit PIN is dropped', () async {
    TestWidgetsFlutterBinding.ensureInitialized();
    SharedPreferences.setMockInitialValues({});
    FlutterSecureStorage.setMockInitialValues({'private.pin': 'salt:hash'});
    final api = _Api(await ServerSession.memory(baseUrl: 'http://x:8095'));
    final lock = PrivateLock(api);
    expect(await lock.hasPin(), isFalse);
    expect(lock.pinWasReset, isTrue);
    expect(await const FlutterSecureStorage().read(key: 'private.pin'), isNull);
    await lock.setPin('1234');
    expect(await lock.hasPin(), isTrue);
    expect(await lock.checkPin('1234'), isTrue);
    expect(await lock.checkPin('123456'), isFalse);
    lock.dispose();
  });
}
