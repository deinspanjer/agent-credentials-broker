//go:build studio

#include "guide_panel_darwin.h"
#include "studio_window_darwin.h"

static const CGFloat panelWidth = 400;

@interface GuidePanelWindow ()
@property(strong) StudioColumn *column;
@property uintptr_t handle;
@property(copy) NSString *firstPage;
@end

@implementation GuidePanelWindow

- (WKWebView *)panel {
    return self.column.view;
}

- (void)openURL:(NSURL *)url start:(NSString *)start visible:(BOOL)visible proxyPort:(int)proxyPort {
    self.column = [[StudioColumn alloc] initWithHandle:self.handle page:self.firstPage proxyPort:proxyPort];
    [super openURL:url start:start visible:visible proxyPort:proxyPort];
    [self.window.contentView addSubview:self.panel];
}

- (NSSize)initialContentSize {
    NSSize size = [super initialContentSize];
    size.width = [self widthOnScreen:size.width + panelWidth];
    return size;
}

- (NSSize)minimumContentSize {
    NSSize size = [super minimumContentSize];
    size.width = [self widthOnScreen:760 + panelWidth];
    return size;
}

- (CGFloat)widthOnScreen:(CGFloat)width {
    NSScreen *screen = NSScreen.mainScreen;
    return screen == nil ? width : MIN(width, screen.visibleFrame.size.width);
}

- (void)layoutViewsInRect:(NSRect)rect {
    NSRect panel, guide;
    NSDivideRect(rect, &panel, &guide, panelWidth, NSMaxXEdge);
    [super layoutViewsInRect:guide];
    self.panel.frame = panel;
}

- (void)pageAddressDidChange:(NSURL *)url {
    [super pageAddressDidChange:url];
    [self.panel evaluateJavaScript:@"window.guidePanel?.navigated()" inFrame:nil inContentWorld:WKContentWorld.pageWorld completionHandler:nil];
}

- (void)closeViews {
    [self.column close];
    [super closeViews];
}
@end

void guide_panel_open(guide_open_options options, uintptr_t handle, const char *page) {
    NSString *firstPage = @(page);
    guide_open_window(GuidePanelWindow.class, options, ^(GuideWindow *guide) {
        GuidePanelWindow *window = (GuidePanelWindow *)guide;
        window.handle = handle;
        window.firstPage = firstPage;
    });
}
