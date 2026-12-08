// Kept as widget_test.dart so `flutter create` (run by CI) does not add its
// default template test, which references a MyApp class this project does
// not have.
import 'package:flutter_chat/models/models.dart';
import 'package:flutter_test/flutter_test.dart';

void main() {
  test('ChatMessage parses the server JSON shape', () {
    final message = ChatMessage.fromMap({
      'id': 'msg1',
      'conversation_id': 'conv1',
      'sender_id': 'user1',
      'content': 'hello',
      'created_at_ms': 1700000000000,
    });

    expect(message.id, 'msg1');
    expect(message.conversationId, 'conv1');
    expect(message.senderId, 'user1');
    expect(message.content, 'hello');
    expect(message.createdAtMs, 1700000000000);
  });

  test('Conversation parses a chat with no messages yet', () {
    final conversation = Conversation.fromMap({
      'id': 'conv1',
      'is_group': false,
      'title': 'Alex',
    });

    expect(conversation.id, 'conv1');
    expect(conversation.isGroup, isFalse);
    expect(conversation.title, 'Alex');
    expect(conversation.lastMessage, isNull);
    expect(conversation.lastMessageMs, 0);
  });
}
