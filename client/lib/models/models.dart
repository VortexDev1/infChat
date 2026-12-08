/// Data classes matching the friends-chat server's JSON responses.
library models;

class AuthResult {
  final String token;
  final String userId;
  final String username;
  final String displayName;

  const AuthResult({
    required this.token,
    required this.userId,
    required this.username,
    required this.displayName,
  });

  factory AuthResult.fromMap(Map<String, dynamic> map) => AuthResult(
        token: map['token'] as String,
        userId: map['user_id'] as String,
        username: map['username'] as String,
        displayName: map['display_name'] as String? ?? '',
      );
}

/// One chat in the list screen.
class Conversation {
  final String id;
  final bool isGroup;
  final String title;
  final String? otherDisplayName;
  final String? lastMessage;
  final int lastMessageMs;

  const Conversation({
    required this.id,
    required this.isGroup,
    required this.title,
    this.otherDisplayName,
    this.lastMessage,
    this.lastMessageMs = 0,
  });

  factory Conversation.fromMap(Map<String, dynamic> map) => Conversation(
        id: map['id'] as String,
        isGroup: (map['is_group'] as bool?) ?? false,
        title: (map['title'] as String?) ?? 'Chat',
        otherDisplayName: map['other_display_name'] as String?,
        lastMessage: map['last_message'] as String?,
        lastMessageMs: (map['last_message_ms'] as num?)?.toInt() ?? 0,
      );
}

/// A single message.
class ChatMessage {
  final String id;
  final String conversationId;
  final String senderId;
  final String content;
  final int createdAtMs;

  const ChatMessage({
    required this.id,
    required this.conversationId,
    required this.senderId,
    required this.content,
    required this.createdAtMs,
  });

  factory ChatMessage.fromMap(Map<String, dynamic> map) => ChatMessage(
        id: map['id'] as String,
        conversationId: map['conversation_id'] as String,
        senderId: map['sender_id'] as String,
        content: map['content'] as String,
        createdAtMs: (map['created_at_ms'] as num).toInt(),
      );
}
