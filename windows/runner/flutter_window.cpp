#include "flutter_window.h"

#include <optional>

#include "flutter/generated_plugin_registrant.h"
#include <multiview_desktop/multi_view_desktop_plugin.h>

FlutterWindow::FlutterWindow(const flutter::DartProject& project)
    : project_(project) {}

FlutterWindow::~FlutterWindow() {}

bool FlutterWindow::OnCreate() {
  if (!Win32Window::OnCreate()) {
    return false;
  }

  RECT frame = GetClientArea();
  const int width = frame.right - frame.left;
  const int height = frame.bottom - frame.top;

  MultiViewDesktopPrepareEngine(project_, GetHandle());
  MultiViewDesktopCreateMainView(GetHandle(), width, height, RegisterPlugins);
  const HWND flutter_hwnd =
      MultiViewDesktopGetFlutterHwnd(MultiViewDesktopGetMainViewId());
  if (flutter_hwnd != nullptr) {
    SetChildContent(flutter_hwnd);
  }
  CenterOnScreen();
  return true;
}

void FlutterWindow::OnDestroy() {
  Win32Window::OnDestroy();
}

LRESULT
FlutterWindow::MessageHandler(HWND hwnd, UINT const message,
                              WPARAM const wparam,
                              LPARAM const lparam) noexcept {
  LRESULT result = 0;

  if (message == WM_FONTCHANGE) {
    FlutterDesktopEngineReloadSystemFonts(MultiViewDesktopGetEngineRef());
  }
  if (MultiViewDesktopHandleWindowProc(hwnd, message, wparam, lparam,
                                       &result)) {
    return result;
  }

  const LRESULT base_result =
      Win32Window::MessageHandler(hwnd, message, wparam, lparam);

  // Recalculate the non-client frame when the window becomes visible or when
  // WS_EX_LAYERED is toggled (e.g. window opacity changes). Otherwise DWM can
  // paint a stale, non-functional native title bar over a hidden-title-bar
  // window.
  if (message == WM_SHOWWINDOW && wparam == TRUE) {
    SetWindowPos(hwnd, nullptr, 0, 0, 0, 0,
                 SWP_NOZORDER | SWP_NOOWNERZORDER | SWP_NOMOVE | SWP_NOSIZE |
                     SWP_NOACTIVATE | SWP_FRAMECHANGED);
  } else if (message == WM_STYLECHANGED && wparam == GWL_EXSTYLE &&
             lparam != 0) {
    const auto* style_struct = reinterpret_cast<const STYLESTRUCT*>(lparam);
    if (((style_struct->styleOld ^ style_struct->styleNew) & WS_EX_LAYERED) !=
        0) {
      SetWindowPos(hwnd, nullptr, 0, 0, 0, 0,
                   SWP_NOZORDER | SWP_NOOWNERZORDER | SWP_NOMOVE | SWP_NOSIZE |
                       SWP_NOACTIVATE | SWP_FRAMECHANGED);
    }
  }

  return base_result;
}
