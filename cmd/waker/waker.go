package main

import (
	"fmt"
	"log"
	"os"

	"github.com/maxime915/waker/internal/remotehttp"
	"github.com/maxime915/waker/internal/sendwol"
	"github.com/maxime915/waker/internal/servehttp"
	"github.com/maxime915/waker/internal/servetelegram"
	"github.com/voxelbrain/goptions"
	"gopkg.in/natefinch/lumberjack.v2"
)

const defaultBroadcast = "192.168.0.255:9"

func main() {
	options := struct {
		Version bool          `goptions:"-v, --version, description='Print version'"`
		Help    goptions.Help `goptions:"-h, --help, description='Show this help'"`
		LogFile string        `goptions:"--logfile, description='Rolling log files'"`

		goptions.Verbs

		ServeHTTP     servehttp.VerbArguments     `goptions:"serve-http"`
		SendWOL       sendwol.VerbArguments       `goptions:"send-wol"`
		GetHTTP       remotehttp.VerbArguments    `goptions:"remote-http"`
		ServeTelegram servetelegram.VerbArguments `goptions:"serve-telegram"`
	}{
		// Default values
		ServeHTTP: servehttp.VerbArguments{
			BindingAddress: "0:0",
			Broadcast:      defaultBroadcast,
		},
		SendWOL: sendwol.VerbArguments{
			Broadcast: defaultBroadcast,
		},
		ServeTelegram: servetelegram.VerbArguments{
			Broadcast: defaultBroadcast,
		},
	}
	goptions.ParseAndFail(&options)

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

	switch options.Verbs {
	case "serve-http":
		options.ServeHTTP.Execute()
	case "send-wol":
		options.SendWOL.Execute()
	case "remote-http":
		options.GetHTTP.Execute()
	case "serve-telegram":
		options.ServeTelegram.Execute()
	default:
		fmt.Fprintln(os.Stderr, "A verb is required.")
		goptions.PrintHelp()
		os.Exit(1)
	}
}
