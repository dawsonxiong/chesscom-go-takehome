<#
  Windows entry point, mirroring the Makefile target for target. Run it through
  make.cmd in the repository root:

      .\make up

  Written for Windows PowerShell 5.1, which ships with Windows, so nothing has
  to be installed beyond Docker Desktop, kind and kubectl. It also runs under
  PowerShell 7 on any OS. Keep this file ASCII: 5.1 reads BOM-less files as
  the ANSI code page.
#>
param([Parameter(Position = 0)][string]$Target = "help")

$ErrorActionPreference = "Stop"

$Root       = Split-Path -Parent $PSScriptRoot
$Cluster    = "gogame"
$Ctx        = "kind-$Cluster"
$Ns         = "gogame"
$Url        = "http://localhost:8080"
# Where up waits for the app. Override like the Makefile's URL, e.g. to run
# this script from a container on kind's network.
if ($env:GOGAME_URL) { $Url = $env:GOGAME_URL }
$DevApiPort = 8081
$OnWindows  = [Environment]::OSVersion.Platform -eq "Win32NT"

# A path under the repository, joined with this OS's separator.
function RepoPath {
    $p = $Root
    foreach ($segment in $args) { $p = Join-Path $p $segment }
    return $p
}

# The program itself, never a function or alias of the same name: PowerShell
# looks names up case-insensitively and prefers functions, so a helper named
# like a tool would otherwise call itself.
function Get-Program([string]$name) {
    return Get-Command $name -CommandType Application -ErrorAction Stop | Select-Object -First 1
}

# Runs a native command and stops on a non-zero exit code, which PowerShell
# does not do by itself. A plain function, so "--context" style arguments
# pass through untouched instead of being parsed as PowerShell parameters.
function Run {
    $exe = $args[0]
    $rest = @($args | Select-Object -Skip 1)
    & (Get-Program $exe) @rest
    if ($LASTEXITCODE -ne 0) { throw "'$exe $($rest -join ' ')' failed (exit code $LASTEXITCODE)." }
}

# Runs a native command for its exit code only, silencing both streams. In
# Windows PowerShell, redirected stderr turns into errors, so relax that here.
function Test-Native {
    $exe = $args[0]
    $rest = @($args | Select-Object -Skip 1)
    $saved = $ErrorActionPreference
    $ErrorActionPreference = "Continue"
    try { & (Get-Program $exe) @rest *> $null } catch { return $false } finally { $ErrorActionPreference = $saved }
    return ($LASTEXITCODE -eq 0)
}

function Invoke-Kubectl { Run kubectl --context $Ctx -n $Ns @args }

function Assert-Tools([string[]]$tools) {
    foreach ($t in $tools) {
        if (-not (Get-Command $t -ErrorAction SilentlyContinue)) {
            throw "Missing '$t'. See README.md > Prerequisites."
        }
    }
    if (-not (Test-Native docker info)) {
        throw "Docker is not running. Start Docker Desktop and retry."
    }
}

# Status of a GET, without throwing on 4xx/5xx in either PowerShell version.
function Get-Status([string]$uri) {
    try {
        return [int](Invoke-WebRequest -Uri $uri -UseBasicParsing -TimeoutSec 5).StatusCode
    } catch {
        $response = $_.Exception.Response
        if ($response) { return [int]$response.StatusCode }
        return 0
    }
}

function Invoke-Up {
    Assert-Tools docker, kind, kubectl

    $saved = $ErrorActionPreference
    $ErrorActionPreference = "Continue"   # "No kind clusters found." goes to stderr
    $clusters = @(& kind get clusters 2> $null)
    $ErrorActionPreference = $saved
    if ($clusters -notcontains $Cluster) {
        Run kind create cluster --config (RepoPath deploy kind-config.yaml) --wait 60s
    }

    Run docker build -t gogame-backend:dev (RepoPath backend)
    Run docker build -t gogame-frontend:dev (RepoPath frontend)
    Run kind load docker-image gogame-backend:dev gogame-frontend:dev --name $Cluster

    Run kubectl --context $Ctx apply -k (RepoPath deploy k8s)
    # Images keep the same :dev tag, so restart to pick up freshly loaded ones.
    Invoke-Kubectl rollout restart deployment/backend deployment/frontend

    Invoke-Kubectl rollout status statefulset/mysql --timeout=300s
    Invoke-Kubectl rollout status deployment/backend --timeout=300s
    Invoke-Kubectl rollout status deployment/frontend --timeout=120s

    # As in the Makefile: rollout status can report success a moment before a
    # Recreate swap lands, so wait until a request through nginx reaches the
    # API and MySQL (an unknown game id returns the API's own 404).
    Write-Host -NoNewline "Waiting for the app to answer"
    for ($i = 0; $i -lt 60; $i++) {
        if ((Get-Status "$Url/api/games/ready-check") -eq 404) {
            Write-Host " ok"
            Write-Host ""
            Write-Host "  Go is running at $Url"
            Write-Host ""
            return
        }
        Write-Host -NoNewline "."
        Start-Sleep -Seconds 2
    }
    throw "Timed out waiting for $Url"
}

# The smoke test is a bash script; run it in a throwaway Linux container on
# kind's Docker network, so Windows needs no bash, curl or jq. It talks to the
# frontend's NodePort on the cluster node, the same path the browser takes.
function Invoke-Smoke {
    Assert-Tools docker
    $scripts = RepoPath scripts
    Run docker run --rm --network kind -v "${scripts}:/scripts:ro" alpine:3.22 sh -c `
        "apk add --no-cache -q bash curl jq && tr -d '\r' < /scripts/smoke.sh > /tmp/smoke.sh && bash /tmp/smoke.sh http://$Cluster-control-plane:30080"
}

# Unit tests with a local Go if there is one, otherwise in the build image.
function Invoke-Test {
    $backend = RepoPath backend
    if (Get-Command go -ErrorAction SilentlyContinue) {
        Push-Location $backend
        try { Run go test ./... } finally { Pop-Location }
        return
    }
    Assert-Tools docker
    Run docker run --rm -v "${backend}:/src:ro" -w /src golang:1.26-alpine go test ./...
}

# MySQL in Docker, the API and Vite on the host. Vite runs in the foreground;
# Ctrl-C stops it, and the finally block stops the API.
function Invoke-Dev {
    Assert-Tools docker, go, pnpm
    Run docker compose -f (RepoPath docker-compose.yml) up -d --wait mysql

    $backend = RepoPath backend
    $frontend = RepoPath frontend
    $binary = "server"
    if ($OnWindows) { $binary = "server.exe" }
    $server = RepoPath backend bin $binary
    Push-Location $backend
    try { Run go build -o $server ./cmd/server } finally { Pop-Location }
    Push-Location $frontend
    try { Run pnpm install --frozen-lockfile } finally { Pop-Location }

    Write-Host ""
    Write-Host "  Open the Local URL Vite prints below (normally http://localhost:5173)."
    Write-Host "  API on :$DevApiPort, MySQL on :3306. Ctrl-C stops both servers."
    Write-Host ""

    $env:PORT = "$DevApiPort"
    $env:API_PORT = "$DevApiPort"
    $api = Start-Process -FilePath $server -WorkingDirectory $backend -NoNewWindow -PassThru
    Push-Location $frontend
    try {
        & pnpm dev
    } finally {
        Pop-Location
        if (-not $api.HasExited) { Stop-Process -Id $api.Id -Force }
        Remove-Item Env:PORT, Env:API_PORT -ErrorAction SilentlyContinue
    }
}

function Show-Help {
    Write-Host "Usage: .\make <target>"
    Write-Host ""
    Write-Host "  up       Build and run the whole stack on a local kind cluster"
    Write-Host "  down     Delete the local cluster (and its data)"
    Write-Host "  status   Show pods and services"
    Write-Host "  logs     Tail backend logs"
    Write-Host "  test     Run backend unit tests (in Docker if Go is not installed)"
    Write-Host "  smoke    Run the end-to-end API check against the running stack (in Docker)"
    Write-Host "  dev      Run MySQL, the API and the Vite dev server (needs Go and pnpm)"
}

try {
    switch ($Target) {
        "up"     { Invoke-Up }
        "down"   { Assert-Tools kind; Run kind delete cluster --name $Cluster }
        "status" { Invoke-Kubectl get "pods,svc,pvc" }
        "logs"   { Invoke-Kubectl logs -f deployment/backend }
        "test"   { Invoke-Test }
        "smoke"  { Invoke-Smoke }
        "dev"    { Invoke-Dev }
        "help"   { Show-Help }
        default  { Show-Help; throw "Unknown target '$Target'." }
    }
} catch {
    Write-Host ""
    Write-Host "Error: $($_.Exception.Message)" -ForegroundColor Red
    exit 1
}
