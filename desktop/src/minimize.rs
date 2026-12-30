// Windows does not consistently send a Tauri Resized event on minimize.
// Hide directly on SC_MINIMIZE and handle programmatic minimize via WM_SIZE.
use windows_sys::Win32::{
    Foundation::{HWND, LPARAM, LRESULT, WPARAM},
    UI::{
        Shell::{DefSubclassProc, RemoveWindowSubclass, SetWindowSubclass},
        WindowsAndMessaging::{
            PostMessageW, ShowWindow, SetForegroundWindow, BringWindowToTop, SW_RESTORE, SW_HIDE, SC_MINIMIZE, SIZE_MINIMIZED, WM_CLOSE, WM_NCDESTROY, WM_SIZE, WM_SYSCOMMAND,
        },
    },
};

use std::sync::atomic::{AtomicIsize, Ordering};

static MAIN: AtomicIsize = AtomicIsize::new(0);
const SHOW_CHAT: u32 = 0x8000 + 0x461;

// Post from the tray, instance and toast callbacks without taking the WebView lock.
pub fn restore() {
    let hwnd = MAIN.load(Ordering::Acquire) as HWND;
    if !hwnd.is_null() {
        unsafe { PostMessageW(hwnd, SHOW_CHAT, 0, 0); }
    }
}

unsafe extern "system" fn window_proc(
    hwnd: HWND, msg: u32, w: WPARAM, l: LPARAM, id: usize, _: usize,
) -> LRESULT {
    match msg {
        SHOW_CHAT => {
            ShowWindow(hwnd, SW_RESTORE);
            BringWindowToTop(hwnd);
            SetForegroundWindow(hwnd);
            return 0;
        }
        WM_SYSCOMMAND if (w & 0xfff0) == SC_MINIMIZE as usize => {
            ShowWindow(hwnd, SW_HIDE);
            return 0;
        }
        WM_SIZE if w == SIZE_MINIMIZED as usize => {
            PostMessageW(hwnd, WM_CLOSE, 0, 0);
        }
        WM_NCDESTROY => {
            MAIN.store(0, Ordering::Release);
            RemoveWindowSubclass(hwnd, Some(window_proc), id);
        }
        _ => {}
    }
    DefSubclassProc(hwnd, msg, w, l)
}

pub fn install(window: &tauri::WebviewWindow) -> Result<(), Box<dyn std::error::Error>> {
    // Runs on the UI thread during setup. The callback owns no Rust pointers.
    let hwnd = window.hwnd()?.0 as HWND;
    if unsafe { SetWindowSubclass(hwnd, Some(window_proc), 1, 0) } == 0 {
        return Err("Unable to register the minimize handler".into());
    }
    MAIN.store(hwnd as isize, Ordering::Release);
    Ok(())
}
