//go:build studio

#pragma once
#import <AppKit/AppKit.h>

@interface StudioAddressBar : NSView <NSTextFieldDelegate>
@property(readonly, strong) NSTextField *field;
@property(readonly, strong) NSTextField *loadingLabel;
@property(readonly, strong) NSTextField *messageLabel;
@property(readonly) CGFloat height;
@property(copy) void (^loadAddress)(NSURL *);
@property(copy) void (^layoutChanged)(void);
- (instancetype)initWithHandle:(uintptr_t)handle;
- (void)loadingAddress:(NSURL *)url;
- (void)showDocument:(NSURL *)url;
- (void)loadFailed;
@end
