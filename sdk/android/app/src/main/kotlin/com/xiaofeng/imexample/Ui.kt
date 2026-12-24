package com.xiaofeng.imexample

import android.content.Context
import android.graphics.Color
import android.graphics.Typeface
import android.graphics.drawable.GradientDrawable
import android.view.View
import android.view.ViewGroup
import android.widget.Button
import android.widget.EditText
import android.widget.LinearLayout
import android.widget.TextView

fun Context.dp(v: Int): Int = (v * resources.displayMetrics.density + 0.5f).toInt()

fun Context.vBox(): LinearLayout = LinearLayout(this).apply {
    orientation = LinearLayout.VERTICAL
    setPadding(dp(12), dp(12), dp(12), dp(12))
}

fun Context.hBox(): LinearLayout = LinearLayout(this).apply {
    orientation = LinearLayout.HORIZONTAL
}

fun lp(w: Int = ViewGroup.LayoutParams.MATCH_PARENT, h: Int = ViewGroup.LayoutParams.WRAP_CONTENT, weight: Float = 0f): LinearLayout.LayoutParams =
    LinearLayout.LayoutParams(w, h, weight)

fun Context.text(s: String, sizeSp: Float = 16f, bold: Boolean = false): TextView = TextView(this).apply {
    text = s
    textSize = sizeSp
    if (bold) setTypeface(Typeface.DEFAULT_BOLD)
    setTextColor(Color.parseColor("#222222"))
}

fun Context.input(hint: String, initial: String = ""): EditText = EditText(this).apply {
    this.hint = hint
    setText(initial)
    textSize = 15f
    setSingleLine(true)
}

fun Context.button(label: String, onClick: () -> Unit): Button = Button(this).apply {
    text = label
    textSize = 14f
    setOnClickListener { onClick() }
}

fun roundBg(colorHex: String, radiusDp: Int, context: Context): GradientDrawable = GradientDrawable().apply {
    setColor(Color.parseColor(colorHex))
    cornerRadius = context.dp(radiusDp).toFloat()
}
