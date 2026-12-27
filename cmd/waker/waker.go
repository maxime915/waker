package main

import (
	"fmt"
	"log"
	"os"
	"path/filepath"

	remote_http "github.com/maxime915/waker/cmd/remote-http"
	send_wol "github.com/maxime915/waker/cmd/send-wol"
	serve_http "github.com/maxime915/waker/cmd/serve-http"

	serve_telegram "github.com/maxime915/waker/cmd/serve-telegram"
	"github.com/voxelbrain/goptions"
	"gopkg.in/natefinch/lumberjack.v2"
)

const defaultBroadcast = "192.168.0.255:9"

func main() {
	options := struct {
		Version bool          `goptions:"-v, --version, description='Print version'"`
		Help    goptions.Help `goptions:"-h, --help, description='Show this help'"`
		LogFile string        `goptions:"--logfile, description='Rolling log files'"`
		Config  string        `goptions:"--config, description='Config file for remote-http (default: waker/config.json in the user config directory)'"`
		Target  string        `goptions:"-t, --target, description='Target to wake if no verb is given, short for remote-http --target'"`

		goptions.Verbs

		ServeHTTP     serve_http.VerbArguments     `goptions:"serve-http"`
		SendWOL       send_wol.VerbArguments       `goptions:"send-wol"`
		GetHTTP       remote_http.VerbArguments    `goptions:"remote-http"`
		ServeTelegram serve_telegram.VerbArguments `goptions:"serve-telegram"`
	}{
		// Default values
		ServeHTTP: serve_http.VerbArguments{
			BindingAddress: "0:0",
			Broadcast:      defaultBroadcast,
		},
		SendWOL: send_wol.VerbArguments{
			Broadcast: defaultBroadcast,
		},
		ServeTelegram: serve_telegram.VerbArguments{
			Broadcast: defaultBroadcast,
		},
	}
	flags := goptions.NewFlagSet(filepath.Base(os.Args[0]), &options)
	flags.ParseAndFail(os.Stderr, os.Args[1:])

	// without --logfile, keep the default stderr output
	if len(options.LogFile) > 0 {
		log.SetOutput(&lumberjack.Logger{
			Filename:   options.LogFile,
			MaxSize:    50,
			MaxBackups: 3,
		})
	}

	if options.Version {
		fmt.Println("waker version 0.3")
		return
	}

	// An empty value, such as an unset variable in a script, is an error: only a
	// missing option falls back to the config file or the default target
	refuseEmpty(flags, "--config", options.Config)
	refuseEmpty(flags, "--target", options.Target)
	verbFlags := flags.Verbs["remote-http"]
	refuseEmpty(verbFlags, "--hostname", options.GetHTTP.HostName)
	if len(options.GetHTTP.HostName) == 0 { // with -n, -t "" has always meant the default target
		refuseEmpty(verbFlags, "--target", options.GetHTTP.Target)
	}

	// waker -t <target> is short for waker remote-http -t <target>
	if len(options.Target) > 0 {
		if len(options.Verbs) > 0 {
			fmt.Fprintf(os.Stderr, "--target must be given after %s.\n", options.Verbs)
			flags.PrintHelp(os.Stderr)
			os.Exit(1)
		}
		options.Verbs = "remote-http"
		options.GetHTTP.Target = options.Target
	}

	switch options.Verbs {
	case "serve-http":
		options.ServeHTTP.Execute()
	case "send-wol":
		options.SendWOL.Execute()
	case "remote-http":
		options.GetHTTP.Execute(options.Config)
	case "serve-telegram":
		options.ServeTelegram.Execute()
	default:
		fmt.Fprintln(os.Stderr, "A verb is required.")
		flags.PrintHelp(os.Stderr)
		os.Exit(1)
	}
}

// refuseEmpty exits if an option is given with an empty value, which goptions
// stores like a missing option
func refuseEmpty(flags *goptions.FlagSet, name, value string) {
	if flags.FlagByName(name).WasSpecified && len(value) == 0 {
		fmt.Fprintf(os.Stderr, "empty %s given\n", name)
		os.Exit(1)
	}
}
