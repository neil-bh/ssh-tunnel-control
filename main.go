// Tunnel Control: a Wails desktop app that runs SSH tunnels to your servers and checks each forward
// (an HTTP check for Rojo dev servers, a TCP check for the rest). Closing the window hides it to the system tray; Quit is in the tray menu and the File menu.
package main

import (
	"context"
	"embed"
	"flag"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"

	buildcfg "tunnelcontrol/build"
	"tunnelcontrol/internal/brand"
	"tunnelcontrol/internal/install"
	"tunnelcontrol/internal/monitor"
	"tunnelcontrol/internal/report"
	"tunnelcontrol/internal/updater"
)

//go:embed frontend
var assets embed.FS

// version is the app version. scripts/build-windows.sh sets it from the VERSION file
// with -ldflags "-X main.version=...".
var version = "dev"

const appName = "Tunnel Control"

func main() {
	opt := monitor.DefaultOptions()
	opt.Version = version
	flag.StringVar(&opt.SSHExe, "ssh-exe", opt.SSHExe, "path to the ssh executable")
	flag.StringVar(&opt.StateDir, "state-dir", opt.StateDir, "folder for tunnels, settings, logs and status")
	startHidden := flag.Bool("hidden", false, "start in the tray without showing the window")
	afterUpdate := flag.Int("after-update", 0, "pid of the previous version to wait for (set by the updater)")
	afterInstall := flag.Int("after-install", 0, "pid of the installing copy to wait for (set by the installer)")
	installedFrom := flag.String("installed-from", "", "the updater-managed copy this one was moved from (set by the installer)")
	doUninstall := flag.Bool("uninstall", false, "remove Tunnel Control from this computer")
	quiet := flag.Bool("quiet", false, "with -uninstall: no questions or messages")
	purge := flag.Bool("purge", false, "with -uninstall: also remove tunnels, settings and logs")
	portable := flag.Bool("portable", false, "run from where it is; do not install")
	force := flag.Bool("force", false, "install this copy even over a newer installed version")
	flag.Parse()

	if *doUninstall {
		os.Exit(uninstall(opt.StateDir, *quiet, *purge))
	}

	// Restarted by the updater (or the installer): wait for the old process to exit, so it has released its tunnels
	// and the single-instance lock (otherwise this process would just hand over to it and quit).
	waitTimedOut := false
	for _, pid := range []int{*afterUpdate, *afterInstall} {
		if pid > 0 && !updater.WaitForExit(pid, time.Minute) {
			log.Printf("previous process (pid %d) still running after a minute; starting anyway", pid)
			waitTimedOut = true
		}
	}
	var passArgs []string // explicit flags, handed on when the updater restarts the app
	flag.Visit(func(f *flag.Flag) {
		if f.Name == "ssh-exe" || f.Name == "state-dir" {
			passArgs = append(passArgs, "-"+f.Name, f.Value.String())
		}
	})
	exe, err := os.Executable() // "" (updates off) if the app cannot find itself
	if err != nil {
		exe = ""
	} else if real, err := filepath.EvalSymlinks(exe); err == nil {
		exe = real
	}
	l := launch{exe: exe, afterUpdate: *afterUpdate, hidden: *startHidden, portable: *portable, force: *force, passArgs: passArgs,
		installedFrm: *installedFrom, waitTimedOut: waitTimedOut}
	if selfInstall(l) {
		return
	}

	if err := os.MkdirAll(opt.StateDir, 0o755); err != nil {
		log.Fatalf("cannot create state folder: %v", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	mon := monitor.NewMonitor(opt, cancel)
	installedStart(l, mon)
	upd := updater.New(version, exe, opt.SSHExe, func() string {
		if h := strings.TrimSpace(mon.GetSettings().DefaultHost); h != "" {
			return h
		}
		return monitor.DefaultSettings().DefaultHost
	}, monitor.HideConsole)
	upd.LatestURL, upd.AssetPrefix = buildcfg.Current.UpdateManifestURL, buildcfg.Current.UpdateAssetPrefix
	if !buildcfg.Current.ServerUpdates {
		upd.Host = nil // no release is read from the server over ssh
	}
	upd.SkipFile = filepath.Join(opt.StateDir, "update-skip.txt")
	upd.CleanStale()
	started := time.Now()
	if *afterUpdate > 0 {
		mon.Note("good", "update: now running version "+version)
		// Started by the updater: if this version cannot get its window up, go back to the previous one by
		// itself (the old app has already quit, so nobody else could).
		defer func() {
			if r := recover(); r != nil {
				recoverFailedStart(upd, fmt.Sprint(r))
				os.Exit(1)
			}
		}()
	}
	time.AfterFunc(time.Minute, upd.Settled)
	svc := &TunnelService{mon: mon, upd: upd, passArgs: passArgs}

	app := application.New(application.Options{
		Name:        appName,
		Description: "Keeps your SSH tunnels up and running",
		Icon:        brand.Icon256,
		Services:    []application.Service{application.NewService(svc)},
		Assets: application.AssetOptions{
			Handler: application.AssetFileServerFS(assets),
		},
		SingleInstance: &application.SingleInstanceOptions{
			UniqueID: buildcfg.Current.InstanceID,
			OnSecondInstanceLaunch: func(_ application.SecondInstanceData) {
				if svc.win != nil {
					showWindow(svc.win)
				}
			},
		},
	})
	svc.app = app

	win := app.Window.NewWithOptions(application.WebviewWindowOptions{
		Title:            appName + " " + version,
		Width:            1180,
		Height:           780,
		MinWidth:         900,
		MinHeight:        600,
		URL:              "/",
		BackgroundColour: application.NewRGB(16, 19, 24),
		Windows: application.WindowsWindow{
			BackdropType: application.Mica,
			Theme:        application.SystemDefault,
		},
	})
	svc.win = win
	if *startHidden || mon.GetSettings().StartInTray {
		win.Hide()
	}
	win.SetMenu(appMenu(app, svc))

	// Closing the window hides it to the tray. Only Quit really exits.
	// Both are read on every event, so a change in Options applies at once.
	//   X / Alt+F4: hide to the tray, or exit, as set by "closeToTray".
	//   Minimise:   hide to the tray, or the normal taskbar minimise, as set by "minimiseToTray".
	win.RegisterHook(events.Common.WindowClosing, func(e *application.WindowEvent) {
		if svc.isQuitting() {
			return
		}
		if !mon.GetSettings().CloseToTray {
			e.Cancel()
			svc.Quit()
			return
		}
		win.Hide()
		e.Cancel()
	})
	win.RegisterHook(events.Common.WindowMinimise, func(e *application.WindowEvent) {
		if mon.GetSettings().MinimiseToTray {
			win.Hide()
		}
	})

	tray := setupTray(app, svc)
	mon.Start(ctx)
	go pushState(ctx, app, svc, tray)
	go checkLoop(ctx, svc)
	// The optional installed report (build/brand.json reportURL; the core build has none): on start, then every 6 h.
	if target, headers := report.Resolve(buildcfg.Current.ReportURL, buildcfg.Current.ReportHeaders); target != "" && install.Default().IsInstalled(exe) {
		reported := false
		go report.Loop(ctx, target, headers, version, exe, 15*time.Second, 6*time.Hour, func(err error) {
			if err != nil {
				mon.Note("info", "installed report not sent: "+err.Error())
			} else if !reported {
				reported = true
				mon.Note("good", "reported that version "+version+" is installed")
			}
		})
	}

	if err := app.Run(); err != nil {
		if *afterUpdate > 0 && time.Since(started) < 2*time.Minute {
			recoverFailedStart(upd, err.Error())
		}
		log.Fatal(err)
	}
	mon.Shutdown()
}

// appMenu is the window's menu bar, in the standard Windows order: File, Tunnels, View, Tools, Help. Items that open a
// dialog or switch a page send an event to the window; the rest act directly.
func appMenu(app *application.App, svc *TunnelService) *application.Menu {
	menu := app.NewMenu()
	emit := func(name string, data ...any) { app.Event.Emit(name, data...) }

	file := menu.AddSubmenu("File")
	file.Add("Add tunnel…").SetAccelerator("Ctrl+N").OnClick(func(*application.Context) { emit("menu-add") })
	file.AddSeparator()
	file.Add("Hide to tray").SetAccelerator("Ctrl+H").OnClick(func(*application.Context) { svc.win.Hide() })
	file.AddSeparator()
	file.Add("Exit").SetAccelerator("Ctrl+Q").OnClick(func(*application.Context) { svc.Quit() })

	tunnels := menu.AddSubmenu("Tunnels")
	tunnels.Add("Start all").SetAccelerator("Ctrl+Shift+S").OnClick(func(*application.Context) { send(svc, "start-all") })
	tunnels.Add("Stop all").SetAccelerator("Ctrl+Shift+X").OnClick(func(*application.Context) { send(svc, "stop-all") })
	tunnels.AddSeparator()
	tunnels.Add("Pause / resume checks").SetAccelerator("Ctrl+P").OnClick(func(*application.Context) {
		if s := svc.mon.Snapshot(); s.Paused {
			send(svc, "resume")
		} else {
			send(svc, "pause")
		}
	})

	view := menu.AddSubmenu("View")
	view.Add("Tunnels").SetAccelerator("Ctrl+1").OnClick(func(*application.Context) { emit("menu-page", "tunnels") })
	view.Add("Logs").SetAccelerator("Ctrl+2").OnClick(func(*application.Context) { emit("menu-page", "logs") })

	tools := menu.AddSubmenu("Tools")
	tools.Add("Options…").SetAccelerator("Ctrl+,").OnClick(func(*application.Context) { emit("menu-options") })
	tools.AddSeparator()
	tools.Add("Open log file").OnClick(func(*application.Context) { openPath(svc.mon.LogPath()) })
	tools.Add("Open state folder").OnClick(func(*application.Context) { openPath(filepath.Dir(svc.mon.LogPath())) })
	tools.AddSeparator()
	// Start with Windows: the HKCU Run entry is the setting itself. Only the installed copy offers it.
	inst := install.Default()
	startItem := tools.AddCheckbox("Start with Windows", install.StartsWithWindows())
	startItem.SetEnabled(inst.IsInstalled(svc.upd.ExePath))
	startItem.OnClick(func(*application.Context) {
		on := startItem.Checked()
		if err := inst.SetStartWithWindows(on); err != nil {
			svc.mon.Note("alert", "cannot change Start with Windows: "+err.Error())
			startItem.SetChecked(!on)
			return
		}
		word := map[bool]string{true: "on", false: "off"}[on]
		svc.mon.Note("info", "Start with Windows is "+word)
	})

	help := menu.AddSubmenu("Help")
	help.Add("Check for updates").OnClick(func(*application.Context) {
		go func() {
			emit("update-msg", "Checking for updates…")
			st, err := svc.CheckForUpdates()
			emit("update-msg", checkResult(st, err))
		}()
	})
	help.Add("Roll back to the previous version…").OnClick(func(*application.Context) { emit("menu-rollback") })
	help.AddSeparator()
	help.Add("About " + appName).OnClick(func(*application.Context) { emit("menu-about") })
	return menu
}

// pushState sends the snapshot and the update state to the page and refreshes the tray once a second.
func pushState(ctx context.Context, app *application.App, svc *TunnelService, tray *trayMenu) {
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			snap := svc.mon.Snapshot()
			app.Event.Emit("state", snap)
			app.Event.Emit("update", svc.upd.Status())
			tray.update(snap)
		}
	}
}
