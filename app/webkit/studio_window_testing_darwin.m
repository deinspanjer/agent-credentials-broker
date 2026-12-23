//go:build studio

#import <objc/runtime.h>
#include "studio_window_darwin.h"
#include "_cgo_export.h"

static NSMutableDictionary<NSNumber *, StudioWindow *> *studios;

static void report(uint64_t token, NSString *text) {
    NSData *data = [text dataUsingEncoding:NSUTF8StringEncoding];
    goGuideEval(token, (void *)data.bytes, data.length);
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
    if ([view isKindOfClass:StudioAddressBar.class]) return;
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
        } else if ([name hasPrefix:@"snapshot"] && s.guide.page && s.guide.strip) {
            NSArray<NSString *> *parts = [name componentsSeparatedByString:@":"];
            if (parts.count == 3) {
                [s.window setContentSize:NSMakeSize(parts[1].doubleValue, parts[2].doubleValue)];
            }
            guide_test_snapshot_views(s.window.contentView, @[s.column.view, s.guide.strip, page], s.addressBar, token);
            return;
        } else if ([name isEqual:@"title"]) {
            result = s.window.title;
        } else if ([name isEqual:@"dark"] || [name isEqual:@"light"]) {
            guide_test_set_appearance(s.window, [name isEqual:@"dark"]);
            result = name;
        } else if ([name isEqual:@"right"]) {
            int count = 0;
            NSMutableArray *labels = [NSMutableArray new];
            inspectRight(s.right, labels, &count);
            result = [NSString stringWithFormat:@"%d|%@", count, [labels componentsJoinedByString:@"|"]];
        } else if ([name isEqual:@"focus"]) {
            NSResponder *responder = s.window.firstResponder;
            NSView *view = [responder isKindOfClass:NSView.class] ? (NSView *)responder : nil;
            result = s.addressBar.field.currentEditor == responder ? @"address"
                : [view isDescendantOf:left] ? @"left" : page && [view isDescendantOf:page] ? @"page" : @"other";
        } else if ([name isEqual:@"address"]) {
            StudioAddressBar *bar = s.addressBar;
            NSTextView *editor = (NSTextView *)bar.field.currentEditor;
            result = bar ? [NSString stringWithFormat:@"%@|%@|%@", editor ? editor.string : bar.field.stringValue,
                bar.loadingLabel.hidden ? @"" : bar.loadingLabel.stringValue, bar.messageLabel.stringValue] : @"";
        } else if ([name isEqual:@"address-frames"]) {
            NSRect bar = s.addressBar.frame, strip = s.guide.strip.frame, document = page.frame;
            result = [NSString stringWithFormat:@"%g %g %g %g %g %g %g",
                NSMinY(bar), NSHeight(bar), NSMinY(strip), NSHeight(strip), NSMinY(document), NSHeight(document), NSHeight(s.right.bounds)];
        } else if ([name isEqual:@"focus-page"]) {
            result = [s.window makeFirstResponder:page] ? @"focused" : @"refused";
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

void studio_test_key(uintptr_t handle, uint64_t token, const char *text, unsigned short key, int replace) {
    NSString *characters = @(text);
    dispatch_async(dispatch_get_main_queue(), ^{
        StudioWindow *s = studios[@(handle)];
        NSTextField *field = s.addressBar.field;
        if (replace) [s.window makeFirstResponder:field];
        NSTextView *editor = (NSTextView *)field.currentEditor;
        if (!editor) {
            report(token, @"no editor");
            return;
        }
        if (replace) [editor selectAll:nil];
        NSEvent *event = [NSEvent keyEventWithType:NSEventTypeKeyDown location:NSZeroPoint modifierFlags:0
            timestamp:0 windowNumber:s.window.windowNumber context:nil characters:characters
            charactersIgnoringModifiers:characters isARepeat:NO keyCode:key];
        [editor keyDown:event];
        report(token, @"sent");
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
