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
	"path/filepath"
	"syscall"
	"time"

	"github.com/omarchy/omarchy-rime-go/internal/backend"
	"github.com/omarchy/omarchy-rime-go/internal/lock"
	"github.com/omarchy/omarchy-rime-go/internal/rime"
	"github.com/omarchy/omarchy-rime-go/internal/waybar"
)

const (
	version = "0.1.0"
	appName = "omarchy-rime"
)

func main() {
	// Parse flags
	var (
		showVersion   = flag.Bool("version", false, "Show version and exit")
		sharedDir     = flag.String("shared-dir", "/usr/share/rime-data", "Rime shared data directory")
		userDir       = flag.String("user-dir", "", "Rime user data directory (default: ~/.local/share/omarchy-rime/rime)")
		waybarPath    = flag.String("waybar-path", "/dev/shm/omarchy-rime-go-bar.json", "Waybar state file path")
		lockPath      = flag.String("lock-path", lock.DefaultPath(), "Single instance lock file")
		enableWayland = flag.Bool("wayland", true, "Enable Wayland backend")
		enableX11     = flag.Bool("x11", true, "Enable X11 backend")
		foreground    = flag.Bool("foreground", false, "Run in foreground (don't daemonize)")
	)
	flag.Parse()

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
	log.Printf("Waybar path: %s", *waybarPath)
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

	// Initialize Waybar writer
	wb := waybar.NewWriter(*waybarPath)

	// Initialize backends
	var wlBackend *backend.WaylandBackend
	var x11Backend *backend.X11Backend

	if *enableWayland {
		wlBackend, err = backend.NewWaylandBackend(engine, wb)
		if err != nil {
			log.Printf("Warning: Wayland backend failed to initialize: %v", err)
		} else {
			if err := wlBackend.Start(); err != nil {
				log.Printf("Warning: Wayland backend failed to start: %v", err)
			}
			defer wlBackend.Stop()
		}
	}

	if *enableX11 {
		x11Backend, err = backend.NewX11Backend(engine, wb)
		if err != nil {
			log.Printf("Warning: X11 backend failed to initialize: %v", err)
		} else {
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

	// Periodic Waybar state update
	go func() {
		ticker := time.NewTicker(100 * time.Millisecond)
		defer ticker.Stop()
		for {
			select {
			case <-ticker.C:
				status, err := engine.GetStatus()
				if err != nil {
					continue
				}
				ctx, err := engine.GetContext()
				if err != nil {
					continue
				}

				preedit := ""
				candidates := []string{}
				if ctx != nil {
					preedit = ctx.Composition.Preedit
					if len(ctx.Menu.Candidates) > 0 {
						candidates = make([]string, len(ctx.Menu.Candidates))
						for i, c := range ctx.Menu.Candidates {
							candidates[i] = c.Text
						}
					}
				}

				asciiMode := status.IsASCIIMode
				schemaName := status.SchemaName

				if wlBackend != nil {
					wlBackend.SetSchemaName(schemaName)
				}
				if x11Backend != nil {
					x11Backend.SetSchemaName(schemaName)
				}

				_ = wb.WriteAndNotify(waybar.BuildState(
					true,
					asciiMode,
					preedit,
					candidates,
					schemaName,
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

	// Clear Waybar state
	_ = wb.WriteAndNotify(waybar.BuildState(false, false, "", nil, ""))

	log.Println("Goodbye!")
}
