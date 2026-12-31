package upkeep

import (
	"context"
	"errors"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/lucideproxy/opendesk/host/internal/config"
	"github.com/lucideproxy/opendesk/host/internal/tray"
)

const (
	installed    = "1.2.3"
	next         = "1.3.0"
	downloadTime = 10 * time.Second
)

type rig struct {
	*Keeper
	folder    config.Folder
	downloads string
	stop      context.CancelFunc

	lock        sync.Mutex
	latest      string
	checkErr    error
	downloadErr error
	installErr  error

	confirmInstall bool
	inUse          atomic.Bool
	checks, tries  int
	installs       []string
	quits          int
	shown          tray.Update
	problem        error
}

func inBubble(t *testing.T, run func(t *testing.T, r *rig)) {
	t.Helper()
	synctest.Test(t, func(t *testing.T) {
		run(t, &rig{folder: config.Folder(t.TempDir()), downloads: t.TempDir(), latest: next})
	})
}

func (r *rig) launch(t *testing.T) {
	t.Helper()
	ctx, stop := context.WithCancel(t.Context())
	r.stop = stop
	r.Keeper = New(Config{
		ConfirmInstall: r.confirmInstall, Version: installed, Folder: r.folder, Log: slog.New(slog.DiscardHandler),
		Check: r.check, Install: r.install, InUse: r.inUse.Load,
		Show: func(update tray.Update, problem error) {
			r.change(func() { r.shown, r.problem = update, problem })
		},
		Quit: func() {
			r.change(func() { r.quits++ })
			stop()
		},
	})
	go r.Run(ctx)
	synctest.Wait()
}

func (r *rig) change(apply func()) {
	r.lock.Lock()
	defer r.lock.Unlock()
	apply()
}

func (r *rig) check(ctx context.Context, current string) (Release, error) {
	r.lock.Lock()
	defer r.lock.Unlock()
	r.checks++
	if r.checkErr != nil || current != installed || r.latest == "" {
		return Release{}, r.checkErr
	}
	return Release{Version: r.latest, Download: r.download}, ctx.Err()
}

func (r *rig) download(ctx context.Context) (string, error) {
	var refused error
	r.change(func() {
		r.tries++
		refused = r.downloadErr
	})
	if refused != nil {
		return "", refused
	}
	folder, err := os.MkdirTemp(r.downloads, "")
	if err != nil {
		return "", err
	}
	path := filepath.Join(folder, "installer")
	select {
	case <-ctx.Done():
	case <-time.After(downloadTime):
	}
	return path, os.WriteFile(path, nil, 0o600)
}

func (r *rig) install(_ context.Context, path string) error {
	r.lock.Lock()
	defer r.lock.Unlock()
	if _, err := os.Stat(path); err != nil {
		return err
	}
	r.installs = append(r.installs, path)
	return r.installErr
}

func (r *rig) wait(duration time.Duration) {
	time.Sleep(duration)
	synctest.Wait()
}

func (r *rig) use(connected bool) {
	r.inUse.Store(connected)
	r.UseChanged()
	synctest.Wait()
}

func (r *rig) choose(choice func()) {
	choice()
	synctest.Wait()
}

func (r *rig) expect(t *testing.T, stage tray.UpdateStage, problem string) {
	t.Helper()
	r.lock.Lock()
	defer r.lock.Unlock()
	text := ""
	if r.problem != nil {
		text = r.problem.Error()
	}
	if r.shown.Stage != stage || (problem == "") != (text == "") || !strings.Contains(text, problem) {
		t.Fatalf("shows %+v and problem %q", r.shown, text)
	}
}

func (r *rig) expectCounts(t *testing.T, checks, downloads, installs int) {
	t.Helper()
	r.lock.Lock()
	defer r.lock.Unlock()
	if r.checks != checks || r.tries != downloads || len(r.installs) != installs {
		t.Fatalf("%d checks, %d downloads and %d installations", r.checks, r.tries, len(r.installs))
	}
}

func (r *rig) expectAutomatic(t *testing.T, want bool) {
	t.Helper()
	r.lock.Lock()
	defer r.lock.Unlock()
	if !r.shown.Offered || r.shown.Automatic != want {
		t.Fatalf("shows %+v", r.shown)
	}
}

func (r *rig) expectQuits(t *testing.T, want int) {
	t.Helper()
	r.lock.Lock()
	defer r.lock.Unlock()
	if r.quits != want {
		t.Fatalf("quit %d times", r.quits)
	}
}

func (r *rig) expectNoLeftovers(t *testing.T) {
	t.Helper()
	entries, err := os.ReadDir(r.downloads)
	if err != nil || len(entries) != 0 {
		t.Fatalf("%d downloads are left, %v", len(entries), err)
	}
}

func TestNothingIsCheckedUntilAsked(t *testing.T) {
	inBubble(t, func(t *testing.T, r *rig) {
		r.launch(t)
		r.wait(10 * checkInterval)
		r.expectCounts(t, 0, 0, 0)
		r.expect(t, tray.UpdateUnknown, "")
		r.expectAutomatic(t, false)
		if _, err := os.Stat(r.recordPath()); !errors.Is(err, fs.ErrNotExist) {
			t.Fatalf("saved a setting nobody chose: %v", err)
		}
	})
}

func TestAManualCheckOnlyFindsTheUpdate(t *testing.T) {
	inBubble(t, func(t *testing.T, r *rig) {
		r.launch(t)
		r.choose(r.Check)
		r.expect(t, tray.UpdateAvailable, "")
		r.wait(10 * checkInterval)
		r.expectCounts(t, 1, 0, 0)

		r.choose(r.Install)
		r.expect(t, tray.UpdateDownloading, "")
		r.wait(downloadTime)
		r.expect(t, tray.UpdateInstalling, "")
		r.expectCounts(t, 1, 1, 1)
		r.expectQuits(t, 1)
		if _, err := os.Stat(r.installs[0]); err != nil {
			t.Fatalf("the installer lost its files: %v", err)
		}
	})
}

func TestAManualCheckLeavesInstallingToTheNextAutomaticOne(t *testing.T) {
	inBubble(t, func(t *testing.T, r *rig) {
		r.latest = ""
		r.launch(t)
		r.choose(func() { r.SetAutomatic(true) })
		r.expect(t, tray.UpdateCurrent, "")
		r.change(func() { r.latest = next })
		r.choose(r.Check)
		r.wait(checkInterval / 2)
		r.expect(t, tray.UpdateAvailable, "")
		r.expectCounts(t, 2, 0, 0)
		r.wait(checkInterval / 2)
		r.expect(t, tray.UpdateWaiting, "")
		r.wait(quietPeriod + downloadTime)
		r.expectCounts(t, 3, 1, 1)
	})
}

func TestAutomaticUpdatesAreRememberedAndCheckedAtLaunch(t *testing.T) {
	inBubble(t, func(t *testing.T, r *rig) {
		r.latest = ""
		r.launch(t)
		r.choose(func() { r.SetAutomatic(true) })
		r.expectCounts(t, 1, 0, 0)
		r.stop()

		r.launch(t)
		r.expectCounts(t, 2, 0, 0)
		r.expectAutomatic(t, true)
		r.wait(2 * checkInterval)
		r.expectCounts(t, 4, 0, 0)

		r.choose(func() { r.SetAutomatic(false) })
		r.wait(10 * checkInterval)
		r.expectCounts(t, 4, 0, 0)
		r.stop()
		r.launch(t)
		r.expectCounts(t, 4, 0, 0)
	})
}

func TestAnAutomaticUpdateWaitsUntilNobodyIsConnected(t *testing.T) {
	inBubble(t, func(t *testing.T, r *rig) {
		r.inUse.Store(true)
		r.launch(t)
		r.choose(func() { r.SetAutomatic(true) })
		r.wait(3 * checkInterval)
		r.expect(t, tray.UpdateWaiting, "")
		r.choose(r.Install)
		r.expectCounts(t, 4, 0, 0)

		r.use(false)
		r.wait(quietPeriod / 2)
		r.use(true)
		r.wait(quietPeriod)
		r.use(false)
		r.wait(quietPeriod - time.Second)
		r.expectCounts(t, 4, 0, 0)
		r.wait(time.Second + downloadTime)
		r.expectCounts(t, 4, 1, 1)
		r.expectQuits(t, 1)
	})
}

func TestSomeoneConnectingInterruptsTheDownload(t *testing.T) {
	inBubble(t, func(t *testing.T, r *rig) {
		r.launch(t)
		r.choose(func() { r.SetAutomatic(true) })
		r.wait(quietPeriod)
		r.expect(t, tray.UpdateDownloading, "")
		r.use(true)
		r.expect(t, tray.UpdateWaiting, "")
		r.expectNoLeftovers(t)
		r.wait(time.Hour)
		r.expectCounts(t, 1, 1, 0)
		r.use(false)
		r.wait(quietPeriod + downloadTime)
		r.expectCounts(t, 1, 2, 1)
	})
}

func TestAnInterruptedManualInstallationIsNotResumed(t *testing.T) {
	inBubble(t, func(t *testing.T, r *rig) {
		r.launch(t)
		r.choose(r.Check)
		r.choose(r.Install)
		r.use(true)
		r.expect(t, tray.UpdateAvailable, ErrInUse.Error())
		r.expectNoLeftovers(t)
		r.use(false)
		r.wait(10 * checkInterval)
		r.expectCounts(t, 1, 1, 0)
		r.choose(r.Install)
		r.wait(downloadTime)
		r.expectCounts(t, 1, 2, 1)
	})
}

func TestSomeoneConnectingAtTheLastMomentPutsTheUpdateOff(t *testing.T) {
	inBubble(t, func(t *testing.T, r *rig) {
		r.installErr = ErrInUse
		r.launch(t)
		r.choose(func() { r.SetAutomatic(true) })
		r.wait(quietPeriod + downloadTime)
		r.expect(t, tray.UpdateWaiting, "")
		r.expectNoLeftovers(t)
		r.change(func() { r.installErr = nil })
		r.wait(quietPeriod + downloadTime)
		r.expectCounts(t, 1, 2, 2)
		r.expectQuits(t, 1)
	})
}

func TestTurningAutomaticUpdatesOffStopsTheDownload(t *testing.T) {
	inBubble(t, func(t *testing.T, r *rig) {
		r.launch(t)
		r.choose(func() { r.SetAutomatic(true) })
		r.wait(quietPeriod)
		r.expect(t, tray.UpdateDownloading, "")
		r.choose(func() { r.SetAutomatic(false) })
		r.expect(t, tray.UpdateAvailable, "")
		r.expectNoLeftovers(t)
		r.wait(10 * checkInterval)
		r.expectCounts(t, 1, 1, 0)
	})
}

func TestAChosenInstallationSurvivesTurningAutomaticUpdatesOff(t *testing.T) {
	inBubble(t, func(t *testing.T, r *rig) {
		r.launch(t)
		r.choose(func() { r.SetAutomatic(true) })
		r.choose(r.Install)
		r.choose(func() { r.SetAutomatic(false) })
		r.wait(downloadTime)
		r.expectCounts(t, 1, 1, 1)
	})
}

func TestQuittingRemovesAnUnfinishedDownload(t *testing.T) {
	inBubble(t, func(t *testing.T, r *rig) {
		r.launch(t)
		r.choose(r.Check)
		r.choose(r.Install)
		r.stop()
		synctest.Wait()
		r.expectNoLeftovers(t)
		r.expectCounts(t, 1, 1, 0)
	})
}

func TestAFailedCheckIsRetriedSooner(t *testing.T) {
	inBubble(t, func(t *testing.T, r *rig) {
		r.checkErr = errors.New("no network")
		r.launch(t)
		r.choose(func() { r.SetAutomatic(true) })
		r.expect(t, tray.UpdateUnknown, "no network")
		r.change(func() { r.checkErr, r.latest = nil, "" })
		r.wait(retryInterval)
		r.expect(t, tray.UpdateCurrent, "")
		r.wait(checkInterval - time.Second)
		r.expectCounts(t, 2, 0, 0)
	})
}

func TestAFailedManualCheckIsNotRepeated(t *testing.T) {
	inBubble(t, func(t *testing.T, r *rig) {
		r.checkErr = errors.New("no network")
		r.launch(t)
		r.choose(r.Check)
		r.expect(t, tray.UpdateUnknown, "no network")
		r.wait(10 * checkInterval)
		r.expectCounts(t, 1, 0, 0)
	})
}

func TestAFailedDownloadIsTriedAgainWithTheNextCheck(t *testing.T) {
	inBubble(t, func(t *testing.T, r *rig) {
		r.downloadErr = errors.New("damaged")
		r.launch(t)
		r.choose(func() { r.SetAutomatic(true) })
		r.wait(quietPeriod)
		r.expect(t, tray.UpdateUnknown, "damaged")
		r.change(func() { r.downloadErr = nil })
		r.wait(checkInterval + downloadTime)
		r.expectCounts(t, 2, 2, 1)
	})
}

func TestARefusedInstallationIsOnlyRepeatedByHand(t *testing.T) {
	inBubble(t, func(t *testing.T, r *rig) {
		r.installErr = errors.New("move OpenDesk to Applications")
		r.launch(t)
		r.choose(func() { r.SetAutomatic(true) })
		r.wait(quietPeriod + downloadTime)
		r.expect(t, tray.UpdateUnknown, "move OpenDesk to Applications")
		r.expectNoLeftovers(t)
		r.wait(3 * checkInterval)
		r.expect(t, tray.UpdateAvailable, "automatically")
		r.expectCounts(t, 4, 1, 1)
		r.expectQuits(t, 0)
		r.change(func() { r.installErr = nil })
		r.choose(r.Install)
		r.wait(downloadTime)
		r.expectCounts(t, 4, 2, 2)
	})
}

func TestAnUpdateThatDidNotTakeDoesNotRestartTheAppForever(t *testing.T) {
	inBubble(t, func(t *testing.T, r *rig) {
		r.launch(t)
		r.choose(func() { r.SetAutomatic(true) })
		r.wait(quietPeriod + downloadTime)
		r.expectCounts(t, 1, 1, 1)

		r.launch(t)
		r.wait(3 * checkInterval)
		r.expect(t, tray.UpdateAvailable, "automatically")
		r.expectCounts(t, 5, 1, 1)
		r.change(func() { r.latest = "1.3.1" })
		r.wait(checkInterval + quietPeriod)
		r.expect(t, tray.UpdateDownloading, "")
	})
}

func TestADamagedSettingLeavesUpdatesOff(t *testing.T) {
	inBubble(t, func(t *testing.T, r *rig) {
		path := filepath.Join(string(r.folder), "updates.json")
		if err := os.WriteFile(path, []byte(`{"automatic":true`), 0o600); err != nil {
			t.Fatal(err)
		}
		r.launch(t)
		r.wait(checkInterval)
		r.expect(t, tray.UpdateUnknown, "can't be read")
		r.expectCounts(t, 0, 0, 0)
		r.choose(func() { r.SetAutomatic(false) })
		r.expect(t, tray.UpdateUnknown, "")
	})
}

func TestAnUnsavedSettingIsAProblemUntilItIsSaved(t *testing.T) {
	inBubble(t, func(t *testing.T, r *rig) {
		r.latest = ""
		r.launch(t)
		if err := os.Mkdir(r.recordPath(), 0o700); err != nil {
			t.Fatal(err)
		}
		r.choose(func() { r.SetAutomatic(true) })
		r.expect(t, tray.UpdateCurrent, "isn't saved")
		if err := os.Remove(r.recordPath()); err != nil {
			t.Fatal(err)
		}
		r.choose(func() { r.SetAutomatic(false) })
		r.expect(t, tray.UpdateCurrent, "")
	})
}

func TestAutomaticInstallRequiresAPersistedAttempt(t *testing.T) {
	inBubble(t, func(t *testing.T, r *rig) {
		r.launch(t)
		r.choose(func() { r.SetAutomatic(true) })
		r.wait(quietPeriod)
		r.expect(t, tray.UpdateDownloading, "")
		if err := os.Remove(r.recordPath()); err != nil {
			t.Fatal(err)
		}
		if err := os.Mkdir(r.recordPath(), 0o700); err != nil {
			t.Fatal(err)
		}
		r.wait(downloadTime)
		r.expect(t, tray.UpdateAvailable, "isn't saved")
		r.expectCounts(t, 1, 1, 0)
		r.expectQuits(t, 0)
		r.expectNoLeftovers(t)
		if err := os.Remove(r.recordPath()); err != nil {
			t.Fatal(err)
		}
		r.choose(r.Install)
		r.wait(downloadTime)
		r.expectCounts(t, 1, 2, 1)
		r.expectQuits(t, 1)
	})
}

func TestPreviewChecksAutomaticallyButRequiresConfirmation(t *testing.T) {
	inBubble(t, func(t *testing.T, r *rig) {
		r.confirmInstall = true
		r.launch(t)
		r.choose(func() { r.SetAutomatic(true) })
		r.wait(checkInterval + quietPeriod + downloadTime)
		r.expectCounts(t, 2, 0, 0)
		r.expect(t, tray.UpdateAvailable, "")
		if !r.shown.ConfirmInstall {
			t.Fatal("missing install warning")
		}
		r.choose(r.Install)
		r.wait(downloadTime)
		r.expectCounts(t, 2, 1, 1)
		r.expectQuits(t, 1)
	})
}
