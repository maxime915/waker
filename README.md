# waker

HTTP interface to send WakeOnLan magic packet remotely

[![Go Reference](https://pkg.go.dev/badge/github.com/maxime915/waker.svg)](https://pkg.go.dev/github.com/maxime915/waker)

## High level view

The goal of this micro service is to remotely wake a computer from a phone or a laptop.

The **target** is a device that is supposedly expensive to keep running, the **waker server** is a smaller device that can be always on and the **client** is a device that I have at hand (e.g. phone or laptop).

The waker server receives an HTTP request and broadcast the magic packet on the local subnet before sending a confirmation message back to the client.

![usage schematic](diagram.svg)

## Installation

`go install github.com/maxime915/waker/cmd/waker@latest`

## Usage

```
Usage: waker [global options] <verb> [verb options]

Global options:
        -v, --version    Print version
        -h, --help       Show this help
            --logfile    Rolling log files
            --config     Config file for remote-http (default: waker/config.json in the user config directory)
        -t, --target     Target to wake if no verb is given, short for remote-http --target

Verbs:
    remote-http:
        -n, --hostname   Hostname or address (with port) of the HTTP server (default: server in the config file)
        -t, --target     Target to wake, a MAC address or a name in the config file. Will wake the default if not provided
    send-wol:
        -t, --target     MAC address to wake up (*)
        -b, --broadcast  Broadcast address & port to send the packet (default: 192.168.0.255:9)
    serve-http:
            --bind       Binding address & port for the HTTP server (default: 0:0)
        -v, --verbose    Print server information on startup
            --killable   Creates a /kill route to terminate the server
        -t, --target     A comma-separated list of MAC addresses to wake up (*)
            --broadcast  Broadcast address & port to send the packet (default: 192.168.0.255:9)
    serve-telegram:
            --token      Telegram API token for the bot (*)
        -v, --verbose    Print server information on startup
            --killable   Creates a /kill route to terminate the server
        -t, --target     MAC address to wake up (*)
        -b, --broadcast  Broadcast address & port to send the packet (default: 192.168.0.255:9)
            --store-path Path to store bot data
            --in-memory  Do not use disk to retain bot data
```

Logs are written to stderr, unless `--logfile` is given (rotated, 50 MB, 3 backups).

### remote-http

The address of the waker server and names for its targets can be saved in a config file:

```json
{
    "server": "192.168.0.27:9009",
    "targets": {
        "dtop3": "00:a0:c9:14:c8:29",
        "nas": "00:a0:c9:14:c8:30"
    }
}
```

`waker remote-http -t dtop3` then wakes `00:a0:c9:14:c8:29`, and `waker -t dtop3` is short for it.

- The file is `waker/config.json` in the user config directory (`$XDG_CONFIG_HOME` or `~/.config` on Linux, `~/Library/Application Support` on macOS, `%AppData%` on Windows). Use `waker --config <file>` for another one.
- The file is only read if it is needed: `--hostname` takes precedence over the saved server, and a MAC address is used as it is.
- The names are only known to the client. The server receives the MAC address, so write it as described for `GET /wake/<MAC>` below.

### serve-http

- `GET /wake/<MAC>` wakes one of the configured targets (the MAC must be written exactly as given to `--target`).
- `GET /wake` wakes the target if only one is configured, and returns 400 otherwise.
- `GET /kill` stops the server if `--killable` is set, and returns 400 otherwise.

Success returns "200 - Magic packet sent"; a send failure returns "500 - Error while sending magic packet (see logs)".

**Warning:** the HTTP server has no authentication. Do not expose it outside a trusted network.

### serve-telegram

A Telegram bot with the commands `/wake`, `/info` and `/kill`. The first chat that talks to the bot becomes its only authorized user (stored in `--store-path`, or in memory with `--in-memory`).

## Example

```sh
$ waker serve-http -t 00:00:00:00:00:00 --bind ":9009" -v --killable &
waker is running, killable: true
	TCP socket [::]:9009
	target list [00:00:00:00:00:00]
	broadcast 192.168.0.255:9
$ waker remote-http -n localhost:9009
200 - Magic packet sent
$ curl localhost:9009/kill
200 - shutting down
```

## Building

`make waker` builds for the local architecture, `make piwaker` builds for Raspberry Pi (ARMv5), and `make all` builds both. `make test` runs the tests with the race detector.

## Example of simple plug&play configuration

If your waker server needs only one instance of `waker` running at once, here is a simple configuration for plug-and-play usage. This supposes the logged-in user is not sudoers and has auto-login. Git and Go must be installed beforehand.

- `go install github.com/maxime915/waker/cmd/waker@latest`
- edit `.profile` or equivalent to add

```sh
if ! pidof waker; then
    waker --logfile waker.log serve-http -t 00:00:00:00:00:00 --bind 192.168.0.27:9009 &
fi
```
- waker will now start at every login (if no instance is running).

## Log-able errors

While waker is built with safety concerns in mind, some errors might still come up at run-time and be logged (to stderr, or to `--logfile`), here are the main causes : 
- inability to write an UDP datagram to the broadcast address
- inability to write an HTTP response
- any error from `http.Serve`
