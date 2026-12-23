package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"os/exec"
	"strconv"
	"time"

	"tunnelcontrol/internal/updater"
)

// checkEvery is how often the app looks for a new release (also once shortly after start).
const checkEvery = 6 * time.Hour

// GetUpdateStatus returns the updater's state for the banner and the About box.
func (s *TunnelService) GetUpdateStatus() updater.Status {
	return s.upd.Status()
}

// CheckForUpdates looks for a newer release now.
func (s *TunnelService) CheckForUpdates() (updater.Status, error) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	return s.upd.Check(ctx)
}

// InstallUpdate downloads the newer release, checks its SHA-256, swaps it into place and restarts into it.
// Only ever called from a click (banner, tray or menu).
func (s *TunnelService) InstallUpdate() error {
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Minute) // the download alone may take 10
	defer cancel()
	if _, err := s.upd.Check(ctx); err != nil {
		return err
	}
	rel, err := s.upd.Prepare(ctx)
	if err != nil {
		s.mon.Note("alert", err.Error())
		return err
	}
	s.mon.Note("info", fmt.Sprintf("update: version %s downloaded and checked; restarting into it", rel.Version))
	if err := s.restartIntoNew(); err != nil {
		if undo := s.upd.Revert(rel.Version); undo != nil {
			err = fmt.Errorf("%v; putting the old version back also failed: %v", err, undo)
		}
		s.upd.Failed(err)
		s.mon.Note("alert", "update failed: "+err.Error())
		return err
	}
	return nil
}

// RollBack swaps back to the previous version kept as TunnelControl.old.exe and restarts into it.
func (s *TunnelService) RollBack() error {
	if err := s.upd.RollBack(); err != nil {
		return err
	}
	s.mon.Note("info", "rolling back to the previous version; restarting")
	if err := s.restartIntoNew(); err != nil {
		s.upd.RollBackFailed(err)
		s.mon.Note("alert", "roll back failed: "+err.Error())
		return err
	}
	return nil
}

// restartIntoNew starts the exe now at the app's path, which waits for this process to exit, then quits this one.
// If the new exe stops within three seconds (it cannot run at all) the caller puts the old one back. A new version
// that fails later, while starting its window, puts the old one back itself (recoverFailedStart).
func (s *TunnelService) restartIntoNew() error {
	args := append([]string{"-after-update", strconv.Itoa(os.Getpid())}, s.passArgs...)
	if !s.win.IsVisible() {
		args = append(args, "-hidden")
	}
	cmd := exec.Command(s.upd.ExePath, args...)
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("cannot start the new version: %w", err)
	}
	exited := make(chan error, 1)
	go func() { exited <- cmd.Wait() }()
	select {
	case err := <-exited:
		return fmt.Errorf("the new version stopped straight away (%v)", err)
	case <-time.After(3 * time.Second):
	}
	s.Quit()
	return nil
}

// updateWord is the short state used by the tray item and the Help menu message.
func updateWord(st updater.Status) string {
	switch {
	case st.Off:
		return updater.OffMessage
	case st.Installing:
		return "Installing version " + st.Latest + "…"
	case st.Checking:
		return "Checking for updates…"
	case st.Available:
		return "Update to version " + st.Latest + "…"
	}
	return "Check for updates"
}

// checkResult is the status-bar line after a check.
func checkResult(st updater.Status, err error) string {
	switch {
	case st.Off:
		return updater.OffMessage
	case err != nil:
		return err.Error()
	case st.Skipped:
		return "Version " + st.Latest + " is not offered again after a roll back; a newer release will be"
	case st.Available:
		return "Version " + st.Latest + " is ready to install (from " + st.Source + ")"
	}
	return "Tunnel Control is up to date (version " + st.Current + ")"
}

// checkLoop checks shortly after start and then every checkEvery.
// A build with no update source does not run it at all.
func checkLoop(ctx context.Context, svc *TunnelService) {
	if !svc.upd.Enabled() {
		return
	}
	t := time.NewTimer(20 * time.Second)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			if st, err := svc.CheckForUpdates(); err == nil && st.Available {
				svc.mon.Note("info", "update: version "+st.Latest+" is available")
			}
			t.Reset(checkEvery)
		}
	}
}

// recoverFailedStart runs in a version started by the updater whose own start-up failed: it puts the previous
// version back at the exe path, skips this version, and starts the previous one (which waits for this process).
func recoverFailedStart(upd *updater.Updater, why string) {
	log.Printf("version %s failed to start (%s); going back to the previous version", version, why)
	if err := upd.Revert(version); err != nil {
		log.Printf("cannot put the previous version back: %v (rename TunnelControl.old.exe to TunnelControl.exe by hand)", err)
		return
	}
	cmd := exec.Command(upd.ExePath, "-after-update", strconv.Itoa(os.Getpid()))
	if err := cmd.Start(); err != nil {
		log.Printf("cannot start the previous version: %v", err)
	}
}
