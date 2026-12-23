package monitor

import (
	"fmt"
	"net"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"time"
)

// dialForward reports whether something accepts connections on the local end of a forward.
func dialForward(port int) bool {
	c, err := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", port), 1500*time.Millisecond)
	if err != nil {
		return false
	}
	_ = c.Close()
	return true
}

// studioCount counts ESTABLISHED connections whose local port is the forward port.
// Call it BEFORE dialForward/fetchRojo, which add their own connections to that port.
// Returns -1 when this platform cannot tell.
func studioCount(port int) int {
	switch runtime.GOOS {
	case "windows":
		cmd := exec.Command("netstat", "-ano", "-p", "TCP")
		hideWindow(cmd)
		out, err := cmd.Output()
		if err != nil {
			return -1
		}
		return parseNetstatEstablished(string(out), port)
	default:
		if _, err := exec.LookPath("ss"); err != nil {
			return -1
		}
		out, err := exec.Command("ss", "-Htn", "state", "established", fmt.Sprintf("( sport = :%d )", port)).Output()
		if err != nil {
			return 0
		}
		return parseSSCount(string(out))
	}
}

// parseNetstatEstablished reads `netstat -ano -p TCP` output (Windows).
// Lines look like: "  TCP    127.0.0.1:34873   127.0.0.1:50123   ESTABLISHED   1234".
func parseNetstatEstablished(out string, port int) int {
	suffix := fmt.Sprintf(":%d", port)
	count := 0
	for _, line := range strings.Split(out, "\n") {
		f := strings.Fields(line)
		if len(f) >= 4 && f[0] == "TCP" && f[3] == "ESTABLISHED" && strings.HasSuffix(f[1], suffix) {
			count++
		}
	}
	return count
}

// parseSSCount counts ESTAB rows from `ss -Htn` output (Linux, no header line).
func parseSSCount(out string) int {
	count := 0
	for _, line := range strings.Split(out, "\n") {
		if strings.Contains(line, "ESTAB") {
			count++
		}
	}
	return count
}

// freePort asks the OS for an unused loopback port. There is a small race before ssh binds it.
func freePort() (int, error) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return 0, err
	}
	defer ln.Close()
	return ln.Addr().(*net.TCPAddr).Port, nil
}

// configLocalForwards returns the local ports that `ssh -G host` would forward from the config.
// Output lines look like: "localforward [127.0.0.1]:34873 [127.0.0.1]:34873".
func configLocalForwards(sshExe, host string) []int {
	out, err := exec.Command(sshExe, "-G", host).Output()
	if err != nil {
		return nil
	}
	var ports []int
	for _, line := range strings.Split(string(out), "\n") {
		f := strings.Fields(line)
		if len(f) < 2 || f[0] != "localforward" {
			continue
		}
		listen := strings.Trim(f[1], "[]")
		if i := strings.LastIndex(listen, ":"); i >= 0 {
			listen = listen[i+1:]
		}
		if p, err := strconv.Atoi(listen); err == nil {
			ports = append(ports, p)
		}
	}
	return ports
}
