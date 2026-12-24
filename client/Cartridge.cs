using System;
using System.IO;
using System.Text;

namespace ThumbyGB;

public sealed class Cartridge
{
    public const int MaxZoomStep = 10;
    public string Path { get; private set; }
    public Profile Game { get; private set; }

    private Cartridge()
    {
    }

    public static Cartridge Choose(Profile game, string path)
    {
        if (game == null)
            throw new ArgumentNullException(nameof(game));
        var cart = new Cartridge { Game = game, Path = System.IO.Path.GetFullPath(path) };
        cart.ReadRom();
        return cart;
    }

    byte[] ReadRom()
    {
        var file = new FileInfo(Path);
        if (!file.Exists)
            throw new IOException("Game file missing. Choose it again.");
        if (file.Length == Game.Size)
        {
            var rom = File.ReadAllBytes(Path);
            if (Profile.Match(rom) == Game)
                return rom;
        }
        throw new IOException("File does not match " + Game.Title + " (" + Game.Language +
                              "). Choose the original .gb or .gbc file.");
    }

    public byte[] Package(bool sound, int zoomStep = MaxZoomStep)
    {
        if (zoomStep < 0 || zoomStep > MaxZoomStep)
            throw new ArgumentOutOfRangeException(nameof(zoomStep));
        if (sound && !Game.SupportsSound)
            throw new IOException("Sound is unavailable for this game.");
        byte[] rom = ReadRom();
        var image = FirmwareImage.Blank(FirmwareImage.GameEnd);
        using (var stream = typeof(Cartridge).Assembly.GetManifestResourceStream("firmware.bin"))
        {
            if (stream == null || stream.Length >= FirmwareImage.MetadataOffset)
                throw new IOException("Invalid emulator template.");
            using (var dst = new MemoryStream(image)) stream.CopyTo(dst);
        }
        Encoding.ASCII.GetBytes("THGB1001").CopyTo(image, FirmwareImage.MetadataOffset);
        FirmwareImage.Put(image, FirmwareImage.MetadataOffset + 8, Game.Id);
        FirmwareImage.Put(image, FirmwareImage.MetadataOffset + 12, (uint)rom.Length);
        // Older images use zero in bits 8–11, which preserves the native crop.
        uint options = (sound ? 5u : 1u) | ((uint)(MaxZoomStep - zoomStep) << 8);
        FirmwareImage.Put(image, FirmwareImage.MetadataOffset + 16, options);
        FirmwareImage.Put(image, FirmwareImage.MetadataOffset + 20,
                          FirmwareImage.Crc(image, FirmwareImage.MetadataOffset, 20));
        rom.CopyTo(image, FirmwareImage.RomOffset);
        return image;
    }
}
