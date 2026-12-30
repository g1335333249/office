$ErrorActionPreference = 'Stop'
Add-Type -TypeDefinition @'
using System;
using System.Runtime.InteropServices;
public static class WindowTest {
  [DllImport("user32.dll")] public static extern bool IsWindowVisible(IntPtr hwnd);
  [DllImport("user32.dll")] public static extern bool PostMessage(IntPtr hwnd, uint msg, IntPtr wparam, IntPtr lparam);
  [DllImport("user32.dll")] public static extern bool ShowWindowAsync(IntPtr hwnd, int cmd);
}
'@
$process = Start-Process -FilePath (Resolve-Path 'target/release/lanchat.exe') -PassThru
function Wait-ForWindowState([scriptblock]$Condition) {
  for ($i=0; $i -lt 100; $i++) {
    $process.Refresh()
    if ($process.HasExited) { throw "App exited with code $($process.ExitCode)" }
    if (& $Condition) { return }
    Start-Sleep -Milliseconds 200
  }
  throw "Timeout waiting for $Condition"
}
try {
  Wait-ForWindowState { $process.MainWindowHandle -ne [IntPtr]::Zero }
  $handle = $process.MainWindowHandle
  Start-Sleep -Seconds 2
  Write-Host "Minimizing $($process.MainWindowTitle) handle $handle"
  # WM_SYSCOMMAND / SC_MINIMIZE
  [void][WindowTest]::PostMessage($handle,0x112,0xF020,0)
  Wait-ForWindowState { ![WindowTest]::IsWindowVisible($handle) }
  Write-Host 'Minimize hid the window'
  [void][WindowTest]::ShowWindowAsync($handle,9)
  Wait-ForWindowState { [WindowTest]::IsWindowVisible($handle) }
  [void][WindowTest]::PostMessage($handle,0x10,0,0)
  Wait-ForWindowState { ![WindowTest]::IsWindowVisible($handle) }
  Start-Sleep -Seconds 1
  if ($process.HasExited) { throw 'Close terminated the app' }
  Write-Host 'Close hid the window and kept the process alive'
} finally {
  if (!$process.HasExited) { Stop-Process -Id $process.Id }
}
