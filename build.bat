@echo off
rem Builds DataManagerForClaudeSetup.exe (the installer, with DataManagerForClaude.exe and uninstall.exe inside).
rem Uses only tools already on this PC: Go, and the C# compiler of a .NET SDK or of Windows' own .NET Framework.
rem Nothing is downloaded (Go only uses its local module cache). The version comes from the VERSION file.
rem Result: ..\DataManagerForClaude_installer\DataManagerForClaudeSetup.exe (or dist\ when that folder is missing).
setlocal
cd /d "%~dp0"
set /p VER=<VERSION
for /f "tokens=1-3 delims=." %%a in ("%VER%") do (set V1=%%a& set V2=%%b& set V3=%%c)
echo Building Data Manager for Claude %VER%

set "TMPOUT=%TEMP%\DataManagerForClaude-build"
set "OUTDIR=%~dp0dist"
if exist "%~dp0..\DataManagerForClaude_installer" set "OUTDIR=%~dp0..\DataManagerForClaude_installer"
if exist "%TMPOUT%" rmdir /s /q "%TMPOUT%"
mkdir "%TMPOUT%"
if not exist "%OUTDIR%" mkdir "%OUTDIR%"

rem ---- the program (Go) ----
for /f "delims=" %%M in ('go env GOMODCACHE') do set "MODCACHE=%%M"
set "MODURL=file:///%MODCACHE:\=/%/cache/download"
echo {}> "%TMPOUT%\version-info.json"
set GOFLAGS=
set "GOPROXY=%MODURL%"
set GOSUMDB=off
go run github.com/josephspurrier/goversioninfo/cmd/goversioninfo@v1.7.0 -64 -icon pictures\program-icon.ico ^
  -company ProNet -product-name "Data Manager for Claude" -description "Data Manager for Claude" ^
  -copyright "Copyright (c) 2026 ProNet" -original-name DataManagerForClaude.exe -internal-name DataManagerForClaude ^
  -ver-major %V1% -ver-minor %V2% -ver-patch %V3% -product-ver-major %V1% -product-ver-minor %V2% -product-ver-patch %V3% ^
  -file-version %VER%.0 -product-version %VER%.0 -o program\program-info.syso "%TMPOUT%\version-info.json"
if errorlevel 1 (echo BUILD FAILED: version info& exit /b 1)
set GOPROXY=off
set GOFLAGS=-mod=mod
set GOOS=windows
set GOARCH=amd64
go build -trimpath -ldflags "-s -w -H windowsgui -X main.version=%VER%" -o "%TMPOUT%\DataManagerForClaude.exe" .\program
set BUILDERR=%errorlevel%
del program\program-info.syso
if not "%BUILDERR%"=="0" (echo BUILD FAILED: DataManagerForClaude.exe& exit /b 1)
echo Built DataManagerForClaude.exe

rem ---- setup and uninstall (C#) ----
set "FW=%WINDIR%\Microsoft.NET\Framework64\v4.0.30319"
set "CSC="
set "SDKVER="
for /f "delims=" %%V in ('dotnet --version 2^>nul') do set "SDKVER=%%V"
if defined SDKVER if exist "%ProgramFiles%\dotnet\sdk\%SDKVER%\Roslyn\bincore\csc.exe" set "CSC=%ProgramFiles%\dotnet\sdk\%SDKVER%\Roslyn\bincore\csc.exe"
if defined CSC goto roslyn
echo Using the compiler of Windows' .NET Framework
set "CSC=%FW%\csc.exe"
set OPTS=/nologo /optimize+ /target:winexe /platform:x64 /win32icon:pictures\program-icon.ico /r:System.Windows.Forms.dll /r:System.Drawing.dll /r:System.Web.Extensions.dll
goto csharp
:roslyn
echo Using the compiler of .NET SDK %SDKVER%
set OPTS=/nologo /noconfig /nostdlib+ /optimize+ /deterministic+ /target:winexe /platform:x64 /win32icon:pictures\program-icon.ico "/r:%FW%\mscorlib.dll" "/r:%FW%\System.dll" "/r:%FW%\System.Core.dll" "/r:%FW%\System.Drawing.dll" "/r:%FW%\System.Windows.Forms.dll" "/r:%FW%\System.Web.Extensions.dll"
:csharp
> "%TMPOUT%\Version.cs" echo [assembly: System.Reflection.AssemblyCompany("ProNet")]
>> "%TMPOUT%\Version.cs" echo [assembly: System.Reflection.AssemblyProduct("Data Manager for Claude")]
>> "%TMPOUT%\Version.cs" echo [assembly: System.Reflection.AssemblyCopyright("Copyright (c) 2026 ProNet")]
>> "%TMPOUT%\Version.cs" echo [assembly: System.Reflection.AssemblyVersion("%VER%.0")]
>> "%TMPOUT%\Version.cs" echo [assembly: System.Reflection.AssemblyFileVersion("%VER%.0")]

rem The texts of every language go inside both.
set "TEXTS="
for %%F in (program\texts\*.json) do call set "TEXTS=%%TEXTS%% /resource:program\texts\%%~nxF,texts.%%~nxF"

"%CSC%" %OPTS% %TEXTS% /define:UNINSTALLER /win32manifest:setup\setup.manifest "/out:%TMPOUT%\uninstall.exe" setup\*.cs "%TMPOUT%\Version.cs"
if errorlevel 1 (echo BUILD FAILED: uninstall.exe& exit /b 1)
echo Built uninstall.exe

rem Rollback: the setup of the version before is kept in Previous\ before it is replaced (only that one).
powershell -NoProfile -ExecutionPolicy Bypass -Command "$o='%OUTDIR%\DataManagerForClaudeSetup.exe'; if(Test-Path $o){$ov=(Get-Item $o).VersionInfo.FileVersion; if($ov -ne '%VER%.0'){$v=($ov -split '\.')[0..2] -join '.'; $d='%OUTDIR%\Previous'; New-Item -ItemType Directory -Force $d | Out-Null; $t=Join-Path $d ('DataManagerForClaudeSetup-'+$v+'.exe'); if(-not(Test-Path $t)){Copy-Item $o $t; 'Kept the previous setup '+$v+' in Previous'}; Get-ChildItem $d -Filter 'DataManagerForClaudeSetup-*.exe' | Where-Object { $_.Name -ne (Split-Path $t -Leaf) } | ForEach-Object { Remove-Item -LiteralPath $_.FullName -Force; 'Removed the older setup '+$_.Name }}}"

"%CSC%" %OPTS% %TEXTS% /win32manifest:setup\setup.manifest "/resource:%TMPOUT%\DataManagerForClaude.exe,DataManagerForClaude.exe" "/resource:%TMPOUT%\uninstall.exe,uninstall.exe" "/out:%OUTDIR%\DataManagerForClaudeSetup.exe" setup\*.cs "%TMPOUT%\Version.cs"
if errorlevel 1 (echo BUILD FAILED: DataManagerForClaudeSetup.exe& exit /b 1)
rmdir /s /q "%TMPOUT%"
echo Built DataManagerForClaudeSetup.exe in %OUTDIR%
