using System;
using System.Collections.Generic;
using System.Diagnostics;
using System.IO;
using System.Linq;
using System.Reflection;
using System.Runtime.CompilerServices;
using System.Threading.Tasks;

namespace HexLM.Tests;

/// <summary>Marks a static method, void or Task, as a test.</summary>
[AttributeUsage(AttributeTargets.Method)]
internal sealed class TestAttribute : Attribute
{
}

/// <summary>Thrown by <see cref="Check.Require"/> to stop a test whose next steps make no sense.</summary>
internal sealed class TestStopped : Exception
{
}

/// <summary>Assertions: a failed check is recorded and the test goes on; a failed requirement stops it.</summary>
internal static class Check
{
    private static readonly List<string> Failures = new();

    internal static IReadOnlyList<string> Take()
    {
        lock (Failures)
        {
            var taken = Failures.ToList();
            Failures.Clear();
            return taken;
        }
    }

    public static bool That(bool condition, string what, [CallerFilePath] string file = "", [CallerLineNumber] int line = 0)
    {
        if (!condition)
        {
            lock (Failures)
            {
                Failures.Add($"{Path.GetFileName(file)}:{line}: {what}");
            }
        }

        return condition;
    }

    public static void Require(bool condition, string what, [CallerFilePath] string file = "", [CallerLineNumber] int line = 0)
    {
        if (!That(condition, what, file, line))
        {
            throw new TestStopped();
        }
    }

    /// <summary>Requires a call to succeed and returns its value.</summary>
    public static T Ok<T>(HexlmResult<T> result, string what, [CallerFilePath] string file = "", [CallerLineNumber] int line = 0)
    {
        Require(result.Ok, $"{what}: {result}", file, line);
        return result.Value;
    }

    public static void Ok(HexlmResult result, string what, [CallerFilePath] string file = "", [CallerLineNumber] int line = 0) =>
        Require(result.Ok, $"{what}: {result}", file, line);
}

internal static class Program
{
    // Runs every test, or those whose Class.Method name contains one of the arguments; exits 1 on
    // any failure or when nothing matched.
    private static int Main(string[] args)
    {
        Console.WriteLine($"HexLM.Sdk tests on {Framework()} {(Environment.Is64BitProcess ? "x64" : "x86")}, hexlm.dll {HexlmClient.SdkVersion}");
        var tests = typeof(Program).Assembly.GetTypes()
            .SelectMany(t => t.GetMethods(BindingFlags.Static | BindingFlags.Public | BindingFlags.NonPublic))
            .Where(m => m.GetCustomAttribute<TestAttribute>() != null)
            .Where(m => args.Length == 0 || args.Any(a => $"{m.DeclaringType!.Name}.{m.Name}".IndexOf(a, StringComparison.OrdinalIgnoreCase) >= 0))
            .OrderBy(m => m.DeclaringType!.Name).ThenBy(m => m.MetadataToken)
            .ToList();
        var failed = 0;
        foreach (var test in tests)
        {
            var watch = Stopwatch.StartNew();
            try
            {
                if (test.Invoke(null, null) is Task task)
                {
                    task.GetAwaiter().GetResult();
                }
            }
            catch (Exception e)
            {
                var inner = e is TargetInvocationException { InnerException: { } x } ? x : e;
                if (inner is not TestStopped)
                {
                    Check.That(false, "threw " + inner);
                }
            }

            var failures = Check.Take();
            Console.WriteLine($"{(failures.Count == 0 ? "PASS" : "FAIL")} {test.DeclaringType!.Name}.{test.Name} ({watch.ElapsedMilliseconds} ms)");
            foreach (var failure in failures)
            {
                Console.WriteLine("    " + failure);
            }

            failed += failures.Count == 0 ? 0 : 1;
        }

        Console.WriteLine($"{tests.Count - failed}/{tests.Count} passed");
        return failed == 0 && tests.Count > 0 ? 0 : 1;
    }

    private static string Framework()
    {
#if NET8_0_OR_GREATER
        return System.Runtime.InteropServices.RuntimeInformation.FrameworkDescription;
#else
        return ".NET Framework " + Environment.Version;
#endif
    }
}
