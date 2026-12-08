import 'package:flutter/material.dart';
import 'package:dynamic_color/dynamic_color.dart';

import 'screens/auth_screen.dart';
import 'screens/conversations_screen.dart';
import 'screens/server_setup_screen.dart';
import 'services/session.dart';

Future<void> main() async {
  WidgetsFlutterBinding.ensureInitialized();
  await Session.instance.load();
  runApp(const ChatApp());
}

/// Material 3 with dynamic color: on Android 12+ the app takes its palette
/// from the user's wallpaper (Material You); elsewhere a Google-blue seed.
class ChatApp extends StatelessWidget {
  const ChatApp({super.key});

  @override
  Widget build(BuildContext context) {
    return DynamicColorBuilder(
      builder: (ColorScheme? lightDynamic, ColorScheme? darkDynamic) {
        final lightScheme = lightDynamic ??
            ColorScheme.fromSeed(seedColor: const Color(0xFF4285F4));
        final darkScheme = darkDynamic ??
            ColorScheme.fromSeed(
              seedColor: const Color(0xFF4285F4),
              brightness: Brightness.dark,
            );
        return MaterialApp(
          title: 'Friends Chat',
          debugShowCheckedModeBanner: false,
          theme: ThemeData(useMaterial3: true, colorScheme: lightScheme),
          darkTheme: ThemeData(useMaterial3: true, colorScheme: darkScheme),
          home: const Root(),
        );
      },
    );
  }
}

/// Decides which screen to show, based on what's configured so far:
///   1. no server URL  -> server setup
///   2. no login token -> sign in / register
///   3. otherwise      -> chat list
class Root extends StatelessWidget {
  const Root({super.key});

  @override
  Widget build(BuildContext context) {
    return AnimatedBuilder(
      animation: Session.instance,
      builder: (context, _) {
        final session = Session.instance;
        if (!session.hasServer) return const ServerSetupScreen();
        if (!session.isSignedIn) return const AuthScreen();
        return const ConversationsScreen();
      },
    );
  }
}
