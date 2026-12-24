// Data Manager for Claude Setup - the texts of Setup and uninstall.exe, in the language of Windows.
// SPDX-License-Identifier: GPL-3.0-only
//
// The same text files as the program's (program\texts, names that start with "setup."), put inside by build.bat. A
// language we do not have, or a text missing in it, is shown in English.
using System;
using System.Collections.Generic;
using System.Globalization;
using System.IO;
using System.Reflection;
using System.Text;
using System.Web.Script.Serialization;
using System.Windows.Forms;

static class Texts
{
    static readonly Dictionary<string, object> english = Read("en"), chosen = Read(Find(CultureInfo.CurrentUICulture.Name)) ?? english;

    public static bool RightToLeft { get { return Get("languageDirection") == "rtl"; } }

    // A question or message box that follows the reading direction.
    public static DialogResult Box(IWin32Window owner, string text, string title, MessageBoxButtons buttons, MessageBoxIcon icon)
    {
        return MessageBox.Show(owner, text, title, buttons, icon, MessageBoxDefaultButton.Button1,
            RightToLeft ? MessageBoxOptions.RtlReading | MessageBoxOptions.RightAlign : 0);
    }

    // A text by its name. Its {places} are filled in from pairs: name, value, name, value... {program} is always known.
    public static string Get(string key, params string[] fill)
    {
        object found;
        string text = chosen.TryGetValue(key, out found) && !string.IsNullOrEmpty(found as string) ? (string)found
                    : english != null && english.TryGetValue(key, out found) ? (string)found : key;
        var done = new StringBuilder();
        for (int at = 0; at < text.Length; )
        {
            int open = text.IndexOf('{', at), close = open < 0 ? -1 : text.IndexOf('}', open);
            if (close < 0) { done.Append(text, at, text.Length - at); break; }
            done.Append(text, at, open - at).Append(Value(text.Substring(open + 1, close - open - 1), fill));
            at = close + 1;
        }
        return done.ToString().Replace("\n", "\r\n");
    }

    static string Value(string place, string[] fill)
    {
        for (int i = 0; i + 1 < fill.Length; i += 2) if (fill[i] == place) return fill[i + 1];
        return place == "program" ? InstallSteps.Product : "{" + place + "}";
    }

    // sv-SE finds sv, and pt-PT finds pt-BR (the same language from another country).
    static string Find(string culture)
    {
        string near = "en", start = culture.Split('-')[0];
        foreach (string file in Assembly.GetExecutingAssembly().GetManifestResourceNames())
        {
            if (!file.StartsWith("texts.", StringComparison.Ordinal)) continue;
            string code = file.Substring(6, file.Length - 6 - ".json".Length);
            if (code.Equals(culture, StringComparison.OrdinalIgnoreCase)) return code;
            if (code.Split('-')[0].Equals(start, StringComparison.OrdinalIgnoreCase)) near = code;
        }
        return near;
    }

    static Dictionary<string, object> Read(string code)
    {
        using (Stream s = Assembly.GetExecutingAssembly().GetManifestResourceStream("texts." + code + ".json"))
        {
            if (s == null) return null;
            using (var r = new StreamReader(s, Encoding.UTF8))
                return new JavaScriptSerializer().DeserializeObject(r.ReadToEnd()) as Dictionary<string, object>;
        }
    }
}
