using System;
using System.Linq;

namespace ThumbyGB;

public sealed class Profile
{
    public string Title { get; private set; }
    public string Language { get; private set; }
    public string DefaultSaveName { get; private set; }
    public string RomHash { get; private set; }
    public int Size { get; private set; }
    public uint Id { get; private set; }
    public bool SupportsSound { get; private set; }
    public Func<byte[], bool> Valid { get; private set; }

    private Profile() { }

    public override string ToString()
    {
        return Title + "   ·   " + Language;
    }

    public static readonly Profile[] All =
    {
        new Profile
        {
            Title = "Pokémon Yellow",
            Language = "English",
            DefaultSaveName = "Pokemon Yellow.sav",
            Size = 0x100000,
            Id = 0x7d527d62,
            RomHash = "8cbaa499397e4f1a679c992ea9382a2dd7942ab398b48c19829c2d9529de47bf",
            SupportsSound = true,
            Valid = ValidYellowSave
        }
    };

    public static Profile Match(byte[] file)
    {
        string digest = FirmwareImage.Hash(file);
        return All.FirstOrDefault(p => file.Length == p.Size && p.RomHash == digest);
    }

    static bool ValidYellowSave(byte[] save)
    {
        if (save == null || save.Length != 32768 || save[0x2f2c] > 6 ||
            Array.IndexOf(save, (byte)80, 0x2598, 11) < 0)
            return false;
        int sum = 0;
        for (int i = 0x2598; i <= 0x3523; i++)
            sum += save[i];
        return (sum & 255) == 255;
    }
}
