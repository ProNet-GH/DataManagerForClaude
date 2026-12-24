// Data Manager for Claude Setup - the steps that install and remove the program. Used by Setup and by uninstall.exe.
// SPDX-License-Identifier: GPL-3.0-only
//
// Installs: DataManagerForClaude.exe and uninstall.exe in the install folder, settings.json there (the only file every
// account may change), a Start menu shortcut, an "Uninstall Data Manager for Claude" shortcut in the install folder and
// the entry in Settings > Apps > Installed apps. Nothing runs in the background and nothing starts with Windows.
using System;
using System.Collections.Generic;
using System.Diagnostics;
using System.IO;
using System.Reflection;
using System.Runtime.InteropServices;
using System.Security.AccessControl;
using System.Security.Principal;
using System.Text;
using System.Threading;
using System.Web.Script.Serialization;
using Microsoft.Win32;

static class InstallSteps
{
    public const string Product = "Data Manager for Claude";
    public const string ExeName = "DataManagerForClaude.exe";
    public const string UninstallName = "uninstall.exe";
    const string Key = @"SOFTWARE\Microsoft\Windows\CurrentVersion\Uninstall\DataManagerForClaude";

    public static string Version
    {
        get { Version v = typeof(InstallSteps).Assembly.GetName().Version; return v.Major + "." + v.Minor + "." + v.Build; }
    }

    public static string Exe(string dir) { return dir == null ? null : Path.Combine(dir, ExeName); }
    static string SettingsFile(string dir) { return Path.Combine(dir, "settings.json"); }
    static string StartMenuLink { get { return Path.Combine(Environment.GetFolderPath(Environment.SpecialFolder.CommonPrograms), Product + ".lnk"); } }
    public const string UninstallShortcut = "Uninstall " + Product;   // a file name: the same in every language
    static string UninstallLink(string dir) { return Path.Combine(dir, UninstallShortcut + ".lnk"); }

    // The folder named in Installed apps (only administrators can change that), else Program Files if it is there.
    public static string Registered()
    {
        try
        {
            using (RegistryKey k = Registry.LocalMachine.OpenSubKey(Key))
            {
                string d = k == null ? null : k.GetValue("InstallLocation") as string;
                if (!string.IsNullOrEmpty(d) && Path.IsPathRooted(d) && !d.StartsWith(@"\\") && File.Exists(Exe(d.TrimEnd('\\')))) return d.TrimEnd('\\');
            }
        }
        catch { }
        return File.Exists(Exe(InstallFolder.Default)) ? InstallFolder.Default : null;
    }

    public static string InstalledVersion(string dir)
    {
        try { FileVersionInfo v = FileVersionInfo.GetVersionInfo(Exe(dir)); return v.FileMajorPart + "." + v.FileMinorPart + "." + v.FileBuildPart; }
        catch { return ""; }
    }

    // Where the settings are kept now: "all" (settings.json in the install folder) or "account" (the user's own folder).
    public static string SettingsPlace(string dir)
    {
        Dictionary<string, object> d = ReadSettings(dir);
        object v;
        return d.TryGetValue("location", out v) && "account".Equals(v) ? "account" : "all";
    }

    static Dictionary<string, object> ReadSettings(string dir)
    {
        try
        {
            string f = SettingsFile(dir);
            if (dir != null && File.Exists(f) && new FileInfo(f).Length < 1000000)
            {
                var d = new JavaScriptSerializer().DeserializeObject(File.ReadAllText(f)) as Dictionary<string, object>;
                if (d != null) return d;
            }
        }
        catch { }   // a damaged file starts again from the program's own defaults
        return new Dictionary<string, object>();
    }

    // Writes the choice into settings.json (other settings in it stay) and lets every account change that one file.
    static void WriteSettingsPlace(string dir, string place)
    {
        Dictionary<string, object> d = ReadSettings(dir);
        if (!d.ContainsKey("settingsVersion")) d["settingsVersion"] = 1;
        d["location"] = place == "account" ? "account" : "all";
        string f = SettingsFile(dir);
        File.WriteAllText(f, new JavaScriptSerializer().Serialize(d), new UTF8Encoding(false));
        FileSecurity sec = File.GetAccessControl(f);
        sec.AddAccessRule(new FileSystemAccessRule(new SecurityIdentifier(WellKnownSidType.BuiltinUsersSid, null),
            FileSystemRights.ReadAndExecute | FileSystemRights.Write, AccessControlType.Allow));   // not delete, not permissions
        File.SetAccessControl(f, sec);
    }

    // ---- install ----

    public static void Install(string dir, string current, string place, Action<int, string> step)
    {
        bool moving = current != null && !InstallFolder.Same(current, dir);
        step(0, Texts.Get("setup.stepClose"));
        CloseProgram(dir);
        if (moving) CloseProgram(current);

        step(1, Texts.Get("setup.stepCopy", "folder", dir));
        InstallFolder.Prepare(dir, current);   // made and locked before the program goes in
        WriteResource(ExeName, Exe(dir));
        WriteResource(UninstallName, Path.Combine(dir, UninstallName));
        if (moving && File.Exists(SettingsFile(current)) && !File.Exists(SettingsFile(dir))) File.Copy(SettingsFile(current), SettingsFile(dir));

        step(2, Texts.Get("setup.stepSettings"));
        WriteSettingsPlace(dir, place);

        step(3, Texts.Get("setup.stepMenu"));
        Register(dir);
        if (moving) RemoveFolder(current);
        step(4, Texts.Get("setup.stepDone"));
    }

    static void WriteResource(string name, string to)
    {
        byte[] data;
        using (Stream s = Assembly.GetExecutingAssembly().GetManifestResourceStream(name))
        {
            if (s == null) throw new InvalidOperationException(Texts.Get("setup.damaged", "file", name));
            data = new byte[s.Length];
            int read = 0;
            while (read < data.Length) { int r = s.Read(data, read, data.Length - read); if (r <= 0) break; read += r; }
        }
        string tmp = to + ".new";
        File.WriteAllBytes(tmp, data);
        if (File.Exists(to))
        {
            string old = to + ".old";
            try { File.Delete(old); } catch { }
            try { File.Delete(to); }
            catch (IOException) { File.Move(to, old); }   // still in use: moved aside, removed next time
            catch (UnauthorizedAccessException) { File.Move(to, old); }
        }
        File.Move(tmp, to);
    }

    static void Register(string dir)
    {
        string exe = Exe(dir), un = Path.Combine(dir, UninstallName);
        long size = 0;
        foreach (string f in Directory.GetFiles(dir)) try { size += new FileInfo(f).Length; } catch { }
        using (RegistryKey k = Registry.LocalMachine.CreateSubKey(Key))
        {
            k.SetValue("DisplayName", Product);
            k.SetValue("DisplayVersion", Version);
            k.SetValue("Publisher", "ProNet");
            k.SetValue("DisplayIcon", exe + ",0");
            k.SetValue("InstallLocation", dir);
            k.SetValue("UninstallString", "\"" + un + "\"");
            k.SetValue("QuietUninstallString", "\"" + un + "\" /quiet");
            k.SetValue("NoModify", 1, RegistryValueKind.DWord);
            k.SetValue("NoRepair", 1, RegistryValueKind.DWord);
            k.SetValue("EstimatedSize", (int)(size / 1024), RegistryValueKind.DWord);
        }
        Shortcut(StartMenuLink, exe, Texts.Get("setup.short"));
        Shortcut(UninstallLink(dir), un, Texts.Get("setup.chooseRemove"));
    }

    // A Windows shortcut (.lnk), made with Windows' own scripting object.
    static void Shortcut(string link, string target, string description)
    {
        Type t = Type.GetTypeFromProgID("WScript.Shell");
        object shell = Activator.CreateInstance(t);
        try
        {
            object lnk = t.InvokeMember("CreateShortcut", BindingFlags.InvokeMethod, null, shell, new object[] { link });
            Type lt = lnk.GetType();
            lt.InvokeMember("TargetPath", BindingFlags.SetProperty, null, lnk, new object[] { target });
            lt.InvokeMember("WorkingDirectory", BindingFlags.SetProperty, null, lnk, new object[] { Path.GetDirectoryName(target) });
            lt.InvokeMember("Description", BindingFlags.SetProperty, null, lnk, new object[] { description });
            lt.InvokeMember("IconLocation", BindingFlags.SetProperty, null, lnk, new object[] { target + ",0" });
            lt.InvokeMember("Save", BindingFlags.InvokeMethod, null, lnk, null);
            Marshal.FinalReleaseComObject(lnk);
        }
        finally { Marshal.FinalReleaseComObject(shell); }
    }

    // ---- remove ----

    public static void Remove(string dir, Action<int, string> step)
    {
        if (!string.Equals(Path.GetFileName(dir.TrimEnd('\\')), InstallFolder.Name, StringComparison.OrdinalIgnoreCase))
            throw new InvalidOperationException(Texts.Get("setup.notOurFolder", "folder", dir));
        step(0, Texts.Get("setup.stepClose"));
        CloseProgram(dir);
        step(1, Texts.Get("setup.stepOwnData"));
        // The program removes them itself, with the signed-in user's own rights (never as administrator).
        if (File.Exists(Exe(dir))) StartAsUser(Exe(dir), "--remove-my-data", 20000);
        step(2, Texts.Get("setup.stepOutOfMenu"));
        try { File.Delete(StartMenuLink); } catch { }
        try { Registry.LocalMachine.DeleteSubKeyTree(Key, false); } catch { }
        step(3, Texts.Get("setup.stepRemove", "folder", dir));
        RemoveFolder(dir);
        step(4, Texts.Get("setup.stepDone"));
    }

    // Deletes the install folder. When this program runs from inside it (uninstall.exe), Windows' own command window
    // removes the folder a few seconds after this program has closed.
    static void RemoveFolder(string dir)
    {
        if (!Directory.Exists(dir)) return;
        string self = Assembly.GetExecutingAssembly().Location;
        bool inside = InstallFolder.Under(self, dir);
        for (int i = 0; i < 10; i++)
        {
            try
            {
                foreach (string f in Directory.GetFiles(dir))
                    if (!InstallFolder.Same(f, self)) { File.SetAttributes(f, FileAttributes.Normal); File.Delete(f); }
                foreach (string d in Directory.GetDirectories(dir)) Directory.Delete(d, true);
                if (!inside) Directory.Delete(dir, false);
                break;
            }
            catch { Thread.Sleep(1000); }
        }
        if (inside)
        {
            string sys = Environment.SystemDirectory;
            var psi = new ProcessStartInfo(Path.Combine(sys, "cmd.exe"),
                "/d /c " + Path.Combine(sys, "PING.EXE") + " -n 4 127.0.0.1 >nul & rd /s /q \"" + dir + "\"");
            psi.UseShellExecute = false; psi.CreateNoWindow = true; psi.WorkingDirectory = sys;
            Process.Start(psi);
        }
        else if (Directory.Exists(dir))
        {
            try { foreach (string f in Directory.GetFiles(dir)) MoveFileEx(f, null, 4); MoveFileEx(dir, null, 4); } catch { }   // at the next restart
        }
    }

    static void CloseProgram(string dir)
    {
        foreach (Process p in Process.GetProcessesByName(Path.GetFileNameWithoutExtension(ExeName)))
            try
            {
                if (string.Equals(p.MainModule.FileName, Exe(dir), StringComparison.OrdinalIgnoreCase)) { p.Kill(); p.WaitForExit(5000); }
            }
            catch { }
    }

    // ---- start as the signed-in user ----

    // Setup runs as administrator (maybe another account). The program must run as the signed-in user, so it is started
    // with the rights of that user's desktop (Explorer). waitMs > 0 waits that long for it to finish.
    public static bool StartAsUser(string exe, string args, int waitMs)
    {
        IntPtr proc = IntPtr.Zero, tok = IntPtr.Zero, dup = IntPtr.Zero;
        try
        {
            IntPtr shell = GetShellWindow();
            uint pid;
            if (shell == IntPtr.Zero || GetWindowThreadProcessId(shell, out pid) == 0) return false;
            proc = OpenProcess(0x1000 /* QUERY_LIMITED_INFORMATION */, false, pid);
            if (proc == IntPtr.Zero || !OpenProcessToken(proc, 0x0002 /* DUPLICATE */, out tok)) return false;
            // TOKEN_QUERY | ASSIGN_PRIMARY | DUPLICATE | ADJUST_DEFAULT | ADJUST_SESSIONID
            if (!DuplicateTokenEx(tok, 0x0008 | 0x0001 | 0x0002 | 0x0080 | 0x0100, IntPtr.Zero, 2, 1, out dup)) return false;
            var si = new STARTUPINFO(); si.cb = Marshal.SizeOf(si);
            PROCESS_INFORMATION pi;
            var cmd = new StringBuilder("\"" + exe + "\" " + args);
            if (!CreateProcessWithTokenW(dup, 0, exe, cmd, 0, IntPtr.Zero, Path.GetDirectoryName(exe), ref si, out pi)) return false;
            if (waitMs > 0) WaitForSingleObject(pi.hProcess, (uint)waitMs);
            CloseHandle(pi.hProcess); CloseHandle(pi.hThread);
            return true;
        }
        catch { return false; }
        finally
        {
            if (dup != IntPtr.Zero) CloseHandle(dup);
            if (tok != IntPtr.Zero) CloseHandle(tok);
            if (proc != IntPtr.Zero) CloseHandle(proc);
        }
    }

    [StructLayout(LayoutKind.Sequential, CharSet = CharSet.Unicode)]
    struct STARTUPINFO
    {
        public int cb; public string lpReserved, lpDesktop, lpTitle;
        public int dwX, dwY, dwXSize, dwYSize, dwXCountChars, dwYCountChars, dwFillAttribute, dwFlags;
        public short wShowWindow, cbReserved2; public IntPtr lpReserved2, hStdInput, hStdOutput, hStdError;
    }
    [StructLayout(LayoutKind.Sequential)]
    struct PROCESS_INFORMATION { public IntPtr hProcess, hThread; public int dwProcessId, dwThreadId; }

    [DllImport("user32.dll")] static extern IntPtr GetShellWindow();
    [DllImport("user32.dll")] static extern uint GetWindowThreadProcessId(IntPtr hWnd, out uint pid);
    [DllImport("kernel32.dll", CharSet = CharSet.Unicode)] static extern bool MoveFileEx(string from, string to, int flags);
    [DllImport("kernel32.dll", SetLastError = true)] static extern IntPtr OpenProcess(uint access, bool inherit, uint pid);
    [DllImport("kernel32.dll")] static extern bool CloseHandle(IntPtr h);
    [DllImport("kernel32.dll")] static extern uint WaitForSingleObject(IntPtr h, uint ms);
    [DllImport("advapi32.dll", SetLastError = true)] static extern bool OpenProcessToken(IntPtr process, uint access, out IntPtr token);
    [DllImport("advapi32.dll", SetLastError = true)]
    static extern bool DuplicateTokenEx(IntPtr token, uint access, IntPtr sa, int impersonationLevel, int tokenType, out IntPtr newToken);
    [DllImport("advapi32.dll", SetLastError = true, CharSet = CharSet.Unicode)]
    static extern bool CreateProcessWithTokenW(IntPtr token, int logonFlags, string app, StringBuilder cmd, int flags, IntPtr env,
        string dir, ref STARTUPINFO si, out PROCESS_INFORMATION pi);
}
