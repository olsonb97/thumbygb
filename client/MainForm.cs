using System;
using System.Drawing;
using System.Drawing.Drawing2D;
using System.IO;
using System.Threading.Tasks;
using System.Windows.Forms;

namespace ThumbyGB;

public sealed class MainForm : Form
{
    static readonly Color ink = Color.FromArgb(21, 36, 51), gray = Color.FromArgb(76, 96, 113),
                          teal = Color.FromArgb(0, 104, 91), paper = Color.FromArgb(240, 244, 246),
                          border = Color.FromArgb(205, 216, 223), mint = Color.FromArgb(140, 237, 205);
    readonly LocalFiles files;
    readonly Icon appIcon = Icon.ExtractAssociatedIcon(typeof(MainForm).Assembly.Location);
    readonly Timer timer = new Timer { Interval = 3000 };
    readonly ToolTip tip = new ToolTip();
    Board board;
    Cartridge cart;
    bool busy, polling;
    Button browse, flash, download, upload;
    CheckBox sound;
    readonly TrackBar zoom = new TrackBar();
    Label state, status, file;
    ComboBox games;
    Profile Game => games.SelectedItem as Profile;

    static Label Line(Control host, string s, int x, int y, int w, int h, int pt, Color color,
                      bool bold = false)
    {
        var a = new Label
        {
            Text = s,
            Bounds = new Rectangle(x, y, w, h),
            ForeColor = color,
            Font = new Font("Segoe UI", pt, bold ? FontStyle.Bold : FontStyle.Regular),
            TextAlign = ContentAlignment.MiddleLeft,
            AutoEllipsis = true,
            UseMnemonic = false
        };
        host.Controls.Add(a);
        return a;
    }

    static Panel Area(Control host, int x, int y, int w, int h, Color color)
    {
        var panel = new Panel { BackColor = color, Bounds = new Rectangle(x, y, w, h) };
        host.Controls.Add(panel);
        return panel;
    }

    static Button ActionButton(Control host, string caption, int x, int y, int w, int h,
                               bool primary = false)
    {
        var b = new Button
        {
            Text = caption,
            Bounds = new Rectangle(x, y, w, h),
            FlatStyle = FlatStyle.Flat,
            Cursor = Cursors.Hand,
            BackColor = primary ? teal : Color.White,
            ForeColor = primary ? Color.White : ink,
            Font = new Font("Segoe UI", 10, FontStyle.Bold)
        };
        b.FlatAppearance.BorderSize = 1;
        b.FlatAppearance.BorderColor = primary ? teal : border;
        b.EnabledChanged += (o, e) =>
        {
            b.BackColor = b.Enabled ? (primary ? teal : Color.White) : Color.FromArgb(226, 232, 235);
            b.FlatAppearance.BorderColor = b.Enabled && primary ? teal : border;
            b.Cursor = b.Enabled ? Cursors.Hand : Cursors.Default;
        };
        b.FlatAppearance.MouseOverBackColor =
            primary ? Color.FromArgb(0, 85, 76) : Color.FromArgb(229, 243, 240);
        host.Controls.Add(b);
        return b;
    }

    static ComboBox Picker(Control host, string name, int x, int y, int width)
    {
        var c = new ComboBox
        {
            AccessibleName = name,
            DropDownStyle = ComboBoxStyle.DropDownList,
            Font = new Font("Segoe UI", 11),
            Bounds = new Rectangle(x, y, width, 32)
        };
        host.Controls.Add(c);
        return c;
    }

    static void AddControlHint(Panel bar, int x, string action, string input)
    {
        if (x > 0)
            Area(bar, x, 12, 1, 40, border);
        Line(bar, action, x + 18, 6, 175, 22, 9, teal, true);
        Line(bar, input, x + 18, 25, 190, 31, 11, ink, true);
    }

    public MainForm(LocalFiles v, bool detectDevice = true)
    {
        files = v;
        Font = new Font("Segoe UI", 10);
        ForeColor = ink;
        BackColor = paper;
        Text = "ThumbyGB Companion";
        Icon = appIcon;
        ClientSize = new Size(700, 529);
        StartPosition = FormStartPosition.CenterScreen;
        FormBorderStyle = FormBorderStyle.FixedSingle;
        MaximizeBox = false;
        AutoScroll = true;
        var header = Area(this, 0, 0, 700, 68, ink);
        var logo = Area(header, 24, 16, 36, 36, ink);
        logo.Paint += (_, e) =>
        {
            float diameter = logo.Width / 4f;
            float far = logo.Width - diameter;
            using var path = new GraphicsPath();
            path.AddArc(0, 0, diameter, diameter, 180, 90);
            path.AddArc(far, 0, diameter, diameter, 270, 90);
            path.AddArc(far, far, diameter, diameter, 0, 90);
            path.AddArc(0, far, diameter, diameter, 90, 90);
            path.CloseFigure();
            using var fill = new SolidBrush(mint);
            e.Graphics.SmoothingMode = SmoothingMode.AntiAlias;
            e.Graphics.PixelOffsetMode = PixelOffsetMode.Half;
            e.Graphics.FillPath(fill, path);
        };
        Area(logo, 6, 6, 24, 12, ink);
        Area(logo, 6, 25, 10, 3, ink);
        Area(logo, 10, 21, 3, 11, ink);
        Area(logo, 20, 26, 4, 4, ink);
        Area(logo, 26, 22, 4, 4, ink);
        Line(header, "ThumbyGB", 72, 7, 235, 52, 20, Color.White, true);
        state = Line(header, "Finding device…", 308, 10, 370, 46, 10, mint, true);
        state.TextAlign = ContentAlignment.MiddleRight;

        var game = Area(this, 22, 84, 656, 126, Color.White);
        Line(game, "1   Game", 16, 7, 280, 29, 11, ink, true);
        games = Picker(game, "Game", 19, 42, 281);
        games.Items.Add("Choose a game…");
        foreach (var p in Profile.All)
            games.Items.Add(p);
        games.SelectedIndex = 0;
        sound = new CheckBox
        {
            Text = "Enable sound",
            Bounds = new Rectangle(18, 80, 270, 29),
            Cursor = Cursors.Hand
        };
        game.Controls.Add(sound);
        Area(game, 318, 16, 1, 94, border);
        Line(game, "2   Game file", 336, 7, 280, 29, 11, ink, true);
        browse = ActionButton(game, "Choose file…", 338, 40, 298, 34);
        file = Line(game, "Select a game first.", 336, 78, 304, 32, 9, gray);
        file.Name = "GameFile";

        var saves = Area(this, 22, 224, 656, 70, Color.White);
        Line(saves, "Save file", 16, 12, 150, 46, 11, ink, true);
        download = ActionButton(saves, "Download", 179, 15, 222, 40);
        upload = ActionButton(saves, "Upload", 414, 15, 222, 40);
        tip.SetToolTip(download, "Save the Thumby’s in-game progress to a file.");
        tip.SetToolTip(upload, "Choose a save file to send to the Thumby.");
        var display = Area(this, 22, 308, 656, 64, Color.White);
        Line(display, "Overworld zoom", 16, 9, 160, 46, 11, ink, true);
        var percent = Line(display, "", 492, 9, 146, 46, 11, teal, true);
        percent.TextAlign = ContentAlignment.MiddleRight;
        zoom.AccessibleName = "Overworld zoom";
        zoom.AutoSize = false;
        zoom.Bounds = new Rectangle(168, 20, 323, 40);
        zoom.BackColor = Color.White;
        zoom.Minimum = 0;
        zoom.Maximum = Cartridge.MaxZoomStep;
        zoom.TickFrequency = zoom.SmallChange = zoom.LargeChange = 1;
        zoom.ValueChanged += (o, e) => percent.Text = zoom.Value switch
        {
            0 => "0% (original)",
            Cartridge.MaxZoomStep => "100% (integer)",
            _ => $"{zoom.Value * 10}%"
        };
        zoom.Value = zoom.Maximum;
        display.Controls.Add(zoom);
        tip.SetToolTip(zoom, "0% fits the full Game Boy view. 100% uses one OLED pixel per game pixel.");

        var guide = Area(this, 22, 386, 656, 64, Color.FromArgb(225, 235, 237));
        AddControlHint(guide, 0, "START", "Tap A + B");
        AddControlHint(guide, 218, "SELECT", "Hold A + B");
        AddControlHint(guide, 436, "SAVE", "In-game menu");
        status = Line(this, "", 22, 455, 656, 40, 10, gray);
        status.Name = "TransferStatus";
        status.Visible = false;
        flash = ActionButton(this, "Flash to Thumby", 22, 464, 656, 44, true);

        games.SelectedIndexChanged += (o, e) => SelectGame();
        games.SelectionChangeCommitted += (o, e) => BeginInvoke(new Action(ChooseFile));
        browse.Click += (o, e) => ChooseFile();
        download.Click += (o, e) => Transfer(download);
        upload.Click += (o, e) => Transfer(upload);
        flash.Click += (o, e) => Transfer(flash);
        FormClosing += (o, e) =>
        {
            if (busy)
                e.Cancel = true;
        };
        timer.Tick += (o, e) =>
        {
            if (!busy && !polling)
                discovery = Poll();
        };
        if (detectDevice)
            Shown += (o, e) =>
            {
                discovery = Poll();
                timer.Start();
            };
        AutoScaleDimensions = new SizeF(96, 96);
        AutoScaleMode = AutoScaleMode.Dpi;
        SelectGame();
    }

    protected override void Dispose(bool disposing)
    {
        if (disposing)
        {
            timer.Dispose();
            tip.Dispose();
            appIcon?.Dispose();
        }
        base.Dispose(disposing);
    }

    void ShowStatus(string text, bool error = false)
    {
        bool show = !string.IsNullOrEmpty(text);
        if (show != (status.Text.Length > 0))
        {
            int offset = (int)Math.Round(status.Height * 37.0 / 40) * (show ? 1 : -1);
            SuspendLayout();
            status.Visible = show;
            flash.Top += offset;
            ClientSize = new Size(ClientSize.Width, ClientSize.Height + offset);
            ResumeLayout();
        }
        status.Text = text;
        status.ForeColor = error ? Color.FromArgb(159, 45, 32) : gray;
        tip.SetToolTip(status, text);
    }

    void SelectGame()
    {
        cart = null;
        sound.Checked = false;
        file.ForeColor = gray;
        tip.SetToolTip(file, null);
        file.AccessibleName = null;
        file.Text = Game == null ? "Select a game first." : "Choose an uncompressed .gb or .gbc file.";
        ShowStatus("");
        UpdateControls();
    }

    void ChooseFile()
    {
        if (Game == null || busy)
            return;
        using (var p = new OpenFileDialog
        {
            Title = "Choose the " + Game.Title + " game file",
            Filter = "Game Boy files (*.gb, *.gbc)|*.gb;*.gbc",
            CheckFileExists = true,
            Multiselect = false,
            RestoreDirectory = true
        })
        {
            if (p.ShowDialog(this) == DialogResult.OK)
                LoadFile(p.FileName);
        }
    }

    internal void LoadFile(string path)
    {
        cart = null;
        ShowStatus("");
        string name = Path.GetFileName(path);
        try
        {
            cart = Cartridge.Choose(Game, path);
            file.Text = "✓  " + name;
            file.ForeColor = teal;
            file.AccessibleName = "Compatible game file " + name;
            tip.SetToolTip(file, cart.Path);
        }
        catch (Exception e)
        {
            file.Text = "✕  " + name;
            file.ForeColor = Color.FromArgb(184, 36, 31);
            file.AccessibleName = "Invalid game file " + name + ". " + e.Message;
            tip.SetToolTip(file, name + Environment.NewLine + e.Message);
        }
        UpdateControls();
    }

    void UpdateControls()
    {
        games.Enabled = !busy;
        browse.Enabled = !busy && Game != null;
        sound.Enabled = !busy && Game != null && Game.SupportsSound;
        zoom.Enabled = !busy;
        bool ready = !busy && board != null && board.Ready;
        download.Enabled = ready && board.HasSave;
        upload.Enabled = ready;
        flash.Enabled = !busy && cart != null && board != null && (board.Stock || ready);
    }

    internal void UpdateBoard(Board found)
    {
        board = found;
        state.Text = board == null ? "Connect a powered Thumby"
                     : board.Stock ? "Stock device   ·   " + board.Port
                     : board.Installed == null ? "Unsupported game"
                                               : board.Installed.Title + "   ·   " + board.Port;
        tip.SetToolTip(state, null);
        UpdateControls();
    }

    Task discovery = Task.CompletedTask;

    async Task Poll()
    {
        if (busy || polling || IsDisposed)
            return;
        polling = true;
        try
        {
            var found = await Task.Run(() => Board.Find(board));
            if (IsDisposed)
                return;
            UpdateBoard(found);
        }
        catch (Exception e)
        {
            if (!IsDisposed)
            {
                UpdateBoard(null);
                state.Text = e.Message;
                tip.SetToolTip(state, e.Message);
            }
        }
        finally
        {
            polling = false;
        }
    }

    const string SaveFilter = "Game Boy save (*.sav)|*.sav|All files (*.*)|*.*";

    internal static SaveFileDialog DownloadPicker(Profile game)
    {
        return new SaveFileDialog
        {
            Title = "Download save",
            FileName = game.DefaultSaveName,
            Filter = SaveFilter,
            DefaultExt = "sav",
            AddExtension = true,
            OverwritePrompt = true,
            CheckPathExists = true,
            RestoreDirectory = true
        };
    }

    internal static OpenFileDialog UploadPicker(Profile game)
    {
        return new OpenFileDialog
        {
            Title = "Upload save for " + game.Title,
            Filter = SaveFilter,
            CheckFileExists = true,
            Multiselect = false,
            RestoreDirectory = true
        };
    }

    bool Confirm(string text, string title, bool overwrite)
    {
        return MessageBox.Show(
                   this,
                   text +
                       "\n\nThe Thumby will restart. Unsaved progress will be lost. Keep USB connected.",
                   title, MessageBoxButtons.OKCancel,
                   overwrite ? MessageBoxIcon.Warning : MessageBoxIcon.Information,
                   MessageBoxDefaultButton.Button2) == DialogResult.OK;
    }

    async void Transfer(Button action)
    {
        if (polling)
            await discovery;
        if (busy || polling || IsDisposed || board == null || !action.Enabled)
            return;
        var device = board;
        var item = cart;
        bool enabled = sound.Checked;
        int zoomStep = zoom.Value;
        busy = true;
        UpdateControls();
        try
        {
            Action<string> update = t => BeginInvoke(new Action(() => ShowStatus(t)));
            if (action == download)
            {
                using (var pick = DownloadPicker(device.Installed))
                {
                    if (pick.ShowDialog(this) != DialogResult.OK)
                        return;
                    string path = pick.FileName;
                    bool replace = File.Exists(path);
                    await Task.Run(() => device.Download(path, replace, update));
                }
            }
            else if (action == upload)
            {
                using (var pick = UploadPicker(device.Installed))
                {
                    if (pick.ShowDialog(this) != DialogResult.OK)
                        return;
                    byte[] save = LocalFiles.ReadSave(device.Installed, pick.FileName);
                    string message =
                        "Upload " + Path.GetFileName(pick.FileName) + " to " + device.Installed.Title + "?";
                    if (device.HasSave)
                        message += "\nThis replaces the current save on the Thumby.";
                    if (!Confirm(message, "Upload save", device.HasSave))
                        return;
                    await Task.Run(() => device.Upload(save, update));
                }
            }
            else
            {
                bool replacing = device.HasSave && device.Installed != item.Game;
                string message =
                    $"Install {item.Game.Title} with {zoomStep * 10}% overworld zoom and sound {(enabled ? "on" : "off")}?";
                if (device.Stock)
                    message += "\nThe original firmware will be backed up and replaced.";
                else if (replacing)
                    message += "\nThis erases the current save. Cancel and download it first to keep it.";
                else if (device.HasSave)
                    message += "\nYour current save will stay on the Thumby.";
                if (!Confirm(message, "Flash Thumby", replacing))
                    return;
                await Task.Run(() => device.Flash(item, enabled, files, update, zoomStep));
            }
        }
        catch (Exception e)
        {
            ShowStatus(e.Message, true);
        }
        finally
        {
            busy = false;
            UpdateControls();
            discovery = Poll();
        }
    }
}
