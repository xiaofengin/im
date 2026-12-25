package com.xiaofeng.imexample

import android.graphics.Color
import android.os.Bundle
import android.view.ViewGroup
import android.widget.LinearLayout
import android.widget.ScrollView
import android.widget.TextView
import androidx.appcompat.app.AppCompatActivity
import com.xiaofeng.imkit.ProtoWriter
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.Job
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
import org.json.JSONObject
import java.io.File

class SdkToolsActivity : AppCompatActivity() {
    private val scope = CoroutineScope(Dispatchers.Main + Job())
    private lateinit var logView: TextView
    private lateinit var statusLabel: TextView
    private var runningTest = false

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        title = "SDK 工具箱"

        logView = TextView(this).apply {
            textSize = 12f
            setTextColor(Color.parseColor("#111827"))
            setBackgroundColor(Color.parseColor("#F4F5F7"))
            setPadding(dp(10), dp(10), dp(10), dp(10))
            setTextIsSelectable(true)
            text = "点击“一键运行 SDK API 自检”顺序调用大部分 SDK 接口并输出结果。\n"
        }
        statusLabel = text("", 12f).apply { setTextColor(Color.GRAY) }

        val col = vBox().apply { setBackgroundColor(Color.WHITE) }
        col.addView(text("网络 / 生命周期 / 推送 / HTTPDNS 模拟", 16f, true))
        addPairRow(col,
            button("模拟断网 setNetworkState") { doState("断网") { AppSession.client?.setNetworkState(false, 2) } },
            button("恢复网络 setNetworkState") { doState("恢复网络") { AppSession.client?.setNetworkState(true, 1) } })
        addPairRow(col,
            button("切后台 setAppState(false)") { doState("切后台") { AppSession.client?.setAppState(false) } },
            button("切前台 setAppState(true)") { doState("切前台") { AppSession.client?.setAppState(true) } })
        addPairRow(col,
            button("上报测试 pushToken") { reportPushToken() },
            button("清除 pushToken") { clearPushToken() })
        col.addView(statusLabel)
        col.addView(button("一键运行 SDK API 自检") { startSelfTest() })
        col.addView(button("清空日志") { logView.text = "" })
        col.addView(logView)

        setContentView(ScrollView(this).apply { addView(col) })
        if (intent.getBooleanExtra("run_selftest", false)) {
            scope.launch { delay(1200); startSelfTest() }
        }
    }

    private fun addPairRow(parent: LinearLayout, a: android.widget.Button, b: android.widget.Button) {
        parent.addView(hBox().apply {
            addView(a, LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f))
            addView(b, LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f))
        })
    }

    private fun appendLine(line: String) {
        android.util.Log.i("ChatDemoSelfTest", line)
        runOnUiThread {
            logView.text = logView.text.toString() + "\n" + line
        }
    }

    private fun doState(name: String, block: () -> Unit) {
        block()
        statusLabel.text = "已调用：$name，connectionState=${AppSession.client?.connectionState}"
        appendLine("[$name] 已执行")
    }

    private fun reportPushToken() {
        scope.launch {
            try {
                val tok = "demo-android-fcm-${System.currentTimeMillis() % 100000}"
                AppSession.client?.setPushToken(tok, "fcm")
                appendLine("✅ setPushToken fcm token=$tok")
            } catch (e: Exception) { appendLine("❌ setPushToken ${e.message}") }
        }
    }

    private fun clearPushToken() {
        scope.launch {
            try {
                AppSession.client?.setPushToken("", "fcm")
                appendLine("✅ clearPushToken 已清除 fcm token")
            } catch (e: Exception) { appendLine("❌ clearPushToken ${e.message}") }
        }
    }

    private fun startSelfTest() {
        if (runningTest) return
        runningTest = true
        appendLine("\n===== Android SDK API 自检开始 =====")
        scope.launch {
            val client = AppSession.client
            if (client == null) {
                appendLine("未登录")
                runningTest = false
                return@launch
            }
            var ok = 0
            var fail = 0
            val t0 = System.currentTimeMillis()

            suspend fun check(name: String, block: suspend () -> String): Boolean {
                return try {
                    val summary = block()
                    ok++
                    appendLine("✅ $name — $summary")
                    true
                } catch (e: Exception) {
                    fail++
                    appendLine("❌ $name — ${e.message}")
                    false
                }
            }

            check("setDeviceInfo", {
                client.setDeviceInfo(2, "AndroidChatDemo", "1.0", "demo")
                "设备信息已设置"
            })
            // 专用自检机器人账号（imdemo token 接口自动建用户），避免清空/撤回你真实好友的聊天记录
            val botUid = "st_bot_" + AppSession.uid
            try { AppSession.fetchTokenAsync(botUid) } catch (_: Exception) {}
            val peer = botUid
            var testCid = ""
            check("createConversation 创建单聊") {
                val conv = client.createConversation(peer)
                testCid = conv.cid
                "cid=$testCid"
            }

            var firstSeq = 0L
            check("sendText 发送文本") {
                val r = client.sendText(testCid, "Android自检文本-${System.currentTimeMillis()}")
                firstSeq = r.seq
                "seq=${r.seq} clientMsgID=${r.clientMsgID}"
            }
            val idemId = "idem-android-" + System.currentTimeMillis()
            check("sendText 幂等 clientMsgID 重发同 seq") {
                val r1 = client.sendText(testCid, "幂等测试内容", idemId)
                val r2 = client.sendText(testCid, "幂等测试内容", idemId)
                if (r1.seq != r2.seq) throw Exception("seq 不一致 ${r1.seq} vs ${r2.seq}")
                "两次相同 clientMsgID 返回 seq=${r1.seq}"
            }
            check("sendMessage 底层消息接口") {
                val content = ProtoWriter().apply { putString(1, "底层 sendMessage 内容") }.toByteArray()
                "seq=" + client.sendMessage(testCid, 1, content).seq
            }
            if (firstSeq > 0) {
                check("editMessage 编辑消息并验证远端内容") {
                    val content = ProtoWriter().apply { putString(1, "Android已被编辑 ✅") }.toByteArray()
                    client.editMessage(testCid, firstSeq, content)
                    val remote = client.getMessagesRemote(testCid, anchorSeq = 0, direction = 1, limit = 50)
                    if (remote.messages.none { it.seq == firstSeq && it.text == "Android已被编辑 ✅" }) {
                        throw Exception("远端未查到修改后文本")
                    }
                    "编辑后远端文本一致"
                }
                check("getMessagesLocal 本地读取") {
                    val page = client.getMessagesLocal(testCid, direction = 1, limit = 20)
                    "消息数=${page.messages.size} hasMore=${page.hasMore} expired=${page.expired}"
                }
                check("markRead 标记已读") {
                    "已读 seq=" + client.markRead(testCid, firstSeq)
                }
            }
            check("searchLocal 本地搜索") {
                "命中 " + client.searchLocal("Android已被编辑", cid = testCid).size + " 条"
            }
            check("setConversationPinned 置顶切换") {
                client.setConversationPinned(testCid, true)
                client.setConversationPinned(testCid, false)
                "置顶开关切换成功"
            }
            check("setConversationMuted 免打扰切换") {
                client.setConversationMuted(testCid, true)
                client.setConversationMuted(testCid, false)
                "免打扰开关切换成功"
            }
            check("uploadFile 上传文件") {
                val data = "Android uploadFile 测试内容".toByteArray()
                val r = client.uploadFile("android-selftest.txt", "text/plain", data = data, messageType = 5)
                "objectKey=${r.objectKey} size=${r.size}"
            }
            check("sendMessageWithAttachment 附件消息") {
                val data = "Android 附件内容".toByteArray()
                "seq=" + client.sendMessageWithAttachment(testCid, 5, data = data, fileName = "attach.txt", mimeType = "text/plain").seq
            }
            check("recallMessage 撤回消息") {
                val r = client.sendText(testCid, "将被撤回的测试消息")
                client.recallMessage(testCid, r.seq)
                "撤回 seq=${r.seq}"
            }
            check("deleteMessage 删除消息") {
                val r = client.sendText(testCid, "将被删除的测试消息")
                client.deleteMessage(testCid, listOf(r.seq), false)
                "删除 seq=${r.seq}"
            }
            check("clearHistory 清空记录") {
                client.clearHistory(testCid)
                "已清空临时会话记录"
            }

            val allOthers = listOf("demoalice", "demobob", "democarol", "demodave").filter { it != AppSession.uid }
            val members = allOthers.take(2)
            val newMember = allOthers.drop(2).firstOrNull() ?: "demodave"
            var groupCid = ""
            check("createGroup 创建群聊") {
                val g = client.createGroup("Android自检临时群", members, notice = "初始公告", createReqID = "req-" + System.currentTimeMillis())
                groupCid = g.cid
                "cid=$groupCid"
            }
            if (groupCid.isNotEmpty()) {
                check("getGroup / getMembers") {
                    val g = client.getGroup(groupCid)
                    val m = client.getMembers(groupCid, limit = 50)
                    "人数 ${g.memberCount} 拉取成员 ${m.members.size}"
                }
                check("updateGroup 更新群资料") {
                    client.updateGroup(groupCid, name = "Android自检改名群", notice = "新公告", inviteMode = 0)
                    "新群名=" + client.getGroup(groupCid).name
                }
                check("addMembers 添加新成员") {
                    val r = client.addMembers(groupCid, listOf(newMember))
                    if (!r.addedUIDs.contains(newMember)) throw Exception("addedUIDs 未包含 $newMember")
                    "added=${r.addedUIDs}"
                }
                val target = members.firstOrNull() ?: "demobob"
                check("setMemberRole 设为管理员") {
                    client.setMemberRole(groupCid, target, 2)
                    "已将 $target 设为管理员"
                }
                check("muteMember 禁言与解除") {
                    client.muteMember(groupCid, target, 60)
                    client.muteMember(groupCid, target, 0)
                    "禁言/解除成功"
                }
                check("muteAll 全员禁言切换") {
                    client.muteAll(groupCid, true)
                    client.muteAll(groupCid, false)
                    "全员禁言开关成功"
                }
                var gSeq = 0L
                check("sendText 群消息发送") {
                    val r = client.sendText(groupCid, "群自检消息")
                    gSeq = r.seq
                    "群消息 seq=$gSeq"
                }
                check("getReadReceipt 群消息已读回执") {
                    val r = client.getReadReceipt(groupCid, gSeq)
                    "已读 ${r.readCount} / 未读 ${r.unreadCount} readUIDs=${r.readUIDs}"
                }
                check("transferGroup + quitGroup") {
                    val g = client.createGroup("转让退群测试群", listOf(target))
                    client.transferGroup(g.cid, target)
                    client.quitGroup(g.cid)
                    "转让群主给 $target 后自己已退群"
                }
                check("dismissGroup 解散群") {
                    client.dismissGroup(groupCid)
                    "已解散测试群"
                }
            }
            check("getConversations 拉会话列表") {
                "会话数=" + client.getConversations(limit = 50).conversations.size
            }

            val elapsed = (System.currentTimeMillis() - t0) / 1000.0
            val summary = "\n===== 自检完成：通过 $ok，失败 $fail，耗时 ${elapsed}s ====="
            appendLine(summary)
            statusLabel.text = "自检完成：✅$ok ❌$fail"

            try {
                val json = JSONObject().put("okCount", ok).put("failCount", fail).put("log", logView.text.toString())
                File(filesDir, "selftest_result.json").writeText(json.toString())
            } catch (_: Exception) {
            }
            runningTest = false
        }
    }
}
