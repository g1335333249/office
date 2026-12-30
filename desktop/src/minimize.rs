// Windows does not consistently send a Tauri Resized event on minimize.
// Route native minimize requests through our regular close-to-tray handler.
use windows_sys::Win32::{
    Foundation::{HWND, LPARAM, LRESULT, WPARAM},
    UI::{
        Shell::{DefSubclassProc, RemoveWindowSubclass, SetWindowSubclass},
        WindowsAndMessaging::{
            PostMessageW, SC_MINIMIZE, SIZE_MINIMIZED, WM_CLOSE, WM_NCDESTROY, WM_SIZE, WM_SYSCOMMAND,
        },
    },
};

unsafe extern "system" fn window_proc(
    hwnd: HWND, msg: u32, w: WPARAM, l: LPARAM, id: usize, _: usize,
) -> LRESULT {
    match msg {
        WM_SYSCOMMAND if (w & 0xfff0) == SC_MINIMIZE as usize => {
            if PostMessageW(hwnd, WM_CLOSE, 0, 0) != 0 {
                return 0;
            }
        }
        WM_SIZE if w == SIZE_MINIMIZED as usize => {
            PostMessageW(hwnd, WM_CLOSE, 0, 0);
        }
        WM_NCDESTROY => {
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
    Ok(())
}
