---
name: eepaper-build-test
description: >-
  Builds, tests, and cross-compiles the ee-paper single-binary Go + React monolith.
  Use this skill when running unit/integration tests, compiling frontend bundles into
  embedded Go assets, building Windows/Linux amd64/arm64 binaries, or resolving
  ee-paper.exe file-lock errors on Windows.
---

# Build, Test & Cross-Compile (`ee-paper`)

Use this workflow whenever verifying backend/frontend changes or producing deployable single-binary executables.

## Step-by-Step Procedure

1. **Stop Any Running `ee-paper.exe` Instance (Windows Lock Check)**:
   - On Windows, `go build` cannot overwrite `c:\table\ee-paper\ee-paper.exe` while it is running.
   - If started as a background task in the current session, stop that task first; otherwise stop any stray `ee-paper` process before running `build.ps1`.

2. **Run Automated Verification (`go test` + TypeScript + Multi-OS Build)**:
   - **On Windows (PowerShell)** — run from `c:\table\ee-paper`:
     ```powershell
     powershell -ExecutionPolicy Bypass -File .\.agents\skills\eepaper-build-test\scripts\verify.ps1
     ```
   - **On Linux / macOS (Bash)** — run from project root:
     ```bash
     (cd backend && go test -v ./...) && chmod +x ./build.sh && ./build.sh
     ```
   - Or run backend tests alone during fast iteration:
     ```bash
     cd backend && go test -v ./...
     ```

3. **Verify Binary Footprint & Test Assertions**:
   - Confirm `eepaper/internal/pdf` passes:
     - `TestAutoSectionPageMultiColumnAndFallback`
     - `TestNudiToUnicodeKolaraPathrikeAndKerningRepairs`
     - `TestKolaraPatrikePage4EmpiricalLayout`
     - `TestRealKolaraPatrikeSamplePDFEndToEnd` (`0` pairwise overlaps across all pages)
   - Confirm `eepaper/internal/server` passes `TestEndToEndMonolithFlows`.
   - Confirm output binaries in `c:\table\ee-paper` stay compact (`~15–20 MB` each, `CGO_ENABLED=0`):
     - `ee-paper.exe` (Windows `amd64`)
     - `ee-paper-linux-amd64` (GCP `e2-micro` / AWS `t3.micro`)
     - `ee-paper-linux-arm64` (Oracle Always-Free Ampere / AWS `t4g.micro`)

4. **Restart Local Dev/Demo Server (When Needed)**:
   - Run `.\ee-paper.exe` from `c:\table\ee-paper` (`http://localhost:8080`) and probe `/api/v1/health` to confirm `alloc_mb` is healthy (`<50 MB` idle).
