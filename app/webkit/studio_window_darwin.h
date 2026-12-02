//go:build studio

#pragma once
#include "guide_darwin.h"

void studio_run(uintptr_t handle, const char *title, const char *page);
void OpenGuideInStudio(guide_open_options options);
void studio_reply(void *handler, const void *bytes, size_t length);

void studio_test_open(uintptr_t handle, const char *title, const char *page, int proxyPort);
void studio_test_guide(uintptr_t handle, guide_open_options options);
void studio_test_eval(uintptr_t handle, uint64_t token, const char *js);
void studio_test_action(uintptr_t handle, uint64_t token, const char *action);
void studio_test_resize(uintptr_t handle, uint64_t token, int width);

#ifdef __OBJC__
@interface StudioColumn : NSObject <WKNavigationDelegate, WKScriptMessageHandlerWithReply, WKURLSchemeHandler>
@property(readonly, strong) WKWebView *view;
- (instancetype)initWithHandle:(uintptr_t)handle page:(NSString *)page proxyPort:(int)proxyPort;
- (void)close;
@end

@interface StudioWindow : NSObject <NSApplicationDelegate, NSWindowDelegate>
@property(copy) NSString *title;
@property(copy) NSString *firstPage;
@property uintptr_t handle;
@property(strong) NSWindow *window;
@property(strong) StudioColumn *column;
@property(strong) NSView *right;
@property(strong) GuideWindow *guide;
@property(strong) NSMenuItem *closeItem;
- (void)openVisible:(BOOL)visible proxyPort:(int)port;
@end

void studio_open_guide(guide_open_options options, StudioWindow *(^destination)(void));
void test_view_navigation(WKWebView *view, NSURL *address, uint64_t token);
#endif
