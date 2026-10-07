@echo off
rem Builds and tests the C++ SDK for one architecture: build.cmd [x64^|x86] [release^|debug]
rem Finds Visual Studio with vswhere unless VCVARSALL names vcvarsall.bat.
setlocal
set "ARCH=%~1"
if "%ARCH%"=="" set "ARCH=x64"
set "CONFIG=%~2"
if "%CONFIG%"=="" set "CONFIG=release"
if not "%ARCH%"=="x64" if not "%ARCH%"=="x86" goto usage
if not "%CONFIG%"=="release" if not "%CONFIG%"=="debug" goto usage

set "VSWHERE=%ProgramFiles(x86)%\Microsoft Visual Studio\Installer\vswhere.exe"
if not defined VCVARSALL if exist "%VSWHERE%" (
  for /f "usebackq delims=" %%i in (`"%VSWHERE%" -latest -products * -requires Microsoft.VisualStudio.Component.VC.Tools.x86.x64 -find VC\Auxiliary\Build\vcvarsall.bat`) do set "VCVARSALL=%%i"
)
if not exist "%VCVARSALL%" (
  echo vcvarsall.bat not found; set VCVARSALL to its path. 1>&2
  exit /b 1
)
call "%VCVARSALL%" %ARCH% >nul || exit /b 1

cd /d "%~dp0"
cmake --preset %ARCH%-%CONFIG% || exit /b 1
cmake --build --preset %ARCH%-%CONFIG% || exit /b 1
ctest --preset %ARCH%-%CONFIG% || exit /b 1
exit /b 0

:usage
echo usage: build.cmd [x64^|x86] [release^|debug] 1>&2
exit /b 2
