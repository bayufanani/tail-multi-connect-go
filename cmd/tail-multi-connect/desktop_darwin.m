#import <Cocoa/Cocoa.h>

extern int tmcRequestQuit(void);

int tmcActivateExisting(void) {
    @autoreleasepool {
        NSString *identifier = NSBundle.mainBundle.bundleIdentifier;
        if (!identifier) return 0;
        for (NSRunningApplication *app in [NSRunningApplication runningApplicationsWithBundleIdentifier:identifier]) {
            if (app.processIdentifier != NSProcessInfo.processInfo.processIdentifier && !app.terminated) {
                [app activateWithOptions:NSApplicationActivateAllWindows | NSApplicationActivateIgnoringOtherApps];
                return 1;
            }
        }
        return 0;
    }
}

// Forward Gio's other application callbacks. Route both Cmd-Q and Dock Quit
// through the same disconnect-and-cleanup path as the status item.
@interface TMCDelegate : NSObject <NSApplicationDelegate>
@property(nonatomic, strong) id original;
@end

@implementation TMCDelegate
- (BOOL)respondsToSelector:(SEL)selector {
    return [super respondsToSelector:selector] || [self.original respondsToSelector:selector];
}
- (id)forwardingTargetForSelector:(SEL)selector { return self.original; }
- (NSApplicationTerminateReply)applicationShouldTerminate:(NSApplication *)sender {
    return tmcRequestQuit() ? NSTerminateNow : NSTerminateCancel;
}
- (BOOL)applicationShouldHandleReopen:(NSApplication *)sender hasVisibleWindows:(BOOL)visible {
    for (NSWindow *window in sender.windows) {
        if (window.canBecomeMainWindow) {
            [window deminiaturize:nil];
            [window makeKeyAndOrderFront:nil];
            break;
        }
    }
    return YES;
}
@end

void tmcObserveLaunch(void) {
    dispatch_async(dispatch_get_main_queue(), ^{
        static TMCDelegate *delegate;
        delegate = [TMCDelegate new];
        delegate.original = NSApp.delegate;
        NSApp.delegate = delegate;
    });
}
