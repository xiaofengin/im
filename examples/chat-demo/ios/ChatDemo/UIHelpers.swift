import UIKit

func makeLabel(_ text: String = "", size: CGFloat = 15, bold: Bool = false, color: UIColor = .label, lines: Int = 0) -> UILabel {
    let l = UILabel()
    l.text = text
    l.font = bold ? UIFont.boldSystemFont(ofSize: size) : UIFont.systemFont(ofSize: size)
    l.textColor = color
    l.numberOfLines = lines
    return l
}

func makeField(_ placeholder: String, text: String = "") -> UITextField {
    let f = UITextField()
    f.placeholder = placeholder
    f.text = text
    f.borderStyle = .roundedRect
    f.autocorrectionType = .no
    f.autocapitalizationType = .none
    f.spellCheckingType = .no
    f.returnKeyType = .done
    f.clearButtonMode = .whileEditing
    return f
}

func makeButton(_ title: String, filled: Bool = false, action: @escaping () -> Void = {}) -> UIButton {
    var config: UIButton.Configuration = filled ? .filled() : .bordered()
    config.title = title
    config.titleTextAttributesTransformer = UIConfigurationTextAttributesTransformer { incoming in
        var outgoing = incoming
        outgoing.font = UIFont.systemFont(ofSize: 13, weight: .medium)
        return outgoing
    }
    config.titleAlignment = .center
    config.cornerStyle = .medium
    config.contentInsets = NSDirectionalEdgeInsets(top: 8, leading: 12, bottom: 8, trailing: 12)
    let b = UIButton(configuration: config)
    b.addAction(UIAction { _ in action() }, for: .touchUpInside)
    return b
}

func makeVStack(spacing: CGFloat = 10, views: [UIView] = []) -> UIStackView {
    let s = UIStackView(arrangedSubviews: views)
    s.axis = .vertical
    s.spacing = spacing
    s.alignment = .fill
    return s
}

func makeHStack(spacing: CGFloat = 8, views: [UIView] = []) -> UIStackView {
    let s = UIStackView(arrangedSubviews: views)
    s.axis = .horizontal
    s.spacing = spacing
    s.alignment = .center
    return s
}

func makeCard(title: String? = nil, rows: [UIView]) -> UIView {
    let card = UIView()
    card.backgroundColor = UIColor.secondarySystemGroupedBackground
    card.layer.cornerRadius = 12
    card.layer.masksToBounds = true
    var items: [UIView] = []
    if let title { items.append(makeLabel(title, size: 14, bold: true, color: .secondaryLabel)) }
    items.append(contentsOf: rows)
    let stack = makeVStack(spacing: 10, views: items)
    card.addSubview(stack)
    stack.translatesAutoresizingMaskIntoConstraints = false
    NSLayoutConstraint.activate([
        stack.topAnchor.constraint(equalTo: card.topAnchor, constant: 14),
        stack.leadingAnchor.constraint(equalTo: card.leadingAnchor, constant: 14),
        stack.trailingAnchor.constraint(equalTo: card.trailingAnchor, constant: -14),
        stack.bottomAnchor.constraint(equalTo: card.bottomAnchor, constant: -14),
    ])
    return card
}

func fieldRow(_ title: String, _ field: UIView) -> UIView {
    let label = makeLabel(title, size: 13, color: .secondaryLabel)
    label.setContentHuggingPriority(.defaultHigh, for: .horizontal)
    let row = makeHStack(spacing: 10, views: [label, field])
    label.widthAnchor.constraint(equalToConstant: 92).isActive = true
    return row
}

extension UIView {
    func pin(to other: UIView, top: CGFloat = 0, bottom: CGFloat = 0, leading: CGFloat = 0, trailing: CGFloat = 0) {
        translatesAutoresizingMaskIntoConstraints = false
        NSLayoutConstraint.activate([
            topAnchor.constraint(equalTo: other.topAnchor, constant: top),
            bottomAnchor.constraint(equalTo: other.bottomAnchor, constant: -bottom),
            leadingAnchor.constraint(equalTo: other.leadingAnchor, constant: leading),
            trailingAnchor.constraint(equalTo: other.trailingAnchor, constant: -trailing),
        ])
    }
}

/// 编码 proto 的 TextContent{ string text = 1; }（field 1, wire type 2），用于 editMessage / sendMessage。
func encodeTextContent(_ text: String) -> Data {
    let bytes = Array(text.utf8)
    var data = Data([0x0A])
    var len = bytes.count
    while len >= 0x80 {
        data.append(UInt8((len & 0x7F) | 0x80))
        len >>= 7
    }
    data.append(UInt8(len))
    data.append(contentsOf: bytes)
    return data
}
