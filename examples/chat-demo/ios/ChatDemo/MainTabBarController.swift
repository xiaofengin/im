import UIKit

final class MainTabBarController: UITabBarController {
    private let model: AppModel

    init(model: AppModel) {
        self.model = model
        super.init(nibName: nil, bundle: nil)
    }

    required init?(coder: NSCoder) { fatalError("init(coder:) has not been implemented") }

    override func viewDidLoad() {
        super.viewDidLoad()
        let convNav = UINavigationController(rootViewController: ConversationsViewController(model: model))
        convNav.tabBarItem = UITabBarItem(title: "会话", image: UIImage(systemName: "bubble.left.and.bubble.right"), tag: 0)

        let toolNav = UINavigationController(rootViewController: PlaygroundViewController(model: model))
        toolNav.tabBarItem = UITabBarItem(title: "SDK 工具箱", image: UIImage(systemName: "wrench.and.screwdriver"), tag: 1)

        let profileNav = UINavigationController(rootViewController: ProfileViewController(model: model))
        profileNav.tabBarItem = UITabBarItem(title: "我的", image: UIImage(systemName: "person.circle"), tag: 2)

        viewControllers = [convNav, toolNav, profileNav]
        let args = ProcessInfo.processInfo.arguments
        if args.contains("-demo-run-selftest") {
            selectedIndex = 1
        } else if let i = args.firstIndex(of: "-demo-open-tab"), i + 1 < args.count, let idx = Int(args[i + 1]), idx >= 0, idx < 3 {
            selectedIndex = idx
        }
    }
}
