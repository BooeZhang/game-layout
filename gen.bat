@echo off
REM Save this file as ANSI or UTF-8 WITHOUT BOM. Pure ASCII to avoid mojibake.
REM If you still have encoding issues you can uncomment the next line (Windows 10+ supports UTF-8 codepage 65001):
REM chcp 65001 >nul
setlocal ENABLEDELAYEDEXPANSION

REM ===== CONFIG =====
set "PROTO_ROOT=api\proto"
set "GO_OUT=.\pkg\protocol"
set "CLEAN=no"            REM yes = remove old *_pb.go first
set "DEBUG=0"             REM 1 = verbose
REM ===================

echo [proto] start

if "%DEBUG%"=="1" (
  echo DEBUG ON
  echo PROTO_ROOT=%PROTO_ROOT%
  echo GO_OUT=%GO_OUT%
)

REM --- check required binaries (no use of || to avoid parser issues) ---
call :check_bin protoc "Install protoc and add to PATH"
call :check_bin protoc-gen-go "go install google.golang.org/protobuf/cmd/protoc-gen-go@latest"
call :check_bin protoc-gen-go-grpc "go install google.golang.org/grpc/cmd/protoc-gen-go-grpc@latest"

REM --- create output dir ---
if not exist "%GO_OUT%" (
  mkdir "%GO_OUT%"
  if errorlevel 1 (
    echo ERROR create output dir failed: %GO_OUT%
    exit /b 1
  )
)

if /I "%CLEAN%"=="yes" (
  echo [proto] clean old *_pb.go
  for /r %%f in (*_pb.go) do (
    if "%DEBUG%"=="1" echo del %%f
    del /q "%%f"
  )
)

if not exist "%PROTO_ROOT%" (
  echo ERROR proto root not found: %PROTO_ROOT%
  exit /b 1
)

echo [proto] collect .proto
set "FILE_LIST="
for /r "%PROTO_ROOT%" %%f in (*.proto) do (
  if "%DEBUG%"=="1" echo found abs: %%f
  set "FILE_LIST=!FILE_LIST! "%%f""
)

if "!FILE_LIST!"=="" (
  echo WARNING no proto files
  exit /b 0
)

if "%DEBUG%"=="1" echo list: !FILE_LIST!

echo [proto] run protoc
REM Use absolute path for include (-I) to match absolute file paths
for %%I in ("%PROTO_ROOT%") do set ABS_PROTO_ROOT=%%~fI
if "%DEBUG%"=="1" echo ABS_PROTO_ROOT=%ABS_PROTO_ROOT%
if "%DEBUG%"=="1" echo protoc -I "%ABS_PROTO_ROOT%" --go_out="%GO_OUT%" --go_opt=paths=source_relative --go-grpc_out="%GO_OUT%" --go-grpc_opt=paths=source_relative !FILE_LIST!
protoc -I "%ABS_PROTO_ROOT%" --go_out="%GO_OUT%" --go_opt=paths=source_relative --go-grpc_out="%GO_OUT%" --go-grpc_opt=paths=source_relative !FILE_LIST!
if errorlevel 1 (
  echo ERROR protoc failed (set DEBUG=1 and re-run)
  exit /b 1
)

echo [proto] done
goto :eof

REM ===== functions =====
:check_bin
REM %1 = binary, %2 = hint
where %1 >nul 2>nul
if errorlevel 1 (
  echo ERROR missing %1. Hint: %~2
  exit /b 1
)
goto :eof