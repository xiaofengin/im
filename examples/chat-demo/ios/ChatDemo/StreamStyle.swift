import UIKit
import IMKit

/// 参考 GetStream stream-chat-swift 视觉风格的品牌色板与公共 UI 组件。
enum StreamTheme {
    static let blue = UIColor(red: 0.0, green: 95.0/255.0, blue: 1.0, alpha: 1.0)          // #005FFF
    static let blueSoft = UIColor(red: 0.0, green: 95.0/255.0, blue: 1.0, alpha: 0.10)
    static let bubbleOther = UIColor(red: 242.0/255.0, green: 243.0/255.0, blue: 245.0/255.0, alpha: 1.0) // #F2F3F5
    static let bgList = UIColor.white
    static let bgChat = UIColor(red: 250.0/255.0, green: 250.0/255.0, blue: 252.0/255.0, alpha: 1.0) // #FAFAFC
    static let textMain = UIColor(red: 16.0/255.0, green: 20.0/255.0, blue: 24.0/255.0, alpha: 1.0)
    static let textSub = UIColor(red: 117.0/255.0, green: 122.0/255.0, blue: 133.0/255.0, alpha: 1.0)
    static let online = UIColor(red: 32.0/255.0, green: 201.0/255.0, blue: 92.0/255.0, alpha: 1.0) // #20C95C
    static let border = UIColor(red: 226.0/255.0, green: 229.0/255.0, blue: 234.0/255.0, alpha: 1.0)

    static let avatarPalette: [UIColor] = [
        UIColor(red: 0.0, green: 0.37, blue: 1.0, alpha: 1.0),
        UIColor(red: 0.49, green: 0.23, blue: 0.93, alpha: 1.0),
        UIColor(red: 0.05, green: 0.65, blue: 0.91, alpha: 1.0),
        UIColor(red: 0.06, green: 0.73, blue: 0.51, alpha: 1.0),
        UIColor(red: 0.96, green: 0.62, blue: 0.04, alpha: 1.0),
        UIColor(red: 0.93, green: 0.28, blue: 0.6, alpha: 1.0),
        UIColor(red: 0.39, green: 0.4, blue: 0.95, alpha: 1.0),
        UIColor(red: 0.09, green: 0.64, blue: 0.64, alpha: 1.0),
    ]

    static func avatarColor(for key: String) -> UIColor {
        let hash = key.unicodeScalars.reduce(0) { ($0 &* 31) &+ Int($1.value) }
        return avatarPalette[abs(hash) % avatarPalette.count]
    }

    static func relativeTime(ms: Int64) -> String {
        guard ms > 0 else { return "" }
        let date = Date(timeIntervalSince1970: TimeInterval(ms) / 1000.0)
        let cal = Calendar.current
        if cal.isDateInToday(date) {
            let f = DateFormatter()
            f.dateFormat = "HH:mm"
            return f.string(from: date)
        }
        let f = DateFormatter()
        f.dateFormat = cal.isDateInYesterday(date) ? "'昨天'" : "MM/dd"
        return f.string(from: date)
    }

    static func timeOnly(ms: Int64) -> String {
        guard ms > 0 else { return "" }
        let date = Date(timeIntervalSince1970: TimeInterval(ms) / 1000.0)
        let f = DateFormatter()
        f.dateFormat = "HH:mm"
        return f.string(from: date)
    }
}

/// 首字母彩色圆头像 + 可选在线绿点（Stream AvatarView 风格）。
final class AvatarView: UIView {
    private let initialsLabel = UILabel()
    private let onlineDot = UIView()
    private let iconView = UIImageView()
    private var sizeValue: CGFloat = 44
    override var intrinsicContentSize: CGSize { CGSize(width: sizeValue, height: sizeValue) }

    override init(frame: CGRect) {
        super.init(frame: frame)
        backgroundColor = .clear
        initialsLabel.textAlignment = .center
        initialsLabel.textColor = .white
        initialsLabel.font = UIFont.boldSystemFont(ofSize: 17)
        addSubview(initialsLabel)
        iconView.contentMode = .scaleAspectFit
        iconView.tintColor = .white
        addSubview(iconView)
        onlineDot.backgroundColor = StreamTheme.online
        onlineDot.layer.borderColor = UIColor.white.cgColor
        onlineDot.layer.borderWidth = 2
        addSubview(onlineDot)
    }

    required init?(coder: NSCoder) { fatalError("init(coder:) has not been implemented") }

    func configure(title: String, colorKey: String? = nil, size: CGFloat = 44, isGroup: Bool = false, online: Bool = false) {
        sizeValue = size
        backgroundColor = StreamTheme.avatarColor(for: colorKey ?? title)
        layer.cornerRadius = size / 2
        onlineDot.isHidden = !online
        if isGroup {
            initialsLabel.text = nil
            iconView.image = UIImage(systemName: "person.2.fill", withConfiguration: UIImage.SymbolConfiguration(pointSize: size * 0.42, weight: .semibold))
        } else {
            iconView.image = nil
            initialsLabel.text = Self.initials(title)
        }
        setNeedsLayout()
    }

    static func initials(_ title: String) -> String {
        let clean = title.trimmingCharacters(in: .whitespaces)
        if clean.isEmpty { return "?" }
        let first = clean.first!
        if String(first).unicodeScalars.first!.value < 128 {
            return String(first).uppercased()
        }
        return String(first)
    }

    override func layoutSubviews() {
        super.layoutSubviews()
        let w = bounds.width
        layer.cornerRadius = w / 2
        initialsLabel.frame = bounds
        initialsLabel.font = UIFont.boldSystemFont(ofSize: w * 0.40)
        let iconSide = w * 0.5
        iconView.frame = CGRect(x: (w - iconSide) / 2, y: (w - iconSide) / 2, width: iconSide, height: iconSide)
        let d = w * 0.30
        onlineDot.frame = CGRect(x: w - d + 1, y: w - d + 1, width: d, height: d)
        onlineDot.layer.cornerRadius = d / 2
    }
}

/// 支持四角独立半径的气泡背景（Stream 气泡尾部尖角风格）。
final class BubbleShapeView: UIView {
    private let shapeLayer = CAShapeLayer()
    var fillColor: UIColor = .white {
        didSet { setNeedsLayout() }
    }
    var radii = (tl: CGFloat(18), tr: CGFloat(18), bl: CGFloat(18), br: CGFloat(18)) {
        didSet { setNeedsLayout() }
    }

    override init(frame: CGRect) {
        super.init(frame: frame)
        backgroundColor = .clear
        shapeLayer.fillColor = fillColor.cgColor
        layer.addSublayer(shapeLayer)
    }

    required init?(coder: NSCoder) { fatalError("init(coder:) has not been implemented") }

    override func layoutSubviews() {
        super.layoutSubviews()
        CATransaction.begin()
        CATransaction.setDisableActions(true)
        shapeLayer.frame = bounds
        shapeLayer.path = Self.path(rect: bounds, radii: radii).cgPath
        shapeLayer.fillColor = fillColor.cgColor
        CATransaction.commit()
    }

    static func path(rect: CGRect, radii: (tl: CGFloat, tr: CGFloat, bl: CGFloat, br: CGFloat)) -> UIBezierPath {
        let path = UIBezierPath()
        let r = rect
        let m = min(r.width / 2, r.height / 2)
        let tl = min(radii.tl, m), tr = min(radii.tr, m), br = min(radii.br, m), bl = min(radii.bl, m)
        path.move(to: CGPoint(x: r.minX + tl, y: r.minY))
        path.addLine(to: CGPoint(x: r.maxX - tr, y: r.minY))
        path.addQuadCurve(to: CGPoint(x: r.maxX, y: r.minY + tr), controlPoint: CGPoint(x: r.maxX, y: r.minY))
        path.addLine(to: CGPoint(x: r.maxX, y: r.maxY - br))
        path.addQuadCurve(to: CGPoint(x: r.maxX - br, y: r.maxY), controlPoint: CGPoint(x: r.maxX, y: r.maxY))
        path.addLine(to: CGPoint(x: r.minX + bl, y: r.maxY))
        path.addQuadCurve(to: CGPoint(x: r.minX, y: r.maxY - bl), controlPoint: CGPoint(x: r.minX, y: r.maxY))
        path.addLine(to: CGPoint(x: r.minX, y: r.minY + tl))
        path.addQuadCurve(to: CGPoint(x: r.minX + tl, y: r.minY), controlPoint: CGPoint(x: r.minX, y: r.minY))
        path.close()
        return path
    }
}

enum StreamChatRow {
    case date(String)
    case message(IMMessage, showAvatar: Bool, showSender: Bool, isTail: Bool, isRead: Bool)
}

enum BubbleRadiiFactory {
    static func radii(mine: Bool, isTail: Bool) -> (tl: CGFloat, tr: CGFloat, bl: CGFloat, br: CGFloat) {
        if mine { return (18, 18, 18, isTail ? 4 : 18) }
        return (18, 18, isTail ? 4 : 18, 18)
    }
}

/// 参考 stream-chat-swift MessageCell：不对称圆角气泡、分组头像与名称、气泡内时间与小勾状态。
final class StreamMessageCell: UITableViewCell {
    struct Layout {
        var height: CGFloat
        var bubble: CGRect
        var sender: CGRect
        var avatar: CGRect
        var body: CGRect
        var meta: CGRect
        var icon: CGRect
    }

    private let avatar = AvatarView()
    private let bubble = BubbleShapeView()
    private let senderLabel = makeLabel("", size: 12, color: StreamTheme.textSub)
    private let bodyLabel = makeLabel("", size: 16, color: StreamTheme.textMain, lines: 0)
    private let metaLabel = makeLabel("", size: 10.5)
    private let attachIcon = UIImageView()
    private var current: Layout?

    override init(style: UITableViewCell.CellStyle, reuseIdentifier: String?) {
        super.init(style: style, reuseIdentifier: reuseIdentifier)
        selectionStyle = .none
        backgroundColor = .clear
        contentView.addSubview(avatar)
        contentView.addSubview(senderLabel)
        contentView.addSubview(bubble)
        bubble.addSubview(bodyLabel)
        bubble.addSubview(metaLabel)
        bubble.addSubview(attachIcon)
    }

    required init?(coder: NSCoder) { fatalError("init(coder:) has not been implemented") }

    static func bodyText(_ msg: IMMessage) -> String {
        if msg.status == 2 { return "[已撤回]" }
        if let t = msg.text { return t }
        switch msg.type {
        case 2: return "图片附件（长按查看操作）"
        case 3: return "语音附件"
        case 4: return "视频附件"
        case 5: return "文件附件"
        default: return "[自定义消息 type=\(msg.type)]"
        }
    }

    static func layout(for item: StreamChatRow, width: CGFloat, selfUID: String) -> Layout {
        guard case .message(let msg, _, let showSender, let isTail, _) = item else {
            return Layout(height: 32, bubble: .zero, sender: .zero, avatar: .zero, body: .zero, meta: .zero, icon: .zero)
        }
        let mine = msg.senderUID == selfUID
        let font = msg.status == 2 ? UIFont.italicSystemFont(ofSize: 16) : UIFont.systemFont(ofSize: 16)
        let maxTextW = width * 0.72 - 28
        let body = bodyText(msg)
        let bounding = (body as NSString).boundingRect(
            with: CGSize(width: maxTextW, height: 1000),
            options: [.usesLineFragmentOrigin, .usesFontLeading],
            attributes: [.font: font], context: nil)
        let textW = min(maxTextW, max(ceil(bounding.width), 36))
        let textH = max(20, ceil(bounding.height))
        let bubbleW = max(86, textW + 28)
        let bubbleH = textH + 36

        let hasSender = showSender && !mine
        let topGap: CGFloat = hasSender ? 10 : 2
        let senderH: CGFloat = hasSender ? 16 : 0
        let bubbleY = topGap + senderH
        let bubbleX: CGFloat = mine ? (width - 12 - bubbleW) : 50

        let rowHeight = bubbleY + bubbleH + (isTail ? 8 : 2)
        let bubbleRect = CGRect(x: bubbleX, y: bubbleY, width: bubbleW, height: bubbleH)
        let bodyRect = CGRect(x: 14, y: 9, width: bubbleW - 28, height: textH)
        let metaRect = CGRect(x: bubbleW - 14 - 76, y: bubbleH - 20, width: 76, height: 14)
        let iconRect = CGRect(x: bubbleW - 38, y: 9, width: 18, height: 18)
        let senderRect = CGRect(x: bubbleX + 2, y: topGap, width: bubbleW + 20, height: senderH)
        let avatarRect = CGRect(x: 12, y: bubbleRect.maxY - 29, width: 28, height: 28)
        return Layout(height: rowHeight, bubble: bubbleRect, sender: senderRect, avatar: avatarRect,
                      body: bodyRect, meta: metaRect, icon: iconRect)
    }

    func configure(item: StreamChatRow, selfUID: String, width: CGFloat) {
        guard case .message(let msg, let showAvatar, let showSender, let isTail, let isRead) = item else { return }
        let mine = msg.senderUID == selfUID
        let l = Self.layout(for: item, width: width, selfUID: selfUID)
        current = l

        bubble.radii = BubbleRadiiFactory.radii(mine: mine, isTail: isTail)
        bubble.fillColor = msg.status == 2 ? UIColor.gray.withAlphaComponent(0.08) : (mine ? StreamTheme.blue : StreamTheme.bubbleOther)
        bodyLabel.text = Self.bodyText(msg)
        bodyLabel.textColor = msg.status == 2 ? StreamTheme.textSub : (mine ? .white : StreamTheme.textMain)
        bodyLabel.font = msg.status == 2 ? UIFont.italicSystemFont(ofSize: 16) : UIFont.systemFont(ofSize: 16)

        let timeText = StreamTheme.timeOnly(ms: msg.createdAt)
        metaLabel.text = timeText + (mine ? (isRead ? " ✓✓" : " ✓") : "")
        metaLabel.textColor = mine ? UIColor.white.withAlphaComponent(0.88) : StreamTheme.textSub

        senderLabel.text = showSender && !mine ? msg.senderUID : nil
        senderLabel.isHidden = !(showSender && !mine)

        let showIcon = msg.text == nil && msg.status != 2 && (msg.type == 2 || msg.type == 5)
        attachIcon.isHidden = !showIcon
        attachIcon.image = UIImage(systemName: msg.type == 2 ? "photo.fill" : "doc.fill",
                                   withConfiguration: UIImage.SymbolConfiguration(pointSize: 16))
        attachIcon.tintColor = mine ? .white : StreamTheme.blue

        avatar.configure(title: msg.senderUID, size: 28, online: false)
        avatar.isHidden = mine || !showAvatar
        setNeedsLayout()
    }

    override func layoutSubviews() {
        super.layoutSubviews()
        guard let l = current else { return }
        bubble.frame = l.bubble
        senderLabel.frame = l.sender
        avatar.frame = l.avatar
        bodyLabel.frame = l.body
        metaLabel.frame = l.meta
        attachIcon.frame = l.icon
    }
}


final class StreamDateCell: UITableViewCell {
    private let label = makeLabel("", size: 12, bold: true, color: StreamTheme.textSub)
    override init(style: UITableViewCell.CellStyle, reuseIdentifier: String?) {
        super.init(style: style, reuseIdentifier: reuseIdentifier)
        selectionStyle = .none
        backgroundColor = .clear
        let wrap = UIView()
        wrap.backgroundColor = UIColor(red: 0.94, green: 0.95, blue: 0.97, alpha: 1.0)
        wrap.layer.cornerRadius = 11
        wrap.addSubview(label)
        label.font = UIFont.boldSystemFont(ofSize: 11.5)
        label.textAlignment = .center
        addSubview(wrap)
        wrap.translatesAutoresizingMaskIntoConstraints = false
        label.translatesAutoresizingMaskIntoConstraints = false
        NSLayoutConstraint.activate([
            wrap.centerXAnchor.constraint(equalTo: centerXAnchor),
            wrap.topAnchor.constraint(equalTo: topAnchor, constant: 8),
            wrap.bottomAnchor.constraint(equalTo: bottomAnchor, constant: -8),
            wrap.widthAnchor.constraint(greaterThanOrEqualToConstant: 64),
            wrap.heightAnchor.constraint(equalToConstant: 22),
            label.centerXAnchor.constraint(equalTo: wrap.centerXAnchor),
            label.centerYAnchor.constraint(equalTo: wrap.centerYAnchor),
            label.leadingAnchor.constraint(equalTo: wrap.leadingAnchor, constant: 10),
        ])
    }
    required init?(coder: NSCoder) { fatalError("init(coder:) has not been implemented") }

    func configure(_ text: String) {
        label.text = text
    }
}
