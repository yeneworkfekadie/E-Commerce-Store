package services

import (
	"crypto/tls"
	"fmt"
	"log"
	"net"
	"net/smtp"
	"strings"
)

type EmailService struct {
	host    string
	port    string
	user    string
	pass    string
	from    string
	enabled bool
}

func NewEmail(smtpHost, smtpPort, smtpUser, smtpPass, from string) *EmailService {
	return &EmailService{
		host:    smtpHost,
		port:    smtpPort,
		user:    smtpUser,
		pass:    smtpPass,
		from:    from,
		enabled: smtpHost != "" && from != "",
	}
}

func (s *EmailService) Enabled() bool { return s.enabled }

// Send delivers a plain-text email. When SMTP isn't configured it logs instead.
func (s *EmailService) Send(to, subject, body string) error {
	if !s.enabled {
		log.Printf("[email:dev] to=%s subject=%q\n%s", to, subject, body)
		return nil
	}
	addr := net.JoinHostPort(s.host, s.port)
	msg := fmt.Sprintf("From: %s\r\nTo: %s\r\nSubject: %s\r\nMIME-Version: 1.0\r\nContent-Type: text/plain; charset=UTF-8\r\n\r\n%s",
		s.from, to, subject, body)

	var auth smtp.Auth
	if s.user != "" {
		auth = smtp.PlainAuth("", s.user, s.pass, s.host)
	}

	if s.port == "465" {
		return s.sendTLS(addr, auth, to, msg)
	}
	return smtp.SendMail(addr, auth, s.from, []string{to}, []byte(msg))
}

func (s *EmailService) sendTLS(addr string, auth smtp.Auth, to, msg string) error {
	conn, err := tls.Dial("tcp", addr, &tls.Config{ServerName: s.host})
	if err != nil {
		return err
	}
	defer conn.Close()
	client, err := smtp.NewClient(conn, s.host)
	if err != nil {
		return err
	}
	defer client.Close()
	if auth != nil {
		if ok, _ := client.Extension("AUTH"); ok {
			if err := client.Auth(auth); err != nil {
				return err
			}
		}
	}
	if err := client.Mail(s.from); err != nil {
		return err
	}
	if err := client.Rcpt(to); err != nil {
		return err
	}
	w, err := client.Data()
	if err != nil {
		return err
	}
	if _, err := w.Write([]byte(msg)); err != nil {
		return err
	}
	if err := w.Close(); err != nil {
		return err
	}
	return client.Quit()
}

// OrderConfirmation builds and sends the order confirmation email.
func (s *EmailService) OrderConfirmation(to string, orderNumber string, items []string, total string) {
	body := fmt.Sprintf("Hi,\n\nThank you for your order %s!\n\nItems:\n%s\n\nTotal: %s\n\nWe'll email you when it ships.\n\n— The Shop team",
		orderNumber, strings.Join(items, "\n"), total)
	if err := s.Send(to, "Order "+orderNumber+" confirmed", body); err != nil {
		log.Printf("email order confirmation: %v", err)
	}
}

// AbandonedCart reminds a customer about items left in their cart.
func (s *EmailService) AbandonedCart(to string, items []string, total, cartURL string) {
	body := fmt.Sprintf("Hi,\n\nYou left these items in your cart:\n\n%s\n\nEstimated total: %s\n\nComplete your order anytime: %s\n\n— The Shop team",
		strings.Join(items, "\n"), total, cartURL)
	if err := s.Send(to, "You left something in your cart", body); err != nil {
		log.Printf("email abandoned cart: %v", err)
	}
}

// OrderStatusNotification emails the customer about a status change.
func (s *EmailService) OrderStatusNotification(to, orderNumber, status string) {
	body := fmt.Sprintf("Hi,\n\nYour order %s status is now: %s.\n\nTrack it anytime in your account.\n\n— The Shop team",
		orderNumber, strings.ToUpper(status))
	if err := s.Send(to, "Order "+orderNumber+": "+strings.ToUpper(status), body); err != nil {
		log.Printf("email order status: %v", err)
	}
}
