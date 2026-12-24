// Data Manager for Claude Setup - installs, updates, repairs, moves or removes Data Manager for Claude.
// SPDX-License-Identifier: GPL-3.0-only
//
// DataManagerForClaude.exe and uninstall.exe are put inside this file by build.bat. Setup runs as administrator
// (setup.manifest). The window layout is the same as WallAndLock's setup.
#if !UNINSTALLER
using System;
using System.Drawing;
using System.Reflection;
using System.Runtime.InteropServices;
using System.Threading;
using System.Windows.Forms;

[assembly: AssemblyTitle("Data Manager for Claude Setup")]
[assembly: AssemblyDescription("Installs Data Manager for Claude - see, search, export and edit what Claude keeps on this PC")]

static class SetupProgram
{
    [STAThread]
    static int Main(string[] args)
    {
        Application.EnableVisualStyles();
        Application.SetCompatibleTextRenderingDefault(false);
        try { SetProcessDPIAware(); } catch { }
        // "/quiet": installs or updates without a window. "/dir=D:\Programs" puts it in D:\Programs\DataManagerForClaude.
        // "/settings=account" keeps the settings in each account's own folder. 0 = installed, 1 = failed, 2 = bad folder.
        if (Array.Exists(args, a => a.TrimStart('/', '-').Equals("quiet", StringComparison.OrdinalIgnoreCase)))
        {
            string current = InstallSteps.Registered(), dir = current ?? InstallFolder.Default, why;
            string place = current != null ? InstallSteps.SettingsPlace(current) : "all";
            foreach (string a in args)
            {
                string s = a.TrimStart('/', '-');
                if (s.StartsWith("dir=", StringComparison.OrdinalIgnoreCase)) { dir = InstallFolder.Check(s.Substring(4), current, out why); if (dir == null) return 2; }
                if (s.StartsWith("settings=", StringComparison.OrdinalIgnoreCase)) place = s.Substring(9).ToLowerInvariant() == "account" ? "account" : "all";
            }
            try { InstallSteps.Install(dir, current, place, delegate { }); return 0; }
            catch { return 1; }
        }
        Application.Run(new SetupWindow());
        return 0;
    }
    [DllImport("user32.dll")] static extern bool SetProcessDPIAware();
}

// Every box gets the height its text needs (a text is longer in some languages), and the window grows with the
// tallest page. Sizes are written for 100 % screen scaling; S() makes them right for this screen.
class SetupWindow : Form
{
    const int PageWidth = 520;
    readonly string currentDir = InstallSteps.Registered();   // where it is now (null: not installed)
    string targetDir;
    readonly string current = "", version = InstallSteps.Version;
    readonly bool upgrade;
    bool Moving { get { return currentDir != null && !InstallFolder.Same(currentDir, targetDir); } }

    readonly Label title = new Label(), subtitle = new Label(), progress = new Label(), finishText = new Label();
    readonly Label topLine = new Label(), bottomLine = new Label();
    readonly Panel header = new Panel(), body = new Panel();
    readonly Button back = new Button(), next = new Button(), cancel = new Button();
    readonly Panel[] pages = new Panel[5];   // 0 welcome, 1 install folder, 2 where settings are kept, 3 working, 4 finished
    readonly ProgressBar bar = new ProgressBar();
    readonly CheckBox openNow = new CheckBox();
    readonly TextBox dirBox = new TextBox();
    readonly RadioButton optInstall = new RadioButton(), optRemove = new RadioButton(), forAll = new RadioButton(), forMe = new RadioButton();
    float scale = 1f;
    int page;
    bool working, done, failed, removing;

    public SetupWindow()
    {
        SuspendLayout();
        AutoScaleMode = AutoScaleMode.None;
        try { using (Graphics g = CreateGraphics()) scale = Math.Max(1f, g.DpiX / 96f); } catch { }
        Font = new Font("Segoe UI", 9f);
        FormBorderStyle = FormBorderStyle.FixedDialog;
        MaximizeBox = false; MinimizeBox = false;
        StartPosition = FormStartPosition.CenterScreen;
        try { Icon = Icon.ExtractAssociatedIcon(Application.ExecutablePath); } catch { }
        Text = Texts.Get("setup.title", "version", version);
        if (Texts.RightToLeft) { RightToLeft = RightToLeft.Yes; RightToLeftLayout = true; }

        header.BackColor = Color.White;
        title.Font = new Font("Segoe UI", 12f, FontStyle.Bold);
        title.AutoEllipsis = subtitle.AutoEllipsis = true;
        header.Controls.Add(title); header.Controls.Add(subtitle);
        topLine.BorderStyle = bottomLine.BorderStyle = BorderStyle.Fixed3D;
        back.Text = "< " + Texts.Get("setup.back"); cancel.Text = Texts.Get("setup.cancel");
        Controls.AddRange(new Control[] { header, topLine, body, bottomLine, back, next, cancel });
        AcceptButton = next;
        for (int i = 0; i < pages.Length; i++)
        {
            pages[i] = new Panel(); pages[i].Dock = DockStyle.Fill; pages[i].Visible = false; body.Controls.Add(pages[i]);
        }
        targetDir = currentDir ?? InstallFolder.Default;
        upgrade = currentDir != null;
        if (upgrade) current = InstallSteps.InstalledVersion(currentDir);

        int height = Math.Max(Math.Max(MakeWelcome(), MakeFolderPage()), Math.Max(MakeSettingsPage(), 235));
        progress.SetBounds(0, 0, S(PageWidth), S(60)); pages[3].Controls.Add(progress);
        bar.SetBounds(0, S(66), S(PageWidth), S(22)); bar.Minimum = 0; bar.Maximum = 4; bar.RightToLeftLayout = Texts.RightToLeft; pages[3].Controls.Add(bar);
        pages[4].Controls.Add(finishText);
        openNow.Text = Texts.Get("setup.openNow"); openNow.Checked = true; pages[4].Controls.Add(openNow);
        SetHeight(S(height));

        back.Click += delegate { if (page == 1 || page == 2) ShowPage(page - 1); };
        next.Click += delegate { Next(); };
        cancel.Click += delegate { Close(); };
        FormClosing += delegate(object s, FormClosingEventArgs e)
        {
            if (working) { e.Cancel = true; return; }
            if (!done && page < 3 && e.CloseReason == CloseReason.UserClosing &&
                Ask(Texts.Get("setup.reallyCancel")) != DialogResult.Yes) e.Cancel = true;
        };
        ShowPage(0);
        ResumeLayout(true);
    }

    // Page 0: welcome; when it is already installed: update (or repair) or remove. Each Make... gives the page's height.
    int MakeWelcome()
    {
        Panel p = pages[0];
        int y = Put(p, new Label(), Texts.Get("setup.about"), 0, 0) + 13;
        if (!upgrade) return Put(p, new Label(), Texts.Get("setup.clickNext"), 0, y);
        y = Put(p, new Label(), Texts.Get("setup.alreadyThere", "version", current), 0, y) + 6;
        int cmp = CompareVersion(current, version);
        y = Put(p, optInstall, Texts.Get(cmp < 0 ? "setup.chooseUpdate" : cmp == 0 ? "setup.chooseRepair" : "setup.chooseOlder",
            "version", version, "current", current), 10, y) + 6;
        optInstall.Checked = true;
        optInstall.CheckedChanged += delegate { ShowPage(0); };
        return Put(p, optRemove, Texts.Get("setup.chooseRemove"), 10, y);
    }

    // Page 1: the folder; on an update the folder it is in now, which can be changed to move it.
    int MakeFolderPage()
    {
        Panel p = pages[1];
        int y = Put(p, new Label(), Texts.Get(upgrade ? "setup.folderMove" : "setup.folderHint"), 0, 0) + 8;
        var browse = new Button(); browse.Text = Texts.Get("setup.browse");
        int width = ButtonWidth(browse.Text, 92);
        bool mirrored = Texts.RightToLeft;   // the window mirrors its own controls, but not those on a page
        browse.SetBounds(mirrored ? 0 : S(PageWidth) - width, S(y) - 1, width, S(26));
        dirBox.SetBounds(mirrored ? width + S(8) : 0, S(y), S(PageWidth) - width - S(8), S(24)); dirBox.Text = targetDir; dirBox.RightToLeft = RightToLeft.No;
        p.Controls.Add(dirBox); p.Controls.Add(browse);
        browse.Click += delegate { Browse(); };
        return Put(p, new Label(), Texts.Get("setup.alsoAdds", "shortcut", InstallSteps.UninstallShortcut), 0, y + 38);
    }

    void Browse()
    {
        using (var d = new FolderBrowserDialog())
        {
            d.Description = Texts.Get("setup.folderPick", "folder", InstallFolder.Name);
            string up = System.IO.Path.GetDirectoryName(dirBox.Text.Trim().TrimEnd('\\'));
            if (up != null && System.IO.Directory.Exists(up)) d.SelectedPath = up;
            if (d.ShowDialog(this) != DialogResult.OK) return;
            string chosen = d.SelectedPath.TrimEnd('\\');
            bool ours = string.Equals(System.IO.Path.GetFileName(chosen), InstallFolder.Name, StringComparison.OrdinalIgnoreCase);
            dirBox.Text = ours ? chosen : System.IO.Path.Combine(d.SelectedPath, InstallFolder.Name);
        }
    }

    // Page 2: where the settings are kept.
    int MakeSettingsPage()
    {
        Panel p = pages[2];
        forAll.Font = forMe.Font = new Font(Font, FontStyle.Bold);
        int y = Put(p, new Label(), Texts.Get("setup.settingsAbout"), 0, 0) + 12;
        y = Put(p, forAll, Texts.Get("setup.forAll"), 0, y) + 2;
        y = Put(p, new Label { ForeColor = Color.DimGray }, Texts.Get("setup.forAllHint"), 0, y) + 14;
        y = Put(p, forMe, Texts.Get("setup.forMe"), 0, y) + 2;
        y = Put(p, new Label { ForeColor = Color.DimGray }, Texts.Get("setup.forMeHint"), 0, y);
        if (upgrade && InstallSteps.SettingsPlace(currentDir) == "account") forMe.Checked = true; else forAll.Checked = true;
        return y;
    }

    static int CompareVersion(string a, string b)
    {
        Version va, vb;
        if (!System.Version.TryParse(a, out va) || !System.Version.TryParse(b, out vb)) return -1;
        va = new Version(va.Major, va.Minor, Math.Max(0, va.Build)); vb = new Version(vb.Major, vb.Minor, Math.Max(0, vb.Build));
        return va.CompareTo(vb);
    }

    // ---- sizes ----

    int S(int v) { return (int)Math.Round(v * scale); }

    // Puts a text (or a choice with a text) on a page at x, y with the height it needs. Gives the place under it.
    int Put(Panel p, Control c, string text, int x, int y)
    {
        c.Text = text;
        p.Controls.Add(c);   // first: a text without its own font takes the one of the window
        int height = TextHeight(text, c.Font, PageWidth - x - (c is Label ? 6 : 24)) + (c is Label ? 2 : 6);
        c.SetBounds(S(x), S(y), S(PageWidth - x), S(height));
        return y + height;
    }

    int TextHeight(string text, Font font, int width)
    {
        Size need = TextRenderer.MeasureText(text, font, new Size(S(width), int.MaxValue), TextFormatFlags.WordBreak);
        return (int)Math.Ceiling(need.Height / scale);
    }

    int ButtonWidth(string text, int least) { return Math.Max(S(least), TextRenderer.MeasureText(text, Font).Width + S(18)); }

    // Sets the height of the pages (in screen points); everything under them moves along.
    void SetHeight(int pageHeight)
    {
        int width = S(560), line = S(85) + pageHeight + S(10);
        ClientSize = new Size(width, line + S(50));
        header.SetBounds(0, 0, width, S(70));
        title.SetBounds(S(20), S(10), S(520), S(28)); subtitle.SetBounds(S(22), S(42), S(520), S(22));
        topLine.SetBounds(0, S(70), width, 1);
        body.SetBounds(S(20), S(85), S(PageWidth), pageHeight);
        bottomLine.SetBounds(0, line, width, 1);
        PlaceButtons();
    }

    void PlaceButtons()
    {
        int right = ClientSize.Width - S(10), top = bottomLine.Top + S(12);
        foreach (Button b in new[] { cancel, next, back })
        {
            int width = ButtonWidth(b.Text, 85);
            b.SetBounds(right - width, top, width, S(28));
            right -= width + S(b == cancel ? 10 : 3);
        }
    }

    // ---- pages ----

    void ShowPage(int n)
    {
        page = n;
        for (int i = 0; i < pages.Length; i++) pages[i].Visible = i == n;
        bool remove = upgrade && optRemove.Checked;
        string[] titles = { "setup.welcome", "setup.folderTitle", "setup.settingsTitle", removing ? "setup.removing" : "setup.installing",
                            failed ? "setup.notFinished" : removing ? "setup.isRemoved" : "setup.isInstalled" };
        string[] subs = { "setup.short", upgrade ? "setup.folderNow" : "setup.folderNew", "setup.settingsShort",
                          removing ? "setup.removingWait" : "setup.installingWait", failed ? "setup.noHarm" : "setup.finished" };
        title.Text = Texts.Get(titles[n], "version", version); subtitle.Text = Texts.Get(subs[n]);
        back.Enabled = n == 1 || n == 2;
        back.Visible = n < 3;
        next.Text = n == 0 && remove ? Texts.Get("setup.remove")
                  : n == 2 ? Texts.Get(!upgrade ? "setup.install" : Moving ? "setup.move" : CompareVersion(current, version) == 0 ? "setup.repair" : "setup.update")
                  : n == 4 ? Texts.Get("setup.finish") : Texts.Get("setup.next") + " >";
        next.Enabled = n != 3;
        cancel.Enabled = n < 3;
        cancel.Visible = n != 4;
        openNow.Visible = n == 4 && !failed && !removing;
        PlaceButtons();
    }

    DialogResult Ask(string question)
    {
        return Texts.Box(this, question, Text, MessageBoxButtons.YesNo, MessageBoxIcon.Question);
    }

    void Next()
    {
        if (page == 0)
        {
            if (!upgrade || !optRemove.Checked) ShowPage(1);
            else if (Ask(Texts.Get("setup.reallyRemove", "folder", currentDir)) == DialogResult.Yes) StartWork(true);
        }
        else if (page == 1)
        {
            string why, dir = InstallFolder.Check(dirBox.Text, currentDir, out why);
            if (dir == null) { Texts.Box(this, why, Text, MessageBoxButtons.OK, MessageBoxIcon.Warning); return; }
            targetDir = dir; dirBox.Text = dir;
            ShowPage(2);
        }
        else if (page == 2) StartWork(false);
        else if (page == 4)
        {
            if (!failed && !removing && openNow.Checked && !InstallSteps.StartAsUser(InstallSteps.Exe(targetDir), "", 0))
                Texts.Box(this, Texts.Get("setup.openFromStart"), Text, MessageBoxButtons.OK, MessageBoxIcon.Information);
            done = true;
            Close();
        }
    }

    void StartWork(bool remove)
    {
        removing = remove;
        ShowPage(3);
        working = true;
        string place = forMe.Checked ? "account" : "all";
        bool moved = Moving;
        var t = new Thread(delegate()
        {
            string error = null;
            Action<int, string> step = delegate(int n, string text)
            {
                BeginInvoke((MethodInvoker)delegate { bar.Value = Math.Min(n, bar.Maximum); progress.Text = text; });
            };
            try
            {
                if (remove) InstallSteps.Remove(currentDir, step);
                else InstallSteps.Install(targetDir, currentDir, place, step);
            }
            catch (Exception ex) { error = ex.Message; }
            BeginInvoke((MethodInvoker)delegate { ShowResult(remove, moved, error); });
        });
        t.IsBackground = true;
        t.Start();
    }

    void ShowResult(bool remove, bool moved, string error)
    {
        working = false;
        failed = error != null;
        done = !failed;
        var parts = new System.Collections.Generic.List<string>();
        if (failed) parts.Add(Texts.Get(remove ? "setup.removeFailed" : "setup.installFailed", "reason", error));
        else if (remove) { parts.Add(Texts.Get("setup.removeDone")); parts.Add(Texts.Get("setup.removeDoneMore")); }
        else
        {
            parts.Add(Texts.Get(moved ? "setup.moveDone" : "setup.installDone", "version", version, "folder", targetDir));
            if (!upgrade) parts.Add(Texts.Get("setup.viewOnlyFirst"));
            parts.Add(Texts.Get("setup.removeLater", "shortcut", InstallSteps.UninstallShortcut));
        }
        int y = Put(pages[4], finishText, string.Join("\r\n\r\n", parts), 0, 0) + 10;
        openNow.SetBounds(0, Math.Max(S(y), body.Height - S(30)), S(PageWidth), S(24));
        if (openNow.Bottom > body.Height) SetHeight(openNow.Bottom);
        ShowPage(4);
    }
}
#endif
