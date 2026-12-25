package com.xiaofeng.imexample

import android.graphics.Color
import android.os.Bundle
import android.view.ViewGroup
import android.widget.LinearLayout
import android.widget.ScrollView
import androidx.appcompat.app.AlertDialog
import androidx.appcompat.app.AppCompatActivity
import com.xiaofeng.imkit.IMGroupMember
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.Job
import kotlinx.coroutines.launch

class GroupDetailActivity : AppCompatActivity() {
    private val scope = CoroutineScope(Dispatchers.Main + Job())
    private var cid: String = ""
    private lateinit var infoText: android.widget.TextView
    private lateinit var nameEt: android.widget.EditText
    private lateinit var noticeEt: android.widget.EditText
    private lateinit var inviteEt: android.widget.EditText
    private lateinit var addEt: android.widget.EditText
    private lateinit var memberBox: LinearLayout
    private lateinit var statusText: android.widget.TextView

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        cid = intent.getStringExtra("cid") ?: ""
        title = "群管理"

        infoText = text("加载群资料...", 14f).apply { setTextColor(Color.DKGRAY) }
        nameEt = input("群名称")
        noticeEt = input("群公告")
        inviteEt = input("inviteMode（默认 0）", "0")
        addEt = input("添加成员 UID（逗号分隔）")
        statusText = text("", 12f).apply { setTextColor(Color.parseColor("#2563EB")) }
        memberBox = vBox()

        val body = vBox().apply { setBackgroundColor(Color.WHITE) }
        body.addView(rowButtons(listOf(
            button("返回") { finish() } to {},
        )))
        body.addView(infoText)
        body.addView(nameEt)
        body.addView(noticeEt)
        body.addView(inviteEt)
        body.addView(button("保存群资料 updateGroup") {
            runGroupOp("updateGroup") {
                AppSession.client?.updateGroup(cid, nameEt.text.toString().trim(), notice = noticeEt.text.toString(), inviteMode = inviteEt.text.toString().trim().toIntOrNull() ?: 0)
            }
        })
        body.addView(button("切换全员禁言 muteAll") {
            val cur = currentMuteAll
            runGroupOp("muteAll") { AppSession.client?.muteAll(cid, !cur) }
        })
        body.addView(addEt)
        body.addView(button("添加成员 addMembers") {
            val uids = addEt.text.toString().split(",").map { it.trim() }.filter { it.isNotEmpty() }
            if (uids.isEmpty()) return@button
            scope.launch {
                try {
                    val r = AppSession.client?.addMembers(cid, uids)
                    statusText.text = "addMembers added=${r?.addedUIDs} failed=${r?.failedUIDs}"
                    load()
                } catch (e: Exception) { statusText.text = "addMembers 失败：${e.message}" }
            }
        })

        body.addView(text("群成员（点击成员进行管理）", 14f, true))
        body.addView(memberBox)

        val bottomBar = rowButtons(listOf(
            button("转让群主 transferGroup") { promptTransfer() } to {},
            button("退出群聊 quitGroup") { confirmQuit() } to {},
            button("解散群聊 dismissGroup") { confirmDismiss() } to {},
        ))
        body.addView(bottomBar)
        body.addView(statusText)

        setContentView(ScrollView(this).apply { addView(body) })
        load()
    }

    private var currentMuteAll = false

    private fun rowButtons(items: List<Pair<android.widget.Button, () -> Unit>>): LinearLayout =
        hBox().apply {
            items.forEach { (b, _) -> addView(b, LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f)) }
        }

    private fun load() {
        val client = AppSession.client ?: return
        scope.launch {
            try {
                val g = client.getGroup(cid)
                currentMuteAll = g.muteAll
                infoText.text = "cid: ${g.cid}\n群名：${g.name}   人数：${g.memberCount}/${g.maxMembers}\n群主：${g.ownerUID}   全员禁言：${g.muteAll}   inviteMode：${g.inviteMode}\nmemberVersion：${g.memberVersion}"
                nameEt.setText(g.name)
                noticeEt.setText(g.notice)
                inviteEt.setText(g.inviteMode.toString())
                val page = client.getMembers(cid, limit = 200)
                memberBox.removeAllViews()
                for (m in page.members) {
                    val roleText = if (m.role == 3L) "群主" else if (m.role == 2L) "管理员" else "成员"
                    val muted = if (m.mutedUntil > System.currentTimeMillis()) " [禁言中]" else ""
                    val btn = button("${m.uid} ($roleText)$muted") { showMemberMenu(m) }
                    btn.setBackgroundColor(Color.TRANSPARENT)
                    btn.setTextColor(Color.parseColor("#111827"))
                    memberBox.addView(btn)
                }
            } catch (e: Exception) {
                infoText.text = "读取失败：${e.message}"
            }
        }
    }

    private fun showMemberMenu(m: IMGroupMember) {
        val opts = mutableListOf<String>()
        if (m.role != 3L) {
            opts.add("设为管理员 setMemberRole(2)")
            opts.add("设为普通成员 setMemberRole(1)")
            opts.add("禁言 60s muteMember")
            opts.add("解除禁言 muteMember(0)")
            opts.add("移出群聊 removeMembers")
        }
        opts.add("转让群主给 TA transferGroup")
        AlertDialog.Builder(this).setTitle("成员 ${m.uid}").setItems(opts.toTypedArray()) { _, i ->
            val label = opts[i]
            runGroupOp(label) {
                when {
                    label.contains("设为管理员") -> AppSession.client?.setMemberRole(cid, m.uid, 2)
                    label.contains("设为普通") -> AppSession.client?.setMemberRole(cid, m.uid, 1)
                    label.contains("禁言 60s") -> AppSession.client?.muteMember(cid, m.uid, 60)
                    label.contains("解除禁言") -> AppSession.client?.muteMember(cid, m.uid, 0)
                    label.contains("移出") -> AppSession.client?.removeMembers(cid, listOf(m.uid))
                    label.contains("转让群主") -> AppSession.client?.transferGroup(cid, m.uid)
                }
            }
        }.show()
    }

    private fun promptTransfer() {
        val et = input("新群主 UID")
        AlertDialog.Builder(this).setTitle("转让群主 transferGroup").setView(et)
            .setPositiveButton("转让") { _, _ ->
                val uid = et.text.toString().trim()
                if (uid.isNotEmpty()) runGroupOp("transferGroup") { AppSession.client?.transferGroup(cid, uid) }
            }.setNegativeButton("取消", null).show()
    }

    private fun confirmQuit() {
        AlertDialog.Builder(this).setTitle("确认退出该群？").setPositiveButton("退群") { _, _ ->
            val client = AppSession.client ?: return@setPositiveButton
            scope.launch {
                try {
                    client.quitGroup(cid)
                    finish()
                } catch (e: Exception) { statusText.text = "退群失败：${e.message}" }
            }
        }.setNegativeButton("取消", null).show()
    }

    private fun confirmDismiss() {
        AlertDialog.Builder(this).setTitle("确认解散该群？").setPositiveButton("解散") { _, _ ->
            val client = AppSession.client ?: return@setPositiveButton
            scope.launch {
                try {
                    client.dismissGroup(cid)
                    finish()
                } catch (e: Exception) { statusText.text = "解散失败：${e.message}" }
            }
        }.setNegativeButton("取消", null).show()
    }

    private fun runGroupOp(name: String, op: suspend () -> Unit) {
        scope.launch {
            try {
                op()
                statusText.text = "$name 执行成功"
                load()
            } catch (e: Exception) {
                statusText.text = "$name 失败：${e.message}"
            }
        }
    }
}
