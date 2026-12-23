#import <Foundation/Foundation.h>
#import "Api.objc.h"

@interface MobileSmokeListener : NSObject <ApiListener>
@end

@implementation MobileSmokeListener
- (void)onConnectionState:(long)state reason:(long)reason {
}
- (void)onEvent:(NSString *)eventType payload:(NSData *)payload {
}
@end

int main(void) {
  @autoreleasepool {
    id<ApiListener> listener = [[MobileSmokeListener alloc] init];
    ApiClient *client = ApiNewClient([NSData data], NSTemporaryDirectory(), nil);
    (void)listener;
    return client == nil;
  }
}
