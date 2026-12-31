// omarchy-rime - A Rime-based input method for Wayland and X11 on Omarchy.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"strings"
	"path/filepath"
	"syscall"
	"time"

	"github.com/omarchy/omarchy-rime-go/internal/backend"
	"github.com/omarchy/omarchy-rime-go/internal/configsync"
	"github.com/omarchy/omarchy-rime-go/internal/control"
	"github.com/omarchy/omarchy-rime-go/internal/fcitx"
	"github.com/omarchy/omarchy-rime-go/internal/inlinecfg"
	"github.com/omarchy/omarchy-rime-go/internal/lock"
	"github.com/omarchy/omarchy-rime-go/internal/quickshell"
	"github.com/omarchy/omarchy-rime-go/internal/rime"
)

const (
	version = "0.3.1"
	appName = "omarchy-rime"
)

func main() {
	// Parse flags
	var (
		showVersion   = flag.Bool("version", false, "Show version and exit")
		redeployOnly  = flag.Bool("redeploy", false, "Ask the running daemon to redeploy and exit")
		redeployFrom  = flag.String("from", "", "Directory whose configuration the daemon adopts before redeploying (with --redeploy)")
		selectIndex   = flag.Int("select", -1, "Commit the candidate at this 0-based index on the current page and exit")
		pageTurn      = flag.String("page", "", "Turn the candidate page (\"next\" or \"back\") and exit")
		toggleASCII   = flag.Bool("toggle-ascii", false, "Ask the running daemon to switch between the Chinese and the ASCII mode, and exit")
		sharedDir     = flag.String("shared-dir", "/usr/share/rime-data", "Rime shared data directory")
		userDir       = flag.String("user-dir", "", "Rime user data directory (default: ~/.local/share/omarchy-rime/rime)")
		statePath     = flag.String("state-path", quickshell.DefaultPath(), "Quickshell state file path")
		legacyPath    = flag.String("waybar-path", "", "Deprecated alias for --state-path")
		lockPath      = flag.String("lock-path", lock.DefaultPath(), "Single instance lock file")
		enableWayland = flag.Bool("wayland", true, "Enable Wayland backend")
		enableX11     = flag.Bool("x11", true, "Enable X11 backend")
		enableDBus    = flag.Bool("dbus", true, "Expose the fcitx controller interface for Quickshell")
		dbusName      = flag.String("dbus-name", fcitx.BusName, "D-Bus name for the fcitx controller")
		foreground    = flag.Bool("foreground", false, "Run in foreground (don't daemonize)")
		noInline      = flag.Bool("no-inline", false, "Do not show the preedit inline in the client; render it on the bar widget instead (avoids input-method round-trip latency)")
		setInline     = flag.String("set-inline", "", "Switch the running daemon's inline display mode (off/composition/preview), persist it, and exit")
	)
	flag.Parse()

	// Keep the old spelling working for units written before the Waybar to
	// Quickshell rename.
	flag.Visit(func(f *flag.Flag) {
		if f.Name == "waybar-path" && *legacyPath != "" {
			*statePath = *legacyPath
		}
	})

	if *showVersion {
		fmt.Printf("%s version %s\n", appName, version)
		os.Exit(0)
	}

	// Default user directory
	if *userDir == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			log.Fatalf("Failed to get home directory: %v", err)
		}
		*userDir = filepath.Join(home, ".local", "share", "omarchy-rime", "rime")
	}

	// The console deployed new Rime data in its own process and asks the
	// running daemon to do the same.  This has to happen before the instance
	// lock: the daemon holds it.  The bar widget uses --select and --page for
	// candidate clicks and the mouse wheel.
	if *redeployOnly || *selectIndex >= 0 || *pageTurn != "" || *setInline != "" || *toggleASCII {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		defer cancel()

		if *redeployOnly {
			if err := control.Redeploy(ctx, *redeployFrom); err != nil {
				log.Fatalf("Redeploy failed: %v", err)
			}
		}
		if *selectIndex >= 0 {
			if err := control.SelectCandidate(ctx, *selectIndex); err != nil {
				log.Fatalf("Select failed: %v", err)
			}
		}
		if *pageTurn != "" {
			if *pageTurn != "next" && *pageTurn != "back" {
				log.Fatalf("--page must be \"next\" or \"back\", got %q", *pageTurn)
			}
			if err := control.ChangePage(ctx, *pageTurn == "back"); err != nil {
				log.Fatalf("Page failed: %v", err)
			}
		}
		if *setInline != "" {
			mode := strings.TrimSpace(strings.ToLower(*setInline))
			if err := control.SetInlineMode(ctx, mode); err != nil {
				log.Fatalf("Set inline mode failed: %v", err)
			}
			log.Printf("Inline display mode set to %s", mode)
		}
		if *toggleASCII {
			ascii, err := control.ToggleASCII(ctx)
			if err != nil {
				log.Fatalf("Toggle ASCII mode failed: %v", err)
			}
			log.Printf("ASCII mode: %v", ascii)
		}
		return
	}

	// Only one input method may use the Rime user directory, a second
	// instance would fail on the lock of the user database and would fight
	// with the first one over the Wayland seat.
	instanceLock, err := lock.Acquire(*lockPath)
	if err != nil {
		if errors.Is(err, lock.ErrLocked) {
			// Another instance does the job already, there is nothing to
			// retry.  The exit code is zero so that the service manager
			// does not restart the daemon in a loop.
			log.Printf("Another %s is already running (lock file %s)", appName, *lockPath)
			os.Exit(0)
		}
		log.Fatalf("Failed to lock %s: %v", *lockPath, err)
	}
	defer instanceLock.Release()

	// Ensure user directory exists
	if err := os.MkdirAll(*userDir, 0755); err != nil {
		log.Fatalf("Failed to create user directory: %v", err)
	}

	log.Printf("Starting %s v%s", appName, version)
	log.Printf("Shared dir: %s", *sharedDir)
	log.Printf("User dir: %s", *userDir)
	log.Printf("Quickshell state path: %s", *statePath)
	log.Printf("Wayland: %v, X11: %v", *enableWayland, *enableX11)

	// Initialize Rime engine
	engine, err := rime.NewEngine(rime.Config{
		SharedDir: *sharedDir,
		UserDir:   *userDir,
	})
	if err != nil {
		log.Fatalf("Failed to initialize Rime engine: %v", err)
	}
	defer engine.Close()

	// Create session
	if err := engine.CreateSession(); err != nil {
		log.Fatalf("Failed to create Rime session: %v", err)
	}

	// Initialize the Quickshell state writer
	wb := quickshell.NewWriter(*statePath)

	// Initialize backends
	var wlBackend *backend.WaylandBackend
	var x11Backend *backend.X11Backend

	// The inline display mode comes from the config file; --no-inline keeps
	// overriding it to "off" for setups that pinned the old behaviour.
	inlineCfg := inlinecfg.Load(inlinecfg.Path(""))
	inlineMode := inlineCfg.InlineMode
	if *noInline {
		inlineMode = inlinecfg.Off
	}
	applyInlineMode := func(mode string) {
		if wlBackend != nil {
			wlBackend.SetInlineMode(mode)
		}
		if x11Backend != nil {
			x11Backend.SetInlineMode(mode)
		}
	}
	if inlineMode == "" {
		inlineMode = inlinecfg.Composition
	}
	applyInlineMode(inlineMode)
	log.Printf("Inline display mode: %s", inlineMode)

	if *enableWayland {
		wlBackend, err = backend.NewWaylandBackend(engine)
		if err != nil {
			log.Printf("Warning: Wayland backend failed to initialize: %v", err)
		} else {
			wlBackend.SetInlineMode(inlineMode)
			if err := wlBackend.Start(); err != nil {
				log.Printf("Warning: Wayland backend failed to start: %v", err)
			}
			defer wlBackend.Stop()
		}
	}

	if *enableX11 {
		x11Backend, err = backend.NewX11Backend(engine)
		if err != nil {
			log.Printf("Warning: X11 backend failed to initialize: %v", err)
		} else {
			x11Backend.SetInlineMode(inlineMode)
			if err := x11Backend.Start(); err != nil {
				log.Printf("Warning: X11 backend failed to start: %v", err)
			}
			defer x11Backend.Stop()
		}
	}

	// List available schemas
	schemas, err := engine.ListSchemas()
	if err != nil {
		log.Printf("Warning: Failed to list schemas: %v", err)
	} else {
		log.Printf("Available schemas (%d):", len(schemas))
		for _, s := range schemas {
			log.Printf("  %s: %s", s.SchemaID, s.Name)
		}
	}

	// Set up signal handling
	ctx, cancel := context.WithCancel(context.Background())
	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM, syscall.SIGHUP)

	go func() {
		sig := <-sigCh
		log.Printf("Received signal: %v", sig)
		cancel()

		// Graceful shutdown with timeout
		go func() {
			time.Sleep(3 * time.Second)
			log.Fatal("Forced shutdown after timeout")
		}()
	}()

	// Take over the fcitx controller name so that Omarchy's Quickshell bar
	// shows the active schema and Super + I cycles the schemas.  fcitx5 may
	// still own the name if the takeover script has not run; the input
	// method itself keeps working, only the bar indicator stays with fcitx5.
	var controller *fcitx.Controller
	if *enableDBus {
		controller = fcitx.NewController(fcitx.RimeBackend{Engine: engine})
		if err := controller.Serve(ctx, *dbusName); err != nil {
			if errors.Is(err, fcitx.ErrNameTaken) {
				log.Printf("D-Bus name %s is owned by another input method; the Quickshell indicator keeps using it", *dbusName)
			} else {
				log.Printf("Warning: fcitx D-Bus controller unavailable: %v", err)
			}
		} else {
			log.Printf("fcitx D-Bus controller published as %s", *dbusName)
		}
	}

	// Let the console tell this daemon to redeploy after its own deployment,
	// so a schema it added or removed reaches the running input method.  The
	// console and the daemon keep separate user directories (two librime
	// processes cannot share a userdb), so the console's directory is the
	// configuration source: its files are synced over before the deployment.
	// The same interface carries the bar widget's candidate clicks and the
	// mouse wheel paging.
	controlService := control.NewService(control.Handlers{
		InlineMode: func() (string, error) {
			return inlineMode, nil
		},
		SetInlineMode: func(mode string) error {
			mode = inlinecfg.Normalize(mode)
			inlineMode = mode
			applyInlineMode(mode)
			cfg := inlinecfg.Config{InlineMode: mode}
			if err := inlinecfg.Save(inlinecfg.Path(""), cfg); err != nil {
				log.Printf("Warning: failed to persist the inline mode: %v", err)
			}
			log.Printf("Inline display mode switched to %s", mode)
			return nil
		},
		Redeploy: func(from string) error {
			log.Printf("Redeploy requested by the console")
			if from != "" {
				copied, err := configsync.Sync(from, *userDir)
				if err != nil {
					log.Printf("Warning: Redeploy failed to sync the configuration: %v", err)
					return err
				}
				if copied > 0 {
					log.Printf("Adopted %d configuration file(s) from %s", copied, from)
				}
			}
			if err := engine.Reload(); err != nil {
				log.Printf("Warning: Redeploy failed: %v", err)
				return err
			}
			if controller != nil {
				controller.InvalidateSchemas()
			}
			log.Printf("Redeploy finished")
			return nil
		},
		SelectCandidate: func(index int) error {
			commit, err := engine.SelectCandidate(index)
			if err != nil {
				return err
			}
			if commit != "" {
				if wlBackend != nil {
					wlBackend.CommitText(commit)
				}
				if x11Backend != nil {
					x11Backend.CommitText(commit)
				}
			}
			return nil
		},
		ChangePage: func(back bool) error {
			return engine.ChangePage(back)
		},
		ToggleASCII: func() (bool, error) {
			ascii, err := engine.ToggleASCII()
			if err != nil {
				return false, err
			}
			// Entering ASCII mode clears the composition so no leftover
			// preedit stays on the client, matching toggleASCII() in the
			// Wayland backend.  The engine is mutex-protected, so it is safe
			// to touch from this D-Bus goroutine; the backend connection is
			// not, so the refresh happens on the next event-loop pass.
			if ascii {
				_, _ = engine.ClearComposition()
			}
			return ascii, nil
		},
	})
	if err := controlService.Serve(ctx, control.BusName); err != nil {
		if errors.Is(err, control.ErrNameTaken) {
			log.Printf("D-Bus name %s is already owned; the console cannot request a redeploy", control.BusName)
		} else {
			log.Printf("Warning: redeploy D-Bus interface unavailable: %v", err)
		}
	} else {
		log.Printf("Redeploy D-Bus interface published as %s", control.BusName)
	}

	// Periodic sync of user data
	go func() {
		ticker := time.NewTicker(30 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-ticker.C:
				if err := engine.SyncUserData(); err != nil {
					log.Printf("Warning: Failed to sync user data: %v", err)
				}
			case <-ctx.Done():
				return
			}
		}
	}()

	// Periodic Quickshell state update
	go func() {
		ticker := time.NewTicker(100 * time.Millisecond)
		defer ticker.Stop()
		for {
			select {
			case <-ticker.C:
				// The widget has to disappear when this daemon is not the
				// input method of the seat: while fcitx5 or another input
				// method owns the Wayland seat, keys never reach Rime and a
				// stale "中" on the bar would only lie about who is typing.
				available := (wlBackend != nil && wlBackend.IsAvailable())
				if !available {
					available = x11Backend != nil && x11Backend.IsAvailable()
				}
				if !available {
					_ = wb.Write(quickshell.BuildState(false, false, "", quickshell.Menu{}, "", !*noInline, 0, 0, 0, 0))
					continue
				}

				status, err := engine.GetStatus()
				if err != nil {
					continue
				}
				ctx, err := engine.GetContext()
				if err != nil {
					continue
				}

				preedit := ""
				menu := quickshell.Menu{}
				if ctx != nil {
					preedit = ctx.Composition.Preedit
					if len(ctx.Menu.Candidates) > 0 {
						menu.Candidates = make([]string, len(ctx.Menu.Candidates))
						for i, c := range ctx.Menu.Candidates {
							menu.Candidates[i] = c.Text
						}
					}
					menu.Highlight = ctx.Menu.Highlighted
					menu.PageSize = ctx.Menu.PageSize
					menu.PageNo = ctx.Menu.PageNo
					menu.IsLastPage = ctx.Menu.IsLastPage
					menu.TotalCandidates = ctx.Menu.TotalCandidates
				}
				// The labels come from the schema configuration
				// (menu/alternative_select_labels, then the characters of
				// menu/alternative_select_keys), not from the context.
				if menu.SelectLabels, err = engine.SelectLabels(); err != nil {
					menu.SelectLabels = nil
				}

				asciiMode := status.IsASCIIMode
				schemaName := status.SchemaName

				if wlBackend != nil {
					wlBackend.SetSchemaName(schemaName)
				}
				if x11Backend != nil {
					x11Backend.SetSchemaName(schemaName)
				}

				// Get caret position from the active backend for the "caret" candidate window mode.
				var caretX, caretY, caretW, caretH int32
				if wlBackend != nil && wlBackend.IsActive() {
					caret := wlBackend.GetCaret()
					caretX, caretY, caretW, caretH = caret.X, caret.Y, caret.W, caret.H
				} else if x11Backend != nil && x11Backend.IsActive() {
					caret := x11Backend.GetCaret()
					caretX, caretY, caretW, caretH = caret.X, caret.Y, caret.W, caret.H
				}

				_ = wb.Write(quickshell.BuildState(
					true,
					asciiMode,
					preedit,
					menu,
					schemaName,
					!*noInline,
					caretX, caretY, caretW, caretH,
				))
			case <-ctx.Done():
				return
			}
		}
	}()

	// Keep running until cancelled
	if *foreground {
		log.Println("Running in foreground...")
		<-ctx.Done()
	} else {
		// The process stays in the foreground, the service manager takes
		// care of the backgrounding.
		log.Println("Running as a service...")
		<-ctx.Done()
	}

	log.Println("Shutting down...")

	// Final sync
	if err := engine.SyncUserData(); err != nil {
		log.Printf("Warning: Final sync failed: %v", err)
	}

	// Mark the state as unavailable for the Quickshell widget.
	_ = wb.Write(quickshell.BuildState(false, false, "", quickshell.Menu{}, "", !*noInline, 0, 0, 0, 0))

	log.Println("Goodbye!")
}
