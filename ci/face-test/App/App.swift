import SwiftUI

@main
struct FaceTest: App {
  init() { FaceStart.begin() }
  var body: some Scene { WindowGroup { Text("The app").font(.largeTitle) } }
}
