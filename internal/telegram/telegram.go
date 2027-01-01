// Package telegram speaks the Bot API of Telegram. It opens no port: the program asks, and Telegram answers.
package telegram

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"strconv"
	"time"
)

// Errors that the panel explains in words.
var (
	ErrToken       = errors.New("Telegram does not know this token") //nolint:staticcheck // A name.
	ErrConflict    = errors.New("another program uses this bot")
	ErrUnreachable = errors.New("the server cannot reach Telegram") //nolint:staticcheck // A name.
	ErrTooLarge    = errors.New("the file is too large for a bot")
)

const (
	official = "https://api.telegram.org"
	// MaxFile is the largest file that a bot can send.
	MaxFile = 50 << 20
	// patience is how long Telegram may hold a question for new messages.
	patience  = 50 * time.Second
	maxAnswer = 4 << 20
)

// Client is one bot.
type Client struct {
	// Base replaces the official address, for tests.
	Base  string
	Token string
}

// Account is a bot or a person.
type Account struct {
	ID        int64  `json:"id"`
	FirstName string `json:"first_name"`
	Username  string `json:"username"`
}

// Chat is where a message was written.
type Chat struct {
	ID   int64  `json:"id"`
	Type string `json:"type"`
}

// Message is a text that somebody wrote.
type Message struct {
	ID   int64    `json:"message_id"`
	From *Account `json:"from"`
	Chat Chat     `json:"chat"`
	Text string   `json:"text"`
}

// Press is a tap on a button.
type Press struct {
	ID      string   `json:"id"`
	From    Account  `json:"from"`
	Message *Message `json:"message"`
	Data    string   `json:"data"`
}

// Update is something new.
type Update struct {
	ID      int64    `json:"update_id"`
	Message *Message `json:"message"`
	Press   *Press   `json:"callback_query"`
}

// Button stands below a message. It sends Data back, or copies a text.
type Button struct {
	Text string    `json:"text"`
	Data string    `json:"callback_data,omitempty"`
	Copy *CopyText `json:"copy_text,omitempty"`
}

// CopyText is what a button puts on the clipboard, at most 256 characters.
type CopyText struct {
	Text string `json:"text"`
}

// Keyboard holds the rows of buttons of a message.
type Keyboard [][]Button

type markup struct {
	Rows Keyboard `json:"inline_keyboard"`
}

func (k Keyboard) markup() *markup {
	if len(k) == 0 {
		return nil
	}
	return &markup{k}
}

// Me returns the bot itself. It fails with ErrToken for a wrong token.
func (c Client) Me(ctx context.Context) (Account, error) {
	var a Account
	return a, c.ask(ctx, "getMe", struct{}{}, &a)
}

// Listen switches off a web address that the bot had before. Without this, Updates fails.
func (c Client) Listen(ctx context.Context) error {
	return c.ask(ctx, "deleteWebhook", struct{}{}, nil)
}

// Updates waits for what comes after an update, and tells Telegram to forget everything before it.
func (c Client) Updates(ctx context.Context, after int64) ([]Update, error) {
	var list []Update
	err := c.ask(ctx, "getUpdates", map[string]any{
		"offset": after + 1, "timeout": int(patience.Seconds()), "allowed_updates": []string{"message", "callback_query"},
	}, &list)
	return list, err
}

// noPreview keeps Telegram's servers from opening the links in a message.
var noPreview = map[string]bool{"is_disabled": true}

// Send writes a message.
func (c Client) Send(ctx context.Context, chat int64, text string, k Keyboard) error {
	return c.ask(ctx, "sendMessage", map[string]any{"chat_id": chat, "text": text, "reply_markup": k.markup(), "link_preview_options": noPreview}, nil)
}

// Edit replaces an own message.
func (c Client) Edit(ctx context.Context, chat, message int64, text string, k Keyboard) error {
	return c.ask(ctx, "editMessageText", map[string]any{
		"chat_id": chat, "message_id": message, "text": text, "reply_markup": k.markup(), "link_preview_options": noPreview,
	}, nil)
}

// Answer ends the waiting sign on a button.
func (c Client) Answer(ctx context.Context, press string) error {
	return c.ask(ctx, "answerCallbackQuery", map[string]any{"callback_query_id": press}, nil)
}

// Photo sends a picture.
func (c Client) Photo(ctx context.Context, chat int64, png []byte, caption string, k Keyboard) error {
	return c.upload(ctx, "sendPhoto", "photo", "code.png", png, chat, caption, k)
}

// Document sends a file.
func (c Client) Document(ctx context.Context, chat int64, name string, data []byte, caption string) error {
	if len(data) > MaxFile {
		return ErrTooLarge
	}
	return c.upload(ctx, "sendDocument", "document", name, data, chat, caption, nil)
}

func (c Client) ask(ctx context.Context, method string, in, out any) error {
	body, err := json.Marshal(in)
	if err != nil {
		return err
	}
	return c.post(ctx, method, "application/json", body, out)
}

func (c Client) upload(ctx context.Context, method, field, name string, data []byte, chat int64, caption string, k Keyboard) error {
	var b bytes.Buffer
	form := multipart.NewWriter(&b)
	errs := []error{form.WriteField("chat_id", strconv.FormatInt(chat, 10)), form.WriteField("caption", caption)}
	if m := k.markup(); m != nil {
		buttons, err := json.Marshal(m)
		errs = append(errs, err, form.WriteField("reply_markup", string(buttons)))
	}
	part, err := form.CreateFormFile(field, name)
	if err != nil {
		return err
	}
	_, err = part.Write(data)
	if err := errors.Join(append(errs, err, form.Close())...); err != nil {
		return err
	}
	return c.post(ctx, method, form.FormDataContentType(), b.Bytes(), nil)
}

type answer struct {
	OK          bool            `json:"ok"`
	Result      json.RawMessage `json:"result"`
	Code        int             `json:"error_code"`
	Description string          `json:"description"`
	Parameters  struct {
		RetryAfter int `json:"retry_after"`
	} `json:"parameters"`
}

// post asks once more when Telegram says that it was too fast.
func (c Client) post(ctx context.Context, method, contentType string, body []byte, out any) error {
	for again := false; ; again = true {
		a, err := c.once(ctx, method, contentType, body)
		switch {
		case err != nil:
			return err
		case a.OK && out == nil:
			return nil
		case a.OK:
			return json.Unmarshal(a.Result, out)
		case a.Code == http.StatusUnauthorized || a.Code == http.StatusNotFound:
			return ErrToken
		case a.Code == http.StatusConflict:
			return ErrConflict
		case a.Code == http.StatusRequestEntityTooLarge:
			return ErrTooLarge
		case a.Code != http.StatusTooManyRequests || again:
			return fmt.Errorf("Telegram refused %s: %s", method, a.Description) //nolint:staticcheck // A name.
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(time.Duration(min(a.Parameters.RetryAfter, 60)) * time.Second):
		}
	}
}

func (c Client) once(ctx context.Context, method, contentType string, body []byte) (answer, error) {
	var a answer
	ctx, stop := context.WithTimeout(ctx, patience+time.Minute)
	defer stop()
	base := c.Base
	if base == "" {
		base = official
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, base+"/bot"+url.PathEscape(c.Token)+"/"+method, bytes.NewReader(body))
	if err != nil {
		return a, ErrToken
	}
	request.Header.Set("Content-Type", contentType)
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		return a, unreachable(err)
	}
	defer response.Body.Close()
	if err := json.NewDecoder(io.LimitReader(response.Body, maxAnswer)).Decode(&a); err != nil {
		return a, unreachable(err)
	}
	return a, nil
}

// unreachable drops the address from the error, because the address holds the token.
func unreachable(err error) error {
	if outer, ok := errors.AsType[*url.Error](err); ok {
		err = outer.Err
	}
	return fmt.Errorf("%w: %w", ErrUnreachable, err)
}
