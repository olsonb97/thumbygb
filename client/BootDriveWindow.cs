using System;
using System.Collections.Generic;
using System.Diagnostics;
using System.IO;
using System.Runtime.InteropServices;
using System.Threading;

namespace ThumbyGB;

// AutoPlay can open the boot volume while the companion is copying the UF2.
internal sealed class BootDriveWindow
{
    delegate bool EnumCallback(IntPtr window, IntPtr state);

    [DllImport("user32.dll")]
    static extern bool EnumWindows(EnumCallback callback, IntPtr state);

    [DllImport("user32.dll", CharSet = CharSet.Unicode)]
    static extern IntPtr FindWindowEx(IntPtr parent, IntPtr after, string className, string title);

    readonly HashSet<IntPtr> existing = new HashSet<IntPtr>();
    readonly bool captured;

    public BootDriveWindow()
    {
        captured = EnumWindows((window, _) =>
        {
            existing.Add(window);
            return true;
        }, IntPtr.Zero);
    }

    public void Dismiss(string root)
    {
        if (!captured)
            return;

        // Explorer can be busy. Never block the USB transfer on a shell call.
        var timer = Stopwatch.StartNew();
        var worker = new Thread(() =>
        {
            try
            {
                if (new DriveInfo(root).VolumeLabel != "RPI-RP2")
                    return;
                dynamic shell = Activator.CreateInstance(Type.GetTypeFromProgID("Shell.Application"));
                while (timer.ElapsedMilliseconds < 4000)
                {
                    if (!Directory.Exists(root) || TryDismiss((object)shell.Windows(), root, timer))
                        return;
                    Thread.Sleep(150);
                }
            }
            catch (Exception e)
            {
                Debug.WriteLine(e.Message);
            }
        }) { IsBackground = true };
        worker.SetApartmentState(ApartmentState.STA);
        worker.Start();
    }

    static bool AtRoot(string url, string root) =>
        Uri.TryCreate(url, UriKind.Absolute, out var uri) && uri.IsFile && !uri.IsUnc &&
        string.Equals(uri.LocalPath, root, StringComparison.OrdinalIgnoreCase);

    bool TryDismiss(dynamic windows, string root, Stopwatch timer)
    {
        var seen = new HashSet<IntPtr>();
        dynamic candidate = null;
        IntPtr target = IntPtr.Zero;
        int count = windows.Count;
        for (int i = 0; i < count; i++)
        {
            dynamic window = windows.Item(i);
            if (window == null)
                continue;
            var handle = new IntPtr((long)window.HWND);
            if (handle == IntPtr.Zero || existing.Contains(handle))
                continue;
            if (handle == target)
                return false;
            if (!seen.Add(handle) || !AtRoot((string)window.LocationURL, root))
                continue;
            if (!string.Equals(Path.GetFileName((string)window.FullName), "explorer.exe",
                               StringComparison.OrdinalIgnoreCase))
                continue;
            if (candidate != null)
                return false;
            candidate = window;
            target = handle;
        }
        if (candidate == null || !AtRoot((string)candidate.LocationURL, root))
            return false;

        // Some Windows 11 builds expose only the active tab through Shell.Windows.
        var tab = FindWindowEx(target, IntPtr.Zero, "ShellTabWindowClass", null);
        if (tab != IntPtr.Zero && FindWindowEx(target, tab, "ShellTabWindowClass", null) != IntPtr.Zero)
            return false;
        if (timer.ElapsedMilliseconds >= 4000 || !Directory.Exists(root))
            return false;
        candidate.Quit();
        return true;
    }
}
