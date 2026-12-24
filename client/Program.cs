using System;
using System.Windows.Forms;

namespace ThumbyGB;

static class Program
{
    [System.Runtime.InteropServices.DllImport("user32.dll")]
    internal static extern bool SetProcessDPIAware();

    [STAThread]
    public static void Main()
    {
        SetProcessDPIAware();
        Application.EnableVisualStyles();
        Application.SetCompatibleTextRenderingDefault(false);
        var root = AppDomain.CurrentDomain.BaseDirectory;
        Application.Run(new MainForm(new LocalFiles(root)));
    }
}
