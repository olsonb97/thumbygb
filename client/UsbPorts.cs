using Microsoft.Win32;
using System;
using System.Collections.Generic;
using System.IO.Ports;

namespace ThumbyGB;

static class UsbPorts
{
    public static IEnumerable<Board> Enumerate()
    {
        var live = new HashSet<string>(SerialPort.GetPortNames(), StringComparer.OrdinalIgnoreCase);
        using (var root = Registry.LocalMachine.OpenSubKey(@"SYSTEM\CurrentControlSet\Enum\USB"))
        {
            if (root == null)
                yield break;
            foreach (string pid in new[] { "000A", "0005" })
            {
                using (var key = root.OpenSubKey(@"VID_2E8A&PID_" + pid + "&MI_00"))
                {
                    if (key == null)
                        continue;
                    foreach (string name in key.GetSubKeyNames())
                    {
                        using (var sub = key.OpenSubKey(name + @"\Device Parameters"))
                        {
                            var port = sub?.GetValue("PortName") as string;
                            if (live.Contains(port))
                                yield return new Board { Port = port, Stock = pid == "0005" };
                        }
                    }
                }
            }
        }
    }
}
