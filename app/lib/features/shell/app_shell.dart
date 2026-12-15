import 'package:flutter/material.dart';

import '../../design/tokens.dart';
import '../home/home_page.dart';
import '../library/libraries_page.dart';
import '../search/search_page.dart';
import '../settings/settings_page.dart';

/// Bottom navigation on phones, a navigation rail on wide screens.
class AppShell extends StatefulWidget {
  const AppShell({super.key, required this.onSignOut});
  final Future<void> Function() onSignOut;

  @override
  State<AppShell> createState() => _AppShellState();
}

class _AppShellState extends State<AppShell> {
  int _tab = 0;
  final _searchFocus = FocusNode();

  static const _items = [
    (Icons.home_outlined, Icons.home, '首页'),
    (Icons.video_library_outlined, Icons.video_library, '片库'),
    (Icons.search, Icons.search, '搜索'),
    (Icons.settings_outlined, Icons.settings, '设置'),
  ];

  @override
  void dispose() {
    _searchFocus.dispose();
    super.dispose();
  }

  void _select(int i) {
    setState(() => _tab = i);
    // The field is offstage until this frame is built.
    if (i == 2) {
      WidgetsBinding.instance.addPostFrameCallback(
        (_) => _searchFocus.requestFocus(),
      );
    }
  }

  @override
  Widget build(BuildContext context) {
    final pages = [
      HomePage(onOpenLibraries: () => _select(1)),
      const LibrariesPage(),
      SearchPage(focusNode: _searchFocus),
      SettingsPage(onSignOut: widget.onSignOut),
    ];
    // Content scrolls under a translucent status bar strip.
    final top = MediaQuery.paddingOf(context).top;
    final body = PopScope(
      canPop: _tab == 0,
      onPopInvokedWithResult: (didPop, _) {
        if (!didPop) _select(0);
      },
      child: Stack(
        children: [
          IndexedStack(index: _tab, children: pages),
          Positioned(
            left: 0,
            right: 0,
            top: 0,
            height: top,
            child: const ColoredBox(color: Color(0xE6000000)),
          ),
        ],
      ),
    );
    final wide = MediaQuery.sizeOf(context).width >= 840;
    if (wide) {
      return Scaffold(
        body: Row(
          children: [
            NavigationRail(
              backgroundColor: OpColors.raise,
              selectedIndex: _tab,
              onDestinationSelected: _select,
              labelType: NavigationRailLabelType.all,
              indicatorColor: OpColors.rule,
              destinations: [
                for (final (icon, sel, label) in _items)
                  NavigationRailDestination(
                    icon: Icon(icon),
                    selectedIcon: Icon(sel),
                    label: Text(label),
                  ),
              ],
            ),
            Expanded(child: body),
          ],
        ),
      );
    }
    return Scaffold(
      body: body,
      bottomNavigationBar: NavigationBar(
        backgroundColor: OpColors.raise,
        indicatorColor: OpColors.rule,
        height: 64,
        selectedIndex: _tab,
        onDestinationSelected: _select,
        labelBehavior: NavigationDestinationLabelBehavior.alwaysShow,
        destinations: [
          for (final (icon, sel, label) in _items)
            NavigationDestination(
              icon: Icon(icon),
              selectedIcon: Icon(sel),
              label: label,
            ),
        ],
      ),
    );
  }
}
