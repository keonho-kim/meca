// Purpose: Supply a disposable native GUI for the Windows desktop integration test.
// Pattern: Standalone STA form. Each instance keeps its own state in memory.
// Usage: Compile on a disposable Windows x64 desktop with the framework C# compiler.
// Related: scripts/test/windows.ps1, internal/tools/desktop/native_test.go.
using System;
using System.Windows.Forms;
using System.IO;
using System.Runtime.InteropServices;
using System.Text;

internal class TestWindow : Form
{
    [DllImport("kernel32.dll")] static extern uint GetCurrentThreadId();
    [DllImport("user32.dll")] static extern IntPtr GetThreadDesktop(uint thread);
    [DllImport("user32.dll", CharSet = CharSet.Unicode)]
    static extern bool GetUserObjectInformation(IntPtr handle, int index, StringBuilder value, int size, out int needed);

    private TestWindow()
    {
        var name = new StringBuilder(256);
        int needed;
        if (!GetUserObjectInformation(GetThreadDesktop(GetCurrentThreadId()), 2, name, name.Capacity * 2, out needed))
            throw new InvalidOperationException("Cannot identify the test desktop");
        Text = "Fixture " + name;
        string scratch = Environment.GetEnvironmentVariable("MECA_SCRATCH");
        File.WriteAllText(Path.Combine(scratch, "desktop"), name.ToString());
        Width = 420;
        Height = 220;
        var field = new TextBox { Left = 16, Top = 16, Width = 325 };
        var save = new Button { Text = "Save", Left = 16, Top = 62, Width = 325 };
        var status = new Label { Text = "Ready", Left = 16, Top = 108, AutoSize = true };
        save.Click += delegate {
            status.Text = "Saved " + field.Text;
            File.WriteAllText(Path.Combine(scratch, "saved"), field.Text);
        };
        Controls.AddRange(new Control[] { field, save, status });
    }

    [STAThread]
    public static void Main()
    {
        Application.EnableVisualStyles();
        Application.Run(new TestWindow());
    }
}
