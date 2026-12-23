#pragma once

#include <stddef.h>
#include <stdint.h>

// Opens guide window id: a strip view and a page view with a
// non-persistent data store of its own, loading url. Safe to call from any
// thread. anchor and proxyPort are for tests: a server
// certificate (DER) to trust, and an HTTP CONNECT proxy on 127.0.0.1 for
// every connection of the page view. Pass NULL, 0, and 0 otherwise.
typedef struct {
    uint64_t id;
    const char *title;
    const char *url;
    int visible;
    const void *anchor;
    size_t anchorLength;
    int proxyPort;
} guide_open_options;

void guide_open(guide_open_options options);

// Runs body as an async function in the page view's guide content world,
// with the argument named input. The result reaches goGuideResult.
void guide_call(uint64_t id, uint64_t seq, const char *body, const char *input);

// Shows a strip state, as JSON, in the strip view.
void guide_strip(uint64_t id, const char *json);
int guide_load_opening(uint64_t id, const char *url);

typedef enum {
    GuideDocumentCurrent,
    GuideOpeningArrived,
    GuideOpeningFailed,
} guide_document_event;

// Closes the window. goGuideClosed follows.
void guide_close(uint64_t id);

// For tests: runs the AppKit event loop without a window of its own.
void guide_test_loop(void);

// For tests: evaluates js in the page world of the page view, or of the
// strip view when strip is set; the result, as a string, reaches
// goGuideEval with token.
void guide_test_eval(uint64_t id, uint64_t token, const char *js, int strip);

// For tests: the general pasteboard's change count.
long guide_test_pasteboard(void);

// For tests: whether the page view's data store is persistent, and how
// many user scripts the page view has, the view count, and the window title.
void guide_test_page(uint64_t id, uint64_t token);
void guide_test_close_and_check_page(uint64_t id, uint64_t token);

// For tests: simulates a content-process termination for the fixture page.
void guide_test_terminate_page(uint64_t id, uint64_t token);
void guide_test_snapshot(uint64_t id, uint64_t token);
void guide_test_appearance(uint64_t id, int dark);

#ifdef __OBJC__
#import <AppKit/AppKit.h>
#import <WebKit/WebKit.h>

@interface GuideWindow : NSObject <NSWindowDelegate, WKNavigationDelegate, WKUIDelegate, WKScriptMessageHandler, WKURLSchemeHandler>
@property uint64_t ident;
@property(copy) NSString *title;
@property(strong) NSWindow *window;
@property(strong) WKWebView *strip;
@property(strong) WKWebView *page;
@property(strong) WKContentWorld *world;
@property(strong) NSTimer *timer;
@property(strong) NSData *anchor;
@property BOOL closed;
@property(readonly) uint64_t pageRevision;

- (void)openURL:(NSURL *)url visible:(BOOL)visible proxyPort:(int)proxyPort;
- (NSArray<WKUserScript *> *)pageUserScripts;
- (void)presentContent:(NSView *)content visible:(BOOL)visible;
- (void)dismiss;
- (void)finishClosing;
- (void)layoutViewsInRect:(NSRect)rect;
- (void)loadPage:(NSURLRequest *)request;
- (void)loadOpeningPage:(NSURL *)url;
- (void)pageLoadDidStart:(NSURL *)url;
- (void)pageLoadDidFail;
- (void)pageAddressDidChange:(NSURL *)url;
- (void)pageDocumentDidActivate:(NSURL *)url;
- (void)evaluatePage:(NSString *)body input:(NSString *)input completion:(void (^)(NSString *))completion;
- (void)closeViews;
@end

void guide_open_window(Class windowClass, guide_open_options options, void (^configure)(GuideWindow *));
WKWebsiteDataStore *guide_data_store(int proxyPort);
void guide_serve_asset(id<WKURLSchemeTask> task, BOOL (^read)(char *, void **, size_t *, char **));
GuideWindow *guideFor(uint64_t ident);
void guide_test_eval_view(WKWebView *view, uint64_t token, NSString *script);
void guide_test_snapshot_views(NSView *content, NSArray<WKWebView *> *views, NSView *overlay, uint64_t token);
void guide_test_set_appearance(NSWindow *window, BOOL dark);
#endif
