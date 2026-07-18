package whatsapp

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"time"

	"go.mau.fi/whatsmeow"
	waTypes "go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
	"go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/store/sqlstore"
	"google.golang.org/protobuf/proto"

	"github.com/ai-assistant/whatsapp-agent/internal/types"
)

type MessageHandler func(context.Context, types.IncomingMessage) error

type Client struct {
	client    *whatsmeow.Client
	handler   MessageHandler
	log       types.Logger
	db        *sql.DB
	container *sqlstore.Container
}

func New(log types.Logger, db *sql.DB) *Client {
	return &Client{log: log, db: db}
}

func (c *Client) SetHandler(handler MessageHandler) {
	c.handler = handler
}

func (c *Client) Start(ctx context.Context) error {
	c.container = sqlstore.NewWithDB(c.db, "postgres", nil)

	if err := c.container.Upgrade(ctx); err != nil {
		return fmt.Errorf("upgrade sqlstore: %w", err)
	}

	device, err := c.container.GetFirstDevice(ctx)
	if err != nil {
		return fmt.Errorf("get first device: %w", err)
	}

	c.client = whatsmeow.NewClient(device, nil)
	c.client.AddEventHandler(c.handleEvent)
	c.client.EnableAutoReconnect = true

	if err := c.client.Connect(); err != nil {
		return fmt.Errorf("connect: %w", err)
	}
	c.log.Info("connected to whatsapp websocket")

	if c.client.Store.ID == nil {
		c.pairDevice(ctx)
	}

	return nil
}

func (c *Client) Stop() {
	if c.client != nil {
		c.client.Disconnect()
	}
}

func (c *Client) SendMessage(ctx context.Context, msg types.OutgoingMessage) error {
	jid, err := waTypes.ParseJID(msg.To)
	if err != nil {
		return fmt.Errorf("parse JID %q: %w", msg.To, err)
	}

	_, err = c.client.SendMessage(ctx, jid, &waE2E.Message{
		Conversation: proto.String(msg.Text),
	})
	if err != nil {
		return fmt.Errorf("send message: %w", err)
	}
	return nil
}

func (c *Client) handleEvent(raw interface{}) {
	switch evt := raw.(type) {
	case *events.Message:
		c.handleIncomingMessage(evt)
	case *events.Disconnected:
		c.log.Info("disconnected")
	case *events.Connected:
		c.log.Info("connected to whatsapp")
	case *events.PairSuccess:
		c.log.Info("pair success", "jid", evt.ID.String())
	case *events.PairError:
		c.log.Error("pair error", "jid", evt.ID.String(), "error", evt.Error)
	case *events.StreamReplaced:
		c.log.Warn("stream replaced, another instance may be connected")
	case *events.LoggedOut:
		c.log.Info("logged out", "reason", evt.Reason)
	case *events.ConnectFailure:
		c.log.Error("connect failure", "reason", evt.Reason)
	}
}

func (c *Client) handleIncomingMessage(evt *events.Message) {
	if evt.Info.IsFromMe {
		return
	}
	if evt.Message == nil {
		return
	}

	text := evt.Message.GetConversation()
	if text == "" {
		if ext := evt.Message.GetExtendedTextMessage(); ext != nil {
			text = ext.GetText()
		}
	}
	if text == "" {
		return
	}

	sender := evt.Info.Sender.String()
	if evt.Info.Sender.IsEmpty() {
		sender = evt.Info.Chat.String()
	}

	msg := types.IncomingMessage{
		ID:        evt.Info.ID,
		From:      sender,
		Type:      types.MessageTypeText,
		Text:      text,
		Timestamp: evt.Info.Timestamp,
	}

	c.log.Info("received message", "from", sender, "id", evt.Info.ID)

	if c.handler != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		defer cancel()
		if err := c.handler(ctx, msg); err != nil {
			c.log.Error("message handler failed", "error", err)
		}
	}
}

func (c *Client) pairDevice(ctx context.Context) {
	phoneNumber := os.Getenv("WHATSAPP_PHONE_NUMBER")
	if phoneNumber != "" {
		c.pairWithPhone(ctx, phoneNumber)
	} else {
		c.pairWithQR(ctx)
	}
}

func (c *Client) pairWithQR(ctx context.Context) {
	c.log.Info("starting QR code pairing - scan with WhatsApp on your phone")

	qrChan, err := c.client.GetQRChannel(ctx)
	if err != nil {
		c.log.Error("failed to get QR channel", "error", err)
		return
	}

	go func() {
		for item := range qrChan {
			switch item.Event {
			case "code":
				c.printQRCode(item.Code)
			case "success":
				c.log.Info("QR pairing successful")
			case "timeout":
				c.log.Warn("QR code timed out, refreshing...")
			case "err-scanned-without-multidevice":
				c.log.Error("QR scanned without multi-device enabled")
			case "err-client-outdated":
				c.log.Error("whatsmeow client is outdated")
			default:
				if item.Error != nil {
					c.log.Error("QR pairing error", "error", item.Error)
				}
			}
		}
	}()

	c.log.Info("waiting for successful login...")
}

func (c *Client) pairWithPhone(ctx context.Context, number string) {
	c.log.Info("starting phone pairing", "number", number)

	code, err := c.client.PairPhone(ctx, number, true, whatsmeow.PairClientChrome, "WhatsApp Agent")
	if err != nil {
		c.log.Error("phone pairing failed", "error", err)
		return
	}

	c.log.Info("pairing code", "code", code)
}

func (c *Client) printQRCode(qr string) {
	c.log.Info("scan the QR code with WhatsApp on your phone\n" + qr)
}
