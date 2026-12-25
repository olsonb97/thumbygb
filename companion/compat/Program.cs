// Test-only reference. No commercial ROM or user save required.
using System;
using System.IO;
using ThumbyGB;

var root = Path.GetFullPath(args[0]);
Directory.CreateDirectory(root);
void Write(string file, byte[] data) => File.WriteAllBytes(Path.Combine(root, file), data);
var game = Profile.All[0];
// Pin the real profile before substituting the synthetic ROM below.
Write("profile.json", System.Text.Json.JsonSerializer.SerializeToUtf8Bytes(new {
    game.Id, game.Title, game.Language, SaveName = game.DefaultSaveName,
    Digest = game.RomHash, game.Size, Sound = game.SupportsSound
}));
var rom = new byte[game.Size];
new Random(412).NextBytes(rom);
Write("sample.dat", rom);
// Override only the synthetic cartridge digest, in this test process alone.
typeof(Profile).GetProperty("RomHash").SetValue(game, FirmwareImage.Hash(rom));
var cart = Cartridge.Choose(game, Path.Combine(root, "sample.dat"));
var save = new byte[32768];
new Random(173).NextBytes(save);
save[0x2598] = 80;
save[0x2f2c] = 2;
save[0x3523] = 255;
for (int i = 0x2598; i < 0x3523; i++) save[0x3523] -= save[i];
Write("save.dat", save);
var verdicts = new byte[save.Length];
for (int i = 0; i < save.Length; i++)
{
    save[i] ^= 1;
    verdicts[i] = game.Valid(save) ? (byte)1 : (byte)0;
    save[i] ^= 1;
}
Write("save-verdicts.dat", verdicts);
foreach (bool sound in new[] { false, true })
    for (int zoom = 0; zoom <= Cartridge.MaxZoomStep; zoom++)
    {
        var name = $"{zoom}-{(sound ? 1 : 0)}";
        var image = cart.Package(sound, zoom);
        Write(name + ".image", image);
        Write(name + ".full", new FlashPlan(cart, image, null, null).Uf2);
        Write(name + ".update", new FlashPlan(cart, image, game, save).Uf2);
    }
Write("upload", FirmwareImage.Uf2(Array.Empty<byte>(), FirmwareImage.Slots(game, save)));
var stock = new byte[0x200000];
new Random(294).NextBytes(stock);
Write("stock.dat", stock);
Write("restore", FirmwareImage.Uf2(stock));
