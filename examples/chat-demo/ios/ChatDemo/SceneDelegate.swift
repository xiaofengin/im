import UIKit

final class SceneDelegate: UIResponder, UIWindowSceneDelegate {
    static weak var shared: SceneDelegate?
    var window: UIWindow?
    private let model = AppModel()

    func scene(_ scene: UIScene, willConnectTo session: UISceneSession, options connectionOptions: UIScene.ConnectionOptions) {
        guard let windowScene = (scene as? UIWindowScene) else { return }
        SceneDelegate.shared = self
        let window = UIWindow(windowScene: windowScene)
        window.backgroundColor = .systemBackground
        self.window = window
        window.rootViewController = UINavigationController(rootViewController: LoginViewController(model: model))
        window.makeKeyAndVisible()
    }

    func sceneDidDisconnect(_ scene: UIScene) {
        if SceneDelegate.shared === self { SceneDelegate.shared = nil }
    }

    func showMainTabs() {
        guard let window else { return }
        let tabs = MainTabBarController(model: model)
        let nav = UINavigationController(rootViewController: tabs)
        nav.setNavigationBarHidden(true, animated: false)
        window.rootViewController = nav
        window.makeKeyAndVisible()
    }

    func showLogin() {
        guard let window else { return }
        window.rootViewController = UINavigationController(rootViewController: LoginViewController(model: model))
        window.makeKeyAndVisible()
    }
}
