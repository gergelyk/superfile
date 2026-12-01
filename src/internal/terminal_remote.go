package internal

import (
	"context"
	"errors"
	"os/exec"
	"strconv"
	"strings"
	"time"

	"github.com/yorukot/superfile/src/internal/remote"
)

const shellProbeTimeout = 10 * time.Second

func shellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

// remoteShellCommand returns the command that opens a shell on the remote host in the directory dir
func remoteShellCommand(h remote.Host, dir string) ([]string, error) {
	if h.IsDocker() {
		return dockerShellCommand(h.Addr, dir)
	}
	if _, err := exec.LookPath("ssh"); err != nil {
		return nil, errors.New("the ssh command was not found")
	}
	args := []string{"ssh", "-t"}
	if h.Port > 0 {
		args = append(args, "-p", strconv.Itoa(h.Port))
	}
	dest := h.Addr
	if h.User != "" {
		dest = h.User + "@" + h.Addr
	}
	return append(args, dest, "cd "+shellQuote(dir)+` && exec "${SHELL:-sh}" -l`), nil
}

// dockerShellCommand uses bash, or sh if the container has no bash
func dockerShellCommand(container, dir string) ([]string, error) {
	if _, err := exec.LookPath("docker"); err != nil {
		return nil, errors.New("the docker command was not found")
	}
	for _, shell := range []string{"bash", "sh"} {
		ctx, cancel := context.WithTimeout(context.Background(), shellProbeTimeout)
		err := exec.CommandContext(ctx, "docker", "exec", container, shell, "-c", "exit").Run()
		cancel()
		if err == nil {
			return []string{"docker", "exec", "-it", "-w", dir, container, shell}, nil
		}
	}
	return nil, errors.New("the container has neither bash nor sh")
}
