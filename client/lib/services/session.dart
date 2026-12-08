import 'package:flutter/material.dart';
import 'package:shared_preferences/shared_preferences.dart';

import '../models/models.dart';
import 'api_client.dart';

/// Holds everything that survives app restarts (server URL, login token)
/// and tells the UI when it changes. Screens listen to this.
class Session extends ChangeNotifier {
  static final Session instance = Session._();
  Session._();

  String? serverUrl;
  String? token;
  String? userId;
  String? username;
  String? displayName;

  bool get hasServer => serverUrl != null && serverUrl!.trim().isNotEmpty;
  bool get isSignedIn => token != null && token!.isNotEmpty;
  String get baseUrl => serverUrl!.trim().replaceAll(RegExp(r'/+$'), '');

  Future<void> load() async {
    final prefs = await SharedPreferences.getInstance();
    serverUrl = prefs.getString('server_url');
    token = prefs.getString('token');
    userId = prefs.getString('user_id');
    username = prefs.getString('username');
    displayName = prefs.getString('display_name');
  }

  Future<void> _persist() async {
    final prefs = await SharedPreferences.getInstance();
    if (serverUrl == null) {
      await prefs.remove('server_url');
    } else {
      await prefs.setString('server_url', serverUrl!);
    }
    if (token == null) {
      await prefs.remove('token');
    } else {
      await prefs.setString('token', token!);
    }
    await prefs.setString('user_id', userId ?? '');
    await prefs.setString('username', username ?? '');
    await prefs.setString('display_name', displayName ?? '');
  }

  Future<void> setServer(String url) async {
    serverUrl = url.trim();
    await _persist();
    notifyListeners();
  }

  Future<void> setAuth(AuthResult auth) async {
    token = auth.token;
    userId = auth.userId;
    username = auth.username;
    displayName = auth.displayName;
    await _persist();
    notifyListeners();
  }

  /// Best-effort server logout, then wipe the local session.
  Future<void> signOut() async {
    try {
      await ApiClient.instance.logout();
    } catch (_) {
      // server unreachable — still clear the local session
    }
    token = null;
    userId = null;
    username = null;
    displayName = null;
    await _persist();
    notifyListeners();
  }

  Future<void> clearServer() async {
    serverUrl = null;
    token = null;
    userId = null;
    username = null;
    displayName = null;
    await _persist();
    notifyListeners();
  }
}
