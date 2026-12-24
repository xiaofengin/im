import XCTest
@testable import IMKit

final class RetentionPageTests: XCTestCase {
    func testMessagePageDecodesExpiredFlag() {
        var w = ProtoWriter()
        w.putVarint(2, 0)
        w.putVarint(3, 50)
        w.putVarint(4, 1)
        let page = IMMessagePage(data: w.data)
        XCTAssertTrue(page.expired)
        XCTAssertFalse(page.hasMore)
        XCTAssertEqual(page.startSeq, 50)
    }
}
