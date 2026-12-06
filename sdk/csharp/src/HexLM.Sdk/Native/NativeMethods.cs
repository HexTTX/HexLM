using System;
using System.IO;
using System.Runtime.InteropServices;
using System.Security.Cryptography;
using System.Text;
#if NET8_0_OR_GREATER
using System.Reflection;
using System.Runtime.CompilerServices;
#endif

[assembly: DefaultDllImportSearchPaths(DllImportSearchPath.AssemblyDirectory | DllImportSearchPath.SafeDirectories)]

namespace HexLM
{
    /// <summary>
    /// Optional integrity check run before <c>hexlm.dll</c> is loaded into the process. Configure
    /// once at startup before the first <see cref="HexlmClient"/> call.
    /// </summary>
    public static class NativeLibraryGuard
    {
        /// <summary>
        /// Expected hex-encoded SHA-256 digest of <c>hexlm.dll</c> (case-insensitive; spaces and
        /// hyphens are ignored). When set, loading fails if the candidate DLL's digest differs.
        /// </summary>
        public static string? ExpectedSha256 { get; set; }

        /// <summary>
        /// Optional host verifier called with the resolved full path of <c>hexlm.dll</c> before
        /// loading. Return <c>false</c> (or throw) to refuse loading the library.
        /// </summary>
        public static Func<string, bool>? VerifyLibrary { get; set; }

        internal static bool HasPolicy =>
            !string.IsNullOrWhiteSpace(ExpectedSha256) || VerifyLibrary != null;

        internal static void VerifyOrThrow(string path)
        {
            var expected = ExpectedSha256;
            if (!string.IsNullOrWhiteSpace(expected))
            {
                var want = ParseSha256Hex(expected!);
                var got = ComputeSha256(path);
                if (!FixedTimeEquals(want, got))
                {
                    throw new BadImageFormatException(
                        $"hexlm.dll SHA-256 mismatch for '{path}': expected {ToHex(want)}, got {ToHex(got)}");
                }
            }

            var verifier = VerifyLibrary;
            if (verifier != null && !verifier(path))
            {
                throw new BadImageFormatException($"hexlm.dll integrity check rejected '{path}'");
            }
        }

        internal static byte[] ComputeSha256(string path)
        {
            using var stream = new FileStream(path, FileMode.Open, FileAccess.Read, FileShare.Read);
            using var sha = SHA256.Create();
            return sha.ComputeHash(stream);
        }

        internal static string ToHex(byte[] bytes)
        {
            var sb = new StringBuilder(bytes.Length * 2);
            for (var i = 0; i < bytes.Length; i++)
            {
                sb.Append(bytes[i].ToString("x2"));
            }

            return sb.ToString();
        }

        private static byte[] ParseSha256Hex(string text)
        {
            var normalized = text.Trim().Replace("-", string.Empty).Replace(" ", string.Empty);
            if (normalized.Length != 64)
            {
                throw new BadImageFormatException("NativeLibraryGuard.ExpectedSha256 must be a 64-character hex SHA-256 digest");
            }

            var bytes = new byte[32];
            for (var i = 0; i < 32; i++)
            {
                var hi = Nibble(normalized[i * 2]);
                var lo = Nibble(normalized[i * 2 + 1]);
                if (hi < 0 || lo < 0)
                {
                    throw new BadImageFormatException("NativeLibraryGuard.ExpectedSha256 contains non-hex characters");
                }

                bytes[i] = (byte)((hi << 4) | lo);
            }

            return bytes;
        }

        private static int Nibble(char c) => c switch
        {
            >= '0' and <= '9' => c - '0',
            >= 'a' and <= 'f' => c - 'a' + 10,
            >= 'A' and <= 'F' => c - 'A' + 10,
            _ => -1,
        };

        private static bool FixedTimeEquals(byte[] a, byte[] b)
        {
            if (a.Length != b.Length)
            {
                return false;
            }

            var diff = 0;
            for (var i = 0; i < a.Length; i++)
            {
                diff |= a[i] ^ b[i];
            }

            return diff == 0;
        }
    }
}

namespace HexLM.Native
{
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
        private const uint LoadLibrarySearchDllLoadDir = 0x00000100;
        private const uint LoadLibrarySearchSystem32 = 0x00000800;
        private const uint SafeLoadFlags = LoadLibrarySearchDllLoadDir | LoadLibrarySearchSystem32;
        private const int ErrorBadExeFormat = 193;

#if NET8_0_OR_GREATER
        static NativeMethods()
        {
            NativeLibrary.SetDllImportResolver(typeof(NativeMethods).Assembly, ResolveLibrary);
        }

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

        [LibraryImport("kernel32", EntryPoint = "LoadLibraryExW", SetLastError = true, StringMarshalling = StringMarshalling.Utf16)]
        private static partial IntPtr LoadLibraryExW(string path, IntPtr file, uint flags);

        private static IntPtr ResolveLibrary(string libraryName, Assembly assembly, DllImportSearchPath? searchPath)
        {
            if (!string.Equals(libraryName, Library, StringComparison.Ordinal))
            {
                return IntPtr.Zero;
            }

            var candidate = FindCandidatePath(assembly);
            if (candidate != null)
            {
                NativeLibraryGuard.VerifyOrThrow(candidate);
                return LoadVerified(candidate);
            }

            if (NativeLibraryGuard.HasPolicy)
            {
                throw new DllNotFoundException("hexlm.dll was not found in trusted application directories for integrity verification");
            }

            return IntPtr.Zero;
        }

        internal static string? FindCandidatePath(Assembly assembly)
        {
            var rid = Environment.Is64BitProcess ? "win-x64" : "win-x86";
            var arch = Environment.Is64BitProcess ? "x64" : "x86";
            var baseDir = AppContext.BaseDirectory;
            var asmDir = string.IsNullOrEmpty(assembly.Location) ? null : Path.GetDirectoryName(assembly.Location);
            var candidates = new[]
            {
                asmDir == null ? null : Path.Combine(asmDir, "runtimes", rid, "native", "hexlm.dll"),
                Path.Combine(baseDir, "runtimes", rid, "native", "hexlm.dll"),
                Path.Combine(baseDir, arch, "hexlm.dll"),
                Path.Combine(baseDir, "hexlm.dll"),
                asmDir == null ? null : Path.Combine(asmDir, "hexlm.dll"),
            };
            for (var i = 0; i < candidates.Length; i++)
            {
                var path = candidates[i];
                if (!string.IsNullOrEmpty(path) && File.Exists(path))
                {
                    return path;
                }
            }

            return null;
        }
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
        private static extern IntPtr LoadLibraryExW(string path, IntPtr file, uint flags);

        private static readonly object PreloadLock = new();
        private static bool _preloaded;

        // .NET Framework does not resolve a package's runtimes folder. An AnyCPU host carries both
        // DLLs in x86\ and x64\ beside it, while a single-arch host places hexlm.dll directly in
        // BaseDirectory. Loading explicitly with LOAD_LIBRARY_SEARCH_DLL_LOAD_DIR |
        // LOAD_LIBRARY_SEARCH_SYSTEM32 binds the DllImport above safely and avoids CWD hijacking.
        internal static void Preload()
        {
            lock (PreloadLock)
            {
                if (_preloaded)
                {
                    return;
                }

                var dir = AppDomain.CurrentDomain.BaseDirectory;
                var archPath = Path.Combine(dir, Environment.Is64BitProcess ? "x64" : "x86", "hexlm.dll");
                var path = File.Exists(archPath) ? archPath : Path.Combine(dir, "hexlm.dll");
                if (File.Exists(path))
                {
                    NativeLibraryGuard.VerifyOrThrow(path);
                    LoadVerified(path);
                    _preloaded = true;
                    return;
                }

                if (NativeLibraryGuard.HasPolicy)
                {
                    throw new DllNotFoundException($"hexlm.dll was not found beside '{dir}' for integrity verification");
                }

                _preloaded = true;
            }
        }
#endif

        private static IntPtr LoadVerified(string path)
        {
            var handle = LoadLibraryExW(path, IntPtr.Zero, SafeLoadFlags);
            if (handle == IntPtr.Zero)
            {
                var err = Marshal.GetLastWin32Error();
                if (err == ErrorBadExeFormat)
                {
                    throw new BadImageFormatException($"LoadLibraryExW failed for '{path}' with Win32 error {err}");
                }

                throw new DllNotFoundException($"LoadLibraryExW failed for '{path}' with Win32 error {err}");
            }

            return handle;
        }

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
}
