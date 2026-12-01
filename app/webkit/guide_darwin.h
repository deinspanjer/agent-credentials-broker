#include <stddef.h>
#include <stdint.h>

// Opens guide window id: a strip view and a page view with a
// non-persistent data store of its own, loading url. start, or NULL, runs
// in the guide's content world when each main-frame document starts. Safe
// to call from any thread. anchor and proxyPort are for tests: a server
// certificate (DER) to trust, and an HTTP CONNECT proxy on 127.0.0.1 for
// every connection of the page view. Pass NULL, 0, and 0 otherwise.
void guide_open(uint64_t id, const char *title, const char *url, const char *start, int visible,
                const void *anchor, size_t anchorLength, int proxyPort);

// Runs body as an async function in the page view's guide content world,
// with the argument named input. The result reaches goGuideResult.
void guide_call(uint64_t id, uint64_t seq, const char *body, const char *input);

// Runs body as an async function in the page view's guide content world,
// with the argument named input, for the guide studio. The result reaches
// goGuideRun with token, or a failure when the window is gone.
void guide_run(uint64_t id, uint64_t token, const char *body, const char *input);

// Shows a strip state, as JSON, in the strip view.
void guide_strip(uint64_t id, const char *json);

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
// many user scripts the page view has, and the window title.
void guide_test_page(uint64_t id, uint64_t token);
