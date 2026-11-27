//go:build darwin

package window

/*
#cgo CFLAGS: -x objective-c -fobjc-arc
#cgo LDFLAGS: -framework Cocoa -framework WebKit

#import <Cocoa/Cocoa.h>
#import <WebKit/WebKit.h>

static NSWindow *agWindow = nil;
static WKWebView *agWebView = nil;

@interface AGWindowDelegate : NSObject <NSWindowDelegate>
@end

@implementation AGWindowDelegate
- (BOOL)windowShouldClose:(NSWindow *)sender {
    [sender orderOut:nil];
    [NSApp setActivationPolicy:NSApplicationActivationPolicyAccessory];
    return NO;
}
@end

static AGWindowDelegate *agDelegate = nil;

void openNativeWindow(const char *urlCStr) {
    NSString *urlStr = [NSString stringWithUTF8String:urlCStr];
    dispatch_async(dispatch_get_main_queue(), ^{
        [NSApp setActivationPolicy:NSApplicationActivationPolicyRegular];
        if (agWindow == nil) {
            NSRect frame = NSMakeRect(0, 0, 820, 600);
            NSWindowStyleMask style = NSWindowStyleMaskTitled |
                                      NSWindowStyleMaskClosable |
                                      NSWindowStyleMaskMiniaturizable |
                                      NSWindowStyleMaskResizable;
            agWindow = [[NSWindow alloc] initWithContentRect:frame
                                                   styleMask:style
                                                     backing:NSBackingStoreBuffered
                                                       defer:NO];
            [agWindow setTitle:@"Butch Link"];
            [agWindow setMinSize:NSMakeSize(640, 520)];
            [agWindow center];
            [agWindow setReleasedWhenClosed:NO];

            agDelegate = [[AGWindowDelegate alloc] init];
            [agWindow setDelegate:agDelegate];

            WKWebViewConfiguration *cfg = [[WKWebViewConfiguration alloc] init];
            agWebView = [[WKWebView alloc] initWithFrame:frame configuration:cfg];
            [agWebView setAutoresizingMask:(NSViewWidthSizable | NSViewHeightSizable)];
            [agWindow setContentView:agWebView];

            NSURL *url = [NSURL URLWithString:urlStr];
            [agWebView loadRequest:[NSURLRequest requestWithURL:url]];
        }
        [agWindow makeKeyAndOrderFront:nil];
        [NSApp activateIgnoringOtherApps:YES];
    });
}
*/
import "C"
import "unsafe"

func Open(url string) {
	cstr := C.CString(url)
	defer C.free(unsafe.Pointer(cstr))
	C.openNativeWindow(cstr)
}
