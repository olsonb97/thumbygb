using System;
using System.IO;
using System.Security.Cryptography;

namespace ThumbyGB;

public static class FirmwareImage
{
    public const int MetadataOffset = 0x70000;
    public const int RomOffset = 0x80000;
    public const int GameEnd = 0x180000;
    const int SaveOffset = 0x1e0000;
    const int SaveRegionSize = 0x20000;

    static readonly uint[] CrcTable = BuildCrcTable();

    static uint[] BuildCrcTable()
    {
        var table = new uint[256];
        for (uint i = 0; i < table.Length; i++)
        {
            uint value = i;
            for (int j = 0; j < 8; j++)
                value = (value >> 1) ^ ((value & 1) != 0 ? 0xedb88320u : 0);
            table[i] = value;
        }
        return table;
    }

    public static byte[] Blank(int size)
    {
        var p = new byte[size];
        for (int i = 0; i < size; i++)
            p[i] = 255;
        return p;
    }

    public static void Put(byte[] p, int i, uint n)
    {
        BitConverter.GetBytes(n).CopyTo(p, i);
    }

    public static uint Crc(byte[] p, int offset = 0, int n = -1)
    {
        uint c = 0xffffffff;
        if (n < 0)
            n = p.Length - offset;
        for (int i = offset; i < offset + n; i++)
            c = (c >> 8) ^ CrcTable[(byte)(c ^ p[i])];
        return ~c;
    }

    public static string Hash(byte[] p)
    {
        using (var h = SHA256.Create()) return BitConverter.ToString(h.ComputeHash(p))
            .Replace("-", "")
            .ToLowerInvariant();
    }

    public static byte[] Slots(Profile game, byte[] save)
    {
        var slot = Blank(SaveRegionSize);
        if (save == null)
            return slot;
        if (!game.Valid(save))
            throw new IOException("Save checksum failed. Flash cancelled.");
        Put(slot, 0, 0x31564754);
        Put(slot, 4, game.Id);
        Put(slot, 8, 1);
        Put(slot, 12, Crc(save));
        Put(slot, 16, Crc(slot, 0, 16));
        save.CopyTo(slot, 4096);
        return slot;
    }

    public static byte[] Uf2(byte[] image, byte[] slots = null, int length = -1)
    {
        if (length < 0)
            length = image.Length;
        if (length > image.Length)
            throw new ArgumentOutOfRangeException(nameof(length));
        if (length % 4096 != 0 || length > 0x200000 ||
            (slots != null && (slots.Length != SaveRegionSize || length > SaveOffset)))
            throw new ArgumentException("Flash bounds");
        int count = (length + (slots == null ? 0 : slots.Length)) / 256;
        byte[] result = new byte[count * 512];
        for (int i = 0; i < count; i++)
        {
            int offset = i * 256, j = i * 512;
            bool save = offset >= length;
            int pos = save ? offset - length : offset;
            Put(result, j, 0xa324655);
            Put(result, j + 4, 0x9e5d5157);
            Put(result, j + 8, 0x2000);
            Put(result, j + 12, (uint)(0x10000000 + (save ? SaveOffset : 0) + pos));
            Put(result, j + 16, 256);
            Put(result, j + 20, (uint)i);
            Put(result, j + 24, (uint)count);
            Put(result, j + 28, 0xe48bff56);
            Buffer.BlockCopy(save ? slots : image, pos, result, j + 32, 256);
            Put(result, j + 508, 0x0ab16f30);
        }
        return result;
    }
}

public sealed class FlashPlan
{
    public readonly byte[] Save, Uf2;

    public FlashPlan(Cartridge cart, byte[] image, Profile installed, byte[] current)
    {
        if (current != null && (installed == null || !installed.Valid(current)))
            throw new IOException("Device save failed validation.");
        bool same = installed == cart.Game;
        Save = same ? current : null;
        // Same-game updates skip the ROM and both save slots.
        Uf2 = same ? FirmwareImage.Uf2(image, length: FirmwareImage.RomOffset)
                   : FirmwareImage.Uf2(image, FirmwareImage.Slots(cart.Game, null));
    }
}
