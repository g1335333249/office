$ErrorActionPreference = 'Stop'
Add-Type -TypeDefinition @'
using System;
using System.Runtime.InteropServices;
public static class WindowTest {
  private delegate bool EnumProc(IntPtr hwnd, IntPtr data);
  [DllImport("user32.dll")] private static extern bool EnumWindows(EnumProc callback, IntPtr data);
  [DllImport("user32.dll")] private static extern uint GetWindowThreadProcessId(IntPtr hwnd, out uint pid);
  [DllImport("user32.dll", CharSet=CharSet.Unicode)] private static extern int GetWindowText(IntPtr hwnd, System.Text.StringBuilder text, int size);
  // MainWindowHandle can refer to Tao's event target during startup.
  public static IntPtr FindChatWindow(uint pid) {
    IntPtr found = IntPtr.Zero;
    EnumWindows((hwnd, data) => {
      uint owner;
      GetWindowThreadProcessId(hwnd, out owner);
      if (owner != pid || !IsWindowVisible(hwnd)) return true;
      var title = new System.Text.StringBuilder(256);
      GetWindowText(hwnd, title, title.Capacity);
      if (title.ToString() != "蓝信 · LanChat") return true;
      found = hwnd;
      return false;
    }, IntPtr.Zero);
    return found;
  }
  [DllImport("user32.dll")] public static extern bool IsHungAppWindow(IntPtr hwnd);
  [DllImport("user32.dll")] public static extern bool IsIconic(IntPtr hwnd);
  [DllImport("user32.dll")] public static extern int GetClassName(IntPtr hwnd, System.Text.StringBuilder name, int size);
  [DllImport("user32.dll")] public static extern bool IsWindowVisible(IntPtr hwnd);
  [DllImport("user32.dll")] public static extern bool PostMessage(IntPtr hwnd, uint msg, IntPtr wparam, IntPtr lparam);
  [DllImport("user32.dll")] public static extern bool ShowWindowAsync(IntPtr hwnd, int cmd);
}
'@
$runtime = "${env:ProgramFiles(x86)}\Microsoft\EdgeWebView\Application"
if (!(Test-Path "$runtime\*\msedgewebview2.exe")) {
  choco install webview2-runtime --yes --no-progress
  if ($LASTEXITCODE) { throw 'WebView2 runtime unavailable' }
}
Get-ChildItem "$runtime\*\msedgewebview2.exe"
$process = Start-Process -FilePath (Resolve-Path 'target/release/lanchat.exe') -PassThru
function Wait-ForWindowState([scriptblock]$Condition) {
  for ($i=0; $i -lt 200; $i++) {
    $process.Refresh()
    if ($process.HasExited) { throw "App exited with code $($process.ExitCode)" }
    if (& $Condition) { return }
    Start-Sleep -Milliseconds 200
  }
  if ($handle) {
    Write-Host "Visible $([WindowTest]::IsWindowVisible($handle)), iconic $([WindowTest]::IsIconic($handle)), hung $([WindowTest]::IsHungAppWindow($handle))"
  }
  throw "Timeout waiting for $Condition"
}
try {
  Wait-ForWindowState { [WindowTest]::FindChatWindow($process.Id) -ne [IntPtr]::Zero }
  $handle = [WindowTest]::FindChatWindow($process.Id)
  if ($handle -eq [IntPtr]::Zero) { throw 'Missing chat window' }
  Start-Sleep -Seconds 2
  $className = [System.Text.StringBuilder]::new(256)
  [void][WindowTest]::GetClassName($handle, $className, 256)
  Write-Host "Class $className, responding $($process.Responding)"
  if ($className.ToString() -eq 'Tao Thread Event Target') { throw 'Unexpected event window' }
  Write-Host "Minimizing 蓝信 · LanChat handle $handle"
  # WM_SYSCOMMAND / SC_MINIMIZE
  if (![WindowTest]::PostMessage($handle,0x112,0xF020,0)) { throw "Cannot send minimize" }
  Wait-ForWindowState { ![WindowTest]::IsWindowVisible($handle) }
  Write-Host 'Minimize hid the window'
  $second = Start-Process -FilePath (Resolve-Path 'target/release/lanchat.exe') -PassThru
  if (!$second.WaitForExit(15000)) {
    Stop-Process -Id $second.Id
    throw 'A second instance stayed open'
  }
  Wait-ForWindowState { [WindowTest]::IsWindowVisible($handle) }
  Write-Host 'Second launch restored original chat window'
  if (![WindowTest]::PostMessage($handle,0x10,0,0)) { throw "Cannot send close" }
  Wait-ForWindowState { ![WindowTest]::IsWindowVisible($handle) }
  Start-Sleep -Seconds 1
  if ($process.HasExited) { throw 'Close terminated the app' }
  Write-Host 'Close hid the window and kept the process alive'
  # Exercise the exact same UI-thread message used by the tray and toast handlers.
  if (![WindowTest]::PostMessage($handle,0x8461,0,0)) { throw 'Cannot request restore' }
  Wait-ForWindowState { [WindowTest]::IsWindowVisible($handle) }
  Write-Host 'Tray restore message displayed the original window'
} finally {
  if (!$process.HasExited) { Stop-Process -Id $process.Id }
}
