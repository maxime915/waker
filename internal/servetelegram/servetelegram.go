// Package servetelegram implements the serve-telegram verb: a Telegram bot that
// sends magic packets on demand.
package servetelegram

import (
	"fmt"
	"log"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	badger "github.com/dgraph-io/badger/v3"
	"github.com/maxime915/waker/pkg/waker"
	telegram "gopkg.in/tucnak/telebot.v3"
)

const userKey = "user_key" // key name kept for existing stores

type VerbArguments struct {
	Token     string `goptions:"--token, obligatory, description='Telegram API token for the bot'"`
	Verbose   bool   `goptions:"-v, --verbose, description='Print server information on startup'"`
	Killable  bool   `goptions:"--killable, description='Creates a /kill route to terminate the server'"`
	Target    string `goptions:"-t, --target, obligatory, description='MAC address to wake up'"`
	Broadcast string `goptions:"-b, --broadcast, description='Broadcast address & port to send the packet'"`
	StorePath string `goptions:"--store-path, description='Path to store bot data'"`
	InMemory  bool   `goptions:"--in-memory, description='Do not use disk to retain bot data'"`
}

func (va VerbArguments) Execute() {

	if va.InMemory != (len(va.StorePath) == 0) {
		log.Fatalf("exactly one of --store-path='%v' , --in-memory='%v' must be set", va.StorePath, va.InMemory)
	}

	options := badger.DefaultOptions(va.StorePath).WithInMemory(va.InMemory)
	db, err := badger.Open(options)
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()

	packet, err := waker.NewMagicPacket(va.Target)
	if err != nil {
		log.Fatal(err)
	}

	bot, err := telegram.NewBot(telegram.Settings{
		Token:  va.Token,
		Poller: &telegram.LongPoller{Timeout: 30 * time.Second},
	})
	if err != nil {
		log.Fatal(err)
	}

	if va.Verbose {
		fmt.Println("waker is running, killable:", va.Killable)
		fmt.Println("\tpacket", packet)
		fmt.Println("\tbroadcast", va.Broadcast)
	}

	// listen to interrupts
	interrupted := make(chan struct{})
	c := make(chan os.Signal, 1)
	signal.Notify(c, syscall.SIGINT, syscall.SIGTERM, syscall.SIGQUIT)
	go func() {
		<-c
		close(interrupted)
	}()

	// Add authentication middleware: only one user has access to the bot
	bot.Use(func(next telegram.HandlerFunc) telegram.HandlerFunc {
		return func(ctx telegram.Context) error {
			chatID := fmt.Sprint(ctx.Chat().ID)
			authenticated := false

			err := db.Update(func(txn *badger.Txn) error {

				// fetch data
				fetchedID, err := txn.Get([]byte(userKey))

				// no user -> save this as the user
				if err == badger.ErrKeyNotFound {
					// insert it
					err = txn.Set([]byte(userKey), []byte(chatID))
					if err != nil {
						return err
					}

					// log the user if no error
					authenticated = true
					return nil
				}

				if err != nil {
					return err
				}

				// compare the chat with the saved user
				return fetchedID.Value(func(val []byte) error {
					authenticated = string(val) == chatID
					return nil
				})
			})

			if err != nil {
				log.Print(err)
				return nil
			}

			if authenticated {
				return next(ctx)
			}

			log.Printf("unauthorized login attempt (chat id: %v, username: %v, firstname: %v, lastname: %v)", chatID, ctx.Chat().Username, ctx.Chat().FirstName, ctx.Chat().LastName)

			_, err = bot.Send(ctx.Sender(), "Sorry, this bot is private.")
			return err
		}
	})

	bot.Handle("/info", func(c telegram.Context) error {
		msg := fmt.Sprintf("Killable: %v\nTarget: %v\nBroadcast: %v\n", va.Killable, va.Target, va.Broadcast)
		_, err := bot.Send(c.Sender(), msg)
		return err
	})

	bot.Handle("/wake", func(c telegram.Context) error {
		err := packet.SendTo(va.Broadcast)
		if err != nil {
			log.Println(err)
			_, err = bot.Send(c.Sender(), "Error while sending magic packet (see logs)")
			if err != nil {
				log.Println(err)
			}
		} else {
			_, err = bot.Send(c.Sender(), "Magic packet sent")
			if err != nil {
				log.Println(err)
			}
		}
		return nil
	})

	done := make(chan struct{})
	var closeOnce sync.Once
	stop := func() { closeOnce.Do(func() { close(done) }) }
	bot.Handle("/kill", func(c telegram.Context) error {
		if va.Killable {
			_, err := bot.Send(c.Sender(), "Shutting down")
			if err != nil {
				log.Println(err)
			}
			stop()
		} else {
			_, err := bot.Send(c.Sender(), "Server cannot be killed remotely")
			if err != nil {
				log.Println(err)
			}
		}

		return nil
	})

	bot.Handle(telegram.OnText, func(c telegram.Context) error {
		_, err := bot.Send(c.Sender(), "Unrecognized command")
		return err
	})

	go func() {
		bot.Start()
		stop()
	}()

	// when interrupted, stop and wait until done
	// when done, proceed
	select {
	case <-interrupted:
		bot.Stop()
	case <-done:
	}
}
