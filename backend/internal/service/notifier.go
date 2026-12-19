package service

import (
	"context"
	"errors"
	"fmt"
	"log"
	"strings"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/sns"
	snstypes "github.com/aws/aws-sdk-go-v2/service/sns/types"
)

// Notifier sends a short text message (SMS) to a phone number.
type Notifier interface {
	SendSMS(ctx context.Context, phone, message string) error
}

// LogNotifier only prints the message in the terminal. Used locally, so no SMS
// is sent and nothing is spent.
type LogNotifier struct{}

func (LogNotifier) SendSMS(_ context.Context, phone, message string) error {
	log.Printf("SMS (simulated) to %s: %s", MaskPhone(phone), message)
	return nil
}

// SNSNotifier sends real SMS through Amazon SNS.
// Warning: while the AWS account is in the "SMS sandbox", SNS only delivers to
// numbers you verified in the console.
type SNSNotifier struct {
	client *sns.Client
}

func NewSNSNotifier(ctx context.Context, region string) (*SNSNotifier, error) {
	cfg, err := config.LoadDefaultConfig(ctx, config.WithRegion(region))
	if err != nil {
		return nil, fmt.Errorf("load AWS config: %w", err)
	}
	return &SNSNotifier{client: sns.NewFromConfig(cfg)}, nil
}

func (n *SNSNotifier) SendSMS(ctx context.Context, phone, message string) error {
	if !strings.HasPrefix(phone, "+") {
		return errors.New("phone number must be in international format")
	}
	_, err := n.client.Publish(ctx, &sns.PublishInput{
		PhoneNumber: aws.String(phone),
		Message:     aws.String(message),
		MessageAttributes: map[string]snstypes.MessageAttributeValue{
			// "Transactional" = security messages, delivered with priority.
			"AWS.SNS.SMS.SMSType": {DataType: aws.String("String"), StringValue: aws.String("Transactional")},
		},
	})
	if err != nil {
		return fmt.Errorf("sns publish to %s: %w", MaskPhone(phone), err)
	}
	return nil
}

// MaskPhone hides the middle of a number for the logs: +22370123456 -> +223****3456.
func MaskPhone(p string) string {
	if len(p) <= 8 {
		return "****"
	}
	return p[:4] + "****" + p[len(p)-4:]
}
