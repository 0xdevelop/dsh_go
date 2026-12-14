#include <windows.h>
#include <shellapi.h>
#include <string.h>

extern void dgWindowsTrayAction(int action);

#define DG_TRAY_MESSAGE (WM_APP + 41)
#define DG_TRAY_ID 41

static HWND dg_window;
static NOTIFYICONDATAW dg_icon;
static int dg_running;
static const wchar_t *dg_class_name = L"DSHGoTrayWindow";

static void dg_utf8_to_wide(const char *input, wchar_t *output, int length) {
  if (input == NULL) { output[0] = 0; return; }
  MultiByteToWideChar(CP_UTF8, 0, input, -1, output, length);
  output[length - 1] = 0;
}

static void dg_show_menu(HWND window) {
  POINT point;
  GetCursorPos(&point);
  HMENU menu = CreatePopupMenu();
  AppendMenuW(menu, MF_STRING, 1, L"Open Harness Manager");
  AppendMenuW(menu, MF_STRING, 2, dg_running ? L"Stop Service" : L"Start Service");
  AppendMenuW(menu, MF_STRING, 3, L"Open Logs");
  AppendMenuW(menu, MF_SEPARATOR, 0, NULL);
  AppendMenuW(menu, MF_STRING, 4, L"Quit");
  SetForegroundWindow(window);
  UINT command = TrackPopupMenu(menu, TPM_RETURNCMD | TPM_RIGHTBUTTON, point.x, point.y, 0, window, NULL);
  if (command != 0) dgWindowsTrayAction((int)command);
  DestroyMenu(menu);
  PostMessageW(window, WM_NULL, 0, 0);
}

static LRESULT CALLBACK dg_window_proc(HWND window, UINT message, WPARAM wparam, LPARAM lparam) {
  if (message == DG_TRAY_MESSAGE) {
    if (lparam == WM_LBUTTONUP) dgWindowsTrayAction(1);
    if (lparam == WM_RBUTTONUP || lparam == WM_CONTEXTMENU) dg_show_menu(window);
    return 0;
  }
  return DefWindowProcW(window, message, wparam, lparam);
}

static HICON dg_icon_from_pixels(int width, int height, const unsigned char *pixels) {
  BITMAPV5HEADER header;
  ZeroMemory(&header, sizeof(header));
  header.bV5Size = sizeof(header);
  header.bV5Width = width;
  header.bV5Height = -height;
  header.bV5Planes = 1;
  header.bV5BitCount = 32;
  header.bV5Compression = BI_BITFIELDS;
  header.bV5RedMask = 0x00FF0000;
  header.bV5GreenMask = 0x0000FF00;
  header.bV5BlueMask = 0x000000FF;
  header.bV5AlphaMask = 0xFF000000;
  void *bits = NULL;
  HDC dc = GetDC(NULL);
  HBITMAP color = CreateDIBSection(dc, (BITMAPINFO *)&header, DIB_RGB_COLORS, &bits, NULL, 0);
  ReleaseDC(NULL, dc);
  if (color == NULL || bits == NULL) return NULL;
  memcpy(bits, pixels, (size_t)width * (size_t)height * 4);
  HBITMAP mask = CreateBitmap(width, height, 1, 1, NULL);
  ICONINFO info;
  ZeroMemory(&info, sizeof(info));
  info.fIcon = TRUE;
  info.hbmColor = color;
  info.hbmMask = mask;
  HICON icon = CreateIconIndirect(&info);
  DeleteObject(color);
  DeleteObject(mask);
  return icon;
}

int dg_tray_start(const char *tooltip, const unsigned char *pixels, int width, int height) {
  HINSTANCE instance = GetModuleHandleW(NULL);
  WNDCLASSW cls = {0};
  cls.lpfnWndProc = dg_window_proc;
  cls.hInstance = instance;
  cls.lpszClassName = dg_class_name;
  RegisterClassW(&cls);
  dg_window = CreateWindowExW(0, dg_class_name, L"DSH Go", 0, 0, 0, 0, 0, HWND_MESSAGE, NULL, instance, NULL);
  if (dg_window == NULL) return 0;

  ZeroMemory(&dg_icon, sizeof(dg_icon));
  dg_icon.cbSize = sizeof(dg_icon);
  dg_icon.hWnd = dg_window;
  dg_icon.uID = DG_TRAY_ID;
  dg_icon.uFlags = NIF_MESSAGE | NIF_ICON | NIF_TIP;
  dg_icon.uCallbackMessage = DG_TRAY_MESSAGE;
  dg_icon.hIcon = NULL;
  if (pixels != NULL && width > 0 && height > 0) dg_icon.hIcon = dg_icon_from_pixels(width, height, pixels);
  if (dg_icon.hIcon == NULL) dg_icon.hIcon = LoadIconW(instance, MAKEINTRESOURCEW(1));
  if (dg_icon.hIcon == NULL) dg_icon.hIcon = LoadIconW(NULL, IDI_APPLICATION);
  dg_utf8_to_wide(tooltip, dg_icon.szTip, sizeof(dg_icon.szTip) / sizeof(wchar_t));
  return Shell_NotifyIconW(NIM_ADD, &dg_icon) ? 1 : 0;
}

void dg_tray_set_running(int running) { dg_running = running; }

void dg_tray_stop(void) {
  if (dg_window != NULL) {
    Shell_NotifyIconW(NIM_DELETE, &dg_icon);
    DestroyWindow(dg_window);
    dg_window = NULL;
  }
  UnregisterClassW(dg_class_name, GetModuleHandleW(NULL));
}
