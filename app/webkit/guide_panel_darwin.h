//go:build studio

#pragma once

#include "guide_darwin.h"

void guide_panel_open(guide_open_options options, uintptr_t handle, const char *page);

void guide_panel_test_eval(uint64_t id, uint64_t token, const char *js);
void guide_panel_test_navigation(uint64_t id, uint64_t token, const char *url, int panel);
void guide_panel_test_schemes(uint64_t id, uint64_t token);
void guide_panel_test_resize(uint64_t id, uint64_t token, int width);

#ifdef __OBJC__
@interface GuidePanelWindow : GuideWindow
@property(readonly) WKWebView *panel;
@end
#endif
