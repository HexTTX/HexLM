using XlmRuntime;
using XlmRuntime.Models;

var client = new XlmClient(new XlmConfig
{
    BaseUrl = Environment.GetEnvironmentVariable("XLM_BASE_URL") ?? "http://localhost:8080",
    AppId = Environment.GetEnvironmentVariable("XLM_APP_ID") ?? "",
    DeviceId = Environment.GetEnvironmentVariable("XLM_DEVICE_ID") ?? "csharp-demo-001",
});

var username = Environment.GetEnvironmentVariable("XLM_USERNAME") ?? "";
var password = Environment.GetEnvironmentVariable("XLM_PASSWORD") ?? "";
if (string.IsNullOrEmpty(username) || string.IsNullOrEmpty(password))
{
    Console.WriteLine("Set XLM_USERNAME and XLM_PASSWORD to run the SDK example.");
    return;
}

var login = client.LoginAccount(new LoginRequest { Username = username, Password = password }, out var balance);
Console.WriteLine($"Login: {login}, time={balance.BalanceTime}, points={balance.BalancePoints}");
if (login != XlmResult.Ok) return;

var authorize = client.Authorize(new AuthorizeRequest { Action = "run" }, out var decision);
Console.WriteLine($"Authorize: {authorize}, allowed={decision.Allowed}, reason={decision.Reason}");

var heartbeat = client.Heartbeat(out var status);
Console.WriteLine($"Heartbeat: {heartbeat}, status={status.SessionStatus}, next={status.NextHeartbeat}s");

client.Logout();
