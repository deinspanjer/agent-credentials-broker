#include <stddef.h>
#include <stdint.h>

// Opens the app's window and runs the AppKit event loop. Call it from the
// main thread. It returns only when the app terminates.
void webkit_run(const char *title);

// Delivers the reply to message id. Safe to call from any thread. The bytes
// are copied before it returns.
void webkit_reply(uint64_t id, const void *bytes, size_t length);

#ifdef __OBJC__
#import <AppKit/AppKit.h>
NSMenu *mainMenu(NSString *title);
#endif
