package panel

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/mhsanaei/3x-ui/v3/internal/config"
	"github.com/mhsanaei/3x-ui/v3/internal/logger"
	"github.com/mhsanaei/3x-ui/v3/internal/util/version"
	"github.com/mhsanaei/3x-ui/v3/internal/web/global"
	"github.com/mhsanaei/3x-ui/v3/internal/web/service"
)

// PanelService provides business logic for panel management operations.
// It handles panel restart, updates, and system-level panel controls.
type PanelService struct{}

// PanelUpdateInfo contains the current and latest available panel versions.
// LucX-UI exposes only the stable channel in the panel UI; ReleaseNotes is the
// GitHub release body shown when an update is offered.
type PanelUpdateInfo struct {
	Channel         string `json:"channel"`
	CurrentVersion  string `json:"currentVersion"`
	LatestVersion   string `json:"latestVersion"`
	CurrentCommit   string `json:"currentCommit,omitempty"`
	LatestCommit    string `json:"latestCommit,omitempty"`
	UpdateAvailable bool   `json:"updateAvailable"`
	ReleaseNotes    string `json:"releaseNotes,omitempty"`
	DockerImage     bool   `json:"dockerImage"`
}

// PanelReleaseNote is one GitHub release in the skipped-version feed.
type PanelReleaseNote struct {
	Tag         string `json:"tag" example:"v3.6.0-lucx.145"`
	PublishedAt string `json:"publishedAt,omitempty" example:"2026-08-20T10:00:00Z"`
	Body        string `json:"body,omitempty" example:"- fix: changelog"`
}

// PanelReleaseNotes is one page of skipped releases newer than the running panel.
type PanelReleaseNotes struct {
	Items   []PanelReleaseNote `json:"items"`
	HasMore bool               `json:"hasMore" example:"true"`
	Page    int                `json:"page" example:"1"`
}

const (
	panelUpdaterURL      = "https://raw.githubusercontent.com/AlexeyLCP/lucx-ui/main/update.sh"
	maxPanelUpdaterBytes = 2 << 20
	maxPanelReleaseBytes = 2 << 20
	// devReleaseTag is the fixed-tag rolling pre-release the CI force-moves to the
	// newest main commit; the dev update channel installs from it.
	devReleaseTag = "dev-latest"

	updateStatePending = "pending"
	updateStateSuccess = "success"
	updateStateFailed  = "failed"

	releaseNotesPerPage  = 10
	releaseNotesCacheTTL = 10 * time.Minute
)

// PanelUpdateStatus reports the outcome of the most recently launched panel
// self-update. RunID lets the caller confirm this status belongs to the
// update it started rather than a stale result left over from an earlier
// run; State is one of "pending", "success", or "failed". RunID is a decimal
// string, not a JSON number: it's a formatted UnixNano timestamp, and
// JavaScript's number type can't represent that precisely (it exceeds
// Number.MAX_SAFE_INTEGER), which would let two different runs round to the
// same value on the wire and defeat the whole point of this field.
type PanelUpdateStatus struct {
	RunID      string `json:"runId" example:"1735689600123456789"`
	State      string `json:"state" example:"success"`
	ExitCode   int    `json:"exitCode" example:"0"`
	FinishedAt int64  `json:"finishedAt" example:"1735689612"`
}

// isDockerImage reports whether the panel explicitly runs from the official Docker image.
func isDockerImage() bool {
	return os.Getenv("XUI_IN_DOCKER") == "true"
}

var (
	githubReleaseBaseURL   = "https://api.github.com/repos/AlexeyLCP/lucx-ui/releases"
	downloadPanelUpdaterFn = downloadPanelUpdater
)

// errDockerImageUpdate refuses an in-place update of files the image owns; masters show it for a Docker node.
var errDockerImageUpdate = errors.New("this panel runs from a Docker image and cannot update itself: update the image and recreate the container on the host, with 'docker compose pull && docker compose up -d', or 'git pull && docker compose up -d --build' if you build it from the repository")

var releaseCommitRegex = regexp.MustCompile(`(?i)commit=([0-9a-f]{7,40})`)

// updateMu guards updateRunning/updateStarted/updateRunID/updatePID, which
// stop a second self-update from launching while one is still in flight (two
// concurrent update.sh runs would race each other extracting the release
// tarball and swapping the service unit). A slot is released as soon as the
// in-flight run's own status file reports success or failure -- checked
// against updateRunID so a stale file from an even earlier run can't be
// mistaken for this one finishing -- so a fast failure doesn't lock out a
// retry.
//
// For a run that never reaches a terminal state at all, staleness is judged
// primarily by whether the process we actually launched is still alive
// (updatePID, via processAlive), not by wall-clock time alone: update.sh
// runs install_base() (a package-manager update+install) before anything
// else, plus several downloads, which can legitimately run past a short
// fixed timeout on a slow or throttled host without anything being wrong.
// updateStaleAfter/updatePID together are only a fallback for the systemd-run
// launch path, where the process we can observe (systemd-run itself) has
// already exited by the time startUpdate returns and the actual update.sh
// unit's PID is never recorded -- for that path this is still a pure
// wall-clock heuristic. updateHardCeiling is an absolute backstop so a
// genuinely wedged run (alive but hung forever) can never lock out retries
// permanently, even on the PID-tracked path.
var (
	updateMu      sync.Mutex
	updateRunning bool
	updateStarted time.Time
	updateRunID   int64
	updatePID     int

	notesCacheMu   sync.Mutex
	notesCacheVer  string
	notesCacheAt   time.Time
	notesCachePage = map[int]PanelReleaseNotes{}
)

const (
	updateStaleAfter  = 20 * time.Minute
	updateHardCeiling = 2 * time.Hour
)

func (s *PanelService) RestartPanel(delay time.Duration) error {
	go func() {
		time.Sleep(delay)
		if global.TriggerRestart() {
			return
		}
		if runtime.GOOS == "windows" {
			logger.Error("panel restart: no restart hook registered (SIGHUP unsupported on Windows)")
			return
		}
		p, err := os.FindProcess(syscall.Getpid())
		if err != nil {
			logger.Error("panel restart: FindProcess failed:", err)
			return
		}
		if err := p.Signal(syscall.SIGHUP); err != nil {
			logger.Error("failed to send SIGHUP signal:", err)
		}
	}()
	return nil
}

// GetUpdateInfo checks GitHub for the latest LucX-UI release on the active
// update channel. LUCX-HOOK: stable releases also carry ReleaseNotes (GitHub
// release body) for the update dialog.
func (s *PanelService) GetUpdateInfo() (*PanelUpdateInfo, error) {
	if devChannelActive() {
		return getDevUpdateInfo(context.Background())
	}
	release, err := fetchPanelRelease(context.Background(), "")
	if err != nil {
		return nil, err
	}
	latest := release.TagName
	if latest == "" {
		return nil, fmt.Errorf("latest panel release tag is empty")
	}
	current := config.GetBaseVersion()
	available := isNewerVersion(latest, current)
	notes := clampReleaseNotes(release.Body)
	if available && notes == "" {
		notes = clampReleaseNotes(fetchCompareNotes(current, latest))
	}
	return &PanelUpdateInfo{
		Channel:         "stable",
		CurrentVersion:  current,
		LatestVersion:   latest,
		UpdateAvailable: available,
		ReleaseNotes:    notes,
		DockerImage:     isDockerImage(),
	}, nil
}

// GetUpdateInfoForChannel returns fresh release metadata for an explicit stable or dev channel.
func (s *PanelService) GetUpdateInfoForChannel(channel version.PanelChannel) (*PanelUpdateInfo, error) {
	switch channel {
	case version.ChannelStable:
		return getStableUpdateInfo(context.Background())
	case version.ChannelDev:
		return getDevUpdateInfo(context.Background())
	default:
		return nil, fmt.Errorf("unsupported update channel %q", channel)
	}
}

// LatestPublishedVersion resolves fresh release metadata for a channel within ctx.
func (s *PanelService) LatestPublishedVersion(ctx context.Context, channel version.PanelChannel) (string, error) {
	switch channel {
	case version.ChannelStable:
		return latestStableVersion(ctx)
	case version.ChannelDev:
		commit, err := latestDevCommit(ctx)
		if err != nil {
			return "", err
		}
		return "dev+" + shortCommit(commit), nil
	default:
		return "", fmt.Errorf("unsupported update channel %q", channel)
	}
}

func getStableUpdateInfo(ctx context.Context) (*PanelUpdateInfo, error) {
	latest, err := latestStableVersion(ctx)
	if err != nil {
		return nil, err
	}
	current := config.GetBaseVersion()
	return &PanelUpdateInfo{
		Channel:         "stable",
		CurrentVersion:  current,
		LatestVersion:   latest,
		UpdateAvailable: isNewerVersion(latest, current),
		DockerImage:     isDockerImage(),
	}, nil
}

func clampReleaseNotes(body string) string {
	s := strings.TrimSpace(body)
	const max = 12 << 10
	if len(s) <= max {
		return s
	}
	return s[:max] + "\n…"
}

// devChannelActive reports whether self-update should track the rolling dev
// release. LucX-UI keeps it opt-in via the shared setting; StartUpdate still
// pins the stable channel.
func devChannelActive() bool {
	enabled, err := (&service.SettingService{}).GetDevChannelEnable()
	return err == nil && enabled
}

// getDevUpdateInfo compares the running commit against the commit recorded in the
// rolling dev release.
func getDevUpdateInfo(ctx context.Context) (*PanelUpdateInfo, error) {
	latestCommit, err := latestDevCommit(ctx)
	if err != nil {
		return nil, err
	}
	currentCommit := config.GetBuildCommit()
	return &PanelUpdateInfo{
		Channel:         "dev",
		CurrentVersion:  config.GetPanelVersion(),
		CurrentCommit:   shortCommit(currentCommit),
		LatestCommit:    shortCommit(latestCommit),
		LatestVersion:   "dev+" + shortCommit(latestCommit),
		UpdateAvailable: !commitsEqual(currentCommit, latestCommit),
		DockerImage:     isDockerImage(),
	}, nil
}

func latestStableVersion(ctx context.Context) (string, error) {
	latest, err := fetchLatestPanelVersion(ctx)
	if err != nil {
		return "", err
	}
	if ch, _ := version.ClassifyPanelVersion(latest); ch != version.ChannelStable {
		return "", fmt.Errorf("latest panel release tag %q is not a stable version", latest)
	}
	return latest, nil
}

func latestDevCommit(ctx context.Context) (string, error) {
	release, err := fetchPanelRelease(ctx, devReleaseTag)
	if err != nil {
		return "", err
	}
	commit := extractReleaseCommit(release)
	if commit == "" {
		return "", fmt.Errorf("dev release commit is unknown")
	}
	return commit, nil
}

func ensureVTag(version string) string {
	v := strings.TrimSpace(version)
	if v == "" {
		return ""
	}
	if strings.HasPrefix(v, "v") || strings.HasPrefix(v, "V") {
		return v
	}
	return "v" + v
}

// fetchCompareNotes builds a short changelog from GitHub compare when the
// release body is empty (historical LucX tags). Best-effort; empty on error.
func fetchCompareNotes(currentTag, latestTag string) string {
	cur := ensureVTag(currentTag)
	lat := ensureVTag(latestTag)
	if cur == "" || lat == "" || cur == lat {
		return ""
	}
	url := fmt.Sprintf("https://api.github.com/repos/AlexeyLCP/lucx-ui/compare/%s...%s", cur, lat)
	client := (&service.SettingService{}).NewProxiedHTTPClient(10 * time.Second)
	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, url, nil)
	if err != nil {
		return ""
	}
	resp, err := client.Do(req)
	if err != nil {
		return ""
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return ""
	}
	var payload struct {
		Commits []struct {
			Commit struct {
				Message string `json:"message"`
			} `json:"commit"`
			SHA string `json:"sha"`
		} `json:"commits"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		return ""
	}
	var b strings.Builder
	const maxCommits = 40
	n := len(payload.Commits)
	start := 0
	if n > maxCommits {
		start = n - maxCommits
	}
	for _, c := range payload.Commits[start:] {
		msg := strings.TrimSpace(c.Commit.Message)
		if msg == "" {
			continue
		}
		if i := strings.IndexByte(msg, '\n'); i >= 0 {
			msg = strings.TrimSpace(msg[:i])
		}
		short := c.SHA
		if len(short) > 7 {
			short = short[:7]
		}
		fmt.Fprintf(&b, "- %s (%s)\n", msg, short)
	}
	return b.String()
}

type githubRelease struct {
	TagName     string `json:"tag_name"`
	Body        string `json:"body"`
	PublishedAt string `json:"published_at"`
	Prerelease  bool   `json:"prerelease"`
	Draft       bool   `json:"draft"`
}

// GetReleaseNotes returns one page of stable GitHub releases newer than the
// running panel (skipped versions). page is 1-based. Best-effort GitHub call;
// empty page on a cache miss that fails is an error for the caller to fall
// back to PanelUpdateInfo.ReleaseNotes.
func (s *PanelService) GetReleaseNotes(page int) (*PanelReleaseNotes, error) {
	if page < 1 {
		page = 1
	}
	current := config.GetBaseVersion()

	notesCacheMu.Lock()
	if notesCacheVer == current && time.Since(notesCacheAt) < releaseNotesCacheTTL {
		if hit, ok := notesCachePage[page]; ok {
			notesCacheMu.Unlock()
			cp := hit
			return &cp, nil
		}
	} else {
		notesCachePage = map[int]PanelReleaseNotes{}
		notesCacheVer = current
		notesCacheAt = time.Now()
	}
	notesCacheMu.Unlock()

	releases, err := fetchPanelReleasesPage(page, releaseNotesPerPage)
	if err != nil {
		return nil, err
	}
	items, hasMore := filterReleasePage(releases, current, releaseNotesPerPage)
	out := PanelReleaseNotes{Items: items, HasMore: hasMore, Page: page}

	notesCacheMu.Lock()
	if notesCacheVer == current {
		notesCachePage[page] = out
	}
	notesCacheMu.Unlock()
	return &out, nil
}

func filterReleasePage(releases []githubRelease, current string, perPage int) (items []PanelReleaseNote, hasMore bool) {
	items = []PanelReleaseNote{}
	full := len(releases) == perPage
	crossed := false
	for _, r := range releases {
		if r.Draft || r.Prerelease {
			continue
		}
		if !isNewerVersion(r.TagName, current) {
			crossed = true
			break
		}
		items = append(items, PanelReleaseNote{
			Tag:         r.TagName,
			PublishedAt: r.PublishedAt,
			Body:        clampReleaseNotes(r.Body),
		})
	}
	hasMore = full && !crossed
	return items, hasMore
}

func fetchPanelReleasesPage(page, perPage int) ([]githubRelease, error) {
	url := fmt.Sprintf("https://api.github.com/repos/AlexeyLCP/lucx-ui/releases?per_page=%d&page=%d", perPage, page)
	client := (&service.SettingService{}).NewProxiedHTTPClient(10 * time.Second)
	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("GitHub API returned status %d: %s", resp.StatusCode, resp.Status)
	}
	var releases []githubRelease
	if err := json.NewDecoder(resp.Body).Decode(&releases); err != nil {
		return nil, err
	}
	return releases, nil
}

// StartUpdate starts the official updater against the latest stable release.
// Returns the run ID to pass to GetUpdateStatus so the caller can tell this
// run's result apart from a stale one.
func (s *PanelService) StartUpdate() (int64, error) {
	return s.startUpdate(devChannelActive())
}

// StartUpdateChannel runs the updater against an explicitly chosen channel,
// overriding the local dev-channel setting. Used by the master node updater so
// a node can be moved to the dev channel from the central panel.
func (s *PanelService) StartUpdateChannel(dev bool) (int64, error) {
	return s.startUpdate(dev)
}

// GetUpdateStatus reports the outcome of the most recently launched panel
// self-update, as recorded by update.sh's EXIT trap (see the script for why
// that covers every exit path, not just the happy one). This is a best-effort
// side channel: a missing or unreadable status file reads as "pending"
// rather than an error, since the update itself is what matters, not this
// status file.
func (s *PanelService) GetUpdateStatus() *PanelUpdateStatus {
	data, err := os.ReadFile(config.GetUpdateStatusFilePath())
	if err != nil {
		return &PanelUpdateStatus{State: updateStatePending}
	}
	var status PanelUpdateStatus
	if err := json.Unmarshal(data, &status); err != nil {
		return &PanelUpdateStatus{State: updateStatePending}
	}
	if status.State != updateStateSuccess && status.State != updateStateFailed {
		status.State = updateStatePending
	}
	return &status
}

func (s *PanelService) startUpdate(useDev bool) (int64, error) {
	if isDockerImage() {
		return 0, errDockerImageUpdate
	}
	runID := time.Now().UnixNano()
	if !acquireUpdateSlot(runID) {
		return 0, fmt.Errorf("a panel update is already in progress")
	}
	launched := false
	defer func() {
		if !launched {
			releaseUpdateSlot()
		}
	}()

	if runtime.GOOS != "linux" {
		return 0, fmt.Errorf("panel web update is supported only on Linux installations")
	}

	bash, err := exec.LookPath("bash")
	if err != nil {
		return 0, fmt.Errorf("bash is required to run the panel updater: %w", err)
	}

	egressProxy, err := (&service.SettingService{}).PanelEgressProxyURL()
	if err != nil {
		return 0, err
	}
	scriptPath, err := downloadPanelUpdaterFn()
	if err != nil {
		return 0, err
	}

	statusFile := config.GetUpdateStatusFilePath()

	mainFolder, serviceFolder := resolveUpdateFolders()
	updateTag := ""
	if useDev {
		updateTag = devReleaseTag
	}
	updateScript := fmt.Sprintf("set -e; trap 'rm -f %s' EXIT; %s %s", shellQuote(scriptPath), shellQuote(bash), shellQuote(scriptPath))
	runIDEnv := "XUI_UPDATE_RUN_ID=" + strconv.FormatInt(runID, 10)
	statusFileEnv := "XUI_UPDATE_STATUS_FILE=" + statusFile
	// update.sh sends its curl downloads through the panel egress bridge. With socks5h the
	// proxy resolves GitHub's hostnames, since this server's own DNS may be filtered.
	egressEnv := "XUI_UPDATE_PROXY=" + strings.Replace(egressProxy, "socks5://", "socks5h://", 1)
	proxyEnv := updateProxyEnvVars()

	if systemdRun, err := exec.LookPath("systemd-run"); err == nil {
		unitName := fmt.Sprintf("x-ui-web-update-%d", time.Now().Unix())
		args := []string{
			"--unit", unitName,
			"--setenv", "XUI_MAIN_FOLDER=" + mainFolder,
			"--setenv", "XUI_SERVICE=" + serviceFolder,
			"--setenv", "XUI_UPDATE_TAG=" + updateTag,
			"--setenv", runIDEnv,
			"--setenv", statusFileEnv,
			"--setenv", egressEnv,
		}
		for _, kv := range proxyEnv {
			args = append(args, "--setenv", kv)
		}
		args = append(args, bash, "-lc", updateScript)
		cmd := exec.CommandContext(context.Background(), systemdRun, args...)
		out, err := cmd.CombinedOutput()
		if err != nil {
			output := strings.TrimSpace(string(out))
			if !strings.Contains(output, "System has not been booted with systemd") &&
				!strings.Contains(output, "Failed to connect to bus") {
				_ = os.Remove(scriptPath)
				return 0, fmt.Errorf("failed to start panel update job: %w: %s", err, output)
			}
			logger.Warning("systemd-run is unavailable, falling back to detached update process:", output)
		} else {
			logger.Infof("started panel update job via systemd-run unit %s", unitName)
			launched = true
			return runID, nil
		}
	}

	cmd := exec.CommandContext(context.Background(), bash, "-lc", updateScript)
	cmd.Env = append(
		os.Environ(),
		"XUI_MAIN_FOLDER="+mainFolder,
		"XUI_SERVICE="+serviceFolder,
		"XUI_UPDATE_TAG="+updateTag,
		runIDEnv,
		statusFileEnv,
		egressEnv,
	)
	if _, err := startDetachedUpdate(cmd, runID); err != nil {
		_ = os.Remove(scriptPath)
		return 0, fmt.Errorf("failed to start panel update job: %w", err)
	}
	launched = true
	return runID, nil
}

// startDetachedUpdate starts cmd detached, records its PID, and reaps it via
// Wait so an exited updater cannot linger as a zombie looking alive to kill(0).
func startDetachedUpdate(cmd *exec.Cmd, runID int64) (int, error) {
	setDetachedProcess(cmd)
	if err := cmd.Start(); err != nil {
		return 0, err
	}
	pid := cmd.Process.Pid
	logger.Infof("started panel update job with pid %d", pid)
	recordUpdatePID(pid)
	go func() {
		_ = cmd.Wait()
		clearUpdatePID(runID, pid)
	}()
	return pid, nil
}

// updateProxyEnvVars forwards ambient proxy env vars to systemd-run's child,
// which (unlike the bash fallback) inherits nothing but --setenv.
func updateProxyEnvVars() []string {
	var out []string
	for _, key := range []string{"https_proxy", "HTTPS_PROXY", "all_proxy", "ALL_PROXY", "http_proxy", "HTTP_PROXY", "no_proxy", "NO_PROXY"} {
		if v := os.Getenv(key); v != "" {
			out = append(out, key+"="+v)
		}
	}
	return out
}

// acquireUpdateSlot claims the single in-flight-update slot for runID. It
// refuses while another run is genuinely still in flight, but grants the
// slot immediately once that run's own status file reports a terminal
// result (success or failure) -- a fast failure shouldn't force the next
// attempt to wait out updateStaleAfter for no reason. Past updateStaleAfter
// with no terminal status yet, it grants the slot anyway UNLESS the process
// we recorded (updatePID) is confirmed still alive, so a merely-slow run
// isn't mistaken for a crashed one; past updateHardCeiling it grants the
// slot unconditionally regardless of liveness, so a truly wedged run can
// never lock out retries forever.
func acquireUpdateSlot(runID int64) bool {
	updateMu.Lock()
	defer updateMu.Unlock()
	if updateRunning && !previousRunIsTerminal() {
		elapsed := time.Since(updateStarted)
		if elapsed < updateHardCeiling {
			stale := elapsed >= updateStaleAfter
			alive := updatePID > 0 && processAlive(updatePID)
			if !stale || alive {
				return false
			}
		}
	}
	updateRunning = true
	updateStarted = time.Now()
	updateRunID = runID
	updatePID = 0
	return true
}

// recordUpdatePID notes the PID of the detached update.sh process the
// current slot is tracking, so a later acquireUpdateSlot call can check
// whether it is actually still running instead of only how long ago it
// started. Only reachable for the detached-fallback launch path -- the
// systemd-run path never learns update.sh's own PID, since the process it
// directly observes (systemd-run) has already exited by the time it returns.
func recordUpdatePID(pid int) {
	updateMu.Lock()
	updatePID = pid
	updateMu.Unlock()
}

func clearUpdatePID(runID int64, pid int) {
	updateMu.Lock()
	if updateRunID == runID && updatePID == pid {
		updatePID = 0
	}
	updateMu.Unlock()
}

// previousRunIsTerminal reports whether the run currently recorded in
// updateRunID has reached success or failure per its status file. Must be
// called with updateMu held.
func previousRunIsTerminal() bool {
	status := (&PanelService{}).GetUpdateStatus()
	return status.RunID == strconv.FormatInt(updateRunID, 10) && status.State != updateStatePending
}

func releaseUpdateSlot() {
	updateMu.Lock()
	updateRunning = false
	updateMu.Unlock()
}

func downloadPanelUpdater() (string, error) {
	client := (&service.SettingService{}).NewProxiedHTTPClient(15 * time.Second)
	req, reqErr := http.NewRequestWithContext(context.Background(), http.MethodGet, panelUpdaterURL, nil)
	if reqErr != nil {
		return "", fmt.Errorf("download panel updater: %w", reqErr)
	}
	resp, err := client.Do(req)
	if err != nil {
		return "", fmt.Errorf("download panel updater: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("download panel updater: unexpected HTTP %d", resp.StatusCode)
	}

	file, err := os.CreateTemp("", "3x-ui-update-*.sh")
	if err != nil {
		return "", err
	}
	path := file.Name()
	ok := false
	defer func() {
		_ = file.Close()
		if !ok {
			_ = os.Remove(path)
		}
	}()

	n, err := io.Copy(file, io.LimitReader(resp.Body, maxPanelUpdaterBytes+1))
	if err != nil {
		return "", fmt.Errorf("write panel updater: %w", err)
	}
	if n == 0 {
		return "", fmt.Errorf("panel updater download is empty")
	}
	if n > maxPanelUpdaterBytes {
		return "", fmt.Errorf("panel updater exceeds %d bytes", maxPanelUpdaterBytes)
	}
	if err := file.Chmod(0o700); err != nil {
		return "", err
	}
	ok = true
	return path, nil
}

func fetchLatestPanelVersion(ctx context.Context) (string, error) {
	release, err := fetchPanelRelease(ctx, "")
	if err != nil {
		return "", err
	}
	if release.TagName == "" {
		return "", fmt.Errorf("latest panel release tag is empty")
	}
	return release.TagName, nil
}

// fetchPanelRelease fetches a release from GitHub. An empty tag resolves the
// latest stable release; a non-empty tag (e.g. dev-latest) resolves that tag.
func fetchPanelRelease(ctx context.Context, tag string) (*service.Release, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	url := githubReleaseBaseURL + "/latest"
	if tag != "" {
		url = githubReleaseBaseURL + "/tags/" + tag
	}
	client := (&service.SettingService{}).NewProxiedHTTPClient(10 * time.Second)
	req, reqErr := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if reqErr != nil {
		return nil, reqErr
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("GitHub API returned status %d: %s", resp.StatusCode, resp.Status)
	}

	var release service.Release
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxPanelReleaseBytes)).Decode(&release); err != nil {
		return nil, err
	}
	return &release, nil
}

// extractReleaseCommit reads the build commit recorded in the dev release: first
// the `commit=<sha>` marker the CI writes into the body, falling back to the
// tag's target commit.
func extractReleaseCommit(release *service.Release) string {
	if m := releaseCommitRegex.FindStringSubmatch(release.Body); m != nil {
		return strings.ToLower(m[1])
	}
	if isCommitSHA(release.TargetCommitish) {
		return strings.ToLower(release.TargetCommitish)
	}
	return ""
}

func isCommitSHA(s string) bool {
	return version.IsCommitSHA(s)
}

func shortCommit(sha string) string {
	sha = strings.TrimSpace(sha)
	if len(sha) > 8 {
		return sha[:8]
	}
	return sha
}

// commitsEqual compares a short (injected) commit against a full release commit
// by prefix, so an 8-char build stamp matches the 40-char release SHA.
func commitsEqual(a, b string) bool {
	return version.CommitsEqual(a, b)
}

func resolveUpdateFolders() (string, string) {
	mainFolder := os.Getenv("XUI_MAIN_FOLDER")
	if mainFolder == "" {
		if exePath, err := os.Executable(); err == nil {
			mainFolder = filepath.Dir(exePath)
		}
	}
	if mainFolder == "" {
		mainFolder = "/usr/local/x-ui"
	}

	serviceFolder := os.Getenv("XUI_SERVICE")
	if serviceFolder == "" {
		serviceFolder = "/etc/systemd/system"
	}
	return mainFolder, serviceFolder
}

func isNewerVersion(latest string, current string) bool {
	cmp, ok := version.Compare(latest, current)
	if !ok {
		return version.Normalize(latest) != version.Normalize(current)
	}
	if cmp > 0 {
		return true
	}
	// LUCX-HOOK: upstream bases are equal — decide on the LucX fork minor
	// (lucx.9 vs lucx.8). A plain upstream tag (no -lucx suffix) is treated as
	// older than any fork release (minor -1), so running a fork never shows
	// "update available" just because the upstream re-tagged the same base.
	if cmp == 0 {
		return lucxMinor(latest) > lucxMinor(current)
	}
	return false
}

// lucxMinor extracts the numeric minor after the "-lucx." suffix (e.g.
// "3.5.0-lucx.8" → 8). Returns -1 when the version has no LucX suffix, so a
// plain upstream "3.5.0" compares as older than any "-lucx.N".
//
// LUCX-HOOK: fork-version minor comparison.
func lucxMinor(version string) int {
	v := normalizeVersionTag(version)
	idx := strings.Index(v, "-lucx.")
	if idx < 0 {
		return -1
	}
	rest := v[idx+len("-lucx."):]
	n := 0
	for _, ch := range rest {
		if ch < '0' || ch > '9' {
			break
		}
		n = n*10 + int(ch-'0')
	}
	return n
}

func normalizeVersionTag(version string) string {
	return strings.TrimPrefix(strings.TrimSpace(version), "v")
}

func shellQuote(value string) string {
	return "'" + strings.ReplaceAll(value, "'", "'\\''") + "'"
}
