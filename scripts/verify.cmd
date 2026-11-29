@echo off
REM Local verification helper for MeetAndEat (Windows).
REM Runs practical checks that apply to the current state of the repo.
setlocal
cd /d "%~dp0\.."
set "FAIL=0"

echo.
echo === Secret scan (tracked files) ===
git ls-files | findstr /R /C:"^\.env$" /C:"\.local\.json$" >nul 2>&1
if %errorlevel%==0 (
  echo FAIL: secret-looking files are tracked in git
  set "FAIL=1"
) else (
  echo OK: no .env or *.local.json files tracked
)

echo.
echo === docker compose config ===
where docker >nul 2>&1
if errorlevel 1 (
  echo SKIP: docker not installed
) else (
  set "SESSION_SECRET=verify-placeholder"
  docker compose config --quiet >nul 2>compose-err.txt
  if errorlevel 1 (
    echo FAIL: docker compose config failed:
    type compose-err.txt
    set "FAIL=1"
  ) else (
    echo OK: docker compose config valid
  )
  del compose-err.txt >nul 2>&1
)

echo.
echo === Backend checks ===
if not exist backend\go.mod (
  echo SKIP: backend\ not scaffolded yet
) else (
  where go >nul 2>&1
  if errorlevel 1 (
    echo SKIP: go not installed
  ) else (
    pushd backend
    for /f %%i in ('gofmt -l .') do set "GOFMTDIRTY=1"
    if defined GOFMTDIRTY (
      echo FAIL: gofmt issues in backend
      set "FAIL=1"
    ) else (
      echo gofmt clean
    )
    go vet ./... && go test ./... -cover
    if errorlevel 1 (
      echo FAIL: backend checks failed
      set "FAIL=1"
    ) else (
      echo OK: backend checks passed
    )
    popd
  )
)

echo.
echo === Frontend checks ===
if not exist frontend\package.json (
  echo SKIP: frontend\ not scaffolded yet
) else (
  where npm >nul 2>&1
  if errorlevel 1 (
    echo SKIP: npm not installed
  ) else if not exist frontend\node_modules (
    echo SKIP: frontend dependencies not installed ^(run: cd frontend ^&^& npm ci^)
  ) else (
    pushd frontend
    call npm run lint && call npm run test:coverage
    if errorlevel 1 (
      echo FAIL: frontend checks failed
      set "FAIL=1"
    ) else (
      echo OK: frontend checks passed
    )
    popd
  )
)

echo.
if "%FAIL%"=="0" (
  echo Verification finished: no failures.
) else (
  echo Verification finished: FAILURES present ^(see above^).
)
exit /b %FAIL%
