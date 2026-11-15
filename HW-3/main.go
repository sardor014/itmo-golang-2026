package main

import (
	"errors"
	"fmt"
)

var ErrEmptyMessage = errors.New("пустое сообщение")

type Notifier interface {
	Send(msg string) error
}

type BaseNotifier struct {
	Channel string
}

func (b BaseNotifier) Log() {
	fmt.Println("Sending notification via channel:", b.Channel)
}

type EmailNotifier struct {
	BaseNotifier
	Address string
}

func (e EmailNotifier) Send(msg string) error {
	// TODO: верните ErrEmptyMessage для пустого msg; иначе выведите канал, адрес и сообщение.
	if msg == "" {
		return ErrEmptyMessage
	}
	e.Log()
	fmt.Printf("Sending email to %s: %s\n", e.Address, msg)
	return nil
}

var _ Notifier = EmailNotifier{}

type PushNotifier struct {
	BaseNotifier BaseNotifier
	DeviceID     uint64
}

func (p PushNotifier) Send(msg string) error {
	// TODO: сначала проверьте msg, затем DeviceID; иначе выведите канал, устройство и сообщение.
	if msg == "" {
		return ErrEmptyMessage
	}
	if p.DeviceID == 0 {
		return &SendError{
			Channel: p.BaseNotifier.Channel,
			Reason:  "не задан device id",
		}
	}
	fmt.Printf("Sending push notification to device %d: %s\n", p.DeviceID, msg)
	return nil
}

var _ Notifier = PushNotifier{}

type SendError struct {
	Channel string
	Reason  string
}

func (e *SendError) Error() string {
	// TODO: верните описание с Channel и Reason.
	return fmt.Sprintf("send error on channel %s: %s", e.Channel, e.Reason)
}

var _ error = (*SendError)(nil)

type BrokenNotifier struct{}

func (BrokenNotifier) Send(string) error {
	panic("драйвер канала повреждён")
}

type Channel struct {
	Name   string
	Sender Notifier
}

func SafeSend(notifier Notifier, msg string) (err error) {
	// TODO: до вызова Send зарегистрируйте defer с recover и заполните err при панике.
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("panic occurred: %v", r)
		}
	}()
	return notifier.Send(msg)
}

func Dispatch(all []Channel, msg string) []error {
	// TODO: вызовите каждый Sender через SafeSend, оберните ошибки через %w и соберите их.
	var errorsList []error
	for _, channel := range all {
		err := SafeSend(channel.Sender, msg)
		if err != nil {
			errorsList = append(errorsList, fmt.Errorf("канал %s: %w", channel.Name, err))
		}
	}
	return errorsList
}

func main() {
	email := EmailNotifier{
		BaseNotifier: BaseNotifier{Channel: "email"},
		Address:      "example@mail.ru",
	}
	push := PushNotifier{
		BaseNotifier: BaseNotifier{Channel: "push"},
		DeviceID:     123456,
	}

	channels := []Channel{
		{Name: "email", Sender: email},
		{Name: "broken", Sender: BrokenNotifier{}},
		{Name: "push", Sender: push},
	}

	failures := Dispatch(channels, "Заказ готов")
	for _, err := range failures {
		fmt.Println("ошибка:", err)
		// TODO: добавьте errors.Is для ErrEmptyMessage и errors.As (можете использовать errors.AsType) для *SendError.
		if errors.Is(err, ErrEmptyMessage) {
			fmt.Println("Это ошибка пустого сообщения")
		}
		var sendErr *SendError
		if errors.As(err, &sendErr) {
			fmt.Println("Это SendError с каналом:", sendErr.Channel, "и причиной:", sendErr.Reason)
		}
	}
	fmt.Println("Всего ошибок:", len(failures))

	// TODO: отдельными запусками проверьте пустое сообщение и push с DeviceID == 0.
	if err := SafeSend(email, ""); err != nil {
		fmt.Println("ошибка при отправке пустого сообщения:", err)
	}
	push.DeviceID = 0
	if err := SafeSend(push, "Test message"); err != nil {
		fmt.Println("ошибка при отправке push с DeviceID == 0:", err)
	}
}
