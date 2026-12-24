import SwiftUI

@main
struct IMExampleApp: App {
    @StateObject private var model = AppViewModel()

    init() {
        DeviceSelfTest.startIfRequested()
    }

    var body: some Scene {
        WindowGroup {
            RootView(model: model)
        }
    }
}

struct RootView: View {
    @ObservedObject var model: AppViewModel

    var body: some View {
        NavigationView {
            if model.isLoggedIn {
                ConversationListView(model: model)
            } else {
                LoginView(model: model)
            }
        }
        .navigationViewStyle(StackNavigationViewStyle())
    }
}
