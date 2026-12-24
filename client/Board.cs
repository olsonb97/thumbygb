using System;
using System.Collections.Generic;
using System.IO;
using System.IO.Ports;
using System.Linq;
using System.Text.RegularExpressions;
using System.Threading;

namespace ThumbyGB;

public sealed class Board
{
    public string Port, Serial, Status;
    public bool Stock;
    public Profile Installed;
    public bool Ready => !Stock && Installed != null && Status != null && Status.Contains("dirty=0 ") &&
                         Status.Contains("stopped=0");
    uint SaveSequence
    {
        get
        {
            if (Stock)
                return 0;
            var m = Regex.Match(Status ?? "", @"\bseq=(\d+)\b");
            if (!m.Success)
                throw new IOException("Cannot determine the installed save.");
            return uint.Parse(m.Groups[1].Value);
        }
    }
    public bool HasSave => SaveSequence != 0;

    public static Board Find(Board previous = null)
    {
        Board connected = null;
        foreach (var candidate in UsbPorts.Enumerate())
        {
            if (!candidate.Stock)
            {
                try
                {
                    candidate.Identify(previous);
                }
                catch (TimeoutException)
                {
                    continue;
                }
            }
            if (connected != null)
                throw new IOException("Connect only one Thumby at a time.");
            connected = candidate;
        }
        return connected;
    }

    void Identify(Board previous)
    {
        using (var port = Open())
        {
            Verify(port);
            var game = Regex.Match(Status, @"\bgame=([a-fA-F0-9]{8})\b");
            // Older firmware reports its game only with a full flash check.
            if (!game.Success && previous != null && previous.Serial == Serial && previous.Port == Port &&
                !previous.Stock)
            {
                Installed = previous.Installed;
                return;
            }
            uint id = game.Success ? Hex(game.Groups[1].Value) : new Meta(port).Id;
            Installed = Profile.All.SingleOrDefault(g => g.Id == id);
        }
    }

    SerialPort Open()
    {
        var p = new SerialPort(Port, 115200)
        {
            ReadTimeout = 3000,
            WriteTimeout = 2500,
            NewLine = "\n",
            DtrEnable = true,
            ReadBufferSize = 32768
        };
        try
        {
            p.Open();
            p.DiscardInBuffer();
            return p;
        }
        catch
        {
            p.Dispose();
            throw;
        }
    }

    static string Ask(SerialPort p, string cmd)
    {
        p.Write("TGB" + (cmd == "?" ? "" : " ") + cmd + "\n");
        return p.ReadLine().Trim();
    }

    void Verify(SerialPort p)
    {
        var line = Ask(p, "?");
        var m = Regex.Match(line, @"^THGB1 ([A-Fa-f0-9]{16}) ");
        if (!m.Success || Serial != null && Serial != m.Groups[1].Value)
            throw new IOException("Unexpected USB device.");
        Serial = m.Groups[1].Value;
        Status = line;
    }

    static uint Hex(string a)
    {
        return Convert.ToUInt32(a, 16);
    }

    static int HexDigit(char c)
    {
        if (c >= '0' && c <= '9') return c - '0';
        if (c >= 'a' && c <= 'f') return c - 'a' + 10;
        if (c >= 'A' && c <= 'F') return c - 'A' + 10;
        throw new IOException("Invalid USB data.");
    }

    static byte[] Bytes(string line, int count)
    {
        if (line.Length != count * 2)
            throw new IOException("Unexpected USB response length.");
        var bytes = new byte[count];
        for (int i = 0; i < count; i++)
            bytes[i] = (byte)((HexDigit(line[2 * i]) << 4) | HexDigit(line[2 * i + 1]));
        return bytes;
    }

    sealed class Meta
    {
        public uint Firmware, Id, Seq, Options, Checksum;
        public string Raw;

        public Meta(SerialPort s)
        {
            Raw = Ask(s, "CHECK");
            string[] a = Raw.Split(' ');
            if (a.Length != 6 || a[0] != "CHECK")
                throw new IOException("Device check failed.");
            Firmware = Hex(a[1]);
            Id = Hex(a[2]);
            Seq = uint.Parse(a[3]);
            Options = uint.Parse(a[4]);
            Checksum = Hex(a[5]);
        }
    }

    static byte[] ReadSave(SerialPort s, Meta meta, Action<string> report)
    {
        if (meta.Seq == 0)
            return null;
        byte[] buffer = new byte[32768];
        for (int i = 0; i < 128; i++)
        {
            if (i % 16 == 0)
                report($"Reading save   {100 * i / 128}%");
            Bytes(Ask(s, "READ " + i), 256).CopyTo(buffer, i * 256);
        }
        if (FirmwareImage.Crc(buffer) != meta.Checksum || new Meta(s).Raw != meta.Raw)
            throw new IOException("Save changed during transfer. Try again after saving.");
        return buffer;
    }

    Meta Inspect(SerialPort s, Action<string> report, out Profile game, out byte[] data)
    {
        uint expected = SaveSequence;
        Verify(s);
        if (!Status.Contains("dirty=0 ") || Status.Contains("stopped=1"))
            throw new IOException("Device busy or stopped. Transfer cancelled.");
        report("Checking installed game…");
        var meta = new Meta(s);
        if (expected != meta.Seq)
            throw new IOException("The save has changed. Try again after saving.");
        game = Profile.All.SingleOrDefault(p => p.Id == meta.Id);
        if (game == null || game != Installed)
            throw new IOException("Installed game changed or unsupported. Reconnect the Thumby.");
        data = ReadSave(s, meta, report);
        return meta;
    }

    public void Download(string path, bool replace, Action<string> report)
    {
        if (!Ready || !HasSave)
            throw new IOException("No save available to download.");
        using (var s = Open())
        {
            Inspect(s, report, out var game, out var data);
            LocalFiles.WriteSave(game, path, data, replace);
            report("Downloaded " + Path.GetFileName(path) + ".");
        }
    }

    public static byte[] UploadImage(Profile game, byte[] save)
    {
        if (game == null || !game.Valid(save))
            throw new IOException("Invalid save. Upload cancelled.");
        // Empty firmware payload directs every UF2 block to the two save slots.
        return FirmwareImage.Uf2(Array.Empty<byte>(), FirmwareImage.Slots(game, save));
    }

    public void Upload(byte[] save, Action<string> report)
    {
        if (!Ready)
            throw new IOException("Device not ready.");
        var uf2 = UploadImage(Installed, save);
        if (Drives().Length != 0)
            throw new IOException("Disconnect existing RPI-RP2 drives.");
        Meta before;
        BootDriveWindow bootWindow;
        using (var p = Open())
        {
            before = Inspect(p, report, out _, out var current);
            if (current != null && current.SequenceEqual(save))
            {
                report("The saves already match.");
                return;
            }
            bootWindow = EnterBoot(p, before, report);
        }
        WriteAndVerify(bootWindow, uf2, Installed, before.Firmware, before.Options, save, true, report);
    }

    static string Raw(SerialPort p, string code)
    {
        p.Write(code + "\u0004");
        if (p.ReadChar() != 'O' || p.ReadChar() != 'K')
            throw new IOException("Stock console did not respond.");
        string data = p.ReadTo("\u0004").Trim(), err = p.ReadTo("\u0004");
        if (p.ReadChar() != '>' || err.Length != 0)
            throw new IOException("Could not verify the original Thumby.");
        return data;
    }

    void PreserveStock(SerialPort p, LocalFiles files, Action<string> report)
    {
        p.Write("\r\u0003\u0003");
        Thread.Sleep(200);
        p.DiscardInBuffer();
        p.Write("\r\u0001");
        p.ReadTo("raw REPL; CTRL-B to exit\r\n>");
        Serial =
            Raw(p, "import machine,os,ubinascii,uctypes,gc\nassert 'thumby.cfg' in " +
                   "os.listdir()\ngc.collect()\nprint(ubinascii.hexlify(machine.unique_id()).decode())")
                .ToUpperInvariant();
        if (!Regex.IsMatch(Serial, "^[0-9A-F]{16}$"))
            throw new IOException("Invalid board ID.");
        byte[] original = new byte[0x200000];
        for (int pass = 0; pass < 2; pass++)
            for (int i = 0; i < 512; i++)
            {
                if (i % 8 == 0)
                    report($"Reading original firmware   {pass + 1}/2   ·   {100 * i / 512}%");
                var b = Bytes(Raw(p, "print(ubinascii.hexlify(uctypes.bytes_at(" + (0x10000000 + i * 4096) +
                                         ",4096)).decode())"),
                              4096);
                if (pass == 0)
                    b.CopyTo(original, i * 4096);
                else
                    for (int j = 0; j < 4096; j++)
                        if (b[j] != original[4096 * i + j])
                            throw new IOException("Stock backup reads differ. Stopping.");
            }
        files.Stock(Serial, original);
    }

    static string[] Drives()
    {
        var result = new List<string>();
        foreach (var d in DriveInfo.GetDrives())
        {
            if (d.DriveType != DriveType.Removable)
                continue;
            string info = Path.Combine(d.Name, "INFO_UF2.TXT");
            if (File.Exists(info) && File.ReadAllText(info).Contains("Board-ID: RPI-RP2"))
                result.Add(d.Name);
        }
        return result.ToArray();
    }

    public void Flash(Cartridge cart, bool sound, LocalFiles files, Action<string> report,
                      int zoomStep = Cartridge.MaxZoomStep)
    {
        report("Validating cartridge…");
        byte[] image = cart.Package(sound, zoomStep);
        uint options = BitConverter.ToUInt32(image, FirmwareImage.MetadataOffset + 16);
        uint expected = FirmwareImage.Crc(image);
        if (Drives().Length != 0)
            throw new IOException(
                "Disconnect any existing RPI-RP2 drives and restart the Thumby normally.");
        byte[] uf2, save;
        BootDriveWindow bootWindow;
        using (var p = Open())
        {
            Meta before = null;
            Profile installed = null;
            byte[] current = null;
            if (!Stock)
                before = Inspect(p, report, out installed, out current);
            var plan = new FlashPlan(cart, image, installed, current);
            if (Stock)
                PreserveStock(p, files, report);
            save = plan.Save;
            uf2 = plan.Uf2;
            bootWindow = EnterBoot(p, before, report);
        }
        WriteAndVerify(bootWindow, uf2, cart.Game, expected, options, save, false, report);
    }

    BootDriveWindow EnterBoot(SerialPort p, Meta before, Action<string> report)
    {
        if (Drives().Length != 0)
            throw new IOException("Unexpected boot drive.");
        report("Waiting for the Thumby boot drive…");
        var bootWindow = new BootDriveWindow();
        if (Stock)
            p.Write("machine.bootloader()\u0004");
        else if (new Meta(p).Raw != before.Raw || Ask(p, "BOOT") != "BOOT")
            throw new IOException("Device changed. Wait for saving to finish.");
        return bootWindow;
    }

    void WriteAndVerify(BootDriveWindow bootWindow, byte[] uf2, Profile game, uint expected, uint options,
                        byte[] save, bool upload, Action<string> report)
    {
        string[] drives = new string[0];
        for (int i = 0; i < 80 && drives.Length == 0; i++)
        {
            Thread.Sleep(250);
            drives = Drives();
        }
        if (drives.Length != 1)
            throw new IOException("Could not identify a single RP2040 boot drive.");
        bootWindow.Dismiss(drives[0]);
        Thread.Sleep(500);
        if (!drives.SequenceEqual(Drives()))
            throw new IOException("Boot drive changed.");
        report(upload ? "Uploading save. Keep USB connected…" : "Writing firmware. Keep USB connected…");
        using (var fs = new FileStream(Path.Combine(drives[0], "THUMBY.UF2"), FileMode.CreateNew,
                                       FileAccess.Write, FileShare.None)) fs.Write(uf2, 0, uf2.Length);
        report("Verifying firmware and save after restart…");
        Thread.Sleep(1600);
        for (int i = 0; i < 60; i++)
        {
            Thread.Sleep(350);
            Board b;
            try
            {
                b = Find();
            }
            catch (IOException)
            {
                continue;
            }
            catch (UnauthorizedAccessException)
            {
                continue;
            }
            if (b == null || b.Stock || b.Serial != Serial)
                continue;
            using (var p = b.Open())
            {
                b.Verify(p);
                var after = new Meta(p);
                if (after.Firmware != expected || after.Id != game.Id || after.Options != options ||
                    b.Status.Contains("stopped=1"))
                    throw new IOException("Firmware verification failed. Check the device.");
                byte[] check = ReadSave(p, after, report);
                if ((save == null) != (check == null) || save != null && !save.SequenceEqual(check))
                    throw new IOException("Save verification failed. Check the device.");
                report(upload ? "Save uploaded and verified."
                       : save == null ? "Installed and verified. Ready for a new game."
                                      : "Installed and verified. Your save is on the Thumby.");
                return;
            }
        }
        throw new IOException("Restart not verified. Check the device.");
    }
}
