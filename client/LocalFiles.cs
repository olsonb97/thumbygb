using System;
using System.IO;
using System.Linq;

namespace ThumbyGB;

public sealed class LocalFiles
{
    public readonly string Root;

    public LocalFiles(string root)
    {
        Root = root;
    }

    public static void Store(string name, byte[] data)
    {
        Directory.CreateDirectory(Path.GetDirectoryName(name));
        if (!File.Exists(name))
            WriteVerified(name, data, false);
        if (!File.ReadAllBytes(name).SequenceEqual(data))
            throw new IOException("Stored backup differs. Stopping.");
    }

    public static byte[] ReadSave(Profile p, string path)
    {
        using (var f = File.OpenRead(path))
        {
            if (f.Length != 32768)
                throw new IOException("Invalid save size.");
            using var reader = new BinaryReader(f);
            var save = reader.ReadBytes(32768);
            if (!p.Valid(save))
                throw new IOException("Invalid save for " + p.Title + ".");
            return save;
        }
    }

    public static void WriteSave(Profile p, string path, byte[] save, bool replace)
    {
        if (!p.Valid(save))
            throw new IOException("Device save failed validation.");
        WriteVerified(path, save, replace);
        if (!ReadSave(p, path).SequenceEqual(save))
            throw new IOException("Save readback failed.");
    }

    static void WriteVerified(string path, byte[] data, bool replace)
    {
        string temp = Path.Combine(Path.GetDirectoryName(path), Guid.NewGuid().ToString("N") + ".tmp");
        try
        {
            using (var f = new FileStream(temp, FileMode.CreateNew, FileAccess.Write, FileShare.None))
            {
                f.Write(data, 0, data.Length);
                f.Flush(true);
            }
            if (!File.ReadAllBytes(temp).SequenceEqual(data))
                throw new IOException("Save verification failed.");
            if (replace && File.Exists(path))
                File.Replace(temp, path, null);
            else
                File.Move(temp, path);
        }
        finally
        {
            if (File.Exists(temp))
                File.Delete(temp);
        }
    }

    public void Stock(string id, byte[] data)
    {
        if (data.Length != 0x200000)
            throw new IOException("Incomplete original flash.");
        var dir = Path.Combine(Root, "Recovery", id);
        var name = Path.Combine(dir, FirmwareImage.Hash(data));
        Store(name + ".bin", data);
        Store(name + ".uf2", FirmwareImage.Uf2(data));
    }
}
