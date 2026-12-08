import 'dart:async';

import 'package:flutter/material.dart';

import '../models/models.dart';
import '../services/api_client.dart';
import '../services/session.dart';
import '../widgets/message_bubble.dart';

/// One conversation: polls for new messages every 2 seconds and shows them
/// in a Material 3 chat layout.
class ChatScreen extends StatefulWidget {
  const ChatScreen({
    super.key,
    required this.conversationId,
    required this.title,
  });

  final String conversationId;
  final String title;

  @override
  State<ChatScreen> createState() => _ChatScreenState();
}

class _ChatScreenState extends State<ChatScreen> {
  final _api = ApiClient.instance;
  final _composerController = TextEditingController();
  Timer? _timer;
  List<ChatMessage> _messages = [];
  bool _loading = true;
  bool _sending = false;
  String? _error;

  @override
  void initState() {
    super.initState();
    _loadInitial();
    _timer = Timer.periodic(const Duration(seconds: 2), (_) => _poll());
  }

  @override
  void dispose() {
    _timer?.cancel();
    _composerController.dispose();
    super.dispose();
  }

  Future<void> _loadInitial() async {
    try {
      final messages = await _api.messages(widget.conversationId);
      if (!mounted) return;
      setState(() {
        _messages = messages;
        _error = null;
      });
    } on ApiException catch (e) {
      if (!mounted) return;
      setState(() => _error = e.message);
    } finally {
      if (mounted) setState(() => _loading = false);
    }
  }

  /// Fetch only messages newer than the newest one we already have.
  Future<void> _poll() async {
    if (_messages.isEmpty) {
      if (!_loading && _error == null) _loadInitial();
      return;
    }
    try {
      final newMessages = await _api.messages(
        widget.conversationId,
        afterMs: _messages.last.createdAtMs,
      );
      if (newMessages.isEmpty || !mounted) return;
      final knownIds = _messages.map((m) => m.id).toSet();
      final fresh =
          newMessages.where((m) => !knownIds.contains(m.id)).toList();
      if (fresh.isEmpty) return;
      setState(() => _messages = [..._messages, ...fresh]);
    } catch (_) {
      // transient network error — the next poll will retry
    }
  }

  Future<void> _send() async {
    final text = _composerController.text.trim();
    if (text.isEmpty || _sending) return;
    setState(() => _sending = true);
    try {
      final message = await _api.send(widget.conversationId, text);
      _composerController.clear();
      if (!mounted) return;
      final knownIds = _messages.map((m) => m.id).toSet();
      if (!knownIds.contains(message.id)) {
        setState(() => _messages = [..._messages, message]);
      }
    } on ApiException catch (e) {
      if (!mounted) return;
      ScaffoldMessenger.of(context)
          .showSnackBar(SnackBar(content: Text('Could not send: ${e.message}')));
    } finally {
      if (mounted) setState(() => _sending = false);
    }
  }

  @override
  Widget build(BuildContext context) {
    final colorScheme = Theme.of(context).colorScheme;
    final myId = Session.instance.userId;

    return Scaffold(
      appBar: AppBar(
        title: Row(
          children: [
            CircleAvatar(
              radius: 18,
              backgroundColor: colorScheme.secondaryContainer,
              foregroundColor: colorScheme.onSecondaryContainer,
              child: Text(
                widget.title.characters.isEmpty
                    ? '?'
                    : widget.title.characters.first.toUpperCase(),
              ),
            ),
            const SizedBox(width: 12),
            Expanded(
              child: Text(
                widget.title,
                maxLines: 1,
                overflow: TextOverflow.ellipsis,
              ),
            ),
          ],
        ),
      ),
      body: Column(
        children: [
          Expanded(child: _buildMessageList(colorScheme, myId)),
          SafeArea(
            child: Padding(
              padding: const EdgeInsets.fromLTRB(12, 4, 12, 8),
              child: Row(
                crossAxisAlignment: CrossAxisAlignment.end,
                children: [
                  Expanded(
                    child: TextField(
                      controller: _composerController,
                      minLines: 1,
                      maxLines: 5,
                      textInputAction: TextInputAction.newline,
                      decoration: InputDecoration(
                        hintText: 'Message',
                        filled: true,
                        fillColor: colorScheme.surfaceContainerHighest,
                        border: OutlineInputBorder(
                          borderRadius: BorderRadius.circular(24),
                          borderSide: BorderSide.none,
                        ),
                        contentPadding: const EdgeInsets.symmetric(
                          horizontal: 16,
                          vertical: 10,
                        ),
                      ),
                      onSubmitted: (_) => _send(),
                    ),
                  ),
                  const SizedBox(width: 8),
                  IconButton.filled(
                    onPressed: _sending ? null : _send,
                    tooltip: 'Send',
                    icon: _sending
                        ? const SizedBox(
                            height: 18,
                            width: 18,
                            child: CircularProgressIndicator(strokeWidth: 2),
                          )
                        : const Icon(Icons.send_rounded),
                  ),
                ],
              ),
            ),
          ),
        ],
      ),
    );
  }

  Widget _buildMessageList(ColorScheme colorScheme, String? myId) {
    if (_loading) {
      return const Center(child: CircularProgressIndicator());
    }
    if (_error != null) {
      return Center(
        child: Padding(
          padding: const EdgeInsets.all(24),
          child: Text(
            'Cannot load messages:\n$_error',
            textAlign: TextAlign.center,
          ),
        ),
      );
    }
    if (_messages.isEmpty) {
      return Center(
        child: Text(
          'Say hi!',
          style: Theme.of(context).textTheme.bodyLarge?.copyWith(
                color: colorScheme.onSurfaceVariant,
              ),
        ),
      );
    }
    // Newest message at the bottom of the viewport.
    return ListView.builder(
      reverse: true,
      padding: const EdgeInsets.symmetric(horizontal: 12, vertical: 16),
      itemCount: _messages.length,
      itemBuilder: (context, index) {
        final message = _messages[_messages.length - 1 - index];
        final isMine = message.senderId == myId;
        return MessageBubble(
          key: ValueKey(message.id),
          content: message.content,
          time: DateTime.fromMillisecondsSinceEpoch(
            message.createdAtMs,
            isUtc: true,
          ).toLocal(),
          isMine: isMine,
        );
      },
    );
  }
}
