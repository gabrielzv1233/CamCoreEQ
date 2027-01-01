@echo off
setlocal
cd /d "%~dp0"
set "SOURCE=%~1"
where py >nul 2>nul
if %errorlevel%==0 (
    set "PY=py -3"
) else (
    set "PY=python"
)
if defined SOURCE (
    %PY% prepare.py "%SOURCE%" || goto fail
) else (
    %PY% prepare.py || goto fail
)
if not exist bin mkdir bin
go build -trimpath -o bin\camcoreeq-windows-amd64.exe . || goto fail
start "" http://127.0.0.1:8080/
bin\camcoreeq-windows-amd64.exe -preview
exit /b %errorlevel%
:fail
echo Preview preparation failed. Check Python 3, Go, and the pinned index.html source.
pause
exit /b 1
