# GitHub Actions Workflows

This directory contains CI/CD workflows for Traffic Guard.

## Workflows

### 1. PR Validation (`ci-pr.yml`)

**Trigger:** Pull requests targeting `main` branch

**Purpose:** Validates that PRs meet quality standards before merging.

**Jobs:**
- **Test & Coverage**: Runs all tests with coverage reporting
  - ❌ **FAILS if coverage < 80%**
  - Uploads coverage reports as artifacts (30-day retention)
- **Build**: Builds binaries for both platforms (linux-amd64, linux-arm64)
  - Uses matrix strategy for parallel builds
  - Verifies binaries are created successfully
- **Lint**: Runs golangci-lint with configured linters
- **Status Check**: Ensures all jobs passed (required for merge)

**Coverage Requirement:**
```bash
# Coverage must be ≥ 80% for PR to pass
COVERAGE=$(go tool cover -func=coverage.out | grep total | awk '{print $3}')
if (( $(echo "$COVERAGE < 80" | bc -l) )); then
  exit 1  # Fail the build
fi
```

**Artifacts:**
- `coverage-reports/` - Coverage output files (coverage.out, coverage.txt)

---

### 2. Dev Branch CI (`ci-dev.yml`)

**Trigger:** Pushes and PRs to `dev` branch

**Purpose:** Continuous integration for development work with artifact uploads.

**Jobs:**
- **Test & Coverage**: Runs tests with HTML coverage reports
  - Displays coverage summary in GitHub Step Summary
  - Uploads coverage reports as artifacts (30-day retention)
- **Build**: Builds all platform/variant combinations
  - Matrix: `[linux-amd64, linux-arm64] × [debug, release]` = 4 builds
  - Uploads each binary as separate artifact (7-day retention)
- **Lint**: Runs golangci-lint

**Artifacts:**
- `coverage-reports/` - Coverage files including HTML report (30 days)
- `traffic-guard-{platform}-{variant}` - Binary artifacts (7 days)
  - Example: `traffic-guard-linux-amd64-debug`

**Notes:**
- No coverage threshold enforcement (informational only)
- All build variants are tested
- Artifacts available for testing without building locally

---

### 3. Release (`release.yml`)

**Trigger:** Pushes to `main` branch (excludes documentation changes)

**Purpose:** Automated versioning, building, and GitHub Release creation.

**Version Format:** `v[major].[minor].[rev]-YYYYMM.seq`

**Examples:**
- `v1.0.0-202601.1` - First release in January 2026
- `v1.0.0-202601.2` - Second release in January 2026
- `v1.0.0-202602.1` - First release in February 2026

**Version Logic:**
- Same month: increment sequence number
- New month: reset sequence to 1
- `major.minor.rev` preserved unless manually changed

**Jobs:**

#### Job 1: Prepare Version
- Fetches all git tags with `fetch-depth: 0`
- Finds latest tag matching `v*.*.*-*.*` pattern
- Calculates next version based on current year-month
- Checks if version tag already exists (skip if duplicate)

#### Job 2: Build and Release
- Runs all tests (must pass)
- Builds release binaries for both platforms:
  - `linux-amd64` (static, stripped)
  - `linux-arm64` (static, stripped)
- Creates tar.gz archives:
  - `traffic-guard-{version}-linux-amd64.tar.gz`
  - `traffic-guard-{version}-linux-arm64.tar.gz`
- Generates `SHA256SUMS` checksum file
- Creates automated release notes from git commit history
- Creates GitHub Release with:
  - Tag: `{version}`
  - Name: `Traffic Guard {version}`
  - Archives and checksums as assets
  - Release notes with download/verification instructions

**Artifacts:**
- `release-artifacts-{version}` - All release files (90-day retention)

**Skipped Paths:**
- `**.md` - Markdown documentation
- `docs/**` - Documentation directory
- `.github/**` - Workflow changes (except release.yml itself)

**Permissions:**
```yaml
permissions:
  contents: write  # Required for creating releases and tags
```

---

## Local Testing

### Install Act
```bash
# macOS
brew install act

# Linux
curl https://raw.githubusercontent.com/nektos/act/master/install.sh | sudo bash
```

### Test Workflows Locally
```bash
# List all jobs
act -l

# Test PR workflow
act pull_request -W .github/workflows/ci-pr.yml

# Test dev CI workflow
act push -W .github/workflows/ci-dev.yml

# Test release workflow (dry-run)
act push -W .github/workflows/release.yml --dry-run
```

---

## Manual Release Process

If you need to manually trigger a release or override version:

1. **Create and push a tag:**
   ```bash
   git tag v1.0.0-202601.1
   git push origin v1.0.0-202601.1
   ```

2. **Trigger workflow manually:**
   - GitHub UI → Actions → Release → Run workflow

3. **Override version in Makefile:**
   ```bash
   make VERSION=v1.2.3-202601.5 linux-amd64-release
   ```

---

## Coverage Reports

### Viewing Coverage Locally
```bash
# Run tests with coverage
go test -coverprofile=coverage.out -covermode=atomic ./...

# View in terminal
go tool cover -func=coverage.out

# View in browser (HTML)
go tool cover -html=coverage.out -o coverage.html
open coverage.html
```

### Improving Coverage
Add tests to these packages to meet 80% threshold:
- `cmd/` - CLI command tests
- `internal/daemon/` - Daemon logic tests
- `internal/storage/` - Storage layer tests
- `internal/monitor/` - Network monitoring tests
- `internal/web/` - Web server tests (use `httptest`)

---

## Troubleshooting

### Coverage Below 80%
```
❌ Coverage 65.4% is below 80% threshold
```
**Solution:** Add unit tests to increase coverage. See "Improving Coverage" above.

### Binary Not Found After Build
```
❌ Binary not found at build/linux-amd64/debug/traffic-guard
```
**Solution:** Check Makefile targets match workflow expectations. Verify `make {platform}` succeeds locally.

### Version Tag Already Exists
```
⚠️  Tag v1.0.0-202601.1 already exists
```
**Solution:** This is normal - workflow skips duplicate releases. If intentional, delete old tag first:
```bash
git tag -d v1.0.0-202601.1
git push origin :refs/tags/v1.0.0-202601.1
```

### Release Workflow Not Triggering
Check excluded paths:
- Commits only changing `.md` files won't trigger releases
- Documentation-only changes are intentionally skipped

**Force trigger:**
```bash
git commit --allow-empty -m "chore: trigger release"
git push origin main
```

---

## Artifacts Retention

| Workflow | Artifact | Retention |
|----------|----------|-----------|
| PR Validation | Coverage reports | 30 days |
| Dev CI | Coverage reports | 30 days |
| Dev CI | Binaries (all variants) | 7 days |
| Release | Release artifacts | 90 days |

**Note:** GitHub Releases themselves persist indefinitely, only workflow artifacts have retention limits.

---

## Branch Protection Rules

Recommended settings for `main` branch:
- ✅ Require pull request reviews (1 approver)
- ✅ Require status checks to pass:
  - Test & Coverage
  - Build - linux-amd64
  - Build - linux-arm64
  - Lint
  - All Checks Passed
- ✅ Require branches to be up to date
- ✅ Do not allow force pushes
- ✅ Do not allow deletions

## Coverage Requirements

- **Minimum**: 80%
- **Measured**: Line coverage with `go test -coverprofile`
- **Enforcement**: PR workflow fails if below threshold
- **Reports**: 
  - Text summary (coverage.txt)
  - HTML report (coverage.html - dev workflow only)
  - Raw data (coverage.out)

## Caching

All workflows use Go module caching for faster builds:
```yaml
uses: actions/setup-go@v5
with:
  go-version: '1.21'
  cache: true
```
