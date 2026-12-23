//go:build studio

#pragma once
#include "guide_darwin.h"

void studio_run(uintptr_t handle, const char *title, const char *page);
// start, or NULL, runs in the guide's world on each main-frame document start.
// The script is copied before this call returns.
void OpenGuideInStudio(guide_open_options options, const char *start);
void studio_reply(void *handler, const void *bytes, size_t length);

// Runs body as an async function in the page view's guide content world,
// with the argument named input, for the guide studio. The result reaches
// goGuideRun with token, or a failure when the document is no longer active.
void guide_run(uint64_t id, uint64_t token, uint64_t page, const char *body, const char *input);
void studio_panel_changed(uint64_t id);

void studio_test_open(uintptr_t handle, const char *title, const char *page, int proxyPort);
void studio_test_guide(uintptr_t handle, guide_open_options options, const char *start);
void studio_test_eval(uintptr_t handle, uint64_t token, const char *js);
void studio_test_action(uintptr_t handle, uint64_t token, const char *action);
void studio_test_resize(uintptr_t handle, uint64_t token, int width);
void studio_test_key(uintptr_t handle, uint64_t token, const char *text, unsigned short key, int replace);

#ifdef __OBJC__
#include "studio_address_bar_darwin.h"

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
@property(strong) StudioAddressBar *addressBar;
@property(strong) NSMenuItem *closeItem;
- (void)openVisible:(BOOL)visible proxyPort:(int)port;
- (void)layout;
@end

void studio_open_guide(guide_open_options options, const char *start, StudioWindow *(^destination)(void));
#endif
