import 'dart:async';
import 'dart:convert';

import 'package:http/http.dart' as http;

import '../models/models.dart';
import 'session.dart';

/// Errors with a human-readable message (from the server or the network).
class ApiException implements Exception {
  final String message;
  ApiException(this.message);
  @override
  String toString() => message;
}

class ApiClient {
  static final ApiClient instance = ApiClient._();
  ApiClient._();

  final http.Client _http = http.Client();
  Session get _session => Session.instance;

  /// Returns the decoded JSON (object or array) from the server.
  Future<dynamic> _send(
    String method,
    String path, {
    Map<String, dynamic>? body,
    Map<String, String>? query,
    bool auth = true,
  }) async {
    if (!_session.hasServer) {
      throw ApiException('No server configured');
    }
    var uri = Uri.parse('${_session.baseUrl}$path');
    if (query != null) {
      uri = uri.replace(queryParameters: query);
    }
    final headers = <String, String>{'Content-Type': 'application/json'};
    if (auth && _session.token != null) {
      headers['Authorization'] = 'Bearer ${_session.token}';
    }

    http.Response response;
    try {
      final request = http.Request(method, uri)..headers.addAll(headers);
      if (body != null) {
        request.body = jsonEncode(body);
      }
      response =
          await _http.send(request).then(http.Response.fromStream).timeout(
                const Duration(seconds: 15),
                onTimeout: () => throw ApiException(
                    'Server took too long to respond — check the URL and '
                    'that the server is running'),
              );
    } on ApiException {
      rethrow;
    } catch (e) {
      throw ApiException('Cannot reach server: $e');
    }

    dynamic decoded;
    try {
      decoded = jsonDecode(response.body);
    } catch (_) {
      throw ApiException(
          'Server sent an unexpected response (HTTP ${response.statusCode})');
    }
    if (response.statusCode >= 400) {
      final message = decoded is Map ? decoded['error'] as String? : null;
      throw ApiException(message ?? 'Error HTTP ${response.statusCode}');
    }
    return decoded;
  }

  // ------------------------------------------------------------
  // API calls
  // ------------------------------------------------------------

  /// Quick connectivity test used by the server setup screen.
  Future<void> checkServer(String rawUrl) async {
    final url = rawUrl.trim().replaceAll(RegExp(r'/+$'), '');
    try {
      final response = await _http
          .get(Uri.parse('$url/api/health'))
          .timeout(const Duration(seconds: 10));
      final decoded = jsonDecode(response.body) as Map<String, dynamic>;
      if (decoded['ok'] != true || decoded['service'] != 'friends-chat') {
        throw ApiException(
            'That address answered, but it is not a friends-chat server');
      }
    } on ApiException {
      rethrow;
    } catch (e) {
      throw ApiException('Cannot reach server at $url — check the address '
          'and that the server is running');
    }
  }

  Future<AuthResult> register(
      String username, String password, String displayName) async {
    final data = await _send('POST', '/api/register', auth: false, body: {
      'username': username,
      'password': password,
      'display_name': displayName,
    });
    return AuthResult.fromMap(data);
  }

  Future<AuthResult> login(String username, String password) async {
    final data = await _send('POST', '/api/login', auth: false, body: {
      'username': username,
      'password': password,
    });
    return AuthResult.fromMap(data);
  }

  Future<void> logout() async {
    await _send('POST', '/api/logout');
  }

  Future<List<Conversation>> conversations() async {
    final data = await _send('GET', '/api/conversations');
    final list = data as List<dynamic>;
    return list
        .map((row) => Conversation.fromMap(Map<String, dynamic>.from(row as Map)))
        .toList();
  }

  /// Finds the user and returns the conversation id (reuses existing chat).
  Future<String> openChat(String username) async {
    final data = await _send('POST', '/api/conversations',
        body: {'username': username.trim()});
    return data['id'] as String;
  }

  /// Messages of a conversation. With [afterMs] only the newer ones.
  Future<List<ChatMessage>> messages(String conversationId,
      {int? afterMs}) async {
    final query = <String, String>{'conversation_id': conversationId};
    if (afterMs != null) query['after'] = '$afterMs';
    final data = await _send('GET', '/api/messages', query: query);
    final list = (data as List<dynamic>?) ?? const <dynamic>[];
    return list
        .map((row) => ChatMessage.fromMap(Map<String, dynamic>.from(row as Map)))
        .toList();
  }

  Future<ChatMessage> send(String conversationId, String content) async {
    final data = await _send('POST', '/api/messages', body: {
      'conversation_id': conversationId,
      'content': content,
    });
    return ChatMessage.fromMap(data);
  }
}
