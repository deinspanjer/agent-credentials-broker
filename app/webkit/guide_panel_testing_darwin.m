//go:build studio

#import <objc/runtime.h>
#include "guide_panel_darwin.h"
#include "studio_window_darwin.h"
#include "_cgo_export.h"

static void report(uint64_t token, NSString *text) {
    NSData *data = [text dataUsingEncoding:NSUTF8StringEncoding];
    goGuideEval(token, (void *)data.bytes, data.length);
}

void guide_panel_test_eval(uint64_t ident, uint64_t token, const char *js) {
    NSString *script = @(js);
    dispatch_async(dispatch_get_main_queue(), ^{
        GuidePanelWindow *guide = (GuidePanelWindow *)guideFor(ident);
        guide_test_eval_view(guide.panel, token, script);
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

void guide_panel_test_navigation(uint64_t ident, uint64_t token, const char *url, int panel) {
    NSURL *address = [NSURL URLWithString:@(url)];
    dispatch_async(dispatch_get_main_queue(), ^{
        GuidePanelWindow *guide = (GuidePanelWindow *)guideFor(ident);
        WKWebView *view = panel ? guide.panel : guide.page;
        test_view_navigation(view, address, token);
    });
}

void test_view_navigation(WKWebView *view, NSURL *address, uint64_t token) {
    GuideNavigationProbe *probe = [GuideNavigationProbe new];
    probe.delegate = view.navigationDelegate;
    probe.url = address;
    probe.token = token;
    objc_setAssociatedObject(view, &navigationProbeKey, probe, OBJC_ASSOCIATION_RETAIN_NONATOMIC);
    view.navigationDelegate = probe;
    [view loadRequest:[NSURLRequest requestWithURL:address]];
}

void guide_panel_test_schemes(uint64_t ident, uint64_t token) {
    dispatch_async(dispatch_get_main_queue(), ^{
        GuidePanelWindow *guide = (GuidePanelWindow *)guideFor(ident);
        NSMutableArray *registered = [NSMutableArray new];
        for (WKWebView *view in @[guide.page, guide.strip, guide.panel]) {
            [registered addObject:[view.configuration urlSchemeHandlerForURLScheme:@"broker-panel"] == nil ? @"none" : @"panel"];
        }
        report(token, [registered componentsJoinedByString:@"|"]);
    });
}

void guide_panel_test_resize(uint64_t ident, uint64_t token, int width) {
    dispatch_async(dispatch_get_main_queue(), ^{
        GuidePanelWindow *guide = (GuidePanelWindow *)guideFor(ident);
        NSSize size = guide.window.contentView.bounds.size;
        size.width = width;
        [guide.window setContentSize:size];
        NSRect page = guide.page.frame;
        NSRect strip = guide.strip.frame;
        NSRect panel = guide.panel.frame;
        report(token, [NSString stringWithFormat:@"%g %g %g %g %g %g %g",
                       NSWidth(page), NSWidth(strip), NSWidth(panel), NSMinX(panel),
                       NSMaxX(panel), NSHeight(panel), NSHeight(guide.window.contentView.bounds)]);
    });
}
