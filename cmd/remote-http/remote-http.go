// remote-http : small CLI tool to send a request to a waker server (launched via waker-http)

package remote_http

import (
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
)

type VerbArguments struct {
	HostName string `goptions:"-n, --hostname, description='Hostname or address (with port) of the HTTP server (default: server in the config file)'"`
	Target   string `goptions:"-t, --target, description='Target to wake, a MAC address or a name in the config file. Will wake the default if not provided'"`
}

// applyConfig looks up a missing hostname and the MAC address of a named target
// in the config file, which is only read if there is something to look up.
// If path is empty, the file in the user config directory is used.
func (va *VerbArguments) applyConfig(path string) error {
	// buildUrl only fails if the target is not a MAC address
	_, err := buildUrl(va.HostName, va.Target)
	isName := err != nil
	if len(va.HostName) > 0 && !isName {
		return nil
	}

	useDefault := len(path) == 0
	if useDefault {
		dir, err := os.UserConfigDir()
		if err != nil {
			return fmt.Errorf("unable to locate the config file: %w", err)
		}
		path = filepath.Join(dir, "waker", "config.json")
	}

	content, err := os.ReadFile(path)
	if useDefault && os.IsNotExist(err) {
		// same as an empty config: the errors below tell what to add
		content, err = []byte("{}"), nil
	}
	if err != nil {
		return err
	}

	var config struct {
		Server  string            `json:"server"`
		Targets map[string]string `json:"targets"` // MAC address for each name
	}
	err = json.Unmarshal(content, &config)
	if err != nil {
		return fmt.Errorf("invalid config file %s: %w", path, err)
	}

	if len(va.HostName) == 0 {
		va.HostName = config.Server
	}
	if len(va.HostName) == 0 {
		return fmt.Errorf("no server address: use remote-http --hostname, or set \"server\" in %s", path)
	}

	if isName {
		address := config.Targets[va.Target]
		// an empty address would wake the default target
		if len(address) == 0 {
			return fmt.Errorf("unknown target %q: neither a MAC address nor one of the \"targets\" in %s", va.Target, path)
		}
		va.Target = address
	}

	return nil
}

func buildUrl(hostname, target string) (url string, err error) {
	// check scheme and hostname
	if strings.HasPrefix(hostname, "http://") || strings.HasPrefix(hostname, "https://") {
		url = hostname
	} else {
		url = "http://" + hostname
	}

	// add first segment
	url += "/wake"

	// default route
	if len(target) == 0 {
		return url, nil
	}

	// check target
	_, err = net.ParseMAC(target)
	if err != nil {
		return "", err
	}

	url += "/" + target
	return url, nil
}

func (va VerbArguments) Execute(configPath string) {

	err := va.applyConfig(configPath)
	if err != nil {
		log.Fatal(err)
	}

	url, err := buildUrl(va.HostName, va.Target)
	if err != nil {
		log.Fatal("invalid target: " + err.Error())
	}

	response, err := http.Get(url)
	if err != nil {
		log.Fatal(err)
	}

	defer response.Body.Close()
	message, err := io.ReadAll(response.Body)
	if err != nil {
		log.Fatal(err)
	}

	if response.StatusCode != http.StatusOK {
		log.Fatalf("unable to send packet: %v", string(message))
	}

	fmt.Print(string(message))
}
