@echo off
rem Builds hexlm.dll for x64 and x86, builds both hexlm-sdk wheels into build\dist, and tests
rem each in a fresh virtual environment of every local Python 3.10+ against the test server.
rem SKIP_NATIVE=1 reuses the release DLLs already under sdk\cpp\build; arguments go to
rem check.py (--python PATH, --require-both).
setlocal
cd /d "%~dp0"
if not "%SKIP_NATIVE%"=="1" (
  call ..\cpp\build.cmd x64 release || exit /b 1
  call ..\cpp\build.cmd x86 release || exit /b 1
)
set "HEXLM_TEST_SERVER=%~dp0..\cpp\build\x64-release\hexlm-testserver.exe"
py -3 check.py %* || exit /b 1
exit /b 0
