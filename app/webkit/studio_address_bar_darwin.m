//go:build studio

#include "studio_address_bar_darwin.h"
#include "_cgo_export.h"

static NSString *const addressRefusal = @"The studio opens only HTTPS addresses, such as https://example.com/settings.";

static NSString *displayAddress(NSURL *url) {
    if (!url) return @"";
    NSURLComponents *parts = [NSURLComponents componentsWithURL:url resolvingAgainstBaseURL:YES];
    parts.user = nil;
    parts.password = nil;
    return parts.string ?: @"";
}

@implementation StudioAddressBar {
    uintptr_t _handle;
    NSString *_document;
    NSString *_requested;
    BOOL _loading;
    BOOL _editing;
    NSURL *_typed;
}

- (instancetype)initWithHandle:(uintptr_t)handle {
    self = [super init];
    if (self) {
        _handle = handle;
        _field = [NSTextField new];
        _field.delegate = self;
        _field.usesSingleLineMode = YES;
        _field.lineBreakMode = NSLineBreakByTruncatingTail;
        _field.font = [NSFont systemFontOfSize:NSFont.systemFontSize];
        _field.accessibilityLabel = @"Page address";
        _loadingLabel = [NSTextField labelWithString:@"Loading…"];
        _messageLabel = [NSTextField labelWithString:@""];
        _loadingLabel.textColor = _messageLabel.textColor = NSColor.secondaryLabelColor;
        _loadingLabel.hidden = _messageLabel.hidden = YES;
        [self addSubview:_field];
        [self addSubview:_loadingLabel];
        [self addSubview:_messageLabel];
    }
    return self;
}

- (CGFloat)height {
    return self.messageLabel.hidden ? 44 : 68;
}

- (void)layout {
    [super layout];
    CGFloat width = NSWidth(self.bounds);
    CGFloat row = NSHeight(self.bounds) - 36;
    CGFloat loadingWidth = self.loadingLabel.hidden ? 0 : 80;
    self.field.frame = NSMakeRect(12, row, MAX(0, width - 24 - loadingWidth), 28);
    self.loadingLabel.frame = NSMakeRect(width - 80, row + 4, 68, 20);
    self.messageLabel.frame = NSMakeRect(12, 5, MAX(0, width - 24), 20);
}

- (void)drawRect:(NSRect)dirtyRect {
    [NSColor.windowBackgroundColor setFill];
    NSRectFill(dirtyRect);
}

- (void)showMessage:(NSString *)message {
    self.messageLabel.stringValue = message;
    self.messageLabel.hidden = message.length == 0;
    if (self.layoutChanged) self.layoutChanged();
    if (message.length) {
        NSAccessibilityPostNotificationWithUserInfo(self, NSAccessibilityAnnouncementRequestedNotification, @{
            NSAccessibilityAnnouncementKey: message, NSAccessibilityPriorityKey: @(NSAccessibilityPriorityMedium)
        });
    }
}

- (void)refreshField {
    self.loadingLabel.hidden = !_loading || _editing;
    if (!_editing) {
        self.field.stringValue = _requested ?: _document ?: @"";
    }
    self.needsLayout = YES;
}

- (void)loadingAddress:(NSURL *)url {
    _loading = YES;
    BOOL typed = _typed != nil && [_typed isEqual:url];
    _typed = nil;
    _requested = typed || !_document ? displayAddress(url) : nil;
    [self showMessage:@""];
    [self refreshField];
}

- (void)showDocument:(NSURL *)url {
    _loading = NO;
    _typed = nil;
    if (url) {
        _document = displayAddress(url);
        _requested = nil;
        [self showMessage:@""];
    }
    [self refreshField];
}

- (void)loadFailed {
    _loading = NO;
    if (_document) _requested = nil;
    [self refreshField];
    [self showMessage:_document ? @"The address didn't open. The page below is the one from before."
                               : @"The address didn't open. Press Return to try again."];
    if (!_document && !_editing) [self.window makeFirstResponder:self.field];
}

- (void)controlTextDidBeginEditing:(NSNotification *)notification {
    _editing = YES;
    NSTextView *editor = (NSTextView *)self.field.currentEditor;
    editor.automaticSpellingCorrectionEnabled = NO;
    editor.automaticTextReplacementEnabled = NO;
    editor.automaticQuoteSubstitutionEnabled = NO;
    editor.automaticDashSubstitutionEnabled = NO;
    editor.automaticTextCompletionEnabled = NO;
    [self refreshField];
}

- (void)controlTextDidChange:(NSNotification *)notification {
    [self showMessage:@""];
}

- (void)controlTextDidEndEditing:(NSNotification *)notification {
    _editing = NO;
    [self refreshField];
    if ([self.messageLabel.stringValue isEqualToString:addressRefusal]) [self showMessage:@""];
}

- (BOOL)control:(NSControl *)control textView:(NSTextView *)editor doCommandBySelector:(SEL)command {
    if (command == @selector(cancelOperation:)) {
        editor.string = _requested ?: _document ?: @"";
        [self showMessage:@""];
        [self.window makeFirstResponder:nil];
        return YES;
    }
    if (command != @selector(insertNewline:)) return NO;
    char *normalized = goStudioTypedAddress(_handle, (char *)editor.string.UTF8String);
    NSURL *address = normalized ? [NSURL URLWithString:@(normalized)] : nil;
    free(normalized);
    if (!address) {
        [self showMessage:addressRefusal];
        return YES;
    }
    _typed = address;
    if (self.loadAddress) self.loadAddress(address);
    return YES;
}
@end
