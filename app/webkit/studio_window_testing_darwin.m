//go:build studio

#import <objc/runtime.h>
#include "studio_window_darwin.h"
#include "_cgo_export.h"

static NSMutableDictionary<NSNumber *, StudioWindow *> *studios;

static void report(uint64_t token, NSString *text) {
    NSData *data = [text dataUsingEncoding:NSUTF8StringEncoding];
    goGuideEval(token, (void *)data.bytes, data.length);
}

static void snapshotStudio(StudioWindow *studio, uint64_t token) {
    NSView *content = studio.window.contentView;
    [studio.window setContentSize:NSMakeSize(1200, 600)];
    NSArray<WKWebView *> *views = @[studio.column.view, studio.guide.strip, studio.guide.page];
    NSMutableDictionary<NSValue *, NSImage *> *images = [NSMutableDictionary new];
    dispatch_group_t pending = dispatch_group_create();
    for (WKWebView *view in views) {
        NSValue *frame = [NSValue valueWithRect:[view convertRect:view.bounds toView:content]];
        dispatch_group_enter(pending);
        [view takeSnapshotWithConfiguration:nil completionHandler:^(NSImage *image, NSError *error) {
            if (image) images[frame] = image;
            dispatch_group_leave(pending);
        }];
    }
    dispatch_group_notify(pending, dispatch_get_main_queue(), ^{
        if (images.count != views.count) {
            report(token, @"incomplete snapshot");
            return;
        }
        NSImage *window = [NSImage imageWithSize:content.bounds.size flipped:NO drawingHandler:^BOOL(NSRect rect) {
            [NSColor.separatorColor setFill];
            NSRectFill(rect);
            for (NSValue *frame in images) [images[frame] drawInRect:frame.rectValue];
            return YES;
        }];
        NSBitmapImageRep *bitmap = [NSBitmapImageRep imageRepWithData:window.TIFFRepresentation];
        NSData *png = [bitmap representationUsingType:NSBitmapImageFileTypePNG properties:@{}];
        report(token, [png base64EncodedStringWithOptions:0] ?: @"snapshot could not be encoded");
    });
}

// Record the real delegate's decision for one request. A navigation that
// fails to load for some other reason must not look like a policy refusal.
@interface GuideNavigationProbe : NSObject <WKNavigationDelegate>
@property(weak) id<WKNavigationDelegate> delegate;
@property(strong) NSURL *url;
@property uint64_t token;
@end

static char navigationProbeKey;

@implementation GuideNavigationProbe

- (BOOL)respondsToSelector:(SEL)selector {
    return [super respondsToSelector:selector] || [self.delegate respondsToSelector:selector];
}

- (id)forwardingTargetForSelector:(SEL)selector {
    return self.delegate;
}

- (void)webView:(WKWebView *)view decidePolicyForNavigationAction:(WKNavigationAction *)action decisionHandler:(void (^)(WKNavigationActionPolicy))decisionHandler {
    [self.delegate webView:view decidePolicyForNavigationAction:action decisionHandler:^(WKNavigationActionPolicy policy) {
        decisionHandler(policy);
        if (![action.request.URL isEqual:self.url]) {
            return;
        }
        view.navigationDelegate = self.delegate;
        objc_setAssociatedObject(view, &navigationProbeKey, nil, OBJC_ASSOCIATION_RETAIN_NONATOMIC);
        report(self.token, [NSString stringWithFormat:@"%@|%@", policy == WKNavigationActionPolicyCancel ? @"cancelled" : @"allowed", view.URL.absoluteString]);
    }];
}

@end

static void test_view_navigation(WKWebView *view, NSURL *address, uint64_t token) {
    GuideNavigationProbe *probe = [GuideNavigationProbe new];
    probe.delegate = view.navigationDelegate;
    probe.url = address;
    probe.token = token;
    objc_setAssociatedObject(view, &navigationProbeKey, probe, OBJC_ASSOCIATION_RETAIN_NONATOMIC);
    view.navigationDelegate = probe;
    [view loadRequest:[NSURLRequest requestWithURL:address]];
}

void studio_test_open(uintptr_t handle, const char *title, const char *page, int proxyPort) {
    NSString *name = @(title), *file = @(page);
    dispatch_sync(dispatch_get_main_queue(), ^{
        if (!studios) {
            studios = [NSMutableDictionary new];
        }
        StudioWindow *studio = [StudioWindow new];
        studio.title = name;
        studio.firstPage = file;
        studio.handle = handle;
        studios[@(handle)] = studio;
        [studio openVisible:NO proxyPort:proxyPort];
    });
}

void studio_test_guide(uintptr_t handle, guide_open_options options, const char *start) {
    studio_open_guide(options, start, ^{ return studios[@(handle)]; });
}

void studio_test_eval(uintptr_t handle, uint64_t token, const char *js) {
    NSString *script = @(js);
    dispatch_async(dispatch_get_main_queue(), ^{
        guide_test_eval_view(studios[@(handle)].column.view, token, script);
    });
}

static NSString *registration(WKWebView *view) {
    return [view.configuration urlSchemeHandlerForURLScheme:@"broker-panel"] ? @"panel" : @"none";
}

static void inspectRight(NSView *view, NSMutableArray *labels, int *count) {
    if ([view isKindOfClass:WKWebView.class]) {
        (*count)++;
        return;
    }
    if ([view isKindOfClass:NSTextField.class] && !view.hiddenOrHasHiddenAncestor) {
        [labels addObject:((NSTextField *)view).stringValue];
    }
    for (NSView *child in view.subviews) {
        inspectRight(child, labels, count);
    }
}

void studio_test_action(uintptr_t handle, uint64_t token, const char *action) {
    NSString *name = @(action);
    dispatch_async(dispatch_get_main_queue(), ^{
        StudioWindow *s = studios[@(handle)];
        WKWebView *left = s.column.view, *page = s.guide.page;
        NSString *result = nil;
        if ([name isEqual:@"dispose"]) {
            [s.window close];
            [studios removeObjectForKey:@(handle)];
            result = @"disposed";
        } else if (!s.window) {
            result = @"closed";
        } else if ([name isEqual:@"snapshot"] && s.guide.page && s.guide.strip) {
            snapshotStudio(s, token);
            return;
        } else if ([name isEqual:@"title"]) {
            result = s.window.title;
        } else if ([name isEqual:@"right"]) {
            int count = 0;
            NSMutableArray *labels = [NSMutableArray new];
            inspectRight(s.right, labels, &count);
            result = [NSString stringWithFormat:@"%d|%@", count, [labels componentsJoinedByString:@"|"]];
        } else if ([name isEqual:@"focus"]) {
            NSResponder *responder = s.window.firstResponder;
            NSView *view = [responder isKindOfClass:NSView.class] ? (NSView *)responder : nil;
            result = [view isDescendantOf:left] ? @"left" : page && [view isDescendantOf:page] ? @"page" : @"other";
        } else if ([name isEqual:@"sizes"]) {
            NSSize screen = NSScreen.mainScreen.visibleFrame.size, size = s.window.contentView.bounds.size, min = s.window.contentMinSize;
            result = [NSString stringWithFormat:@"%g %g %g %g %g %g", screen.width, screen.height, size.width, size.height, min.width, min.height];
        } else if ([name isEqual:@"schemes"]) {
            result = [NSString stringWithFormat:@"%@|%@|%@", registration(page), registration(s.guide.strip), registration(left)];
        } else if ([name isEqual:@"navigate-left"]) {
            test_view_navigation(left, [NSURL URLWithString:@"https://guide.test/"], token);
            return;
        } else if ([name isEqual:@"navigate-page"]) {
            test_view_navigation(page, [NSURL URLWithString:@"broker-panel://panel/home.html"], token);
            return;
        } else if ([name isEqual:@"command-w"]) {
            NSMenu *menu = NSApp.windowsMenu;
            [menu update];
            for (NSMenuItem *item in menu.itemArray) {
                if ([item.keyEquivalent isEqualToString:@"w"] && item.keyEquivalentModifierMask == NSEventModifierFlagCommand) {
                    result = item.title;
                    [menu performActionForItemAtIndex:[menu indexOfItem:item]];
                    break;
                }
            }
        } else if ([name isEqual:@"close"]) {
            [s.window performClose:nil];
            result = @"performed";
        }
        report(token, result ?: @"unknown");
    });
}

void studio_test_resize(uintptr_t handle, uint64_t token, int width) {
    dispatch_async(dispatch_get_main_queue(), ^{
        StudioWindow *s = studios[@(handle)];
        NSSize size = s.window.contentView.bounds.size;
        size.width = width;
        [s.window setContentSize:size];
        NSRect left = s.column.view.frame, right = s.right.frame;
        report(token, [NSString stringWithFormat:@"%g %g %g %g %g %g",
                       NSMinX(left), NSWidth(left), NSMinX(right), NSWidth(right),
                       NSWidth(s.guide.page.frame), NSWidth(s.guide.strip.frame)]);
    });
}
