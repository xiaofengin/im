import 'dart:async';
import 'dart:io' show Platform;

import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:im_flutter_sdk/im_flutter_sdk.dart';

void main() {
  WidgetsFlutterBinding.ensureInitialized();
  runApp(const ImExampleApp());
}

String get _defaultWs => Platform.isAndroid ? 'ws://10.0.2.2:18082/ws' : 'ws://127.0.0.1:18082/ws';
String get _defaultApi => Platform.isAndroid ? 'http://10.0.2.2:18094' : 'http://127.0.0.1:18094';

class ImExampleApp extends StatefulWidget {
  const ImExampleApp({super.key});

  @override
  State<ImExampleApp> createState() => _ImExampleAppState();
}

class _ImExampleAppState extends State<ImExampleApp> {
  ImSdkClient? _client;
  String _uid = '';
  final _wsCtrl = TextEditingController(
      text: const String.fromEnvironment('DEMO_WS', defaultValue: ''));
  final _apiCtrl = TextEditingController(
      text: const String.fromEnvironment('DEMO_API', defaultValue: ''));
  final _uidCtrl = TextEditingController(
      text: const String.fromEnvironment('DEMO_UID', defaultValue: 'demoalice'));
  final _tokenCtrl = TextEditingController(
      text: const String.fromEnvironment('DEMO_TOKEN', defaultValue: ''));
  String _status = '';
  bool _loggedIn = false;
  bool _busy = false;

  @override
  void initState() {
    super.initState();
    if (_wsCtrl.text.isEmpty) _wsCtrl.text = _defaultWs;
    if (_apiCtrl.text.isEmpty) _apiCtrl.text = _defaultApi;
    if (const String.fromEnvironment('DEMO_AUTO_LOGIN', defaultValue: '') == 'true') {
      WidgetsBinding.instance.addPostFrameCallback((_) => _doLogin());
    }
  }

  Future<void> _doLogin() async {
    if (_busy) return;
    setState(() {
      _busy = true;
      _status = '登录中...';
    });
    try {
      final client = ImSdkClient();
      await client.configure([_wsCtrl.text.trim()], apiUrl: _apiCtrl.text.trim());
      await client.login(_uidCtrl.text.trim(), _tokenCtrl.text.trim());
      setState(() {
        _client = client;
        _uid = _uidCtrl.text.trim();
        _loggedIn = true;
        _status = '';
      });
    } catch (e) {
      setState(() => _status = '登录失败：$e');
    } finally {
      if (mounted) setState(() => _busy = false);
    }
  }

  @override
  void dispose() {
    _client?.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    return MaterialApp(
      title: 'IM Flutter 示例',
      home: _loggedIn && _client != null
          ? ConversationListPage(client: _client!, uid: _uid, onLogout: () async {
              await _client?.logout();
              _client?.dispose();
              setState(() => _loggedIn = false);
            })
          : Scaffold(
              appBar: AppBar(title: const Text('IM Flutter 登录')),
              body: Padding(
                padding: const EdgeInsets.all(16),
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.stretch,
                  children: [
                    TextField(controller: _wsCtrl, decoration: const InputDecoration(labelText: 'WebSocket 地址')),
                    TextField(controller: _apiCtrl, decoration: const InputDecoration(labelText: 'REST API 地址')),
                    TextField(controller: _uidCtrl, decoration: const InputDecoration(labelText: '用户 UID')),
                    TextField(controller: _tokenCtrl, decoration: const InputDecoration(labelText: '用户 JWT')),
                    const SizedBox(height: 16),
                    ElevatedButton(onPressed: _busy ? null : _doLogin, child: const Text('登录')),
                    const SizedBox(height: 12),
                    Text(_status, style: const TextStyle(color: Colors.red)),
                  ],
                ),
              ),
            ),
    );
  }
}

class ConversationListPage extends StatefulWidget {
  const ConversationListPage({super.key, required this.client, required this.uid, required this.onLogout});
  final ImSdkClient client;
  final String uid;
  final Future<void> Function() onLogout;

  @override
  State<ConversationListPage> createState() => _ConversationListPageState();
}

class _ConversationListPageState extends State<ConversationListPage> {
  List<Conversation> _items = [];
  String _status = '';
  final _searchCtrl = TextEditingController();
  List<Message> _searchHits = [];
  StreamSubscription<Event>? _sub;

  @override
  void initState() {
    super.initState();
    _refresh();
    final openCid = const String.fromEnvironment('DEMO_OPEN_CID', defaultValue: '');
    if (openCid.isNotEmpty) {
      WidgetsBinding.instance.addPostFrameCallback((_) {
        if (!mounted) return;
        final autoText = const String.fromEnvironment('DEMO_AUTO_SEND', defaultValue: '');
        Navigator.of(context).push(MaterialPageRoute(
          builder: (_) => ChatPage(client: widget.client, cid: openCid, uid: widget.uid, title: openCid, initialDraft: autoText, autoSend: autoText.isNotEmpty),
        ));
      });
    }
    _sub = widget.client.events.listen((ev) {
      if (ev.type == EventType.EVENT_MESSAGE_NEW || ev.type == EventType.EVENT_CHANNEL_CREATED) _refresh();
    });
  }

  @override
  void dispose() {
    _sub?.cancel();
    super.dispose();
  }

  Future<void> _refresh() async {
    try {
      final page = await widget.client.getConversations(limit: 100);
      if (mounted) setState(() => _items = page.conversations);
    } catch (e) {
      if (mounted) setState(() => _status = '刷新失败：$e');
    }
  }

  Future<void> _newSingle() async {
    final peer = await _prompt('对方 UID');
    if (peer == null || peer.isEmpty) return;
    try {
      final conv = await widget.client.createConversation(peer);
      await _refresh();
      _open(conv.cid, peer);
    } catch (e) {
      setState(() => _status = '建会话失败：$e');
    }
  }

  Future<void> _newGroup() async {
    final name = await _prompt('群名');
    if (name == null || name.isEmpty) return;
    try {
      await widget.client.createGroup(name, const []);
      await _refresh();
    } catch (e) {
      setState(() => _status = '建群失败：$e');
    }
  }

  Future<String?> _prompt(String label) {
    final ctrl = TextEditingController();
    return showDialog<String>(
      context: context,
      builder: (ctx) => AlertDialog(
        title: Text(label),
        content: TextField(controller: ctrl),
        actions: [
          TextButton(onPressed: () => Navigator.pop(ctx), child: const Text('取消')),
          ElevatedButton(onPressed: () => Navigator.pop(ctx, ctrl.text.trim()), child: const Text('确定')),
        ],
      ),
    );
  }

  void _open(String cid, String title) {
    Navigator.of(context).push(MaterialPageRoute(
      builder: (_) => ChatPage(client: widget.client, cid: cid, uid: widget.uid, title: title),
    ));
  }

  @override
  Widget build(BuildContext context) {
    return Scaffold(
      appBar: AppBar(
        title: const Text('会话列表'),
        actions: [
          IconButton(onPressed: _newSingle, icon: const Icon(Icons.person_add), tooltip: '单聊'),
          IconButton(onPressed: _newGroup, icon: const Icon(Icons.group_add), tooltip: '建群'),
          IconButton(onPressed: () => widget.onLogout(), icon: const Icon(Icons.logout), tooltip: '退出'),
        ],
      ),
      body: Column(
        children: [
          Padding(
            padding: const EdgeInsets.all(8),
            child: Row(children: [
              Expanded(child: TextField(controller: _searchCtrl, decoration: const InputDecoration(hintText: '本地搜索消息'))),
              TextButton(onPressed: () async {
                final r = await widget.client.searchLocal(_searchCtrl.text.trim());
                setState(() => _searchHits = r.messages);
              }, child: const Text('搜索')),
            ]),
          ),
          if (_status.isNotEmpty) Text(_status, style: const TextStyle(color: Colors.red, fontSize: 12)),
          if (_searchHits.isNotEmpty)
            Padding(padding: const EdgeInsets.all(8), child: Text('搜索命中 ${_searchHits.length} 条')),
          Expanded(
            child: ListView.builder(
              itemCount: _items.length,
              itemBuilder: (ctx, i) {
                final c = _items[i];
                return ListTile(
                  title: Text(c.name.isEmpty ? (c.peerUid.isEmpty ? c.cid : c.peerUid) : c.name),
                  subtitle: Text(c.notice.isNotEmpty ? c.notice : c.cid, maxLines: 1, overflow: TextOverflow.ellipsis),
                  trailing: c.unreadCount > 0 ? Badge(label: Text('${c.unreadCount}')) : null,
                  onTap: () => _open(c.cid, c.peerUid.isEmpty ? c.name : c.peerUid),
                );
              },
            ),
          ),
        ],
      ),
    );
  }
}

class ChatPage extends StatefulWidget {
  const ChatPage({super.key, required this.client, required this.cid, required this.uid, required this.title, this.initialDraft = '', this.autoSend = false});
  final ImSdkClient client;
  final String cid;
  final String uid;
  final String title;
  final String initialDraft;
  final bool autoSend;

  @override
  State<ChatPage> createState() => _ChatPageState();
}

class _ChatPageState extends State<ChatPage> {
  List<Message> _messages = [];
  final _input = TextEditingController();
  String _status = '';
  StreamSubscription<Event>? _sub;

  @override
  void initState() {
    super.initState();
    if (widget.initialDraft.isNotEmpty) _input.text = widget.initialDraft;
    _load();
    if (widget.autoSend) _send();
    _sub = widget.client.events.listen((ev) {
      if (ev.cid == widget.cid) _load();
    });
  }

  @override
  void dispose() {
    _sub?.cancel();
    super.dispose();
  }

  Future<void> _load() async {
    try {
      await widget.client.getMessagesRemote(widget.cid, direction: 1, limit: 100);
    } catch (_) {}
    try {
      final local = await widget.client.getMessagesLocal(widget.cid, direction: 1, limit: 100);
      final list = List<Message>.from(local.messages)..sort((a, b) => a.seq.compareTo(b.seq));
      if (mounted) setState(() => _messages = list);
    } catch (e) {
      if (mounted) setState(() => _status = '加载失败：$e');
    }
  }

  Future<void> _send() async {
    final text = _input.text.trim();
    if (text.isEmpty) return;
    setState(() => _status = '发送中...');
    try {
      await widget.client.sendText(widget.cid, text);
      if (mounted) setState(() => _status = '已发送');
      _input.clear();
      await _load();
    } on PlatformException catch (e) {
      if (mounted) setState(() => _status = '发送失败(${e.code})：${e.message}');
    } catch (e) {
      if (mounted) setState(() => _status = '发送异常：$e');
    }
  }

  @override
  Widget build(BuildContext context) {
    return Scaffold(
      appBar: AppBar(title: Text(widget.title)),
      body: Column(
        children: [
          if (_status.isNotEmpty) Padding(padding: const EdgeInsets.all(4), child: Text(_status, style: const TextStyle(fontSize: 12))),
          Expanded(
            child: ListView.builder(
              itemCount: _messages.length,
              itemBuilder: (ctx, i) {
                final m = _messages[i];
                final mine = m.senderUid == widget.uid;
                final text = m.type == MsgType.MSG_TEXT
                    ? TextContent.fromBuffer(m.content).text
                    : '[类型 ${m.type}]';
                return Align(
                  alignment: mine ? Alignment.centerRight : Alignment.centerLeft,
                  child: Container(
                    margin: const EdgeInsets.symmetric(horizontal: 10, vertical: 4),
                    padding: const EdgeInsets.all(10),
                    decoration: BoxDecoration(
                      color: mine ? Colors.green.shade100 : Colors.grey.shade200,
                      borderRadius: BorderRadius.circular(10),
                    ),
                    child: Text(m.status == MsgStatus.MSG_STATUS_RECALLED ? '[已撤回]' : text),
                  ),
                );
              },
            ),
          ),
          Row(children: [
            Expanded(child: TextField(controller: _input, decoration: const InputDecoration(hintText: '输入消息'))),
            TextButton(onPressed: _send, child: const Text('发送')),
          ]),
        ],
      ),
    );
  }
}
