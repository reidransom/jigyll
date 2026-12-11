package commands

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"github.com/reidransom/jigyll/internal/servestatus"
)

var upCmd = app.Command("up", "Start this site's preview in the background")

const previewLaunchEnv = "_JIGYLL_INTERNAL_UP_LAUNCH"

type previewLaunch struct {
	id      string
	logPath string
}

func upCommand(args []string) error {
	target, err := previewTarget()
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	probeCtx, cancelProbe := context.WithTimeout(ctx, previewProbeTimeout)
	serving, err := target.Probe(probeCtx, "")
	cancelProbe()
	if err != nil {
		return err
	}
	if serving {
		return reportUp(target, "")
	}

	executable, err := os.Executable()
	if err != nil {
		return err
	}
	cache, err := os.UserCacheDir()
	if err != nil {
		return err
	}
	logDir := filepath.Join(cache, "jigyll", "preview")
	if err := os.MkdirAll(logDir, 0o700); err != nil {
		return err
	}
	log, err := os.CreateTemp(logDir, "serve-*.log")
	if err != nil {
		return err
	}
	defer log.Close()

	launchID := rand.Text()
	cmd := exec.Command(executable, args...)
	cmd.Env = append(os.Environ(), previewLaunchEnv+"="+launchID+":"+log.Name())
	cmd.Stdout, cmd.Stderr = log, log
	detachPreview(cmd)
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("start preview: %w (log: %s)", err, log.Name())
	}

	startup, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	if err := waitForPreview(startup, cmd, target, launchID); err != nil {
		return fmt.Errorf("%w (log: %s)", err, log.Name())
	}
	return reportUp(target, log.Name())
}

// A nonempty launchLog belongs to the child started by this invocation.
func reportUp(target *servestatus.Target, launchLog string) error {
	if jsonOutput {
		result := upJSON{URL: target.Origin + "/", Running: true, Started: launchLog != "", Log: launchLog}
		if !result.Started {
			result.Log = managedLogPath(target)
		}
		return writePreviewJSON(commandStdout, result)
	}
	if launchLog != "" {
		_, err := fmt.Fprintf(commandStdout, "Serving at %s/\nLog: %s\n", target.Origin, launchLog)
		return err
	}
	_, err := fmt.Fprintf(commandStdout, "Serving at %s/\n", target.Origin)
	return err
}

func waitForPreview(ctx context.Context, cmd *exec.Cmd, target *servestatus.Target, launchID string) error {
	// Only the caller's new child can be stopped on failure. Wait owns its
	// process handle until exit, including when the preview becomes ready.
	exited := make(chan struct{})
	var waitErr error
	go func() {
		waitErr = cmd.Wait()
		close(exited)
	}()
	ready := false
	defer func() {
		if !ready {
			_ = cmd.Process.Kill()
			<-exited
		}
	}()

	tick := time.NewTicker(100 * time.Millisecond)
	defer tick.Stop()
	for {
		select {
		case <-exited:
			if waitErr != nil {
				return fmt.Errorf("preview exited before it was ready: %w", waitErr)
			}
			return errors.New("preview exited before it was ready")
		case <-ctx.Done():
			return fmt.Errorf("preview did not become ready: %w", ctx.Err())
		case <-tick.C:
			probeCtx, cancel := context.WithTimeout(ctx, previewProbeTimeout)
			serving, err := target.Probe(probeCtx, launchID)
			cancel()
			if err != nil && !errors.Is(err, context.DeadlineExceeded) && !errors.Is(err, context.Canceled) {
				return err
			}
			if serving {
				ready = true
				return nil
			}
		}
	}
}
