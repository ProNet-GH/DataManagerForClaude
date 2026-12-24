// Data Manager for Claude Setup - the install folder: checks a folder the user chose and locks it like Program Files.
// SPDX-License-Identifier: GPL-3.0-only
// (Taken from the setup of WallAndLock, another program by the same maker.)
//
// Every account on this PC starts DataManagerForClaude.exe from the install folder. So nobody but an administrator may
// change that folder or any folder above it (by renaming one, another account could put its own program in that place).
// Program Files is safe already; any other folder is checked and locked here. Only settings.json is made changeable
// for everybody, later, by Setup (see InstallSteps).
using System;
using System.Collections.Generic;
using System.IO;
using System.Runtime.InteropServices;
using System.Security.AccessControl;
using System.Security.Principal;

static class InstallFolder
{
    public const string Name = "DataManagerForClaude";
    public static string Default { get { return Path.Combine(Environment.GetFolderPath(Environment.SpecialFolder.ProgramFiles), Name); } }

    // The folder a DataManagerForClaude folder is made in. Returns the full install folder, or null with the reason in "why".
    public static string Check(string chosen, string current, out string why)
    {
        why = null;
        string dir;
        try
        {
            chosen = (chosen ?? "").Trim().Trim('"');
            if (chosen.Length < 3 || chosen.StartsWith(@"\\") || !Path.IsPathRooted(chosen) || chosen[1] != ':')
            { why = Texts.Get("setup.driveOfThisPc", "example", @"C:\Programs"); return null; }
            if (chosen.IndexOf('%') >= 0) { why = Texts.Get("setup.noPercent"); return null; }
            dir = Path.GetFullPath(chosen);
            if (dir.Length > 3) dir = dir.TrimEnd('\\');   // a drive itself (C:\) stays as it is
            // Always a folder of its own, because removing the program deletes the whole install folder.
            if (!string.Equals(Path.GetFileName(dir), Name, StringComparison.OrdinalIgnoreCase)) dir = Path.Combine(dir, Name);
        }
        catch { why = Texts.Get("setup.badName"); return null; }

        var drive = new DriveInfo(dir.Substring(0, 1));
        if (!drive.IsReady || drive.DriveType != DriveType.Fixed)
        { why = Texts.Get("setup.fixedDrive"); return null; }
        if (!string.Equals(drive.DriveFormat, "NTFS", StringComparison.OrdinalIgnoreCase))
        { why = Texts.Get("setup.notNtfs"); return null; }
        string win = Environment.GetFolderPath(Environment.SpecialFolder.Windows);
        if (Under(dir, win)) { why = Texts.Get("setup.notWindows"); return null; }

        if (current != null && !Same(dir, current) && (Under(dir, current) || Under(current, dir)))
        { why = Texts.Get("setup.insideOld", "folder", current); return null; }
        // Only Program Files' own DataManagerForClaude folder is trusted as it is. Any other install folder must be new (Setup makes it,
        // already locked) or the one the program is in now: a folder that is already there may hold files someone put in.
        if (IsDefault(dir)) return dir;
        if (Directory.Exists(dir) && !Same(dir, current))
        { why = Texts.Get("setup.folderThere", "folder", dir); return null; }
        // That folder (when it is the current one) and every folder above that exists must be safe.
        for (string p = dir; p != null; p = Path.GetDirectoryName(p))
        {
            if (!Directory.Exists(p)) continue;
            if (!Safe(p, Same(p, current)))
            {
                why = Texts.Get("setup.notSafe", "folder", p, "example", dir.Substring(0, 3) + "Programs");
                return null;
            }
        }
        return dir;
    }

    // Makes the folder (and any missing folder above it), each one locked like Program Files from the moment it exists.
    // Checked again first, right before the program is copied in.
    public static void Prepare(string dir, string current)
    {
        if (IsDefault(dir)) { Directory.CreateDirectory(dir); return; }
        string why;
        if (Check(dir, current, out why) == null) throw new InvalidOperationException(why);
        var missing = new List<string>();
        for (string p = dir; p != null && !Directory.Exists(p); p = Path.GetDirectoryName(p)) missing.Add(p);
        missing.Reverse();
        if (missing.Count == 0)
        {
            // Only the folder the program is in now may already be there: it is locked again.
            if (!Same(dir, current) || !Safe(dir, true)) throw new InvalidOperationException(Texts.Get("setup.madeMeanwhile", "folder", dir));   // checked before it is touched
            Directory.SetAccessControl(dir, Locked());
            if (!Safe(dir, true)) throw new InvalidOperationException(Texts.Get("setup.madeMeanwhile", "folder", dir));
            return;
        }
        // Each folder is made locked in one step, and making it fails if it is already there.
        byte[] sd = Locked().GetSecurityDescriptorBinaryForm();
        foreach (string p in missing)
        {
            GCHandle pin = GCHandle.Alloc(sd, GCHandleType.Pinned);
            try
            {
                var sa = new SECURITY_ATTRIBUTES { nLength = Marshal.SizeOf(typeof(SECURITY_ATTRIBUTES)), lpSecurityDescriptor = pin.AddrOfPinnedObject() };
                if (!CreateDirectory(p, ref sa))
                {
                    int err = Marshal.GetLastWin32Error();
                    if (err == 183) throw new InvalidOperationException(Texts.Get("setup.madeMeanwhile", "folder", p));   // already exists
                    throw new IOException(Texts.Get("setup.notMade", "folder", p, "code", err.ToString()));
                }
            }
            finally { pin.Free(); }
            if (!Safe(p, Same(p, dir))) throw new InvalidOperationException(Texts.Get("setup.madeMeanwhile", "folder", p));
        }
    }

    [StructLayout(LayoutKind.Sequential)]
    struct SECURITY_ATTRIBUTES { public int nLength; public IntPtr lpSecurityDescriptor; public int bInheritHandle; }
    [DllImport("kernel32.dll", CharSet = CharSet.Unicode, SetLastError = true)]
    static extern bool CreateDirectory(string path, ref SECURITY_ATTRIBUTES sa);

    // Owner: administrators. Administrators and the system may do everything, everybody else may only read and start
    // programs. Nothing is taken over from the folder above.
    static DirectorySecurity Locked()
    {
        var admins = new SecurityIdentifier(WellKnownSidType.BuiltinAdministratorsSid, null);
        var sec = new DirectorySecurity();
        sec.SetOwner(admins);
        sec.SetAccessRuleProtection(true, false);
        const InheritanceFlags all = InheritanceFlags.ContainerInherit | InheritanceFlags.ObjectInherit;
        sec.AddAccessRule(new FileSystemAccessRule(admins, FileSystemRights.FullControl, all, PropagationFlags.None, AccessControlType.Allow));
        sec.AddAccessRule(new FileSystemAccessRule(new SecurityIdentifier(WellKnownSidType.LocalSystemSid, null), FileSystemRights.FullControl, all, PropagationFlags.None, AccessControlType.Allow));
        sec.AddAccessRule(new FileSystemAccessRule(new SecurityIdentifier(WellKnownSidType.BuiltinUsersSid, null), FileSystemRights.ReadAndExecute, all, PropagationFlags.None, AccessControlType.Allow));
        return sec;
    }

    // True when only administrators, the system and Windows' installer may rename, delete or change this folder, or
    // delete what is in it.
    static bool Safe(string dir) { return Safe(dir, false); }

    // installFolder: the install folder itself, where nobody else may even add files.
    static bool Safe(string dir, bool installFolder)
    {
        try
        {
            // A link to somewhere else (junction) is never trusted.
            if ((File.GetAttributes(dir) & FileAttributes.ReparsePoint) != 0) return false;
            DirectorySecurity sec = Directory.GetAccessControl(dir, AccessControlSections.Access | AccessControlSections.Owner);
            if (!Trusted(sec.GetOwner(typeof(SecurityIdentifier)) as SecurityIdentifier)) return false;
            FileSystemRights bad = FileSystemRights.ChangePermissions | FileSystemRights.TakeOwnership | FileSystemRights.DeleteSubdirectoriesAndFiles;
            if (Path.GetDirectoryName(dir) != null) bad |= FileSystemRights.Delete;   // a drive itself can't be deleted
            if (installFolder) bad |= FileSystemRights.WriteData | FileSystemRights.AppendData | FileSystemRights.WriteAttributes |
                                      FileSystemRights.WriteExtendedAttributes;
            foreach (FileSystemAccessRule r in sec.GetAccessRules(true, true, typeof(SecurityIdentifier)))
            {
                if (r.AccessControlType != AccessControlType.Allow) continue;
                if ((r.PropagationFlags & PropagationFlags.InheritOnly) != 0) continue;   // only for what is inside
                if (Trusted(r.IdentityReference as SecurityIdentifier)) continue;
                if ((r.FileSystemRights & bad) != 0) return false;
            }
            return true;
        }
        catch { return false; }
    }

    static bool Trusted(SecurityIdentifier s)
    {
        if (s == null) return false;
        string v = s.Value;
        return v == "S-1-5-18" || v == "S-1-5-32-544" || v == "S-1-3-0" ||                         // system, administrators, the creator
               v == "S-1-5-80-956008885-3418522649-1831038044-1853292631-2271478464";              // Windows' installer
    }

    // Program Files' own DataManagerForClaude folder: Windows protects it already.
    static bool IsDefault(string dir)
    {
        return Same(dir, Default) || Same(dir, Path.Combine(Environment.GetFolderPath(Environment.SpecialFolder.ProgramFilesX86), Name));
    }

    public static bool Under(string dir, string root)
    {
        return !string.IsNullOrEmpty(root) && dir.StartsWith(root.TrimEnd('\\') + "\\", StringComparison.OrdinalIgnoreCase);
    }

    public static bool Same(string a, string b)
    {
        return a != null && b != null && string.Equals(a.TrimEnd('\\'), b.TrimEnd('\\'), StringComparison.OrdinalIgnoreCase);
    }
}
