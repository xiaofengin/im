import UIKit
import IMKit

/// Stream 风格的选人发起聊天页（单聊直接选人，群聊勾选成员并填群名）。
final class NewChatViewController: UIViewController {
    private let model: AppModel
    private let onOpen: (IMConversation) -> Void
    private let segmented = UISegmentedControl(items: ["单聊", "群聊"])
    private let groupNameField = makeField("群聊名称（选填）")
    private let tableView = UITableView()
    private let users: [(uid: String, nickname: String)] = [
        ("demoalice", "Alice（阿狸）"), ("demobob", "Bob（小博）"),
        ("democarol", "Carol（卡萝）"), ("demodave", "Dave（大伟）"),
    ]
    private var selected = Set<String>()

    init(model: AppModel, onOpen: @escaping (IMConversation) -> Void) {
        self.model = model
        self.onOpen = onOpen
        super.init(nibName: nil, bundle: nil)
    }

    required init?(coder: NSCoder) { fatalError("init(coder:) has not been implemented") }

    override func viewDidLoad() {
        super.viewDidLoad()
        title = "发起聊天"
        view.backgroundColor = .white
        navigationItem.leftBarButtonItem = UIBarButtonItem(barButtonSystemItem: .cancel, target: self, action: #selector(close))

        segmented.selectedSegmentIndex = 0
        segmented.addAction(UIAction { [weak self] _ in self?.modeChanged() }, for: .valueChanged)
        let header = UIView(frame: CGRect(x: 0, y: 0, width: view.bounds.width, height: 112))
        segmented.frame = CGRect(x: 16, y: 12, width: header.bounds.width - 32, height: 32)
        groupNameField.frame = CGRect(x: 16, y: 54, width: header.bounds.width - 32, height: 44)
        groupNameField.backgroundColor = StreamTheme.bgChat
        groupNameField.layer.cornerRadius = 10
        groupNameField.borderStyle = .none
        groupNameField.leftView = UIView(frame: CGRect(x: 0, y: 0, width: 10, height: 1))
        groupNameField.leftViewMode = .always
        groupNameField.isHidden = true
        header.addSubview(segmented)
        header.addSubview(groupNameField)
        tableView.tableHeaderView = header

        tableView.dataSource = self
        tableView.delegate = self
        tableView.register(ContactCell.self, forCellReuseIdentifier: "contact")
        tableView.rowHeight = 66
        tableView.separatorInset = UIEdgeInsets(top: 0, left: 76, bottom: 0, right: 0)
        view.addSubview(tableView)
        tableView.pin(to: view)
        updateCreateButton()
    }

    @objc private func close() { dismiss(animated: true) }

    private func modeChanged() {
        groupNameField.isHidden = segmented.selectedSegmentIndex == 0
        selected.removeAll()
        updateCreateButton()
        tableView.reloadData()
    }

    private func updateCreateButton() {
        if segmented.selectedSegmentIndex == 1 {
            navigationItem.rightBarButtonItem = UIBarButtonItem(title: "创建(\(selected.count))", style: .done, target: self, action: #selector(createGroupTap))
            navigationItem.rightBarButtonItem?.isEnabled = !selected.isEmpty
        } else {
            navigationItem.rightBarButtonItem = nil
        }
    }

    @objc private func createGroupTap() {
        let uids = users.map { $0.uid }.filter { selected.contains($0) }
        guard !uids.isEmpty, let client = model.client else { return }
        let name = (groupNameField.text ?? "").trimmingCharacters(in: .whitespaces)
        Task { @MainActor in
            do {
                let conv = try await client.createGroup(name: name.isEmpty ? "未命名群聊" : name, memberUIDs: uids, createReqID: UUID().uuidString)
                dismiss(animated: true) { [weak self] in self?.onOpen(conv) }
            } catch {
                let a = UIAlertController(title: "建群失败", message: error.localizedDescription, preferredStyle: .alert)
                a.addAction(UIAlertAction(title: "好", style: .default))
                present(a, animated: true)
            }
        }
    }

    private func startSingle(uid: String) {
        guard let client = model.client else { return }
        Task { @MainActor in
            do {
                let conv = try await client.createConversation(peerUID: uid)
                dismiss(animated: true) { [weak self] in self?.onOpen(conv) }
            } catch {
                let a = UIAlertController(title: "创建单聊失败", message: error.localizedDescription, preferredStyle: .alert)
                a.addAction(UIAlertAction(title: "好", style: .default))
                present(a, animated: true)
            }
        }
    }
}

final class ContactCell: UITableViewCell {
    private let avatar = AvatarView()
    private let nameLabel = makeLabel("", size: 16, bold: true)
    private let subLabel = makeLabel("", size: 12, color: StreamTheme.textSub)
    private let checkView = UIImageView()

    override init(style: UITableViewCell.CellStyle, reuseIdentifier: String?) {
        super.init(style: style, reuseIdentifier: reuseIdentifier)
        selectionStyle = .none
        let textCol = makeVStack(spacing: 2, views: [nameLabel, subLabel])
        let row = makeHStack(spacing: 12, views: [avatar, textCol, checkView])
        contentView.addSubview(row)
        row.pin(to: contentView, top: 8, bottom: -8, leading: 16, trailing: -16)
        avatar.widthAnchor.constraint(equalToConstant: 44).isActive = true
        avatar.heightAnchor.constraint(equalToConstant: 44).isActive = true
        checkView.widthAnchor.constraint(equalToConstant: 22).isActive = true
        checkView.heightAnchor.constraint(equalToConstant: 22).isActive = true
    }

    required init?(coder: NSCoder) { fatalError("init(coder:) has not been implemented") }

    func configure(uid: String, nickname: String, showCheck: Bool, checked: Bool) {
        avatar.configure(title: nickname, size: 44, online: true)
        nameLabel.text = nickname
        subLabel.text = uid
        checkView.isHidden = !showCheck
        checkView.image = UIImage(systemName: checked ? "checkmark.circle.fill" : "circle", withConfiguration: UIImage.SymbolConfiguration(pointSize: 20))
        checkView.tintColor = checked ? StreamTheme.blue : StreamTheme.border
    }
}

extension NewChatViewController: UITableViewDataSource, UITableViewDelegate {
    func tableView(_ tableView: UITableView, numberOfRowsInSection section: Int) -> Int { users.count }
    func tableView(_ tableView: UITableView, cellForRowAt indexPath: IndexPath) -> UITableViewCell {
        let cell = tableView.dequeueReusableCell(withIdentifier: "contact", for: indexPath) as! ContactCell
        let u = users[indexPath.row]
        let isGroupMode = segmented.selectedSegmentIndex == 1
        cell.configure(uid: u.uid, nickname: u.nickname, showCheck: isGroupMode, checked: selected.contains(u.uid))
        return cell
    }

    func tableView(_ tableView: UITableView, didSelectRowAt indexPath: IndexPath) {
        let u = users[indexPath.row]
        if segmented.selectedSegmentIndex == 0 {
            startSingle(uid: u.uid)
        } else {
            if selected.contains(u.uid) { selected.remove(u.uid) } else { selected.insert(u.uid) }
            tableView.reloadRows(at: [indexPath], with: .none)
            updateCreateButton()
        }
    }
}
