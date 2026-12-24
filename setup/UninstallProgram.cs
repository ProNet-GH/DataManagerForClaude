// Data Manager for Claude - uninstall.exe: removes the program after asking. Built from the same files as Setup, with
// UNINSTALLER defined (see build.bat). Started from Installed apps or from the "Uninstall Data Manager for Claude" shortcut.
// SPDX-License-Identifier: GPL-3.0-only
#if UNINSTALLER
using System;
using System.IO;
using System.Reflection;
using System.Windows.Forms;

[assembly: AssemblyTitle("Data Manager for Claude Uninstall")]
[assembly: AssemblyDescription("Removes Data Manager for Claude from this PC")]

static class UninstallProgram
{
    [STAThread]
    static int Main(string[] args)
    {
        Application.EnableVisualStyles();
        bool quiet = Array.Exists(args, a => a.TrimStart('/', '-').Equals("quiet", StringComparison.OrdinalIgnoreCase));
        const string name = InstallSteps.Product;
        // The folder named in Installed apps; without that entry, the folder this file is in, if the program is there.
        string dir = InstallSteps.Registered();
        if (dir == null)
        {
            string own = Path.GetDirectoryName(Assembly.GetExecutingAssembly().Location);
            if (File.Exists(InstallSteps.Exe(own))) dir = own;
        }
        if (dir == null)
        {
            if (!quiet) Texts.Box(null, Texts.Get("setup.notInstalled"), name, MessageBoxButtons.OK, MessageBoxIcon.Information);
            return 1;
        }
        if (!quiet && Texts.Box(null, Texts.Get("setup.reallyRemove", "folder", dir), name,
                MessageBoxButtons.YesNo, MessageBoxIcon.Question) != DialogResult.Yes) return 1;
        try { InstallSteps.Remove(dir, delegate { }); }
        catch (Exception ex)
        {
            if (!quiet) Texts.Box(null, Texts.Get("setup.removeFailed", "reason", ex.Message), name,
                MessageBoxButtons.OK, MessageBoxIcon.Warning);
            return 1;
        }
        if (!quiet) Texts.Box(null, Texts.Get("setup.removeDone"), name, MessageBoxButtons.OK, MessageBoxIcon.Information);
        return 0;
    }
}
#endif
