import 'dart:async';

import 'package:flutter/material.dart';
import 'package:flutter/services.dart';

import '../../app_scope.dart';
import '../../core/api/op_api.dart';
import '../../core/private_lock.dart';
import '../../design/tokens.dart';
import '../../design/type.dart';

const pinLength = PrivateLock.pinLength;

/// Unlocks the private libraries: fingerprint/face first, a 4-digit PIN as
/// the fallback. The first time, it asks for a new PIN twice instead.
class UnlockPage extends StatefulWidget {
  const UnlockPage({super.key, this.changePin = false});

  /// Settings → change PIN: verify the old one, then set a new one.
  final bool changePin;

  @override
  State<UnlockPage> createState() => _UnlockPageState();
}

enum _Mode { loading, enter, create, confirm }

class _UnlockPageState extends State<UnlockPage> {
  _Mode _mode = _Mode.loading;
  String _pin = '';
  String _first = '';
  String? _message;
  bool _busy = false;
  int _fails = 0;
  DateTime? _blockedUntil;
  bool _bioAvailable = false;

  @override
  void didChangeDependencies() {
    super.didChangeDependencies();
    if (_mode == _Mode.loading) _init();
  }

  Future<void> _init() async {
    final lock = AppScope.of(context).privateLock;
    final has = await lock.hasPin();
    final bio =
        has &&
        !widget.changePin &&
        await lock.biometricEnabled() &&
        await lock.biometricAvailable();
    if (!mounted) return;
    setState(() {
      _mode = has ? _Mode.enter : _Mode.create;
      _bioAvailable = bio;
      _message = !has && lock.pinWasReset
          ? '私密库 PIN 改成了 4 位，请重新设置。'
          : (has ? lock.lastLockReason : null);
    });
    if (bio) _biometric();
  }

  Future<void> _biometric() async {
    final lock = AppScope.of(context).privateLock;
    final err = await lock.authenticateBiometric();
    if (!mounted) return;
    if (err == null) {
      await _finish();
    } else if (err.isNotEmpty) {
      setState(() => _message = '$err，请输入 PIN。');
    }
  }

  Future<void> _finish() async {
    final lock = AppScope.of(context).privateLock;
    if (widget.changePin) {
      setState(() {
        _mode = _Mode.create;
        _pin = '';
        _message = '输入新的 PIN';
      });
      return;
    }
    setState(() {
      _busy = true;
      _message = '正在解锁…';
    });
    try {
      await lock.unlock();
      if (mounted) Navigator.of(context).pop(true);
    } catch (e) {
      // Any failure must show up here; a silent one leaves the pad stuck.
      if (mounted) {
        setState(() {
          _busy = false;
          _pin = '';
          _message = e is OpException ? e.message : '解锁失败：$e';
        });
      }
    }
  }

  Future<void> _digit(String d) async {
    if (_busy || _pin.length >= pinLength) return;
    final until = _blockedUntil;
    if (until != null && DateTime.now().isBefore(until)) return;
    HapticFeedback.selectionClick();
    setState(() {
      _pin += d;
      if (_mode == _Mode.enter) _message = null;
    });
    if (_pin.length < pinLength) return;
    final lock = AppScope.of(context).privateLock;
    switch (_mode) {
      case _Mode.enter:
        bool ok;
        try {
          ok = await lock.checkPin(_pin);
        } catch (e) {
          setState(() {
            _pin = '';
            _message = '读取 PIN 失败：$e';
          });
          return;
        }
        if (ok) {
          _fails = 0;
          await _finish();
        } else {
          HapticFeedback.heavyImpact();
          _fails++;
          setState(() {
            _pin = '';
            if (_fails >= 5) {
              _blockedUntil = DateTime.now().add(const Duration(seconds: 30));
              _message = 'PIN 错了 5 次，30 秒后再试。';
              _fails = 0;
              Timer(const Duration(seconds: 30), () {
                if (mounted) setState(() => _message = null);
              });
            } else {
              _message = 'PIN 不对，还可以试 ${5 - _fails} 次。';
            }
          });
        }
      case _Mode.create:
        setState(() {
          _first = _pin;
          _pin = '';
          _mode = _Mode.confirm;
          _message = null;
        });
      case _Mode.confirm:
        if (_pin == _first) {
          try {
            await lock.setPin(_pin);
          } catch (e) {
            setState(() {
              _pin = '';
              _first = '';
              _mode = _Mode.create;
              _message = '保存 PIN 失败：$e';
            });
            return;
          }
          if (widget.changePin) {
            if (mounted) Navigator.of(context).pop(true);
            return;
          }
          await _finish();
        } else {
          setState(() {
            _pin = '';
            _first = '';
            _mode = _Mode.create;
            _message = '两次输入的不一样，重新设置。';
          });
        }
      case _Mode.loading:
        break;
    }
  }

  void _backspace() {
    if (_pin.isEmpty) return;
    setState(() => _pin = _pin.substring(0, _pin.length - 1));
  }

  String get _title => switch (_mode) {
    _Mode.create => widget.changePin ? '新的 PIN' : '设置私密库 PIN',
    _Mode.confirm => '再输入一次',
    _ => widget.changePin ? '输入现在的 PIN' : '解锁私密库',
  };

  String get _hint => switch (_mode) {
    _Mode.create => '4 位数字。忘了可以在设置里退出登录后重新设置。',
    _Mode.confirm => '确认新的 PIN。',
    _ => _bioAvailable ? '用指纹或输入 PIN。' : '输入 4 位 PIN。',
  };

  @override
  Widget build(BuildContext context) {
    return Scaffold(
      appBar: AppBar(leading: const CloseButton()),
      body: SafeArea(
        child: _mode == _Mode.loading
            ? const SizedBox.shrink()
            : LayoutBuilder(
                builder: (context, c) => SingleChildScrollView(
                  child: ConstrainedBox(
                    constraints: BoxConstraints(minHeight: c.maxHeight),
                    child: Column(
                      mainAxisAlignment: MainAxisAlignment.spaceEvenly,
                      children: [
                        Column(
                          children: [
                            const Icon(
                              Icons.lock,
                              color: OpColors.seal,
                              size: 32,
                            ),
                            const SizedBox(height: 16),
                            Text(
                              _title,
                              style: OpType.pageTitle.copyWith(fontSize: 25),
                            ),
                            const SizedBox(height: 8),
                            Padding(
                              padding: const EdgeInsets.symmetric(
                                horizontal: 32,
                              ),
                              child: Text(
                                _hint,
                                textAlign: TextAlign.center,
                                style: OpType.meta,
                              ),
                            ),
                            const SizedBox(height: 28),
                            _Dots(filled: _pin.length),
                            SizedBox(
                              height: 44,
                              child: Center(
                                child: Text(
                                  _message ?? '',
                                  textAlign: TextAlign.center,
                                  style: OpType.meta.copyWith(
                                    color: const Color(0xFFE5806B),
                                  ),
                                ),
                              ),
                            ),
                          ],
                        ),
                        _Keypad(
                          onDigit: _digit,
                          onBackspace: _backspace,
                          onBiometric: _mode == _Mode.enter && _bioAvailable
                              ? _biometric
                              : null,
                        ),
                      ],
                    ),
                  ),
                ),
              ),
      ),
    );
  }
}

class _Dots extends StatelessWidget {
  const _Dots({required this.filled});
  final int filled;

  @override
  Widget build(BuildContext context) => Semantics(
    label: '已输入 $filled 位，共 $pinLength 位',
    child: Row(
      mainAxisSize: MainAxisSize.min,
      children: [
        for (var i = 0; i < pinLength; i++)
          Container(
            width: 12,
            height: 12,
            margin: const EdgeInsets.symmetric(horizontal: 8),
            decoration: BoxDecoration(
              shape: BoxShape.circle,
              color: i < filled ? OpColors.screen : Colors.transparent,
              border: Border.all(
                color: i < filled ? OpColors.screen : OpColors.dim,
                width: 1.5,
              ),
            ),
          ),
      ],
    ),
  );
}

class _Keypad extends StatelessWidget {
  const _Keypad({
    required this.onDigit,
    required this.onBackspace,
    this.onBiometric,
  });
  final void Function(String) onDigit;
  final VoidCallback onBackspace;
  final VoidCallback? onBiometric;

  @override
  Widget build(BuildContext context) {
    Widget key(Widget child, VoidCallback? onTap, {String? label}) => SizedBox(
      width: 80,
      height: 72,
      child: Semantics(
        button: true,
        label: label,
        child: InkResponse(
          onTap: onTap,
          radius: 40,
          child: Center(child: child),
        ),
      ),
    );
    Widget digit(String d) => key(
      Text(
        d,
        style: OpType.pageTitle.copyWith(
          fontFamily: OpType.sans,
          fontWeight: FontWeight.w400,
          fontSize: 28,
        ),
      ),
      () => onDigit(d),
      label: d,
    );
    return Padding(
      padding: const EdgeInsets.only(bottom: 16),
      child: Column(
        children: [
          for (final row in const [
            ['1', '2', '3'],
            ['4', '5', '6'],
            ['7', '8', '9'],
          ])
            Row(
              mainAxisAlignment: MainAxisAlignment.center,
              children: [for (final d in row) digit(d)],
            ),
          Row(
            mainAxisAlignment: MainAxisAlignment.center,
            children: [
              key(
                onBiometric == null
                    ? const SizedBox()
                    : const Icon(
                        Icons.fingerprint,
                        size: 30,
                        color: OpColors.screen,
                      ),
                onBiometric,
                label: '用指纹解锁',
              ),
              digit('0'),
              key(
                const Icon(Icons.backspace_outlined, color: OpColors.dim),
                onBackspace,
                label: '删除',
              ),
            ],
          ),
        ],
      ),
    );
  }
}
