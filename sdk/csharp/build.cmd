@echo off
rem Builds hexlm.dll for x64 and x86, tests HexLM.Sdk on net8.0 as x64 and net462 as x86 against
rem the test server, and packs build\packages\HexLM.Sdk.<version>.nupkg.
rem SKIP_NATIVE=1 reuses the release DLLs already under sdk\cpp\build.
setlocal
cd /d "%~dp0"
if not "%SKIP_NATIVE%"=="1" (
  call ..\cpp\build.cmd x64 release || exit /b 1
  call ..\cpp\build.cmd x86 release || exit /b 1
)
set "HEXLM_TEST_SERVER=%~dp0..\cpp\build\x64-release\hexlm-testserver.exe"
if not exist "%HEXLM_TEST_SERVER%" (
  echo %HEXLM_TEST_SERVER% not found; build the C++ SDK first. 1>&2
  exit /b 1
)
dotnet build tests\HexLM.Sdk.Tests\HexLM.Sdk.Tests.csproj -c Release -nologo || exit /b 1
tests\HexLM.Sdk.Tests\bin\Release\net8.0\HexLM.Sdk.Tests.exe || exit /b 1
tests\HexLM.Sdk.Tests\bin\Release\net462\HexLM.Sdk.Tests.exe || exit /b 1
dotnet pack src\HexLM.Sdk\HexLM.Sdk.csproj -c Release -nologo -o build\packages || exit /b 1
exit /b 0
