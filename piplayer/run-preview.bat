@echo off
setlocal
cd /d "%~dp0"
set "SOURCE=%~1"
if not defined SOURCE (
    if not exist "upstream\index.html" (
        git clone https://github.com/gabrielzv1233/CamCoreEQ.git upstream || goto fail
    )
    git -C upstream show 3b0bd39a1806d7db56c3062733734ae02fc609d3:index.html > upstream-index.html || goto fail
    set "SOURCE=upstream-index.html"
)
py -3 prepare.py "%SOURCE%" || goto fail
if not exist bin mkdir bin
go build -trimpath -o bin\camcoreeq-windows-amd64.exe . || goto fail
start "" http://127.0.0.1:8080/
bin\camcoreeq-windows-amd64.exe -preview
exit /b %errorlevel%
:fail
echo Preview preparation failed. Check Git, Python, and the source revision.
pause
exit /b 1
