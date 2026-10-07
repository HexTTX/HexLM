using System;
using System.IO;
using System.Runtime.InteropServices;
using System.Text;
#if NET8_0_OR_GREATER
using System.Runtime.CompilerServices;
#endif

namespace HexLM.Native;

/// <summary>The host callbacks as hexlm.h lays them out: seven pointer-sized fields.</summary>
[StructLayout(LayoutKind.Sequential)]
internal struct Hooks
{
    public IntPtr User;
    public IntPtr OnEvent;
    public IntPtr OnConfirm;
    public IntPtr DogSign;
    public IntPtr StoreLoad;
    public IntPtr StoreSave;
    public IntPtr StoreDelete;
}

[UnmanagedFunctionPointer(CallingConvention.StdCall)]
internal delegate void EventFn(IntPtr user, IntPtr eventJson);

[UnmanagedFunctionPointer(CallingConvention.StdCall)]
internal delegate int ConfirmFn(IntPtr user, IntPtr questionJson);

[UnmanagedFunctionPointer(CallingConvention.StdCall)]
internal delegate int DogSignFn(IntPtr user, IntPtr message, UIntPtr length, IntPtr signature);

[UnmanagedFunctionPointer(CallingConvention.StdCall)]
internal delegate int StoreLoadFn(IntPtr user, IntPtr buffer, UIntPtr capacity, IntPtr length);

[UnmanagedFunctionPointer(CallingConvention.StdCall)]
internal delegate int StoreSaveFn(IntPtr user, IntPtr data, UIntPtr length);

[UnmanagedFunctionPointer(CallingConvention.StdCall)]
internal delegate int StoreDeleteFn(IntPtr user);

/// <summary>The five exports of hexlm.dll; every one is __stdcall on x86.</summary>
internal static partial class NativeMethods
{
    private const string Library = "hexlm";

#if NET8_0_OR_GREATER
    [LibraryImport(Library)]
    [UnmanagedCallConv(CallConvs = new[] { typeof(CallConvStdcall) })]
    internal static partial IntPtr hexlm_version();

    [LibraryImport(Library)]
    [UnmanagedCallConv(CallConvs = new[] { typeof(CallConvStdcall) })]
    internal static partial int hexlm_create(byte[] configJson, ref Hooks hooks, out IntPtr client, out IntPtr errorJson);

    [LibraryImport(Library)]
    [UnmanagedCallConv(CallConvs = new[] { typeof(CallConvStdcall) })]
    internal static partial int hexlm_call(IntPtr client, byte[] method, byte[] requestJson, out IntPtr response);

    [LibraryImport(Library)]
    [UnmanagedCallConv(CallConvs = new[] { typeof(CallConvStdcall) })]
    internal static partial void hexlm_destroy(IntPtr client);

    [LibraryImport(Library)]
    [UnmanagedCallConv(CallConvs = new[] { typeof(CallConvStdcall) })]
    internal static partial void hexlm_free(IntPtr text);
#else
    [DllImport(Library, CallingConvention = CallingConvention.StdCall)]
    internal static extern IntPtr hexlm_version();

    [DllImport(Library, CallingConvention = CallingConvention.StdCall)]
    internal static extern int hexlm_create(byte[] configJson, ref Hooks hooks, out IntPtr client, out IntPtr errorJson);

    [DllImport(Library, CallingConvention = CallingConvention.StdCall)]
    internal static extern int hexlm_call(IntPtr client, byte[] method, byte[] requestJson, out IntPtr response);

    [DllImport(Library, CallingConvention = CallingConvention.StdCall)]
    internal static extern void hexlm_destroy(IntPtr client);

    [DllImport(Library, CallingConvention = CallingConvention.StdCall)]
    internal static extern void hexlm_free(IntPtr text);

    [DllImport("kernel32", CharSet = CharSet.Unicode, SetLastError = true)]
    private static extern IntPtr LoadLibraryW(string path);

    private static readonly object PreloadLock = new();
    private static bool _preloaded;

    // .NET Framework does not resolve a package's runtimes folder. An AnyCPU host carries both
    // DLLs in x86\ and x64\ beside it; loading the one for this process first makes the
    // DllImport above bind to it by name. Hosts built for one architecture have hexlm.dll next
    // to the exe, which the default search finds.
    internal static void Preload()
    {
        lock (PreloadLock)
        {
            if (_preloaded)
            {
                return;
            }

            _preloaded = true;
            var dir = AppDomain.CurrentDomain.BaseDirectory;
            var path = Path.Combine(dir, Environment.Is64BitProcess ? "x64" : "x86", "hexlm.dll");
            if (File.Exists(path))
            {
                LoadLibraryW(path);
            }
        }
    }
#endif

    /// <summary>Encodes text as null-terminated UTF-8 for the C interface.</summary>
    internal static byte[] Utf8(string text)
    {
        var bytes = new byte[Encoding.UTF8.GetByteCount(text) + 1];
        Encoding.UTF8.GetBytes(text, 0, text.Length, bytes, 0);
        return bytes;
    }

    /// <summary>Reads a null-terminated UTF-8 string the SDK handed over; null for a null pointer.</summary>
    internal static string? FromUtf8(IntPtr text)
    {
        if (text == IntPtr.Zero)
        {
            return null;
        }

        var length = 0;
        while (Marshal.ReadByte(text, length) != 0)
        {
            length++;
        }

        var bytes = new byte[length];
        Marshal.Copy(text, bytes, 0, length);
        return Encoding.UTF8.GetString(bytes);
    }

    /// <summary>Reads and frees a string the SDK allocated.</summary>
    internal static string? TakeString(IntPtr text)
    {
        try
        {
            return FromUtf8(text);
        }
        finally
        {
            if (text != IntPtr.Zero)
            {
                hexlm_free(text);
            }
        }
    }
}
